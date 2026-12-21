package option

import (
	"bytes"
	"net/netip"
	"sort"
	"strconv"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/schema"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"
)

// lx: SPEC 187 — lx.fast_fail and the tcp_lookahead key of the sniff action.
// The rules are in SPECS/TASKS/187-FAST_FAIL/ALGORITHM.md: C1–C9, and on the
// 1.15 line §10 (K1–K10).

// LXFastFail is lx.fast_fail on the 1.15 line (ALGORITHM §10.2): true, false
// or an object {auto, ipv6_probe}. Value is set for the boolean forms; an
// object sets the keys it names, a key not named takes its default (K2).
type LXFastFail struct {
	Value     *bool
	Auto      *LXFastFailAuto
	IPv6Probe *LXFastFailIPv6Probe
}

// LXFastFailAuto is lx.fast_fail.auto (K3): true, false or an object of
// ip_version, allowed_ips, network; a key not named is true.
type LXFastFailAuto struct {
	Value      *bool
	IPVersion  *bool
	AllowedIPs *bool
	Network    *bool
}

// LXFastFailIPv6Probe is lx.fast_fail.ipv6_probe (K4): true, false or an
// object of exclude, addresses, ttl, timeout; a key not named takes its
// default, a list given replaces the default list.
type LXFastFailIPv6Probe struct {
	Value     *bool
	Exclude   *[]string
	Addresses *[]string
	TTL       *badoption.Duration
	Timeout   *badoption.Duration
}

// The defaults of K1.
var (
	lxFastFailDefaultExclude   = []string{C.TypeWireGuard, C.TypeOpenVPNClient, C.TypeOpenConnect, C.TypeMASQUEClient}
	lxFastFailDefaultAddresses = []string{"2606:4700:4700::1111", "2001:4860:4860::8888", "2400:3200::1", "1.1.1.1", "8.8.8.8", "223.5.5.5"}
)

const (
	lxFastFailDefaultTTL     = 30 * time.Minute
	lxFastFailDefaultTimeout = 5 * time.Second
)

// lxFastFailOutboundTypes are the types exclude may name: the outbound and
// endpoint types of the client side (K4).
var lxFastFailOutboundTypes = map[string]bool{
	C.TypeDirect: true, C.TypeBridge: true, C.TypeBlock: true, C.TypeDNS: true,
	C.TypeSOCKS: true, C.TypeHTTP: true, C.TypeShadowsocks: true, C.TypeSnell: true,
	C.TypeVMess: true, C.TypeTrojan: true, C.TypeNaive: true, C.TypeWireGuard: true,
	C.TypeHysteria: true, C.TypeTor: true, C.TypeSSH: true, C.TypeShadowTLS: true,
	C.TypeAnyTLS: true, C.TypeShadowsocksR: true, C.TypeVLESS: true, C.TypeTUIC: true,
	C.TypeHysteria2: true, C.TypeIKEv2Client: true, C.TypeSSTPClient: true,
	C.TypeOpenConnect: true, C.TypeOpenVPNClient: true, C.TypeMASQUEClient: true,
	C.TypeTailscale: true, C.TypeTailcat: true, C.TypeTrustTunnel: true,
	C.TypeSelector: true, C.TypeURLTest: true, C.TypeChain: true, C.TypeImpair: true,
}

