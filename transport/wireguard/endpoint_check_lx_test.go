//go:build with_awg

package wireguard

import (
	"context"
	"encoding/base64"
	"net/netip"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// SPEC 207: what the start of the device refuses is refused when the endpoint
// is built, by `sing-box check` and by a start. A lazy endpoint is refused by a
// check only: a start builds it, and it stays dead with the reason kept.
func TestNewEndpointChecksDeviceConfig(t *testing.T) {
	t.Parallel()
	key := func(length int) string {
		content := make([]byte, length)
		for i := range content {
			content[i] = byte(i + 1)
		}
		return base64.StdEncoding.EncodeToString(content)
	}
	built := false // whether the last call returned an endpoint
	build := func(mode string, awg option.AmneziaWGOptions, privateKey, publicKey, preSharedKey string) error {
		ctx := context.Background()
		if strings.HasPrefix(mode, "check") {
			ctx = adapter.ContextWithConfigCheck(ctx)
		}
		e, err := NewEndpoint(EndpointOptions{
			Context:    ctx,
			Logger:     logger.NOP(),
			LazyDevice: strings.HasSuffix(mode, "lazy"),
			Address:    []netip.Prefix{netip.MustParsePrefix("10.0.0.2/32")},
			PrivateKey: privateKey,
			AmneziaWG:  awg,
			Peers: []PeerOptions{{
				Endpoint:     M.ParseSocksaddr("192.0.2.1:51820"),
				PublicKey:    publicKey,
				PreSharedKey: preSharedKey,
				AllowedIPs:   []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")},
			}},
		})
		built = err == nil
		if err != nil {
			return err
		}
		defer e.Close()
		if mode == "run lazy" && e.ConfigError() != nil {
			require.Equal(t, e.ConfigError(), e.Rebuild(), "a dial does not build the device")
			require.True(t, e.TornDown())
			return e.ConfigError()
		}
		require.NoError(t, e.ConfigError())
		return nil
	}
	good := option.AmneziaWGOptions{I1: "<b 0x0844><t><r 4>", I2: "<c><rc 4><rd 4><c>", H1: "5-10", H2: "11", H3: "12", H4: "13"}
	for _, mode := range []string{"run", "run lazy", "check", "check lazy"} {
		require.NoError(t, build(mode, good, key(32), key(32), key(32)))
		for _, c := range []struct {
			awg     option.AmneziaWGOptions
			message string
		}{
			{option.AmneziaWGOptions{I1: "<b 0x0>"}, "I1: failed to build <b>"},
			{option.AmneziaWGOptions{I2: "<r 5"}, "I2: missing enclosing >"},
			{option.AmneziaWGOptions{I3: "<wt 10>"}, "amneziawg: failed to parse I3: unknown tag <wt>"},
			{option.AmneziaWGOptions{I4: "<c 8>"}, "I4: failed to build <c>: unexpected argument"},
			{option.AmneziaWGOptions{I4: "<r -1>"}, "I4: failed to build <r>"},
			{option.AmneziaWGOptions{I5: "<>"}, "I5: empty tag"},
			{option.AmneziaWGOptions{I5: "<t>\npublic_key=00"}, "i5 must not contain a line break"},
			{option.AmneziaWGOptions{H1: "10-20", H4: "20-30"}, "headers must not overlap: h1 and h4"},
			{option.AmneziaWGOptions{H1: "2"}, "headers must not overlap: h1 and h2"}, // h2 stands at 2 when unset
		} {
			require.ErrorContains(t, build(mode, c.awg, key(32), key(32), ""), c.message, mode)
			require.Equal(t, mode == "run lazy", built, mode)
		}
		// What was an error of a lazy endpoint before stays one.
		require.ErrorContains(t, build(mode, option.AmneziaWGOptions{Jmin: 2, Jmax: 1}, key(32), key(32), ""), "jmin")
		require.False(t, built, mode)
		none := option.AmneziaWGOptions{}
		require.ErrorContains(t, build(mode, none, key(31), key(32), ""), "parse private key")
		require.ErrorContains(t, build(mode, none, key(32), key(31), ""), "parse public key for peer 0")
		require.ErrorContains(t, build(mode, none, key(32), key(32), key(33)), "parse pre shared key for peer 0")
	}
}
