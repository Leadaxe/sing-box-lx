//go:build with_lxd

package lxd

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// SPEC 176 §6 and ALGORITHM.md: collection of unused Tailscale state
// directories on the daemon's running time. Each trace of ALGORITHM §6 is its
// own test.

const gcDay = 24 * time.Hour

type gcTest struct {
	t       *testing.T
	control *controller
	service *fakeReloader
	root    string
	// drop is tailscale.taildrop_dir.
	drop    string
	elapsed time.Duration
}

// useTailscaleDirs gives control the default directories of stateDir:
// the zone <state>/tailscale and the Taildrop root <state>/taildrop.
func useTailscaleDirs(control *controller, stateDir string) {
	control.infoStateDir = stateDir
	control.infoTailscaleDir = filepath.Join(stateDir, tailscaleStateRootName)
	control.infoTaildropDir = filepath.Join(stateDir, defaultTaildropDirName)
	// A relative path of a config resolves from here, as from core.dir.
	control.workDir = stateDir
}

func newGCTest(t *testing.T) *gcTest {
	t.Helper()
	test := &gcTest{t: t, service: &fakeReloader{failFor: map[string]error{}}}
	test.control = newTestController(t, test.service, nil)
	stateDir, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	useTailscaleDirs(test.control, stateDir)
	test.root = test.control.infoTailscaleDir
	test.drop = test.control.infoTaildropDir
	test.restart()
	return test
}

// restart loads the records as a new daemon process would: the monotonic
// clock starts again from zero.
func (g *gcTest) restart() {
	g.elapsed = 0
	g.control.tailscaleGC = newTailscaleGC(g.control.store, 0, 0, func() time.Duration { return g.elapsed })
}

func (g *gcTest) mkdir(name string) {
	g.t.Helper()
	if err := os.MkdirAll(filepath.Join(g.root, name), 0o700); err != nil {
		g.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(g.root, name, "tailscaled.state"), []byte("{}"), 0o600); err != nil {
		g.t.Fatal(err)
	}
}

func (g *gcTest) exists(name string) bool {
	_, err := os.Stat(filepath.Join(g.root, name))
	return err == nil
}

func (g *gcTest) pass() {
	g.control.applyAccess.Lock()
	g.control.tailscaleGCPass()
	g.control.applyAccess.Unlock()
}

func (g *gcTest) apply(endpoints ...map[string]any) {
	g.t.Helper()
	if result := g.control.Apply(context.Background(), tailscaleConfigJSON(g.t, endpoints...)); result.Outcome != applyApplied {
		g.t.Fatalf("apply: %+v", result)
	}
}

func (g *gcTest) record(name string) *tailscaleGCRecord {
	return g.control.tailscaleGC.records[foldPath(name)]
}

// inboxRecord is the Taildrop record of the inbox <drop>/<name>.
func (g *gcTest) inboxRecord(name string) map[string]int64 {
	return g.control.tailscaleGC.inboxes[foldPath(name)]
}

func (g *gcTest) touch(server string, tags ...string) tailscaleTouchResponse {
	g.t.Helper()
	body, _ := json.Marshal(map[string]any{"tags": tags})
	response, err := http.Post(server+"/admin/tailscale-state/touch", "application/json", strings.NewReader(string(body)))
	if err != nil {
		g.t.Fatal(err)
	}
	defer response.Body.Close()
	var result tailscaleTouchResponse
	if response.StatusCode != http.StatusOK || json.NewDecoder(response.Body).Decode(&result) != nil {
		g.t.Fatalf("touch: %d", response.StatusCode)
	}
	return result
}

func deleteTailscaleStateByTag(t *testing.T, serverURL string, tag string) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequest(http.MethodDelete, serverURL+"/admin/tailscale-state?tag="+url.QueryEscape(tag), nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(response.Body).Decode(&body)
	return response.StatusCode, body
}

func tsNode(tag string) map[string]any {
	return map[string]any{"type": "tailscale", "tag": tag}
}

