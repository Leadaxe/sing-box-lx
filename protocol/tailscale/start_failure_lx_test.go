//go:build with_tailscale

package tailscale

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtailscale"
	"github.com/sagernet/sing-box/log"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/tailscale/ipn/store"
	"github.com/sagernet/tailscale/tsnet"
)

// lx: SPEC 175 — a state file that does not parse is set aside, and a failed
// start fails the endpoint only.

var stateSamplesLx = []struct {
	name    string
	content string
	corrupt bool
}{
	{"registered", `{"_machinekey":"cHJpdmtleQ==","_current-profile":"cA=="}`, false},
	{"fresh", `{}`, false},
	{"truncated", `{"_machinekey":"cHJp`, true},
	{"garbage", "\x00\x00\x00\x00", true},
	{"whitespace", "  \n", true},
	{"array", `[]`, true},
	{"number value", `{"_machinekey":1}`, true},
	{"bad base64", `{"_machinekey":"%%%"}`, true},
	{"null", `null`, true},
	{"tpm sealed", `{"key":"a","nonce":"b","data":"c"}`, false},
}

// TestStateParseMatchesStore_LX: the check sets aside exactly the files the
// FileStore fails to load, plus a null, which it loads into a nil map.
func TestStateParseMatchesStore_LX(t *testing.T) {
	for _, sample := range stateSamplesLx {
		t.Run(sample.name, func(t *testing.T) {
			statePath := filepath.Join(t.TempDir(), stateFileNameLx)
			if err := os.WriteFile(statePath, []byte(sample.content), 0o600); err != nil {
				t.Fatal(err)
			}
			parseErr := stateFileParseErrorLx([]byte(sample.content))
			if (parseErr != nil) != sample.corrupt {
				t.Fatalf("parse error %v, want corrupt=%v", parseErr, sample.corrupt)
			}
			_, storeErr := store.New(t.Logf, statePath)
			switch sample.name {
			case "null":
				// Loads, and the first WriteState would panic on the nil map.
				if storeErr != nil {
					t.Fatalf("store: %v", storeErr)
				}
			case "tpm sealed":
				// Not ours to set aside: the store migrates it (or reports that
				// it cannot).
			default:
				if (storeErr != nil) != sample.corrupt {
					t.Fatalf("store error %v, want corrupt=%v", storeErr, sample.corrupt)
				}
			}
		})
	}
}

func TestSetAsideCorruptState_LX(t *testing.T) {
	now := time.Unix(1765000000, 0)
	for _, sample := range stateSamplesLx {
		t.Run(sample.name, func(t *testing.T) {
			dir := t.TempDir()
			statePath := filepath.Join(dir, stateFileNameLx)
			if err := os.WriteFile(statePath, []byte(sample.content), 0o600); err != nil {
				t.Fatal(err)
			}
			var warnings []string
			err := setAsideCorruptStateLx(dir, now, func(args ...any) {
				warnings = append(warnings, F.ToString(args...))
			})
			if err != nil {
				t.Fatal(err)
			}
			moved := statePath + ".corrupt-1765000000"
			_, statErr := os.Stat(statePath)
			_, movedErr := os.Stat(moved)
			if sample.corrupt {
				if !errors.Is(statErr, os.ErrNotExist) || movedErr != nil || len(warnings) != 1 {
					t.Fatalf("not set aside: state %v, moved %v, warnings %q", statErr, movedErr, warnings)
				}
				if content, _ := os.ReadFile(moved); string(content) != sample.content {
					t.Fatalf("moved content %q", content)
				}
				if !strings.Contains(warnings[0], "needs a new login") {
					t.Fatalf("warning %q", warnings[0])
				}
				// tsnet then starts clean in the same directory.
				if _, storeErr := store.New(t.Logf, statePath); storeErr != nil {
					t.Fatalf("store after the move: %v", storeErr)
				}
			} else if statErr != nil || movedErr == nil || len(warnings) != 0 {
				t.Fatalf("touched: state %v, moved %v, warnings %q", statErr, movedErr, warnings)
			}
		})
	}
}

