package v2ray

// lx: client transport registry.
//
// Upstream selects the client transport with a hardcoded switch in
// NewClientTransport (transport.go). Downstream transports (xhttp) register
// themselves here via init() behind a build tag, and a marked block in front of
// that switch looks them up; the upstream types stay in the switch. See
// SPECS/TASKS/002.

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// ClientTransportConstructor builds a client transport from the full
// V2RayTransportOptions (each transport reads its own sub-options field).
type ClientTransportConstructor func(ctx context.Context, dialer N.Dialer, serverAddr M.Socksaddr, options option.V2RayTransportOptions, tlsConfig tls.Config) (adapter.V2RayClientTransport, error)

var clientTransportRegistry = make(map[string]ClientTransportConstructor)

// RegisterClient registers a client transport constructor for the given type.
// Downstream types (xhttp) register from their own package under a build tag.
func RegisterClient(transportType string, constructor ClientTransportConstructor) {
	clientTransportRegistry[transportType] = constructor
}

// lookupClientTransport returns the constructor for a transport type, if any.
func lookupClientTransport(transportType string) (ClientTransportConstructor, bool) {
	constructor, loaded := clientTransportRegistry[transportType]
	return constructor, loaded
}
