//go:build with_awg && with_tailscale && with_tailscale_awg

package wireguard

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	mrand "math/rand/v2"
	"regexp"
	"strconv"
	"strings"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing/common/buf"
)

var profileIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// TailscaleAWGProfile is an immutable, validated per-endpoint profile.
type TailscaleAWGProfile struct {
	Mode        string
	ID          string
	Fingerprint string
	Framing     *tailscale.PeerFraming
}

// CompileTailscaleAWGProfile validates a typed profile before building the endpoint.
func CompileTailscaleAWGProfile(o option.TailscaleAWGOptions, mtu int, logger log.ContextLogger) (*TailscaleAWGProfile, error) {
	if o.Version != 2 && o.Version != 3 {
		return nil, errors.New("awg.version must be 2 or 3")
	}
	if o.ProfileID != "" && !profileIDPattern.MatchString(o.ProfileID) {
		return nil, errors.New("awg.profile_id is invalid")
	}
	p := o.Parameters
	if len(p.HeaderProtectionKey) > 128 {
		return nil, errors.New("awg.parameters.header_protection_key is invalid")
	}
	for _, v := range []struct{ name, value string }{{"i1", p.I1}, {"i2", p.I2}, {"i3", p.I3}, {"i4", p.I4}, {"i5", p.I5}, {"id", p.Id}, {"ip", p.Ip}, {"ib", p.Ib}, {"header_protection_key", p.HeaderProtectionKey}} {
		if strings.ContainsAny(v.value, "\r\n\x00") {
			return nil, fmt.Errorf("awg.parameters.%s contains control characters", v.name)
		}
	}
	for i, value := range []string{p.I1, p.I2, p.I3, p.I4, p.I5} {
		if value != "" {
			if err := validateProfileCPS(value); err != nil {
				return nil, fmt.Errorf("awg.parameters.i%d is invalid", i+1)
			}
		}
	}
	if o.Version == 2 && (p.HeaderProtectionKey != "" || p.ContentPaddingAddition != "" || p.RekeyAfterTime != "" || p.RekeyTimeout != "" || p.RejectAfterTime != "" || p.KeepaliveTimeout != "" || p.MaxHandshakeAttempts != "" || p.RandomTrailers || p.DisableCookies) {
		return nil, errors.New("awg.parameters contains AWG3 fields in version 2")
	}
	// Bound allocations and complete wire messages, not just individual uints.
	if p.Jc > 128 || uint64(p.Jc)*uint64(p.Jmax) > 1<<20 {
		return nil, errors.New("awg.parameters.jc/jmax exceed the per-handshake junk budget")
	}
	if p.Jmin > p.Jmax || p.Jmax > 65507 {
		return nil, errors.New("awg.parameters.jmin/jmax are invalid")
	}
	for _, v := range []struct {
		name     string
		n        uint32
		overhead int
	}{{"s1", p.S1, initiationSize}, {"s2", p.S2, responseSize}, {"s3", p.S3, cookieReplySize}, {"s4", p.S4, mtu + transportOverhead}} {
		if uint64(v.n)+uint64(v.overhead) > 65507 {
			return nil, fmt.Errorf("awg.parameters.%s exceeds the datagram budget", v.name)
		}
	}
	contentPaddingEffective := false
	if spec, err := p.ContentPaddingAddition.Spec(); err != nil {
		return nil, errors.New("awg.parameters.content_padding_addition is invalid")
	} else if spec != "" {
		parts := strings.Split(spec, "-")
		upper, _ := strconv.ParseUint(parts[len(parts)-1], 10, 32)
		contentPaddingEffective = upper > 0
		if upper+uint64(p.S4)+uint64(mtu+transportOverhead) > 65507 {
			return nil, errors.New("awg.parameters.content_padding_addition exceeds the datagram budget")
		}
	}
	effective := (p.Jc > 0 && p.Jmax > 0) || p.S1 > 0 || p.S2 > 0 || p.S3 > 0 || p.S4 > 0 || p.I1 != "" || p.I2 != "" || p.I3 != "" || p.I4 != "" || p.I5 != "" || p.Ip != "" || p.HeaderProtectionKey != "" || contentPaddingEffective || p.RandomTrailers
	headers := []option.AWGRange{p.H1, p.H2, p.H3, p.H4}
	type interval struct{ lo, hi uint64 }
	var ranges []interval
	for i, h := range headers {
		spec, err := h.Spec()
		if err != nil {
			return nil, fmt.Errorf("awg.parameters.h%d is invalid", i+1)
		}
		if spec == "" {
			spec = strconv.Itoa(i + 1)
		}
		parts := strings.Split(spec, "-")
		lo, _ := strconv.ParseUint(parts[0], 10, 32)
		hi := lo
		if len(parts) == 2 {
			hi, _ = strconv.ParseUint(parts[1], 10, 32)
		}
		if lo != uint64(i+1) || hi != uint64(i+1) {
			effective = true
		}
		for _, prev := range ranges {
			if lo <= prev.hi && prev.lo <= hi {
				return nil, errors.New("awg.parameters.h1-h4 overlap")
			}
		}
		ranges = append(ranges, interval{lo, hi})
	}
	if !p.IsSet() || !effective {
		return nil, errors.New("awg.parameters must enable non-standard framing or decoys")
	}
	layer, err := newAWGLayer(p, logger)
	if err != nil {
		// The standalone codec retains its existing diagnostics; profiles must
		// never echo CPS contents, domain values, ranges, or a header key.
		field := "parameters"
		for _, name := range []string{"header_protection_key", "jmin", "jmax", "i1", "i2", "i3", "i4", "i5", "s1", "s2", "s3", "s4", "h1", "h2", "h3", "h4", "content_padding_addition", "rekey_after_time", "rekey_timeout", "reject_after_time", "keepalive_timeout", "max_handshake_attempts"} {
			if strings.Contains(strings.ToLower(err.Error()), name) {
				field = "parameters." + name
				break
			}
		}
		return nil, fmt.Errorf("awg.%s is invalid", field)
	}
	// Tailscale has an established tunnel MTU. Leave room for the WireGuard
	// overhead and keep padding inside the carrier's normal datagram budget.
	window := max(1400, mtu+transportOverhead)
	framing := &tailscale.PeerFraming{
		Encode: func(kind uint32, packet *buf.Buffer, headroom int) *buf.Buffer {
			source := paddingSources.Get()
			defer paddingSources.Put(source)
			return layer.encodeWithHeadroom(kind, packet, window, headroom, source.(*mrand.ChaCha8))
		},
		Decode: func(packet *buf.Buffer, isLive func(uint32) bool) (uint32, bool) {
			return layer.decode(packet, false, isLive)
		},
		Burst:          layer.burst,
		ReceiveSize:    layer.receiveSize,
		HandshakeType:  func(kind uint32) uint32 { return layer.header[kind].pick() },
		Timings:        layer.timings,
		DisableCookies: layer.disableCookies,
	}
	if layer.padsContent() {
		framing.ContentRoom = layer.contentRoom()
		framing.PadContent = func(packet *buf.Buffer) { layer.padContent(packet, window) }
	}
	return &TailscaleAWGProfile{Fingerprint: profileFingerprint(o.Version, p, layer), Mode: fmt.Sprintf("awg%d", o.Version), ID: o.ProfileID, Framing: framing}, nil
}

