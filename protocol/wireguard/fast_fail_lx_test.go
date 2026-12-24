package wireguard

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

// lx: SPEC 187 — the facts of lx.fast_fail come from the config: judging a
// lazy, never built endpoint builds and wakes nothing (ALGORITHM J3, I3, A4).
func TestFastFail_J3_LazyEndpointIsNotBuilt(t *testing.T) {
	counter := countDeviceBuilds(t)
	w := newTunnelTestEndpoint("wg-v4", "10.0.0.2/32", "10.0.0.0/8", "::/0")
	w.deviceOptions.MTU = 1280
	w.lazy = true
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
	w.tunnel.Teardown()
	if !w.tunnel.TornDown() {
		t.Fatal("the transport must be torn down")
	}
	inet4, inet6, mtu, known = w.FastFailAddressesLx()
	if !known || inet4 != netip.MustParseAddr("10.0.0.2") || inet6.IsValid() || mtu != 1280 ||
		w.FastFailAllowedLx(netip.MustParseAddr("8.8.8.8")) {
		t.Fatalf("torn-down facts: %v %v %d %v", inet4, inet6, mtu, known)
	}
	if n := counter.builds.Load(); n != 1 || !w.tunnel.TornDown() {
		t.Fatalf("the judgement rebuilt: %d builds", n)
	}
}
