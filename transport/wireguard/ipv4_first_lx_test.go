//go:build with_awg

package wireguard

// SPEC 212 — which addresses of the server the handshakes go to. The detour
// carries both families to one reference peer, IPv4 with a delay, so whatever is
// asked over both comes up over IPv6: the peer drops the second copy of an
// initiation.

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

var (
	familyServer4 = netip.MustParseAddr("192.0.2.7")
	familyServer6 = netip.MustParseAddr("2001:db8::7")
)

const familyPort = 2408

// familyDetour records the initiations by family, one digit each.
type familyDetour struct {
	N.Dialer
	server  netip.AddrPort
	access  sync.Mutex
	order   string
	silent4 bool // IPv4 datagrams are lost
	silent6 bool
	mute4   int           // the first sockets for IPv4 the server never answers
	delay6  time.Duration // of the answers
	no4     bool          // the node below has no IPv4
	noName  bool
	only6   bool
}

func (d *familyDetour) set(change func()) {
	d.access.Lock()
	defer d.access.Unlock()
	change()
}

// take returns what has gone out since the last call.
func (d *familyDetour) take() (order string) {
	d.set(func() { order, d.order = d.order, "" })
	return
}

func (d *familyDetour) lookup(context.Context, string) ([]netip.Addr, error) {
	d.access.Lock()
	defer d.access.Unlock()
	switch {
	case d.noName:
		return nil, errors.New("no answer from the DNS server")
	case d.only6:
		return []netip.Addr{familyServer6}, nil
	}
	return []netip.Addr{familyServer4, familyServer6}, nil
}

func (d *familyDetour) ListenPacket(_ context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	var no4, mute bool
	d.set(func() {
		no4 = d.no4
		if destination.IsIPv4() && d.mute4 > 0 {
			d.mute4--
			mute = true
		}
	})
	if no4 && destination.IsIPv4() {
		return nil, errors.New("missing IPv4 local address")
	}
	socket, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(loopback4, 0)))
	if err != nil {
		return nil, err
	}
	return &familyConn{PacketConn: socket, detour: d, is6: destination.IsIPv6(), mute: mute}, nil
}

type familyConn struct {
	net.PacketConn
	detour *familyDetour
	is6    bool
	mute   bool
}

func (c *familyConn) WriteTo(packet []byte, address net.Addr) (int, error) {
	if c.is6 != (M.SocksaddrFromNet(address).Addr == familyServer6) {
		return 0, errors.New("another address family")
	}
	var lost bool
	c.detour.set(func() {
		if len(packet) == initiationSize {
			if c.is6 {
				c.detour.order += "6"
			} else {
				c.detour.order += "4"
			}
		}
		lost = c.mute || c.detour.silent4 && !c.is6 || c.detour.silent6 && c.is6
	})
	if lost {
		return len(packet), nil
	}
	if !c.is6 {
		content := append([]byte(nil), packet...)
		time.AfterFunc(50*time.Millisecond, func() { c.PacketConn.WriteTo(content, net.UDPAddrFromAddrPort(c.detour.server)) })
		return len(packet), nil
	}
	return c.PacketConn.WriteTo(packet, net.UDPAddrFromAddrPort(c.detour.server))
}

func (c *familyConn) ReadFrom(packet []byte) (int, net.Addr, error) {
	n, _, err := c.PacketConn.ReadFrom(packet)
	server := familyServer6
	if !c.is6 {
		server = familyServer4
	} else {
		var delay time.Duration
		c.detour.set(func() { delay = c.detour.delay6 })
		time.Sleep(delay)
	}
	return n, net.UDPAddrFromAddrPort(netip.AddrPortFrom(server, familyPort)), err
}

type familyNode struct {
	*linkNode
	detour    *familyDetour
	reference *referencePeer
	packets   int
}

func newFamilyNode(t *testing.T, awg option.AmneziaWGOptions, applies func() bool, change func(d *familyDetour)) *familyNode {
	t.Helper()
	own, other := newKeyPair(t), newKeyPair(t)
	reference := newReferencePeer(t, other, own.public, option.AmneziaWGOptions{})
	detour := &familyDetour{server: netip.AddrPortFrom(loopback4, reference.port)}
	if change != nil {
		change(detour)
	}
	awg.RekeyTimeout = "1"
	node := newLinkNode(t, own, other.public, nodeOptions{
		awg: awg, server: M.Socksaddr{Fqdn: "server.test", Port: familyPort},
		detour: detour, lookup: detour.lookup, ipv4First: applies,
	})
	return &familyNode{linkNode: node, detour: detour, reference: reference}
}

func (n *familyNode) pass(t *testing.T) {
	t.Helper()
	n.packets++
	packet := ip6Packet(testLocalIP, testRemoteIP, n.packets)
	n.write(t, packet)
	requirePacket(t, n.reference.received, packet, 10*time.Second)
}

