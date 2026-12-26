//go:build with_lx_command

package rule

import (
	"strings"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

// lx: SPEC 139 §3.7 — what MatchRoute tells about a rule beyond "it matched":
// the rule set inside it that matched first, and whether a condition had nothing
// to be compared with. The match itself is always the router's.
//
// Merge check: the code reads the fields of abstractDefaultRule,
// abstractLogicalRule and RuleSetItem, and unknownRuleLx repeats how they combine
// (matchInner, matchWithOuterGroups, ruleSetContent.Match).
// TestUnknownRuleAgreesLx holds the two together.

// MatchedRuleSetLx returns the tag of the rule set by which a matched rule
// matched: the first one in the order of the rule. It is empty when the rule has
// no set, is inverted, or matched by a condition of its own that the set only
// repeats. In a logical rule the answer is that of the first matched branch (or)
// or of the first branch that has one (and).
func MatchedRuleSetLx(rule adapter.HeadlessRule, metadata adapter.InboundContext) string {
	metadata.ResetRuleCache()
	switch it := rule.(type) {
	case *DefaultRule:
		return it.matchedRuleSetLx(&metadata)
	case *LogicalRule:
		return it.matchedRuleSetLx(metadata)
	default:
		return ""
	}
}

func (r *abstractDefaultRule) matchedRuleSetLx(metadata *adapter.InboundContext) string {
	if r.invert || r.ruleSetItem == nil {
		return ""
	}
	groups := r.evaluateGroups(metadata)
	for _, ruleSet := range r.ruleSetItem.setList {
		single := *r.ruleSetItem
		single.setList = []adapter.RuleSet{ruleSet}
		if !single.matchWithOuterGroups(metadata, groups) {
			continue
		}
		if single.repeatsRuleLx(*metadata, groups) {
			return ""
		}
		return ruleSet.Name()
	}
	return ""
}

// repeatsRuleLx reports whether the rule has already satisfied every address and
// port group the set has conditions in: such a set matches whatever it holds.
func (r *RuleSetItem) repeatsRuleLx(metadata adapter.InboundContext, groups ruleGroupMatch) bool {
	provider, isProvider := r.setList[0].(ruleSetContentProvider)
	if !isProvider {
		return false
	}
	branch := provider.loadContent().mergeableRule()
	if branch == nil {
		return false
	}
	r.prepareNestedMatch(&metadata)
	branchGroups, _ := branch.evaluateForMerge(&metadata)
	return branchGroups.required != 0 && branchGroups.required&^groups.satisfied == 0
}

func (r *abstractLogicalRule) matchedRuleSetLx(metadata adapter.InboundContext) string {
	if r.invert {
		return ""
	}
	for _, rule := range r.rules {
		if r.mode == C.LogicalTypeOr {
			branchMetadata := metadata
			branchMetadata.ResetRuleCache()
			if rule.Match(&branchMetadata) {
				return MatchedRuleSetLx(rule, metadata)
			}
			continue
		}
		if tag := MatchedRuleSetLx(rule, metadata); tag != "" {
			return tag
		}
	}
	return ""
}

// MatchLx is the outcome of a rule for a connection with unknown values.
type MatchLx uint8

const (
	MatchNoLx MatchLx = iota
	MatchUnknownLx
	MatchYesLx
)

func matchOfLx(matched bool) MatchLx {
	if matched {
		return MatchYesLx
	}
	return MatchNoLx
}

func (m MatchLx) invertLx() MatchLx {
	return MatchYesLx - m
}

// MissingLx is what the test connection does not know about itself.
type MissingLx uint8

const (
	MissingAddressLx MissingLx = 1 << iota
	MissingDomainLx
	MissingProtocolLx
	MissingClientLx
)

var missingReasonsLx = []struct {
	missing MissingLx
	reason  string
}{
	{MissingAddressLx, "the address of the domain is unknown"},
	{MissingDomainLx, "the domain of the connection is unknown"},
	{MissingProtocolLx, "the protocol of the connection is unknown"},
	{MissingClientLx, "the client of the connection is unknown"},
}

// NotEvaluatedLx returns why the outcome of a rule is not certain: it depends on
// something the connection does not know. Empty when the outcome is the same
// whatever the missing values are.
func NotEvaluatedLx(rule adapter.HeadlessRule, metadata adapter.InboundContext, missing MissingLx) string {
	if missing == 0 || unknownRuleLx(rule, metadata, missing) != MatchUnknownLx {
		return ""
	}
	var reasons []string
	for _, it := range missingReasonsLx {
		if missing&it.missing == 0 {
			continue
		}
		// Named is a value that leaves the rule open on its own or that would
		// settle it.
		if unknownRuleLx(rule, metadata, it.missing) == MatchUnknownLx ||
			unknownRuleLx(rule, metadata, missing&^it.missing) != MatchUnknownLx {
			reasons = append(reasons, it.reason)
		}
	}
	return strings.Join(reasons, "; ")
}

func unknownRuleLx(rule adapter.HeadlessRule, metadata adapter.InboundContext, missing MissingLx) MatchLx {
	switch it := rule.(type) {
	case *DefaultRule:
		return it.unknownLx(&metadata, missing)
	case *DefaultHeadlessRule:
		return it.unknownLx(&metadata, missing)
	case *LogicalRule:
		return it.unknownLx(metadata, missing)
	case *LogicalHeadlessRule:
		return it.unknownLx(metadata, missing)
	default:
		return matchOfLx(rule.Match(&metadata))
	}
}

func (r *abstractLogicalRule) unknownLx(metadata adapter.InboundContext, missing MissingLx) MatchLx {
	metadata.ResetRuleCache()
	result := matchOfLx(r.mode == C.LogicalTypeAnd)
	for _, rule := range r.rules {
		if r.mode == C.LogicalTypeAnd {
			result = min(result, unknownRuleLx(rule, metadata, missing))
		} else {
			result = max(result, unknownRuleLx(rule, metadata, missing))
		}
	}
	if r.invert {
		return result.invertLx()
	}
	return result
}

func (r *abstractDefaultRule) unknownLx(metadata *adapter.InboundContext, missing MissingLx) MatchLx {
	if len(r.allItems) == 0 {
		return MatchYesLx
	}
	result, groups := r.unknownGroupsLx(metadata, missing)
	if r.ruleSetItem != nil {
		result = min(result, r.ruleSetItem.unknownLx(*metadata, groups, missing))
	} else {
		result = min(result, groups.doneLx())
	}
	if r.invert {
		return result.invertLx()
	}
	return result
}

// unknownGroupsLx is evaluateGroups and the plain items with a third answer.
func (r *abstractDefaultRule) unknownGroupsLx(metadata *adapter.InboundContext, missing MissingLx) (MatchLx, unknownGroupLx) {
	result := MatchYesLx
	for _, item := range r.items {
		result = min(result, unknownItemLx(item, metadata, missing))
	}
	var groups unknownGroupLx
	groups.add(ruleMatchSourceAddress, r.sourceAddressItems, metadata, missing)
	groups.add(ruleMatchSourcePort, r.sourcePortItems, metadata, missing)
	groups.add(ruleMatchDestinationAddress, r.destinationAddressItems, metadata, missing)
	if metadata.IPCIDRMatchSource {
		groups.add(ruleMatchSourceAddress, r.destinationIPCIDRItems, metadata, missing)
	} else {
		groups.add(ruleMatchDestinationAddress, r.destinationIPCIDRItems, metadata, missing)
	}
	groups.add(ruleMatchDestinationPort, r.destinationPortItems, metadata, missing)
	return result, groups
}

func (r *RuleSetItem) unknownLx(metadata adapter.InboundContext, outer unknownGroupLx, missing MissingLx) MatchLx {
	result := MatchNoLx
	for _, ruleSet := range r.setList {
		r.prepareNestedMatch(&metadata)
		provider, isProvider := ruleSet.(ruleSetContentProvider)
		if !isProvider {
			result = max(result, min(outer.doneLx(), matchOfLx(ruleSet.Match(&metadata))))
			continue
		}
		content := provider.loadContent()
		if branch := content.mergeableRule(); branch != nil {
			branchResult, branchGroups := branch.unknownGroupsLx(&metadata, missing)
			result = max(result, min(branchResult, outer.mergeWithLx(branchGroups).doneLx()))
			continue
		}
		contentResult := MatchNoLx
		for _, rule := range content.rules {
			contentResult = max(contentResult, unknownRuleLx(rule, metadata, missing))
		}
		result = max(result, min(outer.doneLx(), contentResult))
	}
	return result
}

// unknownGroupLx is ruleGroupMatch with a third answer per group.
type unknownGroupLx struct {
	required ruleMatchState
	results  [4]MatchLx
}

func (g *unknownGroupLx) add(state ruleMatchState, items []RuleItem, metadata *adapter.InboundContext, missing MissingLx) {
	if len(items) == 0 {
		return
	}
	g.required |= state
	for index := range g.results {
		if state != 1<<index {
			continue
		}
		for _, item := range items {
			g.results[index] = max(g.results[index], unknownItemLx(item, metadata, missing))
		}
	}
}

func (g unknownGroupLx) mergeWithLx(other unknownGroupLx) unknownGroupLx {
	g.required |= other.required
	for index := range g.results {
		g.results[index] = max(g.results[index], other.results[index])
	}
	return g
}

func (g unknownGroupLx) doneLx() MatchLx {
	result := MatchYesLx
	for index := range g.results {
		if g.required.has(1 << index) {
			result = min(result, g.results[index])
		}
	}
	return result
}

func unknownItemLx(item RuleItem, metadata *adapter.InboundContext, missing MissingLx) MatchLx {
	var needs MissingLx
	switch it := item.(type) {
	case *IPCIDRItem:
		if !it.isSource && !metadata.IPCIDRMatchSource {
			needs = MissingAddressLx
		}
	case *IPIsPrivateItem:
		if !it.isSource {
			needs = MissingAddressLx
		}
	case *IPVersionItem:
		needs = MissingAddressLx
	case *DomainItem, *DomainKeywordItem, *DomainRegexItem, *AdGuardDomainItem:
		needs = MissingDomainLx
	case *PreferredByItem:
		needs = MissingAddressLx | MissingDomainLx
	case *ProtocolItem:
		needs = MissingProtocolLx
	case *ClientItem:
		needs = MissingClientLx
	}
	if item.Match(metadata) {
		return MatchYesLx
	}
	if missing&needs != 0 {
		return MatchUnknownLx
	}
	return MatchNoLx
}

// RuleSetsLx returns the tags of the sets that hold the destination of the
// connection, in the given order.
func RuleSetsLx(ruleSets []adapter.RuleSet, metadata adapter.InboundContext) []string {
	metadata.ResetRuleCache()
	var tags []string
	for _, ruleSet := range ruleSets {
		if ruleSet.Match(&metadata) {
			tags = append(tags, ruleSet.Name())
		}
	}
	return tags
}
