package libbox

import (
	"github.com/sagernet/sing-box/common/srs"
)

// lx: SPEC 174 — a summary of a rule-set file (.srs or source JSON) for a
// viewer: counters, the rules with every list cut to listLimit, and the
// flat/compound verdict, as a JSON string like FormatConfig.
func InspectRuleSet(path string, listLimit int32) (string, error) {
	content, err := srs.InspectFile(path, int(listLimit))
	if err != nil {
		return "", err
	}
	return string(content), nil
}
