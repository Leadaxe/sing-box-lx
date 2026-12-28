//go:build with_tailscale

package tailscale

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-tailscale"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 149 — a disabled endpoint refuses dials before resolving a domain,
// refuses login and logout; a stopped endpoint refuses the switch and login.

func newToggleTestEndpoint(started bool, disabled bool) *Endpoint {
	endpoint := &Endpoint{logger: log.NewNOPFactory().NewLogger("tailscale")}
	endpoint.started.Store(started)
	endpoint.disabled.Store(disabled)
	return endpoint
}

func TestTailscaleDisabledRefusesDials_LX(t *testing.T) {
	endpoint := newToggleTestEndpoint(true, true)
	ctx := context.Background()
	// dnsRouter and server are nil: reaching the lookup or the stack would panic.
	for _, destination := range []M.Socksaddr{M.ParseSocksaddrHostPort("peer.tailnet.ts.net", 443), M.ParseSocksaddrHostPort("100.64.0.2", 443)} {
		for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
			_, err := endpoint.DialContext(ctx, network, destination)
			if !errors.Is(err, adapter.ErrTailscaleDisabled) {
				t.Fatalf("dial %s %s: %v", network, destination, err)
			}
		}
		_, err := endpoint.ListenPacket(ctx, destination)
		if !errors.Is(err, adapter.ErrTailscaleDisabled) {
			t.Fatalf("listen %s: %v", destination, err)
		}
	}
	if err := endpoint.Logout(ctx); !errors.Is(err, adapter.ErrTailscaleDisabled) {
		t.Fatalf("logout: %v", err)
	}
	if err := endpoint.Reauthenticate(ctx); !errors.Is(err, adapter.ErrTailscaleDisabled) {
		t.Fatalf("reauthenticate: %v", err)
	}
	if err := endpoint.TailscaleLogin(ctx, "tskey-auth-test"); !errors.Is(err, adapter.ErrTailscaleDisabled) {
		t.Fatalf("login: %v", err)
	}
	if endpoint.Enabled() {
		t.Fatal("Enabled() = true")
	}
	// Already in the target state: no backend call.
	if err := endpoint.SetEnabled(false); err != nil {
		t.Fatal(err)
	}
}

// The switch moves while a login waits for it: the login sees the new position.
// The client is nil: a login that did not wait would panic.
func TestReauthenticateWaitsForSwitch_LX(t *testing.T) {
	endpoint := newToggleTestEndpoint(true, false)
	release := endpoint.holdSwitchLx()
	result := make(chan error, 1)
	go func() { result <- endpoint.Reauthenticate(context.Background()) }()
	time.Sleep(50 * time.Millisecond)
	endpoint.disabled.Store(true)
	release()
	if err := <-result; !errors.Is(err, adapter.ErrTailscaleDisabled) {
		t.Fatalf("got %v", err)
	}
}

func TestTailscaleToggleNotStarted_LX(t *testing.T) {
	endpoint := newToggleTestEndpoint(false, false)
	for _, enabled := range []bool{false, true} {
		if err := endpoint.SetEnabled(enabled); !errors.Is(err, os.ErrClosed) {
			t.Fatalf("SetEnabled(%v): %v", enabled, err)
		}
	}
	if err := endpoint.TailscaleLogin(context.Background(), ""); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("login: %v", err)
	}
	if !endpoint.Enabled() {
		t.Fatal("Enabled() = false")
	}
}

func TestTailscaleIdleState_LX(t *testing.T) {
	cases := []struct {
		started  bool
		disabled bool
		want     string
	}{
		{false, false, adapter.EndpointStateDown},
		{false, true, adapter.EndpointStateDown},
		{true, true, adapter.EndpointStateDisabled},
		{true, false, adapter.EndpointStateUp},
	}
	for _, tc := range cases {
		if got := newToggleTestEndpoint(tc.started, tc.disabled).IdleState().State; got != tc.want {
			t.Fatalf("started=%v disabled=%v: %q, want %q", tc.started, tc.disabled, got, tc.want)
		}
	}
	// Enabled and started: SetEnabled(true) is a no-op without a backend call.
	if err := newToggleTestEndpoint(true, false).SetEnabled(true); err != nil {
		t.Fatal(err)
	}
}

// The reference manager tells an order once. One that comes while the node is
// switched off, or while a login holds the switch, is carried out later.
func TestTailscaleOrderOutlivesSwitch_LX(t *testing.T) {
	endpoint := newToggleTestEndpoint(true, false)
	endpoint.onDemand = true
	endpoint.client = tailscale.NewClient(tailscale.Options{})
	enable := func(enabled bool) {
		t.Helper()
		if err := endpoint.SetEnabled(enabled); err != nil {
			t.Fatal(err)
		}
	}
	assertSuspended := func(want bool, when string) {
		t.Helper()
		if got := endpoint.suspended.Load(); got != want {
			t.Fatalf("%s: suspended = %v", when, got)
		}
	}
	enable(false)
	assertSuspended(true, "off")
	endpoint.SetKeepIdleConnections(false)
	enable(true)
	assertSuspended(true, "on, ordered to sleep meanwhile")
	endpoint.SetKeepIdleConnections(true)
	assertSuspended(false, "ordered awake")
	enable(false)
	enable(true)
	assertSuspended(false, "on again, the last order was to be awake")

	release := endpoint.holdSwitchLx()
	endpoint.SetKeepIdleConnections(false) // does not wait
	assertSuspended(false, "the switch is held")
	release()
	assertSuspended(true, "released")
}

// An on_demand node starts suspended; the wait of a `tools` command wakes it.
func TestToolsWaitWakesOnDemand_LX(t *testing.T) {
	endpoint := newToggleTestEndpoint(true, false)
	endpoint.onDemand = true
	endpoint.client = tailscale.NewClient(tailscale.Options{})
	endpoint.SetKeepIdleConnections(false)
	if !endpoint.EndpointNotReady() {
		t.Fatal("a node asleep by the order of the reference manager is not ready yet (SPEC 019, K1)")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := endpoint.WaitEndpointReady(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("the wait of a node that is not online yet: %v", err)
	}
	if endpoint.suspended.Load() {
		t.Fatal("the node is asleep")
	}
}
