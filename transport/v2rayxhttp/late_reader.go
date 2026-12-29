package v2rayxhttp

import (
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	C "github.com/sagernet/sing-box/constant"
)

// uploadEndLimit is how long the download may stay silent after the server has
// ended the upload side of the session (lx: SPEC 216).
const uploadEndLimit = C.TCPTimeout

// lateReader is the download half shared by the conns of all modes: a response
// body bound after the conn was handed up, its one-shot read deadline and the
// breaker bookkeeping of its reads.
type lateReader struct {
	// breaker classifies read results and local teardown (lx: SPEC 076).
	breaker connBreaker
	// created closes once reader or readerErr is set; the RoundTrip goroutine
	// is the only one to do so.
	created   chan struct{}
	reader    io.ReadCloser
	readerErr error
	// closed is set once the body is to be closed, bound or not (closeReader).
	closed atomic.Bool
	// lx: 050 — a late-bound reader makes a read deadline mandatory: until the
	// response arrives there is no reader to close, so a stalled Read could only
	// be released here.
	readDeadline *readDeadline

	// lx: SPEC 216 — ended closes when nothing more can be read: Read has
	// returned its error, the raise failed, or the body was closed by us.
	// awaitEnd waits for it, at most endLimit without a new byte: awaited makes
	// Read note the time of the data in lastData (since born).
	ended    chan struct{}
	endOnce  sync.Once
	endLimit time.Duration
	awaited  atomic.Bool
	lastData atomic.Int64
	born     time.Time
}

func (r *lateReader) init(xmux *xmuxRelease) {
	r.breaker.xmux = xmux
	r.created = make(chan struct{})
	r.ended = make(chan struct{})
	r.endLimit = uploadEndLimit
	r.born = time.Now()
	// lx: 050 — an expired read deadline must also close an already-bound reader,
	// otherwise Read stays blocked inside reader.Read.
	r.readDeadline = newReadDeadline(func() {
		r.breaker.localClosed.Store(true) // lx: SPEC 076 — our teardown, not a remote failure
		r.closeReader()
	})
}

func (r *lateReader) end() {
	r.endOnce.Do(func() { close(r.ended) })
}

// awaitEnd waits until the download has been read to its end and reports whether
// it has. It gives up after endLimit without a new byte, or when stop closes.
//
// lx: SPEC 216 — the server may finish with the upload before the client does: a
// site answers "403" in the middle of a large request and closes. The answer is
// still on its way then, and the relay above closes both directions on the first
// Write error, so that error has to wait for the answer.
func (r *lateReader) awaitEnd(stop <-chan struct{}) bool {
	start := time.Since(r.born)
	r.awaited.Store(true)
	timer := time.NewTimer(r.endLimit)
	defer timer.Stop()
	for {
		select {
		case <-r.ended:
			return true
		case <-stop:
			return false
		case <-timer.C:
			silent := time.Since(r.born) - max(start, time.Duration(r.lastData.Load()))
			if silent >= r.endLimit {
				return false
			}
			timer.Reset(r.endLimit - silent)
		}
	}
}

// setupReader binds the download body (or the error that replaces it) and
// releases readers blocked in Read.
func (r *lateReader) setupReader(reader io.ReadCloser, err error) {
	r.reader = reader
	r.readerErr = hideTransportError(err) // lx: SPEC 082, 104
	close(r.created)
	if err != nil {
		r.end()
	}
	// closeReader may have come while there was nothing to close. It sets closed
	// and then looks at created, here it is the other way round: no gap.
	if reader != nil && r.closed.Load() {
		reader.Close()
	}
}

// closeReader closes the body; one that is not bound yet is closed when it is.
// The caller also cancels the request context: that aborts a pending RoundTrip.
func (r *lateReader) closeReader() error {
	r.closed.Store(true)
	r.end()
	select {
	case <-r.created:
		if r.reader != nil {
			return r.reader.Close()
		}
	default:
	}
	return nil
}

func (r *lateReader) Read(b []byte) (int, error) {
	// Always synchronise on created before touching reader/readerErr: the RoundTrip
	// goroutine writes them before close(created), so the receive is the happens-
	// before edge (SPEC 022 #7).
	//
	// lx: 050 — also wait on the read deadline: until RoundTrip binds the reader
	// there is nothing to close, so an expired deadline can only be observed here.
	select {
	case <-r.created:
	case <-r.readDeadline.dead:
	}
	// An expired deadline is final, whatever became ready along with it.
	if r.readDeadline.isExpired() {
		return 0, os.ErrDeadlineExceeded
	}
	if r.readerErr != nil {
		return 0, r.readerErr
	}
	n, err := r.reader.Read(b)
	r.breaker.noteRead(err) // lx: SPEC 076
	if n > 0 {
		if r.awaited.Load() {
			r.lastData.Store(int64(time.Since(r.born)))
		}
		if err == io.EOF {
			// lx: SPEC 216 — the end goes out on its own: a Write parked in
			// awaitEnd must not return before the caller is done with these bytes.
			err = nil
		}
	} else if err != nil {
		r.end()
	}
	return n, r.breaker.outboundErr(hideTransportError(err), r.readDeadline) // lx: SPEC 082, 094, 104 — after noteRead: the breaker classifies the raw error
}
