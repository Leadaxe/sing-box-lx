package adapter

import "time"

// lx: SPEC 114 — per-peer status of a WG/AWG endpoint for observability.

// PeerStatus is a snapshot of one WireGuard peer, as the link of the endpoint
// counts it. The core reports raw facts and makes no "connected" verdict: the
// liveness threshold depends on (possibly ranged) AWG rekey timings, so the
// consumer derives it.
type PeerStatus struct {
	// PublicKey is the peer's public key, standard base64 — the same string as
	// the peer's public_key in the config, so it doubles as the peer identity.
	PublicKey string
	// Endpoint is the peer's current remote address (ip:port). A peer without a
	// configured address (server side) learns it from the first authenticated
	// packet, and WireGuard roaming updates it whenever the peer moves. Empty
	// until known. It is the last known address, not a liveness signal.
	Endpoint string
	// LastHandshake is the time of the last completed handshake; zero if there
	// is none to rely on. The current session starts when the tunnel is built and
	// again with every wake (enable, dial after a sleep, network wake). The keys
	// outlive a sleep, so a handshake from before the wake is reported while they
	// are valid, and not after that (SPEC 145).
	LastHandshake time.Time
	// RxBytes and TxBytes are the totals since the tunnel was built, service
	// traffic (handshakes, keepalives) included.
	RxBytes uint64
	TxBytes uint64
	// SessionRxBytes and SessionTxBytes count from the start of the current
	// session (SPEC 145).
	SessionRxBytes uint64
	SessionTxBytes uint64
}

// PeerStatusReporter is implemented by WG/AWG endpoints. It returns nil while
// no device exists (never built, torn down, closed): the endpoint state
// (IdleStateReporter) explains why, and the call never builds or wakes one.
type PeerStatusReporter interface {
	PeerStatuses() []PeerStatus
}
