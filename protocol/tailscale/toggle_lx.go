//go:build with_tailscale

package tailscale

// lx: SPEC 149 — on/off switch (adapter.EndpointToggle, SPEC 106) and login
// with a new auth key, without restarting the box.
//
// Disable sets the refusal flag first and then suspends the client the way
// upstream's on_demand does: the control connection and the peers go away, the
// node identity and state stay. Enable resumes the client and clears the flag
// after it, so dials are refused through the whole transition. The switch is
// not persisted; on_demand does not wake a switched-off node, and a node
// on_demand wants asleep stays asleep when it is switched on.

import (
	"context"
	"os"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tailscale"
)

var (
	_ adapter.EndpointToggle         = (*Endpoint)(nil)
	_ adapter.IdleStateReporter      = (*Endpoint)(nil)
	_ adapter.TailscaleLoginProvider = (*Endpoint)(nil)
)

func (t *Endpoint) SetEnabled(enabled bool) error {
	defer t.holdSwitchLx()()
	if !t.started.Load() {
		return os.ErrClosed
	}
	if enabled != t.disabled.Load() {
		return nil
	}
	if !enabled {
		t.disabled.Store(true)
	}
	t.setKeepLx(enabled && !t.onDemandHeld.Load())
	if enabled {
		t.disabled.Store(false)
	}
	return nil
}

func (t *Endpoint) Enabled() bool {
	return !t.disabled.Load()
}

// IdleState reports the switch level only; the backend state (NeedsLogin,
// Running, Stopped) is in the Tailscale status (SPEC 115).
func (t *Endpoint) IdleState() adapter.IdleState {
	switch {
	case t.startFailure.Load() != nil: // SPEC 175
		return adapter.IdleState{State: adapter.EndpointStateFailed}
	case !t.started.Load():
		return adapter.IdleState{State: adapter.EndpointStateDown}
	case t.disabled.Load():
		return adapter.IdleState{State: adapter.EndpointStateDisabled}
	default:
		return adapter.IdleState{State: adapter.EndpointStateUp}
	}
}

// TailscaleLogin registers the node with a new auth key, or starts an
// interactive login when the key is empty. A key is ignored once the node is
// logged in, so a logged-in node is refused instead of being logged out
// implicitly.
func (t *Endpoint) TailscaleLogin(ctx context.Context, authKey string) error {
	defer t.holdSwitchLx()()
	if !t.started.Load() {
		return os.ErrClosed
	}
	if t.disabled.Load() {
		return adapter.ErrTailscaleDisabled
	}
	if loggedInLx(t.client.Snapshot()) {
		return adapter.ErrTailscaleLoggedIn
	}
	return t.client.Login(ctx, authKey)
}

func loggedInLx(snapshot *tailscale.Snapshot) bool {
	switch snapshot.State {
	case tailscale.StateRunning, tailscale.StateNeedsMachineAuth, tailscale.StateNeedsTailnetLock:
		return true
	default:
		// Starting covers both a known node on its way up, which has its last
		// network map, and one without a registration.
		return snapshot.Network != nil && snapshot.AuthURL == ""
	}
}

// holdSwitchLx keeps the switch from moving until the returned func runs.
func (t *Endpoint) holdSwitchLx() (release func()) {
	t.toggleAccess.Lock()
	return func() {
		t.toggleAccess.Unlock()
		t.carryOutOrderLx()
	}
}

// carryOutOrderLx carries out the last order of the reference manager, unless the
// switch is held: then its holder does, on release. A switched-off node keeps the
// order for the moment it is switched on.
func (t *Endpoint) carryOutOrderLx() {
	for t.orderPending.Load() && t.toggleAccess.TryLock() {
		t.orderPending.Store(false)
		if !t.disabled.Load() {
			t.setKeepLx(!t.onDemandHeld.Load())
		}
		t.toggleAccess.Unlock()
	}
}

func (t *Endpoint) checkEnabled() error {
	if t.disabled.Load() {
		return adapter.ErrTailscaleDisabled
	}
	return nil
}
