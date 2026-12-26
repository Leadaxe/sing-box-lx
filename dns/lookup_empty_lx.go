package dns

import E "github.com/sagernet/sing/common/exceptions"

// ErrEmptyResultLx is what Lookup returns for an answer without addresses (lx:
// SPEC 204 C4): the name exists and has none of the family asked for.
var ErrEmptyResultLx = E.New("empty result")
