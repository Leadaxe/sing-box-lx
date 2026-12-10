//go:build with_gvisor

package tailscale

import (
	"context"
	"fmt"
	"net/netip"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/gvisor/pkg/tcpip"
	"github.com/sagernet/gvisor/pkg/tcpip/adapters/gonet"
	"github.com/sagernet/gvisor/pkg/tcpip/network/ipv4"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/tailscale/ipn/store/mem"
	"github.com/sagernet/tailscale/net/tsdial"
	"github.com/sagernet/tailscale/net/tstun"
	"github.com/sagernet/tailscale/tailcfg"
	"github.com/sagernet/tailscale/tsd"
	"github.com/sagernet/tailscale/types/netmap"
	"github.com/sagernet/tailscale/wgengine"
	"github.com/sagernet/tailscale/wgengine/netstack"
)

// These tests build the netstack of tsnet the way tsnet.Server.start does,
// on a fake tun with no peers and no control server: nothing leaves the
// process. Only the close is bounded by closeLimitLx; building the state is
// slower under -race and has its own limits.

const (
	closeLimitLx        = 10 * time.Second
	closeTestSelfLx     = "100.64.0.1"
	closeTestPeerLx     = "100.64.0.2"
	closeTestPortLx     = 8080
	closeTestQueueLx    = 512 // newLinkEndpoint(512, ...) in netstack.Create
	closeTestSetupLimit = 60 * time.Second
)

// newCloseTestNetstackLx creates a netstack on a userspace engine with a fake
// tun. With start, Impl.Start runs and with it the queue reader (inject);
// without it the queue has no reader at all.
func newCloseTestNetstackLx(t *testing.T, logf func(format string, args ...any), start bool) *netstack.Impl {
	t.Helper()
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
	t.Cleanup(func() {
		// Bounded: a test that failed on a hung close must not hang here.
		done := make(chan struct{})
		go func() {
			engine.Close()
			sys.Bus.Get().Close()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Log("engine close did not return in 5s")
		}
	})
	ns, err := netstack.Create(logf, sys.Tun.Get(), engine, sys.MagicSock.Get(), dialer, sys.DNSManager.Get(), sys.ProxyMapper())
	if err != nil {
		t.Fatal("netstack: ", err)
	}
	sys.Set(ns)
	if start {
		err = ns.Start(nil)
		if err != nil {
			t.Fatal("netstack start: ", err)
		}
	}
	ns.UpdateNetstackIPs(&netmap.NetworkMap{
		SelfNode: (&tailcfg.Node{Addresses: []netip.Prefix{netip.MustParsePrefix(closeTestSelfLx + "/32")}}).View(),
	})
	return ns
}

func closeTestAddressLx(address string) tcpip.Address {
	return tcpip.AddrFrom4(netip.MustParseAddr(address).As4())
}

// openSelfConnectionsLx dials count TCP connections from the node to itself
// and returns once both sides of each are established. The queue reader loops
// self-addressed packets back into the stack, so each connection is two
// connected endpoints. The connections stay open.
func openSelfConnectionsLx(t *testing.T, ns *netstack.Impl, count int) {
	t.Helper()
	ipStack := ns.ExportIPStack()
	self := closeTestAddressLx(closeTestSelfLx)
	listener, err := gonet.ListenTCP(ipStack, tcpip.FullAddress{NIC: tun.DefaultNIC, Addr: self, Port: closeTestPortLx}, ipv4.ProtocolNumber)
	if err != nil {
		t.Fatal("listen: ", err)
	}
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		for range count {
			_, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), closeTestSetupLimit)
	defer cancel()
	for i := range count {
		_, err = gonet.DialTCPWithBind(ctx, ipStack,
			tcpip.FullAddress{NIC: tun.DefaultNIC, Addr: self},
			tcpip.FullAddress{NIC: tun.DefaultNIC, Addr: self, Port: closeTestPortLx},
			ipv4.ProtocolNumber)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
	}
	select {
	case <-accepted:
	case <-time.After(closeTestSetupLimit):
		t.Fatal("not all connections were accepted")
	}
}

