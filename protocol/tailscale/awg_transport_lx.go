//go:build with_tailscale

package tailscale

import (
	"cmp"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale"
	E "github.com/sagernet/sing/common/exceptions"
)

type transportConfigLx struct {
	framing     *tailscale.PeerFraming
	mode        string
	id          string
	fingerprint string
}

func (c transportConfigLx) rearHeadroom() int {
	if c.framing == nil {
		return 0
	}
	return c.framing.ContentRoom
}

func prepareTransportLx(o *option.TailscaleEndpointOptions, mtu int, logger log.ContextLogger) (transportConfigLx, error) {
	switch o.UnderlayMode {
	case "", "auto":
	case "derp":
		if o.WireGuardDialer != nil || o.ListenPort != 0 || o.RelayServerPort != nil || len(o.RelayServerStaticEndpoints) != 0 {
			return transportConfigLx{}, E.New("underlay_mode derp conflicts with peer UDP or peer relay options")
		}
	default:
		return transportConfigLx{}, E.New("underlay_mode must be auto or derp")
	}
	if o.AWG == nil {
		return transportConfigLx{}, nil
	}
	if o.RelayServerPort != nil || len(o.RelayServerStaticEndpoints) != 0 {
		return transportConfigLx{}, E.New("awg_peer_relay_unsupported: use direct UDP or DERP")
	}
	if o.SSHServer != nil && o.SSHServer.Enabled {
		return transportConfigLx{}, E.New("awg_ssh_server_unsupported")
	}
	config, err := compileTransportLx(*o.AWG, mtu, logger)
	if err != nil {
		return transportConfigLx{}, err
	}
	// Legacy profiles used the endpoint's detour for all three planes. An
	// explicit peer dialer takes precedence and allows independent selection.
	if o.Detour.Tag != "" && o.WireGuardDialer == nil && o.UnderlayMode != "derp" {
		o.WireGuardDialer = &option.DialerOptions{Detour: o.Detour}
	}
	return config, nil
}

func (t *Endpoint) transportStatusLx(state, errorCode string) *adapter.TailscaleTransportStatus {
	status := &adapter.TailscaleTransportStatus{
		ConfiguredMode:     cmp.Or(t.transportLx.mode, "wireguard"),
		ProfileID:          t.transportLx.id,
		ProfileFingerprint: t.transportLx.fingerprint,
		LastError:          errorCode,
	}
	if state == tailscale.StateRunning && !t.disabled.Load() {
		status.Applied = true
		status.AppliedMode = status.ConfiguredMode
	}
	return status
}
