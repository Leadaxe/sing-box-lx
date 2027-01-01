//go:build with_gvisor

package tailscale_test

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/tailscale"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/canceler"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/tailscale/net/packet"
	"github.com/sagernet/tailscale/tsnet"

	mDNS "github.com/miekg/dns"
)

// A box with a tailscale endpoint whose control server is a closed port on
// loopback: tsnet starts, never logs in, and has no peers, DERP or logtail
// (logtail is off under go test). Packets from the tailnet are injected where
// WireGuard hands decrypted packets to netstack. The router sends every flow
// of the endpoint to a UDP listener on loopback through a real direct
// outbound, so the sessions go through the real connection manager.

const (
	udpTestPeerLx        = "100.100.0.2"
	udpTestDestinationLx = "198.18.0.10:9999"
)

type udpStandLx struct {
	t        *testing.T
	instance *box.Box
	server   *tsnet.Server
	manager  adapter.ConnectionManager
	listener *net.UDPConn
	received chan net.Addr
}

func newUDPStandLx(t *testing.T, udpTimeout string) *udpStandLx {
	t.Helper()
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	stand := &udpStandLx{t: t, listener: listener, received: make(chan net.Addr, 64)}
	go func() {
		buffer := make([]byte, 2048)
		for {
			_, address, readErr := listener.ReadFrom(buffer)
			if readErr != nil {
				return
			}
			select {
			case stand.received <- address:
			default:
			}
		}
	}()
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "endpoints": [{
    "type": "tailscale",
    "tag": "ts",
    "state_directory": %q,
    "control_url": "http://127.0.0.1:9",
    "hostname": "lx-udp-timeout-test",
    "udp_timeout": %q
  }],
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {
    "rules": [
      {"inbound": "ts", "action": "sniff"},
      {"inbound": "ts", "action": "route", "outbound": "direct", "override_address": "127.0.0.1", "override_port": %d}
    ],
    "final": "direct"
  }
}`, filepath.Join(t.TempDir(), "tailscale"), udpTimeout, listener.LocalAddr().(*net.UDPAddr).Port)
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	t.Cleanup(cancel)
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	if err != nil {
		t.Fatal(err)
	}
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	if err != nil {
		t.Fatal(err)
	}
	err = instance.Start()
	if err != nil {
		instance.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { instance.Close() })
	endpoint, loaded := instance.Outbound().Outbound("ts")
	if !loaded {
		t.Fatal("no endpoint ts")
	}
	stand.instance = instance
	stand.server = endpoint.(*tailscale.Endpoint).Server()
	stand.manager = service.FromContext[adapter.ConnectionManager](ctx)
	if stand.manager == nil {
		t.Fatal("no connection manager")
	}
	return stand
}

// fromTailnet injects one UDP packet from a tailnet peer, as WireGuard
// delivers it to netstack after the packet filter.
func (s *udpStandLx) fromTailnet(sourcePort uint16, payload []byte) {
	destination := netip.MustParseAddrPort(udpTestDestinationLx)
	raw := packet.Generate(packet.UDP4Header{
		IP4Header: packet.IP4Header{Src: netip.MustParseAddr(udpTestPeerLx), Dst: destination.Addr()},
		SrcPort:   sourcePort,
		DstPort:   destination.Port(),
	}, payload)
	var parsed packet.Parsed
	parsed.Decode(raw)
	wrapper := s.server.Sys().Tun.Get()
	_, gro := wrapper.PostFilterPacketInboundFromWireGuard(&parsed, wrapper, nil)
	if gro != nil {
		gro.Flush()
	}
}

// waitReceived returns the address the session sends from on the loopback
// side.
func (s *udpStandLx) waitReceived() net.Addr {
	s.t.Helper()
	select {
	case address := <-s.received:
		return address
	case <-time.After(5 * time.Second):
		s.t.Fatal("the packet from the tailnet did not reach the listener")
		return nil
	}
}

// open reports the outbound sockets of the connection manager and the copy
// goroutines of its packet sessions.
func (s *udpStandLx) open() (sockets int, copiers int) {
	buffer := make([]byte, 8<<20)
	buffer = buffer[:runtime.Stack(buffer, true)]
	for goroutine := range strings.SplitSeq(string(buffer), "\n\n") {
		if strings.Contains(goroutine, "route.(*ConnectionManager).packetConnectionCopy") {
			copiers++
		}
	}
	return s.manager.Count(), copiers
}

func (s *udpStandLx) netstackUDPEndpoints() int {
	return len(s.server.ExportNetstack().ExportIPStack().RegisteredEndpoints())
}

// waitClosed waits until no session is left and returns how long it took.
func (s *udpStandLx) waitClosed(limit time.Duration) time.Duration {
	s.t.Helper()
	started := time.Now()
	for time.Since(started) < limit {
		sockets, copiers := s.open()
		if sockets == 0 && copiers == 0 {
			return time.Since(started)
		}
		time.Sleep(50 * time.Millisecond)
	}
	sockets, copiers := s.open()
	s.t.Fatalf("the session is still open after %s: %d outbound sockets, %d copy goroutines", limit, sockets, copiers)
	return 0
}

func (s *udpStandLx) requireOpen(when string) {
	s.t.Helper()
	sockets, copiers := s.open()
	if sockets != 1 || copiers != 2 {
		s.t.Fatalf("%s: %d outbound sockets, %d copy goroutines, want one session", when, sockets, copiers)
	}
}

// The stands share the timing: udp_timeout 1 s, traffic every 300 ms for
// 2.5 s, closing within 4 s of the last packet.
const (
	udpTestTimeoutLx = time.Second
	udpTestTrafficLx = 2500 * time.Millisecond
	udpTestTickLx    = 300 * time.Millisecond
	udpTestCloseLx   = 4 * time.Second
)

func TestTailscaleInboundUDPIdleTimeout_LX(t *testing.T) {
	stand := newUDPStandLx(t, "1s")
	baseEndpoints := stand.netstackUDPEndpoints()

	t.Run("idle", func(t *testing.T) {
		stand.t = t
		stand.fromTailnet(40001, []byte("idle"))
		stand.waitReceived()
		stand.requireOpen("after the first packet")
		took := stand.waitClosed(udpTestCloseLx)
		t.Logf("idle session closed %s after the check", took)
		if endpoints := stand.netstackUDPEndpoints(); endpoints != baseEndpoints {
			t.Fatalf("netstack holds %d endpoints, %d before the session", endpoints, baseEndpoints)
		}
	})

	t.Run("traffic from the tailnet", func(t *testing.T) {
		stand.t = t
		stand.fromTailnet(40002, []byte("from tailnet"))
		first := stand.waitReceived()
		deadline := time.Now().Add(udpTestTrafficLx)
		for time.Now().Before(deadline) {
			time.Sleep(udpTestTickLx)
			stand.fromTailnet(40002, []byte("from tailnet"))
			if address := stand.waitReceived(); address.String() != first.String() {
				t.Fatalf("a new session %s replaced %s while packets were flowing", address, first)
			}
			stand.requireOpen("while packets come from the tailnet")
		}
		took := stand.waitClosed(udpTestCloseLx)
		t.Logf("closed %s after the last packet", took)
	})

	t.Run("traffic to the tailnet", func(t *testing.T) {
		stand.t = t
		stand.fromTailnet(40003, []byte("open"))
		session := stand.waitReceived()
		deadline := time.Now().Add(udpTestTrafficLx)
		for time.Now().Before(deadline) {
			time.Sleep(udpTestTickLx)
			_, err := stand.listener.WriteTo([]byte("to tailnet"), session)
			if err != nil {
				t.Fatal(err)
			}
			stand.requireOpen("while packets go to the tailnet")
		}
		took := stand.waitClosed(udpTestCloseLx)
		t.Logf("closed %s after the last packet", took)
	})
}

// With a long udp_timeout a DNS flow still closes after the protocol timeout
// of the router (10 s): the timeout of the endpoint does not extend it.
func TestTailscaleInboundUDPProtocolTimeoutKept_LX(t *testing.T) {
	stand := newUDPStandLx(t, "1h")
	query := new(mDNS.Msg)
	query.SetQuestion("example.com.", mDNS.TypeA)
	payload, err := query.Pack()
	if err != nil {
		t.Fatal(err)
	}
	stand.fromTailnet(40004, payload)
	stand.waitReceived()
	stand.requireOpen("after the query")
	took := stand.waitClosed(14 * time.Second)
	t.Logf("DNS session closed %s after the query", took)
}

// A flow to the node's own Tailscale address reaches the router wrapped in
// NewNATPacketConn(NewNetPacketConn(conn)). The router must find the timer of
// the endpoint under these wrappers and shorten it, not stack a second timer:
// two timers would overwrite each other's read deadline.
func TestTailscaleInboundUDPTimeoutNests_LX(t *testing.T) {
	udpConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer udpConn.Close()
	ctx, conn := canceler.NewPacketConn(context.Background(), bufio.NewPacketConn(udpConn), 5*time.Minute)
	wrapped := bufio.NewNATPacketConn(bufio.NewNetPacketConn(conn), M.ParseSocksaddr("100.64.0.1:53"), M.ParseSocksaddr("127.0.0.1:53"))
	_, routed := canceler.NewPacketConn(ctx, wrapped, 10*time.Second)
	if routed != N.PacketConn(wrapped) {
		t.Fatal("the router stacked its own timer over the timer of the endpoint")
	}
	timer, _ := common.Cast[canceler.PacketConn](wrapped)
	if timeout := timer.Timeout(); timeout != 10*time.Second {
		t.Fatalf("timeout %s, want the shorter 10s", timeout)
	}
}
