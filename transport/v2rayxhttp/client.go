// Package v2rayxhttp implements the client side of the Xray "XHTTP"
// (a.k.a. "splithttp") v2ray transport for sing-box-lx. It is a lean-native
// implementation written on sing-box/sing primitives and the in-tree
// v2rayhttp HTTP/2 conn helpers, rather than vendoring Xray internals.
// See SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT.
//
// Wire protocol (mirrors Xray-core transport/internet/splithttp):
//
//	A random per-dial session id is generated. Requests target
//	"<path>/<sessionId>" (and, for upload packets, "<path>/<sessionId>/<seq>").
//	Every request carries padding of a random length in the configured
//	x_padding_bytes range (by default x_padding=XXX… inside the Referer
//	header) to blur the on-wire size signature.
//
//	stream-one : a single POST whose request body carries client->server
//	             bytes and whose response body carries server->client bytes
//	             (one fully bidirectional HTTP stream). Closest to
//	             httpupgrade; "auto" picks it with REALITY.
//	stream-up  : a single streamed POST for the upload direction plus a
//	             separate GET whose response body is the download direction.
//	packet-up  : a GET download stream plus sequenced POST upload packets,
//	             each "<path>/<sessionId>/<seq>" carrying a batch of writes;
//	             "auto" picks it without REALITY.
package v2rayxhttp

import (
	"context"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"golang.org/x/net/http2"
)

const (
	modeAuto      = "auto"
	modePacketUp  = "packet-up"
	modeStreamUp  = "stream-up"
	modeStreamOne = "stream-one"
)

var _ adapter.V2RayClientTransport = (*Client)(nil)

type Client struct {
	ctx        context.Context
	serverAddr M.Socksaddr
	// xmux owns the pool of HTTP connections; every dial takes one from it and
	// releases it when the conn closes (SPECS/TASKS/059).
	xmux         *xmuxManager
	scheme       string
	host         string
	path         string
	query        string // configured path after the first "?", sent verbatim (lx: SPEC 119)
	mode         string
	headers      http.Header
	paddingRange intRange
	// meta holds the normalized placement/key/method selection (session, seq,
	// uplink-data, X-Padding obfs). Computed once in NewClient.
	meta metaConfig
	// realityEnabled records whether the TLS config is a Reality client config.
	// It drives mode=auto resolution (Reality → stream-one, like Xray).
	realityEnabled bool
	// httpVersion is the HTTP version the pool speaks (lx: SPEC 104). On HTTP/1.1
	// long requests go out with "Connection: close".
	httpVersion httpVersion
	// noGRPCHeader suppresses the default "Content-Type: application/grpc" on
	// streamed-body requests (stream-one, stream-up). See option.NoGRPCHeader.
	noGRPCHeader bool
	// serverName is the TLS server name, the subject of the REUSED `tls` stage a
	// connection test records for a pooled transport (lx: SPEC 139).
	serverName string
}

