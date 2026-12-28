package wireguard

import (
	"context"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/iponly"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing-box/transport/device"
	lxwireguard "github.com/sagernet/sing-box/transport/wireguard"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing-wireguard/udp"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"go4.org/netipx"
)

var (
	_ adapter.OutboundWithPreferredRoutes = (*Endpoint)(nil)
	_ adapter.InterfaceUpdateListener     = (*Endpoint)(nil)
	_ adapter.OutboundWithMultiplex       = (*Endpoint)(nil)
	_ adapter.OnDemandEndpoint            = (*Endpoint)(nil)
	_ dialer.PacketDialerWithDestination  = (*Endpoint)(nil)
	_ adapter.IdleSuspendable             = (*Endpoint)(nil) // lx: SPEC 020 idle-suspend
)

func RegisterEndpoint(registry *endpoint.Registry) {
	endpoint.Register[option.WireGuardEndpointOptions](registry, C.TypeWireGuard, NewEndpoint)
}

type Endpoint struct {
	endpoint.Adapter
	ctx            context.Context
	router         adapter.Router
	dnsRouter      adapter.DNSRouter
	logger         logger.ContextLogger
	localAddresses []netip.Prefix
	system         bool
	onDemand       bool
	suspended      atomic.Bool
	network        adapter.NetworkManager
	outboundDialer N.Dialer
	udpDialer      *dialer.DefaultDialer
	watchBind      bool
	privateKey     [32]byte
	listenPort     uint16
	workers        int
	peers          []peerConfig
	legacyRouting  bool
	hasDomainPeer  bool
	deviceOptions  device.Options
	// lx:begin tunnel (SPECS/TASKS/155) — the device, its stack and the link are
	// built, released and rebuilt at run time (SPEC 020, 097): upstream's fields
	// device.Device, *wireguard.Device and *udp.Link stand here as views of the
	// tunnel that exists now (tunnel_lx.go).
	device    tunnelDeviceLx
	wgDevice  wgDeviceLx
	link      tunnelLinkLx
	amneziaWG *lxwireguard.AmneziaWG
	warp      bool // SPEC 211
	lifecycleLx
	// lx:end tunnel
	pause         pause.Manager
	pauseCallback *list.Element[pause.Callback]
	stateAccess   sync.Mutex
	active        bool
	bindAccess    sync.Mutex
	started       atomic.Bool
}

type peerConfig struct {
	tag      string
	stack    *peerStack
	options  wireguard.PeerOptions
	address  M.Socksaddr
	reserved [3]byte
}