// Trace 1: a removed node's directory goes after 7 days of running time.
func TestTailscaleGCRemovedNode(t *testing.T) {
	g := newGCTest(t)
	name := tailscaleNodeName("a")
	g.apply(tsNode("a"))
	g.mkdir(name)
	g.pass()
	if record := g.record(name); record == nil || record.IdleSince != nil || !slices.Equal(record.Tags, []string{"a"}) {
		t.Fatalf("in use: %+v", record)
	}
	g.apply()
	if record := g.record(name); record == nil || record.IdleSince == nil || *record.IdleSince != 0 {
		t.Fatalf("G1 must start the term: %+v", record)
	}
	g.elapsed = 6 * gcDay
	g.pass()
	if !g.exists(name) {
		t.Fatal("removed after 6 days")
	}
	g.elapsed = 7 * gcDay
	g.pass()
	if g.exists(name) || g.record(name) != nil {
		t.Fatal("kept after 7 days")
	}
}

// Trace 2: a node that stays in the active config after a rollback is in use.
func TestTailscaleGCNodeKeptByRollback(t *testing.T) {
	g := newGCTest(t)
	name := tailscaleNodeName("a")
	g.apply(tsNode("a"))
	g.mkdir(name)
	failing := tailscaleConfigJSON(t, tsNode("b"))
	g.service.failFor[mustCoreContent(t, g.control, failing)] = errors.New("bind failed")
	if result := g.control.Apply(context.Background(), failing); !result.RolledBack {
		t.Fatalf("%+v", result)
	}
	if record := g.record(name); record == nil || record.IdleSince != nil {
		t.Fatalf("term runs for a node in use: %+v", record)
	}
	g.elapsed = 30 * gcDay
	g.pass()
	if !g.exists(name) {
		t.Fatal("a directory in use was removed")
	}
}

// Trace 3 and 4: a disabled node lives while the client touches it, and goes
// 7 days after the last touch.
func TestTailscaleGCTouchKeepsDisabledNode(t *testing.T) {
	g := newGCTest(t)
	name := tailscaleNodeName("a")
	g.apply(tsNode("a"))
	g.mkdir(name)
	g.apply()
	server := resourceServer(t, g.control).URL
	for day := 1; day <= 30; day++ {
		g.elapsed = time.Duration(day) * gcDay
		if result := g.touch(server, "a"); result.Touched["a"] != name || len(result.Missing) != 0 {
			t.Fatalf("touch: %+v", result)
		}
		g.pass()
		if !g.exists(name) {
			t.Fatalf("removed on day %d while touched", day)
		}
	}
	g.elapsed = 36 * gcDay
	g.pass()
	if !g.exists(name) {
		t.Fatal("removed 6 days after the last touch")
	}
	g.elapsed = 37 * gcDay
	g.pass()
	if g.exists(name) {
		t.Fatal("kept 7 days after the last touch")
	}
}

// Trace 5: while the daemon is not running the term stands still.
func TestTailscaleGCLaptopOff(t *testing.T) {
	g := newGCTest(t)
	g.mkdir("old")
	g.pass() // G2: term from T = 0
	g.elapsed = 5 * gcDay
	g.control.tailscaleGCSave() // clean stop at T = 5 days
	g.restart()                 // a month later: the monotonic clock is new
	g.elapsed = time.Hour
	g.pass()
	if !g.exists("old") {
		t.Fatal("the time the daemon was off counted")
	}
	g.elapsed = 2 * gcDay
	g.pass()
	if g.exists("old") {
		t.Fatal("kept after 7 days of running time")
	}
}

