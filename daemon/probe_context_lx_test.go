//go:build with_lx_command

package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/certificate"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/service"
)

// issue #96: a node test over gRPC must see the certificate store of the core, while the
// call still cancels it.
func TestLxProbeContext(t *testing.T) {
	core, cancelCore := context.WithCancel(service.ContextWithDefaultRegistry(t.Context()))
	defer cancelCore()
	store, err := certificate.NewStore(core, log.NewNOPFactory().Logger(), option.CertificateOptions{Store: C.CertificateStoreNone})
	if err != nil {
		t.Fatal(err)
	}
	service.MustRegister[adapter.CertificateStore](core, store)

	t.Run("values", func(t *testing.T) {
		ctx, cancel := probeContext(core, t.Context())
		defer cancel()
		if service.FromContext[adapter.CertificateStore](ctx) != store {
			t.Fatal("probe context lost the certificate store of the core")
		}
	})
	t.Run("call", func(t *testing.T) {
		call, cancelCall := context.WithCancel(t.Context())
		ctx, cancel := probeContext(core, call)
		defer cancel()
		cancelCall()
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
			t.Fatal("call cancellation did not reach the probe")
		}
	})
	t.Run("core", func(t *testing.T) {
		core, cancelCore := context.WithCancel(core)
		ctx, cancel := probeContext(core, t.Context())
		defer cancel()
		cancelCore()
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
			t.Fatal("core cancellation did not reach the probe")
		}
	})
}
