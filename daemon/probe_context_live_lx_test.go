//go:build with_lx_command

package daemon_test

import (
	"context"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"
)

// issue #96, end to end: the node test and the diagnostic fetch of the command protocol on
// a started core trust the root from the `certificate` section and nothing else.
func TestLxURLTestOutboundCertificate(t *testing.T) {
	t.Chdir(t.TempDir()) // the started core writes its cache file into the working directory
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	trusted := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: target.Certificate().Raw})
	for _, tc := range []struct {
		name        string
		certificate string
		wantTrust   bool
	}{
		{name: "trusted", certificate: `"certificate": {"store": "none", "certificate": [` + strconv.Quote(string(trusted)) + `]},`, wantTrust: true},
		{name: "store_none", certificate: `"certificate": {"store": "none"},`},
		{name: "default"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(include.Context(context.Background()))
			defer cancel()
			service := daemon.NewStartedService(daemon.ServiceOptions{Context: ctx})
			defer service.Close()
			config := `{"log": {"disabled": true}, ` + tc.certificate + ` "outbounds": [{"type": "direct", "tag": "leaf"}]}`
			if err := service.StartOrReloadService(ctx, config, nil); err != nil {
				t.Fatal(err)
			}
			defer service.CloseService()
			response, err := service.URLTestOutbound(t.Context(), &daemon.URLTestOutboundRequest{OutboundTag: "leaf", Link: target.URL, Timeout: 3000})
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantTrust && (response.Error != "" || response.Delay == 0) {
				t.Fatalf("trusted root refused: %+v", response)
			}
			if !tc.wantTrust && !strings.Contains(response.Error, "certificate") {
				t.Fatalf("untrusted root accepted: %+v", response)
			}
			fetched, err := service.GetURLViaOutbound(t.Context(), &daemon.GetURLViaOutboundRequest{OutboundTag: "leaf", Link: target.URL, Timeout: 3000})
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantTrust && (fetched.Error != "" || fetched.HttpStatus != http.StatusNoContent) {
				t.Fatalf("diagnostic fetch refused the trusted root: %+v", fetched)
			}
			if !tc.wantTrust && !strings.Contains(fetched.Error, "certificate") {
				t.Fatalf("diagnostic fetch accepted an untrusted root: %+v", fetched)
			}
		})
	}
}
