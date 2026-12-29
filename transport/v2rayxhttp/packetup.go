package v2rayxhttp

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

// lx: SPEC 141 — packet-up upload pipeline.
//
// Xray's packet-up client (transport/internet/splithttp/dialer.go) does not
// wait for an upload POST's response before sending the next one: writes are
// batched through a bounded pipe sized by sc_max_each_post_bytes, the next POST
// starts as soon as the previous request body has been written
// (httptrace.WroteRequest), and responses are collected in the background. The
// server reorders packets by seq (upload_queue.go, window
// sc_max_buffered_posts, default 30). Until this task every Write here was one
// POST whose response was awaited inline, so a stream uploaded one write per
// round trip (issue #58).
var (
	// packetUpMaxInflight caps the upload POSTs of one stream whose response is
	// still outstanding — the bound on buffered payloads (each is held for the
	// GetBody replay until its response ends) and on how far ahead of the
	// server's reorder window the client runs. Variable: tests shrink it.
	packetUpMaxInflight = 16
	// packetUpMinRate scales one POST's timeout with its payload
	// (packetUpPostTimeout + len/packetUpMinRate): a batched post is up to
	// sc_max_each_post_bytes, and a flat bound sized for a probe would fail a
	// healthy slow uplink on a full post. A wedged connection still costs one
	// bounded post, proportional to what was committed to it.
	packetUpMinRate = 16 * 1024 // bytes per second
	// packetUpCloseTimeout, packetUpCloseRate and packetUpCloseLimit bound how
	// long a closed conn keeps delivering what Write accepted before Close:
	// the timeout plus the undelivered bytes at the rate, at most the limit
	// (see Close). Variables: tests shrink them.
	packetUpCloseTimeout = 3 * time.Second
	packetUpCloseRate    = 128 * 1024 // bytes per second
	packetUpCloseLimit   = 15 * time.Second
	// packetUpCloseGrace is how long after Close the download is kept open for
	// the uploads to reach the server first.
	packetUpCloseGrace = 200 * time.Millisecond
)

// packetConn implements packet-up: download is a GET response body, uploads
// are sequenced POSTs to "<path>/<sessionId>/<seq>" issued by uploadLoop from
// a bounded batch buffer.
//
// The reader is late-bound: dialPacketUp hands the conn up before the download
// response exists (see the deadlock note there), so Read waits on `created`
// until the RoundTrip goroutine binds either a body or an error.
type packetConn struct {
	lateReader
	ctx    context.Context
	client *Client
	// xmux is the pooled connection carrying every upload POST of this stream;
	// released when the conn closes.
	xmux       *xmuxRelease
	sessionID  string
	serverAddr M.Socksaddr

	// access guards the upload state below; cond is signalled on every change
	// of pending / closed / uploadErr (Write, uploadLoop, Close, abort).
	access sync.Mutex
	cond   *sync.Cond
	// pending is the batch buffer: bytes written but not yet taken by
	// uploadLoop. Never longer than maxPost — Write blocks on a full buffer.
	pending []byte
	// maxPost is this stream's sc_max_each_post_bytes draw (one per conn, as
	// in Xray): the batch bound and the split size of a large write.
	maxPost int
	// uploadErr is sticky: the first failed POST, a failed download raise, or
	// the dead conn context. Every later Write (and a Read woken by the
	// teardown) returns it.
	uploadErr error
	// uploadOver: uploadErr came from a server that has ended the session, the
	// download is still being read (lx: SPEC 216, see abort).
	uploadOver bool
	seq        uint64
	lastPost   time.Time
	closed     bool
	closeOnce  sync.Once
	// undelivered is the payload taken from pending whose POST has not ended:
	// what Close still owes the server besides pending itself.
	undelivered int
	// draining marks a closed conn that is still delivering its uploads: a new
	// Read is refused even while the download is kept open for the server's sake.
	draining atomic.Bool
	// downloadClosed marks the download as closed by us ahead of the uploads:
	// its end is then no failure of the stream (fail).
	downloadClosed atomic.Bool
	// inflight is the semaphore of POSTs whose response is outstanding.
	inflight chan struct{}
	// loopDone closes when uploadLoop has exited; posts counts the POST
	// goroutines. Close and fail wait on both before releasing the pooled
	// connection, so a release never races a request on it.
	loopDone chan struct{}
	posts    sync.WaitGroup

	// cancel kills the conn-scoped request context (lx: SPEC 072): the pending
	// download RoundTrip and any in-flight upload POST die with the conn.
	cancel context.CancelFunc
	// cancelDownload kills the download request alone (closeDownload).
	cancelDownload context.CancelFunc
}

