//go:build with_awg

package wireguard

// AmneziaWG as a layer around the WireGuard module (sing-box-lx SPEC 155).
//
// sing-wireguard knows nothing about AmneziaWG. Every datagram leaves through
// its Endpoint and arrives through the udp transport, and this layer stands in
// both places: on the way out it puts the random padding S1–S4 in front of a
// message, writes a type word from H1–H4, masks the header (AWG 3.x) and adds a
// random trailer to a handshake; on the way in it takes all that off and hands
// the module a plain WireGuard message. The type word of a handshake message is
// covered by its MACs, so the module takes them over the word of the wire
// (Options.HandshakeType, Datagram.WireType of the fork).
//
// The wire format and the classification order are those of amneziawg-go v3,
// ported from our wireguard-go fork, which the 1.14 line ships; awg_reference
// tests hold the two against each other.

import (
	crand "crypto/rand"
	"encoding/base64"
	"encoding/binary"
	mrand "math/rand/v2"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	wg "github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/crypto/chacha20"
)

type awgRange struct {
	min, max uint32
}

func (r awgRange) isSet() bool              { return r != awgRange{} }
func (r awgRange) contains(v uint32) bool   { return r.min <= v && v <= r.max }
func (r awgRange) overlaps(o awgRange) bool { return r.min <= o.max && o.min <= r.max }

func (r awgRange) pick() uint32 {
	return wg.Range{Min: r.min, Max: r.max}.Pick()
}

func parseAWGRange(value option.AWGRange) (awgRange, error) {
	spec, err := value.Spec()
	if err != nil || spec == "" {
		return awgRange{}, err
	}
	low, high, isRange := strings.Cut(spec, "-")
	if !isRange {
		high = low
	}
	var result awgRange
	result.min, err = parseUint32(low)
	if err != nil {
		return awgRange{}, err
	}
	result.max, err = parseUint32(high)
	return result, err
}

// awgLayer holds the AmneziaWG parameters of one endpoint. It is immutable.
type awgLayer struct {
	padding [5]int      // by message kind: S1, S2, S3, S4
	header  [5]awgRange // by message kind: H1, H2, H3, H4

	headerKey      *[chacha20.KeySize]byte // AWG 3.x header protection; nil: off
	contentPadding awgRange
	randomTrailers bool
	disableCookies bool
	timings        wg.Timings

	junkCount, junkMin, junkMax int
	templates                   []packetTemplate // i1..i5
	decoy                       func() [][]byte  // per-handshake decoys (SPEC 009); nil: none
}

