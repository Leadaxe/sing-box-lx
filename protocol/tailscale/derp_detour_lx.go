//go:build with_tailscale

package tailscale

import (
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-tailscale"
	N "github.com/sagernet/sing/common/network"
)

// startClientLx starts the client. Tests read the dialers it is given.
var startClientLx = (*tailscale.Client).Start

// lx: DERP goes where the control connection goes, through the dial options of
// the endpoint, as before sing-tailscale. Upstream dials the relays past them
// unless derp_dialer is set: a node put behind a `detour` would show its address
// to every relay, with not a word in the log. derp_dialer, when set, wins.
func (t *Endpoint) defaultDERPDialerLx() N.Dialer {
	return &dialer.LoggingDialer{Dialer: t.controlDialer, Logger: t.logger}
}
