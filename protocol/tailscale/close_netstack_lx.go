//go:build with_gvisor

package tailscale

// lx: SPEC 178 — closing the endpoint does not hang in the tsnet netstack.
//
// netstack.Impl.Close of tailscale v1.102.1 cancels the only reader of the
// outbound queue of its link endpoint (512 packets), then closes the gVisor
// stack, which aborts every TCP endpoint and writes one RST per endpoint into
// that queue with a blocking send. The queue is closed only after that, in
// Stack.Wait. With more packets than free slots, the next write blocks
// forever, and so do Impl.Close, tsnet.Server.Close and the close of the box.
//
// The NIC is removed before tsnet.Server.Close: gVisor closes the link
// endpoint, the queue wakes the writes already blocked in it and refuses new
// ones, and the aborts of Stack.Close fail at once: the NIC is disabled on
// removal, so Route.WritePacket returns an error before the queue.
// Nothing leaves the node that would have left it before: with the reader
// cancelled, those RSTs never reached the peers. DisableNIC is not enough:
// it stops new writes but does not wake a blocked one, which holds the lock
// of its TCP endpoint that Stack.Close then waits on.
//
// Until tsnet cancels the reader, the reader wakes on the closed queue and
// loops, logging "ReadContext-for-write" at trace level on each turn. The
// window is the first steps of tsnet.Server.close, up to netstack.Close.
//
// Tailscale fixed the order itself in tailscale/tailscale 3c0508fa2
// (2026-10-13, "avoid deadlocks on full outbound queues"): Impl.Close closes
// the link endpoint before the aborts. This file takes the same step from
// outside, for the pin of the 1.14 line, which predates that commit. Drop it
// when the pinned tailscale has that commit, or with the move to the 1.15
// line: its tailscale has no gVisor netstack and no such queue.

import (
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/tailscale/wgengine/netstack"
)

// closeServerLx closes the tsnet server after closing the outbound queue of
// its netstack.
func (t *Endpoint) closeServerLx() error {
	closeNetstackQueueLx(t.server.ExportNetstack())
	return t.server.Close()
}

// closeNetstackQueueLx removes the NIC of a tsnet netstack, which closes its
// outbound queue. A netstack that was never created is skipped; a NIC that is
// already gone (a second close) is not an error.
func closeNetstackQueueLx(ns *netstack.Impl) {
	if ns == nil {
		return
	}
	ipStack := ns.ExportIPStack()
	if ipStack == nil {
		return
	}
	_ = ipStack.RemoveNIC(tun.DefaultNIC)
}
