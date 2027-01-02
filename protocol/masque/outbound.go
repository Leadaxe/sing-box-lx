// Package masque implements the MASQUE (CONNECT-IP / RFC 9484) adapter.Outbound
// — the outbound-registry layer over transport/masque, primarily targeting
// Cloudflare WARP. It builds a userspace gVisor stack per tunnel and pumps IP
// packets between it and the CONNECT-IP tunnel (h3 or h2). See SPEC 021.
//
// Not to be confused with transport/wireguard/masque_awg.go (SPEC 009 AmneziaWG
// "masquerade" obfuscation) — unrelated despite the name.
package masque

import (
	"context"
	"crypto/ecdsa"
	stdtls "crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/lxdatagram"
	"github.com/sagernet/sing-box/common/lxmss"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing-box/transport/wireguard"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/bufio/deadline"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

func RegisterOutbound(registry *outbound.Registry) {
	outbound.Register[option.MASQUEOutboundOptions](registry, C.TypeMASQUE, NewOutbound)
}

const defaultMTU uint32 = 1280

// maxH2MTU caps the userspace MTU on the h2 transport: one IP packet becomes one
// HTTP/2 DATA frame, which must fit the default SETTINGS_MAX_FRAME_SIZE (16384)
// minus the capsule type+length varint header.
const maxH2MTU = 16000

// lx: SPEC 074 — how long `vhttp: auto` waits for the h3 (QUIC) handshake before
// falling back to h2. Chosen from field data: a working WARP h3 handshake lands
// in 250-700 ms even through two proxy hops, while a filtered path produces no
// reply at all — so a few seconds separates "slow" from "never" without making a
// genuinely slow-but-working path lose h3.
const autoH3Timeout = 3 * time.Second

// lx: SPEC 121 — how long `auto` keeps preferring h2 after it won. The memory
// exists so that a filtered path does not pay the 3 s h3 probe on every
// tunnel; a window makes it a preference, not a verdict: networks change, and
// the bring-up after the window tries h3 first again. The window climbs a
// ladder: the first h2 win is remembered for 1 s (in practice "retry h3 on
// the next bring-up" — seen in the field as intermittent PROTOCOL_VIOLATION
// from WARP that succeeds on the next attempt, where a permanent memory
// silently parked the node on TCP until h2 itself failed, SPEC 108), every
// further h2 win takes the next rung, the top rung (10 min) repeats, and an
// h3 success drops back to the first. Few rungs on purpose: with a silent h3
// each rung below the tunnel's rebuild period costs one 3 s probe.
var autoH2MemoryLadder = []time.Duration{
	time.Second,
	10 * time.Second,
	30 * time.Second,
	5 * time.Minute,
	10 * time.Minute,
}

type Outbound struct {
	outbound.Adapter
	ctx         context.Context
	logger      logger.ContextLogger
	dialer      N.Dialer
	dnsRouter   adapter.DNSRouter
	profile     masque.Profile
	idleTimeout time.Duration
	sniffGuard  *lxsniffguard.Node // lx: SPEC 060 — nil when lx.sniff_guard does not cover this node

	server    M.Socksaddr
	uri       string
	network   string // "h3" | "h2"
	mtu       uint32
	prefixes  []netip.Prefix
	tlsConfig *stdtls.Config
	// h2TLSClient is the shared-layer TLS client used by the h2 transport; nil on
	// h3, which hands tlsConfig to quic-go directly. lx: SPEC 021 Ф4.
	h2TLSClient tls.Config
	quicConfig  *quic.Config

	// Tunnel lifecycle. The current live tunnel is a *session; it is nil
	// whenever no tunnel is up (before the first dial, after an idle-suspend, or
	// after the tunnel died). A fresh session is built lazily on the next dial.
	// (lx: SPEC 021 B1/C1/C2 — stateless idle, self-healing reconnect, no
	// leaked half-open tunnel.)
	//
	// runMu serializes tunnel establishment: one connect per gap. It is held
	// across the network dial, so nothing that has to return promptly may take
	// it — Close in particular (lx: SPEC 146, field dump 2026-11-01: Box.Close
	// stood behind a dial that quic-go never finished).
	//
	// stateMu guards sess, closed and connectCancel. It is never held across
	// I/O, so Close and teardown always get it within microseconds.
	runMu         sync.Mutex
	stateMu       sync.Mutex
	sess          *session
	closed        bool
	connectCancel context.CancelFunc // cancels the connect in flight, if any

	// lx:begin masque-auto
	// SPEC 074 — `vhttp: auto`. autoMode means "try h3, fall back to h2"; the
	// h2 leg's TLS config differs only by ALPN, so it is prepared up front.
	// autoNetwork remembers which leg last worked, so only the first tunnel of a
	// process pays the h3 timeout: subsequent dials go straight to the winner.
	// Atomic because openSession runs under runMu but the value is also read by
	// Network()/logging outside it.
	autoMode    bool
	autoH3Delay time.Duration
	// autoH2Ladder bounds a remembered h2 (lx: SPEC 121): each h2 win takes
	// the next rung, the last rung repeats, an h3 win drops back to the first.
	// autoH2Rung is the index the NEXT h2 win gets. nil ladder = no window
	// (tests built without the wiring remember h2 until Close, as before 121).
	autoH2Ladder []time.Duration
	autoH2Rung   atomic.Int64
	autoNetwork  atomic.Pointer[autoMemory]
	// legsForTest substitutes the two dial legs in unit tests; nil in production.
	legsForTest *connectLegs
	// lx:end masque-auto
}

// autoMemory is the remembered leg of `auto` and, for h2, when the memory
// expires (zero = never). lx: SPEC 121.
type autoMemory struct {
	network string
	window  time.Duration
	expires time.Time
}

// session is one established MASQUE tunnel with its userspace stack and pumps.
type session struct {
	device wireguard.Device
	closer io.Closer
	ipConn masque.IpConn
	ctx    context.Context
	cancel context.CancelFunc
	// activity holds the UnixNano of the last packet in either direction, used
	// by the idle watcher. Atomic so pumps update it lock-free.
	activity atomic.Int64
	teardown sync.Once
	opened   time.Time // lx: SPEC 139 — the age of a reused tunnel
	// The writers of the two pumps into the stack: inbound packets and the ICMP
	// replies to outbound ones. Made before the pumps start: closing the device
	// clears the dispatcher they need. nil when the device is not the stack.
	inbound *wireguard.CoalescingWriter
	replies *wireguard.CoalescingWriter
	path    *pathWidth // lx: SPEC 197 — nil when the MSS of our SYNs is left alone
}

func (s *session) markActivity(now int64) { s.activity.Store(now) }

// lx:begin masque-auto
// resolveVHTTP maps the config field onto the effective (network, autoMode)
// pair.
//
// SPEC 074 — the default is `auto`, not `h3`: a fixed h3 behind a TCP-only hop
// (HTTP CONNECT detour, a VLESS/Trojan link in a chain) is a silent black hole
// — the QUIC handshake has no error to fail on, so every dial just hangs to
// its deadline. `auto` degrades to the same h3 on a healthy path (one 3 s
// probe per process) and self-rescues on a filtered one. Field case: chain
// [WG, VLESS-tcp, MASQUE] hanging stably on the old h3 default (2026-08-24).
//
// `auto` races nothing: it tries h3 first and falls back to h2 when the QUIC
// handshake does not complete in time. The h2 leg is unavailable on the
// standard profile, so `auto` there is just h3 — with a warning only when the
// user asked for the fallback explicitly; the default landing on a standard
// profile is not the user's mistake to be warned about.
func resolveVHTTP(vhttp, profile string, logger interface{ Warn(args ...any) }) (network string, autoMode bool, err error) {
	network = vhttp
	explicit := network != ""
	if network == "" {
		network = "auto"
	}
	if network != "h3" && network != "h2" && network != "auto" {
		return "", false, E.New("masque: invalid vhttp: ", network, " (expected h3, h2 or auto)")
	}
	autoMode = network == "auto"
	if autoMode && profile == "standard" {
		if explicit {
			logger.Warn("masque: `vhttp: auto` has no h2 fallback on the standard profile — using h3 only")
		}
		autoMode = false
		network = "h3"
	}
	if autoMode {
		network = "h3"
	}
	if network == "h2" && profile == "standard" {
		return "", false, E.New("masque: vhttp h2 is not implemented for the standard profile")
	}
	return network, autoMode, nil
}

// lx:end masque-auto

func NewOutbound(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.MASQUEOutboundOptions) (adapter.Outbound, error) {
	profile, err := masque.ParseProfile(options.Profile)
	if err != nil {
		return nil, err
	}

	// lx: SPEC 062 — fold the deprecated flat fields onto `vhttp` and `tls`
	// before anything reads them, so the rest of this function sees one shape.
	if err = resolveLegacyOptions(ctx, &options); err != nil {
		return nil, err
	}

	// lx: SPEC 091 — the `uri` check runs BEFORE resolveVHTTP. It used to run
	// after, so a `standard` profile missing `uri` was reported as
	// "vhttp h2 is not implemented for the standard profile" whenever `vhttp`
	// was h2 — a true statement about the wrong field, which sent the user to
	// fix `vhttp` only to hit the real cause afterwards. Legacy folding stays
	// above it, because a deprecated flat field can be what fills `uri`.
	uri := options.URI
	if uri == "" {
		uri = profile.DefaultURI
	}
	if uri == "" {
		return nil, E.New("masque: uri is required for the standard profile" +
			" — set it to the server's CONNECT-IP request URI," +
			" e.g. https://<host>/.well-known/masque/ip/*/*/")
	}

	// lx: SPEC 217 — masque identifies the server by `profile` and its key material.
	if options.TLS != nil && len(options.TLS.CertificateSHA256) > 0 {
		return nil, E.New("masque: `tls.certificate_sha256` is not supported")
	}

	network, autoMode, err := resolveVHTTP(options.VHTTP, options.Profile, logger)
	if err != nil {
		return nil, err
	}
	if autoMode {
		// lx: SPEC 074 — in `auto` the h2 leg does carry TLS records over TCP, so
		// fragmentation is not universally ignored; report against "auto".
		warnUnsupportedTLSOptions(ctx, logger, "auto", options.TLS)
	} else {
		warnUnsupportedTLSOptions(ctx, logger, network, options.TLS)
	}

	prefixes, err := parsePrefixes(options.IP, options.IPv6)
	if err != nil {
		return nil, err
	}

	var privKey *ecdsa.PrivateKey
	var pubKey *ecdsa.PublicKey
	if profile.PinPublicKey {
		if options.PrivateKey == "" || options.PublicKey == "" {
			return nil, E.New("masque: private_key and public_key are required for the cloudflare profile")
		}
	}
	if options.PrivateKey != "" {
		privKey, err = parseECPrivateKey(options.PrivateKey)
		if err != nil {
			return nil, E.Cause(err, "parse private_key")
		}
	}
	if options.PublicKey != "" {
		pubKey, err = parseECPublicKey(options.PublicKey)
		if err != nil {
			return nil, E.Cause(err, "parse public_key")
		}
	}

	// lx: SPEC 062 — `tls.disable_sni` sends no SNI at all, which an empty
	// `server_name` cannot express (it falls back to the profile default). Some
	// endpoints only present their real certificate to a ClientHello without
	// one, so this needs to stay reachable.
	sni := options.TLS.ServerName
	if options.TLS.DisableSNI {
		sni = ""
	} else {
		if sni == "" {
			sni = profile.DefaultSNI
		}
		if sni == "" {
			sni = options.Server
		}
	}

	tlsConfig, err := masque.PrepareTLSConfig(profile, privKey, pubKey, sni, options.TLS.Insecure)
	if err != nil {
		return nil, err
	}
	applyServerRootsLx(ctx, logger, tlsConfig, profile.PinPublicKey, options.TLS) // lx: SPEC 230 — `certificate`, `certificate_path`
	if options.TLS.DisableSNI && !profile.PinPublicKey && !options.TLS.Insecure {
		// lx: SPEC 230 — the name to check, which the ClientHello does not carry.
		serverName := options.TLS.ServerName
		if serverName == "" {
			serverName = options.Server
		}
		verifyWithoutSNILx(tlsConfig, serverName)
	}
	if network == "h2" {
		// PrepareTLSConfig defaults ALPN to h3; the h2 path needs h2.
		tlsConfig.NextProtos = []string{"h2"}
	}
	// lx: SPEC 074 — `auto` may switch to h2 at runtime, so the h2 TLS config is
	// built alongside the h3 one. ALPN differs per leg, hence the separate copy.
	var h2TLSConfig *stdtls.Config
	if autoMode {
		h2TLSConfig = tlsConfig.Clone()
		h2TLSConfig.NextProtos = []string{"h2"}
	}

	// lx: SPEC 021 Ф4 — the h2 path runs its TLS through the shared common/tls
	// client instead of a bare crypto/tls.Client, so masque stops being the one
	// outbound that misses everything that layer provides (ClientHello
	// fragmentation above all — see SPEC 021 §TLS-слой).
	//
	// The pinning stays masque-specific: cloudflare authenticates the endpoint by
	// its ECDSA public key, not by a chain, and common/tls has no notion of that.
	// It is layered on top via VerifyConnection on the returned STDConfig, so the
	// shared layer needs no masque-shaped hole in it.
	//
	// h3 is deliberately untouched: quic.DialEarly wants a *crypto/tls.Config and
	// QUIC does not carry TLS over TCP at all, so neither the wrapper nor the
	// fragmentation applies there.
	var h2TLSClient tls.Config
	if network == "h2" {
		h2TLSClient, err = buildH2TLSClient(ctx, logger, options, sni, tlsConfig)
		if err != nil {
			return nil, err
		}
	}
	// lx: SPEC 074 — same for `auto`: prepare the h2 client up front so the
	// fallback costs one dial, not a rebuild of the outbound.
	if autoMode {
		h2TLSClient, err = buildH2TLSClient(ctx, logger, options, sni, h2TLSConfig)
		if err != nil {
			return nil, err
		}
	}

	mtu := options.MTU
	if mtu == 0 {
		mtu = defaultMTU
	}
	// On h2, each IP packet becomes one HTTP/2 DATA frame; a packet larger than
	// the default max frame size (16384) would be silently rejected (GOAWAY).
	// lx: SPEC 021 A5.
	if (network == "h2" || autoMode) && mtu > maxH2MTU {
		// lx: SPEC 074 — `auto` may end up on h2, so the h2 ceiling applies to it
		// as well; rejecting at start beats a fallback that cannot work.
		return nil, E.New("masque: mtu ", mtu, " too large for h2 (max ", maxH2MTU, ")")
	}

	// lx: SPEC 028 — QUIC parity with hysteria2/tuic: leave the outer UDP
	// socket free to fragment instead of forcing DF. Matters when this outbound
	// is itself the bottom leg of a nested-tunnel chain (WG/AWG over MASQUE) or
	// when the physical path MTU is below the QUIC packet size ceiling (1452).
	// `udp_fragment: false` restores DF.
	options.UDPFragmentDefault = true
	outboundDialer, err := dialer.New(ctx, options.DialerOptions, options.ServerIsDomain())
	if err != nil {
		return nil, err
	}

	// Idle-suspend window: after this long with no traffic the tunnel + stack +
	// pumps are torn down and rebuilt on the next dial. Off by default: the
	// owner's call — the wake-up costs a full QUIC handshake + CONNECT-IP + a
	// fresh gVisor stack on the first request after any quiet spell, which on
	// routers and desktops is a worse trade than ~6 MB RSS and one keepalive
	// packet per 30s. The node's own idle_timeout wins, then the global
	// lx.masque.idle_timeout from the box context. lx: SPEC 021 B1, SPEC 098.
	idleTimeout := idleWindow(options.IdleTimeout,
		service.PtrFromContext[option.LXResolved](ctx).MASQUEOrZero().IdleTimeout)

	// QUIC keepalive: keeps the tunnel alive through the server's idle-timeout
	// (and the provider's UDP NAT mapping) while it is up. With suspend off by
	// default this is what holds the tunnel; keep it configurable, default 30s.
	keepAlive := 30 * time.Second
	if options.KeepAlivePeriod > 0 {
		keepAlive = time.Duration(options.KeepAlivePeriod)
	} else if options.KeepAlivePeriod < 0 {
		keepAlive = 0
	}
	// lx: SPEC 120 §2.6 — derived from the tunnel MTU (see
	// outer_packet_size_lx.go), not the usque constant 1242 that left a ~6 RTT
	// window after tunnel-up in which full-size inner packets were dropped.
	quicConfig := &quic.Config{
		EnableDatagrams:   true,
		InitialPacketSize: outerInitialPacketSize(mtu),
		KeepAlivePeriod:   keepAlive,
	}

	networkList := options.NetworkList.Build()

	return &Outbound{
		Adapter:      outbound.NewAdapterWithDialerOptions(C.TypeMASQUE, tag, networkList, options.DialerOptions),
		ctx:          ctx,
		logger:       logger,
		dialer:       dialer.NewSessionDialerLx(outboundDialer), // lx: SPEC 152 — session underlay is internal to the tunnel
		dnsRouter:    service.FromContext[adapter.DNSRouter](ctx),
		profile:      profile,
		idleTimeout:  idleTimeout,
		sniffGuard:   lxsniffguard.FromContext(ctx).Node(tag),
		server:       options.ServerOptions.Build(),
		uri:          uri,
		network:      network,
		autoMode:     autoMode,
		autoH3Delay:  autoH3Timeout,
		autoH2Ladder: autoH2MemoryLadder, // lx: SPEC 121
		mtu:          mtu,
		prefixes:     prefixes,
		tlsConfig:    tlsConfig,
		h2TLSClient:  h2TLSClient,
		quicConfig:   quicConfig,
	}, nil
}

// buildH2TLSClient wires the h2 TLS handshake through the shared common/tls
// client, carrying over everything PrepareTLSConfig decided (ALPN, SNI, the
// client certificate, and the pinning verifier) and adding what only the shared
// layer can give — ClientHello fragmentation.
//
// masque has no `tls` block in its config: its TLS is derived from `profile`
// plus the key material, so the OutboundTLSOptions handed to the shared layer is
// synthesised here rather than taken from the user.
//
// lx: SPEC 021 Ф4.
func buildH2TLSClient(
	ctx context.Context,
	logger log.ContextLogger,
	options option.MASQUEOutboundOptions,
	serverName string,
	prepared *stdtls.Config,
) (tls.Config, error) {
	// Start from what the user configured (SPEC 062: `tls` is theirs now), then
	// impose the parts masque decides itself.
	tlsOptions := common.PtrValueOrDefault(options.TLS)
	// What warnUnsupportedTLSOptions reports as ignored must not reach the
	// shared layer: `utls`, `reality` and a system `engine` select a client
	// without a standard config there, `ech` and kTLS are applied or rejected
	// by it.
	tlsOptions.Engine = ""
	tlsOptions.UTLS = nil
	tlsOptions.Reality = nil
	tlsOptions.ECH = nil
	tlsOptions.KernelTx = false
	tlsOptions.KernelRx = false
	tlsOptions.Enabled = true
	tlsOptions.ServerName = serverName
	// ALPN follows the transport, never the config — warnUnsupportedTLSOptions
	// already told the user their value is ignored.
	tlsOptions.ALPN = prepared.NextProtos
	// Chain verification is never what authenticates a WARP endpoint: the SNI
	// deliberately does not match it. Pinning (or an explicit opt-out) is
	// re-attached below, on the concrete *tls.Config.
	tlsOptions.Insecure = true
	client, err := tls.NewClientWithOptions(tls.ClientOptions{
		Context:       ctx,
		Logger:        logger,
		ServerAddress: serverName,
		Options:       tlsOptions,
		// An empty server_name is legitimate here: some endpoints only present
		// their real certificate when the ClientHello carries no SNI at all.
		AllowEmptyServerName: true,
	})
	if err != nil {
		return nil, err
	}
	stdConfig, err := client.STDConfig()
	if err != nil {
		return nil, E.Cause(err, "masque: h2 requires a standard TLS engine")
	}
	// Re-attach the masque-specific parts. PrepareTLSConfig already resolved
	// whether pinning applies (profile) and whether it was waived
	// (skip_cert_verify); mirroring its result keeps a single source of truth.
	stdConfig.Certificates = prepared.Certificates
	stdConfig.InsecureSkipVerify = prepared.InsecureSkipVerify
	stdConfig.VerifyConnection = prepared.VerifyConnection
	stdConfig.ServerName = prepared.ServerName
	return client, nil
}

// ensureSession returns a live tunnel session, building one lazily if none is
// up (first dial, or after an idle-suspend / tunnel death). Safe under
// concurrent dials — runMu serializes establishment, so only one tunnel is
// ever built per gap.
func (o *Outbound) ensureSession(ctx context.Context) (*session, error) {
	o.runMu.Lock()
	defer o.runMu.Unlock()
	o.stateMu.Lock()
	if o.closed {
		o.stateMu.Unlock()
		return nil, errOutboundClosed
	}
	if s := o.sess; s != nil {
		// The caller is about to use the session: the idle watcher, which
		// decides under stateMu, must not take it away before the first packet.
		s.markActivity(time.Now().UnixNano())
		o.stateMu.Unlock()
		o.traceTunnelReusedLx(ctx, s) // lx: SPEC 139 — REUSED `auth` with the tunnel's age
		return s, nil
	}
	if err := ctx.Err(); err != nil {
		// The caller's time ran out in the queue for runMu.
		o.stateMu.Unlock()
		return nil, err
	}
	// lx: SPEC 146 — the connect runs under a context Close can cancel, so a
	// closing outbound does not wait for a dial parked in a detour or a
	// handshake; the caller gets a cancellation error instead of a tunnel.
	connectCtx, connectCancel := context.WithCancel(ctx)
	o.connectCancel = connectCancel
	o.stateMu.Unlock()
	defer func() {
		o.stateMu.Lock()
		o.connectCancel = nil
		o.stateMu.Unlock()
		connectCancel()
	}()

	// Transport-phase logging: the dial failure mode (UDP left the device vs. no
	// reply came back) is otherwise invisible without a goroutine dump. lx: SPEC 021.
	network := o.effectiveNetwork()
	o.logger.DebugContext(ctx, "masque: establishing ", network, " tunnel to ", o.server, " (sni=", o.tlsConfig.ServerName, ")")
	closer, ipConn, network, err := o.connect(connectCtx, network)
	if err != nil {
		o.logger.WarnContext(ctx, "masque: ", network, " tunnel to ", o.server, " failed: ", err)
		return nil, err
	}
	o.logger.InfoContext(ctx, "masque: ", network, " tunnel established to ", o.server)

	// The stack comes after the tunnel: a dial that fails (a dead server, the
	// probes of a group) must not build and drop one each time.
	device, err := o.startDevice()
	if err != nil {
		_ = ipConn.Close()
		_ = closer.Close()
		return nil, err
	}

	sessCtx, cancel := context.WithCancel(o.ctx)
	s := &session{
		device: device,
		closer: closer,
		ipConn: ipConn,
		ctx:    sessCtx,
		cancel: cancel,
		opened: time.Now(), // lx: SPEC 139
		path:   tunnelPath(closer),

		inbound: wireguard.NewCoalescingWriter(device),
		replies: wireguard.NewCoalescingWriter(device),
	}
	s.markActivity(time.Now().UnixNano())
	o.stateMu.Lock()
	if o.closed {
		// lx: SPEC 146 — Close ran while the tunnel was coming up: it found no
		// session to tear down, so this one is ours to dispose of.
		o.stateMu.Unlock()
		o.teardownSession(s)
		return nil, errOutboundClosed
	}
	o.sess = s
	o.stateMu.Unlock()

	go o.pumpToTunnel(s)
	go o.pumpFromTunnel(s)
	if o.idleTimeout > 0 {
		go o.idleWatcher(s)
	}

	return s, nil
}

// startDevice builds and starts the userspace stack of a session.
func (o *Outbound) startDevice() (wireguard.Device, error) {
	device, err := wireguard.NewDevice(wireguard.DeviceOptions{
		Context: o.ctx,
		Logger:  o.logger,
		MTU:     o.mtu,
		Address: o.prefixes,
	})
	if err != nil {
		return nil, E.Cause(err, "create userspace stack")
	}
	if err = device.Start(); err != nil {
		_ = device.Close()
		return nil, E.Cause(err, "start userspace stack")
	}
	return device, nil
}

// teardownSession closes the session's tunnel + stack and clears it as current
// (if it still is). Idempotent per session (sync.Once) and generation-guarded:
// tearing down a stale session never disturbs a newer one. Closing ipConn also
// unblocks whichever pump is parked in a blocking read (context cancellation
// alone cannot interrupt ReceiveDatagram / recvCh). lx: SPEC 021 C1/C2.
func (o *Outbound) teardownSession(s *session) {
	s.teardown.Do(func() {
		s.cancel()
		if s.ipConn != nil {
			_ = s.ipConn.Close()
		}
		if s.closer != nil {
			_ = s.closer.Close()
		}
		if s.device != nil {
			_ = s.device.Close()
		}
		o.stateMu.Lock()
		if o.sess == s {
			o.sess = nil // next dial rebuilds a fresh tunnel (self-healing)
		}
		o.stateMu.Unlock()
	})
}

var errOutboundClosed = E.New("masque: outbound closed")

// idleWindow resolves the suspend window: the node's idle_timeout when set
// (positive = suspend after that long with no traffic; an explicit "0" or a
// negative value = never, whatever the global default), otherwise the global
// lx.masque.idle_timeout (0 when unset). 0 means the idle watcher is not
// started. lx: SPEC 021 B1, SPEC 098.
func idleWindow(node *badoption.Duration, global time.Duration) time.Duration {
	if node != nil {
		if *node > 0 {
			return time.Duration(*node)
		}
		return 0
	}
	if global > 0 {
		return global
	}
	return 0
}

// idleWatcher suspends the tunnel after idleTimeout of no traffic, freeing the
// gVisor netstack, pumps and QUIC keepalive. The next dial rebuilds it. Only
// started when idle_timeout is positive. lx: SPEC 021 B1.
func (o *Outbound) idleWatcher(s *session) {
	// Poll at a fraction of the idle window (bounded) so suspend fires promptly
	// without a busy tick.
	interval := o.idleTimeout / 4
	if interval < time.Second {
		interval = time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			// Decide and withdraw the session in one step under stateMu: a dial
			// either marks it before the decision or finds no session at all.
			o.stateMu.Lock()
			idleFor := time.Duration(time.Now().UnixNano() - s.activity.Load())
			idle := idleFor >= o.idleTimeout
			if idle && o.sess == s {
				o.sess = nil
			}
			o.stateMu.Unlock()
			if idle {
				o.logger.DebugContext(o.ctx, "masque: idle-suspend tunnel after ", idleFor)
				o.teardownSession(s)
				return
			}
		}
	}
}

