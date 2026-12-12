package masque

// lx: SPEC 110 — the `profile` key of the masque-client
// endpoint: everything Cloudflare WARP needs on top of RFC 9484, applied to the
// shared HTTP client and the tunnel client before they are built.

import (
	"context"
	"net/http"
	"time"

	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-box/transport/masque"
	E "github.com/sagernet/sing/common/exceptions"
)

const (
	// warpProtocol is the :protocol token WARP expects instead of connect-ip.
	warpProtocol = "cf-connect-ip"
	// warpHTTP3ConnectBudget bounds the wait for the CONNECT response on HTTP/3
	// before falling back to HTTP/2: WARP ignores QUIC from some source
	// addresses after a completed handshake, and the official client's HTTP/2
	// path works from the same address. Measured 2026-08 (SPEC 074): a working
	// path answers well under a second; 3 s leaves room for a slow hop.
	warpHTTP3ConnectBudget = 3 * time.Second
	// warpLegacyDatagramSetting is SETTINGS_H3_DATAGRAM_00, which the official
	// WARP client still advertises.
	warpLegacyDatagramSetting = 0x276
)

// applyLXProfile validates the fork's keys and configures the HTTP client for
// the chosen dialect.
func applyLXProfile(options option.MASQUEClientEndpointOptions, httpOptions transportHTTP.ClientOptions) (transportHTTP.ClientOptions, error) {
	switch options.Profile {
	case "", option.MASQUEProfileStandard:
	case option.MASQUEProfileCloudflare:
		if httpOptions.Version == 1 {
			return httpOptions, E.New("masque profile cloudflare has no HTTP/1.1 tunnel: use version 3 or 2")
		}
		httpOptions.TunnelLX = transportHTTP.TunnelLXOptions{
			PlainConnectHTTP2: true,
			PlainConnectHeaders: http.Header{
				"Cf-Connect-Proto": []string{warpProtocol},
				"Pq-Enabled":       []string{"false"},
			},
			HTTP3ConnectBudget:      warpHTTP3ConnectBudget,
			HTTP3AdditionalSettings: map[uint64]uint64{warpLegacyDatagramSetting: 1},
			NoHTTP1:                 true,
		}
	default:
		return httpOptions, E.New("unknown masque profile: ", options.Profile)
	}
	return httpOptions, nil
}

// applyLXClientProfile fills the tunnel client options the profile implies and
// the config left unset: WARP's protocol token and DATAGRAM capsules without a
// context ID on a stream transport (upstream `protocol` and
// `capsule_include_context_id`, 1.15.0-beta.1), and lx.sniff_guard. The static
// addresses WARP needs are the upstream `address` key as is.
func applyLXClientProfile(ctx context.Context, tag string, options option.MASQUEClientEndpointOptions, clientOptions masque.ClientOptions) masque.ClientOptions {
	if options.Profile == option.MASQUEProfileCloudflare {
		if options.Protocol == "" {
			clientOptions.Protocol = warpProtocol
		}
		if options.CapsuleIncludeContextID == nil {
			clientOptions.OmitCapsuleContextID = true
		}
	}
	if node := lxsniffguard.FromContext(ctx).Node(tag); node != nil { // lx: SPEC 060
		clientOptions.LX.SniffGuardDial = node.Dial
	}
	return clientOptions
}
