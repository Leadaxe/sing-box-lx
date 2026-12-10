//go:build with_lxd

package lxd

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	E "github.com/sagernet/sing/common/exceptions"
)

// daemonConfigUpdateFile is daemon.json as it was before `lxd update`
// restarted the service; a rollback puts it back, so the old binary reads the
// file it wrote (SPEC 180 §7.1). Removed when the update stands.
const daemonConfigUpdateFile = "daemon.json.update"

// saveDaemonConfigForUpdate copies daemon.json to daemon.json.update (0600).
// restore puts the copy back for a rollback, discard removes it when the new
// daemon is healthy. No state dir or no daemon.json: both do nothing.
func saveDaemonConfigForUpdate(stateDir string) (restore func() error, discard func(), err error) {
	restore, discard = func() error { return nil }, func() {}
	if stateDir == "" {
		return restore, discard, nil
	}
	content, err := os.ReadFile(filepath.Join(stateDir, daemonConfigFile))
	if errors.Is(err, fs.ErrNotExist) {
		return restore, discard, nil
	}
	if err != nil {
		return restore, discard, E.Cause(err, "read ", daemonConfigFile)
	}
	stateStore, err := newStore(stateDir)
	if err != nil {
		return restore, discard, err
	}
	copyPath := filepath.Join(stateDir, daemonConfigUpdateFile)
	if err = stateStore.writeAtomic(copyPath, content); err != nil {
		return restore, discard, E.Cause(err, "save ", daemonConfigFile, " for a rollback")
	}
	restore = func() error {
		if err := stateStore.writeAtomic(filepath.Join(stateDir, daemonConfigFile), content); err != nil {
			return E.Cause(err, "restore ", daemonConfigFile, " (the copy is ", copyPath, ")")
		}
		_ = os.Remove(copyPath)
		return nil
	}
	discard = func() { _ = os.Remove(copyPath) }
	return restore, discard, nil
}
