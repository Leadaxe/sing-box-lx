//go:build with_lx_command

package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/certificate"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/ntp"
	"github.com/sagernet/sing/service"
)

type countingClock struct{ calls atomic.Int32 }

func (c *countingClock) TimeFunc() func() time.Time {
	return func() time.Time {
		c.calls.Add(1)
		return time.Now()
	}
}

// The probes verify the target's certificate by the NTP clock of the core, with no
// certificate store registered too: a router whose system clock is wrong carries traffic,
// and the probe must not blame the target's TLS. The verdict itself is the platform's
// verifier's on macOS, so the test looks at whose clock was asked.
func TestLxProbeClock(t *testing.T) {
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	started := newProbeService(&probeDialer{})
	started.instance.ctx = service.ContextWithDefaultRegistry(t.Context())
	clock := new(countingClock)
	service.MustRegister[ntp.TimeService](started.instance.ctx, clock)

	if _, err := started.GetURLViaOutbound(t.Context(), &GetURLViaOutboundRequest{OutboundTag: "node", Link: target.URL, Timeout: 3000}); err != nil {
		t.Fatal(err)
	}
	if clock.calls.Swap(0) == 0 {
		t.Error("the diagnostic fetch ignored the clock of the core")
	}
	if err := started.StartConnectionTest(&ConnectionTestRequest{OutboundTag: "node", Link: target.URL, Timeout: 3000}, newRecordingStream(t.Context())); err != nil {
		t.Fatal(err)
	}
	if clock.calls.Load() == 0 {
		t.Error("the connection test ignored the clock of the core")
	}
}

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
