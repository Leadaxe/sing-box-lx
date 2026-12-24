//go:build with_tailscale

package tailscale

import (
	"net/netip"
	"reflect"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-tailscale"
)

// lx: SPEC 115 — the path verdict follows the transport's choice: direct
// address, then peer relay, then DERP once the node has ever sent, else none.
func TestFillTailscalePeerPath_LX(t *testing.T) {
	handshake := time.Unix(1790000000, 0)
	sent := time.Unix(1790000100, 0)
	direct := netip.MustParseAddrPort("203.0.113.7:41641")
	cases := []struct {
		name string
		path tailscale.PeerPath
		want adapter.TailscalePeer
	}{
		{"direct", tailscale.PeerPath{Endpoint: direct, DERPRegionCode: "fra", LastActive: sent, LastHandshake: handshake},
			adapter.TailscalePeer{Path: "direct", Endpoint: "203.0.113.7:41641", DERPRegionCode: "fra", LastHandshake: handshake.Unix()}},
		{"direct chosen while idle", tailscale.PeerPath{Endpoint: direct, DERPRegionCode: "fra"},
			adapter.TailscalePeer{Path: "direct", Endpoint: "203.0.113.7:41641", DERPRegionCode: "fra"}},
		{"peer relay", tailscale.PeerPath{PeerRelay: "198.51.100.2:3340:7", DERPRegionCode: "ams", LastActive: sent},
			adapter.TailscalePeer{Path: "peer_relay", PeerRelay: "198.51.100.2:3340:7", DERPRegionCode: "ams"}},
		{"derp", tailscale.PeerPath{DERPRegionCode: "fra", LastActive: sent, LastHandshake: handshake},
			adapter.TailscalePeer{Path: "derp", DERPRegionCode: "fra", LastHandshake: handshake.Unix()}},
		{"never sent", tailscale.PeerPath{DERPRegionCode: "fra"},
			adapter.TailscalePeer{Path: "", DERPRegionCode: "fra"}},
		{"region unknown", tailscale.PeerPath{}, adapter.TailscalePeer{}},
	}
	for _, tc := range cases {
		var got adapter.TailscalePeer
		fillTailscalePeerPath(&got, tc.path)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}
