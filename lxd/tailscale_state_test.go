//go:build with_lxd

package lxd

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// SPEC 176: the daemon lists and removes Tailscale state directories under
// <state_dir>/tailscale only, and never one an endpoint of the active or the
// last-good config uses.

func newTailscaleStateTestController(t *testing.T) (*controller, string) {
	t.Helper()
	control := newTestController(t, &fakeReloader{}, nil)
	stateDir, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	control.infoStateDir = stateDir
	root := filepath.Join(stateDir, "tailscale")
	for _, name := range []string{"alive", "orphan", "last-good"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "tailscaled.state"), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return control, root
}

func tailscaleConfigJSON(t *testing.T, endpoints ...map[string]any) string {
	t.Helper()
	content, err := json.Marshal(map[string]any{"endpoints": endpoints})
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func deleteTailscaleState(t *testing.T, serverURL string, name string) (int, map[string]any) {
	t.Helper()
	request, err := http.NewRequest(http.MethodDelete, serverURL+"/admin/tailscale-state/"+url.PathEscape(name), nil)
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

func TestTailscaleStateDeleteAndInUse(t *testing.T) {
	control, root := newTailscaleStateTestController(t)
	control.activeContent = tailscaleConfigJSON(t,
		map[string]any{"type": "tailscale", "tag": "ts-alive", "state_directory": filepath.Join(root, "alive")},
		map[string]any{"type": "wireguard", "tag": "wg", "state_directory": filepath.Join(root, "orphan")},
	)
	err := control.store.SaveLastGood(tailscaleConfigJSON(t,
		map[string]any{"type": "tailscale", "tag": "ts-old", "state_directory": "tailscale/last-good"},
	))
	if err != nil {
		t.Fatal(err)
	}
	server := resourceServer(t, control)

	response, err := http.Get(server.URL + "/admin/tailscale-state")
	if err != nil {
		t.Fatal(err)
	}
	var list tailscaleStateList
	err = json.NewDecoder(response.Body).Decode(&list)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if list.Root != root || len(list.Directories) != 3 {
		t.Fatalf("list %+v", list)
	}
	inUse := map[string][]string{}
	for _, entry := range list.Directories {
		if entry.InUse {
			inUse[entry.Name] = entry.UsedBy
		}
	}
	if !slices.Equal(inUse["alive"], []string{"ts-alive"}) || !slices.Equal(inUse["last-good"], []string{"ts-old"}) || len(inUse) != 2 {
		t.Fatalf("in use %v", inUse)
	}

	for _, name := range []string{"alive", "last-good"} {
		if status, body := deleteTailscaleState(t, server.URL, name); status != http.StatusConflict {
			t.Fatalf("%s: %d %v", name, status, body)
		}
		if _, err := os.Stat(filepath.Join(root, name, "tailscaled.state")); err != nil {
			t.Fatalf("%s removed: %v", name, err)
		}
	}
	if status, body := deleteTailscaleState(t, server.URL, "orphan"); status != http.StatusOK {
		t.Fatalf("orphan: %d %v", status, body)
	}
	if _, err := os.Stat(filepath.Join(root, "orphan")); !os.IsNotExist(err) {
		t.Fatalf("orphan stays: %v", err)
	}
	if status, _ := deleteTailscaleState(t, server.URL, "orphan"); status != http.StatusNotFound {
		t.Fatalf("second delete: %d", status)
	}
}

func TestTailscaleStateRejectsNamesOutsideRoot(t *testing.T) {
	control, root := newTailscaleStateTestController(t)
	outside := filepath.Join(control.infoStateDir, "outside")
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	server := resourceServer(t, control)
	for _, name := range []string{"..", ".", "../outside", `..\outside`, "alive/..", outside, "a\x00b"} {
		status, body := deleteTailscaleState(t, server.URL, name)
		if status == http.StatusOK {
			t.Fatalf("%q removed: %v", name, body)
		}
	}
	for _, path := range []string{outside, filepath.Join(root, "alive"), root} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	rejected := []string{"", ".", "..", "a/b", `a\b`, "/abs", "a\x00"}
	if runtime.GOOS == "windows" {
		rejected = append(rejected, "C:", `C:\x`, "name:stream")
	}
	for _, name := range rejected {
		if _, err := tailscaleStatePath(root, name); err == nil {
			t.Fatalf("%q accepted", name)
		}
	}
	if path, err := tailscaleStatePath(root, "ts-node_1"); err != nil || path != filepath.Join(root, "ts-node_1") {
		t.Fatalf("plain name: %q %v", path, err)
	}
}

func TestTailscaleStateRefusesSymlinkAndFile(t *testing.T) {
	control, root := newTailscaleStateTestController(t)
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	server := resourceServer(t, control)
	if status, _ := deleteTailscaleState(t, server.URL, "file"); status != http.StatusBadRequest {
		t.Fatalf("file: %d", status)
	}
	if runtime.GOOS == "windows" {
		return
	}
	outside := filepath.Join(control.infoStateDir, "outside")
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "keep"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if status, _ := deleteTailscaleState(t, server.URL, "link"); status != http.StatusBadRequest {
		t.Fatalf("symlink: %d", status)
	}
	if _, err := os.Stat(filepath.Join(outside, "keep")); err != nil {
		t.Fatalf("symlink target: %v", err)
	}
	// A symlinked root is refused as a whole.
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(outside, "victim"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, root); err != nil {
		t.Fatal(err)
	}
	if status, _ := deleteTailscaleState(t, server.URL, "victim"); status == http.StatusOK {
		t.Fatal("removed through a symlinked root")
	}
	if _, err := os.Stat(filepath.Join(outside, "victim")); err != nil {
		t.Fatalf("victim: %v", err)
	}
}

// TestTailscaleStateDefaultDirectoryIsRoot: an endpoint without
// state_directory keeps its state in the root itself, so nothing under the
// root is removed while it is configured.
func TestTailscaleStateDefaultDirectoryIsRoot(t *testing.T) {
	control, root := newTailscaleStateTestController(t)
	control.activeContent = tailscaleConfigJSON(t, map[string]any{"type": "tailscale", "tag": "ts-default"})
	server := resourceServer(t, control)
	if status, body := deleteTailscaleState(t, server.URL, "orphan"); status != http.StatusConflict {
		t.Fatalf("orphan under a default root: %d %v", status, body)
	}
	if _, err := os.Stat(filepath.Join(root, "orphan")); err != nil {
		t.Fatal(err)
	}
}

func TestTailscaleStateUnreadableConfigRefuses(t *testing.T) {
	control, root := newTailscaleStateTestController(t)
	control.activeContent = `{"endpoints": [`
	server := resourceServer(t, control)
	if status, _ := deleteTailscaleState(t, server.URL, "orphan"); status != http.StatusInternalServerError {
		t.Fatalf("status %d", status)
	}
	if _, err := os.Stat(filepath.Join(root, "orphan")); err != nil {
		t.Fatal(err)
	}
}

func TestTailscaleStateMissingRoot(t *testing.T) {
	control, root := newTailscaleStateTestController(t)
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	server := resourceServer(t, control)
	response, err := http.Get(server.URL + "/admin/tailscale-state")
	if err != nil {
		t.Fatal(err)
	}
	var list tailscaleStateList
	err = json.NewDecoder(response.Body).Decode(&list)
	response.Body.Close()
	if err != nil || response.StatusCode != http.StatusOK || list.Directories == nil || len(list.Directories) != 0 {
		t.Fatalf("%d %+v %v", response.StatusCode, list, err)
	}
	if status, _ := deleteTailscaleState(t, server.URL, "orphan"); status != http.StatusNotFound {
		t.Fatalf("status %d", status)
	}
}

// TestTailscaleStateCommentedConfig: a config with comments is read, not
// refused.
func TestTailscaleStateCommentedConfig(t *testing.T) {
	control, root := newTailscaleStateTestController(t)
	alive, _ := json.Marshal(filepath.Join(root, "alive"))
	control.activeContent = "{\n// node\n\"endpoints\": [{\"type\": \"tailscale\", \"tag\": \"ts\", \"state_directory\": " + string(alive) + "}]}"
	uses, err := control.tailscaleStateUses()
	if err != nil || len(uses) != 2 || uses[0].path != filepath.Join(root, "alive") {
		t.Fatalf("%+v %v", uses, err)
	}
}
