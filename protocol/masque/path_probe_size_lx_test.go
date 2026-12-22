package masque

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 197, ALGORITHM 2.1 — the full-size ping and the initial packet size.
func TestPathProbeSizes(t *testing.T) {
	t.Parallel()
	inet4, inet6 := netip.MustParsePrefix("172.16.0.2/32"), netip.MustParsePrefix("2606:4700:110::2/128")
	both := badoption.Listable[netip.Prefix]{inet4, inet6}
	for _, testCase := range []struct {
		name        string
		mtu         uint32
		protocol    string
		address     badoption.Listable[netip.Prefix]
		initial     int
		wantPing    uint32
		wantInitial int // 0 is the default of the endpoint, mtu + 51
	}{
		{"below the IPv6 minimum", 1200, "cf-connect-ip", both, 0, 1230, 1272},
		{"1280", 1280, "cf-connect-ip", both, 0, 1310, 1352},
		{"1300", 1300, "cf-connect-ip", both, 0, 1310, 1352},
		{"1305, the default is enough", 1305, "cf-connect-ip", both, 0, 1310, 1356},
		{"1310", 1310, "cf-connect-ip", both, 0, 1310, 0},
		{"1360", 1360, "cf-connect-ip", both, 0, 1360, 0},
		{"1408", 1408, "cf-connect-ip", both, 0, 1408, 0},
		{"1440", 1440, "cf-connect-ip", both, 0, 1408, 0},
		{"explicit, enough", 1300, "cf-connect-ip", both, 1400, 1310, 1400},
		{"explicit, exact", 1300, "cf-connect-ip", both, 1352, 1310, 1352},
		{"explicit, too small", 1300, "cf-connect-ip", both, 1351, 1300, 1351},
		{"explicit, the smallest", 1280, "cf-connect-ip", both, 1200, 1280, 1200},
		{"IPv4 only", 1300, "cf-connect-ip", badoption.Listable[netip.Prefix]{inet4}, 0, 1300, 0},
		{"not WARP", 1300, "", both, 0, 1300, 0},
		{"not WARP, 1280", 1280, "connect-ip", both, 0, 1280, 0},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			var options option.MASQUEClientEndpointOptions
			options.MTU, options.Protocol, options.Address = testCase.mtu, testCase.protocol, testCase.address
			options.HTTP3Options.InitialPacketSize = testCase.initial
			ping, initial := pathProbeSizesLx(options)
			require.Equal(t, testCase.wantPing, ping)
			require.Equal(t, testCase.wantInitial, initial)
		})
	}
}