func NewEndpoint(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, options option.WireGuardEndpointOptions) (adapter.Endpoint, error) {
	// lx: SPEC 028 — allow OS-level fragmentation of the outer UDP socket by
	// default (parity with direct/hysteria2/tuic). Without this the dialer sets
	// DF (IP_MTU_DISCOVER=IP_PMTUDISC_DO / IP_DONTFRAG), and an outer datagram
	// that exceeds the path MTU — routine when this endpoint is a detour for a
	// nested WG/AWG/MASQUE tunnel, or with AWG s4 transport junk — is silently
	// dropped instead of fragmented. `udp_fragment: false` restores DF.
	options.UDPFragmentDefault = true
	ep := &Endpoint{
		Adapter:        endpoint.NewAdapterWithDialerOptions(C.TypeWireGuard, tag, []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP}, options.DialerOptions),
		ctx:            ctx,
		router:         router,
		dnsRouter:      service.FromContext[adapter.DNSRouter](ctx),
		logger:         logger,
		localAddresses: options.Address,
		system:         options.System,
		onDemand:       options.OnDemand,
		listenPort:     options.ListenPort,
		workers:        options.Workers,
	}
	ep.initTunnelLx(ctx, options) // lx: SPEC 020, 097
	if options.Detour.Tag != "" && options.ListenPort != 0 {
		return nil, E.New("`listen_port` is conflict with `detour`")
	}
	outboundDialer, err := dialer.NewWithOptions(dialer.Options{
		Context: ctx,
		Options: options.DialerOptions,
		RemoteIsDomain: common.Any(options.Peers, func(it option.WireGuardPeer) bool {
			return it.Address != "" && !M.ParseAddr(it.Address).IsValid()
		}),
		ResolverOnDetour: true,
	})
	if err != nil {
		return nil, err
	}
	ep.outboundDialer = outboundDialer
	if options.Detour.Tag == "" {
		ep.udpDialer, err = dialer.NewDefault(ctx, options.DialerOptions)
		if err != nil {
			return nil, err
		}
		ep.watchBind = options.NetNs != "" || ep.udpDialer.BindInterface() != ""
	}
	if options.PrivateKey == "" {
		return nil, E.New("missing private key")
	}
	ep.privateKey, err = wireguard.ParseKey(options.PrivateKey)
	if err != nil {
		return nil, E.Cause(err, "parse private key")
	}
	// lx:begin awg
	// AmneziaWG obfuscation. It is applied only under the `with_awg` build tag;
	// otherwise a non-empty value is an explicit "awg support not built" error.
	ep.amneziaWG, err = lxwireguard.NewAmneziaWG(options.AmneziaWGOptions, logger)
	if err != nil {
		return nil, err
	}
	// lx:end awg
	ep.warp, err = lxwireguard.WARPFormat(options.Profile) // lx: SPEC 211
	if err != nil {
		return nil, err
	}
	ep.legacyRouting = common.Any(options.Peers, func(peer option.WireGuardPeer) bool {
		return peer.AllowedIPs != nil
	})
	if ep.legacyRouting {
		deprecated.Report(ctx, deprecated.OptionWireGuardAllowedIPs)
	}
	peerTags := make(map[string]bool)
	for peerIndex, rawPeer := range options.Peers {
		if rawPeer.Tag != "" {
			if ep.legacyRouting {
				return nil, E.New("peer tag is not supported with allowed_ips")
			}
			if peerTags[rawPeer.Tag] {
				return nil, E.New("duplicate WireGuard peer tag: ", rawPeer.Tag)
			}
			peerTags[rawPeer.Tag] = true
		}
		peer := peerConfig{
			tag: rawPeer.Tag,
			options: wireguard.PeerOptions{
				AllowedIPs: rawPeer.AllowedIPs,
			},
			address: M.ParseSocksaddrHostPort(rawPeer.Address, rawPeer.Port),
		}
		// lx: awg — a number, or a "min-max" range under AWG 3.x
		peer.options.PersistentKeepalive, peer.options.PersistentKeepaliveMax, err = lxwireguard.Keepalive(rawPeer.PersistentKeepaliveInterval)
		if err != nil {
			return nil, E.Cause(err, "persistent_keepalive_interval for peer ", peerIndex)
		}
		peer.options.PublicKey, err = wireguard.ParseKey(rawPeer.PublicKey)
		if err != nil {
			return nil, E.Cause(err, "parse public key for peer ", peerIndex)
		}
		if rawPeer.PreSharedKey != "" {
			peer.options.PreSharedKey, err = wireguard.ParseKey(rawPeer.PreSharedKey)
			if err != nil {
				return nil, E.Cause(err, "parse pre shared key for peer ", peerIndex)
			}
		}
		if ep.legacyRouting {
			if len(rawPeer.AllowedIPs) == 0 {
				return nil, E.New("missing allowed ips for peer ", peerIndex)
			}
		} else if peerIndex == 0 {
			peer.options.AllowedIPs = []netip.Prefix{
				netip.PrefixFrom(netip.IPv4Unspecified(), 0),
				netip.PrefixFrom(netip.IPv6Unspecified(), 0),
			}
		} else {
			peer.stack = &peerStack{endpoint: ep}
		}
		if len(rawPeer.Reserved) > 0 {
			if len(rawPeer.Reserved) != 3 {
				return nil, E.New("invalid reserved value for peer ", peerIndex, ", required 3 bytes, got ", len(rawPeer.Reserved))
			}
			peer.reserved = [3]byte(rawPeer.Reserved)
		}
		if peer.address.IsDomain() {
			ep.hasDomainPeer = true
		}
		ep.peers = append(ep.peers, peer)
	}
	var allowedPrefixBuilder netipx.IPSetBuilder
	for _, peer := range ep.peers {
		for _, prefix := range peer.options.AllowedIPs {
			allowedPrefixBuilder.AddPrefix(prefix)
		}
	}
	allowedIPSet, err := allowedPrefixBuilder.IPSet()
	if err != nil {
		return nil, err
	}
	var udpTimeout time.Duration
	if options.UDPTimeout != 0 {
		udpTimeout = time.Duration(options.UDPTimeout)
	} else {
		udpTimeout = C.UDPTimeout
	}
	mtu := lxwireguard.MTU(options.MTU, options.AmneziaWGOptions, logger) // lx: awg — s4 lowers the default MTU
	if mtu == 0 {
		mtu = 1408
	}
	networkManager := service.FromContext[adapter.NetworkManager](ctx)
	ep.network = networkManager
	ep.deviceOptions = device.Options{
		Context:              ctx,
		Logger:               logger,
		System:               options.System,
		Handler:              ep.flows.wrapHandler(ep), // lx: SPEC 020 — count the flows a peer opens; upstream: ep
		TCPCongestionControl: options.CongestionControl,
		UDPTimeout:           udpTimeout,
		ICMPTimeout:          C.ICMPTimeout,
		UDPMapping:           tun.NATMapping(options.UDPMapping),
		UDPFiltering:         tun.NATFiltering(options.UDPFiltering),
		UDPNATMax:            options.UDPNATMax,
		InterfaceFinder:      networkManager.InterfaceFinder(),
		Name:                 options.Name,
		NamePrefix:           "wg",
		MTU:                  mtu,
		Configuration: device.Configuration{
			MTU:     mtu,
			Address: options.Address,
			Routes:  allowedIPSet.Prefixes(),
		},
	}
	return ep, nil
}