// NewClient builds an XHTTP client transport. The tlsConfig (possibly Reality)
// selects the HTTP version (lx: SPEC 104): HTTP/2 over the TLS dialer by
// default, HTTP/1.1 for tls.alpn ["http/1.1"] and for a cleartext server,
// HTTP/3 over QUIC for tls.alpn ["h3"].
func NewClient(ctx context.Context, dialer N.Dialer, serverAddr M.Socksaddr, options option.V2RayXHTTPOptions, tlsConfig tls.Config) (adapter.V2RayClientTransport, error) {
	mode := options.Mode
	if mode == "" {
		mode = modeAuto
	}
	switch mode {
	case modeAuto, modePacketUp, modeStreamUp, modeStreamOne:
	default:
		return nil, E.New("v2ray-xhttp: unknown mode: ", mode)
	}

	paddingRange, err := parseRangeOr(options.XPaddingBytes, "x_padding_bytes", intRange{100, 1000})
	if err != nil {
		return nil, err
	}

	var logger log.ContextLogger
	if logFactory := service.FromContext[log.Factory](ctx); logFactory != nil {
		logger = logFactory.NewLogger("xhttp")
	}
	// Messages go out under the "xhttp" logger tag: "xhttp: <message>".
	warn := func(message string) {
		if logger != nil {
			logger.Warn(message)
		}
	}

	meta, err := normalizeMeta(metaOptions{
		SessionPlacement:     options.SessionPlacement,
		SessionKey:           options.SessionKey,
		SeqPlacement:         options.SeqPlacement,
		SeqKey:               options.SeqKey,
		SessionTable:         options.SessionTable,
		SessionLength:        options.SessionLength,
		UplinkDataPlacement:  options.UplinkDataPlacement,
		UplinkDataKey:        options.UplinkDataKey,
		UplinkChunkSize:      options.UplinkChunkSize,
		UplinkHTTPMethod:     options.UplinkHTTPMethod,
		XPaddingObfsMode:     options.XPaddingObfsMode,
		XPaddingKey:          options.XPaddingKey,
		XPaddingHeader:       options.XPaddingHeader,
		XPaddingPlacement:    options.XPaddingPlacement,
		XPaddingMethod:       options.XPaddingMethod,
		ScMaxEachPostBytes:   options.ScMaxEachPostBytes,
		ScMinPostsIntervalMs: options.ScMinPostsIntervalMs,
		Warn:                 warn,
	}, mode)
	if err != nil {
		return nil, err
	}

	xmuxConfig, err := normalizeXmux(options.Xmux)
	if err != nil {
		return nil, err
	}

	// lx: SPEC 220 — too large values are reduced here, before anything uses them.
	var limits valueLimits
	limits.apply("x_padding_bytes", &paddingRange, maxPaddingBytes)
	limits.meta(&meta)
	limits.xmux(&xmuxConfig, options.Xmux)
	if message := limits.warning(adapter.OutboundTagFromContext(ctx)); message != "" {
		warn(message)
	}

	// lx: SPEC 104 — the HTTP version follows tls.alpn, REALITY and the presence
	// of TLS, by Xray's decideHTTPVersion. newConn builds one pooled HTTP
	// connection; XMUX holds several of these and decides which one carries a
	// given stream (SPECS/TASKS/059).
	realityEnabled := tlsConfigIsReality(tlsConfig)
	version := decideHTTPVersion(tlsConfig, realityEnabled)
	var (
		scheme  string
		newConn func() xmuxConn
	)
	switch version {
	case httpVersion3:
		scheme = "https"
		// lx: SPEC 060 — lx.sniff_guard for the node this transport serves.
		sniffGuard := lxsniffguard.FromContext(ctx).Node(adapter.OutboundTagFromContext(ctx))
		newConn, err = newHTTP3Transport(dialer, serverAddr, tlsConfig, xmuxConfig.keepAlivePeriod, warn, sniffGuard, logger)
		if err != nil {
			return nil, err
		}
	case httpVersion11:
		// Without TLS too: Xray speaks HTTP/1.1 to a cleartext server, and reverse
		// proxies on a cleartext port usually accept nothing else.
		var tlsDialer tls.Dialer
		if tlsConfig == nil {
			scheme = "http"
		} else {
			scheme = "https"
			tlsDialer = newSniffGuardTLSDialer(ctx, tls.NewDialer(dialer, tlsConfig)) // lx: SPEC 060
		}
		newConn = func() xmuxConn {
			return &http1XmuxConn{transport: newHTTP1Transport(dialer, tlsDialer)}
		}
	default:
		scheme = "https"
		if realityEnabled && realityALPNNeedsH2(tlsConfig.NextProtos()) {
			warn(`REALITY uses HTTP/2, tls.alpn replaced with ["h2"]`)
			tlsConfig.SetNextProtos([]string{http2.NextProtoTLS})
		}
		if len(tlsConfig.NextProtos()) == 0 {
			tlsConfig.SetNextProtos([]string{http2.NextProtoTLS})
		}
		tlsDialer := newSniffGuardTLSDialer(ctx, tls.NewDialer(dialer, tlsConfig)) // lx: SPEC 060
		newConn = func() xmuxConn {
			return &http2XmuxConn{transport: newHTTP2Transport(tlsDialer, xmuxConfig.keepAlivePeriod)}
		}
	}
	if logger != nil {
		logger.Debug("HTTP version ", version)
	}

	var serverName string // lx: SPEC 139
	if tlsConfig != nil {
		serverName = tlsConfig.ServerName()
	}
	headers, headersHost := configuredHeaders(options.Headers)
	var host string
	if options.Host != "" {
		host = options.Host
	} else if headersHost != "" {
		host = headersHost
	} else if tlsConfig != nil && tlsConfig.ServerName() != "" {
		host = tlsConfig.ServerName()
	} else {
		host = serverAddr.String()
	}

	// Keep the configured path verbatim (only guarantee a leading slash). A
	// trailing slash is load-bearing: reverse proxies (e.g. nginx `location
	// /upload/ {}`) 301-redirect a bare "/upload" to "/upload/", and our download
	// RoundTrip does not follow redirects, so the 301 surfaces as a dial error.
	// The slash Xray adds to a path without one is applyMeta's business
	// (normalizedBasePath, lx: SPEC 043, 142).
	// Like Xray (GetNormalizedPath/GetNormalizedQuery), everything after the
	// first "?" is the request query, not part of the path: relays such as
	// Cloudflare Workers read their parameters from it (lx: SPEC 119, issue #36).
	path, query, _ := strings.Cut(options.Path, "?")
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}

	applyDefaultHeaders(headers) // lx: SPEC 142 — Xray's TryDefaultHeadersWith(header, "fetch")

	xmux := newXmuxManager(xmuxConfig, newConn)
	// The pool's transitions (a connection opened, a connection retired and why)
	// are what is worth observing about XMUX — the pool size itself follows from
	// the config. Debug level, so it costs nothing unless someone is looking.
	// See SPECS/TASKS/059 §8.2.
	if logger != nil {
		xmux.onEvent = func(format string, args ...any) {
			logger.Debug(fmt.Sprintf(format, args...))
		}
	}

	return &Client{
		ctx:            ctx,
		serverAddr:     serverAddr,
		xmux:           xmux,
		scheme:         scheme,
		host:           host,
		path:           path,
		query:          query,
		mode:           mode,
		headers:        headers,
		paddingRange:   paddingRange,
		meta:           meta,
		realityEnabled: realityEnabled,
		httpVersion:    version,
		noGRPCHeader:   options.NoGRPCHeader,
		serverName:     serverName,
	}, nil
}