func TestSetAsideCorruptStateLeavesMissingAndEmpty_LX(t *testing.T) {
	warn := func(args ...any) { t.Fatalf("warned: %v", args) }
	dir := t.TempDir()
	if err := setAsideCorruptStateLx(dir, time.Now(), warn); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(dir, stateFileNameLx)
	if err := os.WriteFile(statePath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := setAsideCorruptStateLx(dir, time.Now(), warn); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(statePath); err != nil {
		t.Fatal(err)
	}
}

// TestSetAsideCorruptStateKeepsLastCopy_LX: a new copy takes a free name, and
// the earlier copies are removed; other files and directories stay.
func TestSetAsideCorruptStateKeepsLastCopy_LX(t *testing.T) {
	now := time.Unix(1765000000, 0)
	dir := t.TempDir()
	statePath := filepath.Join(dir, stateFileNameLx)
	for _, name := range []string{".corrupt-1765000000", ".corrupt-1765000000-2", ".corrupt-1764000000"} {
		if err := os.WriteFile(statePath+name, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(statePath+".corrupt-dir", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tailscaled.log.conf"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := setAsideCorruptStateLx(dir, now, func(...any) {}); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(statePath + ".corrupt-1765000000-3"); err != nil || string(content) != "{" {
		t.Fatalf("the new copy: %q %v", content, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	want := []string{"tailscaled.log.conf", "tailscaled.state.corrupt-1765000000-3", "tailscaled.state.corrupt-dir"}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("left %v, want %v", names, want)
	}
}

func newStartTestEndpointLx(t *testing.T, stateDirectory string) *Endpoint {
	t.Helper()
	logger := log.NewNOPFactory().NewLogger("tailscale")
	ctx := context.Background()
	return &Endpoint{
		ctx:      ctx,
		logger:   logger,
		server:   &tsnet.Server{Dir: stateDirectory},
		taildrop: newTaildropManager(ctx, logger, "ts", filepath.Join(t.TempDir(), "Taildrop"), nil),
	}
}

// TestStartSetsAsideCorruptState_LX: the Initialize stage of the endpoint
// moves the broken file before anything can start tsnet.
func TestStartSetsAsideCorruptState_LX(t *testing.T) {
	stateDirectory := filepath.Join(t.TempDir(), "tailscale", "node")
	if err := os.MkdirAll(stateDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(stateDirectory, stateFileNameLx)
	if err := os.WriteFile(statePath, []byte(`{"_machinekey":`), 0o600); err != nil {
		t.Fatal(err)
	}
	endpoint := newStartTestEndpointLx(t, stateDirectory)
	scope := adapter.NewScope(context.Background(), endpoint.logger)
	defer scope.Close()
	if err := endpoint.Start(adapter.StartStateInitialize, scope); err != nil {
		t.Fatal(err)
	}
	if endpoint.startFailure.Load() != nil {
		t.Fatalf("failed: %v", endpoint.startFailure.Load().err)
	}
	if _, err := os.Stat(statePath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state still there: %v", err)
	}
	matches, _ := filepath.Glob(statePath + ".corrupt-*")
	if len(matches) != 1 {
		t.Fatalf("moved copies: %v", matches)
	}
}

// TestStartFailureFailsEndpointOnly_LX: a start error is not returned to the
// box, the endpoint's scope is closed, later stages are skipped, and every
// entry the daemon uses answers with the failure instead of panicking on the
// tsnet server that never ran.
func TestStartFailureFailsEndpointOnly_LX(t *testing.T) {
	parent := t.TempDir()
	blocker := filepath.Join(parent, "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// The state directory lies under a regular file: MkdirAll fails.
	endpoint := newStartTestEndpointLx(t, filepath.Join(blocker, "tailscale"))
	scope := adapter.NewScope(context.Background(), endpoint.logger)
	defer scope.Close()
	var closed atomic.Bool
	scope.Add(func() error {
		closed.Store(true)
		return nil
	})
	for _, stage := range adapter.ListStartStages {
		if err := endpoint.Start(stage, scope); err != nil {
			t.Fatalf("stage %s returned %v", stage, err)
		}
	}
	failure := endpoint.startFailure.Load()
	if failure == nil || failure.stage != adapter.StartStateInitialize {
		t.Fatalf("failure %+v", failure)
	}
	if !closed.Load() {
		t.Fatal("the scope of the endpoint is not closed")
	}
	if endpoint.started.Load() {
		t.Fatal("started")
	}
	if state := endpoint.IdleState().State; state != adapter.EndpointStateFailed {
		t.Fatalf("idle state %q", state)
	}
	status, err := endpoint.TailscaleStatus()
	if err != nil || status.BackendState != backendStateFailedLx || len(status.Health) != 1 {
		t.Fatalf("status %+v %v", status, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var streamed atomic.Pointer[adapter.TailscaleEndpointStatus]
	done := make(chan error, 1)
	go func() {
		done <- endpoint.SubscribeTailscaleStatus(ctx, func(status *adapter.TailscaleEndpointStatus) {
			streamed.Store(status)
		})
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("subscription ended with %v", err)
	}
	if status := streamed.Load(); status == nil || status.BackendState != backendStateFailedLx {
		t.Fatalf("streamed %+v", status)
	}
	if err := endpoint.StartTailscalePing(context.Background(), "100.64.0.1", func(*adapter.TailscalePingResult) {
		t.Fatal("ping result")
	}); err == nil {
		t.Fatal("ping started")
	}
	destination := M.ParseSocksaddrHostPort("100.64.0.1", 80)
	if _, err := endpoint.DialContext(context.Background(), N.NetworkTCP, destination); err == nil || !strings.Contains(err.Error(), "failed to start") {
		t.Fatalf("dial: %v", err)
	}
	if _, err := endpoint.ListenPacket(context.Background(), destination); err == nil || !strings.Contains(err.Error(), "failed to start") {
		t.Fatalf("listen: %v", err)
	}
	if err := endpoint.SetEnabled(false); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("toggle: %v", err)
	}
}

// TestStateDirectoryCheckFailsEndpointOnly_LX: the daemon's check of the state
// directory (SPEC 183 §4.3) runs before the endpoint creates it; its error is
// the endpoint's, not the box's.
func TestStateDirectoryCheckFailsEndpointOnly_LX(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "missing", "ts")
	lxtailscale.SetCheckStateDirectory(func(checked string) error {
		if checked != directory {
			t.Errorf("checked %s", checked)
		}
		return errors.New("does not exist, create it")
	})
	defer lxtailscale.SetCheckStateDirectory(nil)
	endpoint := newStartTestEndpointLx(t, directory)
	scope := adapter.NewScope(context.Background(), endpoint.logger)
	defer scope.Close()
	for _, stage := range adapter.ListStartStages {
		if err := endpoint.Start(stage, scope); err != nil {
			t.Fatalf("stage %s returned %v", stage, err)
		}
	}
	status, err := endpoint.TailscaleStatus()
	if err != nil || status.BackendState != backendStateFailedLx || len(status.Health) != 1 || status.Health[0] != "does not exist, create it" {
		t.Fatalf("status %+v %v", status, err)
	}
	if _, err := os.Stat(filepath.Dir(directory)); !os.IsNotExist(err) {
		t.Fatal("the directory was created:", err)
	}
}
