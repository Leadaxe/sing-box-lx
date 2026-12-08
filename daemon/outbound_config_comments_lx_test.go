//go:build with_lx_command

package daemon_test

import (
	"context"
	stdjson "encoding/json"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
)

// lx: SPEC 165 Н3 — the running-config snapshot keeps the comments of the
// config it was encoded from (a launcher writes /** @ParserSTART */ markers),
// so GetOutboundConfig decodes it as the core reads a config.
func TestOutboundConfigSnapshotWithComments_LX(t *testing.T) {
	const content = `{
  // written by the launcher
  "outbounds": [
    /** ＠ParserSTART */
    {"type": "direct", "tag": "d"}, /* direct */
    # hash comment
    {"type": "socks", "tag": "n", "server": "127.0.0.1", "server_port": 1080, "detour": "d"} // node
    /** ＠ParserEND */
  ]
}`
	ctx := include.Context(context.Background())
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	running := daemon.CaptureRunningConfigForTest(options)
	if !strings.Contains(running, "ParserSTART") {
		t.Skip("the snapshot no longer keeps comments; the case is moot")
	}
	noChanges := func(string) []option.LXConfigChange { return nil }
	result, err := daemon.OutboundConfigJSONForTest(running, running, noChanges, "n")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := stdjson.Unmarshal([]byte(result), &document); err != nil {
		t.Fatalf("result is not plain JSON: %v\n%s", err, result)
	}
	for _, side := range []string{"original", "effective"} {
		node, ok := document[side].(map[string]any)
		if !ok || node["tag"] != "n" || node["detour"] != "d" {
			t.Fatalf("%s: %s", side, result)
		}
	}
	if strings.Contains(result, "Parser") || strings.Contains(result, "node") {
		t.Fatalf("a comment leaked into the node: %s", result)
	}
}

// A snapshot that does not decode costs only original: effective and changes
// are still returned.
func TestOutboundConfigBrokenSnapshotKeepsEffective_LX(t *testing.T) {
	effective := `{"outbounds": [{"type": "direct", "tag": "n"}]}`
	noChanges := func(string) []option.LXConfigChange { return nil }
	result, err := daemon.OutboundConfigJSONForTest(`{"outbounds": [`, effective, noChanges, "n")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := stdjson.Unmarshal([]byte(result), &document); err != nil {
		t.Fatal(err)
	}
	if _, has := document["original"]; has {
		t.Fatalf("original from a broken snapshot: %s", result)
	}
	if document["effective"].(map[string]any)["tag"] != "n" || document["changes"] == nil {
		t.Fatalf("effective and changes must stay: %s", result)
	}
}