// lx:begin masque-auto

// connectLegs is the unit-test seam for the two dial legs (they need a live
// endpoint otherwise). nil in production.
type connectLegs struct {
	h3 func(context.Context, time.Duration) (io.Closer, masque.IpConn, error)
	h2 func(context.Context) (io.Closer, masque.IpConn, error)
	// h3Once and h2Once replace one attempt of a leg under the lx.sniff_guard
	// retry (lx: SPEC 060); used when h3 and h2 are nil.
	h3Once func(context.Context, time.Duration) (io.Closer, masque.IpConn, error)
	h2Once func(context.Context) (io.Closer, masque.IpConn, error)
}

// SPEC 074 — one dial attempt, with the `auto` fallback folded in.
//
// Returns the network the tunnel actually came up on, so the caller logs the
// truth rather than the configured value.
func (o *Outbound) connect(ctx context.Context, network string) (io.Closer, masque.IpConn, string, error) {
	connectH3, connectH2 := o.connectH3WithBudget, o.connectH2
	if o.legsForTest != nil && o.legsForTest.h3 != nil {
		connectH3, connectH2 = o.legsForTest.h3, o.legsForTest.h2
	}
	// Fixed h3 keeps the unbounded handshake; only `auto` needs a cap.
	h3Budget := time.Duration(0)
	if o.autoMode {
		h3Budget = o.autoH3Delay
	}
	var (
		h2Err   error
		h2Tried bool // the remembered h2 leg already failed in this attempt
	)
	if network == "h2" {
		closer, ipConn, err := connectH2(ctx)
		if err == nil {
			if o.autoMode {
				o.rememberNetwork("h2")
			}
			return closer, ipConn, "h2", nil
		}
		if !o.autoMode || ctx.Err() != nil || errors.Is(err, ErrRegistrationRefusedLx) {
			return nil, nil, "h2", err
		}
		// lx: SPEC 108 — the remembered leg is a shortcut, not a verdict: the
		// network may have changed to one where TCP is closed and UDP is open.
		// Drop the memory and give h3 its turn instead of failing until restart.
		o.forgetNetwork()
		h2Err, h2Tried = err, true
		o.logger.InfoContext(ctx, "masque: remembered h2 to ", o.server, " did not come up (", err, "); trying h3")
	}
	if !o.autoMode {
		closer, ipConn, err := connectH3(ctx, 0)
		return closer, ipConn, "h3", err
	}
	// h3 first — DETACHED. The caller must never wait for the h3 leg to return:
	// on a wedged path the leg can sit inside third-party cleanup for minutes
	// (quic-go's Transport.Close runs an http2 body Close that parks on the
	// stream's donec; x/net even carries a TODO admitting the wait is unbounded).
	// So the decision to fall back is taken on a wall-clock timer, not on the
	// leg returning; a leg that answers late is drained in the background and a
	// late success is closed. The leg still carries its own handshake budget —
	// on paths where contexts are honoured it yields a clean early error, and
	// the fallback then starts before the timer.
	h3Ctx, h3Cancel := context.WithCancel(ctx)
	type legOutcome struct {
		closer io.Closer
		ipConn masque.IpConn
		err    error
	}
	h3Done := make(chan legOutcome, 1)
	go func() {
		closer, ipConn, err := connectH3(h3Ctx, h3Budget)
		h3Done <- legOutcome{closer, ipConn, err}
	}()
	drainH3 := func() {
		// Consume the leg's eventual result without anybody waiting on it.
		go func() {
			outcome := <-h3Done
			h3Cancel()
			if outcome.err == nil {
				o.logger.Debug("masque: late h3 tunnel to ", o.server, " discarded (h2 already won)")
				_ = outcome.closer.Close()
			}
		}()
	}
	// lx: SPEC 108 — with h2 already failed there is nothing to fall back to, so
	// the wall-clock timer is off (nil channel) and the leg is waited for until
	// it answers or the caller gives up; its own handshake budget still applies.
	var budgetC <-chan time.Time
	if !h2Tried {
		budget := time.NewTimer(o.autoH3Delay)
		defer budget.Stop()
		budgetC = budget.C
	}
	var (
		h3Err      error
		h3Returned bool // the leg's single result is already consumed
	)
	select {
	case outcome := <-h3Done:
		h3Returned = true
		h3Cancel()
		if outcome.err == nil {
			o.rememberNetwork("h3")
			return outcome.closer, outcome.ipConn, "h3", nil
		}
		if ctx.Err() != nil {
			// The caller gave up (dial cancelled): not an h3 verdict, do not fall back.
			return nil, nil, "h3", outcome.err
		}
		if errors.Is(outcome.err, ErrRegistrationRefusedLx) {
			return nil, nil, "h3", outcome.err // h2 would hear the same
		}
		h3Err = outcome.err
		if !h2Tried {
			o.logger.InfoContext(ctx, "masque: h3 to ", o.server, " did not come up (", h3Err, "); falling back to h2")
		}
	case <-budgetC:
		// Leg still running — possibly wedged. Do not wait for it, but do not
		// cancel it either: until h2 is up it is the only other way to a tunnel.
		h3Err = E.New("h3 handshake exceeded ", o.autoH3Delay)
		o.logger.InfoContext(ctx, "masque: ", h3Err, " to ", o.server, "; falling back to h2 (h3 attempt abandoned)")
	case <-ctx.Done():
		h3Cancel()
		drainH3()
		return nil, nil, "h3", ctx.Err()
	}

	if !h2Tried {
		var (
			h2Closer io.Closer
			h2Conn   masque.IpConn
		)
		h2Closer, h2Conn, h2Err = connectH2(ctx)
		if h2Err == nil {
			// lx: SPEC 137 — the leg's single result may already be consumed by
			// the first select (h3 failed before the budget): draining it again
			// parked a goroutine on the empty channel forever, and its closure
			// kept this Outbound — and the Box behind o.ctx — reachable after
			// Close (issue #52).
			if !h3Returned {
				h3Cancel() // h2 is up: the late leg has nothing left to give
				drainH3()
			}
			o.rememberNetwork("h2")
			if memory := o.autoNetwork.Load(); memory != nil && memory.window > 0 {
				o.logger.InfoContext(ctx, "masque: h2 to ", o.server, " remembered for ", memory.window, "; then h3 is tried first again")
			}
			return h2Closer, h2Conn, "h2", nil
		}
		if errors.Is(h2Err, ErrRegistrationRefusedLx) { // so would h3
			h3Cancel()
			if !h3Returned {
				drainH3()
			}
			return nil, nil, "h2", h2Err
		}
	}
	// h2 failed. If the h3 leg is still out there it may yet succeed (a slow but
	// alive path where the budget was simply too tight) — that result is worth
	// waiting for now that there is nothing better to offer. (If the leg already
	// returned, its single result is consumed — there is nothing to wait for.)
	if !h3Returned {
		select {
		case outcome := <-h3Done:
			h3Cancel()
			if outcome.err == nil {
				o.rememberNetwork("h3")
				return outcome.closer, outcome.ipConn, "h3", nil
			}
			if errors.Is(outcome.err, ErrRegistrationRefusedLx) {
				return nil, nil, "h3", outcome.err
			}
			if h3Err == nil {
				h3Err = outcome.err
			} else {
				// Keep why h3 was left, next to what the leg ended with.
				h3Err = E.Cause(outcome.err, h3Err)
			}
		case <-ctx.Done():
			drainH3()
		}
	}
	// Report both legs: "h2 failed" alone would hide why we left h3.
	return nil, nil, "h2", E.Errors(E.Cause(h3Err, "h3"), E.Cause(h2Err, "h2"))
}

