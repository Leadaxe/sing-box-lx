//go:build with_lxd

package lxd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// SPEC 176 §6а, ALGORITHM §4а: the Taildrop inbox term. Each trace of
// ALGORITHM §6а is its own test.

// taildropCore stands for the running core: DeleteTaildropFile removes the
// file from the inbox, as the core's manager does, and is recorded.
type taildropCore struct {
	fakeReloader
	inbox   string
	deleted []string
	fail    error
}

func (c *taildropCore) DeleteTaildropFile(ctx context.Context, endpointTag string, name string) error {
	c.deleted = append(c.deleted, endpointTag+"/"+name)
	if c.fail != nil {
		return c.fail
	}
	return os.Remove(filepath.Join(c.inbox, name))
}

// newTaildropTest has node "a" applied and its inbox created, with the core
// fake that deletes through DeleteTaildropFile.
func newTaildropTest(t *testing.T) (*gcTest, *taildropCore, string) {
	t.Helper()
	g := newGCTest(t)
	inbox := filepath.Join(g.root, tailscaleNodeName("a"), "taildrop")
	core := &taildropCore{fakeReloader: fakeReloader{failFor: map[string]error{}}, inbox: inbox}
	g.control.service = core
	g.apply(tsNode("a"))
	if err := os.MkdirAll(inbox, 0o700); err != nil {
		t.Fatal(err)
	}
	return g, core, inbox
}

