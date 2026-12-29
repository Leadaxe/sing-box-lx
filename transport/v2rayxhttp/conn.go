package v2rayxhttp

import (
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

// packetUpPostTimeout bounds one packet-up upload POST (lx: SPEC 072). Posts
// ride the conn-scoped context (see dialPacketUp), not the dial context, so
// without an own bound a wedged pooled connection would block a Write — and
// the WG send path behind it — forever. One post is one HTTP exchange; the
// probe budget C.TCPTimeout is the same ceiling the WG bind dial uses.
// Variable, not const: tests shrink it.
var packetUpPostTimeout = C.TCPTimeout

// errUploadStreamEnded is what a stream-up Write reports once the server has
// ended the upload response (lx: SPEC 142).
var errUploadStreamEnded = E.New("v2ray-xhttp: upload stream ended by server")

// transportContext is the transport-lifetime context conn-scoped request
// contexts derive from (lx: SPEC 072). NewClient always sets c.ctx; the
// Background fallback keeps literal-constructed clients (tests) valid.
func (c *Client) transportContext() context.Context {
	if c.ctx != nil {
		return c.ctx
	}
	return context.Background()
}

// applyGRPCHeader sets the streamed-body Content-Type that Xray sends on
// stream-one/stream-up requests (FillStreamRequest in
// transport/internet/splithttp/config.go), so that the request looks like an
// Xray client's. Opt out with no_grpc_header, matching Xray's NoGRPCHeader.
func (c *Client) applyGRPCHeader(request *http.Request) {
	if c.noGRPCHeader || request.Body == nil {
		return
	}
	request.Header.Set("Content-Type", "application/grpc")
}

// lx: SPEC 077 — the dial-context contract of the streamed modes.
//
// DialContext hands a stream-one/stream-up conn up only once the upload stream
// is RAISED: the HTTP layer has adopted the request body — called Read on the
// upload pipe, which means the pooled connection is up, the stream is open and
// writes will be drained. The download response is NOT awaited: an Xray server
// withholds it until the first uplink bytes (SPEC 061), so waiting for it here
// would deadlock the dial. Until the raise the dial context bounds everything
// (the pooled connection's TCP/TLS dial, the stream slot, the header write);
// after DialContext returns the dial context has no effect on the conn — the
// net.Dialer contract every other transport keeps. Field case: the DNS
// transport pool (dns/transport/conn_pool.go, upstream) cancels its dial
// context the moment dial returns, and the former SPEC 050 guard — armed on
// that context until the download response, which stream-one only sends after
// the first write — tore every such conn down with "context canceled" before
// the first query left the pipe.
//
// adoptedBody is the request body handed to the HTTP layer: the first Read CALL
// closes `adopted`. The call, not its return — x/net http2 issues that Read
// right after the request headers and it blocks on the pipe until the caller's
// first Write, so waiting for it to return would revive the 061 deadlock in a
// new form.
type adoptedBody struct {
	*io.PipeReader
	once    sync.Once
	adopted chan struct{}
}

func newAdoptedBody(reader *io.PipeReader) *adoptedBody {
	return &adoptedBody{PipeReader: reader, adopted: make(chan struct{})}
}

func (b *adoptedBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.adopted) })
	return b.PipeReader.Read(p)
}

// awaitRaise parks the dial until the upload body is adopted, the raise settles
// (`created` closes on a bound download body AND on a failed raise — raiseErr
// tells which), an upload-side failure is reported, or the dial context ends.
// A raise that lands together with the cancel still wins: the conn is usable,
// and failing it would only make the caller redial the same node.
func awaitRaise(ctx context.Context, adopted, created <-chan struct{}, uploadFailed <-chan error, raiseErr func() error) error {
	select {
	case <-adopted:
		return nil
	case <-created:
		return raiseErr()
	case err := <-uploadFailed:
		return err
	case <-ctx.Done():
		select {
		case <-adopted:
			return nil
		case <-created:
			return raiseErr()
		default:
			return ctx.Err()
		}
	}
}

// abortRaise tears down a dial that did not produce a usable conn: the upload
// pipe is broken from the READ half so the parked http2 body Read (and any
// writer) sees the cause rather than a bare ErrClosedPipe, the conn context is
// cancelled so the pending RoundTrip cannot leak, and the pooled connection is
// released. Every step is idempotent — on a failed raise, fail() has already
// run them — and `created` is deliberately not touched: the RoundTrip
// goroutine is its only owner.
func abortRaise(upload *io.PipeReader, cancel context.CancelFunc, release *xmuxRelease, err error) {
	upload.CloseWithError(err)
	cancel()
	release.release()
}

