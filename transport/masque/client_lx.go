package masque

// lx: SPEC 060 — the opening of a tunnel under lx.sniff_guard. The Cloudflare
// WARP dialect of SPEC 110 (protocol token, static addresses, capsules without
// a context ID) rides on the upstream ClientOptions since 1.15.0-beta.1.

import (
	"context"
	"io"
	"net/netip"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
)

// ClientLXOptions are set by the masque-client endpoint.
type ClientLXOptions struct {
	// SniffGuardDial runs the opening of a tunnel under lx.sniff_guard
	// (lx: SPEC 060): one attempt of the node, retried at once with the
	// opposite decision when the guard asks for it. Nil opens the tunnel as
	// is. The HTTP/2 leg's ClientHello is shaped by the attempt in the
	// context; the HTTP/3 leg is guarded at its socket by the dialer
	// (lxdatagram.Dialer).
	SniffGuardDial func(ctx context.Context, do func(ctx context.Context) error) error
	// WidePath tells whether the QUIC connection of the tunnel is known to
	// carry full-size TCP segments over IPv6 (lx: SPEC 197). While it is false,
	// limitMSSLx lowers the MSS of the SYNs. Nil: the server has no such rule
	// and no SYN is changed.
	WidePath *atomic.Bool
	// ReceiveQueue is how many received HTTP/3 datagrams wait for the device
	// (lx: SPEC 110 §14, lx.masque.receive_queue). 0: no queue, as
	// upstream.
	ReceiveQueue int
}

// openTunnelLx opens the tunnel stream, under lx.sniff_guard when the
// endpoint is covered. The carrier record lets the TLS hook tell which
// outbound carries the attempt.
func (c *Client) openTunnelLx(ctx context.Context) (io.ReadWriteCloser, error) {
	ctx = c.httpClient.WithHTTP3FallbackTimeoutLx(ctx, http3FallbackTimeoutLx) // lx: SPEC 110 §15, G9
	stream, err := c.openGuardedLx(ctx)
	if err != nil {
		c.openFailedLx() // lx: SPEC 203
	}
	return stream, err
}

func (c *Client) openGuardedLx(ctx context.Context) (io.ReadWriteCloser, error) {
	if c.lx.SniffGuardDial == nil {
		return c.httpClient.OpenTunnel(ctx, c.request)
	}
	var stream io.ReadWriteCloser
	err := c.lx.SniffGuardDial(ctx, func(ctx context.Context) error {
		ctx, _ = adapter.ContextWithCarrierRecord(ctx)
		var err error
		stream, err = c.httpClient.OpenTunnel(ctx, c.request)
		return err
	})
	return stream, err
}

// StaticAddressesLx returns the tunnel addresses the config sets (`address`).
// With them the server's ADDRESS_ASSIGN is ignored, so they are the addresses
// of every session (lx: SPEC 187). Empty means the server assigns them.
func (c *Client) StaticAddressesLx() []netip.Prefix {
	return c.staticAddresses
}
