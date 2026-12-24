package lxmtu

import (
	"sort"
	"strconv"
	"strings"

	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

// Resolver walks the detour graph of a config (outbounds + endpoints, one tag
// namespace) and aligns every node that sits on top of an IP tunnel (SPEC 120
// §2.1–2.2, §3 "detour"). It mutates the typed option structs in place, before
// the nodes are created, so the upstream constructors read aligned values.
type Resolver struct {
	policy Policy
	order  []string
	nodes  map[string]*node

	capacities map[string]capacity
	visiting   map[string]bool
	aligning   map[string]alignState
	effective  map[string]uint32
	decisions  map[string][]Decision
}

type node struct {
	tag      string
	typeName string
	options  any
}

type capacity struct {
	value   int
	reason  string
	warning string
}

type alignState uint8

const (
	alignPending alignState = iota
	alignInProgress
	alignDone
)

// NewResolver indexes the nodes of a config. Unknown detour / group member
// tags are treated as unlimited: the start-up dependency check reports them.
func NewResolver(outbounds []option.Outbound, endpoints []option.Endpoint, policy Policy) *Resolver {
	r := &Resolver{
		policy:     policy,
		nodes:      make(map[string]*node, len(outbounds)+len(endpoints)),
		capacities: make(map[string]capacity),
		visiting:   make(map[string]bool),
		aligning:   make(map[string]alignState),
		effective:  make(map[string]uint32),
		decisions:  make(map[string][]Decision),
	}
	for i := range outbounds {
		r.index(outbounds[i].Tag, outbounds[i].Type, outbounds[i].Options)
	}
	for i := range endpoints {
		r.index(endpoints[i].Tag, endpoints[i].Type, endpoints[i].Options)
	}
	return r
}

func (r *Resolver) index(tag, typeName string, options any) {
	if _, duplicate := r.nodes[tag]; duplicate {
		return
	}
	r.nodes[tag] = &node{tag: tag, typeName: typeName, options: options}
	r.order = append(r.order, tag)
}

// Validate checks the policy against the config: every excepted tag must
// name a node.
func (r *Resolver) Validate() error {
	var unknown []string
	for tag := range r.policy.Except {
		if _, found := r.nodes[tag]; !found {
			unknown = append(unknown, tag)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return E.New("lx.detour.except_outbounds: unknown outbound/endpoint tag: ", strings.Join(unknown, ", "))
}

// Align aligns every node and returns the decisions in config order. In
// ModeOff nothing is touched and only chromeParrotWarnings are returned.
func (r *Resolver) Align() ([]Decision, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	if r.policy.Mode == ModeOff {
		return r.chromeParrotWarnings(), nil
	}
	for _, tag := range r.order {
		r.alignNode(tag)
	}
	var decisions []Decision
	for _, tag := range r.order {
		decisions = append(decisions, r.decisions[tag]...)
	}
	return decisions, nil
}

// Capacity is how many bytes of IP packet the node carries for a node above
// it (SPEC 120 §2.1): a tunnel's effective mtu, a group's minimum, a node
// with detour its detour's capacity, anything else Unlimited. reason names
// the limiting tunnel ("warp[masque] mtu 1280", "… via sel"); warning is set
// when the capacity is Unlimited for a reason worth logging (tuic in native
// relay mode, a chain as target).
func (r *Resolver) Capacity(tag string) (int, string, string) {
	if memo, done := r.capacities[tag]; done {
		return memo.value, memo.reason, memo.warning
	}
	if r.visiting[tag] {
		// A detour cycle; the dependency check at start rejects it.
		return Unlimited, "", ""
	}
	r.visiting[tag] = true
	result := r.capacityOf(tag)
	delete(r.visiting, tag)
	r.capacities[tag] = result
	return result.value, result.reason, result.warning
}

func (r *Resolver) capacityOf(tag string) capacity {
	n := r.nodes[tag]
	if n == nil {
		return capacity{value: Unlimited}
	}
	switch options := n.options.(type) {
	case *option.WireGuardEndpointOptions, *option.MASQUEClientEndpointOptions,
		*option.OpenVPNClientEndpointOptions, *option.OpenConnectEndpointOptions:
		return r.tunnelCapacity(n)
	case *option.TailscaleEndpointOptions:
		mtu := options.SystemInterfaceMTU
		if mtu == 0 {
			mtu = DefaultTailscaleMTU
		}
		return capacity{value: int(mtu), reason: describeTunnel(n, mtu)}
	case *option.SelectorOutboundOptions:
		return r.groupCapacity(n, option.OutboundTagsLx(options.Outbounds))
	case *option.URLTestOutboundOptions:
		return r.groupCapacity(n, option.OutboundTagsLx(options.Outbounds))
	case *option.ChainOutboundOptions:
		// lx: SPEC 165 — a chain carries what its top hop carries.
		if len(options.Outbounds) == 0 {
			return capacity{value: Unlimited}
		}
		value, reason, warning := r.Capacity(tag + "#" + strconv.Itoa(len(options.Outbounds)-1))
		return capacity{value: value, reason: reason, warning: warning}
	case *option.ChainHopOutboundOptions:
		// lx: SPEC 165 М2 — the position may be disabled or pick direct, then
		// the hop below carries the packet: the minimum works in every state.
		value, reason, warning := r.Capacity(options.Outbound)
		result := capacity{value: value, reason: reason, warning: warning}
		if options.Below != "" {
			belowValue, belowReason, belowWarning := r.Capacity(options.Below)
			if belowValue < result.value {
				result = capacity{value: belowValue, reason: belowReason}
			}
			if result.value == Unlimited && result.warning == "" {
				result.warning = belowWarning
			}
		}
		if result.value != Unlimited {
			result.warning = ""
		}
		return result
	}
	// lx: SPEC 144 §2.1 — every other node is a boundary. A proxy delivers
	// the packet of the node above whole, as a byte stream (TCP re-segments
	// under it) or by its own fragmentation (hysteria2/tuic UDP), so whatever
	// lies under its detour does not limit the node above; direct has no IP
	// layer at all. Only tunnels and groups carry a capacity upwards.
	return capacity{value: Unlimited}
}

// tunnelCapacity is the tunnel's effective mtu, i.e. after its own alignment
// (recursively down the detour graph). 0 (openvpn/openconnect without mtu)
// is Unlimited: we do not know the value the tunnel will negotiate. A
// masque-client that may run over HTTP/3 carries at most MASQUEHTTP3MTU.
func (r *Resolver) tunnelCapacity(n *node) capacity {
	mtu := r.alignNode(n.tag)
	if mtu == 0 {
		return capacity{value: Unlimited}
	}
	return limitMASQUE(n, capacity{value: int(mtu), reason: describeTunnel(n, mtu)})
}

func describeTunnel(n *node, mtu uint32) string {
	return n.tag + "[" + n.typeName + "] mtu " + strconv.Itoa(int(mtu))
}

// groupCapacity is the minimum over all members (SPEC 120 §2.5): the only
// value that works in every state of the group without recreating the node
// above. The warning of an unlimited member is reported only when the group
// as a whole is unlimited, as the chain does.
func (r *Resolver) groupCapacity(n *node, members []string) capacity {
	result := capacity{value: Unlimited}
	for _, member := range members {
		value, reason, warning := r.Capacity(member)
		if value < result.value {
			result.value = value
			result.reason = reason + " via " + n.tag
		}
		if value == Unlimited && warning != "" && result.warning == "" {
			result.warning = warning
		}
	}
	if result.value != Unlimited {
		result.warning = ""
	}
	return result
}

func detourOf(options any) string {
	wrapper, ok := options.(option.DialerOptionsWrapper)
	if !ok {
		return ""
	}
	return wrapper.TakeDialerOptions().Detour.Tag
}

// alignNode aligns one node (memoised) and returns its effective mtu when it
// is a tunnel, 0 otherwise. Re-entry through a detour cycle returns the
// configured value and records nothing.
func (r *Resolver) alignNode(tag string) uint32 {
	switch r.aligning[tag] {
	case alignDone:
		return r.effective[tag]
	case alignInProgress:
		return r.configuredMTU(tag)
	}
	r.aligning[tag] = alignInProgress
	r.effective[tag] = r.alignOf(tag)
	r.aligning[tag] = alignDone
	return r.effective[tag]
}

func (r *Resolver) configuredMTU(tag string) uint32 {
	n := r.nodes[tag]
	if n == nil {
		return 0
	}
	mtu, _, _ := tunnelFields(n)
	return mtu
}

// tunnelPadding is the AmneziaWG s4 of a WireGuard node (SPEC 144 §2.3), 0
// for anything else.
func tunnelPadding(n *node) uint32 {
	if options, ok := n.options.(*option.WireGuardEndpointOptions); ok {
		return options.S4
	}
	return 0
}

// carriesIPv6 reports whether the tunnel has an IPv6 address inside, i.e.
// whether the IPv6 floor applies (SPEC 144 §2.2): a WireGuard endpoint with
// an IPv6 prefix in `address`; masque always, CONNECT-IP assigns both
// families.
func carriesIPv6(n *node) bool {
	switch options := n.options.(type) {
	case *option.WireGuardEndpointOptions:
		for _, prefix := range options.Address {
			if prefix.Addr().Is6() {
				return true
			}
		}
		return false
	case *option.MASQUEClientEndpointOptions:
		return true
	}
	return false
}

// tunnelFields reads the mtu (default applied), the server used for the
// address family and whether the mtu was explicit.
func tunnelFields(n *node) (mtu uint32, server string, explicit bool) {
	switch options := n.options.(type) {
	case *option.WireGuardEndpointOptions:
		mtu = options.MTU
		if len(options.Peers) > 0 {
			server = options.Peers[0].Address
		}
	case *option.MASQUEClientEndpointOptions:
		mtu = options.MTU
		server = options.Server
	case *option.OpenVPNClientEndpointOptions:
		mtu = options.MTU
		server = options.Server
	case *option.OpenConnectEndpointOptions:
		mtu = options.MTU
		server = options.Server
	default:
		return 0, "", false
	}
	explicit = mtu != 0
	if !explicit {
		mtu = TunnelDefaultMTU(n.typeName, tunnelPadding(n))
	}
	if masque, isMASQUE := n.options.(*option.MASQUEClientEndpointOptions); isMASQUE && masque.MTUByProfile { // lx: SPEC 196
		explicit = false
	}
	return mtu, server, explicit
}

func setTunnelMTU(n *node, mtu uint32) {
	switch options := n.options.(type) {
	case *option.WireGuardEndpointOptions:
		options.MTU = mtu
	case *option.MASQUEClientEndpointOptions:
		options.MTU = mtu
	}
}

// quicFields returns the QUIC options of a hysteria2/tuic/hysteria node.
func quicFields(n *node) (quic *option.QUICOptions, server string, ok bool) {
	switch options := n.options.(type) {
	case *option.Hysteria2OutboundOptions:
		return &options.QUICOptions, options.Server, true
	case *option.TUICOutboundOptions:
		return &options.QUICOptions, options.Server, true
	case *option.HysteriaOutboundOptions:
		return &options.QUICOptions, options.Server, true
	}
	return nil, "", false
}

func (r *Resolver) record(tag string, decision Decision) {
	r.decisions[tag] = append(r.decisions[tag], decision)
}

// alignOf computes and applies the decisions of one node; returns the
// effective mtu for tunnels.
func (r *Resolver) alignOf(tag string) uint32 {
	n := r.nodes[tag]
	if n == nil {
		return 0
	}
	if quic, server, isQUIC := quicFields(n); isQUIC {
		r.alignQUIC(n, quic, server)
		return 0
	}
	mtu, server, explicit := tunnelFields(n)
	if !IsTunnelType(n.typeName) {
		return 0
	}
	detour := detourOf(n.options)
	if detour == "" {
		return mtu
	}
	value, reason, warning := r.Capacity(detour)
	if value == Unlimited {
		if warning != "" {
			r.record(tag, Decision{Tag: tag, Field: "mtu", Configured: mtu, Effective: mtu, Explicit: explicit, Warning: warning})
		}
		return mtu
	}
	padding := tunnelPadding(n)
	overhead, known := TunnelOverhead(n.typeName, server, padding)
	if !known {
		r.record(tag, Decision{
			Tag: tag, Field: "mtu", Configured: mtu, Effective: mtu, Explicit: explicit,
			Reason:  "kept (overhead of " + n.typeName + " unknown)",
			Warning: tag + "[" + n.typeName + "] mtu not aligned: overhead of " + n.typeName + " is unknown (detour " + reason + ")",
		})
		return mtu
	}
	limit := value - overhead
	reason = "detour " + reason + " " + OverheadText(overhead, server, padding)
	below := detour
	if limit <= 0 {
		r.record(tag, Decision{
			Tag: tag, Field: "mtu", Configured: mtu, Effective: mtu, Explicit: explicit,
			Warning: tag + " mtu not aligned: capacity below too small (" + reason + ")",
		})
		return mtu
	}
	size, floored := FloorIPv6(limit, carriesIPv6(n))
	if floored {
		reason += "; floor " + strconv.Itoa(IPv6MinimumMTU)
	}
	decision := r.policy.Apply(tag, "mtu", mtu, explicit, uint32(size), reason)
	decision.Below, decision.Overhead = below, overhead // lx: SPEC 165 М4
	if decision.Changed {
		setTunnelMTU(n, decision.Effective)
	}
	if floored && decision.Effective > uint32(limit) && r.policy.Mode != ModeOff {
		decision.Warning = joinWarning(decision.Warning, FloorWarning(tag, decision.Effective, limit, reason))
	}
	r.record(tag, decision)
	return decision.Effective
}

// alignQUIC derives initial_packet_size = capacity − ip/udp − obfs, clamped to the
// QUIC range, and turns PMTUD off with it (SPEC 120 §2.2, §2.4). An explicit
// value is left alone in fill, lowered in clamp; PMTUD is only touched
// together with the value. A Chrome-parroting node has a size of its own:
// alignChromeParrot.
func (r *Resolver) alignQUIC(n *node, quic *option.QUICOptions, server string) {
	detour := detourOf(n.options)
	if detour == "" {
		return
	}
	value, reason, warning := r.Capacity(detour)
	if value == Unlimited {
		if warning != "" {
			r.record(n.tag, Decision{Tag: n.tag, Field: "initial_packet_size", Configured: uint32(quic.InitialPacketSize), Effective: uint32(quic.InitialPacketSize), Explicit: quic.InitialPacketSize != 0, Warning: warning})
		}
		return
	}
	obfuscation := obfsOf(n)
	overhead := IPUDP(server) + obfuscation.overhead
	limit := value - overhead
	frameWarning := ""
	if !r.policy.Excepted(n.tag) {
		frameWarning = obfuscation.frameWarning(n.tag, reason, server, value)
	}
	reason = quicReason(reason, server, obfuscation)
	configured := uint32(quic.InitialPacketSize)
	if options := chromeParrotOptions(n); options != nil {
		decision := r.alignChromeParrot(n, options, limit, reason, Decision{
			Tag: n.tag, Field: "initial_packet_size", Configured: configured, Effective: configured, Explicit: configured != 0,
			Below: detour, Overhead: overhead,
		})
		decision.Warning = joinWarning(decision.Warning, frameWarning)
		r.record(n.tag, decision)
		return
	}
	size, raised := QUICClamp(limit)
	size = min(size, quicSizeCeiling(obfuscation))
	decision := r.policy.Apply(n.tag, "initial_packet_size", configured, configured != 0, uint32(size), reason)
	decision.Below, decision.Overhead = detour, overhead // lx: SPEC 165 М4
	if decision.Changed {
		quic.InitialPacketSize = int(decision.Effective)
		decision.PMTUDDisabled = !quic.DisablePathMTUDiscovery
		quic.DisablePathMTUDiscovery = true
		decision.Reason += "; pmtud off"
	}
	if raised && (decision.Changed || decision.Warning != "") {
		decision.Warning = joinWarning(decision.Warning, quicMinimumWarning(n.tag, size, limit))
	}
	decision.Warning = joinWarning(decision.Warning, frameWarning)
	r.record(n.tag, decision)
}

func joinWarning(existing, added string) string {
	if existing == "" || added == "" {
		return existing + added
	}
	return existing + "; " + added
}
