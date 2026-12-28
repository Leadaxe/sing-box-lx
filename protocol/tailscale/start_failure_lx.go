//go:build with_tailscale

package tailscale

// lx: SPEC 175 — the start of a Tailscale endpoint fails the endpoint, not the
// box, and a tailscaled.state that does not parse is set aside instead of
// failing the start.
//
// the Tailscale client reads tailscaled.state when it starts; a file that does not
// decode is a start error, and upstream returns it from Start, which stops the
// whole box. The file is checked under the lock of the state directory, right before
// the client starts, so the file of a core that still runs is left alone: a file that does not decode the way the client decodes it
// is renamed to tailscaled.state.corrupt-<unix>, and the node starts
// unregistered.
//
// Any other start error is logged, the scope of the endpoint is closed (the
// system tun, the client), and the box goes on. The
// endpoint stays not started: dials return the start error, the status
// reports BackendState "Failed" with the error in Health, IdleState reports
// "failed".

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/common/lxtailscale"
	E "github.com/sagernet/sing/common/exceptions"
)

const (
	stateFileNameLx = "tailscaled.state"
	// backendStateFailedLx is the BackendState of an endpoint whose start
	// failed; tailscale's own states never take this value.
	backendStateFailedLx = "Failed"
)

type startFailureLx struct {
	stage adapter.StartStage
	err   error
}

func (t *Endpoint) startStageLx(stage adapter.StartStage, scope *adapter.Scope) error {
	if t.startScope == nil {
		t.startScope = scope
	}
	if t.startFailure.Load() != nil {
		return nil
	}
	var err error
	if stage == adapter.StartStateInitialize {
		// SPEC 183 §4.3: the daemon does not let root create a state
		// directory the config puts outside the daemon's own folders.
		err = lxtailscale.CheckStateDirectory(t.stateDirectory)
	}
	if err == nil {
		err = t.startStage(stage, scope)
	}
	if err != nil {
		t.failStartLx(stage, err)
	}
	return nil
}

// failStartLx records the first start failure and closes what the endpoint
// has started so far. Later stages are skipped.
func (t *Endpoint) failStartLx(stage adapter.StartStage, err error) {
	if !t.startFailure.CompareAndSwap(nil, &startFailureLx{stage: stage, err: err}) {
		return
	}
	t.logger.Error("start failed at stage ", stage, ", the endpoint stays down and the rest keeps running: ", err)
	if t.startScope != nil {
		closeErr := t.startScope.Close()
		if closeErr != nil {
			t.logger.Debug("close after the failed start: ", closeErr)
		}
	}
}

// notReadyLx is the dial error of an endpoint that is not started.
func (t *Endpoint) notReadyLx() error {
	if failure := t.startFailure.Load(); failure != nil {
		return E.Cause(failure.err, "Tailscale failed to start")
	}
	return E.New("Tailscale is not ready yet")
}

func (t *Endpoint) failedStatusLx(failure *startFailureLx) *adapter.TailscaleEndpointStatus {
	return &adapter.TailscaleEndpointStatus{
		BackendState: backendStateFailedLx,
		KeyAuth:      t.keyAuth,
		Health:       []string{failure.err.Error()},
	}
}

// subscribeFailedStatusLx delivers the failed status once and holds the
// subscription until the context ends, like the stream of a started endpoint.
func (t *Endpoint) subscribeFailedStatusLx(ctx context.Context, fn func(*adapter.TailscaleEndpointStatus), failure *startFailureLx) error {
	fn(t.failedStatusLx(failure))
	<-ctx.Done()
	return ctx.Err()
}

// openStateLx takes the state directory for this endpoint and looks at the state.
func (t *Endpoint) openStateLx(scope *adapter.Scope) error {
	err := endpoint.LockStateDirectory(t.ctx, scope, "Tailscale", t.stateDirectory, "tailscaled.state.lock")
	if err != nil {
		return err
	}
	return setAsideCorruptStateLx(t.stateDirectory, time.Now(), t.logger.Warn)
}

// setAsideCorruptStateLx renames dir/tailscaled.state when the client would
// fail to read it; an empty one is removed, as the client does not start on
// it. A TPM-sealed one is set aside too. A missing file is left alone (the node
// starts clean), so is a file that cannot be read (the error stays the client's).
func setAsideCorruptStateLx(dir string, now time.Time, warn func(args ...any)) error {
	statePath := filepath.Join(dir, stateFileNameLx)
	content, err := os.ReadFile(statePath)
	if err != nil {
		return nil
	}
	if len(content) == 0 {
		return os.Remove(statePath)
	}
	parseErr := stateFileParseErrorLx(content)
	if parseErr == nil {
		return nil
	}
	target, err := corruptStatePathLx(statePath, now)
	if err != nil {
		return err
	}
	err = os.Rename(statePath, target)
	if err != nil {
		return E.Cause(err, "set aside the corrupt ", statePath)
	}
	warn("the state in ", statePath, " does not parse (", parseErr, "): moved to ", filepath.Base(target),
		"; the node starts unregistered and needs a new login")
	removeOlderCorruptStatesLx(statePath, target, warn)
	return nil
}

// removeOlderCorruptStatesLx keeps only the copy just set aside: the earlier
// copies hold keys of a registration that is gone. A copy that cannot be
// removed is reported and left; it does not fail the start.
func removeOlderCorruptStatesLx(statePath string, keep string, warn func(args ...any)) {
	directory := filepath.Dir(statePath)
	entries, err := os.ReadDir(directory)
	if err != nil {
		return
	}
	prefix := filepath.Base(statePath) + ".corrupt-"
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || name == filepath.Base(keep) || !entry.Type().IsRegular() {
			continue
		}
		err = os.Remove(filepath.Join(directory, name))
		if err != nil {
			warn("remove the earlier corrupt state ", name, ": ", err)
		}
	}
}

// stateFileParseErrorLx decodes the file the way the client does. A JSON null
// decodes without an error into a nil map, on which the first write panics, so
// it counts as broken too.
func stateFileParseErrorLx(content []byte) error {
	var cache map[string][]byte
	err := json.Unmarshal(content, &cache)
	if stateFileSealedLx(content) {
		// It decodes as a state without a login, and the client would write a new
		// one over it.
		return E.New("it is sealed with a TPM by the official client, which this version does not read")
	}
	if err == nil {
		if cache == nil {
			return E.New("the state is null")
		}
		return nil
	}
	return err
}

// stateFileSealedLx reports the TPM-sealed shape of the official client by its
// keys: exactly key, nonce and data, without _machinekey.
func stateFileSealedLx(content []byte) bool {
	var keys map[string]json.RawMessage
	if json.Unmarshal(content, &keys) != nil || len(keys) != 3 {
		return false
	}
	for _, key := range []string{"key", "nonce", "data"} {
		if _, found := keys[key]; !found {
			return false
		}
	}
	return true
}

func corruptStatePathLx(statePath string, now time.Time) (string, error) {
	base := statePath + ".corrupt-" + strconv.FormatInt(now.Unix(), 10)
	target := base
	for index := 2; index < 100; index++ {
		_, err := os.Lstat(target)
		if errors.Is(err, fs.ErrNotExist) {
			return target, nil
		}
		if err != nil {
			return "", E.Cause(err, "check ", target)
		}
		target = base + "-" + strconv.Itoa(index)
	}
	return "", E.New("no free name for the corrupt ", statePath)
}
