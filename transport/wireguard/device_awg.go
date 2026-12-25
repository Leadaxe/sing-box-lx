//go:build with_awg

package wireguard

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"math"
	"strings"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/wireguard-go/device"
)

// awgHeaderCipherKeySize / awgHeaderCipherNonceSize mirror the vendored
// wireguard-go's HeaderCipherKeySize / HeaderCipherNonceSize: the header
// protection key is 32 bytes and its per-datagram nonce is the first 12 bytes
// of the S1–S4 padding, so each padding must be at least that long.
const (
	awgHeaderCipherKeySize   = 32
	awgHeaderCipherNonceSize = 12
)

// awgIpcLines renders the AmneziaWG device-global obfuscation parameters as
// amneziawg-go IpcSet config lines, ready to be appended to the WireGuard
// device configuration (after private_key/listen_port, before peer sections).
//
// Output format (one key per line, leading "\n", no trailing newline):
//
//	\njc=<n>\njmin=<n>\njmax=<n>\ns1=<n>\ns2=<n>\ns3=<n>\ns4=<n>\nh1=<spec>\nh2=<spec>\nh3=<spec>\nh4=<spec>
//	\ni1=<str>\ni2=<str>...
//	\nheader_protection_key=<hex>\ncontent_padding_addition=<spec>\nrekey_after_time=<spec>...
//	\nrandom_trailers=1\ndisable_cookies=1
//
// Numeric keys are emitted only when non-zero. The h1..h4 values are magic
// header specs — a single uint32 ("N") or an inclusive range ("N-M", AWG 2.0)
// — emitted in the exact format UintRange.FromString expects on the uapi
// side; unset headers are omitted. The I1..I5 keys are emitted only when
// non-empty and are written verbatim — their value is case-sensitive
// (uppercase keywords) and must not be normalised. The AWG 3.x keys follow:
// the header protection key is converted from the config's base64 (the
// `awg genkey` / .conf form) to the uapi hex form, the ranged knobs use the
// same "N" / "N-M" spec as the headers, the two switches are emitted only
// when on. Returns "" when no AWG parameter is set, so a plain WireGuard
// endpoint produces byte-identical config to upstream even in a `with_awg`
// build.
//
// These keys correspond to the AmneziaWG handshake-obfuscation knobs parsed by
// amneziawg-go's device.IpcSetOperation (v3 for the AWG 3.x keys). With
// `with_awg` the wireguard-go dependency is replaced by the vendored fork,
// which understands them; upstream wireguard-go would reject the unknown keys
// at IpcSet time.
func awgIpcLines(o option.AmneziaWGOptions) (string, error) {
	if !o.IsSet() {
		return "", nil
	}
	if err := validateSizes(o); err != nil {
		return "", err
	}
	headerKeyHex, err := awgHeaderProtectionKeyHex(o)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	writeUint := func(key string, value uint32) {
		if value != 0 {
			b.WriteString("\n")
			b.WriteString(key)
			b.WriteString("=")
			b.WriteString(F.ToString(value))
		}
	}
	writeStr := func(key, value string) {
		if value != "" {
			b.WriteString("\n")
			b.WriteString(key)
			b.WriteString("=")
			b.WriteString(value)
		}
	}
	writeRange := func(key string, value option.AWGRange) error {
		spec, err := value.Spec()
		if err != nil {
			return E.Cause(err, key)
		}
		writeStr(key, spec)
		return nil
	}
	// WireSock-style id/ip/ib masquerade is sugar over I1: masqueI1 generates
	// the CPS string. It returns "" when no masquerade is set or when its decoy
	// is generated per handshake (ip=quic, see awgDecoyFunc), and errors on a
	// conflict with an explicit I1 or on invalid id/ip/ib. Every profile is one
	// packet, so I2 stays the user's.
	i1 := o.I1
	masque, err := masqueI1(o)
	if err != nil {
		return "", err
	}
	if masque != "" {
		i1 = masque
	}

	writeUint("jc", o.Jc)
	writeUint("jmin", o.Jmin)
	writeUint("jmax", o.Jmax)
	writeUint("s1", o.S1)
	writeUint("s2", o.S2)
	writeUint("s3", o.S3)
	writeUint("s4", o.S4)
	for _, header := range []struct {
		key   string
		value option.MagicHeader
	}{{"h1", o.H1}, {"h2", o.H2}, {"h3", o.H3}, {"h4", o.H4}} {
		if err := writeRange(header.key, header.value); err != nil {
			return "", err
		}
	}
	writeStr("i1", i1)
	writeStr("i2", o.I2)
	writeStr("i3", o.I3)
	writeStr("i4", o.I4)
	writeStr("i5", o.I5)

	// AmneziaWG 3.x (SPEC 080)
	writeStr("header_protection_key", headerKeyHex)
	for _, knob := range []struct {
		key   string
		value option.AWGRange
	}{
		{"content_padding_addition", o.ContentPaddingAddition},
		{"rekey_after_time", o.RekeyAfterTime},
		{"rekey_timeout", o.RekeyTimeout},
		{"reject_after_time", o.RejectAfterTime},
		{"keepalive_timeout", o.KeepaliveTimeout},
		{"max_handshake_attempts", o.MaxHandshakeAttempts},
	} {
		if err := writeRange(knob.key, knob.value); err != nil {
			return "", err
		}
	}
	if o.RandomTrailers {
		writeStr("random_trailers", "1")
	}
	if o.DisableCookies {
		writeStr("disable_cookies", "1")
	}
	lines := b.String()
	if err := checkAWGLines(o, lines); err != nil {
		return "", err
	}
	return lines, nil
}

