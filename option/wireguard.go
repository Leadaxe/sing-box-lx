package option

import (
	"context"
	"net/netip"

	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"
)

type WireGuardEndpointOptions struct {
	System            bool                             `json:"system,omitempty"`
	Name              string                           `json:"name,omitempty"`
	MTU               uint32                           `json:"mtu,omitempty"`
	Address           badoption.Listable[netip.Prefix] `json:"address"`
	PrivateKey        string                           `json:"private_key"`
	ListenPort        uint16                           `json:"listen_port,omitempty"`
	Peers             []WireGuardPeer                  `json:"peers,omitempty"`
	CongestionControl string                           `json:"congestion_control,omitempty" enum:"bbr,cubic,reno"`
	UDPTimeout        badoption.Duration               `json:"udp_timeout,omitempty"`
	UDPMapping        UDPNATBehavior                   `json:"udp_mapping,omitempty"`
	UDPFiltering      UDPNATBehavior                   `json:"udp_filtering,omitempty"`
	UDPNATMax         uint32                           `json:"udp_nat_max,omitempty"`
	Workers           int                              `json:"workers,omitempty"`
	OnDemand          bool                             `json:"on_demand,omitempty"`
	// lx:begin awg
	// AmneziaWG 2.0 obfuscation parameters (jc/jmin/jmax/s1/s2/h1..h4/i1..i5).
	// Embedded (no wrapper key) so AWG fields are promoted to the endpoint root,
	// matching awg-quick/.conf layout — same pattern as DialerOptions below.
	// Effective only with the `with_awg` build tag; otherwise setting any field
	// is an explicit error (see device gating in transport/wireguard).
	AmneziaWGOptions
	// lx:end awg
	// lx: SPEC 211 — the packets of the official WARP client
	Profile string `json:"profile,omitempty" enum:"cloudflare"`
	DialerOptions
}

type WireGuardPeer struct {
	Tag          string                       `json:"tag,omitempty"`
	Address      string                       `json:"address,omitempty"`
	Port         uint16                       `json:"port,omitempty"`
	PublicKey    string                       `json:"public_key,omitempty"`
	PreSharedKey string                       `json:"pre_shared_key,omitempty"`
	AllowedIPs   LegacyListable[netip.Prefix] `json:"allowed_ips,omitempty"`
	// lx: awg — a JSON number (upstream uint16 semantics) or, under AWG 3.x,
	// an inclusive "min-max" seconds range the device re-picks from at every
	// keepalive. The range form needs the `with_awg` build tag.
	PersistentKeepaliveInterval AWGRange `json:"persistent_keepalive_interval,omitempty"`
	Reserved                    []uint8  `json:"reserved,omitempty"`
}

// badjson removes empty arrays, but an explicit allowed_ips must never enable peer selection.
func (o *WireGuardEndpointOptions) checkPeerFields(ctx context.Context, content []byte) error {
	var fields struct {
		Peers []struct {
			Tag        json.RawMessage `json:"tag"`
			AllowedIPs json.RawMessage `json:"allowed_ips"`
		} `json:"peers"`
	}
	err := json.UnmarshalContext(ctx, content, &fields)
	if err != nil {
		return err
	}
	if len(fields.Peers) != len(o.Peers) {
		return E.New("invalid WireGuard peer list")
	}
	for i, peer := range fields.Peers {
		if len(peer.AllowedIPs) > 0 && len(o.Peers[i].AllowedIPs) == 0 {
			return E.New("missing allowed ips for peer ", i)
		}
		if len(peer.Tag) > 0 && o.Peers[i].Tag == "" {
			return E.New("empty tag for peer ", i)
		}
	}
	return nil
}
