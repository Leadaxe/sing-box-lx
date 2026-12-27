//go:build linux || darwin

package tlsspoof

import (
	"bytes"
	"encoding/hex"
	"io"
	"net"
	"runtime"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tlsfragment"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

func TestIntegrationSpoofer(t *testing.T) {
	requireRoot(t)
	methods := []struct {
		name   string
		method Method
	}{
		{"WrongChecksum", MethodWrongChecksum},
		{"WrongSequence", MethodWrongSequence},
		{"WrongAcknowledgment", MethodWrongAcknowledgment},
		{"WrongMD5Sig", MethodWrongMD5Sig},
		{"WrongTimestamp", MethodWrongTimestamp},
	}
	families := []struct {
		name string
		dial func(*testing.T) (net.Conn, uint16)
	}{
		{"IPv4", dialLocalEchoServer},
		{"IPv6", dialLocalEchoServerIPv6},
	}
	for _, family := range families {
		for _, tc := range methods {
			t.Run(family.name+"/"+tc.name, func(t *testing.T) {
				client, serverPort := family.dial(t)
				if tc.method == MethodWrongTimestamp && runtime.GOOS == "darwin" {
					_, err := NewConn(client, Options{
						ServerName: "letsencrypt.org",
						Method:     MethodWrongTimestamp,
					})
					require.ErrorContains(t, err, "wrong-timestamp is not supported on macOS")
					return
				}

				spoofer, err := newRawSpoofer(client, tc.method, 0)
				require.NoError(t, err)
				defer spoofer.Close()

				fake, err := buildFakeClientHello("letsencrypt.org")
				require.NoError(t, err)

				captured := tcpdumpObserver(t, loopbackInterface, serverPort, "letsencrypt.org", func() {
					require.NoError(t, spoofer.Inject(fake))
				}, 3*time.Second)
				require.True(t, captured, "injected fake ClientHello must be observable on loopback")
			})
		}
	}
}

func TestIntegrationSpooferWrongTTL(t *testing.T) {
	requireRoot(t)
	payload, err := hex.DecodeString(realClientHello)
	require.NoError(t, err)

	const (
		fakeSNI = "letsencrypt.org"
		realSNI = "github.com"
	)

	families := []struct {
		name string
		isV6 bool
		dial func(*testing.T) (net.Conn, uint16)
	}{
		{"IPv4", false, dialLocalEchoServer},
		{"IPv6", true, dialLocalEchoServerIPv6},
	}
	ttls := []struct {
		name        string
		ttl         uint8
		expectedTTL uint8
	}{
		{"Default6", 0, 6},
		{"TTL1", 1, 1},
		{"TTL3", 3, 3},
	}

	for _, family := range families {
		for _, tc := range ttls {
			t.Run(family.name+"/"+tc.name, func(t *testing.T) {
				client, serverPort := family.dial(t)
				opts, err := ParseOptions(fakeSNI, MethodNameWrongTTL, tc.ttl)
				require.NoError(t, err)
				require.Equal(t, tc.expectedTTL, opts.TTL)

				wrapped, err := NewConn(client, opts)
				require.NoError(t, err)
				defer wrapped.Close()

				var (
					written  int
					writeErr error
				)
				packets := tcpdumpCapturePackets(t, loopbackInterface, serverPort, func() {
					written, writeErr = wrapped.Write(payload)
				}, 3*time.Second)

				var (
					fakePkt   capturedTCPPacket
					foundFake bool
					realPkt   capturedTCPPacket
					foundReal bool
				)
				for _, pkt := range packets {
					if pkt.dstPort != serverPort || len(pkt.payload) == 0 {
						continue
					}
					if !foundFake && bytes.Contains(pkt.payload, []byte(fakeSNI)) {
						fakePkt = pkt
						foundFake = true
					}
					if !foundReal && bytes.Contains(pkt.payload, []byte(realSNI)) {
						realPkt = pkt
						foundReal = true
					}
				}

				require.True(t, foundFake, "fake ClientHello must be captured on loopback")
				require.Equal(t, family.isV6, fakePkt.isV6)
				require.Equal(t, tc.expectedTTL, fakePkt.ttl)
				require.False(t, bytes.Contains(fakePkt.payload, []byte(realSNI)))

				if runtime.GOOS == "linux" {
					require.ErrorContains(t, writeErr, "fake ClientHello was acknowledged")
					return
				}

				require.NoError(t, writeErr)
				require.Equal(t, len(payload), written)
				require.True(t, fakePkt.tcpChecksumValid)
				require.True(t, foundReal, "real ClientHello must be captured on loopback")
				require.Equal(t, family.isV6, realPkt.isV6)
				require.Greater(t, realPkt.ttl, tc.expectedTTL)
				require.Equal(t, fakePkt.seq, realPkt.seq)
				require.Equal(t, fakePkt.ack, realPkt.ack)
				require.False(t, bytes.Contains(realPkt.payload, []byte(fakeSNI)))
			})
		}
	}
}

func TestIntegrationWrongTTLFragment(t *testing.T) {
	opts, err := ParseOptions("letsencrypt.org", MethodNameWrongTTL, 3)
	require.NoError(t, err)
	if runtime.GOOS == "linux" {
		require.ErrorContains(t, opts.CheckFragment(true), "mutually exclusive")
		return
	}
	require.NoError(t, opts.CheckFragment(true))
	requireRoot(t)

	payload, err := hex.DecodeString(realClientHello)
	require.NoError(t, err)

	families := []struct {
		name string
		isV6 bool
		dial func(*testing.T) (net.Conn, uint16)
	}{
		{"IPv4", false, dialLocalEchoServer},
		{"IPv6", true, dialLocalEchoServerIPv6},
	}
	modes := []option.TLSFragment{
		C.TLSFragmentDisorder,
		C.TLSFragmentRecord,
	}

	for _, family := range families {
		for _, mode := range modes {
			t.Run(family.name+"/"+string(mode), func(t *testing.T) {
				client, serverPort := family.dial(t)
				fragmentConn, err := tf.NewConn(client, t.Context(), mode, 0)
				require.NoError(t, err)
				wrapped, err := NewConn(fragmentConn, opts)
				require.NoError(t, err)
				defer wrapped.Close()

				var (
					written  int
					writeErr error
				)
				packets := tcpdumpCapturePackets(t, loopbackInterface, serverPort, func() {
					written, writeErr = wrapped.Write(payload)
				}, 3*time.Second)
				require.NoError(t, writeErr)
				require.Equal(t, len(payload), written)

				var (
					fakePkt       capturedTCPPacket
					foundFake     bool
					disorderPkt   capturedTCPPacket
					foundDisorder bool
					tailPkt       capturedTCPPacket
					foundTail     bool
					recordLen     int
				)
				for _, pkt := range packets {
					if pkt.dstPort != serverPort || len(pkt.payload) == 0 {
						continue
					}
					if !foundFake && bytes.Contains(pkt.payload, []byte("letsencrypt.org")) {
						fakePkt = pkt
						foundFake = true
						continue
					}
					if mode == C.TLSFragmentDisorder {
						if !foundDisorder && len(pkt.payload) == 1 && pkt.ttl == 1 {
							disorderPkt = pkt
							foundDisorder = true
						}
						if !foundTail && pkt.ttl > opts.TTL && bytes.Contains(pkt.payload, []byte("github.com")) {
							tailPkt = pkt
							foundTail = true
						}
					} else if pkt.ttl > opts.TTL {
						if recordLen == 0 {
							tailPkt = pkt
							foundTail = true
						}
						recordLen += len(pkt.payload)
					}
				}

				require.True(t, foundFake)
				require.Equal(t, family.isV6, fakePkt.isV6)
				require.Equal(t, opts.TTL, fakePkt.ttl)
				require.True(t, fakePkt.tcpChecksumValid)
				require.False(t, bytes.Contains(fakePkt.payload, []byte("github.com")))

				if mode == C.TLSFragmentDisorder {
					require.True(t, foundDisorder)
					require.Equal(t, fakePkt.seq, disorderPkt.seq)
					require.True(t, foundTail)
					require.Equal(t, fakePkt.seq+1, tailPkt.seq)
					require.False(t, bytes.Contains(tailPkt.payload, []byte("letsencrypt.org")))
				} else {
					require.True(t, foundTail)
					require.Equal(t, fakePkt.seq, tailPkt.seq)
					require.Equal(t, len(payload)+5, recordLen)
				}
			})
		}
	}
}

// Loopback bypasses TCP checksum validation, so wrong-sequence is used instead.
func TestIntegrationConn_InjectsThenForwardsRealCH(t *testing.T) {
	requireRoot(t)
	runInjectsThenForwardsRealCH(t, "tcp4", "127.0.0.1:0")
}

func TestIntegrationConn_IPv6_InjectsThenForwardsRealCH(t *testing.T) {
	requireRoot(t)
	runInjectsThenForwardsRealCH(t, "tcp6", "[::1]:0")
}

// TestIntegrationConn_FakeAndRealHaveDistinctSNIs asserts that the on-wire fake
// packet carries the fake SNI (letsencrypt.org) AND the real packet still
// carries the original SNI (github.com). If the builder regresses to producing
// empty or mismatched bytes, the fake-SNI needle will be missing.
func TestIntegrationConn_FakeAndRealHaveDistinctSNIs(t *testing.T) {
	requireRoot(t)
	runFakeAndRealHaveDistinctSNIs(t, "tcp4", "127.0.0.1:0", "letsencrypt.org")
}

func TestIntegrationConn_IPv6_FakeAndRealHaveDistinctSNIs(t *testing.T) {
	requireRoot(t)
	runFakeAndRealHaveDistinctSNIs(t, "tcp6", "[::1]:0", "letsencrypt.org")
}

func runFakeAndRealHaveDistinctSNIs(t *testing.T, network, address, fakeSNI string) {
	t.Helper()
	const originalSNI = "github.com"
	require.NotEqual(t, originalSNI, fakeSNI)

	listener, err := net.Listen(network, address)
	require.NoError(t, err)

	serverReceived := make(chan []byte, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		got, _ := io.ReadAll(conn)
		serverReceived <- got
	}()

	addr := listener.Addr().(*net.TCPAddr)
	serverPort := uint16(addr.Port)
	client, err := net.Dial(network, addr.String())
	require.NoError(t, err)
	t.Cleanup(func() {
		client.Close()
		listener.Close()
	})

	wrapped, err := NewConn(client, Options{ServerName: fakeSNI, Method: MethodWrongSequence})
	require.NoError(t, err)

	payload, err := hex.DecodeString(realClientHello)
	require.NoError(t, err)

	seen := tcpdumpObserverMulti(t, loopbackInterface, serverPort,
		[]string{originalSNI, fakeSNI}, func() {
			n, err := wrapped.Write(payload)
			require.NoError(t, err)
			require.Equal(t, len(payload), n)
		}, 3*time.Second)
	require.True(t, seen[originalSNI],
		"real ClientHello must carry original SNI %q on the wire", originalSNI)
	require.True(t, seen[fakeSNI],
		"fake ClientHello must carry fake SNI %q on the wire", fakeSNI)

	_ = wrapped.Close()
	select {
	case got := <-serverReceived:
		require.Equal(t, payload, got,
			"server must receive real ClientHello unchanged (wrong-sequence fake must be dropped)")
	case <-time.After(2 * time.Second):
		t.Fatal("echo server did not receive real ClientHello")
	}
}

func runInjectsThenForwardsRealCH(t *testing.T, network, address string) {
	t.Helper()
	listener, err := net.Listen(network, address)
	require.NoError(t, err)

	serverReceived := make(chan []byte, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		got, _ := io.ReadAll(conn)
		serverReceived <- got
	}()

	addr := listener.Addr().(*net.TCPAddr)
	serverPort := uint16(addr.Port)
	client, err := net.Dial(network, addr.String())
	require.NoError(t, err)
	t.Cleanup(func() {
		client.Close()
		listener.Close()
	})

	wrapped, err := NewConn(client, Options{ServerName: "letsencrypt.org", Method: MethodWrongSequence})
	require.NoError(t, err)

	payload, err := hex.DecodeString(realClientHello)
	require.NoError(t, err)

	captured := tcpdumpObserver(t, loopbackInterface, serverPort, "letsencrypt.org", func() {
		n, err := wrapped.Write(payload)
		require.NoError(t, err)
		require.Equal(t, len(payload), n)
	}, 3*time.Second)
	require.True(t, captured, "fake ClientHello with letsencrypt.org SNI must be on the wire")

	_ = wrapped.Close()
	select {
	case got := <-serverReceived:
		require.Equal(t, payload, got, "server must receive real ClientHello unchanged (wrong-sequence fake must be dropped)")
	case <-time.After(2 * time.Second):
		t.Fatal("echo server did not receive real ClientHello")
	}
}