func (w *Endpoint) initialize() error {
	var link *lxwireguard.Link                // lx: awg
	var tunnelDevice device.Device            // lx: this tunnel's own, w.device is another one after a rebuild
	wgOptions := wireguard.Options[struct{}]{ // lx: awg — upstream passes the literal to NewDevice
		Logger:     w.logger,
		PrivateKey: w.privateKey,
		MTU:        int(w.deviceOptions.MTU),
		Workers:    w.workers,
		WriteInbound: func(_ *wireguard.Peer[struct{}], packetBuffers []*buf.Buffer) error {
			return tunnelDevice.WriteInboundBuffers(packetBuffers) // lx: upstream: w.device
		},
		NewOutboundQueue: func(write func(packetBuffers []*buf.Buffer)) io.Closer {
			return tunnelDevice.NewOutboundQueue(write) // lx: upstream: w.device
		},
	}
	lxwireguard.ApplyOptions(&wgOptions, w.amneziaWG, func() *lxwireguard.Link { return link }) // lx: awg
	lxwireguard.ApplyWARPFormat(&wgOptions, w.warp)                                             // lx: SPEC 211
	wgDevice, err := wireguard.NewDevice(wgOptions)
	if err != nil {
		return E.Cause(err, "create WireGuard device")
	}
	deviceOptions := w.deviceOptions
	deviceOptions.MemoryPressure = oomkiller.MemoryPressure(w.ctx)
	deviceOptions.PacketFrontHeadroom = wgDevice.FrontHeadroom()
	deviceOptions.PacketRearHeadroom = wgDevice.RearHeadroom()
	deviceOptions.RouteByDestination = func(destination netip.Addr) *tun.OutboundQueue {
		queue := wgDevice.OutboundQueue(destination)
		if queue == nil {
			return nil
		}
		return queue.(*tun.OutboundQueue)
	}
	tunnelDevice, err = newDeviceLx(deviceOptions) // lx: SPEC 097 — counted in tests; upstream: device.New
	if err != nil {
		wgDevice.Close()
		return E.Cause(err, "create tunnel device")
	}
	tunnelDevice.SetPacketWriter(w.writePacketBuffers)
	link = w.newLink(wgDevice)
	peers := make([]wireguard.PeerOptions, len(w.peers))
	for i, peer := range w.peers {
		peers[i] = peer.options
		peers[i].Endpoint = link.Endpoint(peer.options.PublicKey, peer.address, peer.reserved)
		peers[i].OnSession = link.OnSession(peer.options.PublicKey) // lx: SPEC 114
	}
	err = wgDevice.SetPeers(peers, func(index int, peer *wireguard.Peer[struct{}]) {
		if stack := w.peers[index].stack; stack != nil {
			stack.openLx(peer) // lx: upstream: stack.peer = peer
			peer.SetUnmatchedReceiver(stack.writeInbound)
		}
	})
	if err != nil {
		return E.Errors(err, link.Close(), tunnelDevice.Close())
	}
	w.installTunnelLx(tunnelDevice, wgDevice, link) // lx: published complete; upstream sets w.device, w.wgDevice and w.link above
	return nil
}

