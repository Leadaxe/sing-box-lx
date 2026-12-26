//go:build with_lx_command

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

// lx: SPEC 139 §3.7 — the rule set by which a rule matched and the rules left open.

var matchRouteSetsLx = map[string]string{
	"ads":     `[{"domain_suffix":"ads.test"}]`,
	"video":   `[{"domain_suffix":"video.test"}]`,
	"nets":    `[{"ip_cidr":"10.0.0.0/8"}]`,
	"many":    `[{"domain":"many.test"},{"ip_cidr":"10.0.0.0/8"}]`,
	"webport": `[{"domain":"web.test","port":80}]`,
	"udponly": `[{"network":"udp"}]`,
	"private": `[{"type":"logical","mode":"and","rules":[{"domain_suffix":"test"},{"ip_cidr":"10.0.0.0/8"}]}]`,
	"notads":  `[{"domain_suffix":"ads.test","invert":true}]`,
}

func newMatchRouteRuleLx(t *testing.T, content string) adapter.Rule {
	t.Helper()
	var options option.Rule
	require.NoError(t, json.Unmarshal([]byte(content), &options))
	rule, err := NewRule(context.Background(), log.NewNOPFactory().NewLogger("rule"), options, true)
	require.NoError(t, err)
	attachSetsLx(t, rule)
	return rule
}

func attachSetsLx(t *testing.T, rule adapter.HeadlessRule) {
	t.Helper()
	switch it := rule.(type) {
	case *LogicalRule:
		for _, branch := range it.rules {
			attachSetsLx(t, branch)
		}
	case *DefaultRule:
		if it.ruleSetItem == nil {
			return
		}
		for _, tag := range it.ruleSetItem.tagList {
			var rules []option.HeadlessRule
			require.NoError(t, json.Unmarshal([]byte(matchRouteSetsLx[tag]), &rules))
			ruleSet, err := NewLocalRuleSet(context.Background(), log.NewNOPFactory().NewLogger("rule-set"), tag, option.RuleSet{
				Type:          C.RuleSetTypeInline,
				InlineOptions: option.PlainRuleSet{Rules: rules},
			})
			require.NoError(t, err)
			it.ruleSetItem.setList = append(it.ruleSetItem.setList, ruleSet)
		}
	}
}

func matchRouteMetadataLx(destination string, addresses ...string) adapter.InboundContext {
	metadata := adapter.InboundContext{
		Network:     "tcp",
		Source:      M.ParseSocksaddr("10.99.0.2:40000"),
		Destination: M.ParseSocksaddr(destination),
	}
	for _, address := range addresses {
		metadata.DestinationAddresses = append(metadata.DestinationAddresses, netip.MustParseAddr(address))
	}
	return metadata
}

