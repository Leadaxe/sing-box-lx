package option

import (
	"bytes"
	"strconv"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/schema"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
)

// lx: SPEC 187 — lx.fast_fail and the tcp_lookahead key of the sniff action.
// The rules are in SPECS/TASKS/187-FAST_FAIL/ALGORITHM.md (C1–C9).

// LXFastFail is lx.fast_fail: true, false or an object {ip_version,
// allowed_ips}. Value is set for the boolean forms; an object sets the keys it
// names (C2, C3).
type LXFastFail struct {
	Value      *bool
	IPVersion  *bool
	AllowedIPs *bool
}

type lxFastFailObject struct {
	IPVersion  *bool `json:"ip_version,omitempty"`
	AllowedIPs *bool `json:"allowed_ips,omitempty"`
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
	for key, raw := range keys {
		var target **bool
		switch key {
		case "ip_version":
			target = &options.IPVersion
		case "allowed_ips":
			target = &options.AllowedIPs
		default:
			return E.New("lx.fast_fail: unknown key ", key)
		}
		check, isCheckBool, _ := lxBoolOrObject(raw)
		if !isCheckBool {
			return E.New("lx.fast_fail.", key, " must be true or false")
		}
		*target = &check
	}
	*o = options
	return nil
}

func (o LXFastFail) MarshalJSON() ([]byte, error) {
	if o.Value != nil {
		return json.Marshal(*o.Value)
	}
	return json.Marshal(lxFastFailObject{IPVersion: o.IPVersion, AllowedIPs: o.AllowedIPs})
}

func (o LXFastFail) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("LXFastFail", func() (*schema.Node, error) {
		object := schema.StrictObject()
		object.Properties.Put("ip_version", schema.BooleanNode())
		object.Properties.Put("allowed_ips", schema.BooleanNode())
		return schema.AnyOf(schema.BooleanNode(), object), nil
	})
}

// Resolve gives the set F of checks (C1–C3); a nil block is off.
func (o *LXFastFail) Resolve() LXFastFailResolved {
	if o == nil {
		return LXFastFailResolved{}
	}
	if o.Value != nil {
		return LXFastFailResolved{IPVersion: *o.Value, AllowedIPs: *o.Value}
	}
	return LXFastFailResolved{
		IPVersion:  o.IPVersion != nil && *o.IPVersion,
		AllowedIPs: o.AllowedIPs != nil && *o.AllowedIPs,
	}
}

// LXFastFailResolved is the set F of checks turned on by lx.fast_fail.
type LXFastFailResolved struct {
	IPVersion  bool
	AllowedIPs bool
}

// Enabled reports whether fast-fail is on: at least one check (C1).
func (r LXFastFailResolved) Enabled() bool {
	return r.IPVersion || r.AllowedIPs
}

// FastFailOrOff returns the resolved lx.fast_fail; a nil *LXResolved is off.
func (r *LXResolved) FastFailOrOff() LXFastFailResolved {
	if r == nil {
		return LXFastFailResolved{}
	}
	return r.FastFail
}

// LXTCPLookahead is the tcp_lookahead key of the sniff action (C4): true,
// false or an object {ip_version: [4, 6], allowed_ips}. Value is set for the
// boolean forms; IPVersion is the list as written, nil when the key is absent.
type LXTCPLookahead struct {
	Value      *bool
	IPVersion  []int
	AllowedIPs *bool
}

type lxTCPLookaheadObject struct {
	IPVersion  []int `json:"ip_version,omitempty"`
	AllowedIPs *bool `json:"allowed_ips,omitempty"`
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
	for key, raw := range keys {
		switch key {
		case "ip_version":
			versions, err := parseLXTCPLookaheadIPVersion(raw)
			if err != nil {
				return err
			}
			options.IPVersion = versions
		case "allowed_ips":
			check, isCheckBool, _ := lxBoolOrObject(raw)
			if !isCheckBool {
				return E.New("tcp_lookahead.allowed_ips must be true or false")
			}
			options.AllowedIPs = &check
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
	return json.Marshal(lxTCPLookaheadObject{IPVersion: o.IPVersion, AllowedIPs: o.AllowedIPs})
}

func (o LXTCPLookahead) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("LXTCPLookahead", func() (*schema.Node, error) {
		object := schema.StrictObject()
		object.Properties.Put("ip_version", &schema.Node{Type: "array", Items: &schema.Node{Type: "integer", Enum: []any{4, 6}}})
		object.Properties.Put("allowed_ips", schema.BooleanNode())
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
	return len(o.IPVersion) > 0 || (o.AllowedIPs != nil && *o.AllowedIPs)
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

// Checks gives the checks of this line: true takes those of F, an object only
// the ones it names (C4). The cross check of ResolveLX (C6) keeps an object
// inside F.
func (o *LXTCPLookahead) Checks(fastFail LXFastFailResolved) LXFastFailResolved {
	if !o.Enabled() {
		return LXFastFailResolved{}
	}
	if o.Value != nil {
		return fastFail
	}
	return LXFastFailResolved{
		IPVersion:  len(o.IPVersion) > 0 && fastFail.IPVersion,
		AllowedIPs: o.AllowedIPs != nil && *o.AllowedIPs && fastFail.AllowedIPs,
	}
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

// resolveLXFastFail resolves lx.fast_fail, runs the cross check of C6 over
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
		if lookahead.Value == nil && len(lookahead.IPVersion) > 0 && !resolved.IPVersion {
			return LXFastFailResolved{}, nil, nil, E.New("route.rules[", index, "]: tcp_lookahead.ip_version requires lx.fast_fail.ip_version")
		}
		if lookahead.Value == nil && lookahead.AllowedIPs != nil && *lookahead.AllowedIPs && !resolved.AllowedIPs {
			return LXFastFailResolved{}, nil, nil, E.New("route.rules[", index, "]: tcp_lookahead.allowed_ips requires lx.fast_fail.allowed_ips")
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
