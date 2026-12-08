package srs

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net/netip"
	"os"

	"github.com/sagernet/sing-box/common/ipset"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badjson"
	"github.com/sagernet/sing/common/json/badoption"

	"go4.org/netipx"
)

// lx: SPEC 174 — a summary of a rule-set file for a viewer: exact counters,
// the rules with every list cut to a limit, and whether the set is a flat
// list or has rules that need several conditions at once.

const (
	lxInspectDefaultLimit  = 100
	lxInspectCompoundLimit = 5
)

// Condition groups, as abstractDefaultRule.evaluateGroups (route/rule) forms
// them: one match is enough inside a group, every group has to match.
const (
	lxGroupDestinationAddress = "destination_address"
	lxGroupSourceAddress      = "source_address"
	lxGroupDestinationPort    = "destination_port"
	lxGroupSourcePort         = "source_port"
)

// The order of counters in the output: the order of the fields in
// option.DefaultHeadlessRule.
var lxInspectCountKeys = []string{
	"query_type", "network", "domain", "domain_suffix", "domain_keyword", "domain_regex",
	"source_ip_cidr", "ip_cidr", "source_port", "source_port_range", "port", "port_range",
	"process_name", "process_path", "process_path_regex", "package_name", "package_name_regex",
	"network_type", "network_is_expensive", "network_is_constrained", "wifi_ssid", "wifi_bssid",
	"network_interface_address", "default_interface_address", "adguard_domain",
}

type lxInspector struct {
	limit  int
	counts map[string]int
}

// lxRuleShape is what the verdict needs to know about one rule.
type lxRuleShape struct {
	flat   bool
	reason string
	groups []string
}

// InspectFile reads a rule-set file, binary or source, and returns the JSON
// described in SPEC 174.
func InspectFile(path string, limit int) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return Inspect(file, limit)
}

func Inspect(reader io.Reader, limit int) (content []byte, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			content = nil
			err = E.New("malformed rule-set")
		}
	}()
	if limit <= 0 {
		limit = lxInspectDefaultLimit
	}
	bufferedReader := bufio.NewReader(reader)
	var (
		ruleSet option.PlainRuleSetCompat
		format  string
	)
	magicBytes, _ := bufferedReader.Peek(len(MagicBytes))
	if bytes.Equal(magicBytes, MagicBytes[:]) {
		format = "binary"
		ruleSet, err = Read(bufferedReader, false)
		if err != nil {
			return nil, E.Cause(err, "read binary rule-set")
		}
	} else {
		format = "source"
		var source []byte
		source, err = io.ReadAll(bufferedReader)
		if err != nil {
			return nil, err
		}
		ruleSet, err = json.UnmarshalExtended[option.PlainRuleSetCompat](source)
		if err != nil {
			return nil, E.Cause(err, "read source rule-set")
		}
	}
	inspector := &lxInspector{limit: limit, counts: make(map[string]int)}
	rules := ruleSet.Options.Rules
	var (
		treeRules     []any
		compoundRules []any
		compoundTotal int
	)
	for index, rule := range rules {
		build := index < limit
		ruleObject, shape, ruleErr := inspector.rule(rule, build, 0)
		if ruleErr != nil {
			return nil, E.Cause(ruleErr, "rule[", index, "]")
		}
		if build {
			treeRules = append(treeRules, ruleObject)
		}
		if shape.flat {
			continue
		}
		compoundTotal++
		if len(compoundRules) < lxInspectCompoundLimit {
			var compound badjson.JSONObject
			compound.Put("rule", index)
			compound.Put("reason", shape.reason)
			if len(shape.groups) > 0 {
				compound.Put("groups", shape.groups)
			}
			compoundRules = append(compoundRules, &compound)
		}
	}
	var counts badjson.JSONObject
	for _, key := range lxInspectCountKeys {
		if count := inspector.counts[key]; count > 0 {
			counts.Put(key, count)
		}
	}
	var tree badjson.JSONObject
	tree.Put("version", ruleSet.Version)
	if treeRules == nil {
		treeRules = []any{}
	}
	tree.Put("rules", treeRules)
	if len(rules) > limit {
		tree.Put("rules_total", len(rules))
	}
	var output badjson.JSONObject
	output.Put("format", format)
	output.Put("version", ruleSet.Version)
	output.Put("limit", limit)
	output.Put("rules_total", len(rules))
	output.Put("counts", &counts)
	if compoundTotal == 0 {
		output.Put("verdict", "flat")
	} else {
		output.Put("verdict", "compound")
		output.Put("compound_rules", compoundRules)
		output.Put("compound_total", compoundTotal)
	}
	output.Put("tree", &tree)
	return json.Marshal(&output)
}

func (i *lxInspector) rule(rule option.HeadlessRule, build bool, depth int) (any, lxRuleShape, error) {
	if depth > maxLogicalRuleDepth {
		return nil, lxRuleShape{}, E.New("logical rule nested too deep")
	}
	switch rule.Type {
	case C.RuleTypeDefault:
		return i.defaultRule(rule.DefaultOptions, build)
	case C.RuleTypeLogical:
		return i.logicalRule(rule.LogicalOptions, build, depth)
	default:
		return nil, lxRuleShape{}, E.New("unknown rule type: ", rule.Type)
	}
}

