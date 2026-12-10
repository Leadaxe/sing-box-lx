package box_test

import (
	"context"
	"fmt"
	"net"
	"sync"
	"testing"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
)

// lx: SPEC 182 — the observer of Box.Close, on a real box: a close reports
// its begin and end, the close a failed Start makes itself too, and without
// an observer the box works as upstream's.

type closeEvents struct {
	access sync.Mutex
	events []string
}

func (e *closeEvents) observe() func() {
	e.access.Lock()
	e.events = append(e.events, "begin")
	e.access.Unlock()
	return func() {
		e.access.Lock()
		e.events = append(e.events, "end")
		e.access.Unlock()
	}
}

func (e *closeEvents) snapshot() []string {
	e.access.Lock()
	defer e.access.Unlock()
	return append([]string(nil), e.events...)
}

func observeCloses(t *testing.T) *closeEvents {
	t.Helper()
	events := &closeEvents{}
	box.SetCloseObserver(events.observe)
	t.Cleanup(func() { box.SetCloseObserver(nil) })
	return events
}

// newObserverTestBox builds a box with a mixed inbound on listenPort; a
// port already taken makes its Start fail.
func newObserverTestBox(t *testing.T, listenPort int) *box.Box {
	t.Helper()
	// The core writes its cache file into the working directory.
	t.Chdir(t.TempDir())
	content := fmt.Sprintf(`{
  "log": {"disabled": true},
  "inbounds": [{"type": "mixed", "tag": "in", "listen": "127.0.0.1", "listen_port": %d}],
  "outbounds": [{"type": "direct", "tag": "direct"}]
}`, listenPort)
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	t.Cleanup(cancel)
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	if err != nil {
		t.Fatal(err)
	}
	return instance
}

func takenPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	return listener.Addr().(*net.TCPAddr).Port
}

func equalEvents(got []string, want ...string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func TestBoxCloseWithoutObserver_LX(t *testing.T) {
	box.SetCloseObserver(nil)
	instance := newObserverTestBox(t, 0)
	if err := instance.Start(); err != nil {
		t.Fatal(err)
	}
	if err := instance.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestBoxCloseObserved_LX(t *testing.T) {
	events := observeCloses(t)
	instance := newObserverTestBox(t, 0)
	if err := instance.Start(); err != nil {
		t.Fatal(err)
	}
	if got := events.snapshot(); len(got) != 0 {
		t.Fatalf("a start that succeeds closes nothing, got %v", got)
	}
	if err := instance.Close(); err != nil {
		t.Fatal(err)
	}
	if got := events.snapshot(); !equalEvents(got, "begin", "end") {
		t.Fatalf("a close must be reported begin then end, got %v", got)
	}
}

// The close a failed Start makes itself is observed too; the second close of
// the same box (what Instance.Close does after it) is reported again.
func TestBoxCloseObservedInFailedStart_LX(t *testing.T) {
	events := observeCloses(t)
	instance := newObserverTestBox(t, takenPort(t))
	if err := instance.Start(); err == nil {
		t.Fatal("the start must fail on a taken port")
	}
	if got := events.snapshot(); !equalEvents(got, "begin", "end") {
		t.Fatalf("the close inside the failed start must be reported, got %v", got)
	}
	_ = instance.Close()
	if got := events.snapshot(); !equalEvents(got, "begin", "end", "begin", "end") {
		t.Fatalf("the second close must be reported begin then end, got %v", got)
	}
}

func TestBoxCloseObserverRemoved_LX(t *testing.T) {
	events := observeCloses(t)
	box.SetCloseObserver(nil)
	instance := newObserverTestBox(t, 0)
	if err := instance.Start(); err != nil {
		t.Fatal(err)
	}
	if err := instance.Close(); err != nil {
		t.Fatal(err)
	}
	if got := events.snapshot(); len(got) != 0 {
		t.Fatalf("a removed observer must not be called, got %v", got)
	}
}
