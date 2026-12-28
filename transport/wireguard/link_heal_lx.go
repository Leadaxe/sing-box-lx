package wireguard

// sing-box-lx SPEC 041 — passive self-heal of a dead path: an expired NAT
// mapping or a poisoned DPI flow entry pins every retry of a handshake to the
// same dead 5-tuple until a manual reconnect. One action — reopen the socket,
// on a fresh port unless the config pins it, and send the initiation on the new
// one. A node without a session does it ahead of every repetition: a server that
// is silent to one port of ours may answer the next.
//
// That is not for a socket that others depend on or that cannot change: a
// configured port, a detour (a slow dial would never end), a live session of
// another peer. There, and for a live session of the peer itself, two triggers
// take over, and they share a debounce window with a third:
//
//	early   three initiations unanswered and no session worth protecting:
//	        about 15 s into the cycle;
//	late    the cycle is about to end unanswered while the old session still
//	        has valid keys;
//	nudge   the consumer reports that the device woke up (RebindIfSessionStale),
//	        without waiting for traffic.
//
// Nothing here starts a cycle for a peer nobody sends to: all but the nudge live
// in a running cycle, and that one starts with traffic or a keepalive. Zero cost
// while healthy: no timers and no goroutines.

import (
	"net"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
)

const (
	healMinAttempts = 3
	healLateAfter   = 75 * time.Second
	// healInterval is the debounce of all triggers: one rebind per length of
	// a handshake cycle.
	healInterval = 90 * time.Second
	// cyclePause is the silence between two initiations that ends a cycle,
	// longer with a longer rekey_timeout of AmneziaWG (Link.cyclePause).
	cyclePause = 30 * time.Second
)

type healState struct {
	freshPort bool
	closed    atomic.Bool
	last      atomic.Int64  // unix nanoseconds
	access    sync.Mutex    // one rebind at a time
	ports     atomic.Uint64 // how many times the link has left its port
	sending   atomic.Int32  // initiations on their way to the socket
}

func (h *healState) take() bool {
	if h.closed.Load() {
		return false
	}
	now, last := time.Now().UnixNano(), h.last.Load()
	return (last == 0 || now-last >= int64(healInterval)) && h.last.CompareAndSwap(last, now)
}

// handshakeCycle counts the unanswered initiations of a peer.
type handshakeCycle struct {
	access   sync.Mutex
	attempts int
	began    time.Time
	latest   time.Time
}

func (c *handshakeCycle) answered() {
	c.access.Lock()
	c.attempts = 0
	c.access.Unlock()
}

// next counts an initiation about to leave and returns how many went out
// unanswered before it, and since when.
func (c *handshakeCycle) next(now time.Time, pause time.Duration) (unanswered int, age time.Duration) {
	c.access.Lock()
	defer c.access.Unlock()
	if c.attempts == 0 || now.Sub(c.latest) > pause {
		c.attempts, c.began = 0, now
	}
	unanswered, age = c.attempts, now.Sub(c.began)
	c.attempts++
	c.latest = now
	return
}

// healBeforeInitiation reopens the socket when the path is proven dead. It
// takes the initiation over then: one sent on the old socket as well would
// make the peer answer to an address nobody listens on.
func (p *linkPeer) healBeforeInitiation(packet *buf.Buffer) bool {
	unanswered, age := p.cycle.next(time.Now(), p.link.cyclePause)
	// An initiation still waiting for the name of the server has not been left
	// unanswered, and another socket would begin the lookup anew.
	if unanswered > 0 && p.link.turnsPort() && p.link.heal.sending.Load() == 0 {
		if p.leftPort() {
			return false
		}
		go p.initiateFromFreshPort(packet)
		return true
	}
	if unanswered < healMinAttempts {
		return false
	}
	trigger := "early"
	if p.active() {
		if age < healLateAfter {
			return false
		}
		trigger = "late"
	}
	if !p.link.heal.take() {
		return false
	}
	// Not here: Rebind waits for a Suspend, and a Suspend for this send.
	go func() {
		if !p.link.rebind(trigger) {
			packet.Release()
			return
		}
		p.initiateRebound(packet)
	}()
	return true
}

