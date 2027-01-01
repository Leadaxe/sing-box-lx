package wireguard

// The link between the WireGuard module and its UDP socket (sing-box-lx SPEC
// 155). The module, the socket and their life cycle are upstream's; the layer
// here sees every datagram on both ways and carries what is ours:
//
//   - AmneziaWG (awg_layer.go), the masquerade burst ahead of a handshake and
//     the sniff decoy ahead of the burst (handshake_burst_lx.go);
//   - the status of the peers: traffic, last handshake, address (SPEC 114, 145);
//   - the self-heal of a dead path (link_heal_lx.go, SPEC 041) and WARP's
//     refusal of a roamed session (link_refusal_lx.go, SPEC 195);
//   - the packets of the official WARP client (warp_format_lx.go, SPEC 211);
//   - IPv4 first over another WireGuard node (ipv4_first_lx.go, SPEC 212);
//   - the detour socket: a bounded dial and the path it is on (SPEC 060, 071).
//
// Nothing here blocks the module: Authenticated runs under the lock of the
// peer, Receive on the goroutine of the socket.

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	mrand "math/rand/v2"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	wg "github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing-wireguard/udp"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

const (
	kindInitiation = 1
	kindResponse   = 2
	kindCookie     = 3
	kindTransport  = 4

	initiationSize      = 148
	responseSize        = 92
	cookieReplySize     = 64
	transportHeaderSize = 16
	transportOverhead   = transportHeaderSize + 16

	// defaultPathWindow is the longest datagram a path is assumed to carry
	// before a longer one has been seen on it (AWG 3.x).
	defaultPathWindow = 500
)

// handshakeSizes are the sizes of the handshake messages by kind.
var handshakeSizes = [4]int{0, initiationSize, responseSize, cookieReplySize}

// AmneziaWG is the obfuscation of one endpoint; nil is plain WireGuard.
type AmneziaWG = awgLayer

// NewAmneziaWG checks the AmneziaWG options. It returns nil without any.
func NewAmneziaWG(options option.AmneziaWGOptions, logger log.ContextLogger) (*AmneziaWG, error) {
	layer, err := newAWGLayer(options, logger)
	if err != nil {
		return nil, err
	}
	warnAWGSizes(options, logger)
	return layer, nil
}

// Keepalive returns the bounds of persistent_keepalive_interval.
func Keepalive(interval option.AWGRange) (shortest, longest time.Duration, err error) {
	return awgKeepalive(interval)
}

// MTU is the MTU of the tunnel with the padding s4 taken into account.
func MTU(mtu uint32, options option.AmneziaWGOptions, logger log.ContextLogger) uint32 {
	return awgMTU(mtu, options.S4, logger)
}

type LinkOptions struct {
	Context   context.Context
	Logger    log.ContextLogger
	Tag       string
	AmneziaWG *AmneziaWG
	UDP       udp.Options
	Port      uint16
	// Detour carries the datagrams instead of a socket of our own.
	Detour N.Dialer
	// WARP: the packets of the official WARP client (SPEC 211).
	WARP bool
	// Dials is the gate of the dials through Detour (SPEC 210).
	Dials *adapter.SocketDialGate
	// IPv4First, if set, is asked ahead of every handshake with a server given by
	// name whether it starts with the IPv4 addresses (SPEC 212).
	IPv4First func() bool
	// Carrier, if set, returns the link of the WireGuard endpoint the detour leads
	// to now, nil where it leads to something else (SPEC 223).
	Carrier func() *Link
}

// Link is udp.Link with the layer in between.
type Link struct {
	*udp.Link[struct{}]
	logger     log.ContextLogger
	device     *wg.Device[struct{}]
	awg        *awgLayer
	warp       bool // SPEC 211
	mtu        int
	detour     *detourDialer
	guard      func(burst [][]byte) [][]byte
	lookup     func(ctx context.Context, domain string) ([]netip.Addr, error)
	peers      []*linkPeer
	byKey      map[[32]byte]*linkPeer
	byName     map[string]*linkPeer // the ones under ipv4First
	ipv4First  func() bool
	carrier    func() *Link // SPEC 223
	reserved   []*linkPeer  // the ones with reserved bytes of Cloudflare WARP
	heal       healState
	cyclePause time.Duration
	session    atomic.Pointer[time.Time] // start of the current session (SPEC 145)
	suspended  atomic.Bool
}

