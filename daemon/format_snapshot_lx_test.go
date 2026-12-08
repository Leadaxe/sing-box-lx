//go:build with_lx_command

package daemon_test

import (
	"context"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/experimental/libbox"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
)

// lx: SPEC 037 — a client compares libbox.FormatConfig of its config with the
// GetRunningConfig snapshot as strings to tell "config changed". Defaults and
// empty blocks in the root `lx` block must not make the two differ.
func TestFormatConfigMatchesRunningConfig_LX(t *testing.T) {
	// On the 1.15 line send_by_mtu defaults to false (upstream's read path),
	// so false is the value that canonicalization drops.
	const content = `{
  "lx": {
    "wg": {
      "idle": {},
      "buffers": {"read_datagram_count": 128, "send_by_mtu": false}
    },
    "masque": {},
    "trusttunnel": {},
    "sniff_guard": {
      "nodes": {"sni_mismatch": true},
      "tls": {"method": "fragment"}
    }
  },
  "outbounds": [{"type": "direct", "tag": "direct-out"}]
}`
	ctx := include.Context(context.Background())
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	snapshot := daemon.CaptureRunningConfigForTest(options)
	if snapshot == "" {
		t.Fatal("empty snapshot")
	}
	formatted, err := libbox.FormatConfig(content)
	if err != nil {
		t.Fatal(err)
	}
	if formatted.Value != snapshot {
		t.Fatalf("FormatConfig differs from the running-config snapshot\nformat:\n%s\nsnapshot:\n%s", formatted.Value, snapshot)
	}
	for _, dropped := range []string{"sni_mismatch", "read_datagram_count", "send_by_mtu", "masque", "trusttunnel"} {
		if strings.Contains(formatted.Value, dropped) {
			t.Fatalf("%s survived canonicalization:\n%s", dropped, formatted.Value)
		}
	}
}

// lx: SPEC 037 — an lx block the core would refuse to start is a format error,
// not a text that can never match a snapshot.
func TestFormatConfigInvalidLXBlock_LX(t *testing.T) {
	_, err := libbox.FormatConfig(`{"lx": {"wg": {"buffers": {"read_datagram_count": 0}}}}`)
	if err == nil {
		t.Fatal("expected an error for an invalid lx block")
	}
}
