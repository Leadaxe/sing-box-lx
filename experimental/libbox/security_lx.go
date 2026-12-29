package libbox

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/service"
)

// securityContextLx registers the policy of an Android app (SPEC 219): no
// feature behind adapter.CheckSecurityFeature is allowed. Elsewhere the context
// is left as it is; the Windows service registers upstream's policy itself.
func securityContextLx(ctx context.Context, android bool) context.Context {
	if !android {
		return ctx
	}
	return service.ContextWith(ctx, common.Must1(adapter.NewSecurityPolicyLx("on Android")))
}
