//go:build with_lx_idle_suspend

package wireguard

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
)

// initLazyBuild reads lx.wg from the box context: lazy only with lazy_build and
// never for listen-mode, which holds no slot either; one budget per box slot, shared by its endpoints; no
// budget when neither lazy_build nor build_max is set.
func TestInitLazyBuild_fromContext(t *testing.T) {
	boxContext := func(wg option.LXWGResolved) context.Context {
		ctx := service.ContextWithPtr(context.Background(), &option.LXResolved{WG: wg})
		return service.ContextWithPtr(ctx, &adapter.LXBuildBudgetSlot{})
	}
	ctx := boxContext(option.LXWGResolved{LazyBuild: true, BuildMax: 3})
	first, second, listener := &Endpoint{}, &Endpoint{}, &Endpoint{}
	first.initLazyBuild(ctx, option.WireGuardEndpointOptions{})
	second.initLazyBuild(ctx, option.WireGuardEndpointOptions{})
	listener.initLazyBuild(ctx, option.WireGuardEndpointOptions{ListenPort: 51820})
	if !first.lazy || !second.lazy {
		t.Fatal("lazy_build makes a dialing endpoint lazy")
	}
	if listener.lazy || listener.budget != nil {
		t.Fatal("a listen-mode endpoint is never lazy and has no part in the budget")
	}
	if first.budget == nil || first.budget != second.budget {
		t.Fatal("the endpoints of one box share one budget")
	}
	if first.budget.Snapshot().Max != 3 {
		t.Fatal("the budget carries build_max")
	}

	other := &Endpoint{}
	other.initLazyBuild(boxContext(option.LXWGResolved{LazyBuild: true}), option.WireGuardEndpointOptions{})
	if other.budget == nil || other.budget == first.budget {
		t.Fatal("every box gets its own budget")
	}

	capOnly := &Endpoint{}
	capOnly.initLazyBuild(boxContext(option.LXWGResolved{BuildMax: 2}), option.WireGuardEndpointOptions{})
	if capOnly.lazy || capOnly.budget == nil {
		t.Fatal("build_max without lazy_build: devices built at start, budget kept")
	}

	off := &Endpoint{}
	off.initLazyBuild(boxContext(option.LXWGResolved{}), option.WireGuardEndpointOptions{})
	if off.lazy || off.budget != nil {
		t.Fatal("with the keys off nothing changes")
	}
	bare := &Endpoint{}
	bare.initLazyBuild(context.Background(), option.WireGuardEndpointOptions{})
	if bare.lazy || bare.budget != nil {
		t.Fatal("a context without the lx block changes nothing")
	}
}
