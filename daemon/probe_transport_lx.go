//go:build with_lx_command

package daemon

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/certificate"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/common/ntp"
)

// probeMaxResponseHeaderBytes bounds the headers of one response to a probe.
const probeMaxResponseHeaderBytes = 64 << 10

// newProbeTransport is the HTTP transport of the core's own probes: GetURLViaOutbound
// (SPEC 058) and the connection test (SPEC 139). One per call, with no keep-alive: a
// probe must not keep a socket (or a WG tunnel) alive afterwards. release closes what
// the transport holds; it is never nil.
//
// The target's certificate is verified with the roots and the clock of the core (issue
// #96): a root from the `certificate` section is trusted here as it is by the traffic
// through the node, and a wrong system clock is corrected by the `ntp` section. The core
// registers its store whenever the section is set, and always on Android.
func newProbeTransport(ctx context.Context, dial func(ctx context.Context, network, addr string) (net.Conn, error)) (transport *http.Transport, release func(), err error) {
	tlsConfig := &tls.Config{
		Time:    ntp.TimeFuncFromContext(ctx),
		RootCAs: adapter.RootPoolFromContext(ctx),
	}
	closeStore := func() {}
	if tlsConfig.RootCAs == nil && C.IsAndroid {
		// The system x509 pool is empty inside a mobile process, so HTTPS needs the same
		// certificate store libbox's own HTTP client uses — without it every https:// probe
		// would fail verification on Android regardless of the node.
		store, err := certificate.NewStore(ctx, logger.NOP(), option.CertificateOptions{})
		if err != nil {
			return nil, closeStore, E.Cause(err, "initialize certificate store")
		}
		// Same pattern as libbox NewHTTPClient: the store fills its pool at
		// Initialize and releases it through the scope.
		storeScope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
		closeStore = func() { storeScope.Close() }
		err = store.Start(adapter.StartStateInitialize, storeScope)
		if err != nil {
			return nil, closeStore, E.Cause(err, "initialize certificate store")
		}
		tlsConfig.RootCAs = store.Pool()
	}
	transport = &http.Transport{
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: C.TCPTimeout,
		DisableKeepAlives:   true,
		DialContext:         dial,
		TLSClientConfig:     tlsConfig,
		// The answer carries Content-Type and the Location of every hop whole;
		// the net/http default of 10 MiB would outgrow a gRPC message.
		MaxResponseHeaderBytes: probeMaxResponseHeaderBytes,
	}
	return transport, func() {
		transport.CloseIdleConnections()
		closeStore()
	}, nil
}
