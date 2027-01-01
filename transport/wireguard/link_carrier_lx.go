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
	"context"
	"net/netip"
	"sync"
	"time"

	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
)

// carrierGap is the least time between the initiation from the queue of the
// tunnel below and its repetition: a responder drops one within 20 ms.
const carrierGap = 100 * time.Millisecond

// sessionSignal counts the sessions of a peer and wakes those who wait for the
// next one.
type sessionSignal struct {
	access  sync.Mutex
	count   uint64
	latest  time.Time
	waiting chan struct{}
}

// current returns how many sessions there have been, when the last one came, and
// a channel that is closed by the next.
func (s *sessionSignal) current() (count uint64, latest time.Time, next <-chan struct{}) {
	s.access.Lock()
	defer s.access.Unlock()
	if s.waiting == nil {
		s.waiting = make(chan struct{})
	}
	return s.count, s.latest, s.waiting
}

func (s *sessionSignal) notify() {
	s.access.Lock()
	defer s.access.Unlock()
	s.count++
	s.latest = time.Now()
	if s.waiting != nil {
		close(s.waiting)
		s.waiting = nil
	}
}

// queuedInitiation is the last initiation of a peer written into a tunnel with no
// session, and the repetition that waits for it.
type queuedInitiation struct {
	access   sync.Mutex
	carrier  *linkPeer // the peer below, nil where the last one left at once
	sessions uint64    // sessionSignal.count of the carrier then
	held     *heldInitiation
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

// stopped reports that the link is down or about to be. The flags are set ahead of
// dropHeld, and both are looked at under queuedInitiation.access, so nothing is
// held past it.
func (l *Link) stopped() bool {
	return l.suspended.Load() || l.heal.closed.Load()
}

func (l *Link) dropHeld() {
	for _, p := range l.peers {
		p.queued.access.Lock()
		p.queued.drop()
		p.queued.access.Unlock()
	}
}

// carrierPeer is the peer of the tunnel below that takes the initiations, nil
// where the detour leads to something else or the address of the server is not
// known yet. It asks no DNS: a stop of the link waits for the send under way.
func (p *linkPeer) carrierPeer() *linkPeer {
	if p.link.carrier == nil || p.link.detour == nil {
		return nil
	}
	address := p.knownAddress()
	if !address.IsValid() {
		return nil
	}
	below := p.link.carrier()
	if below == nil {
		return nil
	}
	peer := below.device.Lookup(address)
	if peer == nil {
		return nil
	}
	return below.byKey[peer.PublicKey()]
}

// knownAddress is where the last initiation went, as far as that is known.
func (p *linkPeer) knownAddress() netip.Addr {
	remote := p.remote.Load()
	if remote != nil && !p.ipv4First.passes(remote) {
		return remote.Addr()
	}
	if resolved := p.resolved.Load(); resolved != nil && len(*resolved) > 0 {
		return (*resolved)[0]
	}
	if remote != nil {
		return remote.Addr()
	}
	return netip.Addr{}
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
	if p.link.carrier == nil || p.link.detour == nil {
		return false
	}
	carrier := p.carrierPeer()
	q := &p.queued
	q.access.Lock()
	defer q.access.Unlock()
	q.drop()
	if p.link.stopped() {
		packet.Release()
		return true
	}
	if carrier == nil || q.carrier != carrier {
		return false
	}
	// The channel first: a session that comes after it is not missed.
	sessions, latest, next := carrier.sessionUp.current()
	if sessions == q.sessions {
		if carrier.pending() {
			p.hold(packet, next, carrierGap)
			return true
		}
		// It has given up, or its session has come since the count was read.
		sessions, latest, _ = carrier.sessionUp.current()
		if sessions == q.sessions {
			return false
		}
	}
	wait := carrierGap - time.Since(latest)
	if wait <= 0 {
		return false
	}
	p.hold(packet, nil, wait)
	return true
}

// noteQueued remembers an initiation that has just been written to the tunnel
// below, if that one had no session for it. It comes after the send: the send is
// what wakes or builds the tunnel, and a wake in another network forgets the
// session that was there.
func (p *linkPeer) noteQueued() {
	if p.link.carrier == nil || p.link.detour == nil {
		return
	}
	carrier := p.carrierPeer()
	p.queued.access.Lock()
	defer p.queued.access.Unlock()
	p.queued.carrier = nil
	if carrier == nil {
		return
	}
	sessions, latest, _ := carrier.sessionUp.current()
	if !carrier.active() {
		p.queued.carrier, p.queued.sessions = carrier, sessions
	} else if sessions > 0 && time.Since(latest) < carrierGap { // it may have come during the send
		p.queued.carrier, p.queued.sessions = carrier, sessions-1
	}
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
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-timer.C:
		case <-held.dropped:
			return
		}
		p.queued.access.Lock()
		if p.queued.held != held {
			p.queued.access.Unlock()
			return
		}
		p.queued.held = nil
		if p.link.stopped() {
			p.queued.access.Unlock()
			packet.Release()
			return
		}
		p.queued.access.Unlock()
		err := p.sendInitiationNow(packet)
		if p.link.stopped() {
			// The guard of the burst may have opened a socket the stop has not seen.
			p.link.detour.reset()
		}
		if err != nil && !E.IsClosed(err) && !E.IsMulti(err, context.Canceled) { // not a timeout of the detour
			p.link.logger.Warn(E.Cause(err, "send handshake initiation"))
		}
	}()
}