func (o *LXFastFail) UnmarshalJSON(content []byte) error {
	value, isBool, isObject := lxBoolOrObject(content)
	if isBool {
		*o = LXFastFail{Value: &value}
		return nil
	}
	if !isObject {
		return E.New("lx.fast_fail must be true, false or an object")
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(content, &keys); err != nil {
		return E.New("lx.fast_fail must be true, false or an object")
	}
	var options LXFastFail
	for _, key := range lxSortedKeys(keys) {
		raw := keys[key]
		switch key {
		case "auto":
			var auto LXFastFailAuto
			if err := auto.unmarshal(raw); err != nil {
				return err
			}
			options.Auto = &auto
		case "ipv6_probe":
			var probe LXFastFailIPv6Probe
			if err := probe.unmarshal(raw); err != nil {
				return err
			}
			options.IPv6Probe = &probe
		case "ip_version", "allowed_ips":
			return E.New("lx.fast_fail.", key, " is the form of the 1.14 line; here it is lx.fast_fail.auto.", key)
		default:
			return E.New("lx.fast_fail: unknown key ", key)
		}
	}
	*o = options
	return nil
}

func (o *LXFastFailAuto) unmarshal(content []byte) error {
	value, isBool, isObject := lxBoolOrObject(content)
	if isBool {
		*o = LXFastFailAuto{Value: &value}
		return nil
	}
	var keys map[string]json.RawMessage
	if !isObject || json.Unmarshal(content, &keys) != nil {
		return E.New("lx.fast_fail.auto must be true, false or an object")
	}
	var options LXFastFailAuto
	for _, key := range lxSortedKeys(keys) {
		var target **bool
		switch key {
		case "ip_version":
			target = &options.IPVersion
		case "allowed_ips":
			target = &options.AllowedIPs
		case "network":
			target = &options.Network
		default:
			return E.New("lx.fast_fail.auto: unknown key ", key)
		}
		check, isCheckBool, _ := lxBoolOrObject(keys[key])
		if !isCheckBool {
			return E.New("lx.fast_fail.auto.", key, " must be true or false")
		}
		*target = &check
	}
	*o = options
	return nil
}

func (o *LXFastFailIPv6Probe) unmarshal(content []byte) error {
	value, isBool, isObject := lxBoolOrObject(content)
	if isBool {
		*o = LXFastFailIPv6Probe{Value: &value}
		return nil
	}
	var keys map[string]json.RawMessage
	if !isObject || json.Unmarshal(content, &keys) != nil {
		return E.New("lx.fast_fail.ipv6_probe must be true, false or an object")
	}
	var options LXFastFailIPv6Probe
	for _, key := range lxSortedKeys(keys) {
		raw := keys[key]
		switch key {
		case "exclude":
			types, ok := lxStringList(raw)
			if !ok {
				return E.New("lx.fast_fail.ipv6_probe.exclude must be a list of outbound types")
			}
			for _, outboundType := range types {
				if !lxFastFailOutboundTypes[outboundType] {
					return E.New("lx.fast_fail.ipv6_probe.exclude: unknown outbound type ", outboundType)
				}
			}
			options.Exclude = &types
		case "addresses":
			addresses, ok := lxStringList(raw)
			if !ok {
				return E.New(errLXFastFailProbeAddresses)
			}
			if len(addresses) == 0 {
				return E.New("lx.fast_fail.ipv6_probe.addresses: empty list; list the addresses, or leave the key out")
			}
			var has4, has6 bool
			for _, content := range addresses {
				address, ok := lxProbeAddress(content)
				if !ok {
					return E.New(errLXFastFailProbeAddresses)
				}
				has4 = has4 || address.Is4()
				has6 = has6 || address.Is6()
			}
			if !has4 || !has6 {
				return E.New(errLXFastFailProbeFamilies)
			}
			options.Addresses = &addresses
		case "ttl", "timeout":
			var duration badoption.Duration
			if duration.UnmarshalJSON(raw) != nil || duration <= 0 {
				return E.New("lx.fast_fail.ipv6_probe.", key, " must be a positive duration")
			}
			if key == "ttl" {
				options.TTL = &duration
			} else {
				options.Timeout = &duration
			}
		default:
			return E.New("lx.fast_fail.ipv6_probe: unknown key ", key)
		}
	}
	*o = options
	return nil
}

// The errors of ipv6_probe.addresses. The list carries the IPv6 addresses of
// the probe and the IPv4 addresses of its control attempt.
const (
	errLXFastFailProbeAddresses = "lx.fast_fail.ipv6_probe.addresses must be a list of IP addresses"
	errLXFastFailProbeFamilies  = "lx.fast_fail.ipv6_probe.addresses needs at least one IPv6 address (the probe) and one IPv4 address (the control)"
)

// lxProbeAddress parses an IP address written as numbers: no zone, no
// IPv4-mapped form.
func lxProbeAddress(content string) (netip.Addr, bool) {
	address, err := netip.ParseAddr(content)
	if err != nil || address.Is4In6() || address.Zone() != "" {
		return netip.Addr{}, false
	}
	return address, true
}

// lxStringList reads a JSON list of strings; an empty list is a list.
func lxStringList(content []byte) ([]string, bool) {
	if !bytes.HasPrefix(bytes.TrimSpace(content), []byte("[")) {
		return nil, false
	}
	list := []string{}
	if json.Unmarshal(content, &list) != nil {
		return nil, false
	}
	return list, true
}

// lxSortedKeys gives the keys of an object in a stable order, so the first
// error of a config is always the same one.
func lxSortedKeys(keys map[string]json.RawMessage) []string {
	sorted := make([]string, 0, len(keys))
	for key := range keys {
		sorted = append(sorted, key)
	}
	sort.Strings(sorted)
	return sorted
}

type lxFastFailObject struct {
	Auto      *LXFastFailAuto      `json:"auto,omitempty"`
	IPv6Probe *LXFastFailIPv6Probe `json:"ipv6_probe,omitempty"`
}

type lxFastFailAutoObject struct {
	IPVersion  *bool `json:"ip_version,omitempty"`
	AllowedIPs *bool `json:"allowed_ips,omitempty"`
	Network    *bool `json:"network,omitempty"`
}

type lxFastFailIPv6ProbeObject struct {
	Exclude   *[]string           `json:"exclude,omitempty"`
	Addresses *[]string           `json:"addresses,omitempty"`
	TTL       *badoption.Duration `json:"ttl,omitempty"`
	Timeout   *badoption.Duration `json:"timeout,omitempty"`
}

// MarshalJSON gives the canonical form (K9): true stays true, an object keeps
// the keys as written; an empty exclude stays an empty list.
func (o LXFastFail) MarshalJSON() ([]byte, error) {
	if o.Value != nil {
		return json.Marshal(*o.Value)
	}
	return json.Marshal(lxFastFailObject{Auto: o.Auto, IPv6Probe: o.IPv6Probe})
}

func (o LXFastFailAuto) MarshalJSON() ([]byte, error) {
	if o.Value != nil {
		return json.Marshal(*o.Value)
	}
	return json.Marshal(lxFastFailAutoObject{IPVersion: o.IPVersion, AllowedIPs: o.AllowedIPs, Network: o.Network})
}

func (o *LXFastFailAuto) UnmarshalJSON(content []byte) error {
	return o.unmarshal(content)
}

func (o LXFastFailIPv6Probe) MarshalJSON() ([]byte, error) {
	if o.Value != nil {
		return json.Marshal(*o.Value)
	}
	return json.Marshal(lxFastFailIPv6ProbeObject{Exclude: o.Exclude, Addresses: o.Addresses, TTL: o.TTL, Timeout: o.Timeout})
}

func (o *LXFastFailIPv6Probe) UnmarshalJSON(content []byte) error {
	return o.unmarshal(content)
}

func (o LXFastFail) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("LXFastFail", func() (*schema.Node, error) {
		auto := schema.StrictObject()
		auto.Properties.Put("ip_version", schema.BooleanNode())
		auto.Properties.Put("allowed_ips", schema.BooleanNode())
		auto.Properties.Put("network", schema.BooleanNode())
		probe := schema.StrictObject()
		probe.Properties.Put("exclude", &schema.Node{Type: "array", Items: &schema.Node{Type: "string"}})
		probe.Properties.Put("addresses", &schema.Node{Type: "array", Items: &schema.Node{Type: "string"}})
		probe.Properties.Put("ttl", &schema.Node{Type: "string"})
		probe.Properties.Put("timeout", &schema.Node{Type: "string"})
		object := schema.StrictObject()
		object.Properties.Put("auto", schema.AnyOf(schema.BooleanNode(), auto))
		object.Properties.Put("ipv6_probe", schema.AnyOf(schema.BooleanNode(), probe))
		return schema.AnyOf(schema.BooleanNode(), object), nil
	})
}

