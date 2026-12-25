//go:build with_tailscale && with_awg && with_tailscale_awg

package tailscale

import (
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/wireguard"
)

func compileTransportLx(options option.TailscaleAWGOptions, mtu int, logger log.ContextLogger) (transportConfigLx, error) {
	profile, err := wireguard.CompileTailscaleAWGProfile(options, mtu, logger)
	if err != nil {
		return transportConfigLx{}, err
	}
	return transportConfigLx{framing: profile.Framing, mode: profile.Mode, id: profile.ID, fingerprint: profile.Fingerprint}, nil
}
