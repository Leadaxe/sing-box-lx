//go:build with_lx_command

package daemon_test

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"
)

// lx: SPEC 065 — zero means there is no core: a reload that failed leaves none, and the
// start time of the previous one must not be shown as its uptime.
func TestStartedAtAfterFailedReload(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	defer cancel()
	service := daemon.NewStartedService(daemon.ServiceOptions{Context: ctx})
	defer service.Close()
	if err := service.StartOrReloadService(ctx, `{"log": {"disabled": true}, "outbounds": [{"type": "direct", "tag": "direct"}]}`, nil); err != nil {
		t.Fatal(err)
	}
	defer service.CloseService()
	if service.StartedAt().IsZero() {
		t.Fatal("a running core has no start time")
	}
	if err := service.StartOrReloadService(ctx, `{"outbounds": [{"type": "no-such-type"}]}`, nil); err == nil {
		t.Fatal("the broken config started")
	}
	if startedAt := service.StartedAt(); !startedAt.IsZero() {
		t.Fatalf("start time of the previous core after a failed reload: %v", startedAt)
	}
}
