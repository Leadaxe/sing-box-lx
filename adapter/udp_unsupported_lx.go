package adapter

import E "github.com/sagernet/sing/common/exceptions"

// ErrUDPUnsupportedLx is the cause of a UDP open refused because the selected
// member of a group does not take UDP by its type (SPEC 168, U2). The member is
// not broken and the refusal is expected: the group logs it at INFO and the
// router does not repeat it as an error.
var ErrUDPUnsupportedLx = E.New("UDP is not supported")
