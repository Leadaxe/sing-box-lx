package wireguard

import (
	"context"
	"net"
	"net/netip"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/json"
	N "github.com/sagernet/sing/common/network"
)

var _ adapter.ParameterizedOutbound = (*Endpoint)(nil)

func (w *Endpoint) DeriveOutbound(parameters json.RawMessage) (adapter.Outbound, error) {
	var options struct {
		Peer string `json:"peer"`
	}
	err := json.UnmarshalContextDisallowUnknownFields(w.ctx, parameters, &options)
	if err != nil {
		return nil, err
	}
	if w.legacyRouting {
		return nil, E.New("peer selection is not supported with allowed_ips")
	}
	if options.Peer == "" {
		return nil, E.New("missing peer tag")
	}
	for i, peer := range w.peers {
		if peer.tag != options.Peer {
			continue
		}
		if i == 0 {
			return w, nil
		}
		tag := w.Tag() + "[peer=" + peer.tag + "]"
		return device.NewPeerOutbound(w.ctx, w, tag, peer.stack.prepare), nil
	}
	return nil, E.New("WireGuard peer not found: ", options.Peer)
}

type peerStack struct {
	endpoint *Endpoint
	peer     *wireguard.Peer[struct{}]
	access   sync.Mutex
	device   device.Device
	closed   bool
}

func (s *peerStack) prepare(ctx context.Context) (N.Dialer, error) {
	// lx:begin SPEC 020, 097, 106 — wake through the endpoint's sleep state
	defer s.endpoint.leaveDial(s.endpoint.enterDial())
	if !s.endpoint.resumeOnDial(ctx) {
		return nil, s.endpoint.notReadyError()
	}
	stack, err := s.load()
	if err != nil {
		return nil, err
	}
	return &flowsDialerLx{Dialer: stack, flows: &s.endpoint.flows}, nil
	// lx:end
}

func (s *peerStack) load() (device.Device, error) {
	s.access.Lock()
	defer s.access.Unlock()
	if s.closed {
		return nil, net.ErrClosed
	}
	if s.device != nil {
		return s.device, nil
	}
	w := s.endpoint
	options := w.deviceOptions
	options.System = false
	options.Handler = w.flows.wrapHandler(peerHandler{w}) // lx: SPEC 020 — upstream: peerHandler{w}
	options.MemoryPressure = oomkiller.MemoryPressure(w.ctx)
	options.PacketFrontHeadroom = w.wgDevice.FrontHeadroom()
	options.PacketRearHeadroom = w.wgDevice.RearHeadroom()
	stack, err := device.New(options)
	if err != nil {
		return nil, err
	}
	peer := s.peer // lx: a rebuild gives the stack another peer
	stack.SetPacketWriter(func(packets []*buf.Buffer) error {
		buf.ReleaseMulti(peer.WriteBuffers(packets))
		return nil
	})
	err = stack.Start()
	if err != nil {
		stack.Close()
		return nil, err
	}
	s.device = stack
	return stack, nil
}

func (s *peerStack) writeInbound(packets []*buf.Buffer) error {
	stack, err := s.load()
	if err != nil {
		buf.ReleaseMulti(packets)
		return err
	}
	return stack.WriteInboundBuffers(packets)
}

func (s *peerStack) close() error {
	s.access.Lock()
	defer s.access.Unlock()
	s.closed = true
	if s.device != nil {
		return s.device.Close()
	}
	return nil
}

type peerHandler struct {
	*Endpoint
}

func (h peerHandler) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	return h.judgeFlow(false, network, source, destination, firstPacket)
}
