package masque

// lx: SPEC 204 — `handshake_detour`: the connection of a WARP tunnel is opened
// through another node, the helper, and then moves to the direct line. WARP
// ties the exit country to the address a connection was opened from. The rules
// are SPECS/TASKS/204-MASQUE_HANDSHAKE_DETOUR/ALGORITHM.md; the letters below
// refer to them.

import (
	"cmp"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/badhttp"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/lxdatagram"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// The values of section 2.
const (
	carrierTriesLx     = 3
	foreignTriesLx     = 6 // a server that is not WARP has answered
	largeDatagramWait  = time.Second
	moveTimeLx         = 5 * time.Second
	lineCheckTimeLx    = time.Second                     // O9
	narrowMemoryLx     = time.Hour                       // O14
	foreignServerError = "unrecognized peer certificate" // common/tls.VerifyPinnedCertificate

	// needsIPv6Lx goes with an error of the temporary tunnel to a server on IPv6:
	// the ones of a jump server without it do not name the cause.
	needsIPv6Lx = "; the server address is IPv6, the jump server has to support IPv6"

	silentMoveLx = "the server has gone silent on the direct line, reopening"

	narrowLineLx        = "the direct line carries no large datagrams, reopening for a narrow line; remembered for 1h"
	narrowLineOverLx    = "the memory of the narrow direct line is over: 1h has passed"
	narrowLineChangedLx = "the memory of the narrow direct line is over: the network changed"
)

var errSilentMoveLx = E.New(silentMoveLx)

// handshakeDetourLx is the dialer of the HTTP/3 client of an endpoint with
// handshake_detour and the order of one opening. Openings go one at a time: the
// loop of the tunnel client makes them.
type handshakeDetourLx struct {
	ctx       context.Context
	logger    log.ContextLogger
	outbounds adapter.OutboundManager
	helper    string
	direct    N.Dialer // the direct line (M3)
	options   option.MASQUEClientEndpointOptions
	authority string
	headers   http.Header
	guard     *lxsniffguard.Node // of the TLS handshake of the temporary tunnel (O15), nil when off
	// wide is the sign of SPEC 197 for main, set by the rules of section 6
	// instead of its own (W1–W4). The packet path only loads it.
	wide   atomic.Bool
	access sync.Mutex
	main   *movableConnLx // the last main connection, nil once it is closed
	// narrowUntil is the memory of a narrow direct line (O14), zero without one.
	narrowUntil time.Time
	// early is the memory of a server that needs the early order (O18). It is the
	// server's, so a network change does not end it.
	early   bool
	network int // counts the network changes
	// unverified counts the openings of the series that ended by O16, and
	// unverifiedSince is when the first of them began.
	unverified      int
	unverifiedSince time.Time
	now             func() time.Time
	client          *transportHTTP.Client        // of the endpoint, for O17
	warmup          option.HandshakeDetourWarmup // C8
	rehearsal       rehearsalTurnLx              // of O17, under access
	lifeTime        time.Duration                // lineLifeTimeLx
	openedAt        time.Time                    // when the last tunnel opened, under access
	openedWall      time.Time                    // the same by now
}

// remembered tells whether the direct line is known to be narrow, and on which
// network an opening begins.
func (d *handshakeDetourLx) remembered() (narrow bool, network int) {
	d.access.Lock()
	narrow = !d.narrowUntil.IsZero()
	over := narrow && !d.now().Before(d.narrowUntil)
	if over {
		narrow, d.narrowUntil = false, time.Time{}
	}
	network = d.network
	d.access.Unlock()
	if over {
		d.logger.Debug(narrowLineOverLx)
	}
	return narrow, network
}

// remember keeps the result of the check of the line (O9), unless the network
// it was made on is gone.
func (d *handshakeDetourLx) remember(network int) {
	d.access.Lock()
	isCurrent := d.network == network
	if isCurrent {
		d.narrowUntil = d.now().Add(narrowMemoryLx)
	}
	d.access.Unlock()
	if isCurrent {
		d.logger.Info(narrowLineLx)
	}
}

// networkChanged ends the memory: another network is another line. The endpoint
// calls it before it restarts the tunnel.
func (d *handshakeDetourLx) networkChanged() {
	if d == nil {
		return
	}
	d.access.Lock()
	wasNarrow := !d.narrowUntil.IsZero()
	d.narrowUntil = time.Time{}
	d.unverified = 0
	d.network++
	d.rehearsal.cut()
	d.access.Unlock()
	if wasNarrow {
		d.logger.Debug(narrowLineChangedLx)
	}
}

// begin puts conn in force: with the small MSS (W1).
func (d *handshakeDetourLx) begin(conn *movableConnLx) {
	d.access.Lock()
	defer d.access.Unlock()
	d.main = conn
	d.wide.Store(false)
}

// ended takes conn out of force. QUIC closes its socket on its own time, the
// next connection may be in force already.
func (d *handshakeDetourLx) ended(conn *movableConnLx) {
	d.access.Lock()
	defer d.access.Unlock()
	if d.main == conn {
		d.main = nil
		d.wide.Store(false)
	}
}

// directLarge is W2 and W3: a large datagram came to the direct line, and WARP
// had chosen large packets before the move (O5).
func (d *handshakeDetourLx) directLarge(conn *movableConnLx, size int) {
	d.logger.Debug("large datagram on the direct line: ", size, " bytes, ", time.Since(conn.boundAt).Milliseconds(), " ms after the move began")
	d.access.Lock()
	widened := conn.wide && d.main == conn && d.wide.CompareAndSwap(false, true)
	d.access.Unlock()
	if widened {
		d.logger.Debug(pathWidthLineLx)
	}
}

// newHandshakeDetourLx returns nil without the key. direct is the dialer the
// endpoint would use without it.
func newHandshakeDetourLx(ctx context.Context, logger log.ContextLogger, tag string, options option.MASQUEClientEndpointOptions, authority string, headers http.Header, direct N.Dialer) (*handshakeDetourLx, error) {
	if options.HandshakeDetour == "" {
		return nil, nil
	}
	if transportHTTP.NewHTTP3Client == nil {
		return nil, E.Cause(C.ErrQUICNotIncluded, "handshake_detour")
	}
	outbounds := service.FromContext[adapter.OutboundManager](ctx)
	if outbounds == nil {
		return nil, E.New("missing outbound manager")
	}
	if width, isWidth := direct.(*pathWidthLx); isWidth {
		direct = width.Dialer // the counting of SPEC 197 does not run here (W4)
	}
	return &handshakeDetourLx{
		ctx:       ctx,
		logger:    logger,
		outbounds: outbounds,
		helper:    options.HandshakeDetour,
		direct:    direct,
		options:   options,
		authority: authority,
		headers:   headers,
		guard:     lxsniffguard.FromContext(ctx).Node(tag),
		now:       time.Now,
		lifeTime:  lineLifeTimeLx,

		warmup: options.HandshakeDetourWarmup.Mode(),
	}, nil
}

// quicDialerLx dials the UDP sockets of the endpoint. With handshake_detour a
// socket takes over a connection whose handshake is done. The handshake before it
// on the same socket (O17) is for the network to see and may fail, so
// lx.sniff_guard neither shapes nor judges the socket.
func quicDialerLx(ctx context.Context, tag string, options option.MASQUEClientEndpointOptions, dialer N.Dialer, logger logger.Logger) N.Dialer {
	if options.HandshakeDetour != "" {
		return lxdatagram.UnguardedDialer(dialer, logger)
	}
	return lxdatagram.Dialer(ctx, tag, dialer, logger)
}

// around is masque.ClientLXOptions.AroundOpen of the endpoint, nil without the
// key.
func (d *handshakeDetourLx) around() func(ctx context.Context, open func(ctx context.Context) (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
	if d == nil {
		return nil
	}
	return d.open
}

// status adds the helper to the status of a tunnel that is up (SPEC 203).
func (d *handshakeDetourLx) status(status adapter.MASQUEStatus) adapter.MASQUEStatus {
	if d != nil && status.State == adapter.EndpointStateUp {
		status.HandshakeDetour = d.helper
	}
	return status
}

type detourOpeningKeyLx struct{}

// detourOpeningLx is one opening, found by the dialer in its context.
type detourOpeningLx struct {
	ctx     context.Context
	cancel  context.CancelCauseFunc
	conn    *movableConnLx // nil when no new connection was dialed
	err     error          // F1
	narrow  bool           // for a narrow line (O13)
	early   bool           // in the early order (O18)
	ipv6    bool           // the temporary tunnel is dialed to a server on IPv6
	network int
	cuts    int // rehearsalTurnLx.cuts when it began
	begun   time.Time
}

// open is one opening (section 4). The tunnel client closes the connections of
// the HTTP client after an error, the main connection among them (F4).
func (d *handshakeDetourLx) open(ctx context.Context, open func(ctx context.Context) (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
	opening := &detourOpeningLx{begun: d.now(), cuts: d.rehearsalCuts()}
	opening.narrow, opening.network = d.remembered()
	if rest := d.seriesRest(); rest > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, rest)
		defer cancel()
	}
	opening.early = d.isEarly()
	stream, err := d.openOnce(ctx, opening, open)
	err = d.learnOrder(ctx, opening, err)
	if err != masque.ErrReopenLx {
		d.endSeries()
	}
	return stream, err
}

func (d *handshakeDetourLx) openOnce(outer context.Context, opening *detourOpeningLx, open func(ctx context.Context) (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
	ctx, cancel := context.WithCancelCause(outer)
	opening.cancel = cancel
	defer cancel(nil)
	ctx = context.WithValue(ctx, detourOpeningKeyLx{}, opening)
	opening.ctx = ctx
	stream, err := open(ctx)
	conn := opening.conn
	if err != nil {
		err = d.openError(ctx, opening, err)
		if conn != nil && conn.early != nil {
			cancel(nil)
			<-conn.early.done
			d.learnRehearsal(outer, opening, err)
		}
		return nil, err
	}
	if conn == nil {
		// One more tunnel on a connection that has moved already: a failed
		// opening leaves none behind.
		return stream, nil
	}
	if conn.early != nil {
		close(conn.early.replied)
		<-conn.early.done
	}
	moved, err := d.move(ctx, opening, stream)
	d.learnRehearsal(ctx, opening, err)
	if err != nil {
		if conn.early == nil { // the direct line is the way of the request there
			conn.unbind()
		}
		stream.Close()
		return nil, err
	}
	return moved, nil
}

// openError is the error of an opening that got no tunnel: F1 when the carrier
// is to blame, F2 otherwise.
func (d *handshakeDetourLx) openError(ctx context.Context, opening *detourOpeningLx, err error) error {
	if opening.err != nil {
		return opening.err
	}
	if ctx.Err() != nil {
		cause := context.Cause(ctx)
		if !errors.Is(cause, context.DeadlineExceeded) {
			return cause // the carrier broke (F1), or the opening is cut (O10)
		}
		err = E.New("the server ", d.options.ServerOptions.Build(), " did not answer in time")
	}
	if opening.conn == nil {
		return err
	}
	// dialConn puts ErrHTTP3Unavailable in front of the cause.
	if joined, isJoined := err.(interface{ Unwrap() []error }); isJoined {
		if parts := joined.Unwrap(); len(parts) == 2 && parts[0] == transportHTTP.ErrHTTP3Unavailable {
			err = parts[1]
		}
	}
	return E.Cause(err, "handshake through ", d.helper)
}

func (d *handshakeDetourLx) carrierError(cause error) error {
	return E.Cause(cause, "handshake detour ", d.helper)
}

func (d *handshakeDetourLx) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

// DialContext gives QUIC the socket of a new main connection: it starts in a
// carrier opened here. Nothing else is dialed: F4.
func (d *handshakeDetourLx) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	opening, _ := ctx.Value(detourOpeningKeyLx{}).(*detourOpeningLx)
	if opening == nil || N.NetworkName(network) != N.NetworkUDP {
		return nil, E.New("handshake_detour has HTTP/3 only")
	}
	conn, err := d.dialCarried(ctx, opening, destination)
	if err != nil {
		// A socket with the deadline of the context may end a moment before the
		// context itself does.
		deadline, limited := ctx.Deadline()
		cause := context.Cause(ctx)
		if errors.Is(cause, context.DeadlineExceeded) || cause == nil && limited && !time.Now().Before(deadline) {
			err = E.New("the temporary tunnel did not open in time")
		}
		if opening.ipv6 && !isForeignServer(err) && !errors.Is(err, transportHTTP.ErrRegistrationRefusedLx) {
			err = E.New(err, needsIPv6Lx)
		}
		opening.err = d.carrierError(err)
		return nil, opening.err
	}
	d.logger.Debug("handshake detour ", d.helper, ": carrier open")
	opening.conn = conn
	conn.narrow = opening.narrow
	conn.directLarge = func(size int) { d.directLarge(conn, size) }
	conn.onClose = func() { d.ended(conn) }
	d.begin(conn)
	if conn.early != nil {
		go d.moveEarly(opening.ctx, opening)
	}
	return conn, nil
}

// dialCarried is O1–O3.
func (d *handshakeDetourLx) dialCarried(ctx context.Context, opening *detourOpeningLx, destination M.Socksaddr) (*movableConnLx, error) {
	server, err := d.resolve(ctx, destination)
	if err != nil {
		return nil, err
	}
	var local netip.Addr
	for _, prefix := range d.options.Address {
		if prefix.Addr().Is4() == server.Addr().Is4() {
			local = prefix.Addr()
			break
		}
	}
	if !local.IsValid() {
		if server.Addr().Is4() {
			return nil, E.New("the tunnel has no IPv4 address")
		}
		return nil, E.New("the tunnel has no IPv6 address for the server ", server.Addr())
	}
	opening.ipv6 = server.Addr().Is6()
	var tries atomic.Int32
	for {
		var conn *movableConnLx
		conn, err = d.openCarrier(ctx, opening, &tries, server, local)
		if err == nil {
			return conn, nil
		}
		if ctx.Err() != nil || !isForeignServer(err) {
			return nil, err
		}
		if count := tries.Load(); count >= foreignTriesLx {
			return nil, E.Cause(err, "the server that answered is not WARP, ", count, " tries")
		}
	}
}

func isForeignServer(err error) bool {
	return strings.Contains(err.Error(), foreignServerError)
}

// guardCarrier is O15: lx.sniff_guard gives the ClientHello of the temporary
// tunnel its form and learns from its outcome. All the handshakes of the
// opening are one series, the tries of O2. isCut tells that the opening was
// ended by us: no outcome of the path. An opening that ran out of time is one:
// a jump server may swallow the ClientHello it does not like and say nothing.
func (d *handshakeDetourLx) guardCarrier(tries *atomic.Int32, isCut func() bool) func(ctx context.Context, do func(ctx context.Context) error) error {
	again := func(err error) bool {
		if isForeignServer(err) {
			return tries.Load() < foreignTriesLx
		}
		return tries.Load() < carrierTriesLx
	}
	return func(ctx context.Context, do func(ctx context.Context) error) error {
		return d.guard.DialSeries(ctx, again, func(ctx context.Context) error {
			tries.Add(1)
			err := do(ctx)
			if err != nil && isCut() {
				lxsniffguard.AttemptFromContext(ctx).Withdraw()
			}
			return err
		})
	}
}

// resolve is C4: the endpoint looks the name up itself, to IPv6 only when
// DNS has answered that there is no IPv4 address; the helper and the direct line get the same address.
func (d *handshakeDetourLx) resolve(ctx context.Context, destination M.Socksaddr) (netip.AddrPort, error) {
	destination = destination.Unwrap()
	if !destination.IsDomain() {
		return destination.AddrPort(), nil
	}
	queryOptions, err := dialer.NewDNSQueryOptions(d.ctx, d.options.DomainResolver, true)
	if err != nil {
		return netip.AddrPort{}, err
	}
	lookup := func(strategy C.DomainStrategy) (netip.AddrPort, error) {
		queryOptions.Strategy = strategy
		addresses, lookupErr := service.FromContext[adapter.DNSRouter](d.ctx).Lookup(log.ContextWithOverrideLevel(ctx, log.LevelDebug), destination.Fqdn, queryOptions)
		if lookupErr != nil {
			return netip.AddrPort{}, E.Cause(lookupErr, "resolve the server")
		}
		for _, address := range addresses {
			if address = address.Unmap(); address.Is4() == (strategy == C.DomainStrategyIPv4Only) {
				return netip.AddrPortFrom(address, destination.Port), nil
			}
		}
		return netip.AddrPort{}, dns.ErrEmptyResultLx
	}
	server, err := lookup(C.DomainStrategyIPv4Only)
	if isNoAddress(err) {
		server, err = lookup(C.DomainStrategyIPv6Only)
	}
	if isNoAddress(err) {
		return netip.AddrPort{}, E.New("the server has no IPv4 or IPv6 address: ", destination.Fqdn)
	}
	return server, err
}

// isNoAddress tells an answer of DNS without addresses from a lookup that failed.
func isNoAddress(err error) bool {
	return errors.Is(err, dns.ErrEmptyResultLx) || errors.Is(err, dns.RcodeNameError)
}

// openCarrier opens the temporary tunnel (M4) with a client of its own, which
// shares no state with the endpoint (S3). It outlives the opening's context and
// lives until the conn releases it.
func (d *handshakeDetourLx) openCarrier(ctx context.Context, opening *detourOpeningLx, tries *atomic.Int32, server netip.AddrPort, local netip.Addr) (*movableConnLx, error) {
	tlsOptions := common.PtrValueOrDefault(d.options.TLS)
	tlsOptions.ALPN = nil // the config may name HTTP/3 there
	authority := d.authority
	if d.options.ServerIsDomain() {
		// The client gets the address, so the defaults the main one takes from the
		// name of the server are set here.
		if authority == "" {
			authority = badhttp.FormatHostPort(cmp.Or(tlsOptions.ServerName, d.options.Server), server.Port(), 443)
		}
		if tlsOptions.ServerName == "" {
			tlsOptions.ServerName = d.options.Server
		}
	}
	detourDialer, err := dialer.NewDetour(d.outbounds, option.OutboundReference{Tag: d.helper}, true)
	if err != nil {
		return nil, err
	}
	helperDialer := dialer.NewSessionDialerLx(detourDialer)
	httpClient, err := transportHTTP.NewClientWithTLS(d.ctx, logger.NOP(), helperDialer, option.ServerOptions{
		Server:     server.Addr().String(),
		ServerPort: server.Port(),
	}, tlsOptions, d.options.DomainResolver, transportHTTP.ClientOptions{
		Authority:              authority,
		Username:               d.options.Username,
		Password:               d.options.Password,
		Headers:                d.headers,
		Version:                2,
		DisableVersionFallback: true,
		HTTP2Options:           d.options.HTTP3Options.HTTP2Options,
	})
	if err != nil {
		return nil, err
	}
	httpClient.SetWARPLx(d.options.WARP) // SPEC 110 §15, G13
	// Another port for every connection: the late datagrams of the one before it
	// come to the same address of the tunnel.
	conn := newMovableConnLx(server, netip.AddrPortFrom(local, innerPortLx()), d.options.HTTP3Options.InitialPacketSize)
	if opening.early {
		conn.early = newEarlyMoveLx()
	}
	var carrier *masque.Client
	var tried bool // the loop of the carrier alone
	var isCut atomic.Bool
	carrier, err = masque.NewClient(masque.ClientOptions{
		Context:              d.ctx,
		Logger:               logger.NOP(),
		HTTPClient:           httpClient,
		Protocol:             d.options.Protocol,
		Path:                 d.options.Path,
		HTTP2ConnectMode:     d.options.HTTP2ConnectMode,
		OmitCapsuleContextID: d.options.DisableCapsuleContextID,
		Address:              d.options.Address,
		Handler:              conn,
		LX: masque.ClientLXOptions{SniffGuardDial: d.guardCarrier(tries, isCut.Load), AroundOpen: func(ctx context.Context, open func(ctx context.Context) (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
			if tried {
				// A carrier serves one opening: its end while it carries
				// the connection is the end of the opening.
				if conn.line.Load() == nil && !conn.early.isReady() {
					cause := d.carrierError(E.New("the temporary tunnel broke: ", carrier.StatusLx().LastError))
					if !opening.early && conn.shaken.Load() && !conn.hasReply() {
						cause = carrierClosedLx{cause} // O18
					}
					opening.cancel(cause)
				}
				return nil, net.ErrClosed
			}
			tried = true
			return open(ctx)
		}},
	})
	if err != nil {
		httpClient.Close()
		return nil, err
	}
	carrier.Start()
	err = carrier.WaitReady(ctx)
	if err != nil {
		if ctx.Err() != nil && !errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
			isCut.Store(true) // before the close, which ends the handshake
		}
		go carrier.Close()
		return nil, err
	}
	conn.carry(carrier, httpClient)
	return conn, nil
}

// move is O5–O9, O16 and O17. In the early order the line is bound already.
func (d *handshakeDetourLx) move(ctx context.Context, opening *detourOpeningLx, stream io.ReadWriteCloser) (io.ReadWriteCloser, error) {
	conn := opening.conn
	conn.noteReply()
	datagrams, isDatagrams := stream.(transportHTTP.DatagramStream)
	if !isDatagrams {
		return nil, E.New("handshake through ", d.helper, ": not an HTTP/3 tunnel")
	}
	question, err := newPathQuestionLx(conn.local.Addr())
	if err != nil {
		return nil, err
	}
	bound := conn.line.Load()
	switch {
	case bound != nil: // the early order (O18): the large packet is not waited for
	case conn.narrow:
		d.logger.Debug("handshake through ", d.helper, ": opening for a narrow line, no wait for the large packet of WARP")
	default:
		replied := time.Now()
		conn.wide = conn.waitLarge(ctx, largeDatagramWait)
		d.logger.Debug("handshake through ", d.helper, ": large packet of WARP before the move: ", conn.wide, ", waited ", time.Since(replied).Milliseconds(), " ms")
	}
	moveCtx, cancel := context.WithTimeout(ctx, moveTimeLx)
	defer cancel()
	var line net.Conn
	if bound != nil {
		line = bound.Conn
	} else {
		d.logger.Debug("handshake through ", d.helper, " done, moving to the direct line")
		line, err = d.dialDirect(moveCtx, conn)
		if err == nil {
			wide := conn.wide
			conn.bind(line)
			if wide && !conn.wide {
				d.logger.Debug("the large packet of WARP was acknowledged before the move, TCP over IPv6 keeps small segments")
			}
		}
	}
	if err == nil {
		var answered bool
		answered, err = question.ask(moveCtx, conn, datagrams)
		if err == errSilentMoveLx {
			if d.reopenSeries(opening) {
				d.logger.Info(silentMoveLx, conn.watch.Load().seen())
				return nil, masque.ErrReopenLx
			}
			if conn.watch.Load().isEmpty() {
				return nil, errNoMoveAnswerLx
			}
			return nil, E.New("move to the direct line: the server went silent after the first answer")
		}
		if answered {
			conn.settle()
			d.logger.Info("moved to the direct line, ", line.LocalAddr(), " -> ", conn.server)
			defer conn.watch.Store(nil)
			var checked bool
			checked, err = d.proveAddress(ctx, opening, datagrams, question)
			if err != nil {
				return nil, err
			}
			if conn.wide && checked {
				err = d.checkLine(ctx, opening, datagrams, question)
				if err != nil {
					return nil, err
				}
			}
			return &pathQuestionStreamLx{DatagramStream: datagrams, question: question, until: time.Now().Add(pathQuestionLateLx)}, nil
		}
	}
	if ctx.Err() != nil && !errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
		return nil, context.Cause(ctx)
	}
	if err != nil && moveCtx.Err() == nil {
		return nil, E.Cause(err, "move to the direct line")
	}
	return nil, errNoMoveAnswerLx
}

