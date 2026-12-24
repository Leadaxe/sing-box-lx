package lxdatagram

import (
	"context"
	"sync/atomic"
)

// lx: SPEC 110 §15, G13 — a server that finishes the QUIC handshake and then
// refuses closes the connection long before youngConnWindow. That is its
// answer, not damage on the path, and lx.sniff_guard must not take it for one.

type dialedKey struct{}

// Dialed knows the connection a dialer of this package has opened with its
// context.
type Dialed struct {
	last atomic.Pointer[attemptConn]
}

// ContextWithDialed returns a context whose dials the Dialed follows.
func ContextWithDialed(ctx context.Context) (context.Context, *Dialed) {
	dialed := new(Dialed)
	return context.WithValue(ctx, dialedKey{}, dialed), dialed
}

func setDialed(ctx context.Context, conn *attemptConn) {
	if dialed, isSet := ctx.Value(dialedKey{}).(*Dialed); isSet {
		dialed.last.Store(conn)
	}
}

// HandshakePassed reports the attempt of the connection as a success, whenever
// the connection closes. Without a guarded connection it does nothing.
func (d *Dialed) HandshakePassed() {
	if conn := d.last.Load(); conn != nil {
		conn.report(true)
	}
}