// ApplyOptions puts AmneziaWG into the options the device is made with. The
// packets are padded by the link the device gets later.
func ApplyOptions(options *wg.Options[struct{}], layer *AmneziaWG, link func() *Link) {
	if layer == nil {
		return
	}
	layer.apply(options)
	if layer.padsContent() {
		pad := func(peer *wg.Peer[struct{}], packet *buf.Buffer) {
			if p := link().byKey[peer.PublicKey()]; p != nil {
				layer.padContent(packet, int(p.window.Load()))
			}
		}
		options.PrepareKeepalive = pad
		options.PrepareOutbound = func(peer *wg.Peer[struct{}], packet *buf.Buffer, _ bool) wg.Verdict {
			pad(peer, packet)
			return wg.Send
		}
	}
}

func NewLink(device *wg.Device[struct{}], mtu int, options LinkOptions) *Link {
	l := &Link{
		logger:     options.Logger,
		device:     device,
		awg:        options.AmneziaWG,
		warp:       options.WARP,
		mtu:        mtu,
		byKey:      make(map[[32]byte]*linkPeer),
		ipv4First:  options.IPv4First,
		carrier:    options.Carrier,
		cyclePause: max(cyclePause, 3*options.AmneziaWG.longestRekeyTimeout()),
	}
	l.session.Store(new(time.Time))
	l.lookup = memoLookup(options.UDP.Lookup, l.resolved)
	if l.lookup != nil {
		options.UDP.Lookup = l.lookupPeer
	}
	options.UDP.Device = (*linkDevice)(l)
	path := func(M.Socksaddr) (lxsniffguard.Path, any, error) { return lxsniffguard.Path{Direct: true}, nil, nil }
	if options.Detour != nil {
		l.detour = &detourDialer{Dialer: options.Detour, ctx: options.Context, dials: options.Dials}
		path = l.detour.path
		options.UDP.UDPDetour = l.detour
	} else {
		tuning := service.PtrFromContext[option.LXResolved](options.Context).WGOrZero()
		options.UDP.Connected = tuning.ConnectedSocket // SPEC 160
	}
	l.Link = udp.NewLink(options.Context, device, options.UDP, options.Port)
	l.heal.freshPort = options.Port == 0
	if l.awg != nil {
		l.guard = newHandshakeBurstFilter(lxsniffguard.FromContext(options.Context).Node(options.Tag), func() (lxsniffguard.Path, any, error) {
			return path(l.burstDestination(options.Context))
		}, options.Logger)
	}
	return l
}

// Endpoint makes the way to one peer. All of them are made before the peers
// are given to the device.
func (l *Link) Endpoint(publicKey [32]byte, address M.Socksaddr, reserved [3]byte) wg.Endpoint {
	p := &linkPeer{link: l, publicKey: publicKey, address: address, reserved: reserved, warp: l.warp || isWARP(publicKey, reserved)}
	if l.warp {
		p.format = new(warpFormat)
		reserved = [3]byte{} // stamped by the format, and the socket has to leave the tag alone
	}
	if l.awg != nil {
		// The layer stamps them itself: the burst goes out verbatim (SPEC 026).
		if reserved != [3]byte{} {
			l.reserved = append(l.reserved, p)
		}
		reserved = [3]byte{}
	}
	if l.ipv4First != nil && l.lookup != nil && address.IsDomain() {
		address = l.newIPv4First(p, l.ipv4First, reserved)
	}
	p.inner = l.Link.Endpoint(address, reserved)
	p.window.Store(defaultPathWindow)
	if address.IsIP() {
		p.remote.Store(new(netip.AddrPortFrom(address.Addr.Unmap(), address.Port)))
	}
	l.peers = append(l.peers, p)
	l.byKey[publicKey] = p
	return p
}

