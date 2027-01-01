package http

// lx: SPEC 203 — the step an opening below HTTP/3 has reached, for the error
// of an opening that ran out of time: the end of the context does not tell
// whether the server was silent to TCP, to the TLS handshake or to the request.

import (
	"context"
	"net"
	"sync/atomic"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const (
	tunnelStepNoneLx int32 = iota
	tunnelStepConnectLx
	tunnelStepTLSLx
	tunnelStepSettingsLx
	tunnelStepRequestLx
)

type tunnelStepKeyLx struct{}

// tunnelStepLx names its client: through a detour the context of an opening
// reaches other HTTP clients.
type tunnelStepLx struct {
	owner *Client
	step  atomic.Int32
}

// WithTunnelStepLx makes the openings of this client under the context record
// the step they have reached. step reports it, empty before the first one.
func (c *Client) WithTunnelStepLx(ctx context.Context) (stepCtx context.Context, step func() string) {
	record := &tunnelStepLx{owner: c}
	return context.WithValue(ctx, tunnelStepKeyLx{}, record), func() string {
		switch record.step.Load() {
		case tunnelStepConnectLx:
			return "TCP connection"
		case tunnelStepTLSLx:
			return "TLS handshake"
		case tunnelStepSettingsLx:
			return "SETTINGS"
		case tunnelStepRequestLx:
			return "tunnel request"
		default:
			return ""
		}
	}
}

func (c *Client) markTunnelStepLx(ctx context.Context, step int32) {
	if c == nil {
		return
	}
	record, isSet := ctx.Value(tunnelStepKeyLx{}).(*tunnelStepLx)
	if isSet && record.owner == c {
		record.step.Store(step)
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
