package libbox

// lx: SPEC 139 §3.5 — gomobile view of the routed STUN test: the result with
// the lx fields and the handler that also receives the stages. Upstream
// STUNTestHandler and STUNTestResult stay as they are; over a routed test they
// deliver the phases and the result without the stages.

// STUNTestStagesResult is STUNTestResult plus the fields of a routed test.
type STUNTestStagesResult struct {
	ExternalAddr     string
	LatencyMs        int32
	NATMapping       int32
	NATFiltering     int32
	NATTypeSupported bool

	// Error is the failure of the test (the STUN error, or the router's
	// refusal of a routed test); empty — the test completed. With an error
	// the STUN fields above are zero.
	Error string

	// Routed is true when the test went through the router (an empty tag).
	Routed bool
	// RootCause is the id of the stage that stopped the path; 0 — the path
	// was completed.
	RootCause int32
	// StagesTruncated is true when the stage cap was hit.
	StagesTruncated bool
}

// STUNTestStagesHandler receives a routed STUN test: the upstream progress,
// the connection-test stages (ConnectionTestStage, the same id first RUNNING,
// then completed) and the result. OnProgress does not fire for a message
// that only repeats the progress next to a stage. A failed test arrives in
// OnResult with Error and RootCause set, as in the connection test; OnError
// fires only on a transport failure of the stream.
type STUNTestStagesHandler interface {
	OnProgress(progress *STUNTestProgress)
	OnStage(stage *ConnectionTestStage)
	OnResult(result *STUNTestStagesResult)
	OnError(message string)
}
