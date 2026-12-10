//go:build with_lxd

package lxd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// SPEC 180 §6: the Tailscale zone and the Taildrop root as directories of
// their own.

// Removing an unused state directory removes the node's Taildrop folder.
func TestTailscaleGCRemovesTaildropFolder(t *testing.T) {
	g := newGCTest(t)
	name := tailscaleNodeName("a")
	g.apply(tsNode("a"))
	g.mkdir(name)
	folder := filepath.Join(g.drop, name)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTaildropFile(t, folder, "a.pdf")
	g.pass()
	g.apply()
	g.elapsed = 7 * gcDay
	g.pass()
	if g.exists(name) || fileExists(folder) {
		t.Fatalf("state %v, Taildrop folder %v", g.exists(name), fileExists(folder))
	}
}

// tailscale.state_gc: false deletes no directory and still deletes an
// expired Taildrop file.
func TestTailscaleGCStateOff(t *testing.T) {
	g, _, inbox := newTaildropTest(t)
	g.control.tailscaleGCOff = true
	name := tailscaleNodeName("a")
	g.mkdir(name)
	g.mkdir("orphan")
	writeTaildropFile(t, inbox, "a.pdf")
	g.pass()
	g.elapsed = 30 * gcDay
	g.pass()
	if !g.exists("orphan") || !g.exists(name) {
		t.Fatal("a directory removed with state_gc off")
	}
	if record := g.record("orphan"); record == nil || record.IdleSince == nil {
		t.Fatalf("the record still runs: %+v", record)
	}
	if fileExists(filepath.Join(inbox, "a.pdf")) {
		t.Fatal("the expired Taildrop file kept")
	}
}

// Retention looks only into taildrop_dir: an inbox the config sets elsewhere
// is not touched.
func TestTaildropRetentionOnlyInTaildropDir(t *testing.T) {
	g := newGCTest(t)
	g.control.service = &taildropCore{fakeReloader: fakeReloader{failFor: map[string]error{}}}
	elsewhere := filepath.Join(g.root, tailscaleNodeName("a"), "files")
	g.apply(map[string]any{"type": "tailscale", "tag": "a", "taildrop_directory": elsewhere})
	if err := os.MkdirAll(elsewhere, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTaildropFile(t, elsewhere, "a.pdf")
	g.pass()
	g.elapsed = 30 * gcDay
	g.pass()
	if !fileExists(filepath.Join(elsewhere, "a.pdf")) {
		t.Fatal("a file outside taildrop_dir removed")
	}
	if len(g.control.tailscaleGC.inboxes) != 0 {
		t.Fatalf("records %v", g.control.tailscaleGC.inboxes)
	}
}

// A node whose state directory is the zone itself keeps every directory in
// the zone busy: the collection deletes nothing under it.
func TestTailscaleGCExplicitZoneKeepsAll(t *testing.T) {
	g := newGCTest(t)
	g.mkdir("orphan")
	g.apply(map[string]any{"type": "tailscale", "tag": "a", "state_directory": g.root})
	g.pass()
	g.elapsed = 30 * gcDay
	g.pass()
	if !g.exists("orphan") {
		t.Fatal("removed a directory under a node's explicit state directory")
	}
}

// The warnings go to the log on apply, not on the busyness checks.
func TestTailscaleWarningsOnlyOnApply(t *testing.T) {
	g := newGCTest(t)
	outside := filepath.Join(filepath.Dir(g.root), "outside")
	content := tailscaleConfigJSON(t, map[string]any{"type": "tailscale", "tag": "a", "state_directory": outside})
	_, _, warnings, err := tailscaleCoreConfig(content, g.control.tailscalePaths())
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "state_directory "+outside+" is outside") {
		t.Fatalf("%q %v", warnings, err)
	}
	// tailscaleNodesOf is what the busyness check, the pass and the listing
	// use: it returns no warnings to write.
	nodes, err := g.control.tailscaleNodesOf(content)
	if err != nil || len(nodes) != 1 || nodes[0].name != "" || nodes[0].stateDir != outside {
		t.Fatalf("%+v %v", nodes, err)
	}
}

// Deletion on the client's request removes the node's Taildrop folder too.
func TestTailscaleDeleteRemovesTaildropFolder(t *testing.T) {
	g := newGCTest(t)
	name := tailscaleNodeName("a")
	g.apply(tsNode("a"))
	g.mkdir(name)
	g.pass()
	g.apply()
	folder := filepath.Join(g.drop, name)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	server := resourceServer(t, g.control).URL
	if status, body := deleteTailscaleState(t, server, name); status != 200 {
		t.Fatalf("%d %v", status, body)
	}
	if g.exists(name) || fileExists(folder) {
		t.Fatalf("state %v, Taildrop folder %v", g.exists(name), fileExists(folder))
	}
}