// checkAWGLines puts the lines through the device's own parser, so a value the
// start would refuse fails at endpoint build / `sing-box check` (SPEC 207). A
// line break in a template would make device keys of what follows it.
func checkAWGLines(o option.AmneziaWGOptions, lines string) error {
	for i, template := range []string{o.I1, o.I2, o.I3, o.I4, o.I5} {
		if strings.Contains(template, "\n") {
			return E.New("amneziawg: i", i+1, " must not contain a line break")
		}
	}
	err := device.CheckObfuscation(strings.TrimPrefix(lines, "\n"))
	if err == nil {
		return nil
	}
	var ipcError *device.IPCError
	if errors.As(err, &ipcError) {
		err = ipcError.Unwrap() // without "IPC error -22"
	}
	return E.Cause(err, "amneziawg")
}

// awgHeaderProtectionKeyHex validates the AWG 3.x header_protection_key and
// returns it in the uapi hex form ("" when unset). The config carries the key
// as base64, the way `awg genkey` prints it and the .conf / Amnezia export
// store it; the device expects hex like every other key. A key needs every
// S1–S4 padding to carry the 12-byte header cipher nonce, which the vendored
// device also enforces at IpcSet — checking here turns the late device error
// into a `sing-box check` failure naming the field.
func awgHeaderProtectionKeyHex(o option.AmneziaWGOptions) (string, error) {
	if o.HeaderProtectionKey == "" {
		return "", nil
	}
	key, err := base64.StdEncoding.DecodeString(o.HeaderProtectionKey)
	if err != nil {
		return "", E.Cause(err, "amneziawg: decode header_protection_key (expected base64, as printed by `awg genkey`)")
	}
	if len(key) != awgHeaderCipherKeySize {
		return "", E.New("amneziawg: header_protection_key must decode to ", awgHeaderCipherKeySize, " bytes, got ", len(key))
	}
	zero := true
	for _, c := range key {
		if c != 0 {
			zero = false
			break
		}
	}
	if zero {
		return "", E.New("amneziawg: header_protection_key is all zeros (the device treats that as \"off\"); omit the field instead")
	}
	for _, padding := range []struct {
		key   string
		value uint32
	}{{"s1", o.S1}, {"s2", o.S2}, {"s3", o.S3}, {"s4", o.S4}} {
		if padding.value < awgHeaderCipherNonceSize {
			return "", E.New("amneziawg: ", padding.key, "=", F.ToString(padding.value), " is too short for header_protection_key: each of s1-s4 must be at least ",
				awgHeaderCipherNonceSize, " bytes (the padding carries the header cipher nonce)")
		}
	}
	return hex.EncodeToString(key), nil
}

// awgKeepaliveSpec validates the per-peer persistent_keepalive_interval and
// returns its canonical IpcSet spec: "N" (plain WireGuard), "min-max" (AWG
// 3.x — the device re-picks the interval from the range at every arming) or
// "" when off. The device keeps the interval in 16 bits, as WireGuard does.
func awgKeepaliveSpec(keepalive option.AWGRange) (string, error) {
	return keepalive.SpecMax(math.MaxUint16)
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
	// awgMaxTransportPadding is the largest s4 an empty data message still fits
	// with: the datagram, and the device's buffer behind the send headroom. A
	// few bytes above it the payload offset leaves the buffer, a panic.
	awgMaxTransportPadding = min(awgMaxUDPPayload6, device.MaxMessageSize-device.MessageEncapsulatingTransportSize) -
		device.MessageTransportSize
	// awgReceiveBuffer is what one datagram is received into when the bind reads
	// them one by one (Windows, iOS); elsewhere it is larger than a datagram.
	awgReceiveBuffer = device.MaxMessageSize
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
		{"s1", o.S1, awgMaxUDPPayload6 - device.MessageInitiationSize, false},
		{"s2", o.S2, awgMaxUDPPayload6 - device.MessageResponseSize, false},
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
// handshake cannot complete with them, or not every time. receiveBuffer is
// awgReceiveBuffer, a parameter for the tests.
func awgSizeWarnings(o option.AmneziaWGOptions, receiveBuffer uint32) []string {
	var warnings []string
	warn := func(key string, value, limit uint32, reason string) {
		if value > limit {
			warnings = append(warnings, F.ToString("amneziawg: ", key, " (", value, ") is over ", limit, ": ", reason))
		}
	}
	if o.Jc > 0 {
		warn("jmax", o.Jmax, awgMaxUDPPayload4, "a junk packet above that size is not sent over IPv4, and the handshake is not sent after it")
	}
	warn("s1", o.S1, awgMaxUDPPayload4-device.MessageInitiationSize, "the handshake initiation does not fit a datagram over IPv4, the node will not come up")
	if limit := receiveBuffer - device.MessageResponseSize; o.S2 > limit {
		warn("s2", o.S2, limit, "the server's handshake response does not fit the receive buffer on this system, the node will not come up")
	} else {
		warn("s2", o.S2, awgMaxUDPPayload4-device.MessageResponseSize, "the server's handshake response does not fit a datagram over IPv4, the node will not come up")
	}
	return warnings
}

// warnAWGSizes logs awgSizeWarnings when the endpoint is built.
func warnAWGSizes(o option.AmneziaWGOptions, logger log.ContextLogger) {
	for _, warning := range awgSizeWarnings(o, awgReceiveBuffer) {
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
// options were validated by awgIpcLines before the device exists, so a
// generation failure here is logged and the handshake goes out without a decoy
// rather than failing.
func awgDecoyFunc(o option.AmneziaWGOptions, logger log.ContextLogger) device.DecoyPacketsFunc {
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
