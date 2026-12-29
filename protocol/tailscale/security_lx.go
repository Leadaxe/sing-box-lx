//go:build with_tailscale

package tailscale

import (
	"context"
	"slices"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
)

// lx: SPEC 219 — an SSH server the security policy refuses is not created, and
// the endpoint works without it.

func dropRefusedSSHLx(ctx context.Context, logger log.ContextLogger, options option.TailscaleEndpointOptions) (option.TailscaleEndpointOptions, error) {
	if options.SSHServer == nil || !options.SSHServer.Enabled {
		return options, nil
	}
	refusal := adapter.CheckRefusedFeatureLx(ctx, logger, adapter.SecurityFeatureTailscaleSSHLx, "the endpoint works without the SSH server")
	if refusal != nil {
		options.SSHServer = nil
	}
	return options, refusal
}

// healthLx adds the refusal to the warnings of the client.
func (t *Endpoint) healthLx(warnings []string) []string {
	if t.refusedSSH == nil {
		return warnings
	}
	return append(slices.Clone(warnings), t.refusedSSH.Error())
}