func (w *Endpoint) newLink(wgDevice *wireguard.Device[struct{}]) *lxwireguard.Link { // lx: upstream: *udp.Link[struct{}]
	options := udp.Options{
		Logger:        w.logger,
		FrontHeadroom: tun.MaxReturnHeadroom,
		Lookup: func(ctx context.Context, domain string) ([]netip.Addr, error) {
			return w.dnsRouter.Lookup(ctx, domain, w.outboundDialer.(dialer.ResolveDialer).QueryOptions())
		},
	}
	if w.udpDialer == nil {
		return w.newLinkLx(wgDevice, options, w.outboundDialer) // lx: upstream: options.UDPDetour and udp.NewLink
	}
	options.UDPListener = w.udpDialer
	powerManager := service.FromContext[*powerreport.Manager](w.ctx)
	if powerManager != nil {
		recorder := powerManager.Recorder()
		if recorder != nil {
			attribution := &powerreport.Attribution{Endpoint: w.Tag()}
			counter := recorder.TrafficCounter(powerreport.TrafficEndpoint, w.Tag())
			options.OnActivity = func(inbound bool, firstSize int, total int64) {
				if inbound {
					counter.CountIn(total)
					recorder.Touch(powerreport.DirectionInbound, firstSize, attribution)
				} else {
					counter.CountOut(total)
					recorder.Touch(powerreport.DirectionOutbound, firstSize, attribution)
				}
			}
		}
	}
	return w.newLinkLx(wgDevice, options, nil) // lx: upstream: udp.NewLink
}

func (w *Endpoint) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	// lx:begin SPEC 070, 097 — serialised against Close; a lazy endpoint builds
	// nothing here (endpoint_lazy_lx.go)
	release, done, err := w.beginStartLx(stage, scope)
	if done || err != nil {
		return err
	}
	defer release()
	// lx:end SPEC 070, 097
	switch stage {
	case adapter.StartStateInitialize:
		err := w.initialize()
		if err != nil {
			return err
		}
		// lx: upstream registers the close of the device and of the link here;
		// Close, registered by beginStartLx, runs both.
	case adapter.StartStateStart:
		// lx: SPEC 029 — resolve the detour now, not lazily at the first dial. The
		// start order guarantees that the provider has started, so a genuine miss
		// fails here instead of being cached by the dialer for ever.
		if err := dialer.InitializeDetour(w.outboundDialer); err != nil {
			return err
		}
		if w.system && !w.hasDomainPeer {
			return w.start()
		}
	case adapter.StartStatePostStart:
		if !w.system || w.hasDomainPeer {
			err := w.start()
			if err != nil {
				return err
			}
		}
		w.started.Store(true)
		w.stampActivity()  // lx: SPEC 020 — idle since start, not since for ever
		w.budgetRegister() // lx: SPEC 097 — a device built at start counts against lx.wg.idle.build_max
	}
	return nil
}

// watchBindUpdates is the first half of upstream's start. lx: a rebuild (SPEC 020)
// starts the tunnel again and must not register twice, and a lazy endpoint (SPEC
// 097) is not started here at all.
func (w *Endpoint) watchBindUpdates(scope *adapter.Scope) error {
	if w.watchBind {
		ctx := scope.Context()
		finder, monitor, err := w.udpDialer.InterfaceFinder(ctx)
		if err != nil {
			return err
		}
		if name := w.udpDialer.BindInterface(); name != "" {
			bound := func(interfaces []control.Interface) control.Interface {
				return common.Find(interfaces, func(it control.Interface) bool { return it.Name == name })
			}
			var previous common.TypedValue[control.Interface]
			previous.Store(bound(finder.Interfaces()))
			element := finder.RegisterInterfaceUpdateCallback(func(interfaces []control.Interface) {
				current := bound(interfaces)
				if !previous.Swap(current).Equals(current) {
					go w.updateBind(ctx)
				}
			})
			scope.Add(func() error {
				finder.UnregisterInterfaceUpdateCallback(element)
				return nil
			})
		} else {
			element := monitor.RegisterCallback(func(*control.Interface, int) { go w.updateBind(ctx) })
			scope.Add(func() error {
				monitor.UnregisterCallback(element)
				return nil
			})
		}
	}
	return nil
}

