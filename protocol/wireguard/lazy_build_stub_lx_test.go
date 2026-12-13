//go:build !with_lx_idle_suspend

package wireguard

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 098 §3 — without with_lx_idle_suspend lazy_build and build_max are
// ignored with the rest of lx.wg.idle: the endpoint is built at start and no
// build budget is created, whatever the config carries.
func TestInitLazyBuild_ignoredWithoutTag(t *testing.T) {
	for _, wg := range []option.LXWGResolved{
		{LazyBuild: true, BuildMax: 5},
		{LazyBuild: true},
		{BuildMax: 2},
	} {
		slot := &adapter.LXBuildBudgetSlot{}
		ctx := service.ContextWithPtr(context.Background(), &option.LXResolved{WG: wg})
		ctx = service.ContextWithPtr(ctx, slot)
		ep := &Endpoint{}
		ep.initLazyBuild(ctx, option.WireGuardEndpointOptions{})
		if ep.lazy || ep.budget != nil {
			t.Fatalf("%+v: lazy=%v budget=%v, want an endpoint built at start with no budget", wg, ep.lazy, ep.budget != nil)
		}
		if slot.Load(func() any { return nil }) != nil {
			t.Fatalf("%+v: the box budget slot was filled", wg)
		}
	}
}