func TestMatchedRuleSetLx(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		name, rule, destination, want string
	}{
		{"second set", `{"rule_set":["ads","video"],"outbound":"o"}`, "a.video.test:443", "video"},
		{"the order of the rule", `{"rule_set":["many","nets"],"outbound":"o"}`, "10.0.0.1:443", "many"},
		{"with a plain condition", `{"network":"tcp","rule_set":["ads","video"],"outbound":"o"}`, "a.video.test:443", "video"},
		{"own domain", `{"domain":"own.test","rule_set":["ads"],"outbound":"o"}`, "own.test:443", ""},
		{"own domain that the set holds too", `{"domain":"x.ads.test","rule_set":["ads"],"outbound":"o"}`, "x.ads.test:443", ""},
		{"own domain, the target is in the set", `{"domain":"own.test","rule_set":["ads"],"outbound":"o"}`, "x.ads.test:443", "ads"},
		{"own port next to the set", `{"port":443,"rule_set":["video"],"outbound":"o"}`, "a.video.test:443", "video"},
		{"the port of the rule, the domain of the set", `{"port":443,"rule_set":["webport"],"outbound":"o"}`, "web.test:443", "webport"},
		{"source address", `{"rule_set":["nets"],"rule_set_ip_cidr_match_source":true,"outbound":"o"}`, "free.test:443", "nets"},
		{"inverted", `{"rule_set":["ads"],"invert":true,"outbound":"o"}`, "free.test:443", ""},
		{"no set", `{"domain":"own.test","outbound":"o"}`, "own.test:443", ""},
		{"or: the second branch", `{"type":"logical","mode":"or","rules":[{"rule_set":"ads"},{"rule_set":"video"}],"outbound":"o"}`, "a.video.test:443", "video"},
		{"or: the first branch has no set", `{"type":"logical","mode":"or","rules":[{"domain_suffix":"video.test"},{"rule_set":"video"}],"outbound":"o"}`, "a.video.test:443", ""},
		{"and: the first branch with a set", `{"type":"logical","mode":"and","rules":[{"domain_suffix":"test"},{"rule_set":["ads","video"]},{"rule_set":"private","invert":true}],"outbound":"o"}`, "a.video.test:443", "video"},
		{"and: only an inverted branch has a set", `{"type":"logical","mode":"and","rules":[{"domain_suffix":"test"},{"rule_set":"ads","invert":true}],"outbound":"o"}`, "free.test:443", ""},
		{"logical, inverted", `{"type":"logical","mode":"or","invert":true,"rules":[{"rule_set":"ads"}],"outbound":"o"}`, "free.test:443", ""},
		{"nested", `{"type":"logical","mode":"and","rules":[{"port":443},{"type":"logical","mode":"or","rules":[{"rule_set":"ads"},{"rule_set":"video"}]}],"outbound":"o"}`, "a.video.test:443", "video"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			rule := newMatchRouteRuleLx(t, testCase.rule)
			metadata := matchRouteMetadataLx(testCase.destination)
			matched := metadata
			require.True(t, rule.Match(&matched), "the case must match")
			require.Equal(t, testCase.want, MatchedRuleSetLx(rule, metadata))
		})
	}
}

// The three-valued walk repeats how the router combines conditions: with nothing
// missing it must answer exactly as Match does.
func TestUnknownRuleAgreesLx(t *testing.T) {
	t.Parallel()
	rules := []string{
		`{"domain":"own.test","outbound":"o"}`,
		`{"domain":"own.test","ip_cidr":"10.0.0.0/8","outbound":"o"}`,
		`{"ip_is_private":true,"port":443,"outbound":"o"}`,
		`{"source_ip_cidr":"10.0.0.0/8","source_port":1,"outbound":"o"}`,
		`{"ip_version":4,"outbound":"o"}`,
		`{"protocol":"tls","outbound":"o"}`,
	}
	for tag := range matchRouteSetsLx {
		rules = append(
			rules,
			`{"rule_set":"`+tag+`","outbound":"o"}`,
			`{"rule_set":["ads","`+tag+`"],"outbound":"o"}`,
			`{"domain":"own.test","rule_set":"`+tag+`","outbound":"o"}`,
			`{"port":443,"rule_set":"`+tag+`","outbound":"o"}`,
			`{"network":"tcp","ip_cidr":"192.0.2.0/24","rule_set":"`+tag+`","outbound":"o"}`,
			`{"rule_set":"`+tag+`","rule_set_ip_cidr_match_source":true,"outbound":"o"}`,
			`{"type":"logical","mode":"and","rules":[{"domain_suffix":"test"},{"rule_set":"`+tag+`"}],"outbound":"o"}`,
			`{"type":"logical","mode":"or","rules":[{"domain":"own.test"},{"rule_set":"`+tag+`"}],"outbound":"o"}`,
		)
	}
	connections := []adapter.InboundContext{
		matchRouteMetadataLx("own.test:443"),
		matchRouteMetadataLx("x.ads.test:80"),
		matchRouteMetadataLx("a.video.test:443"),
		matchRouteMetadataLx("web.test:443"),
		matchRouteMetadataLx("many.test:443", "10.0.0.1"),
		matchRouteMetadataLx("free.test:443", "192.0.2.1"),
		matchRouteMetadataLx("free.test:80", "10.0.0.1"),
		matchRouteMetadataLx("10.0.0.1:443"),
		matchRouteMetadataLx("192.0.2.1:80"),
	}
	for _, content := range rules {
		for _, inverted := range []bool{false, true} {
			if inverted {
				content = `{"invert":true,` + content[1:]
			}
			rule := newMatchRouteRuleLx(t, content)
			for _, metadata := range connections {
				matched := metadata
				matched.ResetRuleCache()
				require.Equal(t, matchOfLx(rule.Match(&matched)), unknownRuleLx(rule, metadata, 0), "%s for %s %v", content, metadata.Destination, metadata.DestinationAddresses)
			}
		}
	}
}