func newPacketConn(ctx context.Context, client *Client, sessionID string, serverAddr M.Socksaddr, xmux *xmuxRelease) *packetConn {
	maxPost := client.meta.scMaxEachPostBytes.rand()
	if maxPost <= 0 {
		maxPost = 1000000
	}
	maxInflight := packetUpMaxInflight
	if client.httpVersion == httpVersion11 || maxInflight < 1 {
		// lx: SPEC 104 — HTTP/1.1 upload POSTs stay on one keep-alive
		// connection; net/http cannot pipeline, a second concurrent POST would
		// open a second connection. Batching still applies.
		maxInflight = 1
	}
	conn := &packetConn{
		ctx:        ctx,
		client:     client,
		xmux:       xmux,
		sessionID:  sessionID,
		serverAddr: serverAddr,
		maxPost:    maxPost,
		inflight:   make(chan struct{}, maxInflight),
		loopDone:   make(chan struct{}),
	}
	conn.cond = sync.NewCond(&conn.access)
	conn.lateReader.init(xmux)
	// A conn context that dies from above (transport closed) must wake a Write
	// or the loop parked on cond; Close and abort broadcast themselves. Under
	// the lock: a broadcast between the waiter's ctx check and its Wait would
	// be lost, and nothing else would wake it.
	context.AfterFunc(ctx, func() {
		conn.end()
		conn.access.Lock()
		defer conn.access.Unlock()
		conn.cond.Broadcast()
	})
	go conn.uploadLoop()
	return conn
}

// fail marks the download raise failed; see streamConn.fail (lx: SPEC 072).
// The upload side learns it through uploadErr (a Write after a dead raise
// returns the cause, not a timeout), cancelling the conn context fails the
// in-flight posts instantly, and the pooled connection is released once the
// loop and the posts are gone.
func (c *packetConn) fail(err error) {
	c.setupReader(nil, err)
	if c.downloadClosed.Load() {
		return // our own closeDownload: the uploads go on, drain releases
	}
	c.access.Lock()
	if c.uploadErr == nil {
		c.uploadErr = err
	}
	c.access.Unlock()
	c.cond.Broadcast()
	if c.cancel != nil {
		c.cancel()
	}
	c.releaseWhenIdle()
}

// releaseWhenIdle returns the pooled connection once no request of this conn
// can still be on it: the upload loop has exited and every POST goroutine has
// returned (the conn context is cancelled by the callers, so they return
// promptly). Idempotent through xmuxRelease.
func (c *packetConn) releaseWhenIdle() {
	<-c.loopDone
	c.posts.Wait()
	c.xmux.release()
}

// Read reads the body right into the caller's buffer, in the caller's
// goroutine: a goroutine in between costs half again the CPU per byte and 13 %
// of the speed on a router (SPEC 141 §2).
func (c *packetConn) Read(b []byte) (int, error) {
	if c.draining.Load() {
		return 0, net.ErrClosed
	}
	n, err := c.lateReader.Read(b)
	if err != nil && err != io.EOF && !c.readDeadline.isExpired() {
		err = c.uploadCause(err)
		if c.draining.Load() {
			err = net.ErrClosed
		}
	}
	return n, err
}

// uploadCause is the error a Read reports when the download died: the failed
// POST when an upload failure tore the stream down (abort cancelled the conn
// context, so the download side reports a cancellation that is only the
// consequence), otherwise the read error itself. After our own Close the read
// error stands.
func (c *packetConn) uploadCause(readErr error) error {
	c.access.Lock()
	defer c.access.Unlock()
	if c.uploadErr != nil && !c.closed {
		return c.uploadErr
	}
	return readErr
}

