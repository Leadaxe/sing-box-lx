package route

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 187 — lx.fast_fail.ipv6_probe on the 1.15 line (ALGORITHM §10.4):
// whether IPv6 works through a node, by a TLS handshake through the node to the
// probe addresses, with the IPv4 ones as the control. The judgement only reads
// the mark; the probe runs in the background after traffic went through the
// node (PR5, PR9).

// fastFailProbePortLx is the port of the probe (§10.9).
const fastFailProbePortLx = 443

// fastFailRetryLx is the least time between probes of a node that answered
// over neither family (PR4).
const fastFailRetryLx = 5 * time.Minute

type fastFailMarkStateLx uint8

const (
	fastFailMarkUnknownLx fastFailMarkStateLx = iota
	fastFailMarkWorksLx
	fastFailMarkFailsLx
)

// fastFailMarkLx is the mark of one outbound (PR2). It belongs to the outbound
// object: an outbound created again starts unknown (PR7).
type fastFailMarkLx struct {
	outbound adapter.Outbound
	state    fastFailMarkStateLx
	at       time.Time
	path     string
	probing  bool
	// noAnswer: the last probe got no answer over either family (PR4). The
	// mark stays unknown; a retry goes after traffic, at most once in
	// fastFailRetryLx, over one pair of addresses, the next one each time.
	noAnswer   bool
	noAnswerAt time.Time
	pair       int
}

// fastFailProbeOutcomeLx is the result of one probe (PR4).
type fastFailProbeOutcomeLx struct {
	state   fastFailMarkStateLx // unknown: the node answered over neither family
	address netip.Addr
	elapsed time.Duration
	refused string // for the log: the servers that refused the handshake
}

// fastFailProbesLx keeps the marks and runs the probes.
type fastFailProbesLx struct {
	config    *option.LXFastFailProbeResolved
	ctx       context.Context
	logger    log.ContextLogger
	access    sync.Mutex
	marks     map[string]*fastFailMarkLx
	now       func() time.Time
	path      func(outbound adapter.Outbound) string
	handshake func(ctx context.Context, outbound adapter.Outbound, address netip.Addr) error
}

func newFastFailProbesLx(ctx context.Context, logger log.ContextLogger, config *option.LXFastFailProbeResolved, path func(outbound adapter.Outbound) string) *fastFailProbesLx {
	return &fastFailProbesLx{
		config:    config,
		ctx:       ctx,
		logger:    logger,
		marks:     make(map[string]*fastFailMarkLx),
		now:       time.Now,
		path:      path,
		handshake: fastFailHandshakeLx,
	}
}

// eligible is PR1: not a group, not block or dns, not of a type in exclude,
// and a node that carries TCP: the probe is TCP and says nothing of the rest.
func (p *fastFailProbesLx) eligible(outbound adapter.Outbound) bool {
	if outbound == nil {
		return false
	}
	if _, isGroup := outbound.(adapter.OutboundGroup); isGroup {
		return false
	}
	switch outbound.Type() {
	case C.TypeBlock, C.TypeDNS:
		return false
	}
	return !p.config.Exclude[outbound.Type()] && common.Contains(outbound.Network(), N.NetworkTCP)
}

// markLocked is the mark of the outbound, after the resets of PR7: a new
// outbound object starts unknown; a node that carries packets whole starts
// unknown again when the network up to it changed.
func (p *fastFailProbesLx) markLocked(outbound adapter.Outbound) *fastFailMarkLx {
	path := ""
	if p.path != nil {
		path = p.path(outbound)
	}
	mark := p.marks[outbound.Tag()]
	if mark == nil || mark.outbound != outbound {
		mark = &fastFailMarkLx{outbound: outbound, path: path}
		p.marks[outbound.Tag()] = mark
		return mark
	}
	if mark.path != path {
		mark.state = fastFailMarkUnknownLx
		mark.at = time.Time{}
		mark.path = path
		mark.noAnswer = false
		mark.pair = 0
	}
	return mark
}

// dueLocked reports whether traffic through the node starts a probe now: none
// is in flight, and the mark is unknown or aged; after a probe without any
// answer, not before fastFailRetryLx has passed.
func (p *fastFailProbesLx) dueLocked(mark *fastFailMarkLx) bool {
	if mark.probing {
		return false
	}
	if mark.state != fastFailMarkUnknownLx && !p.aged(mark) {
		return false
	}
	return !mark.noAnswer || p.now().Sub(mark.noAnswerAt) >= fastFailRetryLx
}

// aged reports whether the mark is older than ttl (PR6).
func (p *fastFailProbesLx) aged(mark *fastFailMarkLx) bool {
	return mark.state != fastFailMarkUnknownLx && p.now().Sub(mark.at) >= p.config.TTL
}

