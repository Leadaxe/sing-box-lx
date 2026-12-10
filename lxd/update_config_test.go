//go:build with_lxd

package lxd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// SPEC 180 §7.1: `lxd update` keeps daemon.json as the old binary reads it
// and puts it back on a rollback, whatever the new daemon wrote.
func TestUpdateRestoresDaemonConfig(t *testing.T) {
	for _, healthy := range []bool{false, true} {
		stateDir := t.TempDir()
		old := `{"listen": "127.0.0.1:19091", "secret": "x"}`
		writeDaemonJSON(t, stateDir, old)
		host, target := newFakeUpdateHost(t, []byte("new core"), "1.14.3-lx.16")
		if healthy {
			host.running = []bool{true, true, true, true}
		} else {
			host.running = nil
		}
		env := host.env(target)
		run := env.run
		restarts := 0
		env.run = func(name string, args ...string) (string, error) {
			if strings.HasSuffix(name+" "+strings.Join(args, " "), " restart") {
				restarts++
				if restarts == 1 {
					// The new daemon converts the file once its core started.
					writeDaemonJSON(t, stateDir, `{"api": {"secret": "x"}}`)
				} else if content, _ := os.ReadFile(filepath.Join(stateDir, daemonConfigFile)); string(content) != old {
					t.Errorf("the old daemon restarted over %s", content)
				}
			}
			return run(name, args...)
		}
		code, _ := runUpdate(env, UpdateOptions{StateDir: stateDir})
		content, _ := os.ReadFile(filepath.Join(stateDir, daemonConfigFile))
		switch {
		case healthy && (code != UpdateExitOK || string(content) != `{"api": {"secret": "x"}}`):
			t.Fatalf("healthy: code %d, daemon.json %s", code, content)
		case !healthy && (code != UpdateExitRolledBack || string(content) != old):
			t.Fatalf("rollback: code %d, daemon.json %s\n%s", code, content, host.out.String())
		}
		if fileExists(filepath.Join(stateDir, daemonConfigUpdateFile)) {
			t.Fatal("daemon.json.update left behind")
		}
	}
}

// A daemon whose core is not to start writes the converted file after the
// delay; one whose core failed does not.
func TestConvertedConfigWrittenWithoutCore(t *testing.T) {
	for _, failing := range []bool{false, true} {
		stateDir := t.TempDir()
		old := `{"secret": "x"}`
		writeDaemonJSON(t, stateDir, old)
		config := loadDaemonJSON(t, stateDir)
		control := newTestController(t, &fakeReloader{}, nil)
		control.infoStateDir = stateDir
		control.convertedConfig = &config
		if failing {
			control.lastError = "start failed"
		}
		control.writeConvertedConfigLater(context.Background(), time.Millisecond)
		content, _ := os.ReadFile(filepath.Join(stateDir, daemonConfigFile))
		if failing != (string(content) == old) {
			t.Fatalf("failing %v: %s", failing, content)
		}
	}
}