func (w *Endpoint) start() error {
	// lx: SPEC 020 — upstream starts an on_demand endpoint suspended; ours starts and
	// setOnDemandKeepLx puts it to sleep
	w.suspended.Store(false)
	err := w.device.Start()
	if err != nil {
		return err
	}
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	w.lossesSeen.Store(w.networkLosses.Load()) // lx: a new tunnel has no session to forget
	w.pause = service.FromContext[pause.Manager](w.ctx)
	if w.pause != nil {
		w.pauseCallback = w.pause.RegisterCallback(w.onPauseUpdated)
	}
	if !w.suspended.Load() && (w.pause == nil || !w.pause.IsNetworkPaused()) {
		err = w.link.Start()
		if err != nil {
			return err
		}
	}
	w.active = true
	return nil
}

func (w *Endpoint) close() error {
	w.stateAccess.Lock()
	w.active = false
	if w.pauseCallback != nil {
		w.pause.UnregisterCallback(w.pauseCallback)
		w.pauseCallback = nil
	}
	w.stateAccess.Unlock()
	err := w.link.Close()
	for _, peer := range w.peers {
		if peer.stack != nil {
			err = E.Errors(err, peer.stack.close())
		}
	}
	return err
}

func (w *Endpoint) MultiplexEnabled() bool {
	return true
}

func (w *Endpoint) InterfaceUpdated(ctx context.Context) {
	if w.watchBind {
		return
	}
	if !w.started.Load() {
		w.sleeperNetworkChangedLx() // lx: SPEC 020
		return
	}
	go w.updateBind(ctx)
}

func (w *Endpoint) OnDemand() bool {
	return w.onDemand
}

func (w *Endpoint) SetKeepIdleConnections(keep bool) {
	w.setOnDemandKeepLx(keep) // lx: SPEC 020 — through the endpoint's sleep state; upstream suspends and starts the link here
}

func (w *Endpoint) startLink() {
	err := w.openLinkLx() // lx: SPEC 020 — upstream: w.link.Start()
	if err != nil {
		w.logger.Error(E.Cause(err, "start WireGuard"))
	}
}

func (w *Endpoint) updateBind(ctx context.Context) {
	w.bindAccess.Lock()
	defer w.bindAccess.Unlock()
	if ctx.Err() != nil {
		return
	}
	if !w.started.Load() {
		w.sleeperNetworkChangedLx() // lx: SPEC 020 — fell asleep since the event
		return
	}
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	if !w.active {
		return
	}
	if w.suspended.Load() { // lx: the same, a moment later
		w.networkLosses.Add(1)
		return
	}
	if !w.watchBind && w.updateFollowsOpenLx() { // lx: SPEC 020 — the socket is as new as this event
		return
	}
	err := w.rebindLx() // lx: upstream: w.link.Rebind()
	if err != nil {
		w.logger.Error(E.Cause(err, "update bind"))
	}
}

func (w *Endpoint) onPauseUpdated(event int) {
	switch event {
	case pause.EventNetworkPause, pause.EventNetworkWake:
		if event == pause.EventNetworkPause {
			w.networkLosses.Add(1) // lx: before the goroutine, which the wake may overtake (openLinkLx)
		}
		go w.updateNetworkPause(event == pause.EventNetworkPause)
	}
}

func (w *Endpoint) updateNetworkPause(paused bool) {
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	if !w.active || paused != w.pause.IsNetworkPaused() {
		return
	}
	if paused {
		w.link.Suspend()
	} else if !w.suspended.Load() {
		w.startLink()
	}
}

func (w *Endpoint) writePacketBuffers(packetBuffers []*buf.Buffer) error {
	if w.suspended.Load() {
		buf.ReleaseMulti(packetBuffers)
		return nil
	}
	unmatched := w.wgDevice.WriteBuffers(packetBuffers)
	if len(unmatched) > 0 {
		w.writeUnmatched(unmatched)
	}
	return nil
}

func (w *Endpoint) writeUnmatched(packetBuffers []*buf.Buffer) {
	headroom := w.device.FrontHeadroom()
	inet4Address, inet6Address := w.device.PortAddresses()
	replies := make([]*buf.Buffer, 0, len(packetBuffers))
	for _, packetBuffer := range packetBuffers {
		packet := packetBuffer.Bytes()
		sourceAddress := inet4Address
		if header.IPVersion(packet) == header.IPv6Version {
			sourceAddress = inet6Address
		}
		reply, built := tun.BuildICMPError(packet, tun.ICMPErrorNoRoute, sourceAddress, 0, headroom)
		if !built {
			continue
		}
		replyBuffer := buf.As(reply)
		replyBuffer.Advance(headroom)
		replies = append(replies, replyBuffer)
	}
	buf.ReleaseMulti(packetBuffers)
	if len(replies) == 0 {
		return
	}
	err := w.device.WriteInboundBuffers(replies)
	if err != nil {
		w.logger.Debug(E.Cause(err, "write ICMP error"))
	}
}

