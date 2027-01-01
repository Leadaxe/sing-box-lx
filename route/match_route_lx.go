//go:build with_lx_command

package route

import (
	"context"
	"net"
	"net/netip"
	"os"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 139 §3.7 — MatchRoute: the router's own matching loop over a described
// connection that nobody opened. matchRule does the matching; the recorder in the
// context looks at the connection at every match, before the rule changes it.

// RouteMatchLx is what the router decided about a connection.
type RouteMatchLx struct {
	RuleIndex int // -1: no rule matched, the final outbound
	Rule      adapter.Rule
	Outbound  string   // named by the rule or by route.final; empty when the rule opens nothing
	Chain     []string // Outbound and, through its groups, the node of this moment
	RuleSet   string   // the set by which the rule matched
	RuleSets  []string // every set of the config that holds the destination
	Addresses []netip.Addr
	// NotEvaluated are the rules up to the decision whose outcome depends on
	// something unknown about the connection.
	NotEvaluated []RuleNotEvaluatedLx
	// Err is why the router would refuse the connection: a failed resolve, an
	// outbound without this network, a fake address without a record.
	Err error
}

type RuleNotEvaluatedLx struct {
	RuleIndex int
	Rule      adapter.Rule
	Reason    string
}

// MatchRouteLx runs the rules over metadata. The context must carry a
// lxtrace.Trace: it keeps the match out of the rule counters and the refusals.
// payload is what the client would send first (nil: unknown), sniffedDomain the
// name the sniffer would find when the request names the protocol itself.
func (r *Router) MatchRouteLx(ctx context.Context, metadata adapter.InboundContext, payload []byte, sniffedDomain string) RouteMatchLx {
	recorder := &matchRecorderLx{router: r, sniffedDomain: sniffedDomain, last: -1}
	ctx = context.WithValue(ctx, matchRecorderKeyLx{}, recorder)
	r.completeNeighborLx(&metadata)
	var (
		conn       net.Conn
		packetConn N.PacketConn
	)
	silent := &matchConnLx{payload: payload}
	if metadata.Network == N.NetworkUDP {
		packetConn = matchPacketConnLx{silent}
	} else {
		conn = silent
	}
	selectedRule, _, buffers, packetBuffers, _, err := r.matchRule(ctx, &metadata, conn, packetConn)
	buf.ReleaseMulti(buffers)
	N.ReleaseMultiPacketBuffer(packetBuffers)

	result := RouteMatchLx{RuleIndex: -1, Err: err}
	if selectedRule != nil || err != nil && recorder.last >= 0 {
		// A fatal error is that of the last matched rule.
		result.RuleIndex = recorder.last
		result.Rule = r.rules[recorder.last]
		metadata = recorder.metadata
		result.RuleSet = R.MatchedRuleSetLx(result.Rule, metadata)
	} else if err == nil {
		recorder.evaluate(&metadata, len(r.rules)-1)
	}
	result.NotEvaluated = recorder.notEvaluated
	result.Addresses = metadata.DestinationAddresses
	result.RuleSets = R.RuleSetsLx(r.ruleSets, metadata)
	if err != nil {
		return result
	}

	var outbound adapter.Outbound
	if selectedRule == nil {
		outbound = r.outbound.Default()
		result.Outbound = outbound.Tag()
	} else {
		switch action := selectedRule.Action().(type) {
		case *R.RuleActionRoute:
			result.Outbound = action.Outbound
		case *R.RuleActionBypass:
			result.Outbound = action.Outbound
		default:
			return result
		}
		var loaded bool
		outbound, loaded = r.outbound.Outbound(result.Outbound)
		if !loaded {
			result.Err = E.New("outbound not found: ", result.Outbound)
			return result
		}
	}
	// resolveOutbound reads what the groups point at and changes nothing in them.
	chain, err := resolveOutbound(outbound, metadata.Network)
	if err != nil {
		result.Err = err
		return result
	}
	result.Chain = common.Map(chain, adapter.Outbound.Tag)
	return result
}

// completeNeighborLx looks up the half of the neighbor the request left out:
// matchRule looks up both or, when the MAC address is given, none.
func (r *Router) completeNeighborLx(metadata *adapter.InboundContext) {
	if r.neighborResolver == nil || !metadata.Source.Addr.IsValid() {
		return
	}
	if metadata.SourceMACAddress != nil {
		if metadata.SourceHostname == "" {
			metadata.SourceHostname, _ = r.neighborResolver.LookupHostname(metadata.Source.Addr)
		}
	} else if metadata.SourceHostname != "" {
		metadata.SourceMACAddress, _ = r.neighborResolver.LookupMAC(metadata.Source.Addr)
		if metadata.SourceMACAddress == nil {
			metadata.SourceMACAddress = net.HardwareAddr{} // not nil: the given name stays
		}
	}
}

type matchRecorderKeyLx struct{}

type matchRecorderLx struct {
	router        *Router
	sniffedDomain string
	last          int // the last matched rule, -1: none yet
	next          int // the first rule not looked at yet
	sniffed       bool
	metadata      adapter.InboundContext // as the last matched rule saw it
	notEvaluated  []RuleNotEvaluatedLx
}

// recordMatchLx is called by ruleMatchedLx for a connection with a trace, before
// the action of the rule is applied.
func recordMatchLx(ctx context.Context, metadata *adapter.InboundContext, index int) {
	if recorder, _ := ctx.Value(matchRecorderKeyLx{}).(*matchRecorderLx); recorder != nil {
		recorder.matched(metadata, index)
	}
}

func (m *matchRecorderLx) matched(metadata *adapter.InboundContext, index int) {
	m.evaluate(metadata, index)
	m.last = index
	m.metadata = *metadata
	action, isSniff := m.router.rules[index].Action().(*R.RuleActionSniff)
	if !isSniff || sniff.Skip(metadata) {
		return
	}
	onlyStream := len(action.StreamSniffers) > 0 && len(action.PacketSniffers) == 0
	onlyPacket := len(action.PacketSniffers) > 0 && len(action.StreamSniffers) == 0
	if metadata.Network == N.NetworkUDP && onlyStream || metadata.Network == N.NetworkTCP && onlyPacket {
		return
	}
	m.sniffed = true
	// The router skips the sniffer when the protocol is known already. These
	// protocols carry the name next to it.
	switch metadata.Protocol {
	case C.ProtocolTLS, C.ProtocolHTTP, C.ProtocolQUIC:
		if metadata.Domain == "" {
			metadata.Domain = m.sniffedDomain
		}
	}
}

// evaluate looks at the rules up to index: they all saw the same connection.
func (m *matchRecorderLx) evaluate(metadata *adapter.InboundContext, index int) {
	var missing R.MissingLx
	if metadata.Destination.IsDomain() && len(metadata.DestinationAddresses) == 0 {
		missing |= R.MissingAddressLx
	}
	// Without a sniff rule the router of a real connection would not know them
	// either, and the rules on them do not match.
	if m.sniffed {
		if metadata.Domain == "" && !metadata.Destination.IsDomain() {
			missing |= R.MissingDomainLx
		}
		if metadata.Protocol == "" {
			missing |= R.MissingProtocolLx
		}
		if metadata.Client == "" && (metadata.Protocol == "" || metadata.Protocol == C.ProtocolQUIC) {
			missing |= R.MissingClientLx
		}
	}
	for ; m.next <= index; m.next++ {
		rule := m.router.rules[m.next]
		if reason := R.NotEvaluatedLx(rule, *metadata, missing); reason != "" {
			m.notEvaluated = append(m.notEvaluated, RuleNotEvaluatedLx{m.next, rule, reason})
		}
	}
}

// matchConnLx gives the sniffer the first bytes of the client and then a timeout
// at once: nothing will ever come, so there is nothing to wait for.
type matchConnLx struct {
	payload []byte
}

func (c *matchConnLx) Read(p []byte) (int, error) {
	if len(c.payload) == 0 {
		return 0, os.ErrDeadlineExceeded
	}
	n := copy(p, c.payload)
	c.payload = c.payload[n:]
	return n, nil
}

func (c *matchConnLx) Write(p []byte) (int, error)      { return len(p), nil }
func (c *matchConnLx) Close() error                     { return nil }
func (c *matchConnLx) LocalAddr() net.Addr              { return M.Socksaddr{} }
func (c *matchConnLx) RemoteAddr() net.Addr             { return M.Socksaddr{} }
func (c *matchConnLx) SetDeadline(time.Time) error      { return nil }
func (c *matchConnLx) SetReadDeadline(time.Time) error  { return nil }
func (c *matchConnLx) SetWriteDeadline(time.Time) error { return nil }

type matchPacketConnLx struct {
	*matchConnLx
}

func (c matchPacketConnLx) ReadPacket(*buf.Buffer) (M.Socksaddr, error) {
	return M.Socksaddr{}, os.ErrDeadlineExceeded
}

func (c matchPacketConnLx) WritePacket(buffer *buf.Buffer, _ M.Socksaddr) error {
	buffer.Release()
	return nil
}