// OnSession is wg.PeerOptions.OnSession of the peer.
func (l *Link) OnSession(publicKey [32]byte) func() *buf.Buffer {
	p := l.byKey[publicKey]
	return func() *buf.Buffer {
		p.handshake.Store(time.Now().UnixNano())
		p.sessionUp.notify()
		p.ipv4First.restart()
		return nil
	}
}

func (l *Link) Start() error {
	if l.suspended.Swap(false) {
		for _, p := range l.peers {
			p.sessionRx.Store(p.rx.Load())
			p.sessionTx.Store(p.tx.Load())
		}
		now := time.Now()
		l.session.Store(&now)
		l.newSocket()
	}
	return l.Link.Start()
}

// Rebind reopens the socket: the network has changed.
func (l *Link) Rebind() error {
	return l.rebindWith(l.Link.Rebind)
}

// RebindSameNetwork reopens the socket on the interface it was on (SPEC 195).
func (l *Link) RebindSameNetwork() error {
	return l.rebindWith(l.Link.RebindSameNetwork)
}

func (l *Link) rebindWith(rebind func() error) error {
	if l.detour != nil {
		l.detour.reset()
	}
	l.newSocket()
	for _, p := range l.peers {
		p.cycle.answered() // those sent into the network before do not prove a dead path in this one (SPEC 041)
	}
	return rebind()
}

// newSocket: what was lost with the last one says nothing about the machine of
// WARP the tag names (SPEC 211), nor about IPv4 in this network (SPEC 212).
func (l *Link) newSocket() {
	for _, p := range l.peers {
		p.ipv4First.restart()
		p.format.restart()
	}
}

// RebindFresh is Rebind on another port, unless the config pins it (SPEC 041).
func (l *Link) RebindFresh() error {
	if l.detour != nil {
		l.detour.reset()
	}
	return l.Link.RebindFresh()
}

// DropSessions makes the next packet of every peer start a handshake.
func (l *Link) DropSessions() {
	l.device.DropSessions()
}

func (l *Link) Suspend() {
	l.suspended.Store(true)
	l.dropHeld()
	l.Link.Suspend()
	if l.detour != nil {
		l.detour.reset()
	}
}

func (l *Link) Close() error {
	l.heal.closed.Store(true)
	l.dropHeld()
	err := l.Link.Close()
	if l.detour != nil {
		l.detour.reset()
	}
	return err
}

// PeerStatuses returns the status of the peers in the order of the config.
func (l *Link) PeerStatuses() []adapter.PeerStatus {
	since := *l.session.Load()
	statuses := make([]adapter.PeerStatus, 0, len(l.peers))
	for _, p := range l.peers {
		status := adapter.PeerStatus{
			PublicKey: base64.StdEncoding.EncodeToString(p.publicKey[:]),
			RxBytes:   p.rx.Load(),
			TxBytes:   p.tx.Load(),
		}
		status.SessionRxBytes = status.RxBytes - p.sessionRx.Load()
		status.SessionTxBytes = status.TxBytes - p.sessionTx.Load()
		if remote := p.remote.Load(); remote != nil {
			status.Endpoint = remote.String()
		}
		if nanoseconds := p.handshake.Load(); nanoseconds != 0 {
			// The keys outlive a suspend. A handshake from before it counts
			// while they are good, and is history after that.
			handshake := time.Unix(0, nanoseconds)
			if !handshake.Before(since) || p.active() {
				status.LastHandshake = handshake
			}
		}
		statuses = append(statuses, status)
	}
	return statuses
}

// TransferTotals is the traffic of all peers in both directions, handshakes and
// keepalives included.
func (l *Link) TransferTotals() (total uint64) {
	for _, p := range l.peers {
		total += p.rx.Load() + p.tx.Load()
	}
	return
}