// Write appends to the batch buffer and returns; uploadLoop turns the buffer
// into sequenced POSTs. A write larger than the buffer is delivered in
// maxPost-sized pieces as the loop drains it; a full buffer blocks the caller
// until the loop takes it (back-pressure), a dead conn fails it.
func (c *packetConn) Write(b []byte) (int, error) {
	c.access.Lock()
	defer c.access.Unlock()
	written := 0
	for written < len(b) {
		if c.closed {
			return written, net.ErrClosed
		}
		if c.uploadErr != nil {
			if c.uploadOver {
				// lx: SPEC 216 — not before the answer has been read, see awaitEnd.
				c.access.Unlock()
				<-c.ended
				c.access.Lock()
				if c.closed {
					return written, net.ErrClosed
				}
			}
			return written, c.uploadErr
		}
		if err := c.ctx.Err(); err != nil {
			return written, err
		}
		room := c.maxPost - len(c.pending)
		if room <= 0 {
			c.cond.Wait()
			continue
		}
		n := min(room, len(b)-written)
		c.pending = append(c.pending, b[written:written+n]...)
		written += n
		c.cond.Broadcast()
	}
	return written, nil
}

// uploadLoop drains the batch buffer into sequenced POSTs. Each post is
// issued in its own goroutine; the loop moves on to the next batch once the
// request body has been written (httptrace.WroteRequest — the order on the
// wire is the seq order) or the post ended, whichever first, and holds at
// packetUpMaxInflight outstanding responses. On HTTP/1.1 (one slot) it waits
// for the response, as before. After Close it drains the buffer and exits.
func (c *packetConn) uploadLoop() {
	defer close(c.loopDone)
	for {
		c.access.Lock()
		for len(c.pending) == 0 && !c.closed && c.uploadErr == nil && c.ctx.Err() == nil {
			c.cond.Wait()
		}
		if len(c.pending) == 0 || c.uploadErr != nil || c.ctx.Err() != nil {
			c.access.Unlock()
			return
		}
		payload := c.pending
		c.pending = nil
		c.undelivered += len(payload)
		seq := c.seq
		c.seq++
		// Throttle: enforce the minimum inter-post interval since the last post.
		wait := c.nextPostDelay()
		c.access.Unlock()
		c.cond.Broadcast() // the buffer has room again

		if wait > 0 {
			timer := time.NewTimer(wait)
			select {
			case <-c.ctx.Done():
				timer.Stop()
				c.abort(c.ctx.Err(), false)
				return
			case <-timer.C:
			}
		}
		select {
		case c.inflight <- struct{}{}:
		case <-c.ctx.Done():
			c.abort(c.ctx.Err(), false)
			return
		}
		wrote := make(chan struct{})
		done := make(chan struct{})
		c.posts.Add(1)
		go c.post(seq, payload, wrote, done)
		if cap(c.inflight) == 1 {
			wrote = nil // HTTP/1.1: the next post waits for this response
		}
		select {
		case <-wrote:
		case <-done:
		case <-c.ctx.Done():
			c.abort(c.ctx.Err(), false)
			return
		}
	}
}

