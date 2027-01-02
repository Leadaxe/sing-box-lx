package masque

// lx: SPEC 060 — the opening of a tunnel under lx.sniff_guard. The Cloudflare
// WARP dialect of SPEC 110 (protocol token, static addresses, capsules without
// a context ID) rides on the upstream ClientOptions since 1.15.0-beta.1.

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"os"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	E "github.com/sagernet/sing/common/exceptions"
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
	// AroundOpen runs one opening of the tunnel (lx: SPEC 204): it calls open
	// and returns the stream the session gets. Its context ends early when a
	// network change or a pause cuts the opening; after an error the
	// connections of the HTTP client are closed. ErrReopenLx is not a failure:
	// the loop begins the next opening at once. SniffGuardDial runs inside open.
	AroundOpen func(ctx context.Context, open func(ctx context.Context) (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error)
	// Broken is called when a tunnel AroundOpen has opened ends by itself (lx:
	// SPEC 204), ready by then or not, but not by a refusal of the registration.
	// Paused is called on every Suspend; a pause that is taken back at once may
	// bring both. They are called under the lock of the client.
	Broken func()
	Paused func()
	// Slept is called before an opening when the device has slept since the one
	// before (lx: SPEC 204, 221).
	Slept func()
	// WallNow is the wall clock of a test (lx: SPEC 221); nil is time.Now.
	WallNow func() time.Time
}

// connectLx is connect with a refused registration named in the error, also when
// it ends a tunnel that is open (lx: SPEC 110 §15, G13).
func (c *Client) connectLx(ctx context.Context) (bool, error) {
	c.lxPause.running.Store(false) // lx: SPEC 221
	c.lxTunnel.around = false
	established, err := c.connect(ctx)
	return established, c.httpClient.RefusalLx(err)
}

// openTunnelLx opens the tunnel stream, under lx.sniff_guard when the
// endpoint is covered. The carrier record lets the TLS hook tell which
// outbound carries the attempt.
func (c *Client) openTunnelLx(ctx context.Context) (io.ReadWriteCloser, error) {
	ctx, opened := c.openingLx(ctx) // lx: SPEC 110 §15, G12
	defer opened()
	var guardLower func(ctx context.Context, open func(ctx context.Context) error) error
	if c.lx.SniffGuardDial != nil {
		guardLower = c.guardLowerLx
	}
	ctx = c.httpClient.WithTunnelRaceLx(ctx, http3FallbackTimeoutLx, guardLower) // lx: SPEC 110 §15, G9, G12
	ctx, reached := c.httpClient.WithTunnelStepLx(ctx)                           // lx: SPEC 203
	stream, err := c.openGuardedLx(ctx)
	if err != nil {
		c.openFailedLx()            // lx: SPEC 203
		if c.lx.AroundOpen == nil { // its errors name the path themselves
			err = c.openTimeoutLx(err, reached)
		}
	}
	return stream, err
}

// openTimeoutLx names the server in the error of an opening that ran out of
// time, and the HTTP version with the step it was waiting at, when they are
// known. With a version below HTTP/3 the error tells what HTTP/3 ended with too.
func (c *Client) openTimeoutLx(err error, reached func() (version string, step string)) error {
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, os.ErrDeadlineExceeded) {
		return err
	}
	where := "open tunnel to " + c.httpClient.ServerLx()
	version, step := reached()
	switch version {
	case "":
		return E.Cause(err, where)
	case "HTTP/3":
		if err != context.DeadlineExceeded { // it names HTTP/3 itself
			return E.Cause(err, where)
		}
	default:
		if failure := c.httpClient.HTTP3FailureLx(); failure != nil {
			where += ": " + failure.Err.Error() + "; " + version
			version = ""
		}
	}
	if version != "" {
		where += ": " + version
	}
	if step != "" {
		where += " " + step
	}
	return E.Cause(err, where)
}

func (c *Client) openGuardedLx(ctx context.Context) (io.ReadWriteCloser, error) {
	if c.lx.AroundOpen != nil {
		return c.openAroundLx(ctx) // lx: SPEC 204
	}
	return c.openUnderGuardLx(ctx)
}

func (c *Client) openUnderGuardLx(ctx context.Context) (io.ReadWriteCloser, error) {
	if c.lx.SniffGuardDial == nil {
		return c.httpClient.OpenTunnel(ctx, c.request)
	}
	var stream io.ReadWriteCloser
	err := c.lx.SniffGuardDial(ctx, func(ctx context.Context) error {
		ctx, _ = adapter.ContextWithCarrierRecord(ctx)
		var err error
		stream, err = c.httpClient.OpenTunnel(ctx, c.request)
		withdrawAttemptLx(ctx, err)
		return err
	})
	return stream, err
}

// guardLowerLx runs the HTTP/2 that has started next to a slow HTTP/3 as an
// attempt of its own (lx: SPEC 110 §15, G12): its fast error is retried while
// HTTP/3 is still running.
func (c *Client) guardLowerLx(ctx context.Context, open func(ctx context.Context) error) error {
	return c.lx.SniffGuardDial(ctx, func(ctx context.Context) error {
		ctx, _ = adapter.ContextWithCarrierRecord(ctx)
		err := open(ctx)
		withdrawAttemptLx(ctx, err)
		return err
	})
}

// withdrawAttemptLx drops the attempt of the guard that was cancelled by the
// victory of HTTP/3, by a network change or by a pause, and the one WARP has answered with a
// refusal of the registration (lx: SPEC 110 §15, G13): that is no outcome of the
// path.
func withdrawAttemptLx(ctx context.Context, err error) {
	if err == nil {
		return
	}
	if errors.Is(err, transportHTTP.ErrRegistrationRefusedLx) {
		lxsniffguard.AttemptFromContext(ctx).Withdraw()
		return
	}
	switch context.Cause(ctx) {
	case transportHTTP.ErrTunnelRaceLostLx, errNetworkChangedLx, errSuspendedLx:
		lxsniffguard.AttemptFromContext(ctx).Withdraw()
	}
}

// StaticAddressesLx returns the tunnel addresses the config sets (`address`).
// With them the server's ADDRESS_ASSIGN is ignored, so they are the addresses
// of every session (lx: SPEC 187). Empty means the server assigns them.
func (c *Client) StaticAddressesLx() []netip.Prefix {
	return c.staticAddresses
}
