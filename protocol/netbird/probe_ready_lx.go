//go:build with_netbird

package netbird

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-netbird"
)

var (
	_ adapter.EndpointUpWaiter         = (*Endpoint)(nil)
	_ adapter.EndpointNotReadyReporter = (*Endpoint)(nil)
)

// WaitEndpointUp implements adapter.EndpointUpWaiter (lx: SPEC 015): upstream's
// prepareDial with the wait for every node and without the refusal of one that is
// asleep, which the reference manager is waking.
func (e *Endpoint) WaitEndpointUp(ctx context.Context) error {
	if !e.started.Load() {
		return netbird.ErrNotReady
	}
	for {
		snapshot := e.client.Snapshot()
		switch {
		case snapshot.Suspended:
		case snapshot.Online:
			return nil
		case snapshot.Error != nil:
			return snapshot.Error
		case snapshot.Challenge != nil:
			return endpoint.ErrLoginRequired
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-snapshot.Changed:
		}
	}
}

// EndpointNotReady implements adapter.EndpointNotReadyReporter (lx: SPEC 019,
// K1). A client that stopped with an error or waits for a login is not coming up.
func (e *Endpoint) EndpointNotReady() bool {
	if !e.started.Load() {
		return false
	}
	snapshot := e.client.Snapshot()
	return snapshot.Suspended || !snapshot.Online && snapshot.Error == nil && snapshot.Challenge == nil
}
