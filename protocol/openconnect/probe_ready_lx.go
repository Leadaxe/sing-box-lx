package openconnect

import "github.com/sagernet/sing-box/adapter"

var _ adapter.EndpointProgressReporter = (*Endpoint)(nil)

// EndpointProgress implements adapter.EndpointProgressReporter (lx: SPEC 015). The
// client does not tell how far it has got: only the server is known.
func (e *Endpoint) EndpointProgress() string {
	if e.client.Status().Suspended || e.server == "" {
		return ""
	}
	return "still connecting to " + e.server
}