// profileFingerprint preserves the 1.14 canonical representation for profiles
// already saved by clients. Its input is validated and never leaves the core.
func profileFingerprint(version int, o option.AmneziaWGOptions, layer *awgLayer) string {
	hash := sha256.New()
	fmt.Fprintf(hash, "%d\n", version)
	write := func(key, value string) {
		if value != "" {
			fmt.Fprintf(hash, "\n%s=%s", key, value)
		}
	}
	for _, field := range []struct {
		key   string
		value uint32
	}{
		{"jc", o.Jc}, {"jmin", o.Jmin}, {"jmax", o.Jmax}, {"s1", o.S1}, {"s2", o.S2}, {"s3", o.S3}, {"s4", o.S4},
	} {
		if field.value != 0 {
			write(field.key, strconv.FormatUint(uint64(field.value), 10))
		}
	}
	for i, value := range []option.AWGRange{o.H1, o.H2, o.H3, o.H4} {
		spec, _ := value.Spec()
		write(fmt.Sprintf("h%d", i+1), spec)
	}
	i1 := o.I1
	if !masqueQUICDynamic(o) {
		if masque, _ := masqueI1(o); masque != "" {
			i1 = masque
		}
	}
	for i, value := range []string{i1, o.I2, o.I3, o.I4, o.I5} {
		write(fmt.Sprintf("i%d", i+1), value)
	}
	if layer.headerKey != nil {
		write("header_protection_key", hex.EncodeToString(layer.headerKey[:]))
	}
	for _, field := range []struct {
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
		spec, _ := field.value.Spec()
		write(field.key, spec)
	}
	if o.RandomTrailers {
		write("random_trailers", "1")
	}
	if o.DisableCookies {
		write("disable_cookies", "1")
	}
	return hex.EncodeToString(hash.Sum(nil))
}
