package libbox

// lx: SPEC 203 — status snapshot of a masque-client endpoint.

import (
	"context"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
)

// MasqueEndpointStatus is the answer of CommandClient.GetMasqueStatus.
type MasqueEndpointStatus struct {
	EndpointTag string
	// connecting / up / down / asleep. down: the last attempt failed and the
	// next one waits for its pause. asleep: paused while unused, the next use
	// opens the tunnel. up says the tunnel is open, not that traffic passes.
	State string
	// Transport is the HTTP version carrying the tunnel, h3, h2 or h1, and
	// ConnectedSinceUnix the time it was opened; empty and 0 unless State is up.
	Transport          string
	ConnectedSinceUnix int64
	// LastError is the last failed attempt or break of an open tunnel. It stays
	// after a successful attempt: compare LastErrorUnix with
	// ConnectedSinceUnix. Empty and 0 when there was none.
	LastError     string
	LastErrorUnix int64
	// HTTP3Error is why HTTP/3 last gave way to HTTP/2. Stays like LastError.
	HTTP3Error     string
	HTTP3ErrorUnix int64
	// HandshakeDetour is the tag of the node the current tunnel was opened
	// through (the key handshake_detour); empty without the key and unless
	// State is up.
	HandshakeDetour string
}

// GetMasqueStatus returns the status snapshot of one masque-client endpoint
// (SPEC 203). The call never opens or wakes the tunnel. Errors: NotFound for an
// unknown tag, InvalidArgument for an endpoint of another type,
// FailedPrecondition while the service is not started.
func (c *CommandClient) GetMasqueStatus(tag string) (MasqueEndpointStatus, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (MasqueEndpointStatus, error) {
		response, err := client.GetMasqueStatus(ctx, &daemon.MasqueStatusRequest{Tag: tag})
		if err != nil {
			return MasqueEndpointStatus{}, E.Cause(err, "get masque status")
		}
		return MasqueEndpointStatus{
			EndpointTag:        response.EndpointTag,
			State:              response.State,
			Transport:          response.Transport,
			ConnectedSinceUnix: response.ConnectedSinceUnix,
			LastError:          response.LastError,
			LastErrorUnix:      response.LastErrorUnix,
			HTTP3Error:         response.Http3Error,
			HTTP3ErrorUnix:     response.Http3ErrorUnix,
			HandshakeDetour:    response.HandshakeDetour,
		}, nil
	})
}