// newAWGLayer checks the options and builds the layer; nil without AmneziaWG
// parameters, and the endpoint is plain WireGuard then.
func newAWGLayer(o option.AmneziaWGOptions, logger log.ContextLogger) (*awgLayer, error) {
	if !o.IsSet() {
		return nil, nil
	}
	err := validateSizes(o)
	if err != nil {
		return nil, err
	}
	l := &awgLayer{
		padding:        [5]int{0, int(o.S1), int(o.S2), int(o.S3), int(o.S4)},
		randomTrailers: o.RandomTrailers,
		disableCookies: o.DisableCookies,
		junkCount:      int(o.Jc),
		junkMin:        int(o.Jmin),
		junkMax:        int(o.Jmax),
	}
	l.headerKey, err = awgHeaderProtectionKey(o)
	if err != nil {
		return nil, err
	}
	for i, header := range []option.MagicHeader{o.H1, o.H2, o.H3, o.H4} {
		kind := uint32(i + 1)
		l.header[kind], err = parseAWGRange(header)
		if err != nil {
			return nil, E.Cause(err, "h", kind)
		}
		if !l.header[kind].isSet() {
			l.header[kind] = awgRange{kind, kind}
		}
		for previous := uint32(1); previous < kind; previous++ {
			if l.header[kind].overlaps(l.header[previous]) {
				return nil, E.New("amneziawg: h", previous, " and h", kind, " must not overlap")
			}
		}
	}
	for _, field := range []struct {
		key    string
		value  option.AWGRange
		target func(r awgRange)
	}{
		{"content_padding_addition", o.ContentPaddingAddition, func(r awgRange) { l.contentPadding = r }},
		{"rekey_after_time", o.RekeyAfterTime, func(r awgRange) { l.timings.RekeyAfterTime = wg.Range{Min: r.min, Max: r.max} }},
		{"rekey_timeout", o.RekeyTimeout, func(r awgRange) { l.timings.RekeyTimeout = wg.Range{Min: r.min, Max: r.max} }},
		{"reject_after_time", o.RejectAfterTime, func(r awgRange) { l.timings.RejectAfterTime = wg.Range{Min: r.min, Max: r.max} }},
		{"keepalive_timeout", o.KeepaliveTimeout, func(r awgRange) { l.timings.KeepaliveTimeout = wg.Range{Min: r.min, Max: r.max} }},
		{"max_handshake_attempts", o.MaxHandshakeAttempts, func(r awgRange) { l.timings.MaxHandshakeAttempts = wg.Range{Min: r.min, Max: r.max} }},
	} {
		value, err := parseAWGRange(field.value)
		if err != nil {
			return nil, E.Cause(err, field.key)
		}
		field.target(value)
	}
	// WireSock-style id/ip/ib masquerade is sugar over i1: masqueI1 returns the
	// template, or "" when no masquerade is set or when its decoy is generated
	// per handshake (ip=quic, awgDecoyFunc), and an error on a conflict with an
	// explicit i1 or on invalid id/ip/ib.
	i1 := o.I1
	masquerade, err := masqueI1(o)
	if err != nil {
		return nil, err
	}
	if masquerade != "" {
		i1 = masquerade
	}
	for i, spec := range []string{i1, o.I2, o.I3, o.I4, o.I5} {
		if spec == "" {
			continue
		}
		template, err := parsePacketTemplate(spec)
		if err != nil {
			return nil, E.Cause(err, "amneziawg: parse i", i+1)
		}
		l.templates = append(l.templates, template)
	}
	l.decoy = awgDecoyFunc(o, logger)
	return l, nil
}

// awgHeaderProtectionKey returns the AWG 3.x header protection key, nil when
// unset. The config carries it as base64, the way `awg genkey` prints it. The
// nonce of the header cipher is the first 12 bytes of the padding, so a key
// needs every one of S1–S4 to be at least that long.
func awgHeaderProtectionKey(o option.AmneziaWGOptions) (*[chacha20.KeySize]byte, error) {
	if o.HeaderProtectionKey == "" {
		return nil, nil
	}
	content, err := base64.StdEncoding.DecodeString(o.HeaderProtectionKey)
	if err != nil {
		return nil, E.Cause(err, "amneziawg: decode header_protection_key (expected base64, as printed by `awg genkey`)")
	}
	if len(content) != chacha20.KeySize {
		return nil, E.New("amneziawg: header_protection_key must decode to ", chacha20.KeySize, " bytes, got ", len(content))
	}
	key := [chacha20.KeySize]byte(content)
	if key == [chacha20.KeySize]byte{} {
		return nil, E.New("amneziawg: header_protection_key is all zeros (amneziawg-go treats that as \"off\"); omit the field instead")
	}
	for i, padding := range []uint32{o.S1, o.S2, o.S3, o.S4} {
		if padding < chacha20.NonceSize {
			return nil, E.New("amneziawg: s", i+1, "=", padding, " is too short for header_protection_key: each of s1-s4 must be at least ",
				chacha20.NonceSize, " bytes (the padding carries the header cipher nonce)")
		}
	}
	return &key, nil
}

// apply puts the layer into the options of the module.
func (l *awgLayer) apply(options *wg.Options[struct{}]) {
	options.Timings = l.timings
	options.DisableCookies = l.disableCookies
	options.HandshakeType = func(kind uint32) uint32 { return l.header[kind].pick() }
	options.FrontHeadroom += l.padding[kindTransport]
	if l.padsContent() {
		options.RearHeadroom += l.contentRoom()
		options.MTU = 0 // the padding of the content replaces WireGuard's multiple of 16
	}
}

