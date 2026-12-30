package masque

import (
	"errors"
	"sync/atomic"
	"time"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
)

// lx: SPEC 221 — a connection cuts the pause between two attempts to open the
// tunnel. The pauses grow to a minute, and nothing told the loop that the phone
// is in use again and its network is back.

// pauseCutAfterLx is how long after a failed attempt a connection may start the
// next one. Shorter pauses are not touched.
const pauseCutAfterLx = 5 * time.Second

type pauseLx struct {
	running atomic.Bool // readable without the lock: every connection asks
	since   time.Time   // guarded by Client.access
}

// pauseBeganLx is the end of an attempt, under Client.access.
func (c *Client) pauseBeganLx() {
	c.lxPause.since = time.Now()
	c.lxPause.running.Store(true)
}

// CutPauseLx begins the next attempt at once if the last one has failed and
// pauseCutAfterLx has passed. A wait that follows it waits for that attempt. The
// pauses go on growing from where they were. A refused registration keeps its
// pause: the server has answered, the network is not to blame.
func (c *Client) CutPauseLx() {
	if !c.lxPause.running.Load() {
		return
	}
	c.access.Lock()
	if !c.lxPause.running.Load() || c.suspended || c.lastError == nil ||
		errors.Is(c.lastError, transportHTTP.ErrRegistrationRefusedLx) || time.Since(c.lxPause.since) < pauseCutAfterLx {
		c.access.Unlock()
		return
	}
	c.lxPause.running.Store(false)
	c.lastError = nil // as Resume and RestartSession do: the waits go by it
	c.notifyStateLocked()
	c.access.Unlock()
	c.logger.Debug("a connection is waiting, the next attempt begins before the end of the pause")
}