func (i *lxInspector) logicalRule(rule option.LogicalHeadlessRule, build bool, depth int) (any, lxRuleShape, error) {
	shape := lxRuleShape{flat: true}
	var subRules []any
	for index, subRule := range rule.Rules {
		buildSub := build && index < i.limit
		subObject, subShape, err := i.rule(subRule, buildSub, depth+1)
		if err != nil {
			return nil, shape, E.Cause(err, "sub rule[", index, "]")
		}
		if buildSub {
			subRules = append(subRules, subObject)
		}
		if !subShape.flat && shape.flat {
			shape = lxRuleShape{reason: "nested"}
		}
	}
	switch {
	case rule.Invert:
		shape = lxRuleShape{reason: "invert"}
	case rule.Mode != C.LogicalTypeOr:
		shape = lxRuleShape{reason: "logical_and"}
	}
	if !build {
		return nil, shape, nil
	}
	var object badjson.JSONObject
	object.Put("type", C.RuleTypeLogical)
	object.Put("mode", rule.Mode)
	if subRules == nil {
		subRules = []any{}
	}
	object.Put("rules", subRules)
	if len(rule.Rules) > i.limit {
		object.Put("rules_total", len(rule.Rules))
	}
	if rule.Invert {
		object.Put("invert", true)
	}
	return &object, shape, nil
}

// lxCut counts a list and cuts it to the limit, remembering the full length.
func lxCut[T any](i *lxInspector, key string, list *badoption.Listable[T], totals map[string]int) bool {
	length := len(*list)
	if length == 0 {
		return false
	}
	i.counts[key] += length
	if length > i.limit {
		totals[key] = length
		*list = (*list)[:i.limit:i.limit]
	}
	return true
}

func (i *lxInspector) setList(key string, list *badoption.Listable[string], values []string, total int, totals map[string]int) bool {
	if total == 0 {
		return false
	}
	i.counts[key] += total
	*list = values
	if total > len(values) {
		totals[key] = total
	}
	return true
}

