package wireguard

// sing-box-lx SPEC 223 — a repeated initiation of a link over another WireGuard
// endpoint waits for the session of that one.
//
// A tunnel with no session yet keeps what is written to it and sends all of it at
// once when the handshake is done. An initiation of the link above waits there as
// well. Were it repeated meanwhile, both would leave together: the server answers
// the first and drops the second, which comes within 20 ms, and the answer is of
// no use, as the index of the first went with the repetition. Five more seconds
// of silence follow. So the repetition is kept here until the tunnel below is up
// and the first one is out of the way. The timers are left alone, and what has
// not left counts nowhere.

import (
	"sync"
	"time"

	"github.com/sagernet/sing/common/buf"
)

// carrierGap is the least time between the initiation from the queue of the
// tunnel below and its repetition: a responder drops one within 20 ms.
const carrierGap = 100 * time.Millisecond

// sessionSignal wakes those who wait for the next session of a peer.
type sessionSignal struct {
	access  sync.Mutex
	waiting chan struct{}
}

func (s *sessionSignal) next() <-chan struct{} {
	s.access.Lock()
	defer s.access.Unlock()
	if s.waiting == nil {
		s.waiting = make(chan struct{})
	}
	return s.waiting
}

func (s *sessionSignal) notify() {
	s.access.Lock()
	defer s.access.Unlock()
	if s.waiting != nil {
		close(s.waiting)
		s.waiting = nil
	}
}

// queuedInitiation is the last initiation of a peer written into a tunnel with no
// session, and the repetition that waits for it.
type queuedInitiation struct {
	access    sync.Mutex
	carrier   *linkPeer // the peer below, nil where the last one left at once
	handshake int64     // linkPeer.handshake of the carrier then
	held      *heldInitiation
}

type heldInitiation struct {
	packet  *buf.Buffer
	dropped chan struct{}
}

// drop forgets the repetition. Under access.
func (q *queuedInitiation) drop() {
	if q.held != nil {
		close(q.held.dropped)
		q.held.packet.Release()
		q.held = nil
	}
}

func (l *Link) dropHeld() {
	for _, p := range l.peers {
		p.queued.access.Lock()
		p.queued.drop()
		p.queued.access.Unlock()
	}
}

// carrierPeer is the peer of the tunnel below that takes the initiation, nil
// where the detour leads to something else.
func (p *linkPeer) carrierPeer() *linkPeer {
	if p.link.carrier == nil || p.link.detour == nil {
		return nil
	}
	below := p.link.carrier()
	if below == nil {
		return nil
	}
	peer := below.device.Lookup(p.destination(p.link.detour.ctx).Addr)
	if peer == nil {
		return nil
	}
	return below.byKey[peer.PublicKey()]
}

// pending reports whether what is written to the peer waits for a handshake. One
// that has given up has dropped its queue and needs a packet to start anew.
func (p *linkPeer) pending() bool {
	peer := p.link.device.Peer(p.publicKey)
	return peer != nil && peer.Pending()
}

// holdForCarrier takes the initiation over if it has to wait. An earlier one that
// still does is of no use any more.
func (p *linkPeer) holdForCarrier(packet *buf.Buffer) bool {
	carrier := p.carrierPeer()
	q := &p.queued
	q.access.Lock()
	defer q.access.Unlock()
	q.drop()
	if carrier == nil {
		q.carrier = nil
		return false
	}
	// The signal first: a session that comes after it is not missed.
	up := carrier.sessionUp.next()
	handshake := carrier.handshake.Load()
	var wait time.Duration
	if q.carrier == carrier {
		if handshake == q.handshake {
			if carrier.pending() {
				p.hold(packet, up, carrierGap)
				return true
			}
		} else if wait = carrierGap - time.Since(time.Unix(0, handshake)); wait > 0 {
			p.hold(packet, nil, min(wait, carrierGap))
			return true
		}
	}
	q.carrier, q.handshake = nil, 0
	if !carrier.active() {
		q.carrier, q.handshake = carrier, handshake
	}
	return false
}

// hold sends the packet a while after up, or after now if up is nil. Under
// access.
func (p *linkPeer) hold(packet *buf.Buffer, up <-chan struct{}, wait time.Duration) {
	held := &heldInitiation{packet: packet, dropped: make(chan struct{})}
	p.queued.held = held
	go func() {
		if up != nil {
			select {
			case <-up:
			case <-held.dropped:
				return
			}
		}
		select {
		case <-time.After(wait):
		case <-held.dropped:
			return
		}
		p.queued.access.Lock()
		if p.queued.held != held {
			p.queued.access.Unlock()
			return
		}
		p.queued.held = nil
		p.queued.access.Unlock()
		p.initiateRebound(packet)
	}()
}