// rekey renews the keys and returns the order of the initiations.
func (n *familyNode) rekey(t *testing.T) string {
	t.Helper()
	n.detour.take()
	before := n.link.PeerStatuses()[0].LastHandshake
	require.True(t, n.device.Peer(n.remote).RequestHandshake())
	n.awaitHandshake(t, before)
	return n.detour.take()
}

func (n *familyNode) awaitHandshake(t *testing.T, before time.Time) {
	t.Helper()
	require.Eventually(t, func() bool {
		return n.link.PeerStatuses()[0].LastHandshake.After(before)
	}, 15*time.Second, 5*time.Millisecond, "no handshake")
}

func (n *familyNode) requireFamily(t *testing.T, server netip.Addr) {
	t.Helper()
	require.Eventually(t, func() bool {
		return n.link.PeerStatuses()[0].Endpoint == netip.AddrPortFrom(server, familyPort).String()
	}, 5*time.Second, 5*time.Millisecond, "the session is not at %v", server)
}

func always() bool { return true }

func TestIPv4First(t *testing.T) {
	t.Parallel()
	for name, awg := range map[string]option.AmneziaWGOptions{
		"wireguard": {},
		"amneziawg": {Jc: 2, Jmin: 1, Jmax: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			node := newFamilyNode(t, awg, always, nil)
			node.pass(t)
			node.requireFamily(t, familyServer4)
			require.Equal(t, "4", node.detour.take())
			for range 5 {
				require.Equal(t, "4", node.rekey(t))
				node.pass(t)
				node.requireFamily(t, familyServer4)
			}
		})
	}
}

// Where the rule does not hold, both families are asked and the faster one wins:
// so it was for every node, and so it stays without a WireGuard node below or
// with a strategy for IPv6 in the config.
func TestIPv4FirstNotApplied(t *testing.T) {
	t.Parallel()
	for name, applies := range map[string]func() bool{"no rule": nil, "not over WireGuard": func() bool { return false }} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			node := newFamilyNode(t, option.AmneziaWGOptions{}, applies, nil)
			node.pass(t)
			node.requireFamily(t, familyServer6)
			require.Equal(t, "46", node.detour.take())
			require.Equal(t, "6", node.rekey(t))
		})
	}
}

func TestIPv4FirstOnlyIPv6(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, func(d *familyDetour) { d.only6 = true })
	node.pass(t)
	node.requireFamily(t, familyServer6)
	require.Equal(t, "6", node.detour.take())
	require.Equal(t, "6", node.rekey(t))
}

// The fifth initiation goes to all. The session over IPv6 is renewed the same
// way, its data does not wait for that, and the first answer over IPv4 brings it
// back.
func TestIPv4FirstSilent(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, func(d *familyDetour) { d.silent4 = true })
	node.pass(t)
	node.requireFamily(t, familyServer6)
	require.Equal(t, "444446", node.detour.take())

	before := node.link.PeerStatuses()[0].LastHandshake
	require.True(t, node.device.Peer(node.remote).RequestHandshake())
	require.Eventually(t, func() bool {
		var order string
		node.detour.set(func() { order = node.detour.order })
		return order != ""
	}, 5*time.Second, time.Millisecond)
	require.Equal(t, before, node.link.PeerStatuses()[0].LastHandshake)
	node.pass(t)
	require.Equal(t, before, node.link.PeerStatuses()[0].LastHandshake, "the data waited for the handshake")
	node.awaitHandshake(t, before)
	require.Equal(t, "444446", node.detour.take())
	node.pass(t)
	node.requireFamily(t, familyServer6)

	node.detour.set(func() { node.detour.silent4 = false })
	require.Equal(t, "4", node.rekey(t))
	node.requireFamily(t, familyServer4)
	node.pass(t)
	node.requireFamily(t, familyServer4)
}

// The answer over IPv6 to an earlier initiation comes after the one over IPv4 to
// a later: it does not take the session.
func TestIPv4FirstLateIPv6Answer(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, nil)
	node.pass(t)
	node.requireFamily(t, familyServer4)
	node.detour.set(func() { node.detour.silent4, node.detour.delay6 = true, 2500*time.Millisecond })
	node.detour.take()
	before := node.link.PeerStatuses()[0].LastHandshake
	require.True(t, node.device.Peer(node.remote).RequestHandshake())
	require.Eventually(t, func() bool {
		var fifth bool
		node.detour.set(func() {
			fifth = strings.Contains(node.detour.order, "6")
			if fifth { // the server has it now; the next one reaches it over IPv4 alone
				node.detour.silent4, node.detour.silent6 = false, true
			}
		})
		return fifth
	}, 10*time.Second, time.Millisecond)
	node.awaitHandshake(t, before)
	node.requireFamily(t, familyServer4)
	handshake := node.link.PeerStatuses()[0].LastHandshake
	time.Sleep(3 * time.Second) // past the late answer
	require.Equal(t, handshake, node.link.PeerStatuses()[0].LastHandshake)
	node.requireFamily(t, familyServer4)
	require.Equal(t, "4", node.rekey(t))
}

