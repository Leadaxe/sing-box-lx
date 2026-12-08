//go:build with_lx_command

package daemon

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
)

// SPEC 168, W1 (scenario 22) — URLTestOutbound leaves the URL test history alone:
// a success does not write the delay, a failure does not erase the record. The
// history is what the urltest groups judge a node alive by, with their own URL;
// the target and the timeout of this measurement are the caller's.
func TestURLTestOutbound_W1_LeavesHistoryIntact_LX(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	service := newProbeService(&probeDialer{})
	storage := service.instance.urlTestHistoryStorage
	stamp := time.Now().Add(-time.Minute)
	storage.StoreURLTestHistory("node", &adapter.URLTestHistory{Time: stamp, Delay: 42})

	response, err := service.URLTestOutbound(context.Background(), &URLTestOutboundRequest{OutboundTag: "node", Link: server.URL})
	if err != nil || response.Error != "" {
		t.Fatalf("the measurement must succeed: %v %v", response, err)
	}
	if history := storage.LoadURLTestHistory("node"); history == nil || history.Delay != 42 || !history.Time.Equal(stamp) {
		t.Fatalf("a successful measurement must not write the history: %+v", history)
	}

	// A target nobody listens on: the measurement fails, the record stays.
	server.Close()
	response, err = service.URLTestOutbound(context.Background(), &URLTestOutboundRequest{OutboundTag: "node", Link: server.URL, Timeout: 500})
	if err != nil || response.Error == "" {
		t.Fatalf("the measurement must fail in the payload: %v %v", response, err)
	}
	if history := storage.LoadURLTestHistory("node"); history == nil || history.Delay != 42 {
		t.Fatalf("a failed measurement must not erase the history: %+v", history)
	}
}
