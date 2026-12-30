//go:build with_lxd

package lxd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 219

func TestAllowedFeaturesConfig(t *testing.T) {
	_, config := writeSettings(t, `{"security": {"allowed_features": ["tor", "tailscale.ssh_server"]}}`, 0o600)
	if !slices.Equal(config.AllowedFeatures, []string{"tor", "tailscale.ssh_server"}) || config.Extra != nil {
		t.Fatalf("read %q, extra %v", config.AllowedFeatures, config.Extra)
	}
	stateDir := t.TempDir()
	if err := SaveDaemonConfig(stateDir, config); err != nil {
		t.Fatal(err)
	}
	saved, _, err := LoadDaemonConfig(stateDir)
	if err != nil || !slices.Equal(saved.AllowedFeatures, config.AllowedFeatures) {
		t.Fatalf("after a rewrite %q, %v", saved.AllowedFeatures, err)
	}

	if err = os.WriteFile(daemonConfigPath(stateDir), []byte(`{"security": {"allowed_features": ["tailscale.ssh"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err = LoadDaemonConfig(stateDir)
	if err == nil || !strings.Contains(err.Error(), "daemon.json: security.allowed_features: unknown security feature: tailscale.ssh, known: ntp.write_to_system, ") {
		t.Fatalf("a misspelled name: %v", err)
	}
}

// The list is the only change in the text.
func TestSetFeatureText(t *testing.T) {
	for name, texts := range map[string]struct{ before, allowed, denied string }{
		"no section": {
			"{\n  \"api\": {\"tls\": true,  \"secret\": \"s\"}\n}\n",
			"{\n  \"security\": {\"allowed_features\": [\"tor\"]},\n  \"api\": {\"tls\": true,  \"secret\": \"s\"}\n}\n",
			"{\n  \"security\": {\"allowed_features\": []},\n  \"api\": {\"tls\": true,  \"secret\": \"s\"}\n}\n",
		},
		"empty section": {`{"security": {}, "x": 1}`, `{"security": {"allowed_features": ["tor"]}, "x": 1}`, `{"security": {"allowed_features": []}, "x": 1}`},
		"a list":        {`{"security": {"allowed_features": [ "ntp.write_to_system" ]}}`, `{"security": {"allowed_features": ["ntp.write_to_system", "tor"]}}`, `{"security": {"allowed_features": ["ntp.write_to_system"]}}`},
		"flat form":     {`{"tls": true, "secret": "s"}`, `{"security": {"allowed_features": ["tor"]}, "tls": true, "secret": "s"}`, `{"security": {"allowed_features": []}, "tls": true, "secret": "s"}`},
		"empty file":    {`{}`, `{"security": {"allowed_features": ["tor"]}}`, `{"security": {"allowed_features": []}}`},
	} {
		t.Run(name, func(t *testing.T) {
			stateDir, _ := writeSettings(t, texts.before, 0o600)
			for _, step := range []struct {
				allow, changed bool
				want           string
			}{{false, false, texts.before}, {true, true, texts.allowed}, {true, false, texts.allowed}, {false, true, texts.denied}} {
				changed, err := SetFeature(stateDir, "tor", step.allow)
				if err != nil {
					t.Fatal(err)
				}
				content, err := os.ReadFile(daemonConfigPath(stateDir))
				if err != nil {
					t.Fatal(err)
				}
				if changed != step.changed || string(content) != step.want {
					t.Fatalf("allow %v: changed %v, text\n%s\nwant\n%s", step.allow, changed, content, step.want)
				}
			}
			if _, err := SetFeature(stateDir, "torr", true); err == nil || !strings.Contains(err.Error(), "unknown feature: torr, known: ") {
				t.Fatalf("an unknown name: %v", err)
			}
		})
	}
	if _, err := SetFeature(t.TempDir(), "tor", true); err == nil {
		t.Fatal("no daemon.json: no error")
	}
}

// A refused feature does not fail the apply: the answer says which node, what
// and how to allow it, and the hash is the one of the client's text.
func TestApplyWarnsOfRefusedFeatures(t *testing.T) {
	t.Chdir(t.TempDir())
	ctx := include.Context(context.Background())
	features, err := newFeaturePolicy("/etc/lxd/daemon.json", nil)
	if err != nil {
		t.Fatal(err)
	}
	service.MustRegister[adapter.SecurityPolicy](ctx, features)
	started := daemon.NewStartedService(daemon.ServiceOptions{Context: ctx, LogMaxLines: 10})
	defer started.Close()
	control := newTestController(t, nil, nil)
	control.service = observableService{StartedService: started, features: features}
	control.features = features
	defer started.CloseService()
	server := httptest.NewServer(control.adminHandler(""))
	defer server.Close()

	content := `{"log": {"disabled": true}, "outbounds": [{"type": "direct", "tag": "direct"}, {"type": "tor", "tag": "onion"}]}`
	status, payload := adminRequest(t, http.MethodPost, server.URL+"/admin/apply", content)
	if status != http.StatusOK || payload["applied"] != true || payload["active_sha256"] != contentSHA(content) {
		t.Fatalf("status %d, payload %v", status, payload)
	}
	want := "node [onion]: Tor outbound is not allowed by this daemon; to allow it, the administrator adds \"tor\" to " +
		"\"security\": {\"allowed_features\": [...]} in /etc/lxd/daemon.json (or runs `sing-box lxd feature allow tor`) and restarts the daemon"
	if payload["warning"] != want {
		t.Fatalf("warning %q, want %q", payload["warning"], want)
	}
	if lastGood, _, _ := control.store.LoadLastGood(); lastGood != content {
		t.Fatalf("last-good %q", lastGood)
	}

	status, payload = adminRequest(t, http.MethodPost, server.URL+"/admin/apply", `{"log": {"disabled": true}, "outbounds": [{"type": "direct", "tag": "direct"}]}`)
	if status != http.StatusOK || payload["warning"] != nil {
		t.Fatalf("without the feature: status %d, payload %v", status, payload)
	}
}

func TestFeaturePolicyAllows(t *testing.T) {
	features, err := newFeaturePolicy("daemon.json", []string{"tailscale.ssh_server"})
	if err != nil {
		t.Fatal(err)
	}
	if err = features.CheckFeature(context.Background(), adapter.SecurityFeatureTailscaleSSHLx); err != nil || features.refused() != nil {
		t.Fatalf("an allowed feature: %v, refused %q", err, features.refused())
	}
	if err = features.CheckFeature(context.Background(), adapter.SecurityFeatureNTPWriteLx); !adapter.IsSecurityFeatureRefusedLx(err) || len(features.refused()) != 1 {
		t.Fatalf("a denied feature: %v, refused %q", err, features.refused())
	}
}