// dialStreamOne opens a single bidirectional HTTP/2 stream: the request body is
// the upload direction, the response body is the download direction. With Reality
// it is also what "auto" resolves to (matching Xray).
//
// Unlike stream-up/packet-up, the request targets the BARE path with NO sessionId:
// Xray's splithttp server keys the stream-one (bidirectional) branch on an empty
// sessionId. Sending "<path>/<sessionId>" instead routes the server into the
// stream-down branch, which never pairs with a stream-up POST, so the response
// body carries non-VLESS bytes and the VLESS layer fails with "unknown version".
func (c *Client) dialStreamOne(ctx context.Context, xmuxClient *xmuxClient, release *xmuxRelease, trace *xhttpTrace) (net.Conn, error) {
	pipeReader, pipeWriter := io.Pipe()
	body := newAdoptedBody(pipeReader)
	// lx: SPEC 072 — the request rides a conn-scoped context under the TRANSPORT
	// lifetime, not the dial context. http2 binds the whole stream to the request
	// context, and a dial context is allowed to carry a deadline that outlives
	// the dial (the WG bind dials under C.TCPTimeout since SPEC 071): on the dial
	// context the deadline would abort the raised stream when it fires, cycling
	// every healthy detour conn at 15 s. The dial context bounds the raise only,
	// by parking the dial itself (lx: SPEC 077); conn teardown cancels connCtx
	// via Close/fail.
	connCtx, connCancel := context.WithCancel(sniffGuardRequestContext(ctx, trace.requestContext(c.transportContext()))) // lx: SPEC 139, 060 — the trace and the sniff guard attempt, not the dial's cancellation
	// stream-one carries a body, so it uses the configured upload method (default
	// POST); the empty sessionID keeps the request on the bare path.
	request := c.newRequest(connCtx, c.meta.uplinkHTTPMethod, "", "", body)
	c.applyGRPCHeader(request)

	conn := newStreamConn(pipeReader, pipeWriter, c.serverAddr, release)
	conn.cancel = connCancel
	go func() {
		response, err := xmuxClient.roundTrip(request)
		trace.response(response, err) // lx: SPEC 139
		if err != nil {
			conn.fail(err)
			return
		}
		if response.StatusCode != http.StatusOK {
			response.Body.Close()
			conn.fail(E.New("v2ray-xhttp: unexpected status: ", response.Status))
			return
		}
		conn.setupReader(response.Body, nil)
	}()
	// lx: SPEC 077 — the conn leaves the dial raised or not at all.
	if err := awaitRaise(ctx, body.adopted, conn.created, nil, func() error { return conn.readerErr }); err != nil {
		abortRaise(pipeReader, connCancel, release, err)
		return nil, err
	}
	return conn, nil
}

