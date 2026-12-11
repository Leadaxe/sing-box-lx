package masque

import (
	"context"
	"errors"
	"io"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/transport/masque"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 108 — the bound of the CONNECT-IP exchange.
//
// The connection manager dials without a deadline, and the QUIC handshake
// (or TCP+TLS on h2) ends once the server answers it. A server that completes
// the handshake and never answers CONNECT-IP held the dial of the node for
// ever: readResponse and the h2 frame loop honour the context, but the context
// had no deadline. The bound covers the exchange only: it starts once the
// connection to the server is there, and the established tunnel does not
// depend on it. The value follows the HTTP proxy's CONNECT bound (SPEC 161).
var connectExchangeTimeoutLx = C.TCPTimeout

// boundConnectExchangeLx runs one CONNECT-IP exchange under the bound. When
// the bound (and not the caller) ended it, the error says so; the cause stays
// in the chain, so errors.Is(err, context.DeadlineExceeded) still holds on h3.
func boundConnectExchangeLx(ctx context.Context, exchange func(ctx context.Context) (io.Closer, masque.IpConn, error)) (io.Closer, masque.IpConn, error) {
	exchangeCtx, cancel := context.WithTimeout(ctx, connectExchangeTimeoutLx)
	defer cancel()
	closer, ipConn, err := exchange(exchangeCtx)
	if err != nil && ctx.Err() == nil && errors.Is(exchangeCtx.Err(), context.DeadlineExceeded) {
		err = E.Cause(err, "masque: no answer to CONNECT-IP within ", connectExchangeTimeoutLx)
	}
	return closer, ipConn, err
}
