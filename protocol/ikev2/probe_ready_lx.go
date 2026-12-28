package ikev2

import "github.com/sagernet/sing-box/adapter"

var _ adapter.EndpointProgressReporter = (*ClientEndpoint)(nil)

// EndpointProgress implements adapter.EndpointProgressReporter (lx: SPEC 015). The
// client does not tell how far it has got: only the server is known.
func (c *ClientEndpoint) EndpointProgress() string {
	if c.client.Status().Suspended || c.server == "" {
		return ""
	}
	return "still connecting to " + c.server
}