// dialStreamUp opens a streamed POST for the upload direction and a separate GET
// whose response body is the download direction.
//
// Like packet-up, the download response is awaited asynchronously: an Xray
// server holds the stream-down response until the paired stream-up request has
// delivered bytes, so blocking on it here deadlocks the dial and the fronting
// proxy answers 504. See the note on dialPacketUp. lx: SPEC 002.
func (c *Client) dialStreamUp(ctx context.Context, sessionID string, xmuxClient *xmuxClient, release *xmuxRelease, trace *xhttpTrace) (net.Conn, error) {
	// lx: SPEC 072 — conn-scoped request context; see dialStreamOne.
	connCtx, connCancel := context.WithCancel(sniffGuardRequestContext(ctx, trace.requestContext(c.transportContext()))) // lx: SPEC 139, 060 — the trace and the sniff guard attempt, not the dial's cancellation
	// Download: GET response body (no seq — stream mode).
	downReq := c.newRequest(connCtx, http.MethodGet, sessionID, "", nil)

	// Upload: streamed body request using the configured upload method.
	pipeReader, pipeWriter := io.Pipe()
	body := newAdoptedBody(pipeReader)
	upReq := c.newRequest(connCtx, c.meta.uplinkHTTPMethod, sessionID, "", body)
	c.applyGRPCHeader(upReq)
	conn := newStreamConn(pipeReader, pipeWriter, c.serverAddr, release)
	conn.cancel = connCancel
	go func() {
		downResp, err := xmuxClient.roundTrip(downReq)
		trace.response(downResp, err) // lx: SPEC 139
		if err != nil {
			conn.fail(E.Cause(err, "open download"))
			return
		}
		if downResp.StatusCode != http.StatusOK {
			downResp.Body.Close()
			conn.fail(E.New("v2ray-xhttp: unexpected download status: ", downResp.Status))
			return
		}
		conn.setupReader(downResp.Body, nil)
	}()
	// lx: SPEC 077 — an upload raise that fails before adoption has no reader to
	// report to (the pipe is broken by uploadFailed, but nobody holds the conn
	// yet), so the dial listens for it directly.
	uploadFailed := make(chan error, 1)
	go func() {
		upResp, err := xmuxClient.roundTrip(upReq)
		if err != nil {
			conn.uploadBroken(err)
			uploadFailed <- err
			return
		}
		// lx: SPEC 142 — the upload response decides the upload stream, as the
		// download response decides the download: a refusal (an Xray server in
		// packet-up answers 400 to a POST without seq, 409 to a duplicate) or
		// the end of the response (the server keeps it open for the session's
		// life — hub.go — so its end is the end of the upload) breaks the pipe,
		// and Write reports it instead of parking until the deadline. Xray's
		// client closes the body on both (client.go OpenStream, uploadOnly).
		if upResp.StatusCode != http.StatusOK {
			upResp.Body.Close()
			err = E.New("v2ray-xhttp: unexpected upload status: ", upResp.Status)
			if upResp.StatusCode == http.StatusConflict {
				conn.uploadFailed(err) // lx: SPEC 216 — the session is over, the answer may still come
			} else {
				conn.uploadBroken(err)
			}
			uploadFailed <- err
			return
		}
		err = drainAndClose(upResp.Body)
		if conn.breaker.localClosed.Load() {
			return // our own Close ended it: the pipe is already closed as ours (SPEC 094)
		}
		if err != nil {
			// lx: SPEC 216 — torn off, not ended: no answer is to be expected.
			conn.uploadBroken(E.Cause(hideTransportError(err), "upload response"))
			return
		}
		conn.uploadFailed(errUploadStreamEnded)
	}()
	// lx: SPEC 077 — the raise this dial waits for is the UPLOAD body's
	// adoption; the download GET is not awaited (SPEC 061).
	if err := awaitRaise(ctx, body.adopted, conn.created, uploadFailed, func() error { return conn.readerErr }); err != nil {
		abortRaise(pipeReader, connCancel, release, err)
		return nil, err
	}
	return conn, nil
}

// dialPacketUp opens a GET download stream and sends uploads as sequenced POST
// packets, one HTTP request per batch of writes (packetConn).
//
// The download RoundTrip runs in a goroutine and the conn is handed up
// immediately, WITHOUT waiting for the response headers. Waiting for them
// deadlocks against an Xray server: it only has downlink bytes to send once the
// session has received an uplink packet, so it withholds the response until the
// first upload arrives — while we withheld the first upload until the response
// arrived. Neither side moves and the reverse proxy in front (nginx/CDN) kills
// the request, surfacing as "504 Gateway Timeout" after its upstream timeout.
// Wire-reproduced against a VK-CDN → nginx → Xray path, where the reference
// client (sing-box-extended) works: its OpenStream likewise returns as soon as
// the connection is established (httptrace GotConn) and processes the response
// asynchronously. lx: SPEC 002.
func (c *Client) dialPacketUp(ctx context.Context, sessionID string, xmuxClient *xmuxClient, release *xmuxRelease, trace *xhttpTrace) (net.Conn, error) {
	// lx: SPEC 072 — conn-scoped request context (see dialStreamOne); the
	// download GET and every upload POST ride it, and Close/fail cancel it. The
	// dial context is deliberately NOT waited on here (lx: SPEC 077 applies to
	// the streamed modes only): there is no upload pipe to adopt — uploads are
	// bounded POSTs of their own — and the download response is allowed to arrive
	// only after the first upload (see the deadlock note above), so it is no
	// raise precondition; a caller that cancels its dial abandons the conn and
	// tears everything down via Close.
	_ = ctx
	connCtx, connCancel := context.WithCancel(sniffGuardRequestContext(ctx, trace.requestContext(c.transportContext()))) // lx: SPEC 139, 060 — the trace and the sniff guard attempt, not the dial's cancellation
	// Download stream: GET with the session id but no seq (downlink).
	downCtx, downCancel := context.WithCancel(connCtx)
	downReq := c.newRequest(downCtx, http.MethodGet, sessionID, "", nil)
	conn := newPacketConn(connCtx, c, sessionID, c.serverAddr, release)
	conn.cancel = connCancel
	conn.cancelDownload = downCancel
	go func() {
		downResp, err := xmuxClient.roundTrip(downReq)
		trace.response(downResp, err) // lx: SPEC 139
		if err != nil {
			conn.fail(E.Cause(err, "open download"))
			return
		}
		if downResp.StatusCode != http.StatusOK {
			downResp.Body.Close()
			conn.fail(E.New("v2ray-xhttp: unexpected download status: ", downResp.Status))
			return
		}
		conn.setupReader(downResp.Body, nil)
	}()
	return conn, nil
}

