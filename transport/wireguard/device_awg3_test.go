//go:build with_awg

package wireguard

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// header_protection_key needs every S1–S4 to carry the 12-byte header cipher
// nonce; a short padding is a config error naming the field, caught at
// `sing-box check`.
func TestAWGLayerHeaderKeyRequiresPadding(t *testing.T) {
	t.Parallel()
	const key = "x3za0H7DznSii2eF/MOPWzlQp5sQeV7vjuJgRBvIpds="
	for _, o := range []struct {
		options option.AmneziaWGOptions
		field   string
	}{
		{option.AmneziaWGOptions{HeaderProtectionKey: key, S1: 55, S2: 42, S3: 40, S4: 8}, "s4"},
		{option.AmneziaWGOptions{HeaderProtectionKey: key, S1: 11, S2: 42, S3: 40, S4: 12}, "s1"},
		{option.AmneziaWGOptions{HeaderProtectionKey: key}, "s1"},
	} {
		_, err := newAWGLayer(o.options, nil)
		require.Error(t, err)
		require.ErrorContains(t, err, o.field)
		require.ErrorContains(t, err, "header_protection_key")
	}
	// exactly 12 everywhere is enough
	_, err := newAWGLayer(option.AmneziaWGOptions{HeaderProtectionKey: key, S1: 12, S2: 12, S3: 12, S4: 12}, nil)
	require.NoError(t, err)
}

func TestAWGLayerHeaderKeyFormat(t *testing.T) {
	t.Parallel()
	pad := option.AmneziaWGOptions{S1: 12, S2: 12, S3: 12, S4: 12}
	bad := pad
	bad.HeaderProtectionKey = "not base64!"
	_, err := newAWGLayer(bad, nil)
	require.Error(t, err)
	require.ErrorContains(t, err, "header_protection_key")

	short := pad
	short.HeaderProtectionKey = "AAAA"
	_, err = newAWGLayer(short, nil)
	require.Error(t, err)
	require.ErrorContains(t, err, "32 bytes")

	zero := pad
	zero.HeaderProtectionKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="
	_, err = newAWGLayer(zero, nil)
	require.Error(t, err)
	require.ErrorContains(t, err, "all zeros")
}

// Invalid ranges are rejected with the key name (options built in code
// bypass JSON validation).
func TestAWGLayerAWG3InvalidRange(t *testing.T) {
	t.Parallel()
	_, err := newAWGLayer(option.AmneziaWGOptions{RejectAfterTime: "180-150"}, nil)
	require.Error(t, err)
	require.ErrorContains(t, err, "reject_after_time")
	_, err = newAWGLayer(option.AmneziaWGOptions{ContentPaddingAddition: "ten"}, nil)
	require.Error(t, err)
	require.ErrorContains(t, err, "content_padding_addition")
}

// The per-peer keepalive: a number, a range or nothing.
func TestAwgKeepalive(t *testing.T) {
	t.Parallel()
	for spec, want := range map[option.AWGRange][2]time.Duration{
		"25": {25 * time.Second, 25 * time.Second}, "25-35": {25 * time.Second, 35 * time.Second},
		"": {}, "0": {}, "65535": {65535 * time.Second, 65535 * time.Second},
	} {
		shortest, longest, err := awgKeepalive(spec)
		require.NoError(t, err)
		require.Equal(t, want, [2]time.Duration{shortest, longest}, spec)
	}
	_, _, err := awgKeepalive("35-25")
	require.Error(t, err)
	for _, spec := range []option.AWGRange{"65536", "25-65536"} {
		_, _, err = awgKeepalive(spec)
		require.ErrorContains(t, err, "out of range", spec)
	}
}
