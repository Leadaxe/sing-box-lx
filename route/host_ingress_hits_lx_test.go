//go:build with_lx_command

package route_test

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

// SPEC 188 H1: the counters count the rule that gave the verdict; accept and a
// delivery without a rule count nothing.
func TestHostIngressRuleHitsLx(t *testing.T) {
	for _, testCase := range []struct {
		name, rules, network string
		port                 uint16
		want                 []uint64
	}{
		{"deliver", ruleSniff + "," + ruleDevice + "," + ruleClosed, "tcp", 0, []uint64{0, 1, 0, 0}},
		{"reject", ruleSniff + "," + ruleClosed, "tcp", 0, []uint64{0, 1, 0}},
		{"hijack", ruleDNS + "," + ruleClosed, "udp", 53, []uint64{1, 0, 0}},
		{"accept", ruleGateway, "tcp", 0, []uint64{0, 0}},
		{"no rule", ``, "tcp", 0, []uint64{0}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			router := newHostIngressRouter(t, testCase.rules, "vpn")
			router.(adapter.HostIngressRouterLx).JudgeHostIngressLx(hostIngressMetadata(testCase.network, "10.99.0.1", testCase.port))
			require.Equal(t, testCase.want, router.(interface{ RuleHits() []uint64 }).RuleHits())
		})
	}
}
