//go:build with_tailscale

package tailscale

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tailscale"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 115 — on-demand Tailscale status and the per-peer path verdict.

var _ adapter.TailscaleStatusProvider = (*Endpoint)(nil)

// TailscaleStatus returns a fresh snapshot: the same shape the status stream
// delivers, so a consumer needs no second source. Nothing is cached.
func (t *Endpoint) TailscaleStatus() (*adapter.TailscaleEndpointStatus, error) {
	if failure := t.startFailure.Load(); failure != nil { // SPEC 175
		return t.failedStatusLx(failure), nil
	}
	if !t.started.Load() {
		return nil, E.New("tailscale endpoint is not started")
	}
	return t.convertStatus(t.client.Snapshot()), nil
}

// fillTailscalePeerPath applies the transport's current choice: Endpoint is
// set only when the next send would go direct, PeerRelay when it would go
// through a peer relay, and LastActive is non-zero once the node has ever sent
// to the peer (then without a direct path the packets go through DERP). The
// DERP region is known even before any traffic, so it is reported for every
// path.
func fillTailscalePeerPath(result *adapter.TailscalePeer, path tailscale.PeerPath) {
	result.PeerRelay = path.PeerRelay
	result.DERPRegionCode = path.DERPRegionCode
	if !path.LastHandshake.IsZero() {
		result.LastHandshake = path.LastHandshake.Unix()
	}
	switch {
	case path.Endpoint.IsValid():
		result.Endpoint = path.Endpoint.String()
		result.Path = adapter.TailscalePeerPathDirect
	case path.PeerRelay != "":
		result.Path = adapter.TailscalePeerPathPeerRelay
	case !path.LastActive.IsZero():
		result.Path = adapter.TailscalePeerPathDERP
	default:
		result.Path = adapter.TailscalePeerPathNone
	}
}