// lx:begin 050 deadline-support (SPECS/TASKS/050)
//
// A streamed body is an io.Pipe: a Write blocks until the HTTP layer reads it.
// Since SPEC 077 the dial does not return before that reader exists, but a node
// can stop draining after the raise (dead peer behind a live front, exhausted
// h2 flow-control window) and park a Write just the same. io.Pipe has no
// deadlines of its own, but CloseWithError releases a pending Write instantly —
// so a deadline is a timer that closes the pipe with os.ErrDeadlineExceeded.
// Without this the blocked goroutine is unkillable and outlives box shutdown;
// see the task for the field evidence.
//
// The read side is a late-bound response body, so it cannot be closed before it
// exists. Read therefore waits on `dead` alongside `created`, and an expired
// read deadline closes `dead` rather than touching the reader.
// The pipe is broken from the READ half on purpose: io.Pipe hands a writer only
// ErrClosedPipe for an error set via PipeWriter.CloseWithError (writeCloseError
// prefers rerr, and werr suppresses it), so closing the write half would lose
// os.ErrDeadlineExceeded. Closing the read half sets rerr, which the blocked
// Write does surface.
type writeDeadline struct {
	access sync.Mutex
	reader *io.PipeReader
	timer  *time.Timer
	// broken closes once the pipe is broken for good, see streamConn.Write.
	broken    chan struct{}
	breakOnce sync.Once
}

// breakPipe fails the blocked Write and every later one with err at once.
func (d *writeDeadline) breakPipe(err error) {
	d.reader.CloseWithError(err)
	d.breakOnce.Do(func() { close(d.broken) })
}

// set arms (or re-arms) the write deadline. A zero time clears it; a time in the
// past fires immediately, matching net.Conn semantics.
func (d *writeDeadline) set(t time.Time) error {
	d.access.Lock()
	defer d.access.Unlock()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if t.IsZero() || d.reader == nil {
		return nil
	}
	if delay := time.Until(t); delay <= 0 {
		d.breakPipe(os.ErrDeadlineExceeded)
	} else {
		d.timer = time.AfterFunc(delay, func() {
			d.breakPipe(os.ErrDeadlineExceeded)
		})
	}
	return nil
}

