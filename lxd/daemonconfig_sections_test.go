//go:build with_lxd

package lxd

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// SPEC 180 §2, §7: daemon.json by sections, the old flat form read and
// converted once the core has started.

func writeDaemonJSON(t *testing.T, dir string, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, daemonConfigFile), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func loadDaemonJSON(t *testing.T, dir string) DaemonConfig {
	t.Helper()
	config, found, err := LoadDaemonConfig(dir)
	if err != nil || !found {
		t.Fatalf("load: %v %v", found, err)
	}
	return config
}

func TestDaemonConfigSections(t *testing.T) {
	dir := t.TempDir()
	writeDaemonJSON(t, dir, `{
  "api": {"listen": {"address": ["127.0.0.1", "::1"], "port": 9091}, "tls": true, "secret": "s"},
  "daemon": {"log": {"file": "logs/lxd.log", "max_size_mb": 2, "max_backups": 3, "max_age_hours": 4}},
  "core": {"dir": "work", "log": {"max_size_mb": 5, "max_backups": 6, "max_age_hours": 7}},
  "resources": {"dir": "/srv/res"},
  "tailscale": {"dir": "ts", "taildrop_dir": "/srv/drop", "state_gc": false, "state_retention_days": 8, "taildrop_retention_days": 9},
  "clients": {"dhcp_lease_files": []},
  "commands": {"hi": "echo hi"},
  "lx_future": {"x": 1},
  "lx_empty": {}
}`)
	config := loadDaemonJSON(t, dir)
	if config.Converted() || !config.TLS || config.Secret != "s" || config.Listen.Advertise() == "" ||
		config.LogFile != "logs/lxd.log" || config.LogMaxSizeMB != 2 || config.LogMaxBackups != 3 || config.LogMaxAgeHours != 4 ||
		config.CoreDir != "work" || config.CoreLogMaxSizeMB != 5 || config.CoreLogMaxBackups != 6 || config.CoreLogMaxAgeHours != 7 ||
		config.ResourcesDir != "/srv/res" || config.TailscaleDir != "ts" || config.TaildropDir != "/srv/drop" ||
		config.StateGCEnabled() || config.TailscaleStateRetentionDays != 8 || config.TaildropRetentionDays != 9 ||
		config.DHCPLeaseFiles == nil || len(config.DHCPLeaseFiles) != 0 || config.Commands["hi"] != "echo hi" ||
		string(config.Extra["lx_future"]) != `{"x": 1}` {
		t.Fatalf("%+v", config)
	}
	// Round trip: the same values, the unknown key kept, the empty lease
	// list kept as a list.
	if err := SaveDaemonConfig(dir, config); err != nil {
		t.Fatal(err)
	}
	again := loadDaemonJSON(t, dir)
	if string(again.Extra["lx_empty"]) != `{}` {
		t.Fatalf("an empty unknown key lost: %q", again.Extra["lx_empty"])
	}
	config.Original, again.Original = nil, nil
	encodedA, _ := json.Marshal(config)
	encodedB, _ := json.Marshal(again)
	if !bytes.Equal(encodedA, encodedB) {
		t.Fatalf("round trip:\n%s\n%s", encodedA, encodedB)
	}
	// Defaults: an empty file is a valid one.
	writeDaemonJSON(t, dir, `{}`)
	empty := loadDaemonJSON(t, dir)
	if empty.Converted() || !empty.StateGCEnabled() || empty.DHCPLeaseFiles != nil || empty.CoreDir != "" {
		t.Fatalf("%+v", empty)
	}
	// Negative limits refuse.
	for _, content := range []string{
		`{"tailscale": {"state_retention_days": -1}}`,
		`{"tailscale": {"taildrop_retention_days": -1}}`,
		`{"core": {"log": {"max_size_mb": -1}}}`,
		`{"daemon": {"log": {"max_backups": -1}}}`,
		`{"taildrop_retention_days": -1}`,
	} {
		writeDaemonJSON(t, dir, content)
		if _, _, err := LoadDaemonConfig(dir); err == nil {
			t.Fatalf("accepted %s", content)
		}
	}
}

