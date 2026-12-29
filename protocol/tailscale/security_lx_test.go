//go:build with_tailscale

package tailscale

import (
	"context"
	"slices"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 219
func TestDropRefusedSSH_LX(t *testing.T) {
	logger := log.NewNOPFactory().NewLogger("")
	options := option.TailscaleEndpointOptions{SSHServer: &option.TailscaleSSHServerOptions{Enabled: true}}

	kept, refusal := dropRefusedSSHLx(context.Background(), logger, options)
	if refusal != nil || kept.SSHServer == nil {
		t.Fatalf("without a policy: %v, %v", refusal, kept.SSHServer)
	}

	policy, err := adapter.NewSecurityPolicyLx("here")
	if err != nil {
		t.Fatal(err)
	}
	ctx := service.ContextWith(context.Background(), policy)
	dropped, refusal := dropRefusedSSHLx(ctx, logger, options)
	if refusal == nil || dropped.SSHServer != nil || options.SSHServer == nil {
		t.Fatalf("with the policy: %v, %v", refusal, dropped.SSHServer)
	}
	health := (&Endpoint{refusedSSH: refusal}).healthLx([]string{"no DERP"})
	if !slices.Equal(health, []string{"no DERP", "Tailscale `ssh_server` is not allowed here"}) {
		t.Fatalf("health %q", health)
	}
	if health = new(Endpoint).healthLx(nil); health != nil {
		t.Fatalf("health without a refusal %q", health)
	}

	options.SSHServer = &option.TailscaleSSHServerOptions{}
	if _, refusal = dropRefusedSSHLx(ctx, logger, options); refusal != nil {
		t.Fatalf("a disabled server is refused: %v", refusal)
	}
}
