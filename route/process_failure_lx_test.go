package route

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/process"
	"github.com/sagernet/sing-box/log"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/contrab/freelru"
	"github.com/sagernet/sing/contrab/maphash"

	"github.com/stretchr/testify/require"
)

// lx: SPECS/TASKS/018-DNS_QUERY_STREAM

type warnRecorderLx struct {
	log.ContextLogger
	lines []string
}

func (l *warnRecorderLx) WarnContext(_ context.Context, args ...any) {
	l.lines = append(l.lines, F.ToString(args...))
}

type failingPlatformLx struct {
	adapter.PlatformInterface
	err error
}

func (p *failingPlatformLx) UsePlatformConnectionOwnerFinder() bool { return true }

func (p *failingPlatformLx) FindConnectionOwner(*adapter.FindConnectionOwnerRequest) (*adapter.ConnectionOwner, error) {
	if p.err != nil {
		return nil, p.err
	}
	return &adapter.ConnectionOwner{UserId: -1}, nil
}

func TestPlatformSearchFailure_warns(t *testing.T) {
	recorder := &warnRecorderLx{ContextLogger: log.NewNOPFactory().Logger()}
	platform := &failingPlatformLx{err: errors.New("getClass() on a null object reference")}
	cache, err := freelru.New[processCacheKey, processCacheEntry](256, maphash.NewHasher[processCacheKey]().Hash32, true)
	require.NoError(t, err)
	r := &Router{logger: recorder, processSearcher: newPlatformSearcher(platform), processCache: cache}
	port := uint16(1000)
	search := func() {
		port++
		_, _ = r.findProcessInfoCached(context.Background(), "tcp",
			netip.AddrPortFrom(netip.MustParseAddr("172.16.0.1"), port),
			netip.MustParseAddrPort("1.1.1.1:443"), process.FindLevelOwner)
	}

	for range 5 {
		search()
	}
	require.Len(t, recorder.lines, 1)
	require.Contains(t, recorder.lines[0], "getClass() on a null object reference")
	require.NotContains(t, recorder.lines[0], "more since")

	r.platformSearchFailuresLx.lastWarn = time.Now().Add(-platformSearchWarnGapLx)
	search()
	require.Len(t, recorder.lines, 2)
	require.Contains(t, recorder.lines[1], "(4 more since the last warning)")
}

func TestPlatformSearchFailure_unknownOwnerIsSilent(t *testing.T) {
	require.False(t, isPlatformSearchFailureLx(nil))
	require.False(t, isPlatformSearchFailureLx(process.ErrNotFound))
	require.False(t, isPlatformSearchFailureLx(errors.New("procfs: not found")))
	require.True(t, isPlatformSearchFailureLx(errors.New("")))

	// Not a platform search: nothing to report whatever the error.
	recorder := &warnRecorderLx{ContextLogger: log.NewNOPFactory().Logger()}
	r := &Router{logger: recorder}
	r.reportPlatformSearchLx(context.Background(), errors.New("netlink"))
	require.Empty(t, recorder.lines)
}
