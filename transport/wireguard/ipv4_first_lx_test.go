//go:build with_gvisor && with_awg

package wireguard

// SPEC 212 — which addresses of the server the handshakes go to. The detour
// carries both families to one server, IPv4 with a delay, so whatever is asked over
// both comes up over IPv6: the server drops the second copy of an initiation.

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/wireguard-go/conn"
	"github.com/sagernet/wireguard-go/device"

	"github.com/stretchr/testify/require"
)

var (
	familyServer4 = netip.MustParseAddr("192.0.2.7")
	familyServer6 = netip.MustParseAddr("2001:db8::7")
)

const (
	familyPort           = 2408
	familyInitiationSize = 148
)

// familyDetour records the initiations by family, one digit each.
type familyDetour struct {
	N.Dialer
	server  netip.AddrPort
	access  sync.Mutex
	order   string
	silent4 bool // IPv4 datagrams are lost
	silent6 bool
	delay6  time.Duration // of the answers
	bound4  bool          // the socket is an IPv4 one, as that of a gVisor node is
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

func (d *familyDetour) lookup(string) ([]netip.Addr, error) {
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

func (d *familyDetour) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	c := &familyConn{detour: d, received: make(chan familyDatagram, 64), done: make(chan struct{})}
	for i := range c.sockets {
		socket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			return nil, err
		}
		c.sockets[i] = socket
		go c.read(i)
	}
	return c, nil
}

type familyDatagram struct {
	content []byte
	server  netip.Addr
}

// familyConn is one socket for the bind and one per family below.
type familyConn struct {
	detour   *familyDetour
	sockets  [2]*net.UDPConn
	received chan familyDatagram
	done     chan struct{}
	close    sync.Once
}

func (c *familyConn) read(index int) {
	buffer := make([]byte, 2048)
	for {
		n, err := c.sockets[index].Read(buffer)
		if err != nil {
			return
		}
		datagram := familyDatagram{append([]byte(nil), buffer[:n]...), familyServer6}
		if index == 0 {
			datagram.server = familyServer4
		} else {
			var delay time.Duration
			c.detour.set(func() { delay = c.detour.delay6 })
			time.Sleep(delay)
		}
		select {
		case c.received <- datagram:
		case <-c.done:
			return
		}
	}
}

func (c *familyConn) WriteTo(packet []byte, address net.Addr) (int, error) {
	select {
	case <-c.done:
		return 0, net.ErrClosed
	default:
	}
	index := 0
	if M.SocksaddrFromNet(address).Addr == familyServer6 {
		index = 1
	}
	var lost, refused bool
	c.detour.set(func() {
		refused = c.detour.bound4 && index == 1
		if len(packet) == familyInitiationSize && !refused {
			c.detour.order += [2]string{"4", "6"}[index]
		}
		lost = c.detour.silent4 && index == 0 || c.detour.silent6 && index == 1
	})
	if refused {
		return 0, errors.New("invalid endpoint state")
	}
	if lost {
		return len(packet), nil
	}
	if index == 0 {
		content := append([]byte(nil), packet...)
		time.AfterFunc(50*time.Millisecond, func() { c.sockets[0].WriteTo(content, net.UDPAddrFromAddrPort(c.detour.server)) })
		return len(packet), nil
	}
	return c.sockets[index].WriteTo(packet, net.UDPAddrFromAddrPort(c.detour.server))
}

func (c *familyConn) ReadFrom(packet []byte) (int, net.Addr, error) {
	select {
	case datagram := <-c.received:
		return copy(packet, datagram.content), net.UDPAddrFromAddrPort(netip.AddrPortFrom(datagram.server, familyPort)), nil
	case <-c.done:
		return 0, nil, net.ErrClosed
	}
}

func (c *familyConn) Close() error {
	c.close.Do(func() {
		close(c.done)
		for _, socket := range c.sockets {
			socket.Close()
		}
	})
	return nil
}

func (c *familyConn) LocalAddr() net.Addr              { return c.sockets[0].LocalAddr() }
func (c *familyConn) SetDeadline(time.Time) error      { return nil }
func (c *familyConn) SetReadDeadline(time.Time) error  { return nil }
func (c *familyConn) SetWriteDeadline(time.Time) error { return nil }

type familyNode struct {
	*Endpoint
	detour    *familyDetour
	serverKey device.NoisePublicKey
	packets   net.PacketConn
}

