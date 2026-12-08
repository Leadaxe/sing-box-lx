//go:build with_lx_command

package daemon

// CaptureRunningConfigForTest exposes the GetRunningConfig snapshot encoder to
// the external daemon_test package, which can import libbox (libbox imports
// daemon, so an internal test cannot).
var CaptureRunningConfigForTest = captureRunningConfig

// OutboundConfigJSONForTest exposes the GetOutboundConfig document builder for
// the same reason.
var OutboundConfigJSONForTest = outboundConfigJSON
