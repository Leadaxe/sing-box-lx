package option

import (
	"net/netip"

	"github.com/sagernet/sing-box/schema"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
)

// MASQUEHandshakeOptions is the block `handshake` of masque-client (lx: SPEC 204
// C10). Without Detour the other keys mean nothing.
type MASQUEHandshakeOptions struct {
	// Detour is the tag of the node the tunnel's connection is opened through
	// before it moves to the direct line.
	Detour string `json:"detour,omitempty" reference:"outbound"`
	// Warmup is the handshake on the direct line before that move (O17): by
	// turns, always or never.
	Warmup *HandshakeDetourWarmup `json:"warmup,omitempty"`
	// Mode is the way through that node (O19): its UDP, a temporary tunnel over
	// HTTP/2, or the second when the first fails.
	Mode HandshakeDetourMode `json:"mode,omitempty"`
}

// HandshakeDetourMode is `handshake.mode` (C9), empty when it is not set.
type HandshakeDetourMode string

const (
	HandshakeDetourModeAuto HandshakeDetourMode = "auto"
	HandshakeDetourModeH3   HandshakeDetourMode = "h3"
	HandshakeDetourModeH2   HandshakeDetourMode = "h2"
)

// Value reads an absent key as auto.
func (m HandshakeDetourMode) Value() HandshakeDetourMode {
	if m == "" {
		return HandshakeDetourModeAuto
	}
	return m
}

func (m *HandshakeDetourMode) UnmarshalJSON(content []byte) error {
	var value any
	err := json.Unmarshal(content, &value)
	if err != nil {
		return err
	}
	text, _ := value.(string)
	switch mode := HandshakeDetourMode(text); mode {
	case HandshakeDetourModeAuto, HandshakeDetourModeH3, HandshakeDetourModeH2:
		*m = mode
		return nil
	}
	return E.New(`handshake.mode: "auto", "h3" or "h2"`)
}

func (HandshakeDetourMode) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return schema.StringEnum(string(HandshakeDetourModeAuto), string(HandshakeDetourModeH3), string(HandshakeDetourModeH2)), nil
}

// HandshakeDetour is the tag of `handshake.detour`, empty without it.
func (o *MASQUEClientLXOptions) HandshakeDetour() string {
	if o.Handshake == nil {
		return ""
	}
	return o.Handshake.Detour
}

// takeOldHandshakeKeys moves the keys of before the block into it, so that
// nothing else sees them and they are not printed. OldHandshakeKeys keeps their
// names for the warning at load.
func (o *MASQUEClientLXOptions) takeOldHandshakeKeys() error {
	if o.OldHandshakeDetour == nil && o.OldHandshakeDetourWarmup == nil {
		return nil
	}
	if o.Handshake != nil {
		return E.New("handshake_detour and handshake_detour_warmup conflict with handshake: move them into the block as handshake.detour and handshake.warmup")
	}
	o.Handshake = &MASQUEHandshakeOptions{Warmup: o.OldHandshakeDetourWarmup}
	if o.OldHandshakeDetour != nil {
		o.Handshake.Detour = *o.OldHandshakeDetour
		o.OldHandshakeKeys = append(o.OldHandshakeKeys, RenamedKeyLx{"handshake_detour", "handshake.detour"})
	}
	if o.OldHandshakeDetourWarmup != nil {
		o.OldHandshakeKeys = append(o.OldHandshakeKeys, RenamedKeyLx{"handshake_detour_warmup", "handshake.warmup"})
	}
	o.OldHandshakeDetour, o.OldHandshakeDetourWarmup = nil, nil
	return nil
}

// RenamedKeyLx is a key a config has under its old name.
type RenamedKeyLx struct{ Old, New string }

// checkHandshakeDetour is what `handshake.detour` asks of its own node (lx:
// SPEC 204 ALGORITHM C2). What it asks of the rest of the config is checked in
// the pre-pass of the box.
func (o *MASQUEClientEndpointOptions) checkHandshakeDetour() error {
	if o.HandshakeDetour() == "" {
		return nil
	}
	if o.Detour.Tag != "" {
		return E.New("handshake.detour conflicts with detour: the traffic of the node goes directly")
	}
	if o.Version == 1 || o.Version == 2 {
		return E.New("handshake.detour requires HTTP/3: remove version ", o.Version)
	}
	// Without any address the profile has an error of its own.
	if server := M.ParseAddr(o.Server); server.Is6() && !server.Is4In6() && len(o.Address) > 0 &&
		!common.Any(o.Address, func(prefix netip.Prefix) bool { return prefix.Addr().Is6() }) {
		return E.New("handshake.detour with an IPv6 server requires an IPv6 address in address: ", o.Server)
	}
	return nil
}
