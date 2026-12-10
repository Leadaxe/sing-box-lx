//go:build with_tailscale

package tailscale_test

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/tailscale"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/tailscale/net/packet"
)

// lx: SPEC 179 — a box with a tailcat inbound whose DERP server is a closed
// port on loopback: the node starts, has no clients and no DERP connection.
// Packets from a tailcat client are injected where WireGuard hands decrypted
// packets to netstack, as in the stand of the endpoint; the router sends the
// flow to a UDP listener on loopback through a real direct outbound, so the
// session goes through the real connection manager.

const (
	tailcatTestClientLx      = "fd7a:115c:a1e0::2"
	tailcatTestDestinationLx = "[64:ff9b::c612:a]:9999" // 198.18.0.10, NAT64-mapped as the client sends it
)

type tailcatStandLx struct {
	*udpStandLx
	inbound adapter.Inbound
}

func newTailcatStandLx(t *testing.T) *tailcatStandLx {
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
  "inbounds": [{
    "type": "tailcat",
    "tag": "tc",
    "private_key": %q,
    "derp_servers": [{"host": "localhost", "ipv4": "127.0.0.1", "ipv6": "none", "derp_port": 9, "stun_port": 9}]
  }],
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {
    "rules": [
      {"inbound": "tc", "action": "sniff"},
      {"inbound": "tc", "action": "route", "outbound": "direct", "override_address": "127.0.0.1", "override_port": %d}
    ],
    "final": "direct"
  }
}`, tailscale.EncodeTailcatKey(tailscale.NewTailcatPrivateKey()), listener.LocalAddr().(*net.UDPAddr).Port)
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
	inbound, loaded := instance.Inbound().Get("tc")
	if !loaded {
		t.Fatal("no inbound tc")
	}
	stand.instance = instance
	stand.manager = service.FromContext[adapter.ConnectionManager](ctx)
	if stand.manager == nil {
		t.Fatal("no connection manager")
	}
	return &tailcatStandLx{udpStandLx: stand, inbound: inbound}
}

// fromClient injects one UDP packet from a tailcat client.
func (s *tailcatStandLx) fromClient(sourcePort uint16, payload []byte) {
	destination := netip.MustParseAddrPort(tailcatTestDestinationLx)
	raw := packet.Generate(packet.UDP6Header{
		IP6Header: packet.IP6Header{Src: netip.MustParseAddr(tailcatTestClientLx), Dst: destination.Addr()},
		SrcPort:   sourcePort,
		DstPort:   destination.Port(),
	}, payload)
	tailscale.InjectTailcatPacketForTestLx(s.inbound, raw, s.t.Logf)
}

// A UDP session from a tailcat client that goes quiet closes after the idle
// timeout; packets in either direction keep it open.
func TestTailcatInboundUDPIdleTimeout_LX(t *testing.T) {
	t.Cleanup(tailscale.SetTailcatUDPTimeoutForTestLx(udpTestTimeoutLx))
	stand := newTailcatStandLx(t)

	t.Run("idle", func(t *testing.T) {
		stand.t = t
		stand.fromClient(41001, []byte("idle"))
		stand.waitReceived()
		stand.requireOpen("after the first packet")
		took := stand.waitClosed(udpTestCloseLx)
		t.Logf("idle session closed %s after the check", took)
	})

	t.Run("traffic to the client", func(t *testing.T) {
		stand.t = t
		stand.fromClient(41002, []byte("open"))
		session := stand.waitReceived()
		deadline := time.Now().Add(udpTestTrafficLx)
		for time.Now().Before(deadline) {
			time.Sleep(udpTestTickLx)
			_, err := stand.listener.WriteTo([]byte("to client"), session)
			if err != nil {
				t.Fatal(err)
			}
			stand.requireOpen("while packets go to the client")
		}
		took := stand.waitClosed(udpTestCloseLx)
		t.Logf("closed %s after the last packet", took)
	})
}
