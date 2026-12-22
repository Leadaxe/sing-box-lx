package v2rayxhttp

import (
	"io"
	"os"
	"sync/atomic"
)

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
}

func (r *lateReader) init(xmux *xmuxRelease) {
	r.breaker.xmux = xmux
	r.created = make(chan struct{})
	// lx: 050 — an expired read deadline must also close an already-bound reader,
	// otherwise Read stays blocked inside reader.Read.
	r.readDeadline = newReadDeadline(func() {
		r.breaker.localClosed.Store(true) // lx: SPEC 076 — our teardown, not a remote failure
		r.closeReader()
	})
}

// setupReader binds the download body (or the error that replaces it) and
// releases readers blocked in Read.
func (r *lateReader) setupReader(reader io.ReadCloser, err error) {
	r.reader = reader
	r.readerErr = hideTransportError(err) // lx: SPEC 082, 104
	close(r.created)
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
	r.breaker.noteRead(err)                                                  // lx: SPEC 076
	return n, r.breaker.outboundErr(hideTransportError(err), r.readDeadline) // lx: SPEC 082, 094, 104 — after noteRead: the breaker classifies the raw error
}
