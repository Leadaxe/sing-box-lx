package masque

// lx: SPEC 139 — what a connection test reports about the tunnel a dial goes
// through: when the current session was opened and on which HTTP version.

import (
	"io"
	"strings"
	"sync/atomic"
	"time"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
)

type tunnelOpenLx struct {
	at    time.Time
	vhttp string
}

type tunnelStateLx struct {
	current atomic.Pointer[tunnelOpenLx]
	started atomic.Bool // lx: SPEC 110 §15 — the loop is started, see MarkStartedLx
	// dropped is set while the loop pauses after a working session ended with
	// an error (lx: SPEC 110 §15, G10); guarded by Client.access.
	dropped bool
	// around is set when AroundOpen has opened the tunnel of the attempt (lx: SPEC
	// 204); the loop's alone.
	around bool
}

func (s *tunnelStateLx) opened(vhttp string) {
	s.current.Store(&tunnelOpenLx{at: time.Now(), vhttp: vhttp})
}

// tunnelOpenedLx records the opened tunnel, writes the journal line about its
// HTTP version (lx: SPEC 110) and tells the handler the version (lx: SPEC
// 196), once per session.
func (c *Client) tunnelOpenedLx(stream io.ReadWriteCloser) {
	vhttp, fallbacks := c.httpClient.TunnelVersionLx(stream)
	c.lxTunnel.opened(vhttp)
	c.lxWake.look(c.lx.WallNow) // lx: SPEC 221 — a sleep before the session is none of it
	if vhttp != "h3" {
		c.lxFailures.http3Failed(c.httpClient.HTTP3FailureLx()) // lx: SPEC 203
	}
	c.logger.Info(tunnelLineLx(vhttp, fallbacks))
	if handler, ok := c.handler.(TunnelHandlerLx); ok { // lx: SPEC 196
		handler.TunnelOpenedLx(vhttp)
	}
}

// tunnelLineLx is "tunnel established over h2 (h3 failed: <error>)", without
// the brackets when no higher version was tried.
func tunnelLineLx(vhttp string, fallbacks []transportHTTP.TunnelFallbackLx) string {
	line := "tunnel established over " + vhttp
	if len(fallbacks) == 0 {
		return line
	}
	reasons := make([]string, 0, len(fallbacks))
	for _, fallback := range fallbacks {
		reasons = append(reasons, fallback.Version+" failed: "+fallback.Err.Error())
	}
	return line + " (" + strings.Join(reasons, "; ") + ")"
}

// TunnelInfoLx reports the age of the last opened session and the HTTP version
// carrying it: "h3", "h2" or "h1". ok is false before the first session.
func (c *Client) TunnelInfoLx() (age time.Duration, vhttp string, ok bool) {
	open := c.lxTunnel.current.Load()
	if open == nil {
		return 0, "", false
	}
	return time.Since(open.at), open.vhttp, true
}
