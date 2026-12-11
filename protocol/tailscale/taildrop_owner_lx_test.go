//go:build with_tailscale && unix

package tailscale

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtaildrop"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/tailscale/tsnet"
)

// lx: SPEC 181 — the daemon's hook gives a received file its owner; with
// disable_taildrop the core does not touch the folder (§5.1, §5.4).

func newTestTaildropManager(t *testing.T, directory string) *taildropManager {
	t.Helper()
	return newTaildropManager(context.Background(), log.NewNOPFactory().NewLogger("taildrop"), "ts", directory, nil)
}

func setFileCreated(t *testing.T, hook func(*os.File) error) {
	t.Helper()
	previous := lxtaildrop.FileCreated
	lxtaildrop.FileCreated = hook
	t.Cleanup(func() { lxtaildrop.FileCreated = previous })
}

func TestTaildropHookSetsModeOnPartialAndFinal_LX(t *testing.T) {
	directory := t.TempDir()
	manager := newTestTaildropManager(t, directory)
	defer manager.close()
	var calls int
	setFileCreated(t, func(file *os.File) error {
		calls++
		return file.Chmod(0o600)
	})
	oldMask := syscall.Umask(0)
	defer syscall.Umask(oldMask)
	err := manager.putFile("sender", "peer", "file.txt", bytes.NewReader([]byte("content")), 0, 7, nil)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("hook called %d times", calls)
	}
	info, err := os.Stat(filepath.Join(directory, "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("final file mode %v", info.Mode().Perm())
	}
}

