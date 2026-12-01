package stun

import "time"

// lx: SPEC 170 — the retransmission timeout of the NAT type detection.
//
// Upstream takes RTO = max(minRTO, 3×latency) of the first Binding request
// with no upper bound. Through a cold proxy outbound that request also pays
// for the proxy handshake, and a silent step of the filtering tests waits
// 7×RTO (two retransmissions with doubling). Silence is the expected answer
// of a port-restricted NAT, so the two filtering steps alone took 14×RTO:
// 33 s at a first latency of 0.8 s. The RTO is capped, and after the mapping
// tests it follows the lowest latency seen: those requests run on a path that
// is already up.

// maxRTOLx caps the RTO: a silent step takes at most 7 s. RFC 5389 §7.2.1
// starts at 500 ms; a reply slower than the RTO is still accepted until the
// step ends, so the cap loses no answer that arrives within 7 s.
const maxRTOLx = time.Second

func clampRTOLx(latency time.Duration) time.Duration {
	return min(maxRTOLx, max(minRTO, 3*latency))
}