// Resolve gives the set F (K1–K5); a nil block is off. A key not named takes
// its default at every level.
func (o *LXFastFail) Resolve() LXFastFailResolved {
	if o == nil || (o.Value != nil && !*o.Value) {
		return LXFastFailResolved{}
	}
	auto, probe := o.Auto, o.IPv6Probe
	if o.Value != nil {
		auto, probe = nil, nil
	}
	resolved := LXFastFailResolved{
		IPVersion:  auto.check(func(a *LXFastFailAuto) *bool { return a.IPVersion }),
		AllowedIPs: auto.check(func(a *LXFastFailAuto) *bool { return a.AllowedIPs }),
		Network:    auto.check(func(a *LXFastFailAuto) *bool { return a.Network }),
	}
	if probe == nil || probe.Value == nil || *probe.Value {
		resolved.IPv6Probe = true
		resolved.Probe = probe.resolve()
	}
	return resolved
}

func (o *LXFastFailAuto) check(key func(*LXFastFailAuto) *bool) bool {
	if o == nil {
		return true
	}
	if o.Value != nil {
		return *o.Value
	}
	value := key(o)
	return value == nil || *value
}

func (o *LXFastFailIPv6Probe) resolve() *LXFastFailProbeResolved {
	resolved := &LXFastFailProbeResolved{
		Exclude: make(map[string]bool),
		TTL:     lxFastFailDefaultTTL,
		Timeout: lxFastFailDefaultTimeout,
	}
	exclude, addresses := lxFastFailDefaultExclude, lxFastFailDefaultAddresses
	if o != nil && o.Value == nil {
		if o.Exclude != nil {
			exclude = *o.Exclude
		}
		if o.Addresses != nil {
			addresses = *o.Addresses
		}
		if o.TTL != nil {
			resolved.TTL = o.TTL.Build()
		}
		if o.Timeout != nil {
			resolved.Timeout = o.Timeout.Build()
		}
	}
	for _, outboundType := range exclude {
		resolved.Exclude[outboundType] = true
	}
	for _, content := range addresses {
		if address, ok := lxProbeAddress(content); ok {
			resolved.Addresses = append(resolved.Addresses, address)
		}
	}
	return resolved
}