func TestDaemonConfigSectionsOrder(t *testing.T) {
	encoded, err := json.Marshal(DaemonConfig{
		Listen: ListenAddress("127.0.0.1:9091"), Secret: "s", LogFile: "/l", CoreDir: "c", ResourcesDir: "r",
		TailscaleDir: "t", Commands: map[string]string{"a": "b"}, Hooks: &HooksConfig{Enabled: true},
		Extra: map[string]json.RawMessage{"zz": json.RawMessage(`1`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	last := -1
	for _, key := range []string{`"api"`, `"daemon"`, `"core"`, `"resources"`, `"tailscale"`, `"commands"`, `"hooks"`, `"zz"`} {
		index := strings.Index(string(encoded), key)
		if index <= last {
			t.Fatalf("%s out of order: %s", key, encoded)
		}
		last = index
	}
	for _, old := range []string{`"log_file"`, `"tailscale_state_retention_days"`} {
		if strings.Contains(string(encoded), old) {
			t.Fatalf("old key %s written: %s", old, encoded)
		}
	}
	if !strings.HasPrefix(string(encoded), `{"api":{"listen":"127.0.0.1:9091","secret":"s"}`) {
		t.Fatalf("%s", encoded)
	}
}

func TestDaemonConfigOldForm(t *testing.T) {
	dir := t.TempDir()
	start := t.TempDir()
	t.Chdir(start)
	old := `{
  "listen": "0.0.0.0:9091",
  "tls": true,
  "secret": "old",
  "log_file": "lxd.log",
  "log_max_size_mb": 2,
  "tailscale_state_retention_days": 3,
  "taildrop_retention_days": 4,
  "dhcp_lease_files": ["/tmp/dhcp.leases"],
  "commands": {"hi": "echo hi"},
  "lx_future": true
}
`
	writeDaemonJSON(t, dir, old)
	config := loadDaemonJSON(t, dir)
	if !config.Converted() || config.Secret != "old" || !config.TLS || config.LogMaxSizeMB != 2 ||
		config.TailscaleStateRetentionDays != 3 || config.TaildropRetentionDays != 4 ||
		!slices.Equal(config.DHCPLeaseFiles, []string{"/tmp/dhcp.leases"}) || config.Commands["hi"] != "echo hi" {
		t.Fatalf("%+v", config)
	}
	// The relative log_file pointed from the start directory: absolute now.
	if config.LogFile != filepath.Join(start, "lxd.log") {
		t.Fatalf("log_file %q", config.LogFile)
	}
	if !slices.Contains(config.Moved, "listen → api.listen") || !slices.Contains(config.Moved, "log_file → daemon.log.file") || len(config.Dropped) != 0 {
		t.Fatalf("moved %v dropped %v", config.Moved, config.Dropped)
	}
	if err := WriteConvertedDaemonConfig(dir, config); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(filepath.Join(dir, daemonConfigBackupFile))
	if err != nil || string(backup) != old {
		t.Fatalf(".bak %q %v", backup, err)
	}
	rewritten, err := os.ReadFile(filepath.Join(dir, daemonConfigFile))
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err = json.Unmarshal(rewritten, &top); err != nil {
		t.Fatal(err)
	}
	for key := range top {
		if !slices.Contains(daemonConfigKnownKeys, key) && key != "lx_future" {
			t.Fatalf("key %q in the rewritten file:\n%s", key, rewritten)
		}
	}
	if _, kept := top["lx_future"]; !kept {
		t.Fatalf("unknown key lost:\n%s", rewritten)
	}
	again := loadDaemonJSON(t, dir)
	if again.Converted() || again.Secret != "old" || again.LogFile != filepath.Join(start, "lxd.log") ||
		!slices.Equal(again.DHCPLeaseFiles, []string{"/tmp/dhcp.leases"}) {
		t.Fatalf("%+v", again)
	}
	if runtime.GOOS != "windows" {
		for _, name := range []string{daemonConfigFile, daemonConfigBackupFile} {
			info, statErr := os.Stat(filepath.Join(dir, name))
			if statErr != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("%s: %v %v", name, info.Mode(), statErr)
			}
		}
	}
	// A file in the new form is not touched: same bytes, same mtime.
	before, _ := os.Stat(filepath.Join(dir, daemonConfigFile))
	if err = WriteConvertedDaemonConfig(dir, again); err != nil {
		t.Fatal(err)
	}
	after, _ := os.Stat(filepath.Join(dir, daemonConfigFile))
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("a file in the new form was rewritten")
	}
}

// Both forms at once: the section wins, the old key is reported dropped.
func TestDaemonConfigBothForms(t *testing.T) {
	dir := t.TempDir()
	writeDaemonJSON(t, dir, `{"secret": "old", "api": {"secret": "new", "listen": "127.0.0.1:1"}, "listen": "0.0.0.0:2", "tls": true}`)
	config := loadDaemonJSON(t, dir)
	if config.Secret != "new" || config.Listen.Advertise() != "127.0.0.1:1" || !config.TLS {
		t.Fatalf("%+v", config)
	}
	if !slices.Contains(config.Dropped, "secret dropped, api.secret is set") || !slices.Contains(config.Dropped, "listen dropped, api.listen is set") ||
		!slices.Equal(config.Moved, []string{"tls → api.tls"}) {
		t.Fatalf("moved %v dropped %v", config.Moved, config.Dropped)
	}
}

// The converted file is written after the core started, not before: a core
// that never starts leaves the old file for the old binary's rollback.
func TestDaemonConfigWrittenAfterStarted(t *testing.T) {
	stateDir := t.TempDir()
	old := `{"listen": "127.0.0.1:9091", "secret": "x"}`
	writeDaemonJSON(t, stateDir, old)
	config := loadDaemonJSON(t, stateDir)
	service := &fakeReloader{failFor: map[string]error{}}
	control := newTestController(t, service, nil)
	control.infoStateDir = stateDir
	control.convertedConfig = &config
	broken := `{"log": {"level": "info"}}`
	service.failFor[broken] = os.ErrInvalid
	control.Apply(context.Background(), broken)
	if content, _ := os.ReadFile(filepath.Join(stateDir, daemonConfigFile)); string(content) != old {
		t.Fatalf("written before started:\n%s", content)
	}
	if result := control.Apply(context.Background(), `{}`); result.Outcome != applyApplied {
		t.Fatalf("%+v", result)
	}
	content, _ := os.ReadFile(filepath.Join(stateDir, daemonConfigFile))
	if !strings.Contains(string(content), `"api"`) || control.convertedConfig != nil {
		t.Fatalf("not written after started:\n%s", content)
	}
	if backup, _ := os.ReadFile(filepath.Join(stateDir, daemonConfigBackupFile)); string(backup) != old {
		t.Fatalf(".bak %s", backup)
	}
	// Once only.
	before, _ := os.Stat(filepath.Join(stateDir, daemonConfigFile))
	time.Sleep(10 * time.Millisecond)
	control.Apply(context.Background(), `{"v": 2}`)
	after, _ := os.Stat(filepath.Join(stateDir, daemonConfigFile))
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatal("written twice")
	}
}

// A state dir the daemon cannot write to: the start goes on, the settings
// live in memory.
func TestDaemonConfigConvertedReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permissions")
	}
	stateDir := t.TempDir()
	writeDaemonJSON(t, stateDir, `{"secret": "x"}`)
	config := loadDaemonJSON(t, stateDir)
	if err := os.Chmod(stateDir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(stateDir, 0o700) })
	control := newTestController(t, &fakeReloader{}, nil)
	control.infoStateDir = stateDir
	control.convertedConfig = &config
	if result := control.Apply(context.Background(), `{}`); result.Outcome != applyApplied {
		t.Fatalf("%+v", result)
	}
	if content, _ := os.ReadFile(filepath.Join(stateDir, daemonConfigFile)); string(content) != `{"secret": "x"}` {
		t.Fatalf("%s", content)
	}
}
