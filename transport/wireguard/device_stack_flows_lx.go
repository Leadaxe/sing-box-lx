package wireguard

// lx: SPEC 020 (issue #75) — the count of live TCP flows of the userspace
// device, the precise "live flows" gate of the idle tick and of the build
// budget's eviction (Endpoint.ActiveTCPFlows).
//
// On 1.14 the gVisor stack kept this gauge (TCP.CurrentEstablished). The
// tun.Go stack of 1.15 keeps no such counter, so the device counts the TCP
// connections that end in its stack: one per successful dial, released by the
// first Close, and one per connection a peer opens into the stack, released
// when the handler reports it closed. A connection the far side has finished
// but the owner has not closed yet still counts, which errs on the side of
// keeping the endpoint awake. Flows forwarded packet by packet (a tun flow
// routed to the endpoint at pre-match) never end in the stack and were not
// counted on 1.14 either.

import (
	"context"
	"net"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-tun"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type stackFlowsLx struct {
	established atomic.Int64
}

// track counts conn until its first Close.
func (f *stackFlowsLx) track(conn *tun.GoConn) *trackedGoConnLx {
	f.established.Add(1)
	return &trackedGoConnLx{GoConn: conn, flows: f}
}

// CurrentEstablished reports the number of TCP connections dialed through
// this device and not closed yet.
func (w *stackDevice) CurrentEstablished() uint64 {
	if established := w.flows.established.Load(); established > 0 {
		return uint64(established)
	}
	return 0
}

// trackedGoConnLx is a dialed connection of the device. It keeps every method
// of *tun.GoConn and exposes it as its upstream, the way tailcatConn does.
type trackedGoConnLx struct {
	*tun.GoConn
	flows  *stackFlowsLx
	closed atomic.Bool
}

func (c *trackedGoConnLx) Close() error {
	if !c.closed.Swap(true) {
		c.flows.established.Add(-1)
	}
	return c.GoConn.Close()
}

func (c *trackedGoConnLx) Upstream() any {
	return c.GoConn
}

// wrapHandler counts the TCP connections the stack accepts from a peer and
// hands to handler, until handler reports them closed.
func (f *stackFlowsLx) wrapHandler(handler tun.Handler) tun.Handler {
	if handler == nil {
		return nil
	}
	return &countingHandlerLx{Handler: handler, flows: f}
}

type countingHandlerLx struct {
	tun.Handler
	flows *stackFlowsLx
}

func (h *countingHandlerLx) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	h.flows.established.Add(1)
	var once sync.Once
	h.Handler.NewConnectionEx(ctx, conn, source, destination, func(err error) {
		once.Do(func() { h.flows.established.Add(-1) })
		if onClose != nil {
			onClose(err)
		}
	})
}
