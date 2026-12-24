package wireguard

// lx: SPEC 020 (issue #75) — the count of live TCP flows of the tunnel's stack,
// the precise "live flows" gate of the idle tick and of the build budget's
// eviction (ActiveTCPFlows).
//
// The stack keeps no such counter, so the endpoint counts the TCP connections
// that end in it: one per successful dial, released by the first Close, and one
// per connection a peer opens into the stack, released when the handler reports
// it closed. A connection the far side has finished but the owner has not
// closed yet still counts, which errs on the side of keeping the endpoint
// awake. Flows forwarded packet by packet (a tun flow routed to the endpoint at
// pre-match) never end in the stack and are not counted.

import (
	"context"
	"net"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-tun"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

type flowsLx struct {
	established atomic.Int64
}

func (f *flowsLx) count() uint64 {
	return uint64(max(0, f.established.Load()))
}

// flowsDialerLx counts the TCP connections dialed through it.
type flowsDialerLx struct {
	N.Dialer
	flows *flowsLx
}

func (d *flowsDialerLx) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, destination)
	if err != nil {
		return nil, err
	}
	tcpConn, isTCP := conn.(*tun.GoConn)
	if !isTCP {
		return conn, nil
	}
	d.flows.established.Add(1)
	return &trackedGoConnLx{GoConn: tcpConn, flows: d.flows}, nil
}

// trackedGoConnLx keeps every method of *tun.GoConn and exposes it as its
// upstream.
type trackedGoConnLx struct {
	*tun.GoConn
	flows  *flowsLx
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
func (f *flowsLx) wrapHandler(handler tun.Handler) tun.Handler {
	return &countingHandlerLx{Handler: handler, flows: f}
}

type countingHandlerLx struct {
	tun.Handler
	flows *flowsLx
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