// linkPeer is the way to one peer: the endpoint the module sends through.
type linkPeer struct {
	inner     wg.Endpoint
	link      *Link
	publicKey [32]byte
	address   M.Socksaddr
	reserved  [3]byte
	warp      bool

	remote               atomic.Pointer[netip.AddrPort]
	resolved             atomic.Pointer[[]netip.Addr] // of a domain, until the peer has answered
	rx, tx               atomic.Uint64
	sessionRx, sessionTx atomic.Uint64
	handshake            atomic.Int64 // unix nanoseconds
	window               atomic.Int64 // the longest datagram seen on the path
	sent                 sentSession
	cycle                handshakeCycle
	port                 atomic.Uint64 // healState.ports at the last initiation
	initiation           atomic.Uint32 // the index of the last initiation
	cookie               atomic.Int64  // when a cookie came for it, unix nanoseconds
	refusal              refusalState
	format               *warpFormat      // nil without `profile` (SPEC 211)
	ipv4First            *ipv4First       // nil without a detour (SPEC 212)
	queued               queuedInitiation // SPEC 223
	sessionUp            sessionSignal    // SPEC 223, for the links above
}

func (p *linkPeer) active() bool {
	peer := p.link.device.Peer(p.publicKey)
	return peer != nil && peer.Active()
}

func (p *linkPeer) widen(size int) {
	for {
		current := p.window.Load()
		if int64(size) <= current || p.window.CompareAndSwap(current, int64(size)) {
			return
		}
	}
}

// Send takes the data packets of the peer.
func (p *linkPeer) Send(packets []*buf.Buffer) error {
	p.sent.note(packets[len(packets)-1].Bytes())
	return p.send(kindTransport, packets, p.inner.Send)
}

// SendResponse takes the answer to a handshake.
func (p *linkPeer) SendResponse(packet *buf.Buffer) error {
	return p.send(kindResponse, []*buf.Buffer{packet}, p.inner.Send)
}

// SendInitiation takes a handshake initiation. The burst goes out ahead of it,
// every datagram in a send of its own: UDP GSO would take a junk packet of a
// few bytes for the segment size (SPEC 101). The first failed send ends the
// burst and the attempt.
func (p *linkPeer) SendInitiation(packet *buf.Buffer) error {
	if p.healBeforeInitiation(packet) {
		return nil
	}
	return p.sendInitiation(packet)
}

func (p *linkPeer) sendInitiation(packet *buf.Buffer) error {
	if p.holdForCarrier(packet) {
		return nil
	}
	p.port.Store(p.link.heal.ports.Load())
	p.initiation.Store(binary.LittleEndian.Uint32(packet.Bytes()[4:]))
	p.cookie.Store(0)
	if p.ipv4First != nil {
		p.ipv4First.begin(time.Now(), p.link.cyclePause)
	}
	p.link.heal.sending.Add(1)
	defer p.link.heal.sending.Add(-1)
	var burst [][]byte
	if p.link.awg != nil {
		burst = p.link.awg.burst()
		if p.link.guard != nil {
			burst = p.link.guard(burst)
		}
	}
	size := 0
	for _, datagram := range burst {
		size += len(datagram)
	}
	err := p.send(kindInitiation, []*buf.Buffer{packet}, func(packets []*buf.Buffer) error {
		handshake := make([]*buf.Buffer, 0, len(burst)+1)
		for _, datagram := range burst {
			handshake = append(handshake, buf.As(datagram))
		}
		return p.sendHandshake(append(handshake, packets...))
	})
	if p.ipv4First != nil {
		p.ipv4First.end(err)
	}
	if err == nil {
		p.tx.Add(uint64(size))
	}
	return err
}

// handshakeSender is the endpoint of the UDP transport: the burst and the
// initiation go to one address, and it is chosen anew for every attempt.
type handshakeSender interface {
	SendHandshake(packets []*buf.Buffer) error
}

