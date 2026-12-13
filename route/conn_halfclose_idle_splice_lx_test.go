package route

import (
	"testing"

	"github.com/sagernet/sing-tun"
)

// SPEC 186: connections the go stack splices to a kernel socket never reach
// finishConnectionCopy; the sing-tun fork applies the same idle limit in its
// engine. The two values must stay equal.
func TestLxHalfCloseSpliceLimitMatchesRoute(t *testing.T) {
	if tun.SpliceHalfCloseIdleTimeout != lxHalfCloseIdleTimeout {
		t.Fatalf("sing-tun splice idle limit %v, route %v", tun.SpliceHalfCloseIdleTimeout, lxHalfCloseIdleTimeout)
	}
}
