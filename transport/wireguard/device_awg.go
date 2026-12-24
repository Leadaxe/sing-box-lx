//go:build with_awg

package wireguard

import (
	"math"
	"strings"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
)

// awgKeepalive validates the per-peer persistent_keepalive_interval: a number
// (plain WireGuard) or a "min-max" range the interval is picked from every time
// (AWG 3.x), zeros when off. WireGuard keeps the interval in 16 bits.
func awgKeepalive(keepalive option.AWGRange) (shortest, longest time.Duration, err error) {
	_, err = keepalive.SpecMax(math.MaxUint16)
	if err != nil {
		return
	}
	interval, err := parseAWGRange(keepalive)
	return time.Duration(interval.min) * time.Second, time.Duration(interval.max) * time.Second, err
}

const (
	// awgMaxUDPPayload4 / awgMaxUDPPayload6 are the largest datagrams that
	// exist over IPv4 and IPv6: 65535 bytes less the IPv4 and UDP headers, and
	// less the UDP header alone.
	awgMaxUDPPayload4 = 65507
	awgMaxUDPPayload6 = 65527
	// awgMaxJunkBytes bounds jc*jmax: the burst is built in memory before every
	// handshake initiation.
	awgMaxJunkBytes = 8 << 20
	// awgMaxTransportPadding is the largest s4 a packet of the smallest IPv6 MTU
	// still fits a datagram and a pooled buffer with.
	awgMaxTransportPadding = math.MaxUint16 - 2048
)

// validateSizes rejects junk and padding values that crash the process, take
// its memory or fit no datagram, so a bad config fails at endpoint build /
// `sing-box check` naming the field (SPEC 008). An error here stops the whole
// config, so a value that only keeps this node's handshake from completing is
// not rejected, see awgSizeWarnings. Wasteful values stay allowed too: jc
// without sizes (empty junk is skipped), sizes without jc (junk is never
// built).
func validateSizes(o option.AmneziaWGOptions) error {
	if o.Jmin > o.Jmax {
		return E.New("amneziawg: jmin (", F.ToString(o.Jmin), ") must be <= jmax (", F.ToString(o.Jmax), ")")
	}
	for _, field := range []struct {
		key     string
		value   uint32
		limit   uint32
		skipped bool
	}{
		{"jc", o.Jc, math.MaxUint16, false},
		{"jmax", o.Jmax, math.MaxUint16, o.Jc == 0},
		{"s1", o.S1, awgMaxUDPPayload6 - initiationSize, false},
		{"s2", o.S2, awgMaxUDPPayload6 - responseSize, false},
		{"s3", o.S3, math.MaxUint16, false},
		{"s4", o.S4, awgMaxTransportPadding, false},
	} {
		if field.value > field.limit && !field.skipped {
			return E.New("amneziawg: ", field.key, " (", F.ToString(field.value), ") must be <= ", F.ToString(field.limit))
		}
	}
	if burst := uint64(o.Jc) * uint64(o.Jmax); burst > awgMaxJunkBytes {
		return E.New("amneziawg: jc (", F.ToString(o.Jc), ") * jmax (", F.ToString(o.Jmax), ") must be <= ", F.ToString(awgMaxJunkBytes),
			" bytes, the junk before every handshake is built in memory")
	}
	return nil
}

// awgSizeWarnings names the values validateSizes lets through although the
// handshake cannot complete with them, or not every time.
func awgSizeWarnings(o option.AmneziaWGOptions) []string {
	var warnings []string
	warn := func(key string, value, limit uint32, reason string) {
		if value > limit {
			warnings = append(warnings, F.ToString("amneziawg: ", key, " (", value, ") is over ", limit, ": ", reason))
		}
	}
	if o.Jc > 0 {
		warn("jmax", o.Jmax, awgMaxUDPPayload4, "a junk packet above that size is not sent over IPv4, and the handshake is not sent after it")
	}
	warn("s1", o.S1, awgMaxUDPPayload4-initiationSize, "the handshake initiation does not fit a datagram over IPv4, the node will not come up")
	warn("s2", o.S2, awgMaxUDPPayload4-responseSize, "the server's handshake response does not fit a datagram over IPv4, the node will not come up")
	return warnings
}

// warnAWGSizes logs awgSizeWarnings when the endpoint is built.
func warnAWGSizes(o option.AmneziaWGOptions, logger log.ContextLogger) {
	for _, warning := range awgSizeWarnings(o) {
		logger.Warn(warning)
	}
}

// masqueQUICDynamic reports whether the id/ip/ib masquerade is the QUIC profile,
// whose decoy is generated per handshake by awgDecoyFunc instead of being baked
// into a static i1 CPS string (a QUIC Initial must change DCID, random and
// ciphertext per session; a static blob repeats byte-for-byte on every rekey).
func masqueQUICDynamic(o option.AmneziaWGOptions) bool {
	return strings.ToLower(strings.TrimSpace(o.Ip)) == masqueProtoQUIC && strings.TrimSpace(o.Id) != ""
}

// awgDecoyFunc returns the per-handshake decoy generator for the endpoint's
// AmneziaWG options, or nil when the config has no dynamic decoy (no id/ip/ib
// masquerade, or a non-QUIC profile, which stays a static CPS decoy). The
// options were validated by newAWGLayer first, so a
// generation failure here is logged and the handshake goes out without a decoy
// rather than failing.
func awgDecoyFunc(o option.AmneziaWGOptions, logger log.ContextLogger) func() [][]byte {
	if !masqueQUICDynamic(o) {
		return nil
	}
	domain := strings.TrimSpace(o.Id)
	browser := strings.ToLower(strings.TrimSpace(o.Ib))
	return func() [][]byte {
		packet, err := buildInitialPacket(domain, browser, defaultQUICGenParams())
		if err != nil {
			if logger != nil {
				logger.Error("amneziawg: generate quic decoy: ", err)
			}
			return nil
		}
		return [][]byte{packet}
	}
}