// LXFastFailResolved is the set F of judgements turned on by lx.fast_fail:
// the checks of auto and the IPv6 probe (K5). Probe carries the parameters of
// the probe; it stays set when a tcp_lookahead line narrows IPv6Probe off.
type LXFastFailResolved struct {
	IPVersion  bool
	AllowedIPs bool
	Network    bool
	IPv6Probe  bool
	Probe      *LXFastFailProbeResolved
}

// LXFastFailProbeResolved is the resolved lx.fast_fail.ipv6_probe (K4).
type LXFastFailProbeResolved struct {
	Exclude   map[string]bool
	Addresses []netip.Addr
	TTL       time.Duration
	Timeout   time.Duration
}

// Enabled reports whether fast-fail is on: F is not empty (C1, K5).
func (r LXFastFailResolved) Enabled() bool {
	return r.IPVersion || r.AllowedIPs || r.Network || r.IPv6Probe
}

// FastFailOrOff returns the resolved lx.fast_fail; a nil *LXResolved is off.
func (r *LXResolved) FastFailOrOff() LXFastFailResolved {
	if r == nil {
		return LXFastFailResolved{}
	}
	return r.FastFail
}

// LXTCPLookahead is the tcp_lookahead key of the sniff action (C4, K7): true,
// false or an object {ip_version: [4, 6], allowed_ips, network}. Value is set
// for the boolean forms; IPVersion is the list as written, nil when the key is
// absent.
type LXTCPLookahead struct {
	Value      *bool
	IPVersion  []int
	AllowedIPs *bool
	Network    *bool
}

type lxTCPLookaheadObject struct {
	IPVersion  []int `json:"ip_version,omitempty"`
	AllowedIPs *bool `json:"allowed_ips,omitempty"`
	Network    *bool `json:"network,omitempty"`
}

const errLXTCPLookaheadIPVersion = "tcp_lookahead.ip_version must be a list of IP versions: 4, 6"