// effectiveNetwork is the leg to try first: the configured one, or — in `auto` —
// whichever leg last succeeded, so only the first tunnel pays the h3 timeout.
func (o *Outbound) effectiveNetwork() string {
	if !o.autoMode {
		return o.network
	}
	remembered := o.autoNetwork.Load()
	if remembered == nil {
		return "h3"
	}
	// lx: SPEC 121 — an expired h2 memory is dropped on read: the bring-up that
	// finds it expired starts with h3 again, and h2 is remembered afresh (with
	// a longer window) only if h3 still does not come up.
	if !remembered.expires.IsZero() && !time.Now().Before(remembered.expires) {
		if o.autoNetwork.CompareAndSwap(remembered, nil) {
			o.logger.Info("masque: remembered h2 to ", o.server, " expired after ", remembered.window, "; trying h3 first again")
		}
		return "h3"
	}
	return remembered.network
}

// rememberNetwork records the leg that just won. h3 is remembered without
// limit and drops the h2 ladder back to its first rung; h2 for the current
// rung, which then advances (lx: SPEC 121). Re-recording the same leg keeps
// the existing window: the clock runs from the fallback, not from every
// bring-up that reused h2, so h3 gets its retry at most once per window.
func (o *Outbound) rememberNetwork(network string) {
	if previous := o.autoNetwork.Load(); previous != nil && previous.network == network {
		return
	}
	memory := &autoMemory{network: network}
	if network == "h2" {
		memory.window = o.nextH2Window()
		if memory.window > 0 {
			memory.expires = time.Now().Add(memory.window)
		}
	} else {
		o.autoH2Rung.Store(0)
	}
	o.autoNetwork.Store(memory)
}

