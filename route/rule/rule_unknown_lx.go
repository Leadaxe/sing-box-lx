package rule

import (
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

// lx: SPEC 188 — a rule matched without the name and the protocol of a
// connection. The pass over a connection from a tunnel to the device judges the
// first packet only: after a `sniff` rule the name and the protocol exist, but
// the pass does not know them, so a condition on them is neither met nor unmet.
//
// Merge check: the code reads the fields of abstractDefaultRule and
// abstractLogicalRule. A condition it does not know is unknown, and so is a rule
// with a condition outside the groups below.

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

// MatchBlindLx matches a rule whose name conditions cannot be decided. Yes and no
// are answers the full pass would give as well, whatever the name is.
func MatchBlindLx(rule adapter.HeadlessRule, metadata *adapter.InboundContext) MatchLx {
	switch it := rule.(type) {
	case *DefaultRule:
		return it.matchBlindLx(metadata)
	case *LogicalRule:
		return it.matchBlindLx(metadata)
	default:
		return MatchUnknownLx
	}
}

func (r *abstractDefaultRule) matchBlindLx(metadata *adapter.InboundContext) MatchLx {
	if len(r.allItems) == 0 {
		return MatchYesLx
	}
	result := r.matchInnerBlindLx(metadata)
	if r.invert {
		return result.invertLx()
	}
	return result
}

func (r *abstractDefaultRule) matchInnerBlindLx(metadata *adapter.InboundContext) MatchLx {
	grouped := len(r.items) + len(r.sourceAddressItems) + len(r.sourcePortItems) +
		len(r.destinationAddressItems) + len(r.destinationIPCIDRItems) + len(r.destinationPortItems)
	if r.ruleSetItem != nil {
		grouped++
	}
	if grouped != len(r.allItems) {
		return MatchUnknownLx
	}
	result := MatchYesLx
	for _, item := range r.items {
		result = min(result, matchItemBlindLx(item, metadata))
		if result == MatchNoLx {
			return MatchNoLx
		}
	}
	var missing ruleMatchState
	for _, group := range []struct {
		state ruleMatchState
		items [2][]RuleItem
	}{
		{ruleMatchSourceAddress, [2][]RuleItem{r.sourceAddressItems}},
		{ruleMatchSourcePort, [2][]RuleItem{r.sourcePortItems}},
		{ruleMatchDestinationAddress, [2][]RuleItem{r.destinationAddressItems, r.destinationIPCIDRItems}},
		{ruleMatchDestinationPort, [2][]RuleItem{r.destinationPortItems}},
	} {
		if len(group.items[0])+len(group.items[1]) == 0 {
			continue
		}
		matched := MatchNoLx
		for _, items := range group.items {
			for _, item := range items {
				matched = max(matched, matchItemBlindLx(item, metadata))
			}
		}
		if matched == MatchNoLx {
			missing |= group.state
		}
		result = min(result, matched)
	}
	if r.ruleSetItem != nil {
		// A rule set of one plain rule shares the address and port groups of the
		// rule it stands in, so it may satisfy a group the rule itself misses.
		if missing == 0 || r.ruleSetItem.maySatisfyLx(missing) {
			return MatchUnknownLx
		}
		return MatchNoLx
	}
	return result
}

func (r *RuleSetItem) maySatisfyLx(missing ruleMatchState) bool {
	for _, ruleSet := range r.setList {
		provider, isProvider := ruleSet.(ruleSetContentProvider)
		if !isProvider {
			continue
		}
		branch := provider.loadContent().mergeableRule()
		if branch == nil {
			continue
		}
		var offered ruleMatchState
		if len(branch.sourceAddressItems) > 0 || r.ipCidrMatchSource && len(branch.destinationIPCIDRItems) > 0 {
			offered |= ruleMatchSourceAddress
		}
		if len(branch.sourcePortItems) > 0 {
			offered |= ruleMatchSourcePort
		}
		if len(branch.destinationAddressItems) > 0 || !r.ipCidrMatchSource && len(branch.destinationIPCIDRItems) > 0 {
			offered |= ruleMatchDestinationAddress
		}
		if len(branch.destinationPortItems) > 0 {
			offered |= ruleMatchDestinationPort
		}
		if missing&^offered == 0 {
			return true
		}
	}
	return false
}

func (r *abstractLogicalRule) matchBlindLx(metadata *adapter.InboundContext) MatchLx {
	var result MatchLx
	if r.mode == C.LogicalTypeAnd {
		result = MatchYesLx
		for _, rule := range r.rules {
			metadata.ResetRuleCache()
			result = min(result, MatchBlindLx(rule, metadata))
		}
	} else {
		result = MatchNoLx
		for _, rule := range r.rules {
			metadata.ResetRuleCache()
			result = max(result, MatchBlindLx(rule, metadata))
		}
	}
	if r.invert {
		return result.invertLx()
	}
	return result
}

// matchItemBlindLx decides the conditions that the first packet and the state of
// the device decide; any other is unknown.
func matchItemBlindLx(item RuleItem, metadata *adapter.InboundContext) MatchLx {
	switch item.(type) {
	case *InboundItem, *NetworkItem, *IPVersionItem,
		*IPCIDRItem, *IPIsPrivateItem, *PortItem, *PortRangeItem,
		*AuthUserItem, *UserItem, *UserIdItem,
		*ProcessItem, *ProcessPathItem, *ProcessPathRegexItem, *PackageNameItem, *PackageNameRegexItem,
		*ClashModeItem,
		*NetworkTypeItem, *NetworkIsExpensiveItem, *NetworkIsConstrainedItem, *WIFISSIDItem, *WIFIBSSIDItem,
		*InterfaceAddressItem, *NetworkInterfaceAddressItem, *DefaultInterfaceAddressItem,
		*GatewayMACAddressItem, *SourceMACAddressItem, *SourceHostnameItem:
		return matchOfLx(item.Match(metadata))
	default:
		return MatchUnknownLx
	}
}