func (i *lxInspector) defaultRule(rule option.DefaultHeadlessRule, build bool) (any, lxRuleShape, error) {
	limit := i.limit
	if !build {
		limit = 0
	}
	totals := make(map[string]int)
	var (
		groups     []string
		seenGroups = make(map[string]bool)
	)
	group := func(name string, present bool) {
		if present && !seenGroups[name] {
			seenGroups[name] = true
			groups = append(groups, name)
		}
	}
	group("query_type", lxCut(i, "query_type", &rule.QueryType, totals))
	group("network", lxCut(i, "network", &rule.Network, totals))
	if set := lxDomainSet(rule.DomainMatcher); set != nil {
		domains, suffixes, err := lxWalkDomains(set, limit)
		if err != nil {
			return nil, lxRuleShape{}, err
		}
		group(lxGroupDestinationAddress, i.setList("domain", &rule.Domain, domains.sorted(), domains.total, totals))
		group(lxGroupDestinationAddress, i.setList("domain_suffix", &rule.DomainSuffix, suffixes.sorted(), suffixes.total, totals))
		// An empty set is still a condition of the rule.
		group(lxGroupDestinationAddress, true)
	} else {
		group(lxGroupDestinationAddress, lxCut(i, "domain", &rule.Domain, totals))
		group(lxGroupDestinationAddress, lxCut(i, "domain_suffix", &rule.DomainSuffix, totals))
	}
	group(lxGroupDestinationAddress, lxCut(i, "domain_keyword", &rule.DomainKeyword, totals))
	group(lxGroupDestinationAddress, lxCut(i, "domain_regex", &rule.DomainRegex, totals))
	if rule.SourceIPSet != nil {
		prefixes, total := lxWalkIPSet(rule.SourceIPSet, limit)
		i.setPrefixList("source_ip_cidr", &rule.SourceIPCIDR, prefixes, total, totals)
		group(lxGroupSourceAddress, true)
	} else {
		group(lxGroupSourceAddress, lxCut(i, "source_ip_cidr", &rule.SourceIPCIDR, totals))
	}
	if rule.IPSet != nil {
		prefixes, total := lxWalkIPSet(rule.IPSet, limit)
		i.setPrefixList("ip_cidr", &rule.IPCIDR, prefixes, total, totals)
		group(lxGroupDestinationAddress, true)
	} else {
		group(lxGroupDestinationAddress, lxCut(i, "ip_cidr", &rule.IPCIDR, totals))
	}
	group(lxGroupSourcePort, lxCut(i, "source_port", &rule.SourcePort, totals))
	group(lxGroupSourcePort, lxCut(i, "source_port_range", &rule.SourcePortRange, totals))
	group(lxGroupDestinationPort, lxCut(i, "port", &rule.Port, totals))
	group(lxGroupDestinationPort, lxCut(i, "port_range", &rule.PortRange, totals))
	group("process_name", lxCut(i, "process_name", &rule.ProcessName, totals))
	group("process_path", lxCut(i, "process_path", &rule.ProcessPath, totals))
	group("process_path_regex", lxCut(i, "process_path_regex", &rule.ProcessPathRegex, totals))
	group("package_name", lxCut(i, "package_name", &rule.PackageName, totals))
	group("package_name_regex", lxCut(i, "package_name_regex", &rule.PackageNameRegex, totals))
	group("network_type", lxCut(i, "network_type", &rule.NetworkType, totals))
	if rule.NetworkIsExpensive {
		i.counts["network_is_expensive"]++
		group("network_is_expensive", true)
	}
	if rule.NetworkIsConstrained {
		i.counts["network_is_constrained"]++
		group("network_is_constrained", true)
	}
	group("wifi_ssid", lxCut(i, "wifi_ssid", &rule.WIFISSID, totals))
	group("wifi_bssid", lxCut(i, "wifi_bssid", &rule.WIFIBSSID, totals))
	if rule.NetworkInterfaceAddress != nil && rule.NetworkInterfaceAddress.Size() > 0 {
		for _, entry := range rule.NetworkInterfaceAddress.Entries() {
			i.counts["network_interface_address"] += len(entry.Value)
		}
		group("network_interface_address", true)
	}
	if length := len(rule.DefaultInterfaceAddress); length > 0 {
		i.counts["default_interface_address"] += length
		group("default_interface_address", true)
	}
	var adGuardLines []string
	if set := lxAdGuardSet(rule.AdGuardDomainMatcher); set != nil {
		lines, err := lxWalkAdGuard(set, limit)
		if err != nil {
			return nil, lxRuleShape{}, err
		}
		i.counts["adguard_domain"] += lines.total
		adGuardLines = lines.values
		if lines.total > len(lines.values) {
			totals["adguard_domain"] = lines.total
		}
		group(lxGroupDestinationAddress, true)
	}

	shape := lxRuleShape{flat: true}
	switch {
	case len(groups) > 1:
		shape = lxRuleShape{reason: "groups", groups: groups}
	case rule.Invert:
		shape = lxRuleShape{reason: "invert"}
	}
	if !build {
		return nil, shape, nil
	}

	rule.DomainMatcher = nil
	rule.SourceIPSet = nil
	rule.IPSet = nil
	rule.AdGuardDomainMatcher = nil
	content, err := json.Marshal(rule)
	if err != nil {
		return nil, shape, err
	}
	decoded, err := badjson.Decode(context.Background(), content)
	if err != nil {
		return nil, shape, err
	}
	plain, isObject := decoded.(*badjson.JSONObject)
	if !isObject {
		return nil, shape, E.New("unexpected rule form")
	}
	var object badjson.JSONObject
	putAdGuard := func() {
		if adGuardLines == nil {
			return
		}
		object.Put("adguard_domain", adGuardLines)
		if total, cut := totals["adguard_domain"]; cut {
			object.Put("adguard_domain_total", total)
		}
		adGuardLines = nil
	}
	for _, entry := range plain.Entries() {
		if entry.Key == "invert" {
			putAdGuard()
		}
		object.Put(entry.Key, entry.Value)
		if total, cut := totals[entry.Key]; cut {
			object.Put(entry.Key+"_total", total)
		}
	}
	putAdGuard()
	return &object, shape, nil
}

// lxWalkIPSet counts the prefixes of a set range by range, without building
// the whole list, and keeps the first limit ones. On the 1.15 line the set is
// upstream's common/ipset (IPv4 ranges, then IPv6 ranges, both sorted) and the
// list holds prefixes, which upstream prints without the mask for one address.
func lxWalkIPSet(set *ipset.Set, limit int) (values []*badoption.Prefixable, total int) {
	walk := func(from netip.Addr, to netip.Addr) {
		for _, prefix := range netipx.IPRangeFrom(from, to).Prefixes() {
			total++
			if len(values) < limit {
				value := badoption.Prefixable(prefix)
				values = append(values, &value)
			}
		}
	}
	for _, ipRange := range set.Ranges4() {
		var from, to [4]byte
		binary.BigEndian.PutUint32(from[:], ipRange.From)
		binary.BigEndian.PutUint32(to[:], ipRange.To)
		walk(netip.AddrFrom4(from), netip.AddrFrom4(to))
	}
	for _, ipRange := range set.Ranges6() {
		walk(netip.AddrFrom16(ipRange.From), netip.AddrFrom16(ipRange.To))
	}
	return values, total
}

// setPrefixList is setList for a list of prefixes.
func (i *lxInspector) setPrefixList(key string, list *badoption.Listable[*badoption.Prefixable], values []*badoption.Prefixable, total int, totals map[string]int) bool {
	if total == 0 {
		return false
	}
	i.counts[key] += total
	*list = values
	if total > len(values) {
		totals[key] = total
	}
	return true
}