// nextH2Window hands out the current rung of the h2 ladder and arms the next
// one; the last rung repeats. No ladder (tests, or an Outbound built without
// the wiring) means "no window": h2 is remembered until Close or until it
// fails, as before 121.
func (o *Outbound) nextH2Window() time.Duration {
	if len(o.autoH2Ladder) == 0 {
		return 0
	}
	for {
		rung := o.autoH2Rung.Load()
		next := rung + 1
		if next >= int64(len(o.autoH2Ladder)) {
			next = int64(len(o.autoH2Ladder)) - 1
		}
		if o.autoH2Rung.CompareAndSwap(rung, next) {
			return o.autoH2Ladder[rung]
		}
	}
}

// forgetNetwork returns `auto` to its default order (h3 first). lx: SPEC 108.
func (o *Outbound) forgetNetwork() {
	o.autoNetwork.Store(nil)
}

// lx:end masque-auto

// connectH3WithBudget dials h3, optionally capping the QUIC handshake.
//
// lx: SPEC 074 — the budget starts once the UDP socket is up, deliberately: the
// socket dial can itself be slow (it may run through a detour / a whole chain of
// hops), and spending the handshake budget on it would make `auto` fall back for
// the wrong reason — or, worse, never reach the fallback at all. What `auto`
// needs to bound is the handshake: the failure mode is a ClientHello that leaves
// and never gets an answer, which produces no error of its own.
func (o *Outbound) connectH3WithBudget(ctx context.Context, handshakeBudget time.Duration) (io.Closer, masque.IpConn, error) {
	// lx: SPEC 060 — one h3 attempt runs inside lx.sniff_guard's Node.Dial on
	// the quic label: a fast failure is redone at once with the opposite
	// decision (before `auto` falls back to h2), a silent one leaves a pending
	// pair for the next h3 leg.
	var (
		closer io.Closer
		ipConn masque.IpConn
	)
	once := o.connectH3Once
	if o.legsForTest != nil && o.legsForTest.h3Once != nil {
		once = o.legsForTest.h3Once
	}
	err := o.guardedLx(ctx, func(ctx context.Context) error {
		var err error
		closer, ipConn, err = once(ctx, handshakeBudget)
		return err
	})
	return closer, ipConn, err
}

