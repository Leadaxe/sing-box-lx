package wireguard

// sing-box-lx SPEC 212 — the handshake of a node over another WireGuard node
// starts with IPv4.
//
// The transport sends an initiation to every address of the server's name, and
// the one that answers first carries the session. Over IPv6 the datagrams of a
// node with the MTU 1280 are 80 bytes too long for a tunnel with the MTU 1280
// below it. So here the first four initiations of a handshake go to the IPv4
// addresses alone, those that renew the keys included; from the fifth on, as
// before, to all. A session that did come up over IPv6 is asked for over IPv4 at
// the next handshake, and its data stays where it is until the answer comes.

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"time"

	wg "github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

const (
	// ipv4FirstInitiations is how many initiations go to IPv4 alone. A server may
	// be silent to one port of ours, and over a detour the port changes ahead of
	// the fourth one (healMinAttempts): IPv4 gets a try from there as well.
	ipv4FirstInitiations = healMinAttempts + 1
	// ipv4FirstCycle is how long the module keeps repeating one handshake. The
	// next one may follow at once, so the age is what tells it.
	ipv4FirstCycle = 90 * time.Second
)

// ipv4First is the rule for one peer.
type ipv4First struct {
	applies   func() bool // LinkOptions.IPv4First
	handshake wg.Endpoint // sends initiations past the address of the session

	access        sync.Mutex
	sent          int // unanswered initiations of this handshake
	began, latest time.Time
	active        bool // applies, asked at the last initiation
	narrow        bool // the initiation goes to IPv4 alone
	resolved      bool // the name was resolved for this initiation
	noChoice      bool // no IPv4 behind the name, or the order prefers IPv6
}

// newIPv4First puts the peer under the rule and returns the address its
// endpoints are made with. The lookup of the transport tells the peer by the
// name alone, so a second peer at the same name gets one of its own.
func (l *Link) newIPv4First(p *linkPeer, applies func() bool, reserved [3]byte) M.Socksaddr {
	address := p.address
	for i := 2; l.byName[address.Fqdn] != nil; i++ {
		address.Fqdn = p.address.Fqdn + "#" + strconv.Itoa(i)
	}
	if l.byName == nil {
		l.byName = make(map[string]*linkPeer)
	}
	l.byName[address.Fqdn] = p
	p.ipv4First = &ipv4First{applies: applies, handshake: l.Link.Endpoint(address, reserved)}
	return address
}

// lookupPeer is the lookup the transport asks.
func (l *Link) lookupPeer(ctx context.Context, name string) ([]netip.Addr, error) {
	if p := l.byName[name]; p != nil {
		return p.lookup(ctx)
	}
	return l.lookup(ctx, name)
}

// lookup returns the addresses the peer is to be reached at now, and notes them.
func (p *linkPeer) lookup(ctx context.Context) ([]netip.Addr, error) {
	addresses, err := p.link.lookup(ctx, p.address.Fqdn)
	if err != nil {
		return nil, err
	}
	if p.ipv4First != nil {
		addresses = p.ipv4First.choose(addresses)
		p.noteResolved(addresses)
	}
	return addresses, nil
}

func (p *linkPeer) noteResolved(addresses []netip.Addr) {
	unmapped := common.Map(addresses, netip.Addr.Unmap)
	p.resolved.Store(&unmapped)
}

// restart begins the count anew: a session has come up, or the socket is in
// another network, or the node has woken up.
func (f *ipv4First) restart() {
	if f == nil {
		return
	}
	f.access.Lock()
	f.sent = 0
	f.access.Unlock()
}

// begin comes ahead of an initiation.
func (f *ipv4First) begin(now time.Time, pause time.Duration) {
	active := f.applies()
	f.access.Lock()
	defer f.access.Unlock()
	if now.Sub(f.latest) > pause || now.Sub(f.began) >= ipv4FirstCycle {
		f.sent = 0
	}
	if f.sent == 0 {
		f.began = now
	}
	f.latest = now
	f.active, f.narrow, f.resolved = active, active && f.sent < ipv4FirstInitiations, false
}

// end counts the initiation, unless it has not left for want of an address.
func (f *ipv4First) end(err error) {
	f.access.Lock()
	defer f.access.Unlock()
	if err == nil || f.resolved {
		f.sent++
	}
}

func (f *ipv4First) choose(addresses []netip.Addr) []netip.Addr {
	is4 := func(address netip.Addr) bool { return address.Unmap().Is4() }
	inet4 := common.Filter(addresses, is4)
	f.access.Lock()
	defer f.access.Unlock()
	f.resolved = true
	// IPv4 stands first unless a strategy prefers IPv6. One seen only here is set
	// by a DNS rule.
	f.noChoice = len(inet4) == 0 || !is4(addresses[0])
	if !f.narrow || f.noChoice {
		return addresses
	}
	return inet4
}

// passes reports whether an initiation is to go past the address of the session.
func (f *ipv4First) passes(remote *netip.AddrPort) bool {
	if f == nil || remote == nil || !remote.Addr().Is6() {
		return false
	}
	f.access.Lock()
	defer f.access.Unlock()
	return f.active && !f.noChoice
}

// widen lets the initiation go to every address.
func (f *ipv4First) widen() (resolved bool) {
	f.access.Lock()
	defer f.access.Unlock()
	f.narrow = false
	return f.resolved
}

func (f *ipv4First) isNarrow() bool {
	f.access.Lock()
	defer f.access.Unlock()
	return f.narrow && !f.noChoice
}

// sendHandshake sends the burst and the initiation.
func (p *linkPeer) sendHandshake(packets []*buf.Buffer) error {
	send := func(endpoint wg.Endpoint, packets []*buf.Buffer) error {
		return endpoint.(handshakeSender).SendHandshake(packets)
	}
	f := p.ipv4First
	if f == nil {
		return send(p.inner, packets)
	}
	endpoint, passes := p.inner, f.passes(p.remote.Load())
	if passes {
		endpoint = f.handshake
	}
	if !passes && !f.isNarrow() {
		return send(endpoint, packets)
	}
	second := common.Map(packets, (*buf.Buffer).ToOwned)
	err := send(endpoint, packets)
	if err == nil || E.IsMulti(err, net.ErrClosed, context.Canceled) {
		buf.ReleaseMulti(second)
		return err
	}
	// It has not left. The name may be out of reach while the session is alive,
	// and the node below may have no IPv4 at all.
	resolved := f.widen()
	if !passes && (!resolved || errors.Is(err, context.DeadlineExceeded)) {
		buf.ReleaseMulti(second)
		return err
	}
	return send(p.inner, second)
}
