package route

// lx: SPEC 138, SPEC 186 — the seam between upstream's relay of a TCP
// connection and the two watches of ours that want to hear that one direction
// has finished: the round_robin watch of the group (conn_halfclose_lx.go) and
// the idle limit of a half-closed connection (conn_halfclose_idle_lx.go).
//
// The relay itself is upstream's. It closes the pair when the other side of a
// half-closed connection goes away; a peer that stays and is silent is left to
// the idle limit.

import (
	"context"
	"net"

	"github.com/sagernet/sing/common/bufio"
	N "github.com/sagernet/sing/common/network"
)

type lxConnRelay struct {
	*bufio.ConnRelay
	manager     *ConnectionManager
	ctx         context.Context
	source      net.Conn
	destination net.Conn
}

func (m *ConnectionManager) lxConnRelay(ctx context.Context, source net.Conn, destination net.Conn, onClose N.CloseHandlerFunc) *lxConnRelay {
	return &lxConnRelay{
		ConnRelay:   bufio.NewConnRelay(source, destination, onClose),
		manager:     m,
		ctx:         ctx,
		source:      source,
		destination: destination,
	}
}

// Finish is bufio.ConnRelay.Finish between the two notifications.
func (r *lxConnRelay) Finish(direction bool, err error) error {
	if err != nil {
		return r.ConnRelay.Finish(direction, err)
	}
	source, destination := r.source, r.destination
	if direction {
		source, destination = destination, source
	}
	_, isDuplex := N.UnwrapWriteCloser(destination)
	lxClientFinished(destination, isDuplex)
	err = r.ConnRelay.Finish(direction, nil)
	if err == nil {
		r.manager.lxHalfCloseArm(r.ctx, source, destination, direction, isDuplex)
	}
	return err
}
