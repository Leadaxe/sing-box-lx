package wireguard

import (
	"context"
	"net/netip"

	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service/pause"
)

// newBareTestEndpoint is an endpoint without a tunnel.
func newBareTestEndpoint(tag string) *Endpoint {
	w := &Endpoint{
		Adapter: endpoint.NewAdapter(C.TypeWireGuard, tag, []string{N.NetworkTCP}, nil),
		ctx:     context.Background(),
		logger:  log.NewNOPFactory().Logger(),
	}
	w.initTunnelLx(w.ctx, option.WireGuardEndpointOptions{})
	return w
}

// newTunnelTestEndpoint has the config of a real one with one peer that never
// answers; its socket goes through a detour, so nothing listens before traffic.
func newTunnelTestEndpoint(tag string, address string, allowedIPs ...string) *Endpoint {
	w := newBareTestEndpoint(tag)
	w.outboundDialer = N.SystemDialer
	w.privateKey = [32]byte{1}
	peer := peerConfig{address: M.ParseSocksaddr("192.0.2.1:51820")}
	peer.options.PublicKey = [32]byte{9}
	for _, prefix := range allowedIPs {
		peer.options.AllowedIPs = append(peer.options.AllowedIPs, netip.MustParsePrefix(prefix))
	}
	w.peers = []peerConfig{peer}
	w.deviceOptions = device.Options{
		Context: w.ctx,
		Logger:  w.logger,
		MTU:     1408,
		Configuration: device.Configuration{
			MTU:     1408,
			Address: []netip.Prefix{netip.MustParsePrefix(address)},
			Routes:  peer.options.AllowedIPs,
		},
	}
	return w
}

// SetResumeErrHookForTest injects a Resume failure.
func (t tunnelOpsLx) SetResumeErrHookForTest(hook func() error) {
	t.endpoint.resumeErrHook = hook
}

// IPv4FirstForTest reports whether a handshake begins with IPv4 now (SPEC 212).
func (w *Endpoint) IPv4FirstForTest() bool {
	return w.overWireGuardLx()
}

// PauseForTest is the pause manager of the box.
func (w *Endpoint) PauseForTest() pause.Manager {
	return w.pause
}
