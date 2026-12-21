package option

// lx: SPEC 197 — the path probe of the masque-client endpoints:
// lx.masque.path_probe is the list shared by all of them, path_probe in an
// endpoint replaces it or turns the probe off.

import (
	"net/netip"

	"github.com/sagernet/sing-box/schema"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"
)

// MASQUEPathProbeTargetsMaxLX is the limit of one list of targets.
const MASQUEPathProbeTargetsMaxLX = 8

// LXMASQUEPathProbeOptions is lx.masque.path_probe.
type LXMASQUEPathProbeOptions struct {
	// Enabled turns the probe off for the endpoints that use this list; absent
	// means true.
	Enabled *bool `json:"enabled,omitempty"`
	// Targets are the addresses to ping, in the order of preference. Without
	// them there is no probe.
	Targets badoption.Listable[netip.Addr] `json:"targets,omitempty"`
}

// MASQUEPathProbeOptions is path_probe of a masque-client endpoint: false, or
// an object with the endpoint's own targets. An object without targets is an
// own list that is empty, so there is nothing to ping: the same as false.
type MASQUEPathProbeOptions struct {
	Disabled bool
	Targets  badoption.Listable[netip.Addr]
}

type masquePathProbeObject struct {
	Targets badoption.Listable[netip.Addr] `json:"targets,omitempty"`
}

func (o *MASQUEPathProbeOptions) UnmarshalJSON(content []byte) error {
	value, isBool, isObject := lxBoolOrObject(content)
	if isBool && !value {
		*o = MASQUEPathProbeOptions{Disabled: true}
		return nil
	}
	if !isObject {
		return E.New("path_probe must be false or an object with targets")
	}
	var object masquePathProbeObject
	err := json.UnmarshalDisallowUnknownFields(content, &object)
	if err != nil {
		return err
	}
	targets, err := checkMASQUEPathProbeTargets("path_probe.targets", object.Targets)
	if err != nil {
		return err
	}
	*o = MASQUEPathProbeOptions{Disabled: len(targets) == 0, Targets: targets}
	return nil
}

// restoreMASQUEPathProbe reads path_probe from the raw JSON of an endpoint
// when its options came out without one. They reach their decoder through
// badjson, whose re-marshal drops an empty list and an empty object: the own
// empty list of the endpoint would silently turn into the shared one.
func restoreMASQUEPathProbe(content []byte, options any) error {
	clientOptions, isClient := options.(*MASQUEClientEndpointOptions)
	if !isClient || clientOptions.PathProbe != nil {
		return nil
	}
	var raw struct {
		PathProbe *MASQUEPathProbeOptions `json:"path_probe"`
	}
	err := json.Unmarshal(content, &raw)
	if err != nil {
		return err
	}
	clientOptions.PathProbe = raw.PathProbe
	return nil
}

func (o MASQUEPathProbeOptions) MarshalJSON() ([]byte, error) {
	if o.Disabled || len(o.Targets) == 0 {
		return json.Marshal(false)
	}
	return json.Marshal(masquePathProbeObject{Targets: o.Targets})
}

func (o MASQUEPathProbeOptions) DescribeSchema(builder schema.Builder) (*schema.Node, error) {
	return builder.Define("MASQUEPathProbeOptions", func() (*schema.Node, error) {
		object := schema.StrictObject()
		object.Properties.Put("targets", schema.ListableOf(schema.IPAddressNode()))
		return schema.AnyOf(&schema.Node{Type: "boolean", Enum: []any{false}}, object), nil
	})
}

// checkMASQUEPathProbeTargets checks one list and returns it with the
// IPv4-mapped addresses unmapped; the caller's list is not written.
func checkMASQUEPathProbeTargets(key string, targets []netip.Addr) ([]netip.Addr, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	if len(targets) > MASQUEPathProbeTargetsMaxLX {
		return nil, E.New(key, " must have at most ", MASQUEPathProbeTargetsMaxLX, " addresses, got ", len(targets))
	}
	checked := make([]netip.Addr, 0, len(targets))
	for index, target := range targets {
		if !target.IsValid() || target.Zone() != "" {
			return nil, E.New(key, "[", index, "] must be an IP address")
		}
		checked = append(checked, target.Unmap())
	}
	return checked, nil
}

// resolveMASQUEPathProbe gives the shared list: nil when the probe is off.
func resolveMASQUEPathProbe(options *LXMASQUEPathProbeOptions) ([]netip.Addr, error) {
	if options == nil {
		return nil, nil
	}
	targets, err := checkMASQUEPathProbeTargets("lx.masque.path_probe.targets", options.Targets)
	if err != nil {
		return nil, err
	}
	if options.Enabled != nil && !*options.Enabled {
		return nil, nil
	}
	return targets, nil
}

// canonicalLXMASQUE returns the block without a path_probe that has no
// targets, or nil when nothing is left. It never writes through the caller's
// pointer.
func canonicalLXMASQUE(masque *LXMASQUEOptions) *LXMASQUEOptions {
	if masque == nil {
		return nil
	}
	canonical := *masque
	if canonical.PathProbe != nil && len(canonical.PathProbe.Targets) == 0 {
		canonical.PathProbe = nil
	}
	if canonical == (LXMASQUEOptions{}) {
		return nil
	}
	return &canonical
}

// ResolvePathProbeTargetsLX gives the addresses the endpoint has to ping, nil
// when it has no probe (SPEC 197, W1 and W2). shared is the resolved list of
// lx.masque.path_probe, version the one the endpoint starts with.
func (o *MASQUEClientEndpointOptions) ResolvePathProbeTargetsLX(shared []netip.Addr, version int) ([]netip.Addr, error) {
	if version != 3 || o.DisableVersionFallback {
		return nil, nil
	}
	if o.PathProbe == nil {
		return shared, nil
	}
	if o.PathProbe.Disabled {
		return nil, nil
	}
	return checkMASQUEPathProbeTargets("path_probe.targets", o.PathProbe.Targets)
}