func (l *awgLayer) padsContent() bool {
	return l.contentPadding.isSet() || l.randomTrailers
}

// contentRoom is the room kept behind every packet for the content padding.
// What does not fit is cut, so this decides how much of the obfuscation a
// packet can carry, never whether it is safe.
func (l *awgLayer) contentRoom() int {
	if l.contentPadding.isSet() {
		return int(min(l.contentPadding.max, 1024))
	}
	return defaultPathWindow
}

// receiveSize is the longest datagram of the configured format for a tunnel of
// the given MTU.
func (l *awgLayer) receiveSize(mtu int) int {
	return max(mtu+l.padding[kindTransport], l.padding[kindInitiation]+initiationSize,
		l.padding[kindResponse]+responseSize, l.padding[kindCookie]+cookieReplySize)
}

// padContent appends the AWG 3.x content padding to a packet before it is
// sealed: zeros inside the encrypted payload, which the receiver cuts by the
// length of the IP packet. window is the longest datagram the path is known to
// carry; a datagram never grows past it.
func (l *awgLayer) padContent(packet *buf.Buffer, window int) {
	size := l.padding[kindTransport] + transportOverhead + packet.Len()
	room := max(0, window-size)
	addition := 0
	if l.contentPadding.isSet() {
		addition = int(min(int64(l.contentPadding.pick()), int64(room)))
	} else if room > 0 {
		addition = mrand.IntN(room)
	}
	addition = min(addition, packet.FreeLen()-wg.Tailroom)
	if addition > 0 {
		clear(packet.Extend(addition))
	}
}

var paddingSources = sync.Pool{New: func() any {
	// The padding carries the nonce of the header cipher: the source has to be
	// unpredictable and must not repeat. ChaCha8 seeded by the system is both,
	// without a system call per packet.
	var seed [32]byte
	crand.Read(seed[:])
	return mrand.NewChaCha8(seed)
}}

// encode turns a WireGuard message into the datagram of the wire, in place when
// the buffer has the room. Handshake messages already carry their type word.
func (l *awgLayer) encode(kind uint32, message *buf.Buffer, window int, source *mrand.ChaCha8) *buf.Buffer {
	return l.encodeWithHeadroom(kind, message, window, 0, source)
}

func (l *awgLayer) encodeWithHeadroom(kind uint32, message *buf.Buffer, window, headroom int, source *mrand.ChaCha8) *buf.Buffer {
	size := message.Len()
	protected := transportHeaderSize
	trailer := 0
	if kind != kindTransport {
		protected = size
		if room := window - l.padding[kind] - size; l.randomTrailers && room > 0 {
			trailer = mrand.IntN(room)
		}
	}
	front := headroom + l.padding[kind]
	if message.Start() < front || message.FreeLen() < trailer {
		grown := buf.NewSize(front + size + trailer)
		grown.Resize(front, 0)
		grown.Write(message.Bytes())
		message.Release()
		message = grown
	}
	header := message.To(protected)
	switch kind {
	case kindTransport, kindCookie:
		binary.LittleEndian.PutUint32(header, l.header[kind].pick())
	}
	if trailer > 0 {
		source.Read(message.Extend(trailer))
	}
	if l.padding[kind] > 0 {
		padding := message.ExtendHeader(l.padding[kind])
		source.Read(padding)
		if l.headerKey != nil {
			cipher, err := chacha20.NewUnauthenticatedCipher(l.headerKey[:], padding[:chacha20.NonceSize])
			if err != nil {
				panic(err) // the lengths are constants
			}
			cipher.XORKeyStream(header, header)
		}
	}
	return message
}

