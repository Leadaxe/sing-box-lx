//go:build with_tailscale

package tailscale_test

// lx: SPEC 178 on the 1.15 line. The close hang of the 1.14 line sat in the
// gVisor netstack of tailscale: the close wrote one RST per connected TCP
// endpoint into an outbound queue nobody read any more. The 1.15 tailscale
// runs its netstack on tun.Go and has no such queue, so the fix of the 1.14
// line is not ported. This test guards the state the hang needed: hundreds
// of TCP connections open inside the netstack of a running endpoint, then
// the close of the box under a time limit.

import (
	"context"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/tailscale/tailcfg"
	"github.com/sagernet/tailscale/types/netmap"
)

const (
	closeTestSelfLx        = "100.64.0.1"
	closeTestPortLx        = 8080
	closeTestConnectionsLx = 300
	closeTestLimitLx       = 10 * time.Second
	closeTestSetupLimitLx  = 60 * time.Second
)

// The node dials its own Tailscale address: netstack loops packets to a
// local address back into the stack, so each connection is two connected
// sides inside the same stack, with no peer and no network.
func TestCloseWithOpenNetstackConnections_LX(t *testing.T) {
	stand := newUDPStandLx(t, "1s")
	ns := stand.server.ExportNetstack()
	self := netip.MustParseAddr(closeTestSelfLx)
	ns.UpdateNetstackIPs(&netmap.NetworkMap{
		SelfNode: (&tailcfg.Node{Addresses: []netip.Prefix{netip.PrefixFrom(self, 32)}}).View(),
	})
	stack := ns.ExportIPStack()
	listener, err := stack.ListenTCP(netip.AddrPortFrom(self, closeTestPortLx))
	if err != nil {
		t.Fatal("listen: ", err)
	}
	accepted := make(chan struct{})
	go func() {
		defer close(accepted)
		for range closeTestConnectionsLx {
			_, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), closeTestSetupLimitLx)
	defer cancel()
	var (
		dials    sync.WaitGroup
		dialErr  error
		errFirst sync.Once
	)
	for range closeTestConnectionsLx {
		dials.Add(1)
		go func() {
			defer dials.Done()
			_, connErr := stack.DialTCP(ctx, self, netip.AddrPortFrom(self, closeTestPortLx))
			if connErr != nil {
				errFirst.Do(func() { dialErr = connErr })
			}
		}()
	}
	dials.Wait()
	if dialErr != nil {
		t.Fatal("dial: ", dialErr)
	}
	select {
	case <-accepted:
	case <-ctx.Done():
		t.Fatal("the listener did not accept every connection")
	}
	t.Logf("%d connections open inside the netstack", closeTestConnectionsLx)

	closed := make(chan error, 1)
	started := time.Now()
	go func() { closed <- stand.instance.Close() }()
	select {
	case <-closed:
		t.Logf("the box closed in %s", time.Since(started))
	case <-time.After(closeTestLimitLx):
		t.Fatalf("the box did not close in %s with %d connections open in the netstack", closeTestLimitLx, closeTestConnectionsLx)
	}
}
