package stun

import (
	"encoding/binary"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

// lx: SPEC 170 — the NAT type detection through a path whose first request is
// slow (a proxy handshake) and whose filtering tests stay silent (a
// port-restricted NAT) must not wait 14× the first latency.

func TestClampRTO_LX(t *testing.T) {
	for _, c := range []struct{ latency, want time.Duration }{
		{10 * time.Millisecond, minRTO},
		{200 * time.Millisecond, 600 * time.Millisecond},
		{800 * time.Millisecond, maxRTOLx},
		{5 * time.Second, maxRTOLx},
	} {
		if got := clampRTOLx(c.latency); got != c.want {
			t.Errorf("clampRTOLx(%v) = %v, want %v", c.latency, got, c.want)
		}
	}
}

// stunResponderLx answers Binding requests on loopback: the first one after
// firstDelay, the rest at once; a request with CHANGE-REQUEST gets no answer.
func stunResponderLx(t *testing.T, firstDelay time.Duration) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	other, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close(); other.Close() })
	otherPort := uint16(other.LocalAddr().(*net.UDPAddr).Port)
	var served atomic.Int32
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, readErr := conn.ReadFromUDP(buf)
			if readErr != nil {
				return
			}
			if n < headerSize || binary.BigEndian.Uint16(buf[0:2]) != bindingRequest {
				continue
			}
			if binary.BigEndian.Uint16(buf[2:4]) != 0 {
				continue // CHANGE-REQUEST: a port-restricted NAT lets no answer through
			}
			response := make([]byte, headerSize+12+12)
			binary.BigEndian.PutUint16(response[0:2], bindingSuccessResponse)
			binary.BigEndian.PutUint16(response[2:4], 24)
			copy(response[4:20], buf[4:20])
			xor := response[headerSize:]
			binary.BigEndian.PutUint16(xor[0:2], attrXORMappedAddress)
			binary.BigEndian.PutUint16(xor[2:4], 8)
			xor[5] = familyIPv4
			binary.BigEndian.PutUint16(xor[6:8], uint16(from.Port)^uint16(magicCookie>>16))
			binary.BigEndian.PutUint32(xor[8:12], binary.BigEndian.Uint32(from.IP.To4())^magicCookie)
			alt := response[headerSize+12:]
			binary.BigEndian.PutUint16(alt[0:2], attrOtherAddress)
			binary.BigEndian.PutUint16(alt[2:4], 8)
			alt[5] = familyIPv4
			binary.BigEndian.PutUint16(alt[6:8], otherPort)
			copy(alt[8:12], net.IPv4(127, 0, 0, 1).To4())
			if served.Add(1) == 1 {
				time.Sleep(firstDelay)
			}
			_, _ = conn.WriteToUDP(response, from)
		}
	}()
	return conn
}

func TestNATTypeSlowFirstRequest_LX(t *testing.T) {
	const firstDelay = 400 * time.Millisecond // below defaultRTO: no retransmission resets the clock
	server := stunResponderLx(t, firstDelay)
	started := time.Now()
	result, err := Run(Options{Server: server.LocalAddr().String()})
	elapsed := time.Since(started)
	if err != nil {
		t.Fatal(err)
	}
	if !result.NATTypeSupported || result.NATMapping != NATMappingEndpointIndependent {
		t.Fatalf("mapping = %v, supported = %v", result.NATMapping, result.NATTypeSupported)
	}
	if result.NATFiltering != NATFilteringAddressAndPortDependent {
		t.Fatalf("filtering = %v: silence on CHANGE-REQUEST is address and port dependent", result.NATFiltering)
	}
	if result.LatencyMs < int32(firstDelay.Milliseconds()) {
		t.Fatalf("latency = %d ms: the reported latency stays that of the first request", result.LatencyMs)
	}
	// Upstream: RTO = 3×0.4 s, two silent steps of 7×RTO = 16.8 s. With the
	// warm latency of the mapping test the RTO is minRTO: 2×7×0.25 s = 3.5 s.
	if elapsed > 8*time.Second {
		t.Fatalf("the test took %v", elapsed)
	}
	t.Logf("elapsed %v, latency %d ms", elapsed, result.LatencyMs)
}