// connectH3Once is one h3 attempt (lx: SPEC 060).
func (o *Outbound) connectH3Once(ctx context.Context, handshakeBudget time.Duration) (io.Closer, masque.IpConn, error) {
	dialCtx, carrier := adapter.ContextWithCarrierRecord(ctx) // lx: SPEC 060 — which outbound carries this attempt
	udpConn, err := o.dialer.DialContext(dialCtx, N.NetworkUDP, o.server)
	if err != nil {
		return nil, nil, E.Cause(withoutRefusalLx(err), "dial udp")
	}
	// lx: SPEC 146 — quic-go never closes a PacketConn it did not create. When
	// its single-use transport shuts down (handshake failed, dial cancelled) it
	// sets a read deadline on the conn and waits for its listener to return.
	// Through a detour the "socket" is a stream-tunnelled conn (vless XUDP over
	// WebSocket, …) whose SetReadDeadline is a no-op: the listener never woke,
	// Transport.Close never returned, DialEarly never came back, and the dial
	// held runMu for good (field dump 2026-11-01). Conns that say so get a real
	// read deadline here, the way the stream transports do for themselves.
	// lx: SPEC 150 — a stream-carried conn gets kernel read semantics: an
	// oversize datagram (Cloudflare's PMTUD probes run 1453–1462 bytes over the
	// 1452 quic-go reads into) is truncated and dropped instead of surfacing as
	// io.ErrShortBuffer, which quic-go treats as fatal. Closest to the detour
	// conn, below the SPEC 146 wrapper; a kernel socket passes through untouched.
	rawConn := lxdatagram.TruncateReads(udpConn, o.logger)
	// lx: SPEC 021 — the socket stays hidden from quic-go (it would set "don't
	// fragment"), so the batched reads quic-go gives a socket it owns are put
	// back here. A conn carried by another outbound passes through untouched.
	rawConn = lxdatagram.BatchReads(rawConn)
	if deadline.NeedAdditionalReadDeadline(rawConn) {
		rawConn = deadline.NewConn(rawConn)
	}
	// UDP socket is up; the QUIC handshake is the next (and most commonly stuck)
	// step — a hang here means our ClientHello left but no ServerHello came back
	// (e.g. inbound UDP:443 filtered), distinct from the socket failing above.
	o.logger.DebugContext(ctx, "masque: udp socket to ", o.server, " up, starting QUIC handshake")
	handshakeCtx := ctx
	if handshakeBudget > 0 {
		var cancel context.CancelFunc
		handshakeCtx, cancel = context.WithTimeout(ctx, handshakeBudget)
		defer cancel()
	}
	// lx: SPEC 060 — the lx.sniff_guard form of this handshake, after the
	// wrappers and before quic-go's first Initial: the decoy datagram ahead of
	// it, or the second Initial held back.
	rawConn, sniffGuard := lxdatagram.GuardQUIC(lxsniffguard.AttemptFromContext(ctx), udpConn, carrier, rawConn, o.logger)
	// lx: SPEC 197 — the outermost wrapper, so it sees every datagram quic-go
	// reads, batched or not.
	var path *pathWidth
	if o.profile.RequestProtocol == masque.ProfileCloudflare().RequestProtocol {
		path = &pathWidth{logger: o.logger}
		rawConn = path.watch(rawConn)
	}
	quicStage := o.beginQUICLx(ctx) // lx: SPEC 139 — `quic` stage
	quicConn, err := quic.DialEarly(handshakeCtx, bufio.NewUnbindPacketConn(rawConn), udpConn.RemoteAddr(), o.tlsConfig, o.quicConfig)
	err = o.refusalLx(err)
	quicStage.End(err) // lx: SPEC 139
	sniffGuard.Done()  // lx: SPEC 060
	if err != nil {
		_ = udpConn.Close()
		return nil, nil, E.Cause(err, "dial quic")
	}
	authStage := o.beginAuthLx(ctx, "h3") // lx: SPEC 139 — `auth` stage: CONNECT-IP status
	// lx: SPEC 108 — the CONNECT-IP exchange is bounded on its own.
	closer, ipConn, err := boundConnectExchangeLx(ctx, func(ctx context.Context) (io.Closer, masque.IpConn, error) {
		tr, ipConn, err := masque.ConnectTunnelH3(ctx, o.profile, quicConn, o.uri)
		if err != nil {
			return nil, nil, err
		}
		return &h3Closer{transport: tr, rawConn: udpConn, path: path}, ipConn, nil
	})
	err = o.refusalLx(err)
	endAuthLx(authStage, err) // lx: SPEC 139
	if err != nil {
		_ = udpConn.Close()
		return nil, nil, err
	}
	return closer, ipConn, nil
}

