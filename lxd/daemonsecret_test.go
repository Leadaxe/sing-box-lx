//go:build with_lxd

package lxd

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeSettings(t *testing.T, content string, mode os.FileMode) (stateDir string, config DaemonConfig) {
	t.Helper()
	stateDir = t.TempDir()
	path := daemonConfigPath(stateDir)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	config, _, err := LoadDaemonConfig(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	return stateDir, config
}

// The secret is the only change in the text, whatever form the file has.
func TestEnsureDaemonSecretText(t *testing.T) {
	for name, texts := range map[string][2]string{
		"empty secret": {
			"{\n  \"api\": {\"listen\": \"127.0.0.1:1\", \"tls\": true, \"secret\" : \"\"},\n  \"x\": [1,  2]\n}\n",
			"{\n  \"api\": {\"listen\": \"127.0.0.1:1\", \"tls\": true, \"secret\" : \"@\"},\n  \"x\": [1,  2]\n}\n",
		},
		"no secret": {
			"{\n  \"commands\": {\"a\": \"echo \\\"secret\\\": {}\"},\n  \"api\": {\n    \"tls\": true\n  }\n}\n",
			"{\n  \"commands\": {\"a\": \"echo \\\"secret\\\": {}\"},\n  \"api\": {\n    \"secret\": \"@\",\n    \"tls\": true\n  }\n}\n",
		},
		"null secret":      {`{"api":{"secret":null,"tls":true}}`, `{"api":{"secret":"@","tls":true}}`},
		"other case":       {`{"api":{"Secret":"","tls":true}}`, `{"api":{"Secret":"@","tls":true}}`},
		"compact":          {`{"api":{"tls":true}}`, `{"api":{"secret": "@","tls":true}}`},
		"flat, empty":      {`{"tls": true, "secret": "", "log_max_size_mb": 2}`, `{"tls": true, "secret": "@", "log_max_size_mb": 2}`},
		"flat, no secret":  {"{\n\t\"tls\": true\n}", "{\n\t\"secret\": \"@\",\n\t\"tls\": true\n}"},
		"flat and section": {`{"tls": true, "api": {}}`, `{"tls": true, "api": {"secret": "@"}}`},
		"flat secret, section": {
			`{"secret": "", "api": {"tls": true}}`, `{"secret": "@", "api": {"tls": true}}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			stateDir, config := writeSettings(t, texts[0], 0o600)
			secret, note, err := EnsureDaemonSecret(stateDir, config)
			if err != nil {
				t.Fatal(err)
			}
			if len(secret) != 64 || strings.Contains(note, secret) || !strings.Contains(note, "a new one is written") {
				t.Fatalf("secret of %d characters, note %q", len(secret), strings.ReplaceAll(note, secret, "@"))
			}
			content, err := os.ReadFile(daemonConfigPath(stateDir))
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.ReplaceAll(string(content), secret, "@"); got != texts[1] {
				t.Fatalf("got:\n%s\nwant:\n%s", got, texts[1])
			}
			again, _, err := LoadDaemonConfig(stateDir)
			if err != nil {
				t.Fatal(err)
			}
			if kept, note, err := EnsureDaemonSecret(stateDir, again); err != nil || kept != secret || note != "" {
				t.Fatalf("the next start: kept %v, note %q, err %v", kept == secret, note, err)
			}
			if left, _ := filepath.Glob(filepath.Join(stateDir, ".tmp-*")); len(left) > 0 {
				t.Fatal(left)
			}
		})
	}
}

// A secret that is there, and a daemon without mTLS, are left alone.
func TestEnsureDaemonSecretNotNeeded(t *testing.T) {
	for _, content := range []string{`{"api": {"tls": true, "secret": "own"}}`, `{"api": {"listen": "127.0.0.1:1"}}`, `{}`} {
		stateDir, config := writeSettings(t, content, 0o600)
		secret, note, err := EnsureDaemonSecret(stateDir, config)
		if err != nil || secret != config.Secret || note != "" {
			t.Fatalf("%s: secret changed %v, note %q, err %v", content, secret != config.Secret, note, err)
		}
		if after, _ := os.ReadFile(daemonConfigPath(stateDir)); string(after) != content {
			t.Fatalf("%s: the file became %s", content, after)
		}
	}
}

func TestEnsureDaemonSecretKeepsMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no unix modes")
	}
	for mode, want := range map[os.FileMode]os.FileMode{0o600: 0o600, 0o640: 0o640, 0o644: 0o640, 0o400: 0o400} {
		stateDir, config := writeSettings(t, `{"api": {"tls": true}}`, mode)
		if _, _, err := EnsureDaemonSecret(stateDir, config); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(daemonConfigPath(stateDir))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != want {
			t.Fatalf("mode %o became %o, want %o", mode, info.Mode().Perm(), want)
		}
	}
}

// daemon.json as a link: the file it points to is updated, the link stays.
func TestEnsureDaemonSecretThroughLink(t *testing.T) {
	realDir, config := writeSettings(t, `{"api": {"tls": true}}`, 0o600)
	stateDir := t.TempDir()
	if err := os.Symlink(daemonConfigPath(realDir), daemonConfigPath(stateDir)); err != nil {
		t.Skip(err)
	}
	secret, _, err := EnsureDaemonSecret(stateDir, config)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(daemonConfigPath(stateDir)); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("the link was replaced", err)
	}
	if after, _, err := LoadDaemonConfig(realDir); err != nil || after.Secret != secret {
		t.Fatal("the file behind the link has no secret", err)
	}
}

// A file that cannot be written: the daemon still runs with a secret.
func TestEnsureDaemonSecretReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a user whom file modes bind")
	}
	stateDir, config := writeSettings(t, `{"api": {"tls": true}}`, 0o600)
	if err := os.Chmod(stateDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stateDir, 0o700) })
	secret, note, err := EnsureDaemonSecret(stateDir, config)
	if err != nil || len(secret) != 64 {
		t.Fatal(len(secret), err)
	}
	if strings.Contains(note, secret) || !strings.Contains(note, "holds in memory only") {
		t.Fatal(strings.ReplaceAll(note, secret, "@"))
	}
}
