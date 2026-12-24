package masque

import (
	"context"
	"errors"
	"net"
	"reflect"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing-box/transport/masque/connectip"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 021 — a registration WARP does not accept: deleted, or the key is
// another one's. The refusal is told by its code. It ends the bring-up: the
// other HTTP version shows the same certificate and would hear the same. The
// 1.15 line has the same rule for its masque-client (SPEC 110 §15, G13).

// ErrRegistrationRefusedLx is in the chain of an error by which WARP has
// refused the registration of the node.
var ErrRegistrationRefusedLx = E.New("WARP refused the registration: it is deleted, or the key is not its own")

const (
	// registrationStaleLx is the code WARP closes a QUIC connection with when it
	// does not accept the registration, with the reason "registration-stale".
	registrationStaleLx = 0x57525003
	// certificateUnknownAlertLx is the TLS alert certificate_unknown.
	certificateUnknownAlertLx = 46
)

// refusalLx names a refused registration in err, an error of a connection that
// has passed its handshake; any other error comes back as it is.
func (o *Outbound) refusalLx(err error) error {
	if err == nil || o.profile.RequestProtocol != masque.ProfileCloudflare().RequestProtocol {
		return err
	}
	err = withoutRefusalLx(err)
	original := err
	if closed, isClosed := errors.AsType[*connectip.CloseError](err); isClosed && closed.Cause != nil {
		err = closed.Cause // an open tunnel says only that it is closed
	}
	if errors.Is(err, quic.ErrTransportClosed) {
		return original // of the socket, which another connection may carry
	}
	if !isStaleRegistrationLx(err) && !isCertificateRefusedLx(err) {
		return original
	}
	return E.Cause1(ErrRegistrationRefusedLx, err)
}

// withoutRefusalLx keeps the text alone of an error that carries the refusal of
// another WARP node, the one in the detour: it is not our registration.
func withoutRefusalLx(err error) error {
	if errors.Is(err, ErrRegistrationRefusedLx) {
		return E.New(err)
	}
	return err
}

// isStaleRegistrationLx recognizes the refusal over HTTP/3.
func isStaleRegistrationLx(err error) bool {
	if closed, isClosed := errors.AsType[*quic.ApplicationError](err); isClosed {
		return closed.Remote && closed.ErrorCode == registrationStaleLx
	}
	// http3 puts its own error in place of the one of QUIC and does not keep it.
	closed, isClosed := errors.AsType[*http3.Error](err)
	return isClosed && closed.Remote && closed.ErrorCode == registrationStaleLx
}

// isCertificateRefusedLx recognizes the refusal over HTTP/2. In TLS 1.3 the
// server judges the client certificate after the client has finished the
// handshake, so this alert is encrypted, comes from the server whose key we have
// checked and can only be about our certificate, which HTTP/3 shows as well. An
// alert in the middle of the handshake may come from anyone on the path:
// connectH2Once does not bring it here. The type of the alert is private in
// crypto/tls; its number is not.
func isCertificateRefusedLx(err error) bool {
	opError, isOpError := errors.AsType[*net.OpError](err)
	if !isOpError || opError.Op != "remote error" {
		return false
	}
	alert := reflect.ValueOf(opError.Err)
	return alert.Kind() == reflect.Uint8 && alert.Uint() == certificateUnknownAlertLx
}

// guardedLx runs one leg inside lx.sniff_guard's Node.Dial. A refused
// registration says nothing against the path: the attempt is withdrawn, neither
// counted nor retried with the opposite decision.
func (o *Outbound) guardedLx(ctx context.Context, once func(ctx context.Context) error) error {
	return o.sniffGuard.Dial(ctx, func(ctx context.Context) error {
		err := once(ctx)
		if errors.Is(err, ErrRegistrationRefusedLx) {
			lxsniffguard.AttemptFromContext(ctx).Withdraw()
		}
		return err
	})
}