func (o *LXTCPLookahead) UnmarshalJSON(content []byte) error {
	value, isBool, isObject := lxBoolOrObject(content)
	if isBool {
		*o = LXTCPLookahead{Value: &value}
		return nil
	}
	if !isObject {
		return E.New("tcp_lookahead must be true, false or an object")
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(content, &keys); err != nil {
		return E.New("tcp_lookahead must be true, false or an object")
	}
	var options LXTCPLookahead
	for _, key := range lxSortedKeys(keys) {
		raw := keys[key]
		switch key {
		case "ip_version":
			versions, err := parseLXTCPLookaheadIPVersion(raw)
			if err != nil {
				return err
			}
			options.IPVersion = versions
		case "allowed_ips", "network":
			check, isCheckBool, _ := lxBoolOrObject(raw)
			if !isCheckBool {
				return E.New("tcp_lookahead.", key, " must be true or false")
			}
			if key == "allowed_ips" {
				options.AllowedIPs = &check
			} else {
				options.Network = &check
			}
		default:
			return E.New("tcp_lookahead: unknown key ", key)
		}
	}
	*o = options
	return nil
}

// parseLXTCPLookaheadIPVersion reads the list from the raw JSON: the empty
// list must be caught here, since a re-marshal of the rule action collapses []
// into an absent key, which means "both versions, no check".
func parseLXTCPLookaheadIPVersion(content []byte) ([]int, error) {
	var elements []json.RawMessage
	if !bytes.HasPrefix(bytes.TrimSpace(content), []byte("[")) || json.Unmarshal(content, &elements) != nil {
		return nil, E.New(errLXTCPLookaheadIPVersion)
	}
	if len(elements) == 0 {
		return nil, E.New("tcp_lookahead.ip_version: empty list; list the versions, or leave the key out")
	}
	versions := make([]int, 0, len(elements))
	for _, element := range elements {
		version, err := strconv.Atoi(string(bytes.TrimSpace(element)))
		if err != nil || (version != 4 && version != 6) {
			return nil, E.New(errLXTCPLookaheadIPVersion)
		}
		versions = append(versions, version)
	}
	return versions, nil
}

func (o LXTCPLookahead) MarshalJSON() ([]byte, error) {
	if o.Value != nil {
		return json.Marshal(*o.Value)
	}
	return json.Marshal(lxTCPLookaheadObject{IPVersion: o.IPVersion, AllowedIPs: o.AllowedIPs, Network: o.Network})
}

func (o LXTCPLookahead) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("LXTCPLookahead", func() (*schema.Node, error) {
		object := schema.StrictObject()
		object.Properties.Put("ip_version", &schema.Node{Type: "array", Items: &schema.Node{Type: "integer", Enum: []any{4, 6}}})
		object.Properties.Put("allowed_ips", schema.BooleanNode())
		object.Properties.Put("network", schema.BooleanNode())
		return schema.AnyOf(schema.BooleanNode(), object), nil
	})
}

// Enabled reports whether the key turns the lookahead on: true, or an object
// with a check turned on (C4); an object without one equals false.
func (o *LXTCPLookahead) Enabled() bool {
	if o == nil {
		return false
	}
	if o.Value != nil {
		return *o.Value
	}
	return len(o.IPVersion) > 0 || lxTrue(o.AllowedIPs) || lxTrue(o.Network)
}

// Admits reports whether TCP of the IP version enters the lookahead at this
// line (C4, L1): true and an object without ip_version admit both versions.
func (o *LXTCPLookahead) Admits(version int) bool {
	if !o.Enabled() {
		return false
	}
	if o.Value != nil || o.IPVersion == nil {
		return true
	}
	for _, listed := range o.IPVersion {
		if listed == version {
			return true
		}
	}
	return false
}

// Checks gives the judgements of this line: true takes all of F, the probe
// included; an object only the ones it names, and its ip_version list turns on
// both auto.ip_version and the probe (K7). The cross check of ResolveLX (K8)
// keeps an object inside F.
func (o *LXTCPLookahead) Checks(fastFail LXFastFailResolved) LXFastFailResolved {
	if !o.Enabled() {
		return LXFastFailResolved{}
	}
	if o.Value != nil {
		return fastFail
	}
	listed := len(o.IPVersion) > 0
	return LXFastFailResolved{
		IPVersion:  listed && fastFail.IPVersion,
		AllowedIPs: lxTrue(o.AllowedIPs) && fastFail.AllowedIPs,
		Network:    lxTrue(o.Network) && fastFail.Network,
		IPv6Probe:  listed && fastFail.IPv6Probe,
		Probe:      fastFail.Probe,
	}
}

