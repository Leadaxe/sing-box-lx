//go:build with_awg

package wireguard

import (
	"context"
	"encoding/base64"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// SPEC 207: what the start of the device refuses is refused when the endpoint
// is built, which is what `sing-box check` does; a lazy endpoint too, although
// its device is built by the first connection.
func TestNewEndpointChecksDeviceConfig(t *testing.T) {
	t.Parallel()
	key := func(length int) string {
		content := make([]byte, length)
		for i := range content {
			content[i] = byte(i + 1)
		}
		return base64.StdEncoding.EncodeToString(content)
	}
	build := func(lazy bool, awg option.AmneziaWGOptions, privateKey, publicKey, preSharedKey string) error {
		e, err := NewEndpoint(EndpointOptions{
			Context:    context.Background(),
			Logger:     logger.NOP(),
			LazyDevice: lazy,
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
		if err == nil {
			_ = e.Close()
		}
		return err
	}
	good := option.AmneziaWGOptions{I1: "<b 0x0844><t><r 4>", I2: "<rc 4><rd 4>", H1: "5-10", H2: "11", H3: "12", H4: "13"}
	for _, lazy := range []bool{false, true} {
		require.NoError(t, build(lazy, good, key(32), key(32), key(32)))
		for _, c := range []struct {
			awg     option.AmneziaWGOptions
			message string
		}{
			{option.AmneziaWGOptions{I1: "<b 0x0>"}, "I1: failed to build <b>"},
			{option.AmneziaWGOptions{I2: "<r 5"}, "I2: missing enclosing >"},
			{option.AmneziaWGOptions{I3: "<c>"}, "amneziawg: failed to parse I3: unknown tag <c>"},
			{option.AmneziaWGOptions{I4: "<r -1>"}, "I4: failed to build <r>"},
			{option.AmneziaWGOptions{I5: "<>"}, "I5: empty tag"},
			{option.AmneziaWGOptions{I5: "<t>\npublic_key=00"}, "i5 must not contain a line break"},
			{option.AmneziaWGOptions{H1: "10-20", H4: "20-30"}, "headers must not overlap: h1 and h4"},
			{option.AmneziaWGOptions{H1: "2"}, "headers must not overlap: h1 and h2"}, // h2 stands at 2 when unset
		} {
			require.ErrorContains(t, build(lazy, c.awg, key(32), key(32), ""), c.message)
		}
		none := option.AmneziaWGOptions{}
		require.ErrorContains(t, build(lazy, none, key(31), key(32), ""), "parse private key")
		require.ErrorContains(t, build(lazy, none, key(32), key(31), ""), "parse public key for peer 0")
		require.ErrorContains(t, build(lazy, none, key(32), key(32), key(33)), "parse pre shared key for peer 0")
	}
}
