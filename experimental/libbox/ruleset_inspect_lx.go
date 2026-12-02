package libbox

import (
	"github.com/sagernet/sing-box/common/srs"
)

// lx: SPEC 174 — a summary of a rule-set file (.srs or source JSON) for a
// viewer: counters, the rules with every list cut to listLimit, and the
// flat/compound verdict. The JSON comes back in a StringBox, like
// FormatConfig: a bare string return kills the process on android/arm64.
func InspectRuleSet(path string, listLimit int32) (*StringBox, error) {
	content, err := srs.InspectFile(path, int(listLimit))
	if err != nil {
		return nil, err
	}
	return wrapString(string(content)), nil
}