func newFamilyNode(t *testing.T, awg option.AmneziaWGOptions, applies func() bool, change func(d *familyDetour)) *familyNode {
	t.Helper()
	serverPrivate, serverPublic := newPeerStatusKey(t)
	clientPrivate, clientPublic := newPeerStatusKey(t)
	port := freeUDPPort(t)
	server := startPeerStatusEndpoint(t, EndpointOptions{
		Address:    []netip.Prefix{netip.MustParsePrefix("10.99.3.1/32")},
		PrivateKey: serverPrivate,
		ListenPort: port,
		Peers:      []PeerOptions{{PublicKey: clientPublic, AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.99.3.2/32")}}},
	})
	server.up.Wait() // an initiation to a server not up yet is lost, and repeated a second later
	detour := &familyDetour{server: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port)}
	if change != nil {
		change(detour)
	}
	awg.RekeyTimeout = "1"
	client, err := NewEndpoint(EndpointOptions{
		Context:     context.Background(),
		Logger:      logger.NOP(),
		Dialer:      detour,
		MTU:         1280,
		Address:     []netip.Prefix{netip.MustParsePrefix("10.99.3.2/32")},
		PrivateKey:  clientPrivate,
		ResolvePeer: detour.lookup,
		AmneziaWG:   awg,
		IPv4First:   applies,
		Peers: []PeerOptions{{
			Endpoint:   M.Socksaddr{Fqdn: "server.test", Port: familyPort},
			PublicKey:  serverPublic,
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.99.3.1/32")},
		}},
	})
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })
	require.NoError(t, client.Start())
	node := &familyNode{Endpoint: client, detour: detour}
	key, err := base64.StdEncoding.DecodeString(serverPublic)
	require.NoError(t, err)
	copy(node.serverKey[:], key)
	node.packets, err = client.ListenPacket(t.Context(), M.ParseSocksaddr("10.99.3.1:9"))
	require.NoError(t, err)
	t.Cleanup(func() { node.packets.Close() })
	return node
}

func (n *familyNode) write(t *testing.T) {
	t.Helper()
	_, err := n.packets.WriteTo([]byte("ping"), M.ParseSocksaddr("10.99.3.1:9").UDPAddr())
	require.NoError(t, err)
}

func (n *familyNode) lastHandshake() time.Time { return n.PeerStatuses()[0].LastHandshake }

// up starts the first handshake and returns the order of the initiations.
func (n *familyNode) up(t *testing.T) string {
	t.Helper()
	require.Eventually(t, func() bool {
		n.write(t) // again and again: the device comes up on its own, and drops what is early
		return !n.lastHandshake().IsZero()
	}, 15*time.Second, 50*time.Millisecond, "no handshake")
	return n.detour.take()
}

// request renews the keys of a live session.
func (n *familyNode) request(t *testing.T) (before time.Time) {
	t.Helper()
	time.Sleep(1100 * time.Millisecond) // the least time between two initiations
	n.detour.take()
	before = n.lastHandshake()
	require.NoError(t, n.loadDevice().LookupPeer(n.serverKey).SendHandshakeInitiation(false))
	return
}

func (n *familyNode) rekey(t *testing.T) string {
	t.Helper()
	n.awaitHandshake(t, n.request(t))
	return n.detour.take()
}

func (n *familyNode) awaitHandshake(t *testing.T, before time.Time) {
	t.Helper()
	require.Eventually(t, func() bool { return n.lastHandshake().After(before) }, 15*time.Second, 5*time.Millisecond, "no handshake")
}

func (n *familyNode) requireFamily(t *testing.T, server netip.Addr) {
	t.Helper()
	require.Eventually(t, func() bool {
		return n.PeerStatuses()[0].Endpoint == netip.AddrPortFrom(server, familyPort).String()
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
			require.Equal(t, "4", node.up(t))
			node.requireFamily(t, familyServer4)
			for range 5 {
				require.Equal(t, "4", node.rekey(t))
				node.requireFamily(t, familyServer4)
			}
		})
	}
}

// Where the rule does not hold, both families are asked at every handshake and
// the faster one wins: so it was for every node, and so it stays without a
// WireGuard node below or with a strategy for IPv6 in the config.
func TestIPv4FirstNotApplied(t *testing.T) {
	t.Parallel()
	for name, applies := range map[string]func() bool{"no rule": nil, "not over WireGuard": func() bool { return false }} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			node := newFamilyNode(t, option.AmneziaWGOptions{}, applies, nil)
			require.Equal(t, "46", node.up(t))
			node.requireFamily(t, familyServer6)
			require.Equal(t, "64", node.rekey(t))
			node.requireFamily(t, familyServer6)
		})
	}
}

func TestIPv4FirstOnlyIPv6(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, func(d *familyDetour) { d.only6 = true })
	require.Equal(t, "6", node.up(t))
	node.requireFamily(t, familyServer6)
	require.Equal(t, "6", node.rekey(t))
}