func (o *Outbound) connectH2(ctx context.Context) (io.Closer, masque.IpConn, error) {
	// lx: SPEC 060 — the h2 leg raises its session inside lx.sniff_guard's
	// Node.Dial on the tls label, so its outcome is the session's and not the
	// first stream's; a fast failure is redone with the opposite decision.
	var (
		closer io.Closer
		ipConn masque.IpConn
	)
	once := o.connectH2Once
	if o.legsForTest != nil && o.legsForTest.h2Once != nil {
		once = o.legsForTest.h2Once
	}
	err := o.guardedLx(ctx, func(ctx context.Context) error {
		var err error
		closer, ipConn, err = once(ctx)
		return err
	})
	return closer, ipConn, err
}

// connectH2Once is one h2 attempt (lx: SPEC 060).
func (o *Outbound) connectH2Once(ctx context.Context) (io.Closer, masque.IpConn, error) {
	ctx, _ = adapter.ContextWithCarrierRecord(ctx) // lx: SPEC 060 — which outbound carries this attempt, for the TLS hook
	c, err := o.dialer.DialContext(ctx, N.NetworkTCP, o.server)
	if err != nil {
		return nil, nil, E.Cause(withoutRefusalLx(err), "dial tcp")
	}
	// lx: SPEC 021 Ф4 — handshake through the shared TLS client, so the h2 path
	// gets ClientHello fragmentation (and the rest of common/tls) instead of a
	// bare crypto/tls.Client. Pinning rides along inside h2TLSClient.
	tlsConn, err := tls.ClientHandshake(ctx, c, o.h2TLSClient)
	if err != nil {
		_ = c.Close()
		return nil, nil, E.Cause(withoutRefusalLx(err), "tls handshake")
	}
	authStage := o.beginAuthLx(ctx, "h2") // lx: SPEC 139 — `auth` stage: CONNECT-IP status
	// lx: SPEC 108 — the CONNECT-IP exchange is bounded on its own.
	closer, ipConn, err := boundConnectExchangeLx(ctx, func(ctx context.Context) (io.Closer, masque.IpConn, error) {
		return masque.ConnectTunnelH2(ctx, o.profile, tlsConn, o.uri)
	})
	err = o.refusalLx(err)
	endAuthLx(authStage, err) // lx: SPEC 139
	return closer, ipConn, err
}