// judge is PR3 for a node: the reason of a refusal, or "" for pass. probe is
// true where the flow may start a probe (PR5, Q5). It never waits for a probe
// in flight.
func (p *fastFailProbesLx) judge(outbound adapter.Outbound, probe bool) string {
	if p == nil || !p.eligible(outbound) {
		return ""
	}
	p.access.Lock()
	mark := p.markLocked(outbound)
	state := mark.state
	pass := mark.noAnswer && fastFailWholePacketsLx(outbound)
	if probe && p.dueLocked(mark) {
		p.startLocked(mark)
	}
	p.access.Unlock()
	switch state {
	case fastFailMarkWorksLx:
		return ""
	case fastFailMarkFailsLx:
		return F.ToString("outbound/", outbound.Type(), "[", outbound.Tag(), "] does not carry IPv6: no TLS answer through it")
	default:
		if pass {
			// direct and endpoints: the probe leaves from the user's network,
			// and silence there says nothing of IPv6 (PR4).
			return ""
		}
		return F.ToString("outbound/", outbound.Type(), "[", outbound.Tag(), "] IPv6 is not probed yet")
	}
}

// needs reports whether traffic through the node would start a probe: the
// mark is unknown or aged and no probe is in flight.
func (p *fastFailProbesLx) needs(outbound adapter.Outbound) bool {
	if p == nil || !p.eligible(outbound) {
		return false
	}
	p.access.Lock()
	defer p.access.Unlock()
	return p.dueLocked(p.markLocked(outbound))
}

// traffic is the trigger of PR5: bytes were received through the node.
func (p *fastFailProbesLx) traffic(outbound adapter.Outbound) {
	if p == nil || !p.eligible(outbound) {
		return
	}
	p.access.Lock()
	defer p.access.Unlock()
	mark := p.markLocked(outbound)
	if p.dueLocked(mark) {
		p.startLocked(mark)
	}
}

// startLocked starts a probe of the mark's outbound unless one is in flight
// (§10.9: one at a time).
func (p *fastFailProbesLx) startLocked(mark *fastFailMarkLx) {
	if mark.probing {
		return
	}
	mark.probing = true
	var pair []netip.Addr
	if mark.noAnswer {
		pair = p.pair(mark.pair)
	}
	go p.run(mark, mark.path, pair)
}

// pair is the retry pair number n: the n-th IPv6 and the n-th IPv4 address of
// addresses, round the shorter list.
func (p *fastFailProbesLx) pair(n int) []netip.Addr {
	var ipv6, ipv4 []netip.Addr
	for _, address := range p.config.Addresses {
		if address.Is6() {
			ipv6 = append(ipv6, address)
		} else {
			ipv4 = append(ipv4, address)
		}
	}
	return []netip.Addr{ipv6[n%len(ipv6)], ipv4[n%len(ipv4)]}
}

// run probes the node and sets the mark. A retry after a probe without any
// answer goes over pair only; any answer to it starts the full probe at once,
// and only the full probe decides. The result is dropped when the mark was
// reset while the probe ran: it describes the network before the change.
func (p *fastFailProbesLx) run(mark *fastFailMarkLx, path string, pair []netip.Addr) {
	outbound := mark.outbound
	prefix := F.ToString("fast-fail: ipv6 probe through outbound/", outbound.Type(), "[", outbound.Tag(), "]: ")
	var outcome fastFailProbeOutcomeLx
	full := true
	if pair != nil {
		outcome = p.probe(outbound, pair)
		full = outcome.state != fastFailMarkUnknownLx
		if !full {
			p.logger.DebugContext(p.ctx, prefix, "pair ", pair[0], ", ", pair[1], " does not answer, next in ", int(fastFailRetryLx.Minutes()), "m", outcome.refused)
		}
	}
	if full {
		outcome = p.probe(outbound, p.config.Addresses)
		switch outcome.state {
		case fastFailMarkWorksLx:
			p.logger.DebugContext(p.ctx, prefix, "works (", outcome.address, ", ", outcome.elapsed.Milliseconds(), " ms)")
		case fastFailMarkFailsLx:
			p.logger.DebugContext(p.ctx, prefix, "fails, no TLS answer in ", p.config.Timeout, outcome.refused)
		default:
			if outcome.refused != "" {
				p.logger.DebugContext(p.ctx, prefix, "no TLS answer over IPv4 or IPv6 in ", p.config.Timeout, ", no mark", outcome.refused)
				break
			}
			p.logger.DebugContext(p.ctx, prefix, "node does not answer over IPv4 or IPv6 in ", p.config.Timeout, ", no mark")
		}
	}
	p.access.Lock()
	defer p.access.Unlock()
	mark.probing = false
	if p.marks[outbound.Tag()] != mark || mark.path != path {
		return
	}
	if outcome.state == fastFailMarkUnknownLx {
		if pair != nil {
			mark.pair++
		}
		mark.noAnswer = true
		mark.noAnswerAt = p.now()
		return
	}
	mark.state = outcome.state
	mark.at = p.now()
	mark.noAnswer = false
	mark.pair = 0
}

