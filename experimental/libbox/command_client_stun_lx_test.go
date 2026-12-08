package libbox

import (
	"testing"

	"github.com/sagernet/sing-box/daemon"
)

// lx: SPEC 139 §3.5 — the stages handler: a stage message goes to OnStage
// only (its progress fields are a repeat), progress to OnProgress, the final
// message to OnResult with the lx fields, a failed test included.

type recordingSTUNStagesHandler struct {
	progress []*STUNTestProgress
	stages   []*ConnectionTestStage
	results  []*STUNTestStagesResult
	errors   []string
}

func (h *recordingSTUNStagesHandler) OnProgress(progress *STUNTestProgress) {
	h.progress = append(h.progress, progress)
}
func (h *recordingSTUNStagesHandler) OnStage(stage *ConnectionTestStage) {
	h.stages = append(h.stages, stage)
}
func (h *recordingSTUNStagesHandler) OnResult(result *STUNTestStagesResult) {
	h.results = append(h.results, result)
}
func (h *recordingSTUNStagesHandler) OnError(message string) { h.errors = append(h.errors, message) }

func TestDeliverSTUNTestStagesEvent_LX(t *testing.T) {
	handler := &recordingSTUNStagesHandler{}
	for _, event := range []*daemon.STUNTestProgress{
		{Routed: true},
		{Routed: true, Stage: &daemon.ConnectionTestStage{Id: 1, Kind: "route", Result: daemon.ConnectionTestStageResult_STAGE_OK}},
		{Routed: true, ExternalAddr: "192.0.2.1:1"},
		{Routed: true, ExternalAddr: "192.0.2.1:1", Stage: &daemon.ConnectionTestStage{Id: 2, Kind: "dial"}},
		{Routed: true, IsFinal: true, ExternalAddr: "192.0.2.1:1", LatencyMs: 7, StagesTruncated: true},
	} {
		deliverSTUNTestStagesEvent(event, handler)
	}
	if len(handler.progress) != 2 || len(handler.stages) != 2 || len(handler.results) != 1 || len(handler.errors) != 0 {
		t.Fatalf("progress %d, stages %d, results %d, errors %d; want 2, 2, 1, 0", len(handler.progress), len(handler.stages), len(handler.results), len(handler.errors))
	}
	if handler.stages[1].Kind() != "dial" || handler.stages[1].ID() != 2 {
		t.Fatalf("stage = %+v", handler.stages[1])
	}
	result := handler.results[0]
	if !result.Routed || !result.StagesTruncated || result.ExternalAddr != "192.0.2.1:1" || result.LatencyMs != 7 {
		t.Fatalf("result = %+v", result)
	}

	failed := &recordingSTUNStagesHandler{}
	deliverSTUNTestStagesEvent(&daemon.STUNTestProgress{IsFinal: true, Routed: true, Error: "rejected", RootCause: 1}, failed)
	if len(failed.errors) != 0 || len(failed.results) != 1 || failed.results[0].Error != "rejected" || failed.results[0].RootCause != 1 || !failed.results[0].Routed {
		t.Fatalf("a failed test must go to OnResult with Error and RootCause: %+v", failed)
	}
}
