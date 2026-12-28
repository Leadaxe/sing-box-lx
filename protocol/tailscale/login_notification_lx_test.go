//go:build with_tailscale

package tailscale

import (
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tailscale"
)

// lx: SPEC 149 — the notification about a node that waits for a login.

type notificationEventLx struct {
	cancel     bool
	identifier string
	typeID     int32
	openURL    string
}

type notificationPlatformLx struct {
	adapter.PlatformInterface
	disabled bool
	events   chan notificationEventLx
	sent     chan adapter.Notification
}

func newNotificationPlatformLx() *notificationPlatformLx {
	return &notificationPlatformLx{
		events: make(chan notificationEventLx, 16),
		sent:   make(chan adapter.Notification, 16),
	}
}

func (p *notificationPlatformLx) UsePlatformNotification() bool { return !p.disabled }

func (p *notificationPlatformLx) SendNotification(notification *adapter.Notification) error {
	p.sent <- *notification
	p.events <- notificationEventLx{identifier: notification.Identifier, typeID: notification.TypeID, openURL: notification.OpenURL}
	return nil
}

func (p *notificationPlatformLx) CancelNotification(identifier string, typeID int32) error {
	p.events <- notificationEventLx{cancel: true, identifier: identifier, typeID: typeID}
	return nil
}

func (p *notificationPlatformLx) expect(t *testing.T, want notificationEventLx) {
	t.Helper()
	select {
	case got := <-p.events:
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("no event, want %+v", want)
	}
}

func (p *notificationPlatformLx) expectNone(t *testing.T) {
	t.Helper()
	select {
	case got := <-p.events:
		t.Fatalf("unexpected %+v", got)
	default:
	}
}

// loginNodeLx is an endpoint whose client snapshots the test publishes.
type loginNodeLx struct {
	*Endpoint
	scope   *adapter.Scope
	access  sync.Mutex
	current *tailscale.Snapshot
	changed chan struct{}
	reads   chan struct{} // one for every snapshot the watcher has read
}

func newLoginNodeLx(t *testing.T, platform adapter.PlatformInterface, tag string) *loginNodeLx {
	logger := log.NewNOPFactory().NewLogger("tailscale")
	node := &loginNodeLx{
		Endpoint: &Endpoint{
			Adapter:           endpoint.NewAdapter(C.TypeTailscale, tag, nil, nil),
			logger:            logger,
			platformInterface: platform,
			client:            tailscale.NewClient(tailscale.Options{}),
		},
		scope: adapter.NewScope(t.Context(), logger),
		reads: make(chan struct{}, 64),
	}
	node.started.Store(true)
	node.publish(tailscale.StateStarting, "")
	node.startLoginNotificationLx(node.scope, node.snapshot)
	t.Cleanup(func() { _ = node.scope.Close() })
	return node
}

func (n *loginNodeLx) snapshot() *tailscale.Snapshot {
	n.access.Lock()
	defer n.access.Unlock()
	n.reads <- struct{}{}
	return n.current
}

func (n *loginNodeLx) publish(state string, authURL string) {
	n.access.Lock()
	defer n.access.Unlock()
	previous := n.changed
	n.changed = make(chan struct{})
	n.current = &tailscale.Snapshot{State: state, AuthURL: authURL, Changed: n.changed}
	if previous != nil {
		close(previous)
	}
}

func (n *loginNodeLx) awaitRead(t *testing.T) {
	t.Helper()
	select {
	case <-n.reads:
	case <-time.After(10 * time.Second):
		t.Fatal("the watcher did not read the snapshot")
	}
}

func sentLx(tag string, url string) notificationEventLx {
	return notificationEventLx{identifier: "tailscale-authentication/" + tag, typeID: 10, openURL: url}
}

func canceledLx(tag string) notificationEventLx {
	return notificationEventLx{cancel: true, identifier: "tailscale-authentication/" + tag, typeID: 10}
}