// pumpToTunnel reads outgoing IP packets from the userspace stack and writes
// them into the MASQUE tunnel. On any exit it tears the session down, which
// unblocks the paired pump and lets the next dial rebuild the tunnel.
//
// lx: a pump that dies on its own logs WHY (pumpFatal) — without it the only
// trace of a dead tunnel was the next "establishing" line, which made the
// failure layer invisible in field logs (LxBox chain debugging, 2026-08-24).
func (o *Outbound) pumpToTunnel(s *session) {
	defer o.teardownSession(s)
	device := s.device
	batch := device.BatchSize()
	bufs := make([][]byte, batch)
	sizes := make([]int, batch)
	for i := range bufs {
		bufs[i] = make([]byte, int(o.mtu)+80)
	}
	for s.ctx.Err() == nil {
		count, err := device.Read(bufs, sizes, 0)
		if err != nil {
			o.pumpFatal(s, "read from stack", err)
			return
		}
		s.markActivity(time.Now().UnixNano())
		narrow := s.path.narrow() // lx: SPEC 197
		for i := 0; i < count; i++ {
			packet := bufs[i][:sizes[i]]
			if narrow {
				lxmss.LowerIPv6(packet, lxmss.NarrowMSS)
			}
			icmp, werr := s.ipConn.WritePacket(packet)
			if werr != nil {
				o.pumpFatal(s, "write to tunnel", werr)
				return
			}
			if len(icmp) > 0 {
				if s.replies != nil {
					s.replies.Write([][]byte{icmp})
				} else {
					_, _ = device.Write([][]byte{icmp}, 0)
				}
			}
		}
	}
}

