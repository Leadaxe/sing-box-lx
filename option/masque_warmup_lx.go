package option

import (
	"github.com/sagernet/sing-box/schema"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
)

// HandshakeDetourWarmup is when the handshake on the direct line is made before
// the connection of handshake_detour moves there (lx: SPEC 204 C8).
type HandshakeDetourWarmup uint8

const (
	HandshakeDetourWarmupAuto   HandshakeDetourWarmup = iota // by turns; the default
	HandshakeDetourWarmupAlways                              // true
	HandshakeDetourWarmupNever                               // false
)

const handshakeDetourWarmupAuto = "auto"

// Mode reads an absent key as auto.
func (w *HandshakeDetourWarmup) Mode() HandshakeDetourWarmup {
	if w == nil {
		return HandshakeDetourWarmupAuto
	}
	return *w
}

func (w HandshakeDetourWarmup) MarshalJSON() ([]byte, error) {
	if w == HandshakeDetourWarmupAuto {
		return json.Marshal(handshakeDetourWarmupAuto)
	}
	return json.Marshal(w == HandshakeDetourWarmupAlways)
}

func (w *HandshakeDetourWarmup) UnmarshalJSON(content []byte) error {
	var value any
	err := json.Unmarshal(content, &value)
	if err != nil {
		return err
	}
	switch value {
	case handshakeDetourWarmupAuto:
		*w = HandshakeDetourWarmupAuto
	case true:
		*w = HandshakeDetourWarmupAlways
	case false:
		*w = HandshakeDetourWarmupNever
	default:
		return E.New(`handshake_detour_warmup: "auto", true or false`)
	}
	return nil
}

func (HandshakeDetourWarmup) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return schema.AnyOf(schema.BooleanNode(), schema.StringEnum(handshakeDetourWarmupAuto)), nil
}