func (p *linkPeer) send(kind uint32, packets []*buf.Buffer, send func([]*buf.Buffer) error) error {
	if layer := p.link.awg; layer != nil {
		source := paddingSources.Get().(*mrand.ChaCha8)
		stamp := p.reserved != [3]byte{} && p.format == nil && layer.stampsReserved(kind)
		window := int(p.window.Load())
		for i, packet := range packets {
			packet = layer.encode(kind, packet, window, source)
			if stamp {
				copy(packet.Bytes()[1:4], p.reserved[:])
			}
			packets[i] = packet
			if kind == kindTransport {
				p.widen(packet.Len())
			}
		}
		paddingSources.Put(source)
	}
	var count uint32
	if p.format != nil {
		count = p.format.outgoing(kind, packets, p.reserved)
	}
	size := uint64(buf.LenMulti(packets))
	err := send(packets)
	if err != nil {
		if p.format != nil && kind == kindInitiation {
			p.format.notSent(count)
		}
		p.link.sendFailed()
		return err
	}
	p.tx.Add(size)
	return nil
}

func (p *linkPeer) Authenticated(source wg.Source) {
	s := source.(*linkSource)
	p.rx.Add(s.bytes)
	p.cycle.answered()
	if s.answer != nil {
		p.format.learn(s.answer)
		p.link.logger.Debug(s.answer.String())
	}
	remote := s.address()
	if previous := p.remote.Load(); previous == nil || *previous != remote {
		if previous != nil {
			p.window.Store(defaultPathWindow) // another path
		}
		p.remote.Store(&remote)
	}
	p.widen(s.longest)
	p.inner.Authenticated(s.Source)
}

// sendFailed: the transport drops a detour socket a send has failed on, and the
// next one may be on another path.
func (l *Link) sendFailed() {
	if l.detour != nil {
		l.detour.forget()
	}
}

// linkSource is the sender of a run of datagrams of one session.
type linkSource struct {
	wg.Source
	link    *Link
	bytes   uint64
	longest int
	answer  *warpSession // of an answer to a handshake, with `profile` (SPEC 211)
}

func (s *linkSource) address() netip.AddrPort {
	var address netip.AddrPort
	address.UnmarshalBinary(s.Identity())
	return netip.AddrPortFrom(address.Addr().Unmap(), address.Port())
}

// Reply sends a cookie, the only answer the module gives past an endpoint.
func (s *linkSource) Reply(packet *buf.Buffer) error {
	if layer := s.link.awg; layer != nil {
		source := paddingSources.Get().(*mrand.ChaCha8)
		packet = layer.encode(kindCookie, packet, defaultPathWindow, source)
		paddingSources.Put(source)
		if p := s.link.reservedPeer(s.Source); p != nil && layer.stampsReserved(kindCookie) {
			copy(packet.Bytes()[1:4], p.reserved[:])
		}
	}
	return s.Source.Reply(packet)
}

// linkDevice is the Link as the device the socket delivers to.
type linkDevice Link

func (d *linkDevice) MTU() int {
	if d.awg != nil {
		return d.awg.receiveSize(d.mtu)
	}
	return d.mtu
}

func (d *linkDevice) Receive(datagrams []wg.Datagram) {
	var (
		accepted = datagrams[:0]
		run      *linkSource
		runIndex uint32
	)
	for _, datagram := range datagrams {
		packet := datagram.Buffer
		size := packet.Len()
		if size == warpRefusalSize {
			(*Link)(d).receiveRefusal(datagram.Source, packet.Bytes())
			packet.Release()
			continue
		}
		var answer *warpSession
		if d.warp {
			answer = warpIncoming(packet.Bytes())
		}
		if d.awg != nil {
			// SPEC 026: only from a peer with WARP's bytes
			fromReserved := (*Link)(d).reservedPeer(datagram.Source) != nil
			wireType, valid := d.awg.decode(packet, fromReserved, d.device.HasIndex)
			if !valid {
				packet.Release()
				continue
			}
			datagram.WireType = wireType
		}
		content := packet.Bytes()
		if len(content) < transportOverhead {
			packet.Release()
			continue
		}
		// The module takes the datagrams of one session together and names one
		// source for them, so their traffic is counted on one source too. The
		// source of an answer is its own: the form it brings counts only when the
		// module has accepted that very datagram (SPEC 211).
		index := binary.LittleEndian.Uint32(content[4:])
		if run == nil || run.answer != nil || run.Source != datagram.Source || runIndex != index || binary.LittleEndian.Uint32(content) != kindTransport {
			run, runIndex = &linkSource{Source: datagram.Source, link: (*Link)(d), answer: answer}, index
			if len(content) == cookieReplySize && binary.LittleEndian.Uint32(content) == kindCookie {
				(*Link)(d).receiveCookie(index)
			}
		}
		run.bytes += uint64(size)
		run.longest = max(run.longest, size)
		datagram.Source = run
		accepted = append(accepted, datagram)
	}
	if len(accepted) > 0 {
		d.device.Receive(accepted)
	}
}

