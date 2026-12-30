package libbox

import (
	"context"
	"strings"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/service"
)

const securityPlaceLx = "on Android"

// appSecurityPolicyLx is the policy of an Android app (SPEC 219). A context may
// outlive a change of the list, so every check reads the current one.
type appSecurityPolicyLx struct {
	current atomic.Pointer[adapter.SecurityPolicy]
}

var securityPolicyLx = newAppSecurityPolicyLx()

func newAppSecurityPolicyLx() *appSecurityPolicyLx {
	policy := new(appSecurityPolicyLx)
	common.Must(policy.allow(""))
	return policy
}

func (p *appSecurityPolicyLx) allow(names string) error {
	allowed := strings.FieldsFunc(names, func(it rune) bool { return it == ',' || it == ' ' })
	policy, err := adapter.NewSecurityPolicyLx(securityPlaceLx, allowed...)
	if err != nil {
		return err
	}
	p.current.Store(&policy)
	return nil
}

func (p *appSecurityPolicyLx) CheckFeature(ctx context.Context, feature string) error {
	return (*p.current.Load()).CheckFeature(ctx, feature)
}

// SetAllowedSecurityFeatures replaces the list of what a config may use on
// Android, names separated by commas: "tailscale.ssh_server". Nothing is allowed
// until the call; "" allows nothing again. It is for the next start, reload or
// check of a config. An unknown name is an error and leaves the list as it was.
// The list has to come from the user of the app, never from a config.
func SetAllowedSecurityFeatures(names string) error {
	return securityPolicyLx.allow(names)
}

// securityContextLx registers the policy of an Android app (SPEC 219): a feature
// behind adapter.CheckSecurityFeature is refused unless the app has allowed it.
// Elsewhere the context is left as it is; the Windows service registers
// upstream's policy itself.
func securityContextLx(ctx context.Context, android bool) context.Context {
	if !android {
		return ctx
	}
	return service.ContextWith[adapter.SecurityPolicy](ctx, securityPolicyLx)
}
