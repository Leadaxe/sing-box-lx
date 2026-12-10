//go:build with_gvisor

package tailscale_test

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv4"
	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/tailscale"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/tailscale/tailcfg"
	"github.com/sagernet/tailscale/types/netmap"
)

// lx: SPEC 178 — the tests in close_netstack_lx_test.go check the workaround
// on a netstack built by hand. This one checks the wiring: a box with a
// tailscale endpoint, the tsnet server the endpoint started, box.Close. It
// fails when the call of closeServerLx in endpoint.go is lost, for example
// in an upstream merge.
//
// The node has no network (the control server is a closed loopback port) and
// holds more TCP endpoints than the outbound queue of its netstack has slots
// (512): 300 connections of the node to itself, each one two connected
// endpoints. Without the workaround the close of such a box never returns.

const (
	boxCloseSelfLx        = "100.64.0.1"
	boxClosePortLx        = 8080
	boxCloseConnectionsLx = 300
	boxCloseQueueLx       = 512 // newLinkEndpoint(512, ...) in netstack.Create
	boxCloseSetupLimitLx  = 60 * time.Second
	boxCloseLimitLx       = 10 * time.Second
)

func TestTailscaleBoxCloseAboveNetstackQueue_LX(t *testing.T) {
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "endpoints": [{
    "type": "tailscale",
    "tag": "ts",
    "state_directory": %q,
    "control_url": "http://127.0.0.1:9",
    "hostname": "lx-box-close-test"
  }],
  "outbounds": [{"type": "direct", "tag": "direct"}]
}`, filepath.Join(t.TempDir(), "tailscale"))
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
	// Bounded: a regression fails the test instead of hanging the package.
	// A second call returns at once, the box is closed only once.
	closeInstance := func() bool {
		done := make(chan struct{})
		go func() {
			instance.Close()
			close(done)
		}()
		select {
		case <-done:
			return true
		case <-time.After(boxCloseLimitLx):
			return false
		}
	}
	t.Cleanup(func() { closeInstance() })
	err = instance.Start()
	if err != nil {
		t.Fatal(err)
	}
	endpoint, loaded := instance.Endpoint().Get("ts")
	if !loaded {
		t.Fatal("no endpoint ts")
	}
	netStack := endpoint.(*tailscale.Endpoint).Server().ExportNetstack()
	self := netip.MustParseAddr(boxCloseSelfLx)
	netStack.UpdateNetstackIPs(&netmap.NetworkMap{
		SelfNode: (&tailcfg.Node{Addresses: []netip.Prefix{netip.PrefixFrom(self, 32)}}).View(),
	})
	ipStack := netStack.ExportIPStack()
	address := tcpip.AddrFrom4(self.As4())
	listener, err := gonet.ListenTCP(ipStack, tcpip.FullAddress{NIC: tun.DefaultNIC, Addr: address, Port: boxClosePortLx}, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatal("listen: ", err)
	}
	// The connections stay open until the close: both slices keep them.
	accepted := make(chan []net.Conn, 1)
	go func() {
		var connections []net.Conn
		defer func() { accepted <- connections }()
		for range boxCloseConnectionsLx {
			connection, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			connections = append(connections, connection)
		}
	}()
	dialCtx, dialCancel := context.WithTimeout(context.Background(), boxCloseSetupLimitLx)
	defer dialCancel()
	dialed := make([]net.Conn, 0, boxCloseConnectionsLx)
	for i := range boxCloseConnectionsLx {
		connection, dialErr := gonet.DialTCPWithBind(dialCtx, ipStack,
			tcpip.FullAddress{NIC: tun.DefaultNIC, Addr: address},
			tcpip.FullAddress{NIC: tun.DefaultNIC, Addr: address, Port: boxClosePortLx},
			ipv4.ProtocolNumber)
		if dialErr != nil {
			t.Fatalf("dial %d: %v", i, dialErr)
		}
		dialed = append(dialed, connection)
	}
	var acceptedConnections []net.Conn
	select {
	case acceptedConnections = <-accepted:
	case <-time.After(boxCloseSetupLimitLx):
		t.Fatal("not all connections were accepted")
	}
	if len(acceptedConnections) != boxCloseConnectionsLx {
		t.Fatalf("accepted %d of %d connections", len(acceptedConnections), boxCloseConnectionsLx)
	}
	endpoints := len(ipStack.RegisteredEndpoints())
	if endpoints <= boxCloseQueueLx {
		t.Fatalf("%d endpoints in the netstack, the test needs more than the queue holds (%d)", endpoints, boxCloseQueueLx)
	}
	started := time.Now()
	if !closeInstance() {
		t.Fatalf("box close did not return in %s with %d endpoints in the tailscale netstack", boxCloseLimitLx, endpoints)
	}
	t.Logf("box with %d endpoints in the tailscale netstack closed in %s", endpoints, time.Since(started))
	_ = dialed
}
