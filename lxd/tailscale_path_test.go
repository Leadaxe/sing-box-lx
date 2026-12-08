//go:build with_lxd

package lxd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	sjson "github.com/sagernet/sing/common/json"
)

// SPEC 176 §3: the daemon sets the Tailscale state path in the copy of the
// config the core gets.

func hash8(tag string) string {
	sum := sha256.Sum256([]byte(tag))
	return hex.EncodeToString(sum[:4])
}

func TestTailscaleNodeName(t *testing.T) {
	for tag, name := range map[string]string{
		// The examples of SPEC 176 §3.3: part of the contract.
		"ts-home":   "ts-home-867eda84",
		"🇩🇪 Берлин": "b16ebff1",
		// Pinned so the rule cannot drift: every node would log in again.
		"":                            "e3b0c442",
		"Home_Node.1":                 "Home_Node.1-" + hash8("Home_Node.1"),
		"..a.b":                       "a.b-" + hash8("..a.b"),
		".🇩🇪.node":                    "node-" + hash8(".🇩🇪.node"),
		"a b/c\\d:e":                  "abcde-" + hash8("a b/c\\d:e"),
		"....":                        hash8("...."),
		strings.Repeat("x", 50):       strings.Repeat("x", 40) + "-" + hash8(strings.Repeat("x", 50)),
		"x" + strings.Repeat("é", 50): "x-" + hash8("x"+strings.Repeat("é", 50)),
	} {
		if got := tailscaleNodeName(tag); got != name {
			t.Errorf("%q: %q, want %q", tag, got, name)
		}
	}
	// The hash is of the original tag: two tags with the same clean part differ.
	if tailscaleNodeName("a b") == tailscaleNodeName("ab") {
		t.Error("the hash must be of the original tag")
	}
}

func tailscaleTestDirs(t *testing.T) (stateDir string, root string) {
	t.Helper()
	stateDir, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return stateDir, filepath.Join(stateDir, "tailscale")
}

// coreEndpoint decodes the endpoints of the core's text the way sing-box
// does (comments allowed) and returns the one with tag.
func coreEndpoint(t *testing.T, content string, tag string) map[string]any {
	t.Helper()
	var config struct {
		Endpoints []map[string]any `json:"endpoints"`
	}
	if err := sjson.NewDecoder(sjson.NewCommentFilter(strings.NewReader(content))).Decode(&config); err != nil {
		t.Fatalf("core text does not parse: %v\n%s", err, content)
	}
	for _, endpoint := range config.Endpoints {
		if endpoint["tag"] == tag {
			return endpoint
		}
	}
	t.Fatalf("no endpoint %q in %s", tag, content)
	return nil
}

func TestTailscalePathStateDirectory(t *testing.T) {
	stateDir, root := tailscaleTestDirs(t)
	t.Setenv("LXD_TS_TEST_DIR", stateDir)
	computed := filepath.Join(root, tailscaleNodeName("ts"))
	for _, test := range []struct {
		name    string
		value   any // nil = no key
		workDir string
		want    string
	}{
		{"absent", nil, stateDir, computed},
		{"empty", "", stateDir, computed},
		{"null", json.RawMessage("null"), stateDir, computed},
		{"the root itself", root, stateDir, computed},
		{"deeper than one segment", filepath.Join(root, "a", "b"), stateDir, computed},
		{"outside the zone", filepath.Join(stateDir, "elsewhere"), stateDir, computed},
		{"absolute in the zone", filepath.Join(root, "mine"), stateDir, filepath.Join(root, "mine")},
		{"relative in the zone", "tailscale/mine", stateDir, "tailscale/mine"},
		{"relative against another working directory", "tailscale/mine", filepath.Join(stateDir, "other"), computed},
		{"environment variable", "$LXD_TS_TEST_DIR/tailscale/mine", stateDir, "$LXD_TS_TEST_DIR/tailscale/mine"},
	} {
		t.Run(test.name, func(t *testing.T) {
			endpoint := map[string]any{"type": "tailscale", "tag": "ts", "taildrop_directory": filepath.Join(root, "x", "drop")}
			if test.value != nil {
				endpoint["state_directory"] = test.value
			}
			content := tailscaleConfigJSON(t, endpoint)
			core, nodes, err := tailscaleCoreConfig(content, stateDir, test.workDir)
			if err != nil {
				t.Fatal(err)
			}
			got := coreEndpoint(t, core, "ts")
			if got["state_directory"] != test.want {
				t.Fatalf("state_directory %v, want %v", got["state_directory"], test.want)
			}
			if len(nodes) != 1 || nodes[0].tag != "ts" || filepath.Dir(nodes[0].stateDir) != root || filepath.Base(nodes[0].stateDir) != nodes[0].name {
				t.Fatalf("nodes %+v", nodes)
			}
			wantDrop := filepath.Join(nodes[0].stateDir, "taildrop")
			if got["taildrop_directory"] != wantDrop || nodes[0].taildropDir != wantDrop {
				t.Fatalf("taildrop %v / %v, want %v", got["taildrop_directory"], nodes[0].taildropDir, wantDrop)
			}
		})
	}
}

