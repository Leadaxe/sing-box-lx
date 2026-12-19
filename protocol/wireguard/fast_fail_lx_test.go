package wireguard

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/transport/wireguard"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 187 — the facts of lx.fast_fail come from the config: judging a
// lazy, never built endpoint builds and wakes nothing (ALGORITHM J3, I3, A4).
func TestFastFail_J3_LazyEndpointIsNotBuilt(t *testing.T) {
	counter := countDeviceBuilds(t)
	transport, err := wireguard.NewEndpoint(wireguard.EndpointOptions{
		Context:    context.Background(),
		Logger:     logger.NOP(),
		Name:       "wg-v4",
		MTU:        1280,
		Address:    []netip.Prefix{netip.MustParsePrefix("10.0.0.2/32")},
		PrivateKey: "iOx8sYFBnQjKMkTfTBaLZ5+DEHU4S3vzcSLp+HDaOWc=",
		Peers: []wireguard.PeerOptions{{
			Endpoint:   M.ParseSocksaddr("192.0.2.1:51820"),
			PublicKey:  "eBpqZlJmSVBGNW9BOEZ4S3lRZTNQd0RhbWFnZTBTNTA=",
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("::/0")},
		}},
		LazyDevice: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	w := &Endpoint{
		Adapter:  endpoint.NewAdapter(C.TypeWireGuard, "wg-v4", []string{N.NetworkTCP}, nil),
		ctx:      context.Background(),
		logger:   logger.NOP(),
		endpoint: transport,
		lazy:     true,
	}
	t.Cleanup(func() { _ = w.Close() })
	startLazy(t, w)
	inet4, inet6, mtu, known := w.FastFailAddressesLx()
	if !known || inet4 != netip.MustParseAddr("10.0.0.2") || inet6.IsValid() || mtu != 1280 {
		t.Fatalf("facts: %v %v %d %v", inet4, inet6, mtu, known)
	}
	if !w.FastFailAllowedLx(netip.MustParseAddr("10.1.2.3")) || w.FastFailAllowedLx(netip.MustParseAddr("8.8.8.8")) ||
		!w.FastFailAllowedLx(netip.MustParseAddr("2001:db8::1")) {
		t.Fatal("allowed_ips must be the union of the config")
	}
	if n := counter.builds.Load(); n != 0 {
		t.Fatalf("the judgement built %d devices", n)
	}
	assertState(t, w, adapter.EndpointStateNeverBuilt)

	// S10: built by a dial, then torn down; the facts stay and nothing is
	// rebuilt.
	dialOnce(w)
	if n := counter.builds.Load(); n != 1 {
		t.Fatalf("the dial built %d devices", n)
	}
	w.endpoint.Teardown()
	if !w.endpoint.TornDown() {
		t.Fatal("the transport must be torn down")
	}
	inet4, inet6, mtu, known = w.FastFailAddressesLx()
	if !known || inet4 != netip.MustParseAddr("10.0.0.2") || inet6.IsValid() || mtu != 1280 ||
		w.FastFailAllowedLx(netip.MustParseAddr("8.8.8.8")) {
		t.Fatalf("torn-down facts: %v %v %d %v", inet4, inet6, mtu, known)
	}
	if n := counter.builds.Load(); n != 1 || !w.endpoint.TornDown() {
		t.Fatalf("the judgement rebuilt: %d builds", n)
	}
}