// decode takes the obfuscation off an arrived datagram. It leaves a plain
// WireGuard message in the buffer and returns the type word a handshake message
// had on the wire, for its MACs. reserved: the sender puts the reserved bytes of
// WARP into it, where the format has a place for them. isLive tells the receiver indices of live
// sessions. False: not a message of this endpoint.
//
// A datagram that carries a live receiver index behind a transport type word is
// a data packet, whatever its size (SPEC 081): the order of amneziawg-go tries
// the handshake kinds first by size and type word, and with a wide H range or
// random trailers takes real data packets for them.
func (l *awgLayer) decode(datagram *buf.Buffer, reserved bool, isLive func(index uint32) bool) (wireType uint32, valid bool) {
	content := datagram.Bytes()
	var (
		cipher    *chacha20.Cipher
		keystream [8]byte
	)
	if l.headerKey != nil {
		if len(content) < chacha20.NonceSize {
			return 0, false
		}
		var err error
		cipher, err = chacha20.NewUnauthenticatedCipher(l.headerKey[:], content[:chacha20.NonceSize])
		if err != nil {
			return 0, false
		}
		cipher.XORKeyStream(keystream[:], keystream[:])
	}
	mask := binary.LittleEndian.Uint32(keystream[:])
	word := func(offset int) uint32 { return binary.LittleEndian.Uint32(content[offset:]) }
	typeOf := func(kind uint32) uint32 {
		value := word(l.padding[kind]) ^ mask
		if reserved && l.stampsReserved(kind) {
			value &= 0xff
		}
		return value
	}

	kind := uint32(0)
	transport := l.padding[kindTransport]
	isTransport := len(content) >= transport+transportOverhead && l.header[kindTransport].contains(typeOf(kindTransport))
	if isTransport && isLive(word(transport+4)^binary.LittleEndian.Uint32(keystream[4:])) {
		kind = kindTransport
	} else {
		for candidate, size := range handshakeSizes {
			expected := l.padding[candidate] + size
			if candidate != 0 && (len(content) == expected || l.randomTrailers && len(content) > expected) &&
				l.header[candidate].contains(typeOf(uint32(candidate))) {
				kind = uint32(candidate)
				break
			}
		}
		if kind == 0 && isTransport {
			kind = kindTransport
		}
	}
	if kind == 0 {
		return 0, false
	}
	datagram.Advance(l.padding[kind])
	message := datagram.Bytes()
	protected := transportHeaderSize
	if kind != kindTransport {
		message = message[:handshakeSizes[kind]]
		datagram.Truncate(len(message))
		protected = len(message)
	}
	if cipher != nil {
		for i := range keystream {
			message[i] ^= keystream[i]
		}
		cipher.XORKeyStream(message[len(keystream):protected], message[len(keystream):protected])
	}
	wireType = binary.LittleEndian.Uint32(message)
	if reserved && l.stampsReserved(kind) {
		wireType = kind
	}
	binary.LittleEndian.PutUint32(message, kind)
	return wireType, true
}

// burst returns what goes out ahead of a handshake initiation, one datagram per
// entry: the decoys generated for this handshake, the templates i1..i5 and the
// junk.
func (l *awgLayer) burst() [][]byte {
	var burst [][]byte
	add := func(packet []byte) {
		if len(packet) > 0 {
			burst = append(burst, packet)
		}
	}
	if l.decoy != nil {
		for _, packet := range l.decoy() {
			add(packet)
		}
	}
	// SPEC 209: a random value at every handshake, plus one with every packet.
	counter := mrand.Uint32()
	for _, template := range l.templates {
		if packet := template.build(counter); len(packet) > 0 {
			add(packet)
			counter++
		}
	}
	for range l.junkCount {
		junk := make([]byte, l.junkMin+mrand.IntN(l.junkMax-l.junkMin+1))
		crand.Read(junk)
		add(junk)
	}
	return burst
}

// stampsReserved reports whether the reserved bytes of Cloudflare WARP fit a
// message of this kind: they are the three zero bytes behind the type, so there
// is no place for them behind a padding or in a type word from H1–H4 (SPEC 026).
func (l *awgLayer) stampsReserved(kind uint32) bool {
	return l.padding[kind] == 0 && l.header[kind] == awgRange{kind, kind}
}

// longestRekeyTimeout is the longest wait for an answer to an initiation.
func (l *awgLayer) longestRekeyTimeout() time.Duration {
	if l == nil {
		return 0
	}
	return time.Duration(l.timings.RekeyTimeout.Max) * time.Second
}