func writeTaildropFile(t *testing.T, inbox string, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(inbox, name), []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func fileExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// Trace 1: a file nobody removed goes after 7 days, through the running core.
func TestTaildropFileNobodyRemoved(t *testing.T) {
	g, core, inbox := newTaildropTest(t)
	writeTaildropFile(t, inbox, "a.pdf")
	g.pass()
	if record := g.record(tailscaleNodeName("a")); record.Files["a.pdf"] != 0 {
		t.Fatalf("F1: %+v", record)
	}
	g.elapsed = 6 * gcDay
	g.pass()
	if !fileExists(filepath.Join(inbox, "a.pdf")) {
		t.Fatal("removed after 6 days")
	}
	g.elapsed = 7 * gcDay
	g.pass()
	if fileExists(filepath.Join(inbox, "a.pdf")) {
		t.Fatal("kept after 7 days")
	}
	if len(core.deleted) != 1 || core.deleted[0] != "a/a.pdf" {
		t.Fatalf("not removed through the core: %v", core.deleted)
	}
	if record := g.record(tailscaleNodeName("a")); record.Files != nil {
		t.Fatalf("record kept: %+v", record)
	}
}

// Trace 2: the client deleted the file itself; the record goes (F3).
func TestTaildropFileClientDeleted(t *testing.T) {
	g, _, inbox := newTaildropTest(t)
	writeTaildropFile(t, inbox, "a.pdf")
	g.pass()
	if err := os.Remove(filepath.Join(inbox, "a.pdf")); err != nil {
		t.Fatal(err)
	}
	g.elapsed = time.Hour
	g.pass()
	if record := g.record(tailscaleNodeName("a")); record.Files != nil {
		t.Fatalf("F3: %+v", record)
	}
}

// Trace 3: a file received just before a pass is never removed in it.
func TestTaildropFileJustReceived(t *testing.T) {
	g, _, inbox := newTaildropTest(t)
	g.pass()
	g.elapsed = 30 * gcDay
	g.pass()
	writeTaildropFile(t, inbox, "new.pdf")
	g.elapsed += time.Minute
	g.pass()
	if !fileExists(filepath.Join(inbox, "new.pdf")) {
		t.Fatal("removed in the pass that first saw it")
	}
	if record := g.record(tailscaleNodeName("a")); record.Files["new.pdf"] != int64((30*gcDay+time.Minute)/time.Second) {
		t.Fatalf("F1: %+v", record)
	}
}

// Trace 4: a file still being received and a deletion marker of the core are
// left alone, without records.
func TestTaildropFilePartial(t *testing.T) {
	g, _, inbox := newTaildropTest(t)
	writeTaildropFile(t, inbox, "big.iso.n123.partial")
	writeTaildropFile(t, inbox, "old.pdf.deleted")
	g.pass()
	g.elapsed = 14 * gcDay
	g.pass()
	for _, name := range []string{"big.iso.n123.partial", "old.pdf.deleted"} {
		if !fileExists(filepath.Join(inbox, name)) {
			t.Fatalf("F4: %s removed", name)
		}
	}
	if record := g.record(tailscaleNodeName("a")); record.Files != nil {
		t.Fatalf("F4: records %+v", record)
	}
}

// Trace 5: the same name received again after a removal is a new file.
func TestTaildropFileReceivedAgain(t *testing.T) {
	g, _, inbox := newTaildropTest(t)
	writeTaildropFile(t, inbox, "a.pdf")
	g.pass()
	g.elapsed = 7 * gcDay
	g.pass()
	if fileExists(filepath.Join(inbox, "a.pdf")) {
		t.Fatal("not removed")
	}
	g.elapsed = 8 * gcDay
	writeTaildropFile(t, inbox, "a.pdf")
	g.pass()
	g.elapsed = 14 * gcDay
	g.pass()
	if !fileExists(filepath.Join(inbox, "a.pdf")) {
		t.Fatal("the new file went before its full term")
	}
	g.elapsed = 15 * gcDay
	g.pass()
	if fileExists(filepath.Join(inbox, "a.pdf")) {
		t.Fatal("the new file kept after its term")
	}
}

// Trace 6: while the daemon is not running the term stands still.
func TestTaildropFileDaemonOff(t *testing.T) {
	g, _, inbox := newTaildropTest(t)
	writeTaildropFile(t, inbox, "a.pdf")
	g.pass()
	g.elapsed = 2 * gcDay
	g.control.tailscaleGCSave()
	g.restart() // a month later
	g.elapsed = time.Hour
	g.pass()
	if !fileExists(filepath.Join(inbox, "a.pdf")) {
		t.Fatal("the time the daemon was off counted")
	}
	g.elapsed = 5 * gcDay
	g.pass()
	if fileExists(filepath.Join(inbox, "a.pdf")) {
		t.Fatal("kept after 7 days of running time")
	}
}

// Trace 7: with the core stopped the node is only in last-good; the term
// runs and the file goes from disk, the core not called.
func TestTaildropFileNodeStopped(t *testing.T) {
	g, core, inbox := newTaildropTest(t)
	writeTaildropFile(t, inbox, "a.pdf")
	g.pass()
	if err := g.control.Stop(); err != nil {
		t.Fatal(err)
	}
	g.elapsed = 7 * gcDay
	g.pass()
	if fileExists(filepath.Join(inbox, "a.pdf")) {
		t.Fatal("kept after its term")
	}
	if len(core.deleted) != 0 {
		t.Fatalf("the stopped core was called: %v", core.deleted)
	}
}

// F2: a refusal of the core falls back to the disk.
func TestTaildropFileCoreRefuses(t *testing.T) {
	g, core, inbox := newTaildropTest(t)
	core.fail = errors.New("taildrop disabled")
	writeTaildropFile(t, inbox, "a.pdf")
	g.pass()
	g.elapsed = 7 * gcDay
	g.pass()
	if fileExists(filepath.Join(inbox, "a.pdf")) || len(core.deleted) != 1 {
		t.Fatalf("no fallback: %v", core.deleted)
	}
}

// Trace 8: a symlink and a directory in the inbox stay, and so does the
// symlink's target.
func TestTaildropFileForeignEntries(t *testing.T) {
	g, _, inbox := newTaildropTest(t)
	if err := os.MkdirAll(filepath.Join(inbox, "folder"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeTaildropFile(t, filepath.Join(inbox, "folder"), "inner.pdf")
	target := filepath.Join(g.control.infoStateDir, "passwd")
	writeTaildropFile(t, g.control.infoStateDir, "passwd")
	symlinks := runtime.GOOS != "windows"
	if symlinks {
		if err := os.Symlink(target, filepath.Join(inbox, "link")); err != nil {
			t.Fatal(err)
		}
	}
	g.pass()
	g.elapsed = 30 * gcDay
	g.pass()
	for _, path := range []string{filepath.Join(inbox, "folder", "inner.pdf"), target} {
		if !fileExists(path) {
			t.Fatalf("F4: %s removed", path)
		}
	}
	if symlinks && !fileExists(filepath.Join(inbox, "link")) {
		t.Fatal("F4: symlink removed")
	}
	if record := g.record(tailscaleNodeName("a")); record.Files != nil {
		t.Fatalf("F4: records %+v", record)
	}
}

// A symlinked inbox is not entered.
func TestTaildropSymlinkedInbox(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks")
	}
	g, _, inbox := newTaildropTest(t)
	outside := filepath.Join(g.control.infoStateDir, "outside")
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTaildropFile(t, outside, "victim")
	if err := os.RemoveAll(inbox); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, inbox); err != nil {
		t.Fatal(err)
	}
	g.pass()
	g.elapsed = 30 * gcDay
	g.pass()
	if !fileExists(filepath.Join(outside, "victim")) {
		t.Fatal("removed through a symlinked inbox")
	}
}

func TestTaildropRetentionDays(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, daemonConfigFile), []byte(`{"taildrop_retention_days": -1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadDaemonConfig(dir); err == nil {
		t.Fatal("a negative taildrop retention must refuse the daemon.json")
	}
	if err := os.WriteFile(filepath.Join(dir, daemonConfigFile), []byte(`{"taildrop_retention_days": 2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	config, _, err := LoadDaemonConfig(dir)
	if err != nil || config.TaildropRetentionDays != 2 {
		t.Fatalf("%+v %v", config, err)
	}
	gc := newTailscaleGC(&store{dir: dir}, 0, config.TaildropRetentionDays, func() time.Duration { return 0 })
	if gc.taildropRetention != 2*24*3600 || newTailscaleGC(&store{dir: dir}, 0, 0, nil).taildropRetention != 7*24*3600 {
		t.Fatal("retention")
	}
}