func lxTrue(value *bool) bool {
	return value != nil && *value
}

// checkLXTCPLookaheadRaw checks tcp_lookahead in the raw JSON of a route
// rule. The rule action reaches its decoder through badjson, whose re-marshal
// drops an empty list or object: {"ip_version": []} would silently turn into
// "both versions, no check", [] into an absent key.
func checkLXTCPLookaheadRaw(content []byte) error {
	var raw struct {
		TCPLookahead json.RawMessage `json:"tcp_lookahead"`
	}
	if json.Unmarshal(content, &raw) != nil || raw.TCPLookahead == nil {
		return nil
	}
	var lookahead LXTCPLookahead
	return lookahead.UnmarshalJSON(raw.TCPLookahead)
}

// lxBoolOrObject classifies a raw JSON value: a boolean (with its value) or an
// object; anything else is neither.
func lxBoolOrObject(content []byte) (value bool, isBool bool, isObject bool) {
	trimmed := bytes.TrimSpace(content)
	switch {
	case bytes.Equal(trimmed, []byte("true")):
		return true, true, false
	case bytes.Equal(trimmed, []byte("false")):
		return false, true, false
	case bytes.HasPrefix(trimmed, []byte("{")):
		return false, false, true
	}
	return false, false, false
}

// resolveLXFastFail resolves lx.fast_fail, runs the cross check of K8 over
// route.rules and returns the canonical forms (C8): the off forms of the block
// and of tcp_lookahead are dropped. options is not written through: a rule
// whose key is dropped is changed in a copy of route.rules, returned as rules
// (nil when nothing changes).
func resolveLXFastFail(block *LXFastFail, route *RouteOptions) (resolved LXFastFailResolved, canonical *LXFastFail, rules []Rule, err error) {
	resolved = block.Resolve()
	if resolved.Enabled() {
		canonical = block
	}
	if route == nil {
		return
	}
	for index := range route.Rules {
		action := lxRuleAction(&route.Rules[index])
		if action == nil || action.Action != C.RuleActionTypeSniff || action.SniffOptions.TCPLookahead == nil {
			continue
		}
		lookahead := action.SniffOptions.TCPLookahead
		if !lookahead.Enabled() {
			if rules == nil {
				rules = append([]Rule(nil), route.Rules...)
			}
			lxRuleAction(&rules[index]).SniffOptions.TCPLookahead = nil
			continue
		}
		if !resolved.Enabled() {
			return LXFastFailResolved{}, nil, nil, E.New("route.rules[", index, "]: tcp_lookahead requires lx.fast_fail")
		}
		if lookahead.Value == nil && len(lookahead.IPVersion) > 0 && !resolved.IPVersion && !resolved.IPv6Probe {
			return LXFastFailResolved{}, nil, nil, E.New("route.rules[", index, "]: tcp_lookahead.ip_version requires lx.fast_fail.auto.ip_version or lx.fast_fail.ipv6_probe")
		}
		if lookahead.Value == nil && lxTrue(lookahead.AllowedIPs) && !resolved.AllowedIPs {
			return LXFastFailResolved{}, nil, nil, E.New("route.rules[", index, "]: tcp_lookahead.allowed_ips requires lx.fast_fail.auto.allowed_ips")
		}
		if lookahead.Value == nil && lxTrue(lookahead.Network) && !resolved.Network {
			return LXFastFailResolved{}, nil, nil, E.New("route.rules[", index, "]: tcp_lookahead.network requires lx.fast_fail.auto.network")
		}
	}
	return
}

// lxRuleAction is the action of a route rule; a logical rule carries it on the
// outer rule.
func lxRuleAction(rule *Rule) *RuleAction {
	switch rule.Type {
	case "", C.RuleTypeDefault:
		return &rule.DefaultOptions.RuleAction
	case C.RuleTypeLogical:
		return &rule.LogicalOptions.RuleAction
	}
	return nil
}
