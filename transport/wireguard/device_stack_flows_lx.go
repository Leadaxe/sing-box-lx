package wireguard

// lx: SPEC 020 (issue #75) — the count of live TCP flows of the userspace
// device, the precise "live flows" gate of the idle tick and of the build
// budget's eviction (Endpoint.ActiveTCPFlows).
//
// On 1.14 the gVisor stack kept this gauge (TCP.CurrentEstablished). The
// tun.Go stack of 1.15 keeps no such counter, so the device counts the TCP
// connections it hands out: one per successful dial, released by the first
// Close. A connection the far side has finished but the owner has not closed
// yet still counts, which errs on the side of keeping the endpoint awake.
// Connections a peer opens into the stack are not counted: they arrive through
// the endpoint's handler, and a listen_port endpoint never idle-suspends.

import (
	"sync/atomic"

	"github.com/sagernet/sing-tun"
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