// post sends one sequenced upload POST and validates its response. wrote is
// closed when the request body has been written; done when the post ended.
func (c *packetConn) post(seq uint64, payload []byte, wrote, done chan struct{}) {
	defer c.posts.Done()
	defer close(done)
	defer func() { <-c.inflight }()
	defer func() {
		c.access.Lock()
		c.undelivered -= len(payload)
		c.access.Unlock()
	}()

	// lx: SPEC 072 — one post is one bounded HTTP exchange: posts ride the
	// conn-scoped context (they must not die with the dial context), so the
	// bound has to be their own. Without it a wedged pooled connection blocks
	// the loop — and, through the full batch buffer, the WG send path behind
	// it — indefinitely. The bound grows with the payload (packetUpMinRate).
	timeout := packetUpPostTimeout + time.Duration(len(payload))*time.Second/time.Duration(packetUpMinRate)
	postCtx, postCancel := context.WithTimeout(c.ctx, timeout)
	defer postCancel()
	var wroteOnce sync.Once
	postCtx = httptrace.WithClientTrace(postCtx, &httptrace.ClientTrace{
		WroteRequest: func(httptrace.WroteRequestInfo) {
			wroteOnce.Do(func() { close(wrote) })
		},
	})
	request := c.client.newRequest(postCtx, c.client.meta.uplinkHTTPMethod, c.sessionID, strconv.FormatUint(seq, 10), nil)
	c.client.applyUplinkData(request, payload)

	// lx: 059 — every upload POST rides this stream's pooled connection and counts
	// against its h_max_request_times. packet-up issues one request per batch, so
	// counting streams instead of requests here would let the connection outlive
	// the limit the server was told about.
	response, err := c.xmux.exchange(request)
	if err != nil {
		c.abort(err, false)
		return
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		over := sessionOverStatus(response.StatusCode)
		first := c.abort(E.New("v2ray-xhttp: unexpected upload status: ", response.Status), over)
		// lx: SPEC 216 — every POST in flight gets the answer of an ended session:
		// 409 says nothing about the connection, 500 counts once.
		if !over || first && response.StatusCode != http.StatusConflict {
			c.xmux.noteFailure()
		}
		return
	}
	drainAndClose(response.Body)
	// lx: SPEC 076 — a drained 200 upload POST is genuine data flow: reset the
	// pooled connection's failure streak and the manager backoff.
	c.xmux.noteSuccess()
}

// sessionOverStatus reports whether an upload status means that the server has
// ended the session rather than lost a packet. lx: SPEC 216 — Xray answers 500 to
// a packet for a closed upload queue (hub.go; 409 is its answer in stream-up),
// other servers answer 409.
func sessionOverStatus(status int) bool {
	return status == http.StatusConflict || status == http.StatusInternalServerError
}

// abort records the first upload failure and tears the stream down: a lost
// packet leaves a hole in the server's reorder queue, nothing after it is
// delivered, so the consumer must learn now — through Write (uploadErr) and
// through Read (the download is closed under the local-teardown gate, so the
// breaker counts the one failure roundTrip already noted, not a second one
// for the body we closed). After our own Close it ends the drain: nothing past
// the hole can be delivered.
//
// lx: SPEC 216 — with sessionOver there is no hole: the server has what it wanted
// and may still be sending the answer. The download is read to its end, or until
// it has been silent for endLimit; the Writes wait for the same. It reports
// whether this was the first failure.
func (c *packetConn) abort(err error, sessionOver bool) bool {
	c.access.Lock()
	if c.uploadErr != nil {
		c.access.Unlock()
		c.cond.Broadcast()
		return false
	}
	c.uploadErr = err
	c.uploadOver = sessionOver && !c.closed
	over := c.uploadOver
	if over {
		c.pending = nil // nobody takes it
	}
	c.access.Unlock()
	c.cond.Broadcast()
	if over {
		go func() {
			if !c.awaitEnd(nil) {
				c.closeFailed()
			}
		}()
	} else {
		c.closeFailed()
	}
	return true
}

// closeFailed ends the download and the requests of a stream whose upload failed.
func (c *packetConn) closeFailed() {
	c.breaker.localClosed.Store(true)
	c.closeReader()
	if c.cancel != nil {
		c.cancel()
	}
}

// nextPostDelay returns how long to wait before the next post to honor
// sc_min_posts_interval_ms, updating lastPost to the projected post time. Caller
// must hold c.access.
func (c *packetConn) nextPostDelay() time.Duration {
	interval := time.Duration(c.client.meta.scMinPostsIntervalMs.rand()) * time.Millisecond
	now := timeNow()
	if c.lastPost.IsZero() || interval <= 0 {
		c.lastPost = now
		return 0
	}
	earliest := c.lastPost.Add(interval)
	if earliest.After(now) {
		c.lastPost = earliest
		return earliest.Sub(now)
	}
	c.lastPost = now
	return 0
}