func (w *Endpoint) PreMatchFlow(network string, destination netip.Addr) adapter.PreMatchAction {
	return adapter.PreMatchFlow
}

func (w *Endpoint) PortAddresses() (netip.Addr, netip.Addr) {
	return w.device.PortAddresses()
}

func (w *Endpoint) PortMTU() uint32 {
	return w.device.PortMTU()
}

func (w *Endpoint) UpstreamPort() any {
	return w.device
}

func (w *Endpoint) AttachReturn(returnPath tun.Return) error {
	return w.device.AttachReturn(returnPath)
}

func (w *Endpoint) DetachReturn(returnPath tun.Return) error {
	return w.device.DetachReturn(returnPath)
}

func (w *Endpoint) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	return w.judgeFlow(w.system, network, source, destination, firstPacket)
}

func (w *Endpoint) judgeFlow(system bool, network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	for _, localPrefix := range w.localAddresses {
		if destination.Addr() == localPrefix.Addr() {
			if system {
				return tun.FlowVerdict{Action: tun.ActionAccept}
			}
			return adapter.JudgeHostFlow(w.ctx, w.network, w.logger, network, source, destination)
		}
	}
	return adapter.JudgeFlow(w.router, adapter.InboundContext{Inbound: w.Tag(), InboundType: w.Type()}, network, source, destination, firstPacket)
}

func (w *Endpoint) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
	ctx := log.ContextWithNewID(w.ctx)
	var metadata adapter.InboundContext
	metadata.Inbound = w.Tag()
	metadata.InboundType = w.Type()
	metadata.Network = N.NetworkUDP
	metadata.Source = source
	metadata.Destination = destination
	metadata.Protocol = C.ProtocolDNS
	w.logger.InfoContext(ctx, "inbound DNS packet from ", source)
	w.router.HijackDNSPacket(ctx, payload, writer, metadata)
}

func (w *Endpoint) WritePackets(packets [][]byte) error {
	// lx: SPEC 097 — in flight: the build budget must not evict us mid-write.
	defer w.leaveDial(w.enterDial())
	if !w.resumeOnDial(nil) { // lx: SPEC 020 — stamp activity and wake; routed packets never dial
		return w.notReadyError() // lx: SPEC 106
	}
	unmatched := w.wgDevice.WritePackets(packets)
	if len(unmatched) > 0 {
		w.writeUnmatched(unmatched)
	}
	return nil
}

func (w *Endpoint) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	var metadata adapter.InboundContext
	metadata.Inbound = w.Tag()
	metadata.InboundType = w.Type()
	metadata.Source = source
	for _, localPrefix := range w.localAddresses {
		if destination.Addr == localPrefix.Addr() {
			metadata.OriginDestination = destination
			if destination.Addr.Is4() {
				destination.Addr = netip.AddrFrom4([4]uint8{127, 0, 0, 1})
			} else {
				destination.Addr = netip.IPv6Loopback()
			}
			break
		}
	}
	metadata.Destination = destination
	w.logger.InfoContext(ctx, "inbound connection from ", source)
	w.logger.InfoContext(ctx, "inbound connection to ", metadata.Destination)
	w.router.RouteConnectionEx(ctx, conn, metadata, onClose)
}

func (w *Endpoint) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	var metadata adapter.InboundContext
	metadata.Inbound = w.Tag()
	metadata.InboundType = w.Type()
	metadata.Source = source
	metadata.Destination = destination
	for _, localPrefix := range w.localAddresses {
		if destination.Addr == localPrefix.Addr() {
			metadata.OriginDestination = destination
			if destination.Addr.Is4() {
				metadata.Destination.Addr = netip.AddrFrom4([4]uint8{127, 0, 0, 1})
			} else {
				metadata.Destination.Addr = netip.IPv6Loopback()
			}
			conn = bufio.NewNATPacketConn(bufio.NewNetPacketConn(conn), metadata.OriginDestination, metadata.Destination)
		}
	}
	w.logger.InfoContext(ctx, "inbound packet connection from ", source)
	w.logger.InfoContext(ctx, "inbound packet connection to ", destination)
	w.router.RoutePacketConnectionEx(ctx, conn, metadata, onClose)
}