func TestTaildropHookRepeatsOnResumedReceive_LX(t *testing.T) {
	directory := t.TempDir()
	manager := newTestTaildropManager(t, directory)
	defer manager.close()
	partial := filepath.Join(directory, "file.txt.sender"+taildropPartialSuffix)
	if err := os.WriteFile(partial, []byte("cont"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The owner made the partial file executable in between.
	if err := os.Chmod(partial, 0o755); err != nil {
		t.Fatal(err)
	}
	var modes []os.FileMode
	setFileCreated(t, func(file *os.File) error {
		info, err := file.Stat()
		if err != nil {
			return err
		}
		modes = append(modes, info.Mode().Perm())
		return file.Chmod(0o600)
	})
	err := manager.putFile("sender", "peer", "file.txt", bytes.NewReader([]byte("ent")), 4, 3, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(modes) != 1 || modes[0] != 0o755 {
		t.Fatalf("hook saw %v", modes)
	}
	info, err := os.Stat(filepath.Join(directory, "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("final file mode %v", info.Mode().Perm())
	}
	content, _ := os.ReadFile(filepath.Join(directory, "file.txt"))
	if string(content) != "content" {
		t.Fatalf("content %q", content)
	}
}

func TestTaildropHookFailureFailsReceive_LX(t *testing.T) {
	directory := t.TempDir()
	manager := newTestTaildropManager(t, directory)
	defer manager.close()
	hookErr := errors.New("no such owner")
	setFileCreated(t, func(file *os.File) error { return hookErr })
	err := manager.putFile("sender", "peer", "file.txt", bytes.NewReader([]byte("content")), 0, 7, nil)
	if !errors.Is(err, hookErr) {
		t.Fatalf("receive: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(directory, "file.txt")); !os.IsNotExist(statErr) {
		t.Fatalf("final file exists: %v", statErr)
	}
	partialName := "file.txt.sender" + taildropPartialSuffix
	manager.access.Lock()
	_, scheduled := manager.deleteTimers[partialName]
	manager.access.Unlock()
	if !scheduled {
		t.Fatal("the partial file is not scheduled for removal")
	}
	// The core's timer fires: nothing stays behind.
	manager.deleteExpired(partialName)
	if _, statErr := os.Stat(filepath.Join(directory, partialName)); !os.IsNotExist(statErr) {
		t.Fatalf("partial file stays: %v", statErr)
	}
}

func TestTaildropWithoutHookKeepsUpstreamMode_LX(t *testing.T) {
	directory := t.TempDir()
	manager := newTestTaildropManager(t, directory)
	defer manager.close()
	setFileCreated(t, nil)
	oldMask := syscall.Umask(0o022)
	defer syscall.Umask(oldMask)
	err := manager.putFile("sender", "peer", "file.txt", bytes.NewReader([]byte("content")), 0, 7, nil)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(directory, "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("final file mode %v, want the upstream 0644", info.Mode().Perm())
	}
}

func TestTaildropHookGivesFileToOwner_LX(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("needs root")
	}
	directory := t.TempDir()
	manager := newTestTaildropManager(t, directory)
	defer manager.close()
	const uid, gid = 65534, 65533
	setFileCreated(t, func(file *os.File) error {
		if err := file.Chown(uid, gid); err != nil {
			return err
		}
		return file.Chmod(0o600)
	})
	oldMask := syscall.Umask(0)
	defer syscall.Umask(oldMask)
	err := manager.putFile("sender", "peer", "file.txt", bytes.NewReader([]byte("content")), 0, 7, nil)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(directory, "file.txt"))
	if err != nil {
		t.Fatal(err)
	}
	stat := info.Sys().(*syscall.Stat_t)
	if stat.Uid != uid || stat.Gid != gid || info.Mode().Perm() != 0o600 {
		t.Fatalf("final file %d:%d %v", stat.Uid, stat.Gid, info.Mode().Perm())
	}
}

func TestTaildropDisabledDoesNotTouchFolder_LX(t *testing.T) {
	directory := t.TempDir()
	if err := os.WriteFile(filepath.Join(directory, "old.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A deletion marker: the walk of start() would remove old.txt.
	if err := os.WriteFile(filepath.Join(directory, "old.txt"+taildropDeletedSuffix), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	manager := newTestTaildropManager(t, directory)
	defer manager.close()
	manager.disabled = true
	manager.start()
	if _, err := os.Stat(filepath.Join(directory, "old.txt")); err != nil {
		t.Fatalf("start walked the folder: %v", err)
	}
	inbox := manager.inbox()
	if len(inbox.Files) != 0 {
		t.Fatalf("inbox %v", inbox.Files)
	}
	if count := manager.waitingFileCount(); count != 0 {
		t.Fatalf("waiting %d", count)
	}
	if _, _, err := manager.openFile("old.txt"); !errors.Is(err, adapter.ErrTaildropDisabled) {
		t.Fatalf("open: %v", err)
	}
	if err := manager.deleteFile("old.txt"); !errors.Is(err, adapter.ErrTaildropDisabled) {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(directory, "old.txt")); err != nil {
		t.Fatalf("file removed: %v", err)
	}
}

func TestTaildropDisabledSkipsFolderAtStart_LX(t *testing.T) {
	base := t.TempDir()
	target := t.TempDir()
	for name, prepare := range map[string]func(path string) error{
		"missing": func(string) error { return nil },
		"file":    func(path string) error { return os.WriteFile(path, nil, 0o600) },
		"link":    func(path string) error { return os.Symlink(target, path) },
	} {
		t.Run(name, func(t *testing.T) {
			directory := filepath.Join(base, name)
			if err := prepare(directory); err != nil {
				t.Fatal(err)
			}
			endpoint := &Endpoint{
				ctx:              context.Background(),
				server:           &tsnet.Server{Dir: filepath.Join(base, name+"-state")},
				taildrop:         newTestTaildropManager(t, filepath.Join(directory, "inbox")),
				taildropDisabled: true,
			}
			if err := endpoint.startStage(adapter.StartStateInitialize, nil); err != nil {
				t.Fatalf("start: %v", err)
			}
			if _, err := os.Lstat(filepath.Join(directory, "inbox")); err == nil {
				t.Fatalf("folder created: %v", err)
			}
			entries, _ := os.ReadDir(target)
			if len(entries) != 0 {
				t.Fatalf("followed the link: %v", entries)
			}
			if !endpoint.taildrop.disabled {
				t.Fatal("manager not disabled")
			}
		})
	}
}