// Trace 6: the time of day plays no part: the records hold only the counter,
// and file dates far in the past or the future change nothing.
func TestTailscaleGCWallClockIgnored(t *testing.T) {
	g := newGCTest(t)
	g.mkdir("past")
	g.mkdir("future")
	for name, date := range map[string]time.Time{"past": time.Unix(0, 0), "future": time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)} {
		if err := os.Chtimes(filepath.Join(g.root, name), date, date); err != nil {
			t.Fatal(err)
		}
	}
	g.pass()
	g.elapsed = time.Minute
	g.pass()
	if !g.exists("past") || !g.exists("future") {
		t.Fatal("a directory went by its date")
	}
	content, err := os.ReadFile(filepath.Join(g.control.store.dir, tailscaleGCFile))
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]json.RawMessage
	if err = json.Unmarshal(content, &file); err != nil || len(file) != 2 || file["t"] == nil || file["directories"] == nil {
		t.Fatalf("records %s", content)
	}
	if string(file["t"]) != "60" {
		t.Fatalf("counter %s", file["t"])
	}
}

// Trace 7: a directory of an old client without a record gets the full term
// from the pass that first sees it, even late in the daemon's life.
func TestTailscaleGCDirectoryFirstSeen(t *testing.T) {
	g := newGCTest(t)
	g.control.tailscaleGC.base = 1_000_000_000
	g.mkdir("x7k2p9")
	g.pass()
	record := g.record("x7k2p9")
	if !g.exists("x7k2p9") || record == nil || record.IdleSince == nil || *record.IdleSince != 1_000_000_000 {
		t.Fatalf("G2: %+v", record)
	}
	g.apply(map[string]any{"type": "tailscale", "tag": "old", "state_directory": filepath.Join(g.root, "x7k2p9")})
	if record = g.record("x7k2p9"); record.IdleSince != nil || !slices.Equal(record.Tags, []string{"old"}) {
		t.Fatalf("G1: %+v", record)
	}
}

// Trace 8: a tag finds the directory the client named, not the one named from
// the tag.
func TestTailscaleGCTagFindsRecordedDirectory(t *testing.T) {
	g := newGCTest(t)
	g.mkdir("x7k2p9")
	g.apply(map[string]any{"type": "tailscale", "tag": "old", "state_directory": "tailscale/x7k2p9"})
	g.apply()
	server := resourceServer(t, g.control).URL
	g.elapsed = 5 * gcDay
	if result := g.touch(server, "old", "never"); result.Touched["old"] != "x7k2p9" || !slices.Equal(result.Missing, []string{"never"}) {
		t.Fatalf("touch: %+v", result)
	}
	if record := g.record("x7k2p9"); record.IdleSince == nil || *record.IdleSince != int64(5*gcDay/time.Second) {
		t.Fatalf("G4: %+v", record)
	}
	if status, body := deleteTailscaleStateByTag(t, server, "old"); status != http.StatusOK || body["name"] != "x7k2p9" {
		t.Fatalf("delete by tag: %d %v", status, body)
	}
	if g.exists("x7k2p9") || g.record("x7k2p9") != nil {
		t.Fatal("G6: directory or record left")
	}
	if status, _ := deleteTailscaleStateByTag(t, server, "old"); status != http.StatusNotFound {
		t.Fatalf("second delete: %d", status)
	}
	if status, _ := deleteTailscaleStateByTag(t, server, ""); status != http.StatusBadRequest {
		t.Fatalf("no tag: %d", status)
	}
}

// Trace 8, without a record: the tag finds the directory named from it.
func TestTailscaleGCTagFindsComputedName(t *testing.T) {
	g := newGCTest(t)
	name := tailscaleNodeName("ts-home")
	g.mkdir(name)
	server := resourceServer(t, g.control).URL
	if result := g.touch(server, "ts-home"); result.Touched["ts-home"] != name {
		t.Fatalf("touch: %+v", result)
	}
	if record := g.record(name); record == nil || !slices.Equal(record.Tags, []string{"ts-home"}) || record.IdleSince == nil {
		t.Fatalf("record: %+v", record)
	}
	if status, body := deleteTailscaleStateByTag(t, server, "ts-home"); status != http.StatusOK || body["name"] != name {
		t.Fatalf("delete: %d %v", status, body)
	}
}

