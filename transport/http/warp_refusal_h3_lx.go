//go:build with_quic

package http

import (
	"errors"
	"io"

	"github.com/sagernet/quic-go"
)

// registrationStaleLx is the code WARP closes a QUIC connection with when it
// does not accept the registration, with the reason "registration-stale".
const registrationStaleLx quic.ApplicationErrorCode = 0x57525003

func init() {
	http3RegistrationRefusedLx = func(err error) bool {
		if errors.Is(err, quic.ErrTransportClosed) {
			return false // of the socket, which another QUIC connection may carry
		}
		// http3.Error wraps it.
		closed, isClosed := errors.AsType[*quic.ApplicationError](err)
		return isClosed && closed.Remote && closed.ErrorCode == registrationStaleLx
	}
	http3AnsweredLx = func(err error) bool {
		if _, isStatus := errors.AsType[*statusErrorLx](err); isStatus {
			return true
		}
		if errors.Is(err, quic.ErrTransportClosed) { // the socket has failed
			return false
		}
		// The code of an application comes under the keys of a finished handshake.
		if closed, isClosed := errors.AsType[*quic.ApplicationError](err); isClosed {
			return closed.Remote
		}
		if _, isDial := errors.AsType[*dialErrorLx](err); isDial {
			return false
		}
		if reset, isReset := errors.AsType[*quic.StreamError](err); isReset {
			return reset.Remote
		}
		if closed, isClosed := errors.AsType[*quic.TransportError](err); isClosed {
			return closed.Remote
		}
		// The stream has ended without a response.
		return errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
	}
}
