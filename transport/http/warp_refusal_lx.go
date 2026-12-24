package http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"reflect"

	"github.com/sagernet/sing-box/common/lxdatagram"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 110 §15, G13 — what a fast refusal of Cloudflare WARP means. A
// refused registration ends the attempt: no other HTTP version will be let in.
// Any other answer of the server sends the opening to HTTP/2 at once, and
// HTTP/3 is not remembered as broken: its path works. Only a client that
// SetWARPLx was called on follows this.

// ErrRegistrationRefusedLx is in the chain of an error by which WARP has
// refused the registration of the client.
var ErrRegistrationRefusedLx = E.New("WARP refused the registration: it is deleted, or the key is not its own")

// certificateUnknownAlertLx is the TLS alert certificate_unknown.
const certificateUnknownAlertLx = 46

// Set with HTTP/3 (warp_refusal_h3_lx.go).
var (
	// http3RegistrationRefusedLx tells the code WARP closes QUIC with.
	http3RegistrationRefusedLx = func(err error) bool { return false }
	// http3AnsweredLx tells an error of an HTTP/3 opening that is an answer of
	// the server, given after the handshake.
	http3AnsweredLx = func(err error) bool { return false }
)

// statusErrorLx marks an HTTP status as an answer of the server; the text is
// that of the error.
type statusErrorLx struct{ error }

func (e *statusErrorLx) Unwrap() error { return e.error }

func answeredStatusLx(response *http.Response) error {
	return &statusErrorLx{statusError(response)}
}

// dialErrorLx marks the error of a QUIC connection that has not opened. Until
// the end of the handshake anyone on the path may close it, and the socket may
// have failed under it.
type dialErrorLx struct{ error }

func (e *dialErrorLx) Unwrap() error { return e.error }

func dialFailedLx(err error) error {
	return &dialErrorLx{withoutRefusalLx(err)}
}

// withoutRefusalLx keeps the text alone of an error that carries the refusal of
// another WARP node, the one in the detour: it is not our registration.
func withoutRefusalLx(err error) error {
	if errors.Is(err, ErrRegistrationRefusedLx) {
		return E.New(err)
	}
	return err
}

// tlsHandshakeErrorLx marks the error of a TLS connection that has not opened:
// an alert in it need not come from the server.
type tlsHandshakeErrorLx struct{ error }

func (e *tlsHandshakeErrorLx) Unwrap() error { return e.error }

func (c *Client) tlsHandshakeFailedLx(err error) error {
	if !c.warpLx {
		return err
	}
	return &tlsHandshakeErrorLx{withoutRefusalLx(err)}
}

// SetWARPLx tells the client that its server is Cloudflare WARP. It is called
// before the first opening.
func (c *Client) SetWARPLx(isWARP bool) {
	c.warpLx = isWARP
}

// RefusalLx names a refused registration in err; any other error comes back as
// it is.
func (c *Client) RefusalLx(err error) error {
	if !c.warpLx || err == nil || errors.Is(err, ErrRegistrationRefusedLx) {
		return err
	}
	if !http3RegistrationRefusedLx(err) && !isCertificateRefusedLx(err) {
		return err
	}
	// HTTP/3 is available: it has brought the refusal.
	if joined, isJoined := err.(interface{ Unwrap() []error }); isJoined {
		if parts := joined.Unwrap(); len(parts) == 2 && parts[0] == ErrHTTP3Unavailable {
			err = parts[1]
		}
	}
	return E.Cause1(ErrRegistrationRefusedLx, err)
}

// isCertificateRefusedLx recognizes the refusal over HTTP/2. In TLS 1.3 the
// server judges the client certificate after the client has finished the
// handshake, so this alert is encrypted, comes from the server whose key we have
// checked and can only be about our certificate, which HTTP/3 shows as well. The
// type of the alert is private in crypto/tls and in utls; its number is not.
func isCertificateRefusedLx(err error) bool {
	if _, isHandshake := errors.AsType[*tlsHandshakeErrorLx](err); isHandshake {
		return false
	}
	opError, isOpError := errors.AsType[*net.OpError](err)
	if !isOpError || opError.Op != "remote error" {
		return false
	}
	alert := reflect.ValueOf(opError.Err)
	return alert.Kind() == reflect.Uint8 && alert.Uint() == certificateUnknownAlertLx
}

// openTunnelHTTP3Lx opens a tunnel over HTTP/3. lx.sniff_guard counts a
// connection that closes at once as a failure of the path; one the server has
// answered on is not.
func (c *Client) openTunnelHTTP3Lx(ctx context.Context, request *ClientTunnelRequest) (DatagramStream, error) {
	if !c.warpLx {
		return c.http3.OpenTunnel(ctx, request)
	}
	ctx, dialed := lxdatagram.ContextWithDialed(ctx)
	stream, err := c.http3.OpenTunnel(ctx, request)
	if err != nil {
		if http3AnsweredLx(err) {
			dialed.HandshakePassed()
		}
		return nil, c.RefusalLx(err)
	}
	return stream, nil
}

// leavesHTTP3Lx takes a fast failure of HTTP/3 of a WARP tunnel. next is false
// when the attempt ends with it.
func (c *Client) leavesHTTP3Lx(ctx context.Context, err error) (next bool) {
	if errors.Is(err, ErrRegistrationRefusedLx) {
		c.clearHTTP3Broken()
		return false
	}
	c.http3FailureLx.store(err)
	if http3AnsweredLx(err) {
		c.clearHTTP3Broken()
		// The tunnel will live on HTTP/2; the next attempt dials HTTP/3 anew.
		c.http3.CloseIdleConnections()
	} else {
		c.markHTTP3BrokenLx(ctx)
	}
	return true
}