// The third initiation goes to all. The session over IPv6 is renewed the same
// way, its data stays with it meanwhile, and the first answer over IPv4 brings
// it back.
func TestIPv4FirstSilent(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, func(d *familyDetour) { d.silent4 = true })
	require.Equal(t, "4446", node.up(t))
	node.requireFamily(t, familyServer6)

	before := node.request(t)
	node.write(t)
	node.requireFamily(t, familyServer6)
	require.Equal(t, before, node.lastHandshake())
	node.awaitHandshake(t, before)
	require.Equal(t, "4464", node.detour.take()) // the third: the session first
	node.requireFamily(t, familyServer6)

	node.detour.set(func() { node.detour.silent4 = false })
	require.Equal(t, "4", node.rekey(t))
	node.requireFamily(t, familyServer4)
}

// The answer over IPv6 to an earlier initiation comes after the one over IPv4 to
// a later: it does not take the session.
func TestIPv4FirstLateIPv6Answer(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, nil)
	node.up(t)
	node.requireFamily(t, familyServer4)
	node.detour.set(func() { node.detour.silent4, node.detour.delay6 = true, 2500*time.Millisecond })
	before := node.request(t)
	require.Eventually(t, func() bool {
		var third bool
		node.detour.set(func() {
			third = strings.Contains(node.detour.order, "6")
			if third { // the server has it now; the next one reaches it over IPv4 alone
				node.detour.silent4, node.detour.silent6 = false, true
			}
		})
		return third
	}, 10*time.Second, time.Millisecond)
	node.awaitHandshake(t, before)
	node.requireFamily(t, familyServer4)
	handshake := node.lastHandshake()
	time.Sleep(3 * time.Second) // past the late answer
	require.Equal(t, handshake, node.lastHandshake())
	node.requireFamily(t, familyServer4)
	require.Equal(t, "4", node.rekey(t))
}

// Another network and a wake begin with IPv4 again.
func TestIPv4FirstNewSocket(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, always, func(d *familyDetour) { d.silent4 = true })
	node.up(t)
	node.requireFamily(t, familyServer6)
	node.detour.set(func() { node.detour.silent4 = false })
	require.NoError(t, node.BindUpdate())
	require.Equal(t, "4", node.rekey(t))
	node.requireFamily(t, familyServer4)

	node.Suspend()
	require.NoError(t, node.Resume())
	require.Equal(t, "4", node.up(t))
	node.requireFamily(t, familyServer4)
}

// The socket through a gVisor node is an IPv4 one. A write to IPv6 fails there
// and must not take the socket away from the answer over IPv4.
func TestIPv6WriteKeepsIPv4Socket(t *testing.T) {
	t.Parallel()
	node := newFamilyNode(t, option.AmneziaWGOptions{}, nil, func(d *familyDetour) { d.bound4 = true })
	require.Equal(t, "4", node.up(t))
	node.requireFamily(t, familyServer4)
}

func TestIPv4FirstChoice(t *testing.T) {
	t.Parallel()
	endpoint := func(address netip.Addr) conn.Endpoint { return remoteEndpoint(netip.AddrPortFrom(address, familyPort)) }
	inet4, inet6 := endpoint(familyServer4), endpoint(familyServer6)
	other4 := endpoint(netip.MustParseAddr("192.0.2.8"))
	both, first, second := []conn.Endpoint{inet4, inet6}, device.NoisePublicKey{1}, device.NoisePublicKey{2}
	rule := &ipv4First{applies: always, sent: make(map[device.NoisePublicKey]int)}
	require.Equal(t, []conn.Endpoint{inet4}, rule.choose(first, 0, nil, both))
	require.Equal(t, []conn.Endpoint{inet4}, rule.choose(first, 1, inet6, both))
	require.Nil(t, rule.choose(first, 2, inet6, both))
	require.Equal(t, []conn.Endpoint{inet4}, rule.choose(second, 0, inet4, both), "a count of its own")
	require.Equal(t, []conn.Endpoint{inet4}, rule.choose(first, 0, nil, both), "the next handshake")
	require.Equal(t, []conn.Endpoint{inet4, other4}, rule.choose(first, 0, other4, both), "the address of the session")
	rule.choose(first, 1, nil, both)
	rule.restart()
	require.Equal(t, []conn.Endpoint{inet4}, rule.choose(first, 2, nil, both), "another network")
	require.Nil(t, rule.choose(first, 0, nil, []conn.Endpoint{inet6, inet4}), "a strategy from a DNS rule")
}
