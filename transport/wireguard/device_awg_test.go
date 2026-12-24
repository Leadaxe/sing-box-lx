//go:build with_awg

package wireguard

import (
	"math"
	"testing"

	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// Options built in code (libbox/launcher) bypass JSON validation; the
// layer must reject garbage with the key name.
func TestAWGLayerInvalidHeader(t *testing.T) {
	t.Parallel()
	_, err := newAWGLayer(option.AmneziaWGOptions{H3: "100-50"}, nil)
	require.Error(t, err)
	require.ErrorContains(t, err, "h3")
}

// jmin > jmax makes amneziawg-go's rand.Int argument <= 0, which panics in the
// retransmit-timer goroutine. newAWGLayer must reject it at config time instead
// — and must not panic doing so.
func TestAWGLayerJminGreaterThanJmax(t *testing.T) {
	t.Parallel()
	require.NotPanics(t, func() {
		_, err := newAWGLayer(option.AmneziaWGOptions{Jc: 5, Jmin: 70, Jmax: 40}, nil)
		require.Error(t, err)
		require.ErrorContains(t, err, "jmin")
		require.ErrorContains(t, err, "jmax")
	})
}

// A valid junk range (jmin <= jmax, the shape every real awg2 export uses) and
// a fully-disabled junk config must both pass.
func TestAWGLayerValidJunkRange(t *testing.T) {
	t.Parallel()
	_, err := newAWGLayer(option.AmneziaWGOptions{Jc: 4, Jmin: 40, Jmax: 70}, nil)
	require.NoError(t, err)
	_, err = newAWGLayer(option.AmneziaWGOptions{H1: "1"}, nil) // junk off, only a header
	require.NoError(t, err)
}

// Values that crash the process, take its memory or fit no datagram are a
// config error naming the field (SPEC 008); everything that can work, or only
// keeps this node from coming up, passes.
func TestAWGLayerSizeLimits(t *testing.T) {
	t.Parallel()
	for _, o := range []option.AmneziaWGOptions{
		{Jc: 129},
		{Jc: 1000, Jmax: 1280},
		{Jc: 65535},
		{Jc: 128, Jmax: 65535},
		{Jc: 1, Jmax: 65535},
		{Jmax: 70000}, // without jc no junk is built
		{S1: 65379},
		{S2: 65435},
		{S3: 65535},
		{S4: awgMaxTransportPadding},
	} {
		_, err := newAWGLayer(o, nil)
		require.NoError(t, err, "%+v", o)
	}
	for _, rejected := range []struct {
		options option.AmneziaWGOptions
		message string
	}{
		{option.AmneziaWGOptions{Jc: 65536}, "jc (65536) must be <= 65535"},
		{option.AmneziaWGOptions{Jc: math.MaxUint32}, "jc (4294967295)"},
		{option.AmneziaWGOptions{Jc: 129, Jmax: 65535}, "jc (129) * jmax (65535)"},
		{option.AmneziaWGOptions{Jc: 65535, Jmax: 65535}, "jc (65535) * jmax (65535)"},
		{option.AmneziaWGOptions{Jc: 1, Jmax: 65536}, "jmax (65536) must be <= 65535"},
		{option.AmneziaWGOptions{S1: 65380}, "s1 (65380) must be <= 65379"},
		{option.AmneziaWGOptions{S2: 65436}, "s2 (65436) must be <= 65435"},
		{option.AmneziaWGOptions{S3: 65536}, "s3 (65536) must be <= 65535"},
		{option.AmneziaWGOptions{S4: awgMaxTransportPadding + 1}, "s4 ("},
		{option.AmneziaWGOptions{S4: math.MaxUint32}, "s4 (4294967295)"},
	} {
		_, err := newAWGLayer(rejected.options, nil)
		require.ErrorContains(t, err, "amneziawg: "+rejected.message)
	}
}

// A plain WireGuard endpoint has no layer, in a with_awg build too.
func TestAWGLayerPlainWireGuard(t *testing.T) {
	t.Parallel()
	layer, err := newAWGLayer(option.AmneziaWGOptions{}, nil)
	require.NoError(t, err)
	require.Nil(t, layer)
}

func TestAWGLayerHeadersOverlap(t *testing.T) {
	t.Parallel()
	_, err := newAWGLayer(option.AmneziaWGOptions{H1: "10-20", H4: "20-30"}, nil)
	require.ErrorContains(t, err, "h1 and h4 must not overlap")
	_, err = newAWGLayer(option.AmneziaWGOptions{H1: "2"}, nil) // h2 stands at 2 when unset
	require.ErrorContains(t, err, "h1 and h2 must not overlap")
}

// ip=quic is generated for every handshake: ONE fresh Initial with the whole
// ClientHello in one QUIC packet (a multi-packet start is dropped on the WARP
// path, LxBox §618). The other profiles are templates.
func TestAWGLayerQUICDynamicDecoy(t *testing.T) {
	t.Parallel()
	const sni = "www.google.com"
	for _, ib := range []string{"chrome", "chrome-full", "firefox", ""} {
		layer, err := newAWGLayer(option.AmneziaWGOptions{Id: sni, Ip: "quic", Ib: ib}, nil)
		require.NoError(t, err, "ib=%q", ib)
		require.Empty(t, layer.templates, "ib=%q: quic decoy is not a static i1", ib)
		a, b := layer.burst(), layer.burst()
		require.Len(t, a, 1, "ib=%q: one Initial per handshake", ib)
		require.Len(t, b, 1)
		da, db := decryptInitial(t, a[0]), decryptInitial(t, b[0])
		require.Equal(t, sni, extractSNI(t, da.clientHello), "ib=%q: decoy carries the SNI", ib)
		require.NotEqual(t, da.dcid, db.dcid, "ib=%q: fresh DCID per handshake", ib)
		require.NotEqual(t, a[0], b[0], "ib=%q: fresh ciphertext per handshake", ib)
		switch ib {
		case "chrome", "chrome-full":
			assertChaosLayout(t, da)
		default:
			assertPlainLayout(t, da)
		}
	}
}

// dns, stun and sip are one packet in the place of i1; i2 stays the user's.
func TestAWGLayerStaticProfiles(t *testing.T) {
	t.Parallel()
	for _, o := range []option.AmneziaWGOptions{{Id: "a.com", Ip: "dns"}, {Ip: "stun"}} {
		layer, err := newAWGLayer(o, nil)
		require.NoError(t, err)
		require.Len(t, layer.burst(), 1, "ip=%s", o.Ip)
	}
	const host = "pbx.example.com"
	layer, err := newAWGLayer(option.AmneziaWGOptions{Id: host, Ip: "sip", I2: "<b 0x0844>"}, nil)
	require.NoError(t, err)
	burst := layer.burst()
	require.Len(t, burst, 2)
	assertSIPInvite(t, string(burst[0]), host)
	require.Equal(t, []byte{0x08, 0x44}, burst[1])
}

func TestPacketTemplateErrors(t *testing.T) {
	t.Parallel()
	for _, spec := range []string{"<b 0x0>", "<b 0xzz>", "<b>", "<r -1>", "<r 70000>", "<r x>", "<zz 1>", "<b 0x00", "<>"} {
		_, err := newAWGLayer(option.AmneziaWGOptions{I4: spec}, nil)
		require.ErrorContains(t, err, "i4", spec)
	}
}

// A value the handshake cannot complete with is a warning naming the field, not
// an error: one dead node must not take the rest of the config with it.
func TestAwgSizeWarnings(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		options option.AmneziaWGOptions
		message string // "" = no warning
	}{
		{option.AmneziaWGOptions{Jc: 1000, Jmax: 1280, S1: 1900, S2: 1900, S3: 65535}, ""},
		{option.AmneziaWGOptions{Jc: 1, Jmax: 65507}, ""},
		{option.AmneziaWGOptions{Jmax: 70000}, ""},
		{option.AmneziaWGOptions{Jc: 1, Jmax: 65508}, "jmax (65508) is over 65507"},
		{option.AmneziaWGOptions{S1: 65360}, "s1 (65360) is over 65359"},
		{option.AmneziaWGOptions{S2: 65416}, "s2 (65416) is over 65415"},
	} {
		_, err := newAWGLayer(c.options, nil)
		require.NoError(t, err, "%+v", c.options)
		warnings := awgSizeWarnings(c.options)
		if c.message == "" {
			require.Empty(t, warnings, "%+v", c.options)
			continue
		}
		require.Len(t, warnings, 1, "%+v", c.options)
		require.Contains(t, warnings[0], "amneziawg: "+c.message)
	}
}