func TestTailscalePathTaildropDirectory(t *testing.T) {
	stateDir, root := tailscaleTestDirs(t)
	node := filepath.Join(root, "mine")
	for _, test := range []struct {
		name  string
		value any
		want  string
	}{
		{"absent", nil, filepath.Join(node, "taildrop")},
		{"inside the node", filepath.Join(node, "files"), filepath.Join(node, "files")},
		{"the node itself", node, filepath.Join(node, "taildrop")},
		{"outside the node", filepath.Join(root, "other"), filepath.Join(node, "taildrop")},
		{"the default", "Taildrop", filepath.Join(node, "taildrop")},
	} {
		t.Run(test.name, func(t *testing.T) {
			endpoint := map[string]any{"type": "tailscale", "tag": "ts", "state_directory": node}
			if test.value != nil {
				endpoint["taildrop_directory"] = test.value
			}
			core, _, err := tailscaleCoreConfig(tailscaleConfigJSON(t, endpoint), stateDir, stateDir)
			if err != nil {
				t.Fatal(err)
			}
			got := coreEndpoint(t, core, "ts")
			if got["taildrop_directory"] != test.want || got["state_directory"] != node {
				t.Fatalf("%v", got)
			}
		})
	}
}

// TestTailscalePathUnchangedBytes: a config with nothing to set reaches the
// core byte for byte.
func TestTailscalePathUnchangedBytes(t *testing.T) {
	stateDir, root := tailscaleTestDirs(t)
	node, _ := json.Marshal(filepath.Join(root, "mine"))
	drop, _ := json.Marshal(filepath.Join(root, "mine", "drop"))
	for _, content := range []string{
		`{"v": 1}`,
		`{"endpoints": [{"type": "wireguard", "tag": "wg", "state_directory": ""}], "outbounds": []}`,
		"{\n  // placed by hand\n  \"endpoints\": [{\"type\": \"tailscale\", \"tag\": \"ts\", \"state_directory\": " + string(node) +
			", \"taildrop_directory\": " + string(drop) + ", \"advertise_routes\": []}]\n}\n",
		"",
		`{"endpoints": [`,
	} {
		core, _, err := tailscaleCoreConfig(content, stateDir, stateDir)
		if content == `{"endpoints": [` {
			if err == nil {
				t.Fatal("a broken config must be an error for the in-use check")
			}
			continue
		}
		if err != nil || core != content {
			t.Fatalf("changed: %v\n%s\n%s", err, content, core)
		}
	}
	// Without a known state directory nothing is set.
	content := tailscaleConfigJSON(t, map[string]any{"type": "tailscale", "tag": "ts"})
	if core, _, err := tailscaleCoreConfig(content, "", ""); err != nil || core != content {
		t.Fatalf("no zone: %v %s", err, core)
	}
}

