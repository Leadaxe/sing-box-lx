//go:build with_gvisor && with_tailscale

// TEMPORARY diagnostic stand, not for commit (field hang 2026-12-10, lxd apply).
//
// Reproduces the close hang of the Tailscale netstack on loopback, in one
// process, with no network: netstack.Impl.Close cancels the context of the only
// reader of the link endpoint queue (512 slots), then gVisor Stack.Close aborts
// every connected TCP endpoint and each abort writes one RST into that queue
// with a blocking send. Nothing drains the queue any more, and the queue is
// closed only later (Stack.Wait), so the 513th RST blocks forever.
//
// Connected endpoints are made without a peer: the node dials its own
// Tailscale address. gVisor runs with HandleLocal=false, so those packets leave
// through the NIC, and the inject goroutine loops self-addressed packets back
// (isSelfDst → DeliverLoopback). Every dialed connection therefore gives two
// connected endpoints in the same stack.
package tsclose

import (
	"context"
	"net/netip"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv4"
	"github.com/sagernet/tailscale/ipn/store/mem"
	"github.com/sagernet/tailscale/net/tsdial"
	"github.com/sagernet/tailscale/net/tstun"
	"github.com/sagernet/tailscale/tailcfg"
	"github.com/sagernet/tailscale/tsd"
	"github.com/sagernet/tailscale/types/logger"
	"github.com/sagernet/tailscale/types/netmap"
	"github.com/sagernet/tailscale/wgengine"
	"github.com/sagernet/tailscale/wgengine/netstack"
)

const (
	selfAddress  = "100.64.0.1"
	listenPort   = 8080
	closeTimeout = 15 * time.Second
)

func newNetstack(t *testing.T) *netstack.Impl {
	t.Helper()
	logf := logger.Discard
	sys := tsd.NewSystem()
	sys.Set(new(mem.Store))
	dialer := new(tsdial.Dialer)
	engine, err := wgengine.NewUserspaceEngine(logf, wgengine.Config{
		Tun:           tstun.NewFake(),
		Dialer:        dialer,
		SetSubsystem:  sys.Set,
		HealthTracker: sys.HealthTracker.Get(),
		Metrics:       sys.UserMetricsRegistry(),
		EventBus:      sys.Bus.Get(),
	})
	if err != nil {
		t.Fatal("engine: ", err)
	}
	sys.Set(engine)
	ns, err := netstack.Create(logf, sys.Tun.Get(), engine, sys.MagicSock.Get(), dialer, sys.DNSManager.Get(), sys.ProxyMapper())
	if err != nil {
		t.Fatal("netstack: ", err)
	}
	sys.Set(ns)
	err = ns.Start(nil)
	if err != nil {
		t.Fatal("start: ", err)
	}
	self := netip.MustParsePrefix(selfAddress + "/32")
	ns.UpdateNetstackIPs(&netmap.NetworkMap{
		SelfNode: (&tailcfg.Node{Addresses: []netip.Prefix{self}}).View(),
	})
	return ns
}

// openConnections dials count TCP connections from the node to itself and
// returns once both sides of every connection are established. The connections
// stay open: nobody closes them before the netstack is closed.
func openConnections(t *testing.T, ns *netstack.Impl, count int) {
	t.Helper()
	ipStack := ns.ExportIPStack()
	address := tcpip.AddrFrom4(netip.MustParseAddr(selfAddress).As4())
	listener, err := gonet.ListenTCP(ipStack, tcpip.FullAddress{NIC: 1, Addr: address, Port: listenPort}, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatal("listen: ", err)
	}
	var accepted sync.WaitGroup
	accepted.Add(count)
	go func() {
		for i := 0; i < count; i++ {
			_, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			accepted.Done()
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for i := 0; i < count; i++ {
		_, err = gonet.DialTCPWithBind(ctx, ipStack,
			tcpip.FullAddress{NIC: 1, Addr: address},
			tcpip.FullAddress{NIC: 1, Addr: address, Port: listenPort},
			ipv4.ProtocolNumber)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
	}
	done := make(chan struct{})
	go func() {
		accepted.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("accept: not all connections arrived")
	}
}

// closeNetstack runs Impl.Close and reports whether it returned within
// closeTimeout; on a hang it returns the stack of the goroutine stuck in the
// link endpoint queue.
func closeNetstack(ns *netstack.Impl) (returned bool, took time.Duration, stuck string) {
	started := time.Now()
	done := make(chan struct{})
	go func() {
		_ = ns.Close()
		close(done)
	}()
	select {
	case <-done:
		return true, time.Since(started), ""
	case <-time.After(closeTimeout):
	}
	buffer := make([]byte, 16<<20)
	buffer = buffer[:runtime.Stack(buffer, true)]
	for _, goroutine := range strings.Split(string(buffer), "\n\n") {
		if strings.Contains(goroutine, "netstack.(*queue).Write") {
			stuck = goroutine
			break
		}
	}
	return false, time.Since(started), stuck
}

func countEndpoints(ns *netstack.Impl) int {
	return len(ns.ExportIPStack().RegisteredEndpoints())
}

// 100 connections = 200 connected endpoints = 200 RSTs: fits the 512-slot queue.
func TestCloseBelowQueue(t *testing.T) {
	ns := newNetstack(t)
	openConnections(t, ns, 100)
	t.Logf("registered endpoints before close: %d", countEndpoints(ns))
	returned, took, stuck := closeNetstack(ns)
	t.Logf("RESULT below-queue: returned=%v took=%v", returned, took)
	if !returned {
		t.Logf("stuck goroutine:\n%s", stuck)
	}
}

// 300 connections = 600 connected endpoints = 600 RSTs: does not fit.
func TestCloseAboveQueue(t *testing.T) {
	ns := newNetstack(t)
	openConnections(t, ns, 300)
	t.Logf("registered endpoints before close: %d", countEndpoints(ns))
	returned, took, stuck := closeNetstack(ns)
	t.Logf("RESULT above-queue: returned=%v took=%v", returned, took)
	if !returned {
		t.Logf("stuck goroutine:\n%s", stuck)
	}
}

// The same 600 endpoints, but aborted while the queue reader is still alive,
// before Impl.Close: a check of one way out, not a fix.
func TestCloseAboveQueueAbortedFirst(t *testing.T) {
	ns := newNetstack(t)
	openConnections(t, ns, 300)
	t.Logf("registered endpoints before abort: %d", countEndpoints(ns))
	for _, endpoint := range ns.ExportIPStack().RegisteredEndpoints() {
		endpoint.Abort()
	}
	t.Logf("registered endpoints after abort: %d", countEndpoints(ns))
	returned, took, stuck := closeNetstack(ns)
	t.Logf("RESULT aborted-first: returned=%v took=%v", returned, took)
	if !returned {
		t.Logf("stuck goroutine:\n%s", stuck)
	}
}
