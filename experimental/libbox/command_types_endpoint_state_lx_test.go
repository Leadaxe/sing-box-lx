package libbox

import (
	"testing"

	"github.com/sagernet/sing-box/daemon"
)

// lx: SPEC 097 — the endpoint state reaches OutboundGroupItem as fields of the
// value.
func TestOutboundGroupItemsFromGRPC_endpointState(t *testing.T) {
	items := outboundGroupItemsFromGRPC(&daemon.OutboundList{Outbounds: []*daemon.GroupItem{
		{Tag: "wg", Type: "wireguard", EndpointState: "torn_down", IdleSinceSeconds: 42},
		{Tag: "proxy", Type: "vless"},
	}})
	if len(items) != 2 {
		t.Fatalf("items: %+v", items)
	}
	wg := items[0]
	if wg.EndpointState != "torn_down" || wg.IdleSinceSeconds != 42 {
		t.Fatalf("endpoint item: %+v", wg)
	}
	proxy := items[1]
	if proxy.EndpointState != "" || proxy.IdleSinceSeconds != 0 {
		t.Fatalf("plain item: %+v", proxy)
	}
}