// dialDirect opens the socket of the direct line, with the handshake of O17 on it.
func (d *handshakeDetourLx) dialDirect(ctx context.Context, conn *movableConnLx) (net.Conn, error) {
	line, err := d.direct.DialContext(ctx, N.NetworkUDP, M.SocksaddrFromNetIP(conn.server))
	if err != nil {
		return nil, err
	}
	if d.rehearses() {
		line, conn.lineTrip = d.rehearse(ctx, line)
	}
	return line, nil
}

// checkLine is O9: a wide connection carries traffic once the direct line has
// brought a large datagram.
func (d *handshakeDetourLx) checkLine(ctx context.Context, opening *detourOpeningLx, stream transportHTTP.DatagramStream, question *pathQuestionLx) error {
	timer := time.NewTimer(lineCheckTimeLx)
	defer timer.Stop()
	select {
	case <-opening.conn.directProven:
		return nil
	case <-opening.conn.closed:
		// A read of datagrams does not see the end of the connection, a send does.
		err := stream.SendDatagram(question.datagram)
		if err == nil {
			err = net.ErrClosed
		}
		return E.Cause(err, "move to the direct line")
	case <-timer.C:
	case <-ctx.Done():
		if !errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
			return context.Cause(ctx)
		}
	}
	d.remember(opening.network)
	return masque.ErrReopenLx
}

