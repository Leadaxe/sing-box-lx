//go:build with_lx_command

package daemon

import (
	"context"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// lx: SPEC 139 §3.5, criteria 13 and 14 — the STUN test through the router on
// a loopback stand (stunTestConfig).

// stunStages returns the last snapshot of every stage, in id order.
func stunStages(events []*STUNTestProgress) []*ConnectionTestStage {
	byID := make(map[uint32]*ConnectionTestStage)
	var order []uint32
	for _, event := range events {
		stage := event.GetStage()
		if stage == nil {
			continue
		}
		if _, seen := byID[stage.Id]; !seen {
			order = append(order, stage.Id)
		}
		byID[stage.Id] = stage
	}
	stages := make([]*ConnectionTestStage, 0, len(order))
	for _, id := range order {
		stages = append(stages, byID[id])
	}
	return stages
}

// slowSocksServer accepts TCP and answers nothing for hold, then closes.
func slowSocksServer(t *testing.T, hold time.Duration) string {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				time.Sleep(hold)
				conn.Close()
			}()
		}
	}()
	t.Cleanup(func() {
		listener.Close()
		<-done
	})
	return listener.Addr().String()
}

// Criterion 13: route.final cannot reach the responder, a domain rule sends
// the server direct. The empty tag goes through the router and succeeds; the
// tag of route.final fails as before, with no stages.
func TestStartSTUNTest_ThroughRouter_LX(t *testing.T) {
	port, answered := startSTUNResponder(t)
	service := stunService(t, stunTestConfig(""))
	server := "stun.test:" + strconv.Itoa(int(port))

	stream := newRecordingSTUNStream(context.Background())
	if err := service.StartSTUNTest(&STUNTestRequest{Server: server}, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	events := stream.all()
	final := stream.final()
	if final == nil || !final.IsFinal || final.Error != "" {
		t.Fatalf("final = %v, want a successful result", final)
	}
	if !strings.HasPrefix(final.ExternalAddr, "127.0.0.1:") || final.RootCause != 0 {
		t.Fatalf("final = %v, want the external address and rootCause 0", final)
	}
	for _, event := range events {
		if !event.Routed {
			t.Fatalf("message without routed: %v", event)
		}
	}
	stages := stunStages(events)
	route := findStage(stages, "route")
	if route == nil || route.Result != ConnectionTestStageResult_STAGE_OK {
		t.Fatalf("route stage = %v in %v", route, kindsOf(stages))
	}
	if !strings.Contains(attrOf(route, "rule"), "stun.test") || attrOf(route, "outbound") != "direct" || attrOf(route, "network") != "udp" {
		t.Fatalf("route stage = %v, want the domain rule → direct over udp", route)
	}
	if route.Subject != server {
		t.Fatalf("route subject = %q, want the server as given (%q)", route.Subject, server)
	}
	dial := findStage(stages, "dial")
	if dial == nil || dial.Subject != "direct" || dial.Result != ConnectionTestStageResult_STAGE_OK {
		t.Fatalf("dial stage = %v, want OK direct", dial)
	}
	// A stage message repeats the last progress fields.
	var sawProgress bool
	for _, event := range events {
		if event.Stage == nil && event.ExternalAddr != "" {
			sawProgress = true
			continue
		}
		if sawProgress && event.Stage != nil && event.ExternalAddr == "" {
			t.Fatalf("a stage after the binding progress does not repeat it: %v", event)
		}
	}
	if answered() == 0 {
		t.Fatal("the responder was not reached")
	}

	// The tag of route.final: the upstream path, the socket on block.
	stream = newRecordingSTUNStream(context.Background())
	if err := service.StartSTUNTest(&STUNTestRequest{Server: server, OutboundTag: "blocked"}, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	for _, event := range stream.all() {
		if event.Routed || event.Stage != nil || event.RootCause != 0 {
			t.Fatalf("a tagged test carries lx fields: %v", event)
		}
	}
	if final := stream.final(); final == nil || !final.IsFinal || final.Error == "" {
		t.Fatalf("final = %v, want the upstream failure through route.final", final)
	}
}

// Criterion 14: a reject rule — the refusal is the error, the route stage is
// FAILED and is the root cause, and the STUN timeout is not waited for.
func TestStartSTUNTest_RejectRule_LX(t *testing.T) {
	port, _ := startSTUNResponder(t)
	service := stunService(t, stunTestConfig(""))

	stream := newRecordingSTUNStream(context.Background())
	started := time.Now()
	if err := service.StartSTUNTest(&STUNTestRequest{Server: "reject.stun.test:" + strconv.Itoa(int(port))}, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("the refusal took %v: the STUN timeout was waited for", elapsed)
	}
	final := stream.final()
	if final == nil || !final.IsFinal || !final.Routed || final.Error == "" {
		t.Fatalf("final = %v, want a routed failure", final)
	}
	if strings.Contains(final.Error, "STUN") || strings.Contains(final.Error, "binding") {
		t.Fatalf("error = %q, want the rule's refusal, not the STUN failure", final.Error)
	}
	route := findStage(stunStages(stream.all()), "route")
	t.Logf("error: %s; route %v", final.Error, route)
	if route == nil || route.Result != ConnectionTestStageResult_STAGE_FAILED {
		t.Fatalf("route stage = %v, want FAILED", route)
	}
	if final.RootCause != route.Id {
		t.Fatalf("rootCause = %d, want the route stage %d", final.RootCause, route.Id)
	}
	if rule := attrOf(route, "rule"); !strings.HasPrefix(rule, "route[0] ") || !strings.Contains(rule, "reject.stun.test") {
		t.Fatalf("rule = %q, want the reject rule named", rule)
	}
}

// A first-hop dial slower than the STUN timeout: the test waits for the path
// outcome, the dial failure is the error and the root cause.
func TestStartSTUNTest_SlowDialFailure_LX(t *testing.T) {
	port, _ := startSTUNResponder(t)
	socksAddress := slowSocksServer(t, 5*time.Second)
	service := stunService(t, stunTestConfig(socksAddress))

	stream := newRecordingSTUNStream(context.Background())
	if err := service.StartSTUNTest(&STUNTestRequest{Server: "slow.stun.test:" + strconv.Itoa(int(port))}, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	final := stream.final()
	if final == nil || !final.IsFinal || final.Error == "" {
		t.Fatalf("final = %v, want a failure", final)
	}
	stages := stunStages(stream.all())
	dial := findStage(stages, "dial")
	if dial == nil || dial.Subject != "slow" || dial.Result != ConnectionTestStageResult_STAGE_FAILED {
		t.Fatalf("dial stage = %v in %v, want FAILED slow", dial, kindsOf(stages))
	}
	if strings.Contains(final.Error, "binding request") {
		t.Fatalf("error = %q, want the dial failure, not the STUN timeout", final.Error)
	}
	t.Logf("error: %s; root cause %d; stages %v", final.Error, final.RootCause, kindsOf(stages))
	if final.RootCause == 0 {
		t.Fatalf("rootCause = 0, want a stage of the failed dial (stages %v)", stages)
	}
}

// Busy: with every test slot taken the routed test answers "busy".
func TestStartSTUNTest_Busy_LX(t *testing.T) {
	service := stunService(t, stunTestConfig(""))
	for i := 0; i < connectionTestConcurrency; i++ {
		connectionTestSlots <- struct{}{}
	}
	defer func() {
		for i := 0; i < connectionTestConcurrency; i++ {
			<-connectionTestSlots
		}
	}()
	stream := newRecordingSTUNStream(context.Background())
	if err := service.StartSTUNTest(&STUNTestRequest{Server: "stun.test:1"}, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if final := stream.final(); final == nil || final.Error != "busy" || !final.Routed {
		t.Fatalf("final = %v, want busy", final)
	}
}
