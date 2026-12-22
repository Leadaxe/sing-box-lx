//go:build with_lx_command

package daemon

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/common/lxtrace"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 139 §4, §6 — the `route` stage names the rule by its place in route.rules
// and the non-final rules applied before it, whether the route went through or was
// refused.

const routeRuleConfig = `{
  "log": {"disabled": true},
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {
    "final": "direct",
    "rules": [
      {"action": "sniff", "timeout": "10ms"},
      {"domain": ["never.test"], "action": "reject"},
      {"network": "udp", "port": 443, "action": "reject"},
      {"domain": ["direct.test"], "action": "route", "outbound": "direct"}
    ]
  }
}`

func TestStartConnectionTest_RouteRule_LX(t *testing.T) {
	service, _, _ := ruleHitsServiceWith(t, routeRuleConfig)
	for _, testCase := range []struct {
		name, link, network string
		result              ConnectionTestStageResult
		rule, action        string
		quicRejected        string
	}{
		{"routed", "http://direct.test/", "tcp", ConnectionTestStageResult_STAGE_OK, "route[3] domain=direct.test", "route(direct)", ""},
		{"final", "http://other.test/", "tcp", ConnectionTestStageResult_STAGE_OK, "final", "route", ""},
		{"rejected", "https://other.test/", "udp", ConnectionTestStageResult_STAGE_FAILED, "route[2] network=udp port=443", "reject", "route[2] network=udp port=443"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			stream := newRecordingStream(context.Background())
			require.NoError(t, service.StartConnectionTest(&ConnectionTestRequest{
				Link:    testCase.link,
				Network: testCase.network,
				Depth:   ConnectionTestDepth_DEPTH_ROUTE,
			}, stream))
			route := findStage(stream.finalStages(), stageRoute)
			require.NotNil(t, route)
			require.Equal(t, testCase.result, route.Result, route)
			require.Equal(t, testCase.rule, attrOf(route, "rule"))
			require.Equal(t, testCase.action, attrOf(route, "action"))
			require.Equal(t, []string{"route[0] => sniff(10ms)"}, attrsOf(route, "applied"))
			finding := wireFinding(stream.result(), lxtrace.FindingQUICRejected)
			if testCase.quicRejected == "" {
				require.Nil(t, finding)
				return
			}
			require.NotNil(t, finding, stream.result().Findings)
			require.Equal(t, []uint32{route.Id}, finding.Stages)
			require.Equal(t, testCase.quicRejected, findingAttrOf(finding, "rule"))
		})
	}
}