// waitLarge is O5: whether WARP has begun to measure the path with a large
// datagram, which came through the carrier.
func (c *movableConnLx) waitLarge(ctx context.Context, timeout time.Duration) bool {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-c.large:
	case <-timer.C:
	case <-ctx.Done():
	case <-c.closed:
	}
	return isClosedLx(c.large)
}

// ask repeats the question until its answer, for the time of ctx, from one
// socket: a new local port is a new address for the server (O8). The answer
// counts when the last datagram before it that could hold one came to the
// direct line (O7); otherwise the next question decides. An error is the end of
// the connection, or errSilentMoveLx: the line has brought nothing for too long.
func (q *pathQuestionLx) ask(ctx context.Context, conn *movableConnLx, stream transportHTTP.DatagramStream) (answered bool, err error) {
	for ctx.Err() == nil {
		if conn.watch.Load().wentSilent(conn.boundAt, conn.silentTime()) {
			return false, errSilentMoveLx
		}
		err = stream.SendDatagram(q.datagram)
		if errors.Is(err, transportHTTP.ErrDatagramUnsupported) || err != nil && isClosedLx(conn.closed) {
			return false, err // a read below does not see the end of the connection
		}
		answerCtx, cancel := context.WithTimeout(ctx, pathQuestionIntervalLx)
		for {
			var datagram []byte
			datagram, err = stream.ReceiveDatagram(answerCtx)
			if err != nil {
				break
			}
			if q.isAnswer(datagram) && conn.lastDirect.Load() {
				cancel()
				return true, nil
			}
		}
		isBroken := answerCtx.Err() == nil
		cancel()
		if isBroken {
			return false, err
		}
	}
	return false, nil
}