// probe is PR4: a handshake to every address at once. Any IPv6 answer is
// works; an IPv4 answer and no IPv6 one within the timeout is fails; no answer
// at all leaves the mark unknown.
func (p *fastFailProbesLx) probe(outbound adapter.Outbound, addresses []netip.Addr) fastFailProbeOutcomeLx {
	ctx, cancel := context.WithTimeout(p.ctx, p.config.Timeout)
	defer cancel()
	type answer struct {
		address netip.Addr
		err     error
	}
	answers := make(chan answer, len(addresses))
	started := p.now()
	for _, address := range addresses {
		go func(address netip.Addr) {
			answers <- answer{address: address, err: p.handshake(ctx, outbound, address)}
		}(address)
	}
	var (
		control bool
		refused string
	)
	for range addresses {
		result := <-answers
		if result.err != nil {
			if fastFailHandshakeRefusedLx(result.err) {
				refused += F.ToString("; ", result.address, " refused the handshake: ", result.err)
			}
			continue
		}
		if result.address.Is6() {
			return fastFailProbeOutcomeLx{state: fastFailMarkWorksLx, address: result.address, elapsed: p.now().Sub(started)}
		}
		control = true
	}
	if control {
		return fastFailProbeOutcomeLx{state: fastFailMarkFailsLx, refused: refused}
	}
	return fastFailProbeOutcomeLx{state: fastFailMarkUnknownLx, refused: refused}
}

// fastFailHandshakeLx is one attempt of PR4: TCP to port 443 through the
// outbound itself, not through the router, then a TLS 1.3 handshake with
// X25519MLKEM768: a ClientHello above 1280 bytes towards the server and the
// certificate in full packets back (A8, A10). The certificate is not checked
// and no data is sent.
func fastFailHandshakeLx(ctx context.Context, outbound adapter.Outbound, address netip.Addr) error {
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.SocksaddrFrom(address, fastFailProbePortLx))
	if err != nil {
		return err
	}
	defer conn.Close()
	tlsConn := tls.Client(conn, &tls.Config{
		MinVersion:         tls.VersionTLS13,
		MaxVersion:         tls.VersionTLS13,
		CurvePreferences:   []tls.CurveID{tls.X25519MLKEM768},
		InsecureSkipVerify: true,
	})
	defer tlsConn.Close()
	return tlsConn.HandshakeContext(ctx)
}

// fastFailHandshakeRefusedLx reports whether the server answered with a TLS
// alert: packets go both ways, but it has no TLS 1.3 or no X25519MLKEM768. The
// verdict stays that of silence, only the log tells them apart.
func fastFailHandshakeRefusedLx(err error) bool {
	var opError *net.OpError
	return errors.As(err, &opError) && opError.Op == "remote error"
}

// initFastFailLx turns on the IPv6 probe: the mark store, and a connection
// tracker for the trigger of PR5.
func (r *Router) initFastFailLx() {
	if !r.fastFailLx.IPv6Probe || r.fastFailLx.Probe == nil {
		return
	}
	r.fastFailProbeLx = newFastFailProbesLx(r.ctx, r.logger, r.fastFailLx.Probe, r.fastFailPathLx)
	r.AppendTracker(&fastFailTrackerLx{router: r})
}

// fastFailPathLx is the key of the network up to a node that carries packets
// whole (PR7): the interface it leaves by with its addresses, and the node
// under its detour, resolved through groups. A proxy node gets an empty key:
// its IPv6 leaves on its server, so the client's network does not change it
// (A9).
func (r *Router) fastFailPathLx(outbound adapter.Outbound) string {
	if !fastFailWholePacketsLx(outbound) {
		return ""
	}
	var key strings.Builder
	name := ""
	if direct, isDirect := outbound.(fastFailDirectLx); isDirect {
		name = direct.FastFailInterfaceLx()
	}
	if networkInterface := r.fastFailInterfaceLx(name); networkInterface != nil {
		key.WriteString(networkInterface.Name)
		key.WriteByte('#')
		key.WriteString(F.ToString(networkInterface.Index))
		for _, prefix := range networkInterface.Addresses {
			key.WriteByte(' ')
			key.WriteString(prefix.String())
		}
	}
	if r.outbound != nil {
		for _, tag := range outbound.Dependencies() {
			detour, loaded := r.outbound.Outbound(tag)
			for depth := 0; loaded && depth <= fastFailGroupDepthLx; depth++ {
				group, isGroup := detour.(adapter.OutboundGroup)
				if !isGroup {
					break
				}
				detour = group.Selected(N.NetworkTCP)
				loaded = detour != nil
			}
			key.WriteString(" via ")
			if loaded {
				key.WriteString(detour.Tag())
			}
		}
	}
	return key.String()
}

