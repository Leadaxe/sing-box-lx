//go:build with_lx_command

package dns

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"
	"github.com/sagernet/sing-box/option"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// lx: SPECS/TASKS/167-RULE_MATCH_COUNTERS — the DNS rule counters on the walk
// over the rules and on the armed rules of a race (rule П4), and the
// connection-test exemption (П5). The legacy loop is covered over a real box in
// daemon/started_service_rule_hits_lx_test.go.

func ruleHitsRouter(t *testing.T, raw []option.DNSRule, transports ...*fakeDNSTransport) (*Router, []adapter.DNSRule) {
	router := raceTestRouter(t, transports...)
	router.rawRules = raw
	router.initRuleHits()
	return router, raceTestRules(t, raw)
}

// П4: the walk suspends at a respond rule waiting for its response and checks it
// again after the resume; a match counts once, a rule that never matched stays 0.
func TestRuleHits_P4_WalkCountsOnce_LX(t *testing.T) {
	transportX := &fakeDNSTransport{tag: "x", delay: 50 * time.Millisecond, exchangeErr: context.DeadlineExceeded}
	transportY := &fakeDNSTransport{tag: "y", delay: 10 * time.Millisecond, rcode: mDNS.RcodeSuccess, address: netip.MustParseAddr("192.0.2.2")}
	router, rules := ruleHitsRouter(t, []option.DNSRule{
		evaluateRule("x", "x", false),
		evaluateRule("y", "y", false),
		respondRule("x", false, true),
		respondRule("y", false, true),
	}, transportX, transportY)
	result := raceTestExchange(router, rules)
	require.NoError(t, result.err)
	require.Equal(t, []uint64{1, 1, 0, 1, 0}, router.RuleHits())
}

// П4: an armed race rule counts when it matches, not when it is armed — the
// loser of the race stays at zero.
func TestRuleHits_P4_ArmedCountsOnMatch_LX(t *testing.T) {
	transportX := &fakeDNSTransport{tag: "x", delay: 300 * time.Millisecond, rcode: mDNS.RcodeSuccess, address: netip.MustParseAddr("192.0.2.1")}
	transportY := &fakeDNSTransport{tag: "y", delay: 10 * time.Millisecond, rcode: mDNS.RcodeSuccess, address: netip.MustParseAddr("192.0.2.2")}
	router, rules := ruleHitsRouter(t, []option.DNSRule{
		evaluateRule("x", "x", false),
		evaluateRule("y", "y", false),
		respondRule("x", true, true),
		respondRule("y", true, true),
	}, transportX, transportY)
	result := raceTestExchange(router, rules)
	require.NoError(t, result.err)
	require.Equal(t, netip.MustParseAddr("192.0.2.2"), responseAddress(t, result.response))
	require.Equal(t, []uint64{1, 1, 0, 1, 0}, router.RuleHits())
}

// П5: a query of a connection test carries a trace and is not counted; an index
// outside the table is ignored.
func TestRuleHits_P5_TraceNotCounted_LX(t *testing.T) {
	router, _ := ruleHitsRouter(t, []option.DNSRule{routeRule("x", false)})
	traced := lxtrace.With(context.Background(), lxtrace.New(lxtrace.Options{Probe: true}))
	router.ruleMatched(traced, 0, nil)
	router.countFinalHit(traced)
	router.ruleMatched(context.Background(), 5, nil)
	require.Equal(t, []uint64{0, 0}, router.RuleHits())
	router.ruleMatched(context.Background(), 0, nil)
	router.countFinalHit(context.Background())
	require.Equal(t, []uint64{1, 1}, router.RuleHits())
}

// П7: a walk that no rule ends reaches the default server — the final, counted
// after the rules; the rule that evaluated on the way counts as well.
func TestRuleHits_P7_WalkFinal_LX(t *testing.T) {
	transportX := &fakeDNSTransport{tag: "x", delay: 10 * time.Millisecond, exchangeErr: context.DeadlineExceeded}
	transportFinal := &fakeDNSTransport{tag: "final", delay: 10 * time.Millisecond, rcode: mDNS.RcodeSuccess, address: netip.MustParseAddr("192.0.2.9")}
	router, rules := ruleHitsRouter(t, []option.DNSRule{
		evaluateRule("x", "x", false),
		respondRule("x", false, true),
	}, transportX, transportFinal)
	result := raceTestExchange(router, rules)
	require.NoError(t, result.err)
	require.Equal(t, []uint64{1, 0, 1}, router.RuleHits())
}