// stop releases the timer; called from Close so an armed deadline cannot outlive
// the conn.
func (d *writeDeadline) stop() {
	d.access.Lock()
	defer d.access.Unlock()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

// readDeadline unblocks a pending Read by closing `dead`. Read observes it both
// while waiting for the late-bound reader and while blocked in reader.Read —
// the latter needs the reader closed too, which the owner does via onExpire.
type readDeadline struct {
	access   sync.Mutex
	dead     chan struct{}
	expired  bool
	timer    *time.Timer
	onExpire func()
}

func newReadDeadline(onExpire func()) *readDeadline {
	return &readDeadline{dead: make(chan struct{}), onExpire: onExpire}
}

func (d *readDeadline) set(t time.Time) error {
	d.access.Lock()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if t.IsZero() || d.expired {
		d.access.Unlock()
		return nil
	}
	var fire bool
	if delay := time.Until(t); delay <= 0 {
		fire = d.expireLocked()
	} else {
		d.timer = time.AfterFunc(delay, d.expire)
	}
	d.access.Unlock()
	// lx: SPEC 074 — onExpire runs OUTSIDE the lock. It closes the HTTP/2 response
	// body, which can block (h2 waits on its own machinery); holding `access`
	// across that call deadlocks every other user of this deadline — including
	// quic-go, which calls SetReadDeadline from Transport.Close on the very path
	// that is trying to expire. Observed live: a QUIC handshake over an xhttp hop
	// hung ~20-90 s with three goroutines stacked on this mutex.
	if fire {
		d.runOnExpire()
	}
	return nil
}

func (d *readDeadline) expire() {
	d.access.Lock()
	fire := d.expireLocked()
	d.access.Unlock()
	if fire {
		d.runOnExpire()
	}
}

// expireLocked marks the deadline expired and reports whether the caller now owns
// running onExpire (exactly once). The callback itself must run unlocked.
func (d *readDeadline) expireLocked() bool {
	if d.expired {
		return false
	}
	d.expired = true
	close(d.dead)
	return d.onExpire != nil
}

func (d *readDeadline) runOnExpire() {
	if d.onExpire != nil {
		d.onExpire()
	}
}

// isExpired reports whether the deadline has fired; dead is closed only by
// expireLocked, never by stop, so a stopped deadline reads as not expired.
func (d *readDeadline) isExpired() bool {
	select {
	case <-d.dead:
		return true
	default:
		return false
	}
}

func (d *readDeadline) stop() {
	d.access.Lock()
	defer d.access.Unlock()
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

// lx:end 050 deadline-support

// lx: SPEC 076 — per-conn breaker bookkeeping of a download body.
//
// localClosed marks teardown WE initiated (Close, expired read deadline): our
// own body-close wakes a blocked Read with an http2 "response body closed"
// error, and counting that as a remote failure would trip the breaker on
// perfectly healthy usage. It must be set BEFORE the reader is closed, so the
// woken Read already observes it.
type connBreaker struct {
	xmux        *xmuxRelease
	localClosed atomic.Bool
	readOK      atomic.Bool
}

// noteRead classifies one download-body read result for the pooled
// connection's breaker: the first successful read is the stream's proof of
// life (headers alone prove nothing — the field case behind SPEC 076 had
// 200-raises whose bodies died seconds later), a remote error counts against
// the connection. io.EOF (clean server finish) and local teardown are neutral.
func (b *connBreaker) noteRead(err error) {
	if err == nil {
		if !b.readOK.Swap(true) {
			b.xmux.noteSuccess()
		}
		return
	}
	if err != io.EOF && !b.localClosed.Load() {
		b.xmux.noteFailure()
	}
}

// outboundErr maps a read error for the caller. lx: SPEC 094 — our own
// Body.Close() (Close, expired read deadline) wakes a blocked Read with x/net's
// "http2: response body closed" (or net/http's "read on closed response
// body"); sing's IsClosedOrCanceled does not know those unexported sentinels,
// so the relay logged every normal teardown at ERROR. Under the localClosed
// gate the error becomes net.ErrClosed, or os.ErrDeadlineExceeded when it was
// the read deadline that closed the body (a timeout must stay a net.Error with
// Timeout() true for the callers that distinguish it, SPEC 050). io.EOF is
// left alone even under the gate: a clean server finish racing our Close is
// still a clean finish. Remote errors (StreamError) never see the gate armed
// and pass through untouched.
func (b *connBreaker) outboundErr(err error, deadline *readDeadline) error {
	if err == nil || err == io.EOF || !b.localClosed.Load() {
		return err
	}
	if deadline != nil && deadline.isExpired() {
		return os.ErrDeadlineExceeded
	}
	return net.ErrClosed
}

// streamConn is the conn of the streamed modes (stream-one, stream-up): the
// write side is the upload pipe, the read side a late-bound response body.
type streamConn struct {
	lateReader
	// xmux releases this stream's pooled connection when the conn closes.
	xmux       *xmuxRelease
	writer     *io.PipeWriter
	serverAddr M.Socksaddr
	closeOnce  sync.Once
	// lx: 050 — without it a blocked Write is unkillable.
	writeDeadline writeDeadline
	// cancel kills the conn-scoped request context (lx: SPEC 072); set by the
	// dial, invoked by Close and fail.
	cancel context.CancelFunc
}

func newStreamConn(reader *io.PipeReader, writer *io.PipeWriter, serverAddr M.Socksaddr, xmux *xmuxRelease) *streamConn {
	conn := &streamConn{
		xmux:       xmux,
		writer:     writer,
		serverAddr: serverAddr,
	}
	conn.lateReader.init(xmux)
	conn.writeDeadline.reader = reader
	conn.writeDeadline.broken = make(chan struct{})
	return conn
}

// fail marks the raise failed (lx: SPEC 072): it binds the error for readers
// AND breaks the upload pipe, so a Write blocked on (or arriving at) a pipe
// nobody will ever read surfaces the failure instead of hanging forever.
// Closing `created` alone is not enough: nothing wakes a parked pipe Write, and
// the field dump behind SPEC 072 is a VLESS handshake Write that hung 38
// minutes exactly that way. In stream-up it is the download that failed: the
// conn dies as a whole, VLESS can never read a response. Since SPEC 077 a
// raise that fails before adoption also fails the dial itself (awaitRaise
// reads the error bound here), but a raise can still fail after the conn was
// handed up — a pooled connection answering the upload late, a non-200 that
// arrives after the first write. The conn context and the pooled connection
// are released here too, because the error path has no guaranteed Close:
// sing-vmess early dials return the conn together with the write error and
// callers drop it.
func (c *streamConn) fail(err error) {
	c.setupReader(nil, err)
	c.uploadBroken(err)
	if c.cancel != nil {
		c.cancel()
	}
	c.xmux.release()
}

// uploadFailed breaks the upload pipe from the READ half, so the blocked
// writer surfaces the actual upload error — a write-half CloseWithError hands
// the writer a bare ErrClosedPipe (io.Pipe's writeCloseError prefers rerr and
// suppresses werr; see the writeDeadline note). lx: SPEC 072.
//
// This is the end of the upload alone: the writer gets the error once the
// download has been read (lx: SPEC 216, see Write).
func (c *streamConn) uploadFailed(err error) {
	c.writeDeadline.reader.CloseWithError(err)
}

// uploadBroken is uploadFailed for a failure that leaves nothing to wait for: the
// writer gets the error at once.
func (c *streamConn) uploadBroken(err error) {
	c.writeDeadline.breakPipe(err)
}

// Write returns the error of a finished upload only after the download has been
// read to its end (awaitEnd). A server that has answered ends the upload first:
// it closes the stream-up response, or the HTTP layer stops reading the body of a
// stream-one request whose response is complete, while the answer is still in
// the buffers here. lx: SPEC 216.
func (c *streamConn) Write(b []byte) (int, error) {
	n, err := c.writer.Write(b)
	if err != nil {
		c.awaitEnd(c.writeDeadline.broken)
	}
	return n, err
}

func (c *streamConn) Close() error {
	c.closeOnce.Do(func() {
		c.breaker.localClosed.Store(true) // lx: SPEC 076 — before closing the reader
		// lx: 050 — drop armed timers first so neither can fire on a closed conn.
		c.writeDeadline.stop()
		c.readDeadline.stop()
		c.writer.Close()
		c.closeReader()
		// lx: SPEC 072 — kill the conn-scoped request context so a pending or
		// live RoundTrip cannot outlive the conn.
		if c.cancel != nil {
			c.cancel()
		}
		// lx: 059 — release the pooled connection last, once nothing reads it.
		c.xmux.release()
	})
	return nil
}

func (c *streamConn) LocalAddr() net.Addr  { return M.Socksaddr{} }
func (c *streamConn) RemoteAddr() net.Addr { return c.serverAddr }

// lx: 050 — real deadlines (were os.ErrInvalid): a Write into an unread upload
// pipe is otherwise unkillable and survives box shutdown.
func (c *streamConn) SetDeadline(t time.Time) error {
	if err := c.readDeadline.set(t); err != nil {
		return err
	}
	return c.writeDeadline.set(t)
}

func (c *streamConn) SetReadDeadline(t time.Time) error  { return c.readDeadline.set(t) }
func (c *streamConn) SetWriteDeadline(t time.Time) error { return c.writeDeadline.set(t) }

// NeedAdditionalReadDeadline stays true even though SetReadDeadline now works:
// the read deadline here is one-shot (it closes the late-bound body to break a
// pending Read) and does not restore the conn for a later read, which is what
// net.Conn semantics and deadline.NewConn provide. The escape this task needs is
// on the write side, so keep the wrapper rather than claim semantics we lack.
func (c *streamConn) NeedAdditionalReadDeadline() bool { return true }

// byteReader is a one-shot reader over a byte slice used as a fixed-length
// request body for packet-up uploads.
type byteReader struct {
	data []byte
	off  int
}

func (r *byteReader) Read(p []byte) (int, error) {
	if r.off >= len(r.data) {
		return 0, io.EOF
	}
	n := copy(p, r.data[r.off:])
	r.off += n
	return n, nil
}