func (w *Endpoint) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	// lx: SPEC 097 — in flight: the build budget must not evict us mid-dial.
	defer w.leaveDial(w.enterDial())
	switch network {
	case N.NetworkTCP:
		w.logger.InfoContext(ctx, "outbound connection to ", destination)
	case N.NetworkUDP:
		w.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	}
	if destination.IsDomain() {
		// lx: SPEC 020 — resolve BEFORE waking: the lookup does not go through this
		// endpoint (a DNS detour through it re-enters DialContext with an IP and
		// wakes it itself), so a failed lookup must not pay a full Up+handshake.
		destinationAddresses, err := w.lookupLx(ctx, destination.Fqdn) // lx: SPEC 139 — w.dnsRouter.Lookup inside a `lookup` stage
		if err != nil {
			return nil, err
		}
		if !w.resumeOnDial(ctx) { // lx: SPEC 020 — stamp activity + wake if idle-suspended
			return nil, w.notReadyError() // lx: SPEC 106
		}
		return N.DialSerial(ctx, w.netstackLx(ctx), network, destination, destinationAddresses) // lx: SPEC 139 — upstream: w.device
	} else if !destination.Addr.IsValid() {
		return nil, E.New("invalid destination: ", destination)
	}
	if !w.resumeOnDial(ctx) { // lx: SPEC 020 — stamp activity + wake if idle-suspended
		return nil, w.notReadyError() // lx: SPEC 106
	}
	return w.netstackLx(ctx).DialContext(ctx, network, destination) // lx: SPEC 139 — upstream: w.device
}

func (w *Endpoint) ListenPacketWithDestination(ctx context.Context, destination M.Socksaddr) (net.PacketConn, netip.Addr, error) {
	// lx: SPEC 097 — in flight: the build budget must not evict us mid-dial.
	defer w.leaveDial(w.enterDial())
	w.logger.InfoContext(ctx, "outbound packet connection to ", destination)
	if destination.IsDomain() {
		// lx: SPEC 020 — resolve before waking (see DialContext).
		destinationAddresses, err := w.lookupLx(ctx, destination.Fqdn) // lx: SPEC 139 — w.dnsRouter.Lookup inside a `lookup` stage
		if err != nil {
			return nil, netip.Addr{}, err
		}
		if !w.resumeOnDial(ctx) { // lx: SPEC 020 — stamp activity + wake if idle-suspended
			return nil, netip.Addr{}, w.notReadyError() // lx: SPEC 106
		}
		packetConn, destinationAddress, err := N.ListenSerial(ctx, w.netstackLx(ctx), destination, destinationAddresses) // lx: SPEC 139 — upstream: w.device
		if err != nil {
			return nil, netip.Addr{}, err
		}
		return iponly.NewPacketConn(w.logger, packetConn), destinationAddress, nil
	}
	if !w.resumeOnDial(ctx) { // lx: SPEC 020 — stamp activity + wake if idle-suspended
		return nil, netip.Addr{}, w.notReadyError() // lx: SPEC 106
	}
	packetConn, err := w.netstackLx(ctx).ListenPacket(ctx, destination) // lx: SPEC 139 — upstream: w.device
	if err != nil {
		return nil, netip.Addr{}, err
	}
	if destination.IsIP() {
		return iponly.NewPacketConn(w.logger, packetConn), destination.Addr, nil
	}
	return iponly.NewPacketConn(w.logger, packetConn), netip.Addr{}, nil
}

func (w *Endpoint) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	packetConn, destinationAddress, err := w.ListenPacketWithDestination(ctx, destination)
	if err != nil {
		return nil, err
	}
	if destinationAddress.IsValid() && destination != M.SocksaddrFrom(destinationAddress, destination.Port) {
		return bufio.NewNATPacketConn(bufio.NewPacketConn(packetConn), M.SocksaddrFrom(destinationAddress, destination.Port), destination), nil
	}
	return packetConn, nil
}

func (w *Endpoint) PreferredDomain(metadata *adapter.InboundContext, domain string) bool {
	return false
}

func (w *Endpoint) PreferredAddress(metadata *adapter.InboundContext, address netip.Addr) bool {
	if !w.started.Load() {
		return false
	}
	return w.wgDevice.Lookup(address) != nil
}
