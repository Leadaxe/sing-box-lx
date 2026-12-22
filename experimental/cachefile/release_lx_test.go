package cachefile

import (
	"context"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/bbolt"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

type recordingLogger struct {
	logger.ContextLogger
	access sync.Mutex
	warns  []string
}

func newRecordingLogger() *recordingLogger {
	return &recordingLogger{ContextLogger: logger.NOP()}
}

func (l *recordingLogger) Warn(args ...any) {
	l.access.Lock()
	defer l.access.Unlock()
	l.warns = append(l.warns, fmt.Sprint(args...))
}

func (l *recordingLogger) warnCount() int {
	l.access.Lock()
	defer l.access.Unlock()
	return len(l.warns)
}

func newTestCacheFile(t *testing.T, path string, log logger.Logger) *CacheFile {
	t.Helper()
	if log == nil {
		log = logger.NOP()
	}
	return New(context.Background(), log, option.CacheFileOptions{Path: path, StoreFakeIP: true})
}

func startTestCacheFile(t *testing.T, path string, log logger.Logger) *CacheFile {
	t.Helper()
	c := newTestCacheFile(t, path, log)
	require.NoError(t, c.start())
	t.Cleanup(func() { _ = c.Release() })
	return c
}

func registeredInstances(path string) int {
	cacheFileRegistryAccess.Lock()
	defer cacheFileRegistryAccess.Unlock()
	return len(cacheFileRegistry[path])
}

func testFakeIPMetadata() *adapter.FakeIPMetadata {
	return &adapter.FakeIPMetadata{
		Inet4Range:   netip.MustParsePrefix("198.18.0.0/15"),
		Inet6Range:   netip.MustParsePrefix("fc00::/18"),
		Inet4Current: netip.MustParseAddr("198.18.3.7"),
		Inet6Current: netip.MustParseAddr("fc00::3:7"),
	}
}

func TestTakeoverFromUnreleasedInstance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	a := startTestCacheFile(t, path, nil)
	require.NoError(t, a.StoreSelected("g", "node1"))

	log := newRecordingLogger()
	b := newTestCacheFile(t, path, log)
	startAt := time.Now()
	require.NoError(t, b.start())
	elapsed := time.Since(startAt)
	defer b.Release()
	require.Less(t, elapsed, 900*time.Millisecond)
	require.Equal(t, 1, log.warnCount())

	require.ErrorIs(t, a.StoreSelected("g", "node2"), os.ErrClosed)
	require.Empty(t, a.LoadSelected("g"))
	require.Equal(t, "node1", b.LoadSelected("g"))
	require.NoError(t, checkDatabase(b.DB))
	require.Equal(t, 1, registeredInstances(path))
	require.NoError(t, b.Release())
	require.Zero(t, registeredInstances(path))
}

func TestFakeIPMetadataSurvivesSessionWithoutAllocations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	a := startTestCacheFile(t, path, nil)
	require.NoError(t, a.FakeIPSaveMetadata(testFakeIPMetadata()))
	require.NoError(t, a.Release())

	b := startTestCacheFile(t, path, nil)
	require.Equal(t, testFakeIPMetadata(), b.FakeIPMetadata())
	require.NoError(t, b.Release())

	c := startTestCacheFile(t, path, nil)
	require.Equal(t, testFakeIPMetadata(), c.FakeIPMetadata())
	require.NoError(t, c.FakeIPReset())
	require.NoError(t, c.Release())

	d := startTestCacheFile(t, path, nil)
	require.Nil(t, d.FakeIPMetadata())
}

func TestReleaseIdempotentAndResetDBNoop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	c := startTestCacheFile(t, path, nil)
	require.NoError(t, c.Release())
	require.NoError(t, c.Release())

	noop := func(*bbolt.Tx) error { return nil }
	require.ErrorIs(t, c.view(noop), os.ErrClosed)
	require.ErrorIs(t, c.batch(noop), os.ErrClosed)
	require.ErrorIs(t, c.update(noop), os.ErrClosed)

	c.resetDB(c.DB, "boom")
	db, err := bbolt.Open(path, 0o666, &bbolt.Options{Timeout: 200 * time.Millisecond})
	require.NoError(t, err)
	require.NoError(t, db.Close())
}

func TestNormalCloseUnregisters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	ctx := context.Background()
	a := newTestCacheFile(t, path, nil)
	scope := adapter.NewScope(ctx, logger.NOP())
	require.NoError(t, a.Start(adapter.StartStateInitialize, scope))
	require.Equal(t, 1, registeredInstances(path))
	require.NoError(t, scope.Close())
	require.Zero(t, registeredInstances(path))

	log := newRecordingLogger()
	b := startTestCacheFile(t, path, log)
	require.Zero(t, log.warnCount())
	require.NoError(t, checkDatabase(b.DB))
}

// An instance that lost the file keeps running and keeps queueing DNS answers.
// They have nowhere to go: the queue is dropped, not put back and retried.
func TestReleasedInstanceDropsPendingWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	log := newRecordingLogger()
	a := New(context.Background(), log, option.CacheFileOptions{
		Path:          path,
		StoreDNS:      true,
		FlushInterval: badoption.Duration(5 * time.Millisecond),
	})
	scope := adapter.NewScope(context.Background(), logger.NOP())
	require.NoError(t, a.Start(adapter.StartStateInitialize, scope))
	defer scope.Close()

	b := startTestCacheFile(t, path, nil)
	expireAt := time.Now().Add(time.Hour)
	for i := range 3 {
		a.SaveDNSCacheAsync("dns", fmt.Sprint("host", i, ".example."), 1, []byte{1, 2, 3}, expireAt, logger.NOP())
	}
	pending := func() (count int, size int) {
		a.pendingAccess.RLock()
		defer a.pendingAccess.RUnlock()
		return a.pending.count, a.pending.size
	}
	require.Eventually(t, func() bool {
		count, size := pending()
		return count == 0 && size == 0
	}, 2*time.Second, 5*time.Millisecond)
	// The flush timer must not be armed again by itself.
	time.Sleep(50 * time.Millisecond)
	require.Zero(t, log.warnCount())
	_, _, loaded := a.LoadDNSCache("dns", "host0.example.", 1)
	require.False(t, loaded)

	// The instance that owns the file still writes it.
	require.NoError(t, b.SaveDNSCache("dns", "owner.example.", 1, []byte{4}, expireAt))
	_, _, loaded = b.LoadDNSCache("dns", "owner.example.", 1)
	require.True(t, loaded)
}
