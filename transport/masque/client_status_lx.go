package masque

// lx: SPEC 203 — the state of the tunnel for the status call of the
// masque-client endpoint. Everything here runs once per attempt or per call;
// the packet path is not touched.

import (
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
)

type failureLx struct {
	text string
	at   time.Time
}

// failuresLx outlives the attempts: upstream's Client.lastError is cleared at
// the start of each one.
type failuresLx struct {
	attempt atomic.Pointer[failureLx]
	http3   atomic.Pointer[failureLx]
}

func (f *failuresLx) attemptFailed(err error) {
	if err != nil {
		f.attempt.Store(&failureLx{err.Error(), time.Now()})
	}
}

func (f *failuresLx) http3Failed(failure *transportHTTP.HTTP3FailureLx) {
	if failure != nil {
		f.http3.Store(&failureLx{failure.Err.Error(), failure.At})
	}
}

// openFailedLx keeps the HTTP/3 half of an attempt that failed on every
// version: the error of the attempt names only the last one tried. An attempt
// cut by a pause or a network change says nothing about HTTP/3.
func (c *Client) openFailedLx() {
	c.access.Lock()
	interrupted := c.suspended || c.restarting || c.ctx.Err() != nil
	c.access.Unlock()
	if !interrupted {
		c.lxFailures.http3Failed(c.httpClient.HTTP3FailureLx())
	}
}

// StatusLx is a snapshot of the tunnel. It neither opens nor wakes it.
func (c *Client) StatusLx() adapter.MASQUEStatus {
	var status adapter.MASQUEStatus
	// Under the lock the current session cannot be replaced, so the record of
	// the opened tunnel is the record of this session.
	c.access.Lock()
	status.State = c.stateLocked()
	if status.State == adapter.EndpointStateUp {
		if open := c.lxTunnel.current.Load(); open != nil {
			status.Transport = open.vhttp
			status.ConnectedSince = open.at
		}
	}
	c.access.Unlock()
	if failure := c.lxFailures.attempt.Load(); failure != nil {
		status.LastError, status.LastErrorTime = failure.text, failure.at
	}
	if failure := c.lxFailures.http3.Load(); failure != nil {
		status.HTTP3Error, status.HTTP3ErrorTime = failure.text, failure.at
	}
	return status
}

func (c *Client) stateLocked() string {
	switch {
	case c.ctx.Err() != nil:
		return adapter.EndpointStateDown
	case c.suspended:
		return adapter.EndpointStateAsleep
	case c.restarting:
		return adapter.EndpointStateConnecting
	case c.current != nil:
		c.current.access.Lock()
		ready := c.current.ready
		c.current.access.Unlock()
		if ready && c.current.session.ctx.Err() == nil {
			return adapter.EndpointStateUp
		}
		return adapter.EndpointStateConnecting
	case c.lastError != nil:
		// The loop clears the error when it starts the next attempt.
		return adapter.EndpointStateDown
	default:
		return adapter.EndpointStateConnecting
	}
}