// turnsPort reports whether every repetition goes out from another port.
func (l *Link) turnsPort() bool {
	return l.heal.freshPort && l.detour == nil && !slices.ContainsFunc(l.peers, func(p *linkPeer) bool {
		return p.active() || p.hasCookie()
	})
}

// receiveCookie notes the cookie of a server under load. It is good for the
// address and the port it came to, so the next initiation has to leave from
// there; the one after that is free again unless another cookie comes.
func (l *Link) receiveCookie(index uint32) {
	for _, p := range l.peers {
		if p.initiation.Load() == index {
			p.cookie.Store(time.Now().UnixNano())
		}
	}
}

// hasCookie reports whether the last initiation was answered with a cookie and
// the handshake may still be going on.
func (p *linkPeer) hasCookie() bool {
	return time.Now().UnixNano()-p.cookie.Load() < int64(p.link.cyclePause)
}

// leftPort reports whether the link has another port since the last initiation
// of the peer: the nudge or another peer without an answer has seen to it, and
// one more change would lose the answer to theirs.
func (p *linkPeer) leftPort() bool {
	return p.port.Load() != p.link.heal.ports.Load()
}

func (p *linkPeer) initiateFromFreshPort(packet *buf.Buffer) {
	l := p.link
	l.heal.access.Lock()
	// Asked again: a rebind or a session may have come in between.
	up := p.leftPort() || !l.turnsPort() || l.rebindLocked("retry")
	l.heal.access.Unlock()
	if !up {
		packet.Release()
		return
	}
	p.initiateRebound(packet)
}

func (p *linkPeer) initiateRebound(packet *buf.Buffer) {
	err := p.sendInitiation(packet)
	if err != nil && !E.IsClosedOrCanceled(err) && !E.IsMulti(err, net.ErrClosed) {
		p.link.logger.Debug(E.Cause(err, "send handshake initiation"))
	}
}

func (l *Link) rebind(trigger string) bool {
	l.heal.access.Lock()
	defer l.heal.access.Unlock()
	return l.rebindLocked(trigger)
}

// rebindLocked reports whether the link is up afterwards. It is not when it has been
// suspended or closed meanwhile: Rebind does nothing then, and a send would dial
// a detour socket nobody closes.
func (l *Link) rebindLocked(trigger string) bool {
	err := l.RebindFresh()
	if l.suspended.Load() || l.heal.closed.Load() {
		return false
	}
	if err != nil {
		err = E.Cause(err, "rebind for self-heal (trigger=", trigger, ")")
		if trigger == "retry" { // and the next repetition tries again
			l.logger.Debug(err)
		} else {
			l.logger.Error(err)
		}
		return false
	}
	l.heal.ports.Add(1)
	l.logger.Debug("rebound socket for self-heal (trigger=", trigger, ", fresh port=", l.heal.freshPort, ")")
	return true
}

// RebindIfSessionStale is the nudge: when a peer has no valid session the
// socket is reopened and every such peer starts a handshake on the new one. A
// healthy link is left alone. It does not wait for the rebind and reports
// whether one was started.
func (l *Link) RebindIfSessionStale() bool {
	var stale []*linkPeer
	for _, p := range l.peers {
		if !p.active() {
			stale = append(stale, p)
		}
	}
	if len(stale) == 0 || l.suspended.Load() || !l.heal.take() {
		return false
	}
	go func() {
		if !l.rebind("nudge") {
			return
		}
		l.newSocket()
		for _, p := range stale {
			// The keys are dead anyway, and an initiation that is out left on
			// the closed socket.
			if peer := l.device.Peer(p.publicKey); peer != nil && !peer.Active() {
				peer.Restart()
			}
		}
	}()
	return true
}