// pumpFromTunnel reads incoming IP packets from the MASQUE tunnel and injects
// them into the userspace stack.
func (o *Outbound) pumpFromTunnel(s *session) {
	defer o.teardownSession(s)
	// lx: SPEC 021 — the packets of one burst go to the stack as a batch, and
	// through GRO where the device is the userspace stack: TCP then handles and
	// acknowledges one merged segment instead of each 1280-byte packet.
	queued, _ := s.ipConn.(interface{ ReadQueuedPacket() []byte })
	batch := make([][]byte, 0, pumpBatchSize)
	for s.ctx.Err() == nil {
		packet, err := s.ipConn.ReadPacket()
		if err != nil {
			o.pumpFatal(s, "read from tunnel", err)
			return
		}
		s.markActivity(time.Now().UnixNano())
		batch = append(batch[:0], packet)
		if queued != nil {
			for len(batch) < pumpBatchSize {
				next := queued.ReadQueuedPacket()
				if next == nil {
					break
				}
				batch = append(batch, next)
			}
		}
		if s.inbound != nil {
			s.inbound.Write(batch)
		} else if _, err = s.device.Write(batch, 0); err != nil {
			o.pumpFatal(s, "write to stack", err)
			return
		}
	}
}

// pumpBatchSize bounds the packets pumpFromTunnel hands to the stack at once.
const pumpBatchSize = 64

// pumpFatal logs the reason a pump is about to die, exactly once per tunnel
// death: teardownSession cancels s.ctx BEFORE closing ipConn/device, so the
// pump that hit the original error still sees a live ctx and logs, while the
// paired pump (and a pump woken by a deliberate teardown — idle-suspend,
// Close) wakes up under a cancelled ctx and stays silent.
func (o *Outbound) pumpFatal(s *session, op string, err error) {
	if s.ctx.Err() != nil {
		return
	}
	o.logger.Warn("masque: tunnel died: ", op, ": ", o.refusalLx(err))
}

func (o *Outbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	// The userspace stack operates at L3 and cannot resolve domains; resolve
	// here (as the WireGuard endpoint does) and dial the resulting IPs. Before
	// the session is taken: a slow answer must not outlast its idle window.
	var addresses []netip.Addr
	if destination.IsDomain() {
		var err error
		addresses, err = o.lookup(ctx, destination.Fqdn)
		if err != nil {
			return nil, err
		}
	}
	s, err := o.ensureSession(ctx)
	if err != nil {
		return nil, err
	}
	if destination.IsDomain() {
		return N.DialSerial(ctx, s.device, network, destination, addresses)
	}
	if !destination.Addr.IsValid() {
		return nil, E.New("invalid destination: ", destination)
	}
	return s.device.DialContext(ctx, network, destination)
}

func (o *Outbound) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	var addresses []netip.Addr
	if destination.IsDomain() { // before the session is taken, as in DialContext
		var err error
		addresses, err = o.lookup(ctx, destination.Fqdn)
		if err != nil {
			return nil, err
		}
	}
	s, err := o.ensureSession(ctx)
	if err != nil {
		return nil, err
	}
	if destination.IsDomain() {
		packetConn, destinationAddress, err := N.ListenSerial(ctx, s.device, destination, addresses)
		if err != nil {
			return nil, err
		}
		if destinationAddress.IsValid() && destination != M.SocksaddrFrom(destinationAddress, destination.Port) {
			return bufio.NewNATPacketConn(bufio.NewPacketConn(packetConn), M.SocksaddrFrom(destinationAddress, destination.Port), destination), nil
		}
		return packetConn, nil
	}
	if !destination.Addr.IsValid() {
		return nil, E.New("invalid destination: ", destination)
	}
	return s.device.ListenPacket(ctx, destination)
}

func (o *Outbound) lookup(ctx context.Context, domain string) ([]netip.Addr, error) {
	if o.dnsRouter == nil {
		return nil, E.New("masque: no DNS router available to resolve ", domain)
	}
	return o.dnsRouter.Lookup(ctx, domain, adapter.DNSQueryOptions{})
}

// Start — upstream scope lifecycle (2026-10): the outbound has no start work,
// it only registers Close.
func (o *Outbound) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	if stage == adapter.StartStateInitialize {
		scope.Add(o.Close)
	}
	return nil
}

// Close tears the current tunnel down and cancels a connect in flight. It
// deliberately does not take runMu: that lock is held for the whole dial, and
// a dial through a detour can sit in a handshake for as long as the path lets
// it. Waiting there kept Box.Close — and with it the next start — hostage
// (lx: SPEC 146). A session that comes up after Close is disposed of by
// ensureSession itself.
func (o *Outbound) Close() error {
	o.stateMu.Lock()
	if o.closed {
		o.stateMu.Unlock()
		return nil
	}
	o.closed = true
	s := o.sess
	o.sess = nil
	connectCancel := o.connectCancel
	o.stateMu.Unlock()
	if connectCancel != nil {
		connectCancel()
	}
	if s != nil {
		o.teardownSession(s)
	}
	return nil
}

type h3Closer struct {
	transport io.Closer
	rawConn   net.Conn
	path      *pathWidth // lx: SPEC 197
}

func (c *h3Closer) Close() error {
	if c.transport != nil {
		_ = c.transport.Close()
	}
	if c.rawConn != nil {
		_ = c.rawConn.Close()
	}
	return nil
}

func parsePrefixes(ip, ipv6 string) ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, 2)
	if ip != "" {
		if !strings.Contains(ip, "/") {
			ip += "/32"
		}
		prefix, err := netip.ParsePrefix(ip)
		if err != nil {
			return nil, E.Cause(err, "parse ip")
		}
		prefixes = append(prefixes, prefix)
	}
	if ipv6 != "" {
		if !strings.Contains(ipv6, "/") {
			ipv6 += "/128"
		}
		prefix, err := netip.ParsePrefix(ipv6)
		if err != nil {
			return nil, E.Cause(err, "parse ipv6")
		}
		prefixes = append(prefixes, prefix)
	}
	if len(prefixes) == 0 {
		return nil, E.New("masque: at least one of ip/ipv6 is required")
	}
	return prefixes, nil
}

func parseECPrivateKey(b64 string) (*ecdsa.PrivateKey, error) {
	der, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	return x509.ParseECPrivateKey(der)
}

func parseECPublicKey(b64 string) (*ecdsa.PublicKey, error) {
	der, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return nil, err
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	ecPub, ok := pub.(*ecdsa.PublicKey)
	if !ok {
		return nil, E.New("public_key is not an ECDSA key")
	}
	return ecPub, nil
}
