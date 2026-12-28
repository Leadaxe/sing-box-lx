package wireguard

// sing-box-lx SPEC 212 — the handshake of a node over another WireGuard node
// starts with IPv4.
//
// The device sends every initiation to the address of the session and to every
// address of the server's name, and the one that answers first carries the
// session. Over IPv6 the datagrams of a node with the MTU 1280 are 80 bytes too
// long for a tunnel with the MTU 1280 below it. So here the first two
// initiations of a handshake go to the IPv4 addresses alone, those that renew
// the keys included; from the third on, as before, to all. A session that did
// come up over IPv6 is asked for over IPv4 at the next handshake, and its data
// stays where it is until the answer comes.

import (
	"net"
	"net/netip"
	"slices"
	"sync"

	"github.com/sagernet/sing/common"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/wireguard-go/conn"
	"github.com/sagernet/wireguard-go/device"
)

// ipv4FirstInitiations is how many initiations go to IPv4 alone.
const ipv4FirstInitiations = 2

type ipv4First struct {
	applies func() bool // EndpointOptions.IPv4First
	access  sync.Mutex
	sent    map[device.NoisePublicKey]int // unanswered initiations of the handshake
}

// chooseIPv4First puts the peers with a server given by name under the rule.
func (e *Endpoint) chooseIPv4First(wgDevice *device.Device) {
	e.ipv4First = nil
	if e.options.IPv4First == nil {
		return
	}
	e.ipv4First = &ipv4First{applies: e.options.IPv4First, sent: make(map[device.NoisePublicKey]int)}
	wgDevice.SetHandshakeChoiceFunc(e.ipv4First.choose)
}

// restart begins the count anew: the socket is in another network.
func (f *ipv4First) restart() {
	if f == nil {
		return
	}
	f.access.Lock()
	clear(f.sent)
	f.access.Unlock()
}

// choose is device.HandshakeChoiceFunc.
func (f *ipv4First) choose(peer device.NoisePublicKey, attempt uint32, current conn.Endpoint, candidates []conn.Endpoint) []conn.Endpoint {
	if !f.applies() {
		return nil
	}
	f.access.Lock()
	if attempt == 0 {
		f.sent[peer] = 0
	}
	f.sent[peer]++
	sent := f.sent[peer]
	f.access.Unlock()
	is4 := func(endpoint conn.Endpoint) bool { return endpoint.DstIP().Unmap().Is4() }
	// Without a strategy IPv4 stands first. IPv6 there is a strategy the config
	// sets where it is not seen from here, in a DNS rule.
	if sent > ipv4FirstInitiations || !is4(candidates[0]) {
		return nil
	}
	chosen := common.Filter(candidates, is4)
	if current != nil && is4(current) && !slices.ContainsFunc(chosen, func(endpoint conn.Endpoint) bool {
		return endpoint.DstToString() == current.DstToString()
	}) {
		chosen = append(chosen, current)
	}
	return chosen
}

// otherFamily reports whether destination is an IPv6 address and the socket is
// bound to an IPv4 one: the socket of a server given by name is opened for IPv4.
func otherFamily(socket net.PacketConn, destination netip.AddrPort) bool {
	local := M.SocksaddrFromNet(socket.LocalAddr()).Unwrap()
	return local.IsIPv4() && !local.Addr.IsUnspecified() && destination.Addr().Unmap().Is6()
}