func TestNotEvaluatedLx(t *testing.T) {
	t.Parallel()
	const (
		address  = "the address of the domain is unknown"
		domain   = "the domain of the connection is unknown"
		protocol = "the protocol of the connection is unknown"
	)
	for _, testCase := range []struct {
		name, rule, destination string
		missing                 MissingLx
		want                    string
	}{
		{"nothing missing", `{"ip_cidr":"10.0.0.0/8","outbound":"o"}`, "free.test:443", 0, ""},
		{"address", `{"ip_cidr":"10.0.0.0/8","outbound":"o"}`, "free.test:443", MissingAddressLx, address},
		{"private address", `{"ip_is_private":true,"outbound":"o"}`, "free.test:443", MissingAddressLx, address},
		{"address, inverted", `{"ip_cidr":"10.0.0.0/8","invert":true,"outbound":"o"}`, "free.test:443", MissingAddressLx, address},
		{"address, another port", `{"ip_cidr":"10.0.0.0/8","port":22,"outbound":"o"}`, "free.test:443", MissingAddressLx, ""},
		{"address or a matching domain", `{"domain":"free.test","ip_cidr":"10.0.0.0/8","outbound":"o"}`, "free.test:443", MissingAddressLx, ""},
		{"address or another domain", `{"domain":"own.test","ip_cidr":"10.0.0.0/8","outbound":"o"}`, "free.test:443", MissingAddressLx, address},
		{"source address", `{"source_ip_cidr":"192.168.0.0/16","outbound":"o"}`, "free.test:443", MissingAddressLx, ""},
		{"set of addresses", `{"rule_set":["ads","nets"],"outbound":"o"}`, "free.test:443", MissingAddressLx, address},
		{"set of domains", `{"rule_set":["ads","video"],"outbound":"o"}`, "free.test:443", MissingAddressLx, ""},
		{"set of addresses for the source", `{"rule_set":"nets","rule_set_ip_cidr_match_source":true,"outbound":"o"}`, "free.test:443", MissingAddressLx, ""},
		{"set of several rules", `{"rule_set":"many","outbound":"o"}`, "free.test:443", MissingAddressLx, address},
		{"set of several rules, the domain is there", `{"rule_set":"many","outbound":"o"}`, "many.test:443", MissingAddressLx, ""},
		{"logical rule in a set", `{"rule_set":"private","outbound":"o"}`, "free.test:443", MissingAddressLx, address},
		{"domain", `{"rule_set":"ads","outbound":"o"}`, "192.0.2.1:443", MissingDomainLx, domain},
		{"protocol", `{"protocol":"quic","outbound":"o"}`, "192.0.2.1:443", MissingDomainLx | MissingProtocolLx | MissingClientLx, protocol},
		{"both needed", `{"domain":"own.test","protocol":"quic","outbound":"o"}`, "192.0.2.1:443", MissingDomainLx | MissingProtocolLx | MissingClientLx, domain + "; " + protocol},
		{"either would do", `{"type":"logical","mode":"or","rules":[{"domain":"own.test"},{"protocol":"quic"}],"outbound":"o"}`, "192.0.2.1:443", MissingDomainLx | MissingProtocolLx, domain + "; " + protocol},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			rule := newMatchRouteRuleLx(t, testCase.rule)
			require.Equal(t, testCase.want, NotEvaluatedLx(rule, matchRouteMetadataLx(testCase.destination), testCase.missing))
		})
	}
}