func (c *Client) DialContext(ctx context.Context) (net.Conn, error) {
	sessionID := c.newSessionID()
	trace := c.traceDial(ctx) // lx: SPEC 139 — the `transport` stage; nil without a test
	// One pooled connection carries this whole dial: both halves of a split mode
	// and every upload POST of packet-up. It is released once, when the conn
	// closes — see releaseOnce in conn.go. getContext may wait out the breaker's
	// backoff window before opening a transport (lx: SPEC 076).
	// lx: SPEC 139 — in a connection test: fresh=true takes a transport outside
	// the pool, a reused pooled transport gets a REUSED stage. Without a test it
	// is c.xmux.getContext(ctx).
	xmuxClient, err := trace.acquire(ctx, c)
	if err != nil {
		trace.end(err)
		return nil, err
	}
	// lx: SPEC 077 — one release handle for the whole dial. The conn's Close and
	// fail share it with this error path, so a raise that fails INSIDE the dial
	// (fail already released the slot before the error surfaced here) cannot
	// release twice and drive openUsage negative.
	release := newXmuxRelease(xmuxClient)
	conn, err := c.dialMode(ctx, sessionID, xmuxClient, release, trace)
	if err != nil {
		release.release()
		trace.end(err)
		return nil, err
	}
	trace.end(nil)
	return conn, nil
}

func (c *Client) dialMode(ctx context.Context, sessionID string, xmuxClient *xmuxClient, release *xmuxRelease, trace *xhttpTrace) (net.Conn, error) {
	switch c.mode {
	case modeAuto:
		// Match Xray's auto resolution (transport/internet/splithttp/dialer.go):
		// Reality → stream-one; otherwise → packet-up (the most broadly compatible
		// mode, live-validated against Xray 3x-ui). Xray also picks stream-up when
		// downloadSettings is present, but we don't support asymmetric transport.
		if c.realityEnabled {
			return c.dialStreamOne(ctx, xmuxClient, release, trace)
		}
		return c.dialPacketUp(ctx, sessionID, xmuxClient, release, trace)
	case modePacketUp:
		return c.dialPacketUp(ctx, sessionID, xmuxClient, release, trace)
	case modeStreamUp:
		return c.dialStreamUp(ctx, sessionID, xmuxClient, release, trace)
	case modeStreamOne:
		return c.dialStreamOne(ctx, xmuxClient, release, trace)
	default:
		return nil, E.New("v2ray-xhttp: unknown mode: ", c.mode)
	}
}

func (c *Client) Close() error {
	c.xmux.Close()
	return nil
}