// closeNetstackLx runs the workaround and Impl.Close, the order of
// Endpoint.closeServerLx, and fails the test if they do not return within
// closeLimitLx. On a hang the stuck goroutine is logged and left behind.
func closeNetstackLx(t *testing.T, ns *netstack.Impl) time.Duration {
	t.Helper()
	started := time.Now()
	done := make(chan struct{})
	go func() {
		closeNetstackQueueLx(ns)
		_ = ns.Close()
		close(done)
	}()
	select {
	case <-done:
		return time.Since(started)
	case <-time.After(closeLimitLx):
	}
	for _, goroutine := range goroutineStacksLx() {
		if strings.Contains(goroutine, "netstack.(*Impl).Close") {
			t.Logf("stuck close:\n%s", goroutine)
		}
	}
	t.Fatalf("netstack close did not return in %s", closeLimitLx)
	return 0
}

func goroutineStacksLx() []string {
	buffer := make([]byte, 16<<20)
	buffer = buffer[:runtime.Stack(buffer, true)]
	return strings.Split(string(buffer), "\n\n")
}

func countQueueWritersLx() int {
	var count int
	for _, goroutine := range goroutineStacksLx() {
		if strings.Contains(goroutine, "netstack.(*queue).Write") {
			count++
		}
	}
	return count
}

// The reader of the queue is alive and the connections need more RSTs than
// the queue holds: 300 connections, 600 connected endpoints. Without the
// workaround Impl.Close blocks on the RST that does not fit. The reader turns
// on the closed queue until Impl.Close cancels it; the turns are counted.
func TestCloseNetstackQueueReaderAlive_LX(t *testing.T) {
	var readerTurns atomic.Int64
	logf := func(format string, args ...any) {
		// The endpoint formats every line it gets from tsnet.
		message := fmt.Sprintf(format, args...)
		if strings.Contains(message, "ReadContext-for-write") {
			readerTurns.Add(1)
		}
	}
	ns := newCloseTestNetstackLx(t, logf, true)
	openSelfConnectionsLx(t, ns, 300)
	endpoints := len(ns.ExportIPStack().RegisteredEndpoints())
	if endpoints <= closeTestQueueLx {
		t.Fatalf("%d endpoints fit the queue of %d: the case does not test the hang", endpoints, closeTestQueueLx)
	}
	readerTurns.Store(0)
	took := closeNetstackLx(t, ns)
	t.Logf("%d endpoints, closed in %s, reader turns on the closed queue: %d", endpoints, took, readerTurns.Load())
}

// The hardest state: no reader at all (Impl.Start, which starts it, never
// ran), the queue is full and more writes are already blocked in it, each
// holding the lock of its TCP endpoint. The dials send their SYNs to a peer
// that does not exist; nothing reads them.
func TestCloseNetstackQueueFullNoReader_LX(t *testing.T) {
	ns := newCloseTestNetstackLx(t, func(string, ...any) {}, false)
	ipStack := ns.ExportIPStack()
	const dials = closeTestQueueLx + 88
	ctx := t.Context()
	var dialers sync.WaitGroup
	for range dials {
		dialers.Go(func() {
			conn, err := gonet.DialContextTCP(ctx, ipStack,
				tcpip.FullAddress{NIC: tun.DefaultNIC, Addr: closeTestAddressLx(closeTestPeerLx), Port: closeTestPortLx},
				ipv4.ProtocolNumber)
			if err == nil {
				conn.Close()
			}
		})
	}
	var writers int
	deadline := time.Now().Add(closeTestSetupLimit)
	for {
		writers = countQueueWritersLx()
		if writers > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if writers == 0 {
		t.Fatal("no write is blocked in the full queue: the case does not test the hang")
	}
	took := closeNetstackLx(t, ns)
	t.Logf("%d writes blocked in the full queue, closed in %s", writers, took)
	dialersDone := make(chan struct{})
	go func() {
		dialers.Wait()
		close(dialersDone)
	}()
	select {
	case <-dialersDone:
	case <-time.After(closeLimitLx):
		t.Fatalf("dials still blocked after close: %d writes in the queue", countQueueWritersLx())
	}
}

// A netstack that was never created (the start failed before tsnet made it)
// and a second close of the same netstack are both no-ops.
func TestCloseNetstackQueueAbsent_LX(t *testing.T) {
	closeNetstackQueueLx(nil)
	ns := newCloseTestNetstackLx(t, func(string, ...any) {}, true)
	closeNetstackQueueLx(ns)
	closeNetstackQueueLx(ns)
	closeNetstackLx(t, ns)
}
