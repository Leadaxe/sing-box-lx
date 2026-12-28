//go:build with_tailscale

package tailscale

import (
	"context"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tailscale"
	E "github.com/sagernet/sing/common/exceptions"
)

var (
	_ adapter.EndpointUpWaiter         = (*Endpoint)(nil)
	_ adapter.EndpointDownReporter     = (*Endpoint)(nil)
	_ adapter.EndpointNotReadyReporter = (*Endpoint)(nil)
)

// keyRejectedLx is how Warnings starts the refusal of an auth key.
const keyRejectedLx = "auth key rejected: "

// WaitEndpointUp implements adapter.EndpointUpWaiter (lx: SPEC 015): it waits
// until a dial is accepted and has a network to go to. Without on_demand a node
// that has its network map dials without the control server.
func (t *Endpoint) WaitEndpointUp(ctx context.Context) error {
	if !t.started.Load() {
		return t.notReadyLx()
	}
	for {
		if err := t.checkEnabled(); err != nil {
			return err
		}
		snapshot := t.client.Snapshot()
		if snapshot.Online || !t.onDemand && snapshot.Network != nil {
			return nil
		}
		if snapshot.State == tailscale.StateNeedsLogin {
			for _, warning := range snapshot.Warnings() {
				if strings.HasPrefix(warning, keyRejectedLx) {
					return E.New(warning)
				}
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-snapshot.Changed:
		}
	}
}

// EndpointDownReason implements adapter.EndpointDownReporter.
func (t *Endpoint) EndpointDownReason() string {
	if !t.started.Load() || t.disabled.Load() {
		return ""
	}
	snapshot := t.client.Snapshot()
	if snapshot.Online {
		return ""
	}
	if warnings := snapshot.Warnings(); len(warnings) > 0 {
		return strings.Join(warnings, "; ")
	}
	if snapshot.State == tailscale.StateNeedsLogin {
		return "login required"
	}
	return "Tailscale is offline, state " + snapshot.State
}

// EndpointNotReady implements adapter.EndpointNotReadyReporter (SPEC 019, K1):
// only an on_demand node refuses a dial at once, until the reference manager has
// woken it.
func (t *Endpoint) EndpointNotReady() bool {
	return t.onDemand && t.started.Load() && !t.disabled.Load() && !t.client.Snapshot().Online
}
