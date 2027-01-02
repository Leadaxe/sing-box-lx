package adapter

import "time"

// lx: SPEC 203 — status of the tunnel of a masque-client endpoint for
// observability.

// EndpointStateConnecting: an attempt to open the tunnel is running. Reported
// by MASQUEStatusReporter only.
const EndpointStateConnecting = "connecting"

// MASQUEStatus is a snapshot of the tunnel of one masque-client endpoint.
type MASQUEStatus struct {
	// State is EndpointStateConnecting, EndpointStateUp, EndpointStateDown (the
	// last attempt failed, the next one waits) or EndpointStateAsleep.
	State string
	// Transport is the HTTP version carrying the tunnel, "h3", "h2" or "h1",
	// and ConnectedSince the time it was opened; both only in EndpointStateUp.
	Transport      string
	ConnectedSince time.Time
	// LastError is the last failed attempt or break of an open tunnel. It stays
	// after a successful attempt; the time tells whether it is an old one.
	LastError     string
	LastErrorTime time.Time
	// HTTP3Error is why HTTP/3 last gave way to a lower version.
	HTTP3Error     string
	HTTP3ErrorTime time.Time
	// HandshakeDetour is the tag of the node the current tunnel was opened
	// through (lx: SPEC 204); only in EndpointStateUp.
	HandshakeDetour string
	// HandshakeDetourStage is the step of the opening that runs through that node
	// (lx: SPEC 204 S7), one of the values below; empty when none runs.
	HandshakeDetourStage string
	// How the last connection was opened through that node (lx: SPEC 204 S7): over
	// its UDP (empty: not tried, HandshakeDetourOK or HandshakeDetourFailed),
	// through a temporary tunnel over HTTP/2 (empty: not opened, or any of the
	// three), and whether it moved to the direct line. In EndpointStateConnecting
	// they are of the opening that runs, and empty before it has begun.
	HandshakeDetourUDP    string
	HandshakeDetourTunnel string
	HandshakeDetourMoved  bool
	// HandshakeDetourFailure is why that opening failed, one of the codes below;
	// empty while it runs and after one that succeeded.
	HandshakeDetourFailure string
}

const (
	HandshakeDetourOK     = "ok"     // the server has opened the tunnel
	HandshakeDetourOpen   = "open"   // the temporary tunnel is open, the other one is not
	HandshakeDetourFailed = "failed" // no tunnel over UDP, or no temporary one
)

// The values of MASQUEStatus.HandshakeDetourStage.
const (
	HandshakeDetourStageUDP    = "udp"    // the handshake over the UDP of the node
	HandshakeDetourStageTunnel = "tunnel" // the temporary tunnel is being opened, or the handshake goes through it
	HandshakeDetourStageMoving = "moving" // the move to the direct line
)

// The values of MASQUEStatus.HandshakeDetourFailure.
const (
	HandshakeDetourFailureHelper     = "helper"          // nothing opened through the node
	HandshakeDetourFailureNoUDP      = "no_udp"          // handshake.mode is h3, and UDP through the node does not work
	HandshakeDetourFailureNoHTTP2    = "server_no_http2" // the address of the server may not serve WARP over HTTP/2
	HandshakeDetourFailureNoHTTP3    = "server_no_http3" // and over HTTP/3
	HandshakeDetourFailureHandshake  = "handshake"       // the server has not opened the tunnel for another reason
	HandshakeDetourFailureDirectLine = "direct_line"     // the move to the direct line
)

// MASQUEStatusReporter is implemented by the masque-client endpoint. The call
// neither opens nor wakes the tunnel.
type MASQUEStatusReporter interface {
	MASQUEStatus() MASQUEStatus
}