// TestTailscalePathKeepsTheRest: unknown fields, empty lists and comments of
// the config survive; only the two keys of the endpoint change.
func TestTailscalePathKeepsTheRest(t *testing.T) {
	stateDir, root := tailscaleTestDirs(t)
	content := `{
  # a hash comment with "state_directory": "/etc"
  "log": {"level": "info"},
  "endpoints": [
    {"type": "wireguard", "tag": "wg", "peers": []},
    /* a block comment: {"type": "tailscale", "tag": "ghost"} */
    {
      "type": "tailscale", // the node
      "tag": "ts-home",
      "state_directory": "/somewhere/else",
      "advertise_routes": [],
      "lx_unknown_field": {"nested": [1, 2]}
    }
  ],
  "route": {"rules": []}
}`
	core, nodes, err := tailscaleCoreConfig(content, stateDir, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 || nodes[0].name != "ts-home-867eda84" {
		t.Fatalf("nodes %+v", nodes)
	}
	endpoint := coreEndpoint(t, core, "ts-home")
	if endpoint["state_directory"] != filepath.Join(root, "ts-home-867eda84") {
		t.Fatalf("%v", endpoint)
	}
	routes, isList := endpoint["advertise_routes"].([]any)
	if !isList || len(routes) != 0 || endpoint["lx_unknown_field"] == nil {
		t.Fatalf("lost fields: %v", endpoint)
	}
	for _, kept := range []string{`# a hash comment with "state_directory": "/etc"`, `{"type": "wireguard", "tag": "wg", "peers": []}`,
		`/* a block comment: {"type": "tailscale", "tag": "ghost"} */`, `"route": {"rules": []}`, `// the node`} {
		if !strings.Contains(core, kept) {
			t.Fatalf("lost %q:\n%s", kept, core)
		}
	}
	if strings.Contains(core, "/somewhere/else") {
		t.Fatalf("old path stays:\n%s", core)
	}
}

func TestTailscalePathSharedDirectoryRejected(t *testing.T) {
	stateDir, root := tailscaleTestDirs(t)
	for _, endpoints := range [][]map[string]any{
		{
			{"type": "tailscale", "tag": "a", "state_directory": filepath.Join(root, "same")},
			{"type": "tailscale", "tag": "b", "state_directory": filepath.Join(root, "same")},
		},
		{
			{"type": "tailscale", "tag": "a"},
			{"type": "tailscale", "tag": "b", "state_directory": filepath.Join(root, tailscaleNodeName("a"))},
		},
	} {
		_, _, err := tailscaleCoreConfig(tailscaleConfigJSON(t, endpoints...), stateDir, stateDir)
		var conflict *tailscaleStateConflict
		if !errors.As(err, &conflict) {
			t.Fatalf("expected a conflict, got %v", err)
		}
	}
	// Through apply: a config verdict, the core untouched.
	service := &fakeReloader{}
	control := newTestController(t, service, nil)
	control.infoStateDir = stateDir
	result := control.Apply(context.Background(), tailscaleConfigJSON(t,
		map[string]any{"type": "tailscale", "tag": "a", "state_directory": filepath.Join(root, "same")},
		map[string]any{"type": "tailscale", "tag": "b", "state_directory": filepath.Join(root, "same")}))
	if result.Outcome != applyRejected || len(service.calls) != 0 {
		t.Fatalf("%+v calls %d", result, len(service.calls))
	}
}

// TestTailscalePathStoredIsSent: the daemon stores and hashes the client's
// text; the core, the check, rollback and boot get the text with the paths.
func TestTailscalePathStoredIsSent(t *testing.T) {
	stateDir, root := tailscaleTestDirs(t)
	var checked string
	service := &fakeReloader{failFor: map[string]error{}}
	control := newTestController(t, service, func(ctx context.Context, configPath string) error {
		content, err := os.ReadFile(configPath)
		checked = string(content)
		return err
	})
	control.infoStateDir = stateDir
	first := tailscaleConfigJSON(t, map[string]any{"type": "tailscale", "tag": "ts-home"})
	if result := control.Apply(context.Background(), first); result.Outcome != applyApplied {
		t.Fatal(result.Err)
	}
	coreFirst := service.calls[0]
	if coreFirst == first || coreEndpoint(t, coreFirst, "ts-home")["state_directory"] != filepath.Join(root, "ts-home-867eda84") {
		t.Fatalf("core got %s", coreFirst)
	}
	if checked != coreFirst {
		t.Fatalf("the check saw %s", checked)
	}
	if control.activeSHA != contentSHA(first) || control.activeContent != first {
		t.Fatal("active must be the client's text")
	}
	if lastGood, _, _ := control.store.LoadLastGood(); lastGood != first {
		t.Fatalf("last-good %s", lastGood)
	}

	// A failed apply rolls back to last-good with the paths set.
	second := tailscaleConfigJSON(t, map[string]any{"type": "tailscale", "tag": "ts-two"})
	service.failFor[mustCoreContent(t, control, second)] = errors.New("bind failed")
	result := control.Apply(context.Background(), second)
	if !result.RolledBack || service.calls[len(service.calls)-1] != coreFirst || control.activeContent != first {
		t.Fatalf("%+v %v", result, service.calls)
	}

	// The explicit rollback and start.
	if result, _ := control.Rollback(context.Background()); result.Outcome != applyApplied || service.calls[len(service.calls)-1] != coreFirst {
		t.Fatalf("rollback %+v", result)
	}

	// Boot from last-good.
	boot := &fakeReloader{}
	bootControl := &controller{service: boot, store: control.store, infoStateDir: stateDir}
	bootControl.applyAccess.Lock()
	bootstrap(context.Background(), bootControl, control.store, Options{Run: true})
	bootControl.applyAccess.Unlock()
	if len(boot.calls) != 1 || boot.calls[0] != coreFirst || bootControl.activeContent != first {
		t.Fatalf("boot %v", boot.calls)
	}
}

func mustCoreContent(t *testing.T, control *controller, content string) string {
	t.Helper()
	core, err := control.coreContent(content)
	if err != nil {
		t.Fatal(err)
	}
	return core
}

// TestTailscalePathKeysWithoutCase: the core matches keys as encoding/json
// does, without case and with the last occurrence winning, so the daemon
// reads them the same way.
func TestTailscalePathKeysWithoutCase(t *testing.T) {
	stateDir, root := tailscaleTestDirs(t)
	content := `{"Endpoints": [{"Type": "tailscale", "TAG": "ts", "state_directory": "` + filepath.ToSlash(filepath.Join(root, "first")) +
		`", "State_Directory": "/outside", "Taildrop_Directory": "/outside/drop"}]}`
	core, nodes, err := tailscaleCoreConfig(content, stateDir, stateDir)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, tailscaleNodeName("ts"))
	if len(nodes) != 1 || nodes[0].stateDir != want {
		t.Fatalf("nodes %+v", nodes)
	}
	var config struct {
		Endpoints []map[string]any
	}
	if err = json.Unmarshal([]byte(core), &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Endpoints) != 1 || config.Endpoints[0]["State_Directory"] != want ||
		config.Endpoints[0]["Taildrop_Directory"] != filepath.Join(want, "taildrop") {
		t.Fatalf("core text %s", core)
	}
	// An unterminated block comment is the core's syntax error: the text
	// reaches the core unchanged, and the in-use check refuses it.
	broken := `{/* "endpoints": []`
	if _, _, err = tailscaleCoreConfig(broken, stateDir, stateDir); err == nil {
		t.Fatal("an unterminated comment must be an error")
	}
	control := newTestController(t, &fakeReloader{}, nil)
	control.infoStateDir = stateDir
	if core, err := control.coreContent(broken); err != nil || core != broken {
		t.Fatalf("%q %v", core, err)
	}
}