func TestLoginNotificationOncePerURL_LX(t *testing.T) {
	platform := newNotificationPlatformLx()
	node := newLoginNodeLx(t, platform, "ts")
	node.awaitRead(t)
	node.publish(tailscale.StateNeedsLogin, "https://login/a")
	platform.expect(t, sentLx("ts", "https://login/a"))
	want := adapter.Notification{
		Identifier: "tailscale-authentication/ts",
		TypeName:   "Tailscale Authentication Notifications",
		TypeID:     10,
		Title:      "Tailscale Authentication",
		Body:       "Tailscale outbound[ts] is waiting for authentication.",
		OpenURL:    "https://login/a",
	}
	if got := <-platform.sent; got != want {
		t.Fatalf("got %+v", got)
	}
	node.awaitRead(t)
	for range 3 {
		node.publish(tailscale.StateNeedsLogin, "https://login/a")
		node.awaitRead(t) // every status was seen, none is skipped
	}
	// The next event is the new URL: the same one was not announced again.
	node.publish(tailscale.StateNeedsLogin, "https://login/b")
	platform.expect(t, sentLx("ts", "https://login/b"))
	node.publish(tailscale.StateStarting, "")
	platform.expect(t, canceledLx("ts"))
	node.publish(tailscale.StateRunning, "")
	if err := node.scope.Close(); err != nil {
		t.Fatal(err)
	}
	platform.expectNone(t)
}

func TestLoginNotificationTwoNodes_LX(t *testing.T) {
	platform := newNotificationPlatformLx()
	first, second := newLoginNodeLx(t, platform, "first"), newLoginNodeLx(t, platform, "second")
	first.publish(tailscale.StateNeedsLogin, "https://login/1")
	platform.expect(t, sentLx("first", "https://login/1"))
	second.publish(tailscale.StateNeedsLogin, "https://login/2")
	platform.expect(t, sentLx("second", "https://login/2"))
	first.publish(tailscale.StateRunning, "")
	platform.expect(t, canceledLx("first"))
	if err := first.scope.Close(); err != nil {
		t.Fatal(err)
	}
	platform.expectNone(t) // the second one stays
	if err := second.scope.Close(); err != nil {
		t.Fatal(err)
	}
	platform.expect(t, canceledLx("second"))
	platform.expectNone(t)
}

// A node that is switched off or asleep has no notification, even while its
// snapshot still carries the URL.
func TestLoginNotificationSuspended_LX(t *testing.T) {
	for name, set := range map[string]func(*Endpoint, bool){
		"switch": func(endpoint *Endpoint, awake bool) { _ = endpoint.SetEnabled(awake) },
		"sleep":  (*Endpoint).SetKeepIdleConnections,
	} {
		t.Run(name, func(t *testing.T) {
			platform := newNotificationPlatformLx()
			node := newLoginNodeLx(t, platform, "ts")
			node.publish(tailscale.StateNeedsLogin, "https://login/a")
			platform.expect(t, sentLx("ts", "https://login/a"))
			set(node.Endpoint, false)
			node.publish(tailscale.StateNeedsLogin, "https://login/a")
			platform.expect(t, canceledLx("ts"))
			node.publish(tailscale.StateNeedsLogin, "https://login/b")
			// Closing waits for the watcher, so anything it sent is in the queue.
			if err := node.scope.Close(); err != nil {
				t.Fatal(err)
			}
			platform.expectNone(t)
		})
	}
}

func TestLoginNotificationAfterWake_LX(t *testing.T) {
	platform := newNotificationPlatformLx()
	node := newLoginNodeLx(t, platform, "ts")
	if err := node.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
	node.publish(tailscale.StateStopped, "")
	if err := node.SetEnabled(true); err != nil {
		t.Fatal(err)
	}
	node.publish(tailscale.StateNeedsLogin, "https://login/a")
	platform.expect(t, sentLx("ts", "https://login/a"))
}

func TestLoginNotificationUnused_LX(t *testing.T) {
	platform := newNotificationPlatformLx()
	platform.disabled = true
	for _, used := range []adapter.PlatformInterface{nil, platform} {
		node := newLoginNodeLx(t, used, "ts")
		node.publish(tailscale.StateNeedsLogin, "https://login/a")
		if err := node.scope.Close(); err != nil {
			t.Fatal(err)
		}
		if len(node.reads) != 0 {
			t.Fatal("the node is watched")
		}
	}
	platform.expectNone(t)
}
