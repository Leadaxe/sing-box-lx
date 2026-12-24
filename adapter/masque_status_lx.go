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
}

// MASQUEStatusReporter is implemented by the masque-client endpoint. The call
// neither opens nor wakes the tunnel.
type MASQUEStatusReporter interface {
	MASQUEStatus() MASQUEStatus
}