// The server is silent to the first port and answers the second, which the
// fourth initiation leaves from. IPv6 answers all along and is not asked.
func TestIPv4FirstSilentPort(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, func(d *familyDetour) { d.mute4 = 1 })
	node.pass(t)
	node.requireFamily(t, familyServer4)
	require.Equal(t, "4444", node.detour.take())
}

// A node below without IPv4 costs no wait: the initiation cannot leave.
func TestIPv4FirstNoIPv4Below(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, func(d *familyDetour) { d.no4 = true })
	node.pass(t)
	node.requireFamily(t, familyServer6)
	require.Equal(t, "6", node.detour.take())
	require.Equal(t, "6", node.rekey(t))
}

// The DNS server may be out of reach while the session is alive.
func TestIPv4FirstNoName(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, func(d *familyDetour) { d.no4 = true })
	node.pass(t)
	node.requireFamily(t, familyServer6)
	node.detour.set(func() { node.detour.noName, node.detour.no4 = true, false })
	time.Sleep(2100 * time.Millisecond) // the memory of the lookup
	require.Equal(t, "6", node.rekey(t))
	node.detour.set(func() { node.detour.noName = false })
	require.Equal(t, "4", node.rekey(t))
	node.requireFamily(t, familyServer4)
}

// Another network and a wake begin with IPv4 again.
func TestIPv4FirstNewSocket(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, func(d *familyDetour) { d.silent4 = true })
	node.pass(t)
	node.requireFamily(t, familyServer6)
	node.detour.set(func() { node.detour.silent4 = false })
	for name, reopen := range map[string]func() error{
		"network": node.link.Rebind,
		"sleep": func() error {
			node.link.Suspend()
			node.link.DropSessions()
			return node.link.Start()
		},
	} {
		node.detour.take()
		before := node.link.PeerStatuses()[0].LastHandshake
		require.NoError(t, reopen(), name)
		node.write(t, ip6Packet(testLocalIP, testRemoteIP, 1))
		node.awaitHandshake(t, before)
		require.Equal(t, "", strings.Trim(node.detour.take(), "4"), name)
		node.requireFamily(t, familyServer4)
	}
}

// Two peers at one name keep a count each.
func TestIPv4FirstSameName(t *testing.T) {
	t.Parallel()
	server := M.Socksaddr{Fqdn: "server.test", Port: familyPort}
	detour := &familyDetour{silent4: true, server: netip.AddrPortFrom(loopback4, freeUDPPort(t))}
	node := newLinkNode(t, newKeyPair(t), newKeyPair(t).public, nodeOptions{
		server: server, second: &secondPeer{newKeyPair(t).public, server},
		detour: detour, lookup: detour.lookup, ipv4First: always,
	})
	first, second := node.link.peers[0], node.link.peers[1]
	addresses := func(p *linkPeer) int {
		p.ipv4First.begin(time.Now(), time.Minute)
		defer p.ipv4First.end(nil)
		result, err := p.lookup(t.Context())
		require.NoError(t, err)
		return len(result)
	}
	require.Equal(t, []int{1, 1, 1, 1, 2}, []int{addresses(first), addresses(first), addresses(first), addresses(first), addresses(first)})
	require.Equal(t, 1, addresses(second))
	require.Equal(t, 2, addresses(first))
	first.ipv4First.restart()
	require.Equal(t, 1, addresses(first))
}

// An order that begins with IPv6 is a strategy from a DNS rule.
func TestIPv4FirstPrefersIPv6(t *testing.T) {
	t.Parallel()
	rule := &ipv4First{applies: always}
	rule.begin(time.Now(), time.Minute)
	both := []netip.Addr{familyServer6, familyServer4}
	require.Equal(t, both, rule.choose(both))
	remote := netip.AddrPortFrom(familyServer6, familyPort)
	require.False(t, rule.passes(&remote))
}

// The repetitions of one handshake end after 90 seconds; the next handshake may
// begin right after.
func TestIPv4FirstCycle(t *testing.T) {
	t.Parallel()
	rule := &ipv4First{applies: always}
	start := time.Now()
	var narrow string
	for after := time.Duration(0); after < 100*time.Second; after += 5 * time.Second {
		rule.begin(start.Add(after), 30*time.Second)
		if rule.isNarrow() {
			narrow += "4"
		} else {
			narrow += "a"
		}
		rule.end(nil)
	}
	require.Equal(t, "4444"+strings.Repeat("a", 14)+"44", narrow)
	rule.begin(start.Add(200*time.Second), 30*time.Second)
	require.True(t, rule.isNarrow())
	rule.end(errors.New("the name was not resolved"))
	require.Zero(t, rule.sent)
}
