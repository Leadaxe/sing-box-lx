//go:build with_lxd && !windows

package lxd

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// shortWaits makes the waits of SPEC 183 §4.9 and §4.10 fit a test.
func shortWaits(t *testing.T, limit time.Duration) {
	t.Helper()
	saved := []time.Duration{startRetryInterval, startRetryLimit, listenRetryInterval, listenRetryLimit}
	startRetryInterval, startRetryLimit = 5*time.Millisecond, limit
	listenRetryInterval, listenRetryLimit = 5*time.Millisecond, limit
	t.Cleanup(func() {
		startRetryInterval, startRetryLimit, listenRetryInterval, listenRetryLimit = saved[0], saved[1], saved[2], saved[3]
	})
}

func TestWaitStartFixed(t *testing.T) {
	shortWaits(t, time.Minute)
	tries := 0
	attempt := func() error {
		tries++
		if tries < 4 {
			return errors.New("lxd: daemon.json: broken")
		}
		return nil
	}
	attemptQuiet := func() error {
		if tries > 0 && !startRetrying.Load() {
			t.Error("a retry runs without the quiet mark")
		}
		return attempt()
	}
	if err := waitStart(context.Background(), attemptQuiet, attempt()); err != nil {
		t.Fatal(err)
	}
	if startRetrying.Load() {
		t.Fatal("the quiet mark stays after the start")
	}
	if tries != 4 {
		t.Fatalf("tries = %d, want 4", tries)
	}
}

func TestWaitStartLimit(t *testing.T) {
	shortWaits(t, 30*time.Millisecond)
	start := time.Now()
	failure := errors.New("lxd: state directory /x: broken")
	err := waitStart(context.Background(), func() error { return failure }, failure)
	if err != failure {
		t.Fatalf("err = %v, want the start error after the limit", err)
	}
	if time.Since(start) < 30*time.Millisecond {
		t.Fatal("exited before the limit")
	}
}

func TestWaitStartStopped(t *testing.T) {
	shortWaits(t, time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	failure := errors.New("broken")
	done := make(chan error, 1)
	go func() { done <- waitStart(ctx, func() error { return failure }, failure) }()
	time.Sleep(20 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrStartStopped) {
			t.Fatalf("err = %v, want ErrStartStopped", err)
		}
	case <-time.After(time.Second):
		t.Fatal("a stop did not end the waiting")
	}
}

// heldPort binds a port so the next bind gets EADDRINUSE.
func heldPort(t *testing.T) (net.Listener, string) {
	t.Helper()
	holder, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Close() })
	return holder, holder.Addr().String()
}

func TestListenWaitsForHeldPort(t *testing.T) {
	shortWaits(t, time.Minute)
	holder, address := heldPort(t)
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	freeAddress := free.Addr().String()
	_ = free.Close()
	go func() {
		time.Sleep(30 * time.Millisecond)
		_ = holder.Close()
	}()
	listeners, err := listenWaiting([]string{freeAddress, address}, true, make(chan struct{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(listeners) != 2 {
		t.Fatalf("listeners = %d, want 2", len(listeners))
	}
	for _, listener := range listeners {
		_ = listener.Close()
	}
}

func TestListenWaitLimitAndStop(t *testing.T) {
	_, address := heldPort(t)
	shortWaits(t, 30*time.Millisecond)
	if _, err := listenWaiting([]string{address}, true, make(chan struct{})); !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("after the limit: %v, want EADDRINUSE", err)
	}
	if _, err := listenWaiting([]string{address}, false, make(chan struct{})); !errors.Is(err, syscall.EADDRINUSE) {
		t.Fatalf("without waiting: %v", err)
	}
	shortWaits(t, time.Hour)
	stop := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := listenWaiting([]string{address}, true, stop)
		done <- err
	}()
	time.Sleep(20 * time.Millisecond)
	close(stop)
	select {
	case err := <-done:
		if !errors.Is(err, ErrStartStopped) {
			t.Fatalf("err = %v, want ErrStartStopped", err)
		}
	case <-time.After(time.Second):
		t.Fatal("a stop did not end the waiting")
	}
}

func TestListenAddressNotAvailableWaits(t *testing.T) {
	// 192.0.2.1 (TEST-NET-1) is on no interface of a test machine.
	_, err := listenAll([]string{"192.0.2.1:0"})
	if err == nil {
		t.Skip("192.0.2.1 is assigned here")
	}
	if !errors.Is(err, syscall.EADDRNOTAVAIL) || !listenErrorWaits(err) {
		t.Fatalf("err = %v, want a waiting EADDRNOTAVAIL", err)
	}
	if listenErrorWaits(errors.New("lxd: other")) {
		t.Fatal("another error must not wait")
	}
}

func TestCheckStateDir(t *testing.T) {
	base := resolvedTempDir(t)
	if err := os.Chmod(base, 0o700); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(base, "a", "state")
	if err := CheckStateDir(missing); err != nil {
		t.Fatal(err)
	}
	assertMode(t, missing, 0o700)
	open := untrustedFolder(t)
	err := CheckStateDir(filepath.Join(open, "state"))
	if err == nil || !strings.HasPrefix(err.Error(), "lxd: state directory "+filepath.Join(open, "state")+": "+open) ||
		!strings.Contains(err.Error(), "start with another --state-dir") {
		t.Fatalf("err = %v", err)
	}
	if _, statErr := os.Lstat(filepath.Join(open, "state")); !os.IsNotExist(statErr) {
		t.Fatal("created a state directory in an untrusted folder")
	}
}

// TestTaildropNonRootChain: under a daemon of another user the Taildrop
// folder and the chain above pass the rule of SPEC 183 §2.1 (SPEC 181 §6).
func TestTaildropNonRootChain(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("the non-root rule")
	}
	c := &controller{}
	base := resolvedTempDir(t)
	if err := os.Chmod(base, 0o700); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(base, "taildrop")
	if warning := c.checkTaildropFolder("ts", own); warning != "" {
		t.Fatalf("own missing folder: %s", warning)
	}
	open := untrustedFolder(t)
	below := filepath.Join(open, "inbox")
	if err := os.Mkdir(below, 0o700); err != nil {
		t.Fatal(err)
	}
	warning := c.checkTaildropFolder("ts", below)
	if !strings.Contains(warning, "taildrop_directory "+below+": "+open) || !strings.Contains(warning, "Taildrop is off on this node") {
		t.Fatalf("a folder below one writable by others: %q", warning)
	}
	if !c.taildropFolderOff(below) || c.taildropFolderOff(own) {
		t.Fatal("the retention must skip only the failing folder")
	}
}
