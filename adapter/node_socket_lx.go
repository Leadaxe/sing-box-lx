package adapter

// lx: SPEC 210 — the socket one node keeps open through another.
//
// A WG/AWG endpoint with a `detour` dials its UDP socket once and sends through
// it for hours, so nothing tells the endpoint below that it is in use: no dial,
// no TCP flow, and only a few bytes of keepalives and handshakes. The endpoint
// above therefore puts a NodeSocket into the context of that dial. Every WG/AWG
// endpoint the dial reaches, directly, through a group or below another proxy,
// counts it as open until the owner says it is closed, and does not fall asleep
// meanwhile.
//
// Only an owner that sleeps itself may use it: the endpoint below sleeps when
// the owner has closed the socket. A node that keeps its session for ever would
// keep the endpoint below awake for ever.

import (
	"context"
	"sync"
	"sync/atomic"
)

type nodeSocketKey struct{}

// NodeSocket is the socket of a node on its way through other nodes.
type NodeSocket struct {
	access   sync.Mutex
	closed   bool
	carriers []*atomic.Int32
}

// ContextWithNodeSocket marks ctx as the dial of a socket the caller keeps. The
// caller reports the end of the socket, or a failed dial, with Closed.
func ContextWithNodeSocket(ctx context.Context) (context.Context, *NodeSocket) {
	socket := new(NodeSocket)
	return context.WithValue(ctx, nodeSocketKey{}, socket), socket
}

// CarryNodeSocket counts the socket ctx dials in open until it is closed. It
// does nothing for any other dial, a nil ctx included. A DNS query made on the
// way (the address of a server) is not the socket.
func CarryNodeSocket(ctx context.Context, open *atomic.Int32) {
	if ctx == nil {
		return
	}
	socket, _ := ctx.Value(nodeSocketKey{}).(*NodeSocket)
	if socket == nil {
		return
	}
	if transport, _ := DNSTransportTagFromContext(ctx); transport != "" {
		return
	}
	socket.access.Lock()
	defer socket.access.Unlock()
	if socket.closed {
		return
	}
	socket.carriers = append(socket.carriers, open)
	open.Add(1)
}

// Closed ends the count everywhere. Idempotent and nil-safe.
func (s *NodeSocket) Closed() {
	if s == nil {
		return
	}
	s.access.Lock()
	defer s.access.Unlock()
	s.closed = true
	for _, open := range s.carriers {
		open.Add(-1)
	}
	s.carriers = nil
}
