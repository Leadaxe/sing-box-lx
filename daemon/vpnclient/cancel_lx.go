package vpnclient

import (
	"context"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Cancel cancels a pending VPN authentication challenge. lx: upstream dropped
// it from Client on 2026-12-28 and kept the calls of the service, which L×Box
// needs: OpenConnect starts the authentication anew after it, and the gateway
// sends a new code.
func Cancel(ctx context.Context, client Client, endpointType string, target *daemon.VPNAuthTarget) error {
	var err error
	switch typed := client.(type) {
	case *unifiedClient:
		_, err = typed.client.CancelVPNAuthChallenge(ctx, target)
		return err
	case *legacyClient:
		switch endpointType {
		case C.TypeOpenConnect:
			_, err = typed.client.CancelOpenConnectAuthChallenge(ctx, target)
		case C.TypeOpenVPNClient:
			_, err = typed.client.CancelOpenVPNChallenge(ctx, target)
		default:
			return E.New("unsupported VPN endpoint type: ", endpointType)
		}
		if status.Code(err) == codes.Unknown {
			// API 4 returned the library's error text without a gRPC status code.
			message := status.Convert(err).Message()
			switch message {
			case "no pending openconnect authentication challenge", "no pending openvpn challenge":
				return status.Error(codes.FailedPrecondition, message)
			}
		}
		return err
	default:
		return E.New("the client cannot cancel an authentication challenge")
	}
}