// coreReadEndpoints parses the core's text with the core's own reader and
// returns its endpoints.
func coreReadEndpoints(t *testing.T, content string) []map[string]any {
	t.Helper()
	var config struct {
		Endpoints []map[string]any `json:"endpoints"`
	}
	if err := sjson.UnmarshalContext(context.Background(), []byte(content), &config); err != nil {
		t.Fatalf("the core's reader refuses: %v\n%s", err, content)
	}
	return config.Endpoints
}

// assertTailscaleInZone: every Tailscale endpoint of the core's text keeps
// its state exactly one segment under the root and Taildrop strictly inside,
// with the paths resolved as the core resolves them against workDir.
func assertTailscaleInZone(t *testing.T, content string, root string, workDir string) {
	t.Helper()
	for _, endpoint := range coreReadEndpoints(t, content) {
		if endpoint["type"] != "tailscale" {
			continue
		}
		state, _ := endpoint["state_directory"].(string)
		drop, _ := endpoint["taildrop_directory"].(string)
		state, drop = expandConfigPath(state, workDir), expandConfigPath(drop, workDir)
		if !filepath.IsAbs(state) || !sameDirectory(filepath.Dir(state), root) || !validStateSegment(filepath.Base(state)) {
			t.Fatalf("state_directory %q is not one segment under %s:\n%s", state, root, content)
		}
		if !filepath.IsAbs(drop) || !pathWithin(drop, state) || sameDirectory(drop, state) {
			t.Fatalf("taildrop_directory %q is not inside %s:\n%s", drop, state, content)
		}
	}
}