// Trace 9: a node that comes back stops its term and keeps its directory.
func TestTailscaleGCNodeReturns(t *testing.T) {
	g := newGCTest(t)
	name := tailscaleNodeName("a")
	g.apply(tsNode("a"))
	g.mkdir(name)
	g.apply()
	g.elapsed = 3 * gcDay
	g.apply(tsNode("a"))
	if record := g.record(name); record.IdleSince != nil {
		t.Fatalf("G1: %+v", record)
	}
	g.elapsed = 30 * gcDay
	g.pass()
	if !g.exists(name) {
		t.Fatal("a returned node lost its directory")
	}
}

// Trace 10: broken records start afresh; nothing goes before the full term,
// directories in use stay in use.
func TestTailscaleGCCorruptRecords(t *testing.T) {
	g := newGCTest(t)
	name := tailscaleNodeName("a")
	g.apply(tsNode("a"))
	g.mkdir(name)
	g.mkdir("gone")
	g.pass()
	g.elapsed = 100 * gcDay
	g.control.tailscaleGCSave()
	path := filepath.Join(g.control.store.dir, tailscaleGCFile)
	content, _ := os.ReadFile(path)
	if err := os.WriteFile(path, content[:len(content)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	g.restart()
	if g.control.tailscaleGC.now() != 0 || len(g.control.tailscaleGC.records) != 0 {
		t.Fatal("G9: records not reset")
	}
	g.pass()
	if record := g.record("gone"); record == nil || record.IdleSince == nil || *record.IdleSince != 0 {
		t.Fatalf("G2 after G9: %+v", record)
	}
	if record := g.record(name); record == nil || record.IdleSince != nil {
		t.Fatalf("in use after G9: %+v", record)
	}
	g.elapsed = 6 * gcDay
	g.pass()
	if !g.exists("gone") || !g.exists(name) {
		t.Fatal("removed before the full term")
	}
}

// Trace 11: an unreadable config skips the pass and refuses deletes.
func TestTailscaleGCUnreadableConfig(t *testing.T) {
	g := newGCTest(t)
	g.mkdir("gone")
	g.pass()
	if err := g.control.store.SaveLastGood(`{"endpoints": [`); err != nil {
		t.Fatal(err)
	}
	g.elapsed = 30 * gcDay
	g.pass()
	if !g.exists("gone") {
		t.Fatal("G8: removed under an unreadable config")
	}
	server := resourceServer(t, g.control).URL
	if status, _ := deleteTailscaleState(t, server, "gone"); status != http.StatusInternalServerError {
		t.Fatalf("delete by name: %d", status)
	}
	if status, _ := deleteTailscaleStateByTag(t, server, "x"); status != http.StatusInternalServerError {
		t.Fatalf("delete by tag: %d", status)
	}
}

// Trace 12: a killed daemon loses at most the time since the last save; the
// term only grows.
func TestTailscaleGCKilledDaemon(t *testing.T) {
	g := newGCTest(t)
	g.mkdir("gone")
	g.pass() // idle since 0
	g.elapsed = 7*gcDay - time.Hour
	g.pass() // saved at 7 days - 1 h
	g.elapsed = 7*gcDay - 10*time.Minute
	g.restart() // killed 50 minutes after the save, without one
	if g.control.tailscaleGC.now() != int64((7*gcDay-time.Hour)/time.Second) {
		t.Fatalf("counter %d", g.control.tailscaleGC.now())
	}
	g.elapsed = 50 * time.Minute
	g.pass()
	if !g.exists("gone") {
		t.Fatal("removed before its term counted from the saved counter")
	}
	g.elapsed = time.Hour
	g.pass()
	if g.exists("gone") {
		t.Fatal("kept after the term")
	}
}

// G7: a record whose unused directory is gone is dropped; the record of a
// node in use stays until the core creates its directory.
func TestTailscaleGCRecordWithoutDirectory(t *testing.T) {
	g := newGCTest(t)
	g.mkdir("gone")
	g.apply(tsNode("a"))
	g.pass()
	if err := os.RemoveAll(filepath.Join(g.root, "gone")); err != nil {
		t.Fatal(err)
	}
	g.pass()
	if g.record("gone") != nil {
		t.Fatal("G7: record kept")
	}
	if record := g.record(tailscaleNodeName("a")); record == nil || !slices.Equal(record.Tags, []string{"a"}) {
		t.Fatalf("in-use record dropped: %+v", record)
	}
}

// I6: files and symlinks in the root are never collected.
func TestTailscaleGCLeavesFiles(t *testing.T) {
	g := newGCTest(t)
	g.mkdir("dir")
	if err := os.WriteFile(filepath.Join(g.root, "tailscaled.state"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.pass()
	g.elapsed = 30 * gcDay
	g.pass()
	if g.exists("dir") {
		t.Fatal("unused directory kept")
	}
	if !g.exists("tailscaled.state") {
		t.Fatal("a file of the root was removed")
	}
}

// TestTailscaleGCListAndTouchInUse: the list shows the term, tags and
// retention; touch of a node in use changes nothing.
func TestTailscaleGCListAndTouchInUse(t *testing.T) {
	g := newGCTest(t)
	name := tailscaleNodeName("a")
	g.apply(tsNode("a"))
	g.mkdir(name)
	g.mkdir("idle")
	g.pass()
	g.elapsed = gcDay
	server := resourceServer(t, g.control).URL
	if result := g.touch(server, "a"); result.Touched["a"] != name {
		t.Fatalf("touch: %+v", result)
	}
	if record := g.record(name); record.IdleSince != nil {
		t.Fatal("touch started the term of a node in use")
	}
	response, err := http.Get(server + "/admin/tailscale-state")
	if err != nil {
		t.Fatal(err)
	}
	var list tailscaleStateList
	err = json.NewDecoder(response.Body).Decode(&list)
	response.Body.Close()
	if err != nil || list.RetentionSeconds != 7*24*3600 || len(list.Directories) != 2 {
		t.Fatalf("%+v %v", list, err)
	}
	for _, entry := range list.Directories {
		switch entry.Name {
		case name:
			if !entry.InUse || entry.ExpiresInSeconds != nil || !slices.Equal(entry.Tags, []string{"a"}) {
				t.Fatalf("in use: %+v", entry)
			}
		case "idle":
			if entry.InUse || entry.ExpiresInSeconds == nil || *entry.ExpiresInSeconds != 6*24*3600 {
				t.Fatalf("idle: %+v", entry)
			}
		}
	}
	// Delete by name drops the record too (G6).
	if status, body := deleteTailscaleState(t, server, "idle"); status != http.StatusOK || body["name"] != "idle" {
		t.Fatalf("%d %v", status, body)
	}
	if g.record("idle") != nil {
		t.Fatal("record kept")
	}
}

// TestTailscaleGCTick: the hourly trigger runs a pass under the apply lock
// and stops with the daemon.
func TestTailscaleGCTick(t *testing.T) {
	g := newGCTest(t)
	g.mkdir("gone")
	g.pass()
	g.elapsed = 7 * gcDay
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() {
		g.control.runTailscaleGC(context.Background(), tick)
		close(done)
	}()
	tick <- time.Time{}
	// The second send is taken only after the first pass returned.
	tick <- time.Time{}
	if g.exists("gone") {
		t.Fatal("the tick ran no pass")
	}
	g.control.applyAccess.Lock()
	g.control.closed = true
	g.control.applyAccess.Unlock()
	tick <- time.Time{}
	<-done
}

func TestTailscaleStateRetentionDays(t *testing.T) {
	if tailscaleStateRetention(0) != 7*24*3600 || tailscaleStateRetention(2) != 2*24*3600 {
		t.Fatal("retention")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, daemonConfigFile), []byte(`{"tailscale_state_retention_days": -1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadDaemonConfig(dir); err == nil {
		t.Fatal("a negative retention must refuse the daemon.json")
	}
	if err := os.WriteFile(filepath.Join(dir, daemonConfigFile), []byte(`{"tailscale_state_retention_days": 3}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if config, _, err := LoadDaemonConfig(dir); err != nil || config.TailscaleStateRetentionDays != 3 {
		t.Fatalf("%+v %v", config, err)
	}
}
