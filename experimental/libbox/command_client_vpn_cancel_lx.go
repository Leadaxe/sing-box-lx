package libbox

import (
	"context"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/daemon/vpnclient"
	E "github.com/sagernet/sing/common/exceptions"
)

// CancelVPNAuthChallenge cancels a pending authentication challenge of an
// OpenConnect or OpenVPN endpoint. OpenConnect starts the authentication anew,
// so the gateway sends a new code; OpenVPN stops with an error. lx: upstream
// dropped the method on 2026-12-28 and kept the call of the service.
func (c *CommandClient) CancelVPNAuthChallenge(target VPNAuthTarget) error {
	err := c.callVPN(func(ctx context.Context, client vpnclient.Client) error {
		return vpnclient.Cancel(ctx, client, target.EndpointType, &daemon.VPNAuthTarget{
			EndpointTag: target.EndpointTag,
			ChallengeID: target.ChallengeID,
		})
	})
	if err != nil {
		return E.Cause(err, "cancel vpn authentication challenge")
	}
	return nil
}
