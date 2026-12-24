package wireguard

// lx: SPEC 114 — per-peer status for GetOutbounds.

import "github.com/sagernet/sing-box/adapter"

// PeerStatuses implements adapter.PeerStatusReporter. While a build is in
// progress there is none (the state reads "building"); an asleep endpoint still
// answers with the session it had (SPEC 145).
func (w *Endpoint) PeerStatuses() []adapter.PeerStatus {
	if w.building.Load() {
		return nil
	}
	return w.tunnel.PeerStatuses()
}