// reservedPeer returns the peer with reserved bytes the datagram came from, nil
// for any other sender: those bytes are padding or the type word there. With
// such peers alone the address decides nothing: WARP may answer from another one.
func (l *Link) reservedPeer(source wg.Source) *linkPeer {
	if len(l.reserved) == 0 {
		return nil
	}
	address := (&linkSource{Source: source}).address()
	for _, p := range l.reserved {
		if p.isAt(address) {
			return p
		}
	}
	if len(l.reserved) == len(l.peers) {
		return l.reserved[0]
	}
	return nil
}

func (p *linkPeer) isAt(address netip.AddrPort) bool {
	if remote := p.remote.Load(); remote != nil {
		if *remote == address {
			return true
		}
		if p.ipv4First == nil {
			return false
		} // and with it a handshake goes to other addresses beside a session
	}
	resolved := p.resolved.Load()
	return resolved != nil && p.address.Port == address.Port() && slices.Contains(*resolved, address.Addr())
}

// resolved notes the addresses the first datagrams to a domain go to.
func (l *Link) resolved(domain string, addresses []netip.Addr) {
	for _, p := range l.peers {
		if p.address.Fqdn == domain && p.ipv4First == nil { // the others note their choice
			p.noteResolved(addresses)
		}
	}
}

// burstDestination is where the first peer is reached: the burst guard asks for
// the path of the socket before the first datagram has opened it.
func (l *Link) burstDestination(ctx context.Context) M.Socksaddr {
	if len(l.peers) == 0 {
		return M.Socksaddr{Addr: netip.IPv4Unspecified()}
	}
	return l.peers[0].destination(ctx)
}

// destination is where the next initiation of the peer goes, the unspecified
// address where that is not known.
func (p *linkPeer) destination(ctx context.Context) M.Socksaddr {
	if remote := p.remote.Load(); remote != nil && !p.ipv4First.passes(remote) {
		return M.SocksaddrFromNetIP(*remote)
	}
	if !p.address.IsDomain() {
		return M.Socksaddr{Addr: netip.IPv4Unspecified()}
	}
	addresses, err := p.lookup(ctx)
	if err != nil || len(addresses) == 0 {
		return M.Socksaddr{Addr: netip.IPv4Unspecified()}
	}
	return M.SocksaddrFrom(addresses[0].Unmap(), p.address.Port)
}

// memoLookup keeps the last answer for a moment: a burst asks for the name of
// the peer once per datagram. onResult gets every new one.
func memoLookup(lookup func(context.Context, string) ([]netip.Addr, error), onResult func(domain string, addresses []netip.Addr)) func(context.Context, string) ([]netip.Addr, error) {
	if lookup == nil {
		return nil
	}
	var (
		access    sync.Mutex
		name      string
		addresses []netip.Addr
		until     time.Time
	)
	return func(ctx context.Context, domain string) ([]netip.Addr, error) {
		access.Lock()
		if domain == name && time.Now().Before(until) {
			defer access.Unlock()
			return addresses, nil
		}
		access.Unlock()
		result, err := lookup(ctx, domain)
		if err != nil {
			return nil, err
		}
		access.Lock()
		name, addresses, until = domain, result, time.Now().Add(2*time.Second)
		access.Unlock()
		onResult(domain, result)
		return result, nil
	}
}
