package http

// lx: SPEC 203 — the HTTP version an opening of a tunnel was trying and the step
// it has reached, for the error of an opening that ran out of time: the end of
// the context does not tell whether the server was silent to TCP, to the TLS
// handshake or to the request.

import (
	"context"
	"net"
	"sync"
	"sync/atomic"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const (
	tunnelStepConnectLx  = "TCP connection"
	tunnelStepTLSLx      = "TLS handshake"
	tunnelStepSettingsLx = "SETTINGS"
	tunnelStepRequestLx  = "tunnel request"
)

type tunnelStepKeyLx struct{}

// tunnelStepLx names its client: through a detour the context of an opening
// reaches other HTTP clients.
type tunnelStepLx struct {
	owner  *Client
	access sync.Mutex
	// version is empty while HTTP/3 and the lower versions race: HTTP/3 runs
	// beside them and is not the one the opening waits for last.
	version string
	step    string
}

// WithTunnelStepLx makes the openings of this client under the context record
// what they are trying. reached reports the HTTP version and its step; either is
// empty when it is not known. HTTP/3 has no steps.
func (c *Client) WithTunnelStepLx(ctx context.Context) (stepCtx context.Context, reached func() (version string, step string)) {
	record := &tunnelStepLx{owner: c}
	return context.WithValue(ctx, tunnelStepKeyLx{}, record), func() (string, string) {
		record.access.Lock()
		defer record.access.Unlock()
		return record.version, record.step
	}
}

func (c *Client) tunnelStepLx(ctx context.Context) *tunnelStepLx {
	record, isSet := ctx.Value(tunnelStepKeyLx{}).(*tunnelStepLx)
	if !isSet || c == nil || record.owner != c {
		return nil
	}
	return record
}

// beginTunnelVersionLx records that the opening goes over to version.
func (c *Client) beginTunnelVersionLx(ctx context.Context, version string, step string) {
	if record := c.tunnelStepLx(ctx); record != nil {
		record.access.Lock()
		record.version, record.step = version, step
		record.access.Unlock()
	}
}

func (c *Client) markTunnelStepLx(ctx context.Context, step string) {
	if record := c.tunnelStepLx(ctx); record != nil {
		record.access.Lock()
		record.step = step
		record.access.Unlock()
	}
}

// tunnelStepDialerLx is the dialer under the TLS of a client: a connection it
// returns is the start of the TLS handshake.
type tunnelStepDialerLx struct {
	N.Dialer
	owner atomic.Pointer[Client]
}

func (d *tunnelStepDialerLx) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	owner := d.owner.Load()
	owner.markTunnelStepLx(ctx, tunnelStepConnectLx)
	conn, err := d.Dialer.DialContext(ctx, network, destination)
	if err == nil {
		owner.markTunnelStepLx(ctx, tunnelStepTLSLx)
	}
	return conn, err
}

func (d *tunnelStepDialerLx) Upstream() any {
	return d.Dialer
}
