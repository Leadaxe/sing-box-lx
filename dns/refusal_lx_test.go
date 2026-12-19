//go:build with_lx_command

package dns

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/refusal"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// lx: SPECS/TASKS/189-REFUSED_CONNECTIONS, R4 — a reject rule that matches while
// a race is pending ends the query only if the race is lost.

func rejectRule(responseTag string, race bool) option.DNSRule {
	rule := respondRule(responseTag, race, true)
	if responseTag == "" {
		rule = option.DNSRule{}
	}
	rule.DefaultOptions.DNSRuleAction = option.DNSRuleAction{Action: C.RuleActionTypeReject, Race: race}
	rule.DefaultOptions.RejectOptions.Method = C.RuleActionRejectMethodDefault
	return rule
}

func refusalsOf(t *testing.T, rcode int, raw ...option.DNSRule) (exchangeWithRulesResult, []refusal.Entry) {
	transport := &fakeDNSTransport{tag: "x", delay: 50 * time.Millisecond, rcode: rcode, address: netip.MustParseAddr("192.0.2.1")}
	router, rules := ruleHitsRouter(t, raw, transport)
	router.ctx = service.ContextWithDefaultRegistry(context.Background())
	store := refusal.NewStore(router.ctx)
	service.MustRegisterPtr(router.ctx, store)
	result := raceTestExchange(router, rules)
	entries, _ := store.Changes(new(refusal.Cursor))
	return result, entries
}

func TestRefused_R4_RaceWon_LX(t *testing.T) {
	result, entries := refusalsOf(t, mDNS.RcodeSuccess, evaluateRule("x", "x", false), respondRule("x", true, true), rejectRule("", false))
	require.Equal(t, netip.MustParseAddr("192.0.2.1"), responseAddress(t, result.response))
	require.Empty(t, entries)
}

func TestRefused_R4_RaceLost_LX(t *testing.T) {
	result, entries := refusalsOf(t, mDNS.RcodeNameError, evaluateRule("x", "x", false), respondRule("x", true, true), rejectRule("", false))
	require.NotNil(t, result.rejectAction)
	require.Len(t, entries, 1)
	require.Equal(t, int64(1), entries[0].Count)
	require.Equal(t, 2, entries[0].RuleIndex)
}

func TestRefused_R4_ArmedReject_LX(t *testing.T) {
	result, entries := refusalsOf(t, mDNS.RcodeSuccess, evaluateRule("x", "x", false), rejectRule("x", true))
	require.NotNil(t, result.rejectAction)
	require.Len(t, entries, 1)
	require.Equal(t, 1, entries[0].RuleIndex)
}