// fastFailTrackerLx is the trigger of PR5 for connections that are not over
// IPv6: the first bytes received through the node. After them it costs a
// connection one atomic load per write.
type fastFailTrackerLx struct {
	router *Router
}

// fastFailNodeLx is the node a connection goes through: the end of its routing
// chain, continued through the groups by the member each picked for it, else
// by the one it selects now.
func (r *Router) fastFailNodeLx(metadata adapter.InboundContext, matchOutbound adapter.Outbound) adapter.Outbound {
	var node adapter.Outbound
	if length := len(metadata.OutboundChain); length > 0 {
		node = metadata.OutboundChain[length-1]
	} else {
		node = matchOutbound
	}
	picks := metadata.ActualOutboundLx.Load()
	for depth := 0; node != nil && depth <= fastFailGroupDepthLx; depth++ {
		group, isGroup := node.(adapter.OutboundGroup)
		if !isGroup {
			return node
		}
		next := picks.Picked(group.Tag())
		if next == nil {
			next = group.Selected(metadata.Network)
		}
		node = next
	}
	return nil
}

// fastFailTriggerLx is the count function that reports the first bytes, or
// nil when the connection needs no trigger: over IPv6, or through a node that
// needs no probe now. A connection that ends at a group is resolved at its
// first bytes, when a urltest group has picked its node.
func (t *fastFailTrackerLx) fastFailTriggerLx(metadata adapter.InboundContext, matchOutbound adapter.Outbound) func() {
	if metadata.Destination.IsIP() && metadata.Destination.Addr.Unmap().Is6() {
		return nil
	}
	probes := t.router.fastFailProbeLx
	node := t.router.fastFailNodeLx(metadata, matchOutbound)
	if node == nil {
		return nil
	}
	if !probes.needs(node) {
		if length := len(metadata.OutboundChain); length == 0 || !fastFailIsGroupLx(metadata.OutboundChain[length-1]) {
			return nil
		}
	}
	var fired atomic.Bool
	return func() {
		if fired.Load() || fired.Swap(true) {
			return
		}
		probes.traffic(t.router.fastFailNodeLx(metadata, matchOutbound))
	}
}

func fastFailIsGroupLx(outbound adapter.Outbound) bool {
	_, isGroup := outbound.(adapter.OutboundGroup)
	return isGroup
}

func (t *fastFailTrackerLx) RoutedConnection(ctx context.Context, conn net.Conn, metadata adapter.InboundContext, matchedRule adapter.Rule, matchOutbound adapter.Outbound) net.Conn {
	trigger := t.fastFailTriggerLx(metadata, matchOutbound)
	if trigger == nil {
		return conn
	}
	return bufio.NewCounterConn(conn, nil, []N.CountFunc{func(n int64) {
		if n > 0 {
			trigger()
		}
	}})
}

func (t *fastFailTrackerLx) RoutedPacketConnection(ctx context.Context, conn N.PacketConn, metadata adapter.InboundContext, matchedRule adapter.Rule, matchOutbound adapter.Outbound) N.PacketConn {
	trigger := t.fastFailTriggerLx(metadata, matchOutbound)
	if trigger == nil {
		return conn
	}
	return bufio.NewCounterPacketConn(conn, nil, []N.CountFunc{func(n int64) {
		if n > 0 {
			trigger()
		}
	}})
}

func (t *fastFailTrackerLx) RoutedFlow(ctx context.Context, metadata adapter.InboundContext, matchedRule adapter.Rule, matchOutbound adapter.Outbound) tun.FlowTracker {
	trigger := t.fastFailTriggerLx(metadata, matchOutbound)
	if trigger == nil {
		return nil
	}
	return &fastFailFlowTrackerLx{trigger: trigger}
}

// fastFailFlowTrackerLx reports the first bytes a pre-match flow receives
// through its endpoint.
type fastFailFlowTrackerLx struct {
	trigger func()
}

func (f *fastFailFlowTrackerLx) AttachFlow(tun.FlowHandle) {}
func (f *fastFailFlowTrackerLx) CountForward(int)          {}
func (f *fastFailFlowTrackerLx) FlowEstablished()          {}
func (f *fastFailFlowTrackerLx) CloseFlow(tun.FlowCloseReason) {
}

func (f *fastFailFlowTrackerLx) CountReverse(n int) {
	if n > 0 {
		f.trigger()
	}
}
