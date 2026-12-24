//go:build with_lx_command

package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 037 — the snapshot must be a non-empty, well-formed JSON document that
// carries the outbounds the box was built from, keyed exactly like a config file
// (the client extracts per-node JSON from it by tag). Options are built
// programmatically: marshaling needs no registry (only unmarshal does), which is
// the same property FormatConfig relies on.
func TestCaptureRunningConfig_LX(t *testing.T) {
	options := option.Options{
		Outbounds: []option.Outbound{
			{Type: "direct", Tag: "direct-out", Options: &option.DirectOutboundOptions{}},
		},
	}
	content := captureRunningConfig(options)
	if content == "" {
		t.Fatal("expected a non-empty snapshot")
	}
	var document map[string]any
	if err := json.Unmarshal([]byte(content), &document); err != nil {
		t.Fatalf("snapshot is not valid JSON: %v", err)
	}
	outbounds, isList := document["outbounds"].([]any)
	if !isList || len(outbounds) != 1 {
		t.Fatalf("expected one outbound in the snapshot, got: %s", content)
	}
	outbound, isMap := outbounds[0].(map[string]any)
	if !isMap || outbound["tag"] != "direct-out" || outbound["type"] != "direct" {
		t.Fatalf("outbound lost its identity in the snapshot: %s", content)
	}
	if !strings.HasSuffix(strings.TrimRight(content, "\n"), "}") {
		t.Fatalf("snapshot is not a single JSON object: %q", content)
	}
}

// lx: SPEC 098 — the snapshot shows the root `lx` block canonical: an empty
// sub-block is dropped, an explicit teardown "0" stays a value, and the
// caller's options (which box.New resolves next) are untouched.
func TestCaptureRunningConfig_canonicalLXBlock_LX(t *testing.T) {
	zero := badoption.Duration(0)
	options := option.Options{
		Route: &option.RouteOptions{Final: option.OutboundReference{Tag: "direct-out"}},
		LX: &option.LXOptions{
			WG: &option.LXWGOptions{
				Idle: &option.LXWGIdleOptions{
					Suspend:          badoption.Duration(30 * time.Second),
					SuspendReachable: badoption.Duration(5 * time.Minute),
					Teardown:         &zero,
				},
				Buffers: &option.LXWGBuffersOptions{ReadDatagramCount: common.Ptr(128)},
			},
			MASQUE:      &option.LXMASQUEOptions{},
			TrustTunnel: &option.LXTrustTunnelOptions{IdleTimeout: badoption.Duration(2 * time.Minute)},
		},
	}
	content := captureRunningConfig(options)
	var document struct {
		Route map[string]any            `json:"route"`
		LX    map[string]map[string]any `json:"lx"`
	}
	if err := json.Unmarshal([]byte(content), &document); err != nil {
		t.Fatalf("snapshot is not valid JSON: %v", err)
	}
	if document.Route["final"] != "direct-out" {
		t.Fatalf("the rest of route must survive: %s", content)
	}
	idle, _ := document.LX["wg"]["idle"].(map[string]any)
	want := map[string]any{"suspend": "30s", "suspend_reachable": "5m0s", "teardown": "0s"}
	for key, value := range want {
		if idle[key] != value {
			t.Fatalf("lx.wg.idle.%s = %v, want %v: %s", key, idle[key], value, content)
		}
	}
	if _, present := document.LX["wg"]["buffers"]; present {
		t.Fatalf("lx.wg.buffers at its defaults must be dropped from the snapshot: %s", content)
	}
	if document.LX["trusttunnel"]["idle_timeout"] != "2m0s" {
		t.Fatalf("lx.trusttunnel must survive: %s", content)
	}
	if _, present := document.LX["masque"]; present {
		t.Fatalf("an empty lx.masque must be dropped from the snapshot: %s", content)
	}
	if options.LX.MASQUE == nil {
		t.Fatal("capturing the snapshot must not canonicalize the caller's options")
	}
}

// lx: SPEC 037 — handler state machine: not-started → FailedPrecondition; started
// without a captured snapshot (attached-service path) → Unavailable; started with a
// snapshot → the exact string back.
func TestGetRunningConfigHandler_LX(t *testing.T) {
	service := &StartedService{serviceStatus: &ServiceStatus{Status: ServiceStatus_IDLE}}
	_, err := service.GetRunningConfig(context.Background(), nil)
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("expected FailedPrecondition when not started, got %v", err)
	}

	service = &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance:      &Instance{},
	}
	_, err = service.GetRunningConfig(context.Background(), nil)
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("expected Unavailable without a captured snapshot, got %v", err)
	}

	service.instance.runningConfig = "{\n  \"log\": {}\n}\n"
	response, err := service.GetRunningConfig(context.Background(), nil)
	if err != nil {
		t.Fatalf("expected the snapshot back, got error %v", err)
	}
	if response.Content != service.instance.runningConfig {
		t.Fatalf("snapshot mutated in transit: %q", response.Content)
	}
}

// lx: the attached-service path (services: [{type: "api"}]) builds an Instance with a nil
// *box.Box, so GetRules must never reach for it — it used to call instance.Router() there
// and take the whole process down with a nil deref. Started-without-a-router degrades to
// Unavailable; with a router in place the rule table comes back from the context-resolved
// field, never from the box.
func TestGetRulesHandler_LX(t *testing.T) {
	service := &StartedService{serviceStatus: &ServiceStatus{Status: ServiceStatus_IDLE}}
	if _, err := service.GetRules(context.Background(), nil); err == nil {
		t.Fatal("expected an error when not started")
	}

	// The attached-service shape: started, no *box.Box, no router.
	service = &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance:      &Instance{ctx: context.Background()},
	}
	_, err := service.GetRules(context.Background(), nil)
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("expected Unavailable without a router, got %v", err)
	}

	service.instance.router = &stubRouterLX{rules: []adapter.Rule{stubRuleLX{}}}
	response, err := service.GetRules(context.Background(), nil)
	if err != nil {
		t.Fatalf("expected the rule table back, got error %v", err)
	}
	// One route rule and the route final (SPEC 167); no DNS router in the context.
	if len(response.Rules) != 2 {
		t.Fatalf("expected one route rule and the final, got %d", len(response.Rules))
	}
	rule := response.Rules[0]
	if rule.Type != "default" || rule.Payload != "stub-rule" || rule.Action != "route" || rule.IsDNS {
		t.Fatalf("rule lost its identity in transit: %+v", rule)
	}
	if final := response.Rules[1]; final.Type != "final" || final.Index != 1 || final.IsDNS {
		t.Fatalf("route final: %+v", final)
	}
}

// stubRouterLX serves Rules() and panics on everything else — GetRules must touch nothing
// but the rule table, and a panic here is a louder failure than a nil return.
type stubRouterLX struct {
	adapter.Router
	rules []adapter.Rule
}

func (r *stubRouterLX) Rules() []adapter.Rule { return r.rules }

type stubRuleLX struct {
	adapter.Rule
}

func (stubRuleLX) Type() string               { return "default" }
func (stubRuleLX) String() string             { return "stub-rule" }
func (stubRuleLX) Action() adapter.RuleAction { return stubRuleActionLX{} }

type stubRuleActionLX struct {
	adapter.RuleAction
}

func (stubRuleActionLX) String() string { return "route" }
