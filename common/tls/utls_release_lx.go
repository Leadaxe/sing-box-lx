//go:build with_utls

package tls

// lx:begin SPEC 122 release the uTLS handshake state
//
// After a uTLS/REALITY handshake the UConn keeps the ClientHello, the key share
// private keys (an ML-KEM-768 decapsulation key is 7.8 KiB) and the extension
// objects for the life of the connection; the library never reads them again
// on TLS 1.3. releaseHandshakeState drops them once the handshake succeeded:
// ~14 KiB per connection in the core, ~3 KiB more through the utls fork's
// ReleaseHandshakeState (clientHelloSpec, ECH context).
//
// The upstream ALPN wrapper rebuilds the ClientHello on every HandshakeContext
// call to override the preset's ALPN; after a release a second call would
// rebuild from nil fields and panic. lxUTLSConn lets the upstream wrapper do
// the first handshake whole (the ALPN override, the ALPS filter that follows
// it, the ECH rejection error the retry of the dialer reads) and takes its protocol
// list away once the handshake succeeded: a later call goes straight to the
// UConn fast path. A failed handshake leaves the list, so a retry rebuilds, as
// upstream.
//
// Nothing of the upstream handshake is copied here on purpose: the copy this
// file carried before overrode the ALPN only, and upstream's later fixes in the
// wrapper (ALPS, ECH) never reached a uTLS connection.
//
// Not covered: an implicit handshake from UConn.Read/Write bypasses the wrapper
// (no ALPN override, as upstream, and no release); nothing in the tree relies on it.

import (
	"context"
	"sync"

	utls "github.com/metacubex/utls"
)

type lxUTLSConn struct {
	utlsALPNWrapper
	access sync.Mutex
}

func newLXUTLSConn(uConn *utls.UConn, nextProtos []string) *lxUTLSConn {
	return &lxUTLSConn{
		utlsALPNWrapper: utlsALPNWrapper{utlsConnWrapper: utlsConnWrapper{uConn}, nextProtocols: nextProtos},
	}
}

func (c *lxUTLSConn) HandshakeContext(ctx context.Context) error {
	c.access.Lock()
	defer c.access.Unlock()
	err := c.utlsALPNWrapper.HandshakeContext(ctx)
	if err != nil {
		// The state stays for the REALITY-style fallback and for the cached
		// handshake error a retry returns.
		return err
	}
	// The hello is on the wire: the upstream wrapper must not rebuild it. On
	// TLS 1.3 the state it would rebuild from is gone below; on TLS 1.2 the
	// hello stays as it was sent, for a renegotiation.
	c.nextProtocols = nil
	releaseHandshakeState(c.UConn)
	return nil
}

// releaseHandshakeState drops the handshake state of a completed TLS 1.3
// connection. TLS 1.2 keeps it: browser presets enable renegotiation through
// renegotiation_info (utls sets Config.Renegotiation from the extension), and a
// renegotiation rebuilds the hello from it; TLS 1.3 has no renegotiation.
// The fork method re-checks the version itself. Idempotent.
func releaseHandshakeState(uConn *utls.UConn) {
	if uConn.ConnectionState().Version != utls.VersionTLS13 {
		return
	}
	uConn.HandshakeState.Hello = nil
	uConn.HandshakeState.ServerHello = nil
	uConn.HandshakeState.State13 = utls.TLS13OnlyState{}
	uConn.Extensions = nil
	// The fork method also drops the ClientHelloSpec and ECH context; without
	// the fork (metacubex/utls) the core part above still applies.
	if releaser, isReleaser := any(uConn).(interface{ ReleaseHandshakeState() }); isReleaser {
		releaser.ReleaseHandshakeState()
	}
}

// lx:end SPEC 122
