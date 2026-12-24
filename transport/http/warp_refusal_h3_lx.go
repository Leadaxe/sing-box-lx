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
		// http3.Error wraps it.
		closed, isClosed := errors.AsType[*quic.ApplicationError](err)
		return isClosed && closed.Remote && closed.ErrorCode == registrationStaleLx
	}
	http3AnsweredLx = func(err error) (answered bool, handshakePassed bool) {
		if _, isStatus := errors.AsType[*statusErrorLx](err); isStatus {
			return true, true
		}
		if closed, isClosed := errors.AsType[*quic.ApplicationError](err); isClosed {
			return closed.Remote, closed.Remote
		}
		if reset, isReset := errors.AsType[*quic.StreamError](err); isReset {
			return reset.Remote, reset.Remote
		}
		if closed, isClosed := errors.AsType[*quic.TransportError](err); isClosed {
			// Possibly in the middle of the handshake.
			return closed.Remote, false
		}
		// The stream has ended without a response.
		isEnd := errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)
		return isEnd, isEnd
	}
}
