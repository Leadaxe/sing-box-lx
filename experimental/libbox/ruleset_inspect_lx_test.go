package libbox

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/common/srs"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
)

// lx: SPEC 174 — the export reads the file and hands the JSON over in a
// StringBox; a missing file is an error.
func TestInspectRuleSet_LX(t *testing.T) {
	var buffer bytes.Buffer
	err := srs.Write(&buffer, option.PlainRuleSet{Rules: []option.HeadlessRule{{
		Type:           C.RuleTypeDefault,
		DefaultOptions: option.DefaultHeadlessRule{DomainSuffix: []string{"example.com", "example.org", "example.net"}},
	}}}, C.RuleSetVersionCurrent)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "set.bin")
	if err = os.WriteFile(path, buffer.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := InspectRuleSet(path, 2)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"format":"binary"`, `"limit":2`, `"domain_suffix":3`, `"domain_suffix_total":3`, `"verdict":"flat"`} {
		if !strings.Contains(result.Value, want) {
			t.Fatalf("no %s in %s", want, result.Value)
		}
	}
	if _, err = InspectRuleSet(filepath.Join(t.TempDir(), "missing.srs"), 0); err == nil {
		t.Fatal("no error on a missing file")
	}
}