// TestTailscalePathTrailingCommas: the core accepts trailing commas, so the
// daemon must set the paths in such a config too, not pass it through.
func TestTailscalePathTrailingCommas(t *testing.T) {
	stateDir, root := tailscaleTestDirs(t)
	want := filepath.Join(root, tailscaleNodeName("a"))
	outside, _ := json.Marshal(filepath.Join(stateDir, "outside"))
	for _, content := range []string{
		`{"endpoints":[{"type":"tailscale","tag":"a",}]}`,
		`{"endpoints":[{"type":"tailscale","tag":"a"},]}`,
		`{"endpoints":[{"type":"tailscale","tag":"a"}],}`,
		`{"endpoints":[{"type":"tailscale","tag":"a",},],}`,
		`{"endpoints":[{"type":"tailscale","tag":"a","state_directory":` + string(outside) + `,},],"route":{"rules":[],},}`,
		`{ "endpoints" : [ {"type":"wireguard","tag":"wg","peers":[{},],} , { "type" : "tailscale" , "tag" : "a" , } , ] , }`,
		"{\"endpoints\":[{/* first */\"type\":\"tailscale\",\"tag\":\"a\",}],}",
		"{\"endpoints\":[{ // first\n\"type\":\"tailscale\",\"tag\":\"a\"}]}",
	} {
		core, nodes, err := tailscaleCoreConfig(content, stateDir, stateDir)
		if err != nil {
			t.Fatalf("%v\n%s", err, content)
		}
		if len(nodes) != 1 || nodes[0].stateDir != want || core == content {
			t.Fatalf("not substituted: %+v\n%s", nodes, core)
		}
		var found bool
		for _, endpoint := range coreReadEndpoints(t, core) {
			if endpoint["tag"] != "a" {
				continue
			}
			found = true
			if endpoint["state_directory"] != want || endpoint["taildrop_directory"] != filepath.Join(want, "taildrop") {
				t.Fatalf("%v\n%s", endpoint, core)
			}
		}
		if !found {
			t.Fatalf("node lost:\n%s", core)
		}
		assertTailscaleInZone(t, core, root, stateDir)
	}
}

// TestTailscalePathCoreTextInZone: whatever the client wrote, the text the
// core gets parses with the core's reader and keeps every node in the zone.
func TestTailscalePathCoreTextInZone(t *testing.T) {
	stateDir, root := tailscaleTestDirs(t)
	t.Setenv("LXD_TS_TEST_DIR", stateDir)
	values := []any{nil, "", json.RawMessage("null"), root, filepath.Join(root, "a", "b"), filepath.Join(stateDir, "elsewhere"),
		filepath.Join(root, "mine"), "tailscale/mine", "$LXD_TS_TEST_DIR/tailscale/mine", "/", "..", "tailscale/..", "tailscale"}
	drops := []any{nil, "", "Taildrop", filepath.Join(root, "mine", "files"), filepath.Join(root, "mine"), root, "/tmp"}
	for _, workDir := range []string{stateDir, filepath.Join(stateDir, "other")} {
		for index, value := range values {
			for _, drop := range drops {
				endpoint := map[string]any{"type": "tailscale", "tag": "n" + strconv.Itoa(index), "advertise_routes": []any{}}
				if value != nil {
					endpoint["state_directory"] = value
				}
				if drop != nil {
					endpoint["taildrop_directory"] = drop
				}
				content := tailscaleConfigJSON(t, endpoint, map[string]any{"type": "wireguard", "tag": "wg"})
				core, _, err := tailscaleCoreConfig(content, stateDir, workDir)
				if err != nil {
					t.Fatalf("%v\n%s", err, content)
				}
				assertTailscaleInZone(t, core, root, workDir)
			}
		}
	}
}