// baseURL builds a fresh request URL targeting the base path. The placement
// engine (applyMeta) appends session/seq path segments and query params as
// configured; applyXPadding attaches the padding. The configured query is set
// verbatim, and query placements add to it.
//
// lx: SPEC 142 — the path is literal, as Xray assigns GetNormalizedPath to
// requestURL.Path: "/a%2Fb/" is the prefix the server was configured with, not
// an escape of "/a/b/", and "/100%/" is a path, not a parse error.
func (c *Client) baseURL() *url.URL {
	return &url.URL{
		Scheme:   c.scheme,
		Host:     c.serverAddr.String(),
		Path:     c.path,
		RawQuery: c.query,
	}
}

// newRequest constructs an XHTTP request: it builds the base URL, attaches
// X-Padding, then lets the placement engine position the sessionID and (packet-up)
// seqStr. An empty sessionID emits no session metadata (stream-one targets the
// bare path with no sessionId, which is how the server routes the bidirectional
// branch). An empty seqStr emits no seq (stream modes).
func (c *Client) newRequest(ctx context.Context, method, sessionID, seqStr string, body interface{ Read([]byte) (int, error) }) *http.Request {
	u := c.baseURL()
	// lx: SPEC 213 — the padding goes first, as in Xray (FillStreamRequest,
	// FillPacketRequest): the URL it puts in a header is the base one, without the
	// session id and the seq.
	basePath := normalizedBasePath(u.Path, &c.meta)
	u.Path = basePath
	request := &http.Request{
		Method: method,
		URL:    u,
		Header: c.headers.Clone(),
		Host:   c.host,
	}
	if request.Header == nil {
		request.Header = make(http.Header)
	}
	c.applyXPadding(request)
	c.applyMeta(request, basePath, sessionID, seqStr)
	if body != nil {
		request.Body = readCloser{body}
	}
	// lx: SPEC 104 — on HTTP/1.1 the long requests (download GET, streamed
	// bodies; no seq) take their own connection, like Xray's DisableKeepAlives
	// client; packet-up upload POSTs (with a seq) stay on keep-alive.
	if c.httpVersion == httpVersion11 && seqStr == "" {
		request.Close = true
	}
	return request.WithContext(ctx)
}

// newSessionID returns a random session id for one dial. With session_table and
// session_length configured it draws length.rand() characters from the alphabet,
// mirroring Xray's GenerateSessionID; otherwise it falls back to the dashed-UUID
// form. The server treats the id as an opaque grouping key and never needs to know
// which form was used, so this is a client-only obfuscation knob.
func (c *Client) newSessionID() string {
	if c.meta.sessionTable == "" {
		return newUUIDSessionID()
	}
	table := c.meta.sessionTable
	id := make([]byte, c.meta.sessionLength.rand())
	for i := range id {
		id[i] = table[randIntn(len(table))]
	}
	return string(id)
}

// newUUIDSessionID returns a random session id formatted as a dashed UUID string
// (8-4-4-4-12), matching Xray's sessionId = uuid.New().String() (verified against
// XTLS/Xray-core transport/internet/splithttp dialer.go). This is the default and
// the form an unconfigured Xray peer also produces.
func newUUIDSessionID() string {
	var b [16]byte
	for i := range b {
		b[i] = byte(rand.Intn(256))
	}
	const hexdigits = "0123456789abcdef"
	var h [32]byte
	for i, v := range b {
		h[i*2] = hexdigits[v>>4]
		h[i*2+1] = hexdigits[v&0x0f]
	}
	return string(h[0:8]) + "-" + string(h[8:12]) + "-" + string(h[12:16]) + "-" + string(h[16:20]) + "-" + string(h[20:32])
}

// readCloser adapts a plain reader to io.ReadCloser for use as a request body
// without pulling in an extra import.
type readCloser struct {
	r interface{ Read([]byte) (int, error) }
}

func (r readCloser) Read(p []byte) (int, error) { return r.r.Read(p) }
func (r readCloser) Close() error               { return nil }

// drainAndClose fully discards then closes an HTTP response body. It returns the
// error that ended the body, nil for a clean end.
func drainAndClose(body interface {
	Read([]byte) (int, error)
	Close() error
},
) error {
	buffer := buf.Get(buf.BufferSize)
	defer buf.Put(buffer)
	defer body.Close()
	for {
		if _, err := body.Read(buffer); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}
