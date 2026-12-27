package route

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/common/process"
)

// lx: SPECS/TASKS/018-DNS_QUERY_STREAM — the application that embeds libbox
// answers which app opened a connection. When the call itself breaks, every
// connection stays without an app: the package and process rules do not match
// it, and the application cannot see that, because its code was never reached.

const platformSearchWarnGapLx = time.Minute

// platformSearchFailuresLx warns about the first broken call at once and then
// at most once per platformSearchWarnGapLx, with the number of those between.
type platformSearchFailuresLx struct {
	access   sync.Mutex
	lastWarn time.Time
	silent   int
}

// isPlatformSearchFailureLx tells a broken call from the usual "no owner". The
// error crosses the binding as text, so the text is all there is to look at:
// "procfs: not found" is what libbox itself answers on Android below 10.
func isPlatformSearchFailureLx(err error) bool {
	return err != nil && !errors.Is(err, process.ErrNotFound) && !strings.HasSuffix(err.Error(), "not found")
}

// add counts a failure; warn is whether to log now, silent is how many were
// not logged since the last line.
func (f *platformSearchFailuresLx) add(now time.Time) (silent int, warn bool) {
	f.access.Lock()
	defer f.access.Unlock()
	if !f.lastWarn.IsZero() && now.Sub(f.lastWarn) < platformSearchWarnGapLx {
		f.silent++
		return 0, false
	}
	silent = f.silent
	f.lastWarn = now
	f.silent = 0
	return silent, true
}

func (r *Router) reportPlatformSearchLx(ctx context.Context, err error) {
	if _, isPlatform := r.processSearcher.(*platformSearcher); !isPlatform || !isPlatformSearchFailureLx(err) {
		return
	}
	silent, warn := r.platformSearchFailuresLx.add(time.Now())
	if !warn {
		return
	}
	reason := err.Error()
	if reason == "" {
		reason = "no reason given"
	}
	const message = "the platform call that finds the app of a connection failed, package and process rules do not match it: "
	if silent > 0 {
		r.logger.WarnContext(ctx, message, reason, " (", silent, " more since the last warning)")
		return
	}
	r.logger.WarnContext(ctx, message, reason)
}
