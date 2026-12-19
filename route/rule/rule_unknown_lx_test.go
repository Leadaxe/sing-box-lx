package rule

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

type blindSetLx struct {
	adapter.RuleSet
	content *ruleSetContent
}

func (s *blindSetLx) loadContent() *ruleSetContent { return s.content }

// SPEC 188 §9.2: a rule without the name and the protocol.
func TestMatchBlindLx(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		name string
		rule string
		want MatchLx
	}{
		{"known yes", `{"inbound":"wg","port":8080,"outbound":"o"}`, MatchYesLx},
		{"known no", `{"inbound":"tun","outbound":"o"}`, MatchNoLx},
		{"known no, inverted", `{"inbound":"tun","invert":true,"outbound":"o"}`, MatchYesLx},
		{"name", `{"domain":"a.test","outbound":"o"}`, MatchUnknownLx},
		{"protocol", `{"protocol":"ssh","outbound":"o"}`, MatchUnknownLx},
		{"client", `{"client":"chromium","outbound":"o"}`, MatchUnknownLx},
		{"name, inverted", `{"domain_suffix":"a.test","invert":true,"outbound":"o"}`, MatchUnknownLx},
		{"name and a known no", `{"inbound":"tun","domain":"a.test","outbound":"o"}`, MatchNoLx},
		{"name and a known no, inverted", `{"inbound":"tun","domain":"a.test","invert":true,"outbound":"o"}`, MatchYesLx},
		{"name and a known yes", `{"inbound":"wg","protocol":"ssh","outbound":"o"}`, MatchUnknownLx},
		{"name or a matching address", `{"domain":"a.test","ip_cidr":"127.0.0.0/8","outbound":"o"}`, MatchYesLx},
		{"name or another address", `{"domain":"a.test","ip_cidr":"10.0.0.0/8","outbound":"o"}`, MatchUnknownLx},
		{"name or an address, another port", `{"domain":"a.test","ip_cidr":"127.0.0.0/8","port":22,"outbound":"o"}`, MatchNoLx},
		{"and: yes, unknown", `{"type":"logical","mode":"and","rules":[{"inbound":"wg"},{"protocol":"ssh"}],"outbound":"o"}`, MatchUnknownLx},
		{"and: no, unknown", `{"type":"logical","mode":"and","rules":[{"inbound":"tun"},{"protocol":"ssh"}],"outbound":"o"}`, MatchNoLx},
		{"or: yes, unknown", `{"type":"logical","mode":"or","rules":[{"protocol":"dns"},{"port":8080}],"outbound":"o"}`, MatchYesLx},
		{"or: no, unknown", `{"type":"logical","mode":"or","rules":[{"protocol":"dns"},{"port":53}],"outbound":"o"}`, MatchUnknownLx},
		{"or: no, unknown, inverted", `{"type":"logical","mode":"or","invert":true,"rules":[{"protocol":"dns"},{"port":53}],"outbound":"o"}`, MatchUnknownLx},
		{"or: yes, unknown, inverted", `{"type":"logical","mode":"or","invert":true,"rules":[{"protocol":"dns"},{"port":8080}],"outbound":"o"}`, MatchNoLx},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			rule := newBlindRuleLx(t, testCase.rule)
			require.Equal(t, testCase.want, MatchBlindLx(rule, blindMetadataLx()))
		})
	}
}

// A set of one plain rule shares the groups of the rule it stands in: it may
// satisfy an address or a port the rule itself misses, so "no" would be wrong.
func TestMatchBlindRuleSetLx(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		name string
		rule string
		set  string
		want MatchLx
	}{
		{"set alone", `{"rule_set":"s","outbound":"o"}`, `{"domain":"a.test"}`, MatchUnknownLx},
		{"another inbound", `{"inbound":"tun","rule_set":"s","outbound":"o"}`, `{"domain":"a.test"}`, MatchNoLx},
		{"another port, the set has none", `{"port":22,"rule_set":"s","outbound":"o"}`, `{"domain":"a.test"}`, MatchNoLx},
		{"another port, the set has ours", `{"port":22,"rule_set":"s","outbound":"o"}`, `{"port":8080}`, MatchUnknownLx},
		{"another address, the set has names", `{"ip_cidr":"10.0.0.0/8","rule_set":"s","outbound":"o"}`, `{"domain":"a.test"}`, MatchUnknownLx},
		{"another address and port, the set has names", `{"ip_cidr":"10.0.0.0/8","port":22,"rule_set":"s","outbound":"o"}`, `{"domain":"a.test"}`, MatchNoLx},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			rule := newBlindRuleLx(t, testCase.rule).(*DefaultRule)
			var setOptions option.DefaultHeadlessRule
			require.NoError(t, json.Unmarshal([]byte(testCase.set), &setOptions))
			headlessRule, err := NewDefaultHeadlessRule(context.Background(), setOptions)
			require.NoError(t, err)
			rule.ruleSetItem.setList = []adapter.RuleSet{&blindSetLx{content: &ruleSetContent{rules: []adapter.HeadlessRule{headlessRule}}}}
			require.Equal(t, testCase.want, MatchBlindLx(rule, blindMetadataLx()))
		})
	}
}

type strangeItemLx struct{}

func (strangeItemLx) Match(*adapter.InboundContext) bool { return true }
func (strangeItemLx) String() string                     { return "strange" }

// A condition upstream adds later is unknown, whichever group it lands in.
func TestMatchBlindNewConditionLx(t *testing.T) {
	t.Parallel()
	rule := newBlindRuleLx(t, `{"inbound":"wg","outbound":"o"}`).(*DefaultRule)
	rule.allItems = append(rule.allItems, strangeItemLx{})
	require.Equal(t, MatchUnknownLx, MatchBlindLx(rule, blindMetadataLx()))
	rule.items = append(rule.items, strangeItemLx{})
	require.Equal(t, MatchUnknownLx, MatchBlindLx(rule, blindMetadataLx()))
}

func newBlindRuleLx(t *testing.T, content string) adapter.Rule {
	var options option.Rule
	require.NoError(t, json.Unmarshal([]byte(content), &options))
	rule, err := NewRule(context.Background(), log.NewNOPFactory().NewLogger("rule"), options, true)
	require.NoError(t, err)
	return rule
}

func blindMetadataLx() *adapter.InboundContext {
	return &adapter.InboundContext{
		Inbound:     "wg",
		InboundType: C.TypeWireGuard,
		Network:     "tcp",
		IPVersion:   4,
		Source:      M.SocksaddrFromNetIP(netip.MustParseAddrPort("10.99.0.2:40000")),
		Destination: M.SocksaddrFromNetIP(netip.MustParseAddrPort("127.0.0.1:8080")),
	}
}
