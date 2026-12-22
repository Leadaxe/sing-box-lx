package cachefile

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/bbolt"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

func pendingWritesOf(c *CacheFile) (count int, size int) {
	c.pendingAccess.RLock()
	defer c.pendingAccess.RUnlock()
	return c.pending.count, c.pending.size
}

// A corrupted database that cannot be created anew leaves the instance without
// one for the rest of its life: the queue must not grow and must not be
// flushed over and over.
func TestLostDatabaseDropsPendingWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	log := newRecordingLogger()
	c := New(context.Background(), log, option.CacheFileOptions{
		Path:          path,
		StoreDNS:      true,
		FlushInterval: badoption.Duration(5 * time.Millisecond),
	})
	scope := adapter.NewScope(context.Background(), logger.NOP())
	require.NoError(t, c.Start(adapter.StartStateInitialize, scope))
	defer scope.Close()

	// A directory with a file in it cannot be removed, whoever runs the test.
	require.NoError(t, os.Remove(path))
	require.NoError(t, os.MkdirAll(filepath.Join(path, "occupied"), 0o755))
	require.Error(t, c.update(func(*bbolt.Tx) error { panic("corrupted page") }))
	require.Nil(t, c.database())

	expireAt := time.Now().Add(time.Hour)
	for i := range 20 {
		c.SaveDNSCacheAsync("dns", fmt.Sprint("host", i, ".example."), 1, []byte{1, 2, 3}, expireAt, logger.NOP())
		c.SaveRDRCAsync("dns", fmt.Sprint("host", i, ".example."), 1, logger.NOP())
		time.Sleep(2 * time.Millisecond)
	}
	require.Eventually(t, func() bool {
		count, size := pendingWritesOf(c)
		return count == 0 && size == 0
	}, 2*time.Second, 5*time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	require.Zero(t, log.warnCount())
}

// A failed write to a database that is still there keeps the queue, as upstream.
func TestFailedFlushKeepsPendingWrites(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache.db")
	log := newRecordingLogger()
	c := startTestCacheFile(t, path, log)
	require.NoError(t, c.DB.Close())
	c.SaveDNSCacheAsync("dns", "host.example.", 1, []byte{1, 2, 3}, time.Now().Add(time.Hour), logger.NOP())
	c.Flush()
	count, _ := pendingWritesOf(c)
	require.Equal(t, 1, count)
	require.Equal(t, 1, log.warnCount())
}
