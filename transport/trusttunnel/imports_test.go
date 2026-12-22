package trusttunnel

import (
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

// The package is meant to be lifted out of sing-box as is, so no file of it,
// whatever its build tags, may import sing-box.
func TestNoSingBoxImports(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), entry.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if path == "github.com/sagernet/sing-box" || strings.HasPrefix(path, "github.com/sagernet/sing-box/") {
				t.Errorf("%s imports %s", entry.Name(), path)
			}
		}
	}
}