// Close refuses further reads and writes and returns without waiting for the
// server. Write has accepted bytes the server may not have yet, so with any of
// them undelivered the rest is sent in the background: the loop drains the
// buffer, the outstanding POSTs get their responses, bounded by
// packetUpCloseTimeout and its neighbours; a failed POST or a dead transport
// ends it at once. With nothing undelivered the teardown is immediate.
//
// The download is closed when the uploads are delivered, packetUpCloseGrace
// after Close at the latest. An Xray server drops the session together with
// the packets queued in it as soon as the download GET ends, hence the head
// start; a Read blocked in the body can be released only by closing it, and the
// WG bind waits for its readers on every network change, hence the short bound.
// What reaches the server after that is lost, as with Xray's own client, which
// closes the download right away. Known dead, the transport gets no head start.
func (c *packetConn) Close() error {
	var err error
	c.closeOnce.Do(func() {
		c.breaker.localClosed.Store(true) // lx: SPEC 076 — before closing the reader
		c.readDeadline.stop()
		c.access.Lock()
		c.closed = true
		undelivered := len(c.pending) + c.undelivered
		drain := undelivered > 0 && c.uploadErr == nil && c.ctx.Err() == nil
		if drain {
			c.draining.Store(true)
		}
		c.access.Unlock()
		c.cond.Broadcast()
		if !drain {
			err = c.teardown()
			return
		}
		timeout := min(packetUpCloseTimeout+time.Duration(undelivered)*time.Second/time.Duration(packetUpCloseRate), packetUpCloseLimit)
		if c.xmux.dead() {
			c.closeDownload()
		}
		go c.drain(timeout)
	})
	return err
}

// drain waits until everything Write accepted is delivered, or until it cannot
// be: a failed POST and a dead transport cancel the conn context, the timeout
// does the same here.
func (c *packetConn) drain(timeout time.Duration) {
	delivered := make(chan struct{})
	go func() {
		<-c.loopDone
		c.posts.Wait()
		close(delivered)
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	grace := time.NewTimer(packetUpCloseGrace)
	defer grace.Stop()
	for waiting := true; waiting; {
		select {
		case <-grace.C:
			c.closeDownload()
			continue
		case <-delivered:
		case <-timer.C:
		case <-c.ctx.Done():
		}
		waiting = false
	}
	c.teardown()
}

// closeDownload ends the download alone, bound or still pending, and with it a
// blocked Read; the uploads keep the conn context.
func (c *packetConn) closeDownload() {
	c.downloadClosed.Store(true)
	c.closeReader()
	if c.cancelDownload != nil {
		c.cancelDownload()
	}
}

// teardown closes the download, kills the conn-scoped request context and
// releases the pooled connection. The reader is late-bound: a conn closed
// before the download response arrived has nothing to close — the cancel
// aborts the pending RoundTrip (lx: SPEC 072; it used to lean on the dial
// context, which an unbounded dial context never fires).
func (c *packetConn) teardown() error {
	err := c.closeReader()
	if c.cancel != nil {
		c.cancel()
	}
	// lx: 059 — release the pooled connection last, once nothing reads it and
	// no further upload POST can be issued (the loop has exited, the posts
	// are cancelled and gone).
	c.releaseWhenIdle()
	return err
}

func (c *packetConn) LocalAddr() net.Addr  { return M.Socksaddr{} }
func (c *packetConn) RemoteAddr() net.Addr { return c.serverAddr }

// lx: 050 — read deadlines are real now that the reader is late-bound (an
// unbound reader could otherwise stall Read forever). Writes land in the batch
// buffer; the posts behind it are individual HTTP requests each bounded by
// packetUpPostTimeout (lx: SPEC 072), so a write deadline has nothing to arm
// against and stays unsupported, as before.
func (c *packetConn) SetDeadline(t time.Time) error      { return c.readDeadline.set(t) }
func (c *packetConn) SetReadDeadline(t time.Time) error  { return c.readDeadline.set(t) }
func (c *packetConn) SetWriteDeadline(t time.Time) error { return os.ErrInvalid }

// NeedAdditionalReadDeadline: the read deadline is one-shot, as in streamConn.
func (c *packetConn) NeedAdditionalReadDeadline() bool { return true }
