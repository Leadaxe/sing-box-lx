package option

import (
	"strings"

	E "github.com/sagernet/sing/common/exceptions"
)

// lx: keys upstream renamed on the 1.15 line without a deprecation period. The
// load still fails on them; the error says what to write instead of leaving
// the user with "unknown field".
var renamedEndpointKeysLx = map[string]string{
	"capsule_include_context_id": "renamed in 1.15: write `disable_capsule_context_id: true` instead of `false`, and remove the key instead of `true`",
}

func explainRenamedKeyLx(err error) error {
	message := err.Error()
	if !strings.Contains(message, "unknown field") {
		return err
	}
	for key, hint := range renamedEndpointKeysLx {
		if strings.Contains(message, `"`+key+`"`) {
			return E.Extend(err, hint)
		}
	}
	return err
}
