package wireguard

// lx: SPEC 155 — the tunnel of the endpoint as a thing that comes and goes.
//
// Upstream builds the network stack, the WireGuard device and its socket once
// and keeps them to the end. Ours are released after a long sleep and rebuilt
// by a dial (SPEC 020 level 3), or not built before the first dial at all (SPEC
// 097), while the dial, routing and pause paths read them with no lock in
// common with that (issue #75). So the three live in one immutable tunnelState
// behind an atomic pointer, and the fields upstream's code uses — w.device,
// w.wgDevice, w.link — are views of the state that exists now. Without one
// every view answers safely: an error, no peer, or a value of the config.
//
// tunnelOpsLx are the steps of the life cycle the files of SPEC 020, 030, 041,
// 097, 106 and 114 are written against, on top of upstream's own initialize,
// start and close.

import (
	"context"
	"net"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/device"
	lxwireguard "github.com/sagernet/sing-box/transport/wireguard"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing-wireguard/udp"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// sameReturn is the longest time between the two announcements of one return of
// the network; the next update of Android comes 1.5 seconds later.
const sameReturn = 300 * time.Millisecond

var errTornDownLx = E.New("WireGuard endpoint is torn down")

// newDeviceLx builds the network stack. Every build goes through it, so tests
// can count them.
var newDeviceLx = device.New

type tunnelState struct {
	device   device.Device
	wgDevice *wireguard.Device[struct{}]
	link     *lxwireguard.Link
}

type tunnelHolder struct {
	current atomic.Pointer[tunnelState]
}

func (h *tunnelHolder) load() *tunnelState {
	if h == nil {
		return nil
	}
	return h.current.Load()
}

func (w *Endpoint) initTunnelLx(ctx context.Context, options option.WireGuardEndpointOptions) {
	w.listenMode = options.ListenPort != 0 // SPEC 020 — no dial path to wake it, never suspended when idle
	holder := new(tunnelHolder)
	w.tunnel = tunnelOpsLx{endpoint: w, holder: holder}
	w.device = tunnelDeviceLx{holder: holder, attached: new(attachedReturn), options: &w.deviceOptions}
	w.wgDevice = wgDeviceLx{holder}
	w.link = tunnelLinkLx{holder}
	w.initLazyBuild(ctx, options)
}

func (w *Endpoint) installTunnelLx(tunnelDevice device.Device, wgDevice *wireguard.Device[struct{}], link *lxwireguard.Link) {
	w.device.install(tunnelDevice, &tunnelState{device: tunnelDevice, wgDevice: wgDevice, link: link})
}

func (w *Endpoint) newLinkLx(wgDevice *wireguard.Device[struct{}], options udp.Options, detour N.Dialer) *lxwireguard.Link {
	return lxwireguard.NewLink(wgDevice, int(w.deviceOptions.MTU), lxwireguard.LinkOptions{
		Context:   w.ctx,
		Logger:    w.logger,
		Tag:       w.Tag(),
		AmneziaWG: w.amneziaWG,
		UDP:       options,
		Port:      w.listenPort,
		Detour:    detour,
		WARP:      w.warp,
		Dials:     &w.socketDials,
		IPv4First: w.ipv4FirstLx(), // SPEC 212
		Carrier:   w.carrierLx,     // SPEC 223
	})
}

// tunnelDeviceLx is device.Device over the current state.
type tunnelDeviceLx struct {
	holder   *tunnelHolder
	attached *attachedReturn
	options  *device.Options
}

// attachedReturn is the L3 return path sing-tun attached. It attaches once per
// port and knows nothing about a rebuild, so the path is carried over to the
// new device; the lock keeps an attach from landing on a device just replaced.
type attachedReturn struct {
	access sync.Mutex
	path   tun.Return
}

var _ device.Device = tunnelDeviceLx{}

func (d tunnelDeviceLx) install(tunnelDevice device.Device, state *tunnelState) {
	d.attached.access.Lock()
	defer d.attached.access.Unlock()
	if d.attached.path != nil {
		_ = tunnelDevice.AttachReturn(d.attached.path) // a new device has none, so it cannot refuse
	}
	d.holder.current.Store(state)
}

func (d tunnelDeviceLx) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	state := d.holder.load()
	if state == nil {
		return nil, errTornDownLx
	}
	return state.device.DialContext(ctx, network, destination)
}

func (d tunnelDeviceLx) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	state := d.holder.load()
	if state == nil {
		return nil, errTornDownLx
	}
	return state.device.ListenPacket(ctx, destination)
}

func (d tunnelDeviceLx) Start() error {
	state := d.holder.load()
	if state == nil {
		return errTornDownLx
	}
	return state.device.Start()
}

func (d tunnelDeviceLx) UpdateConfiguration(configuration device.Configuration) error {
	state := d.holder.load()
	if state == nil {
		return errTornDownLx
	}
	return state.device.UpdateConfiguration(configuration)
}

func (d tunnelDeviceLx) WriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	state := d.holder.load()
	if state == nil {
		buf.ReleaseMulti(packetBuffers)
		return os.ErrClosed
	}
	return state.device.WriteInboundBuffers(packetBuffers)
}

func (d tunnelDeviceLx) WaitWriteInboundBuffers(packetBuffers []*buf.Buffer) error {
	state := d.holder.load()
	if state == nil {
		buf.ReleaseMulti(packetBuffers)
		return os.ErrClosed
	}
	return state.device.WaitWriteInboundBuffers(packetBuffers)
}

func (d tunnelDeviceLx) SetPacketWriter(writer device.PacketWriter) {
	if state := d.holder.load(); state != nil {
		state.device.SetPacketWriter(writer)
	}
}

// PortAddresses, PortMTU and IsLocalAddress answer from the config: the L3
// layer may ask at any moment, and they do not change.
func (d tunnelDeviceLx) PortAddresses() (inet4Address netip.Addr, inet6Address netip.Addr) {
	for _, prefix := range d.options.Configuration.Address {
		if address := prefix.Addr(); address.Is4() && !inet4Address.IsValid() {
			inet4Address = address
		} else if address.Is6() && !inet6Address.IsValid() {
			inet6Address = address
		}
	}
	return
}

func (d tunnelDeviceLx) PortMTU() uint32 {
	return d.options.MTU
}

func (d tunnelDeviceLx) IsLocalAddress(address netip.Addr) bool {
	for _, prefix := range d.options.Configuration.Address {
		if prefix.Addr() == address {
			return true
		}
	}
	return false
}

func (d tunnelDeviceLx) AttachReturn(returnPath tun.Return) error {
	d.attached.access.Lock()
	defer d.attached.access.Unlock()
	if d.attached.path != nil && d.attached.path != returnPath {
		return E.New("return path already attached")
	}
	if state := d.holder.load(); state != nil {
		err := state.device.AttachReturn(returnPath)
		if err != nil {
			return err
		}
	}
	d.attached.path = returnPath
	return nil
}

func (d tunnelDeviceLx) DetachReturn(returnPath tun.Return) error {
	d.attached.access.Lock()
	defer d.attached.access.Unlock()
	if d.attached.path == returnPath {
		d.attached.path = nil
	}
	if state := d.holder.load(); state != nil {
		return state.device.DetachReturn(returnPath)
	}
	return nil
}

func (d tunnelDeviceLx) UpstreamPort() any {
	if state := d.holder.load(); state != nil {
		return state.device
	}
	return nil
}

func (d tunnelDeviceLx) FrontHeadroom() int {
	if state := d.holder.load(); state != nil {
		return state.device.FrontHeadroom()
	}
	return 0
}

func (d tunnelDeviceLx) NewOutboundQueue(handler func(packetBuffers []*buf.Buffer)) *tun.OutboundQueue {
	if state := d.holder.load(); state != nil {
		return state.device.NewOutboundQueue(handler)
	}
	return nil
}

func (d tunnelDeviceLx) Close() error {
	if state := d.holder.load(); state != nil {
		return state.device.Close()
	}
	return nil
}

// wgDeviceLx is what upstream's code asks of *wireguard.Device.
type wgDeviceLx struct {
	holder *tunnelHolder
}

func (d wgDeviceLx) Lookup(address netip.Addr) *wireguard.Peer[struct{}] {
	if state := d.holder.load(); state != nil {
		return state.wgDevice.Lookup(address)
	}
	return nil
}

func (d wgDeviceLx) WriteBuffers(packets []*buf.Buffer) []*buf.Buffer {
	if state := d.holder.load(); state != nil {
		return state.wgDevice.WriteBuffers(packets)
	}
	buf.ReleaseMulti(packets)
	return nil
}

func (d wgDeviceLx) WritePackets(packets [][]byte) []*buf.Buffer {
	if state := d.holder.load(); state != nil {
		return state.wgDevice.WritePackets(packets)
	}
	return nil
}

func (d wgDeviceLx) FrontHeadroom() int {
	if state := d.holder.load(); state != nil {
		return state.wgDevice.FrontHeadroom()
	}
	return 0
}

func (d wgDeviceLx) RearHeadroom() int {
	if state := d.holder.load(); state != nil {
		return state.wgDevice.RearHeadroom()
	}
	return 0
}

// tunnelLinkLx is what upstream's code asks of *udp.Link.
type tunnelLinkLx struct {
	holder *tunnelHolder
}

func (l tunnelLinkLx) Start() error {
	if state := l.holder.load(); state != nil {
		return state.link.Start()
	}
	return errTornDownLx
}

func (l tunnelLinkLx) Suspend() {
	if state := l.holder.load(); state != nil {
		state.link.Suspend()
	}
}

// DropSessions forgets the keys of a suspended link. The module keeps them, and
// after a return of the network it sends data in the old session from another
// address. A server that takes a session only where its handshake came from
// (one address with many machines behind it, as WARP) stays silent, and the
// module waits 15 seconds before it starts a handshake.
func (l tunnelLinkLx) DropSessions() {
	if state := l.holder.load(); state != nil {
		state.link.DropSessions()
	}
}

func (l tunnelLinkLx) Rebind() error {
	if state := l.holder.load(); state != nil {
		return state.link.Rebind()
	}
	return nil
}

func (l tunnelLinkLx) Close() error {
	if state := l.holder.load(); state != nil {
		return state.link.Close()
	}
	return nil
}

func (l tunnelLinkLx) RebindSameNetwork() error {
	if state := l.holder.load(); state != nil {
		return state.link.RebindSameNetwork()
	}
	return nil
}

// openLx gives the stack of a peer its peer, after a rebuild again.
func (s *peerStack) openLx(peer *wireguard.Peer[struct{}]) {
	s.access.Lock()
	defer s.access.Unlock()
	s.peer = peer
	s.device = nil
	s.closed = false
}

// tunnelOpsLx are the steps of the life cycle.
type tunnelOpsLx struct {
	endpoint *Endpoint
	holder   *tunnelHolder
}

// Suspend closes the socket and stops the timers of the peers. Their keys stay,
// so a wake within the life of the session costs no handshake.
func (t tunnelOpsLx) Suspend() {
	w := t.endpoint
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	if !w.suspended.Swap(true) && w.active {
		w.link.Suspend()
	}
}

// Resume reopens the socket. The error is returned, not swallowed: it fails
// whenever the socket cannot be reopened (a network transition racing the wake,
// a protect callback refusing the descriptor), and a caller that assumed
// success would mark the endpoint live over a link that is down.
func (t tunnelOpsLx) Resume() error {
	w := t.endpoint
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	if w.resumeErrHook != nil {
		return w.resumeErrHook()
	}
	if w.active && (w.pause == nil || !w.pause.IsNetworkPaused()) {
		err := w.openLinkLx()
		if err != nil {
			return err
		}
	}
	w.suspended.Store(false)
	return nil
}

// openLinkLx opens the link. The sessions of a network that is gone are dropped
// first. A pause may have come and gone before its goroutine had the lock, so
// the link may still run. Under stateAccess.
func (w *Endpoint) openLinkLx() error {
	losses := w.networkLosses.Load()
	if losses != w.lossesSeen.Load() {
		w.link.Suspend()
		w.link.DropSessions()
		w.openedAt, w.openedOn = time.Now(), w.defaultInterfaceLx() // the interface first: the socket is bound to this one or a later one
	}
	err := w.link.Start()
	w.lossesSeen.Store(losses) // last: awaitLinkLx reads it with no lock
	return err
}

// updateFollowsOpenLx: this interface update is the one that ended the pause.
// The network manager announces a return twice, by the end of the pause and by
// the update, and the link was opened on the same interface a moment ago. To
// open it again would only cut the handshake that has just left. A detour is
// opened anew: what carries it resets its own connections on the update. Under
// stateAccess.
func (w *Endpoint) updateFollowsOpenLx() bool {
	return w.udpDialer != nil && time.Since(w.openedAt) < sameReturn && w.defaultInterfaceLx() == w.openedOn
}

// rebindLx reopens the socket for an interface update. Android announces a change
// twice, 1.5 seconds apart, and the second time the interface is the same. Under
// stateAccess.
func (w *Endpoint) rebindLx() error {
	if w.watchBind { // the default interface is not the one of this socket
		return w.link.Rebind()
	}
	previous := w.openedOn
	w.openedOn = w.defaultInterfaceLx()
	if w.openedOn != nil && w.openedOn == previous {
		return w.link.RebindSameNetwork()
	}
	return w.link.Rebind()
}

func (w *Endpoint) defaultInterfaceLx() *control.Interface {
	if w.network == nil {
		return nil
	}
	monitor := w.network.InterfaceMonitor()
	if monitor == nil {
		return nil
	}
	return monitor.DefaultInterface()
}

// awaitLinkLx: the network is back, and the link is about to be opened by the
// goroutine of the pause. A packet sent before that would be dropped, and a DNS
// query is one packet: it would wait for its timeout, 10 seconds.
func (w *Endpoint) awaitLinkLx() {
	if w.networkLosses.Load() == w.lossesSeen.Load() {
		return
	}
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	if w.linkOverdueLx() {
		w.startLink()
	}
}

// linkOverdueLx: an awake endpoint has not acted on a loss of the network yet,
// and there is a network. Under stateAccess.
func (w *Endpoint) linkOverdueLx() bool {
	return w.active && !w.suspended.Load() && !(w.pause != nil && w.pause.IsNetworkPaused()) && w.networkLosses.Load() != w.lossesSeen.Load()
}

// sleeperNetworkChangedLx: the interface has changed under a sleeping endpoint.
// The wake forgets its sessions. One that was waking up at this very moment may
// have looked at the counter too early: it is restarted without them.
func (w *Endpoint) sleeperNetworkChangedLx() {
	w.networkLosses.Add(1)
	if w.lossCheckPending.Swap(true) {
		return // the check that waits for the lock will see this event too
	}
	go func() {
		w.stateAccess.Lock()
		defer w.stateAccess.Unlock()
		w.lossCheckPending.Store(false) // before the counter is read
		if w.linkOverdueLx() {
			w.startLink()
		}
	}()
}

// Suspended reports whether the tunnel is held down.
func (t tunnelOpsLx) Suspended() bool {
	return t.endpoint.suspended.Load()
}

// Teardown releases everything the endpoint holds, the device with its peers
// and the network stack, and leaves the config. Idempotent; the endpoint stays
// suspended, only a dial rebuilds it.
func (t tunnelOpsLx) Teardown() {
	_ = t.release()
}

func (t tunnelOpsLx) release() error {
	w := t.endpoint
	w.suspended.Store(true)
	state := t.holder.load()
	if state == nil {
		return nil
	}
	err := w.close() // upstream's: the pause callback, the link, the stacks of the peers
	t.holder.current.Store(nil)
	return E.Errors(err, state.device.Close())
}

// Rebuild makes the tunnel anew and starts it, as a cold start does.
func (t tunnelOpsLx) Rebuild() error {
	w := t.endpoint
	if t.holder.load() != nil {
		return nil
	}
	err := w.initialize()
	if err != nil {
		return err
	}
	w.suspended.Store(false)
	return w.start()
}

// TornDown reports whether there is no tunnel.
func (t tunnelOpsLx) TornDown() bool {
	return t.holder.load() == nil
}

// ActiveTCPFlows is the number of TCP connections that end in the stack.
func (t tunnelOpsLx) ActiveTCPFlows() uint64 {
	return t.endpoint.flows.count()
}

// TransferTotals is the traffic of all peers, keepalives and handshakes
// included: a caller applies a threshold, or a peer with a persistent keepalive
// would never count as idle.
func (t tunnelOpsLx) TransferTotals() uint64 {
	if state := t.holder.load(); state != nil {
		return state.link.TransferTotals()
	}
	return 0
}

func (t tunnelOpsLx) PeerStatuses() []adapter.PeerStatus {
	if state := t.holder.load(); state != nil {
		return state.link.PeerStatuses()
	}
	return nil
}

// RebindIfSessionStale leaves an idle or paused link alone.
func (t tunnelOpsLx) RebindIfSessionStale() bool {
	w := t.endpoint
	w.stateAccess.Lock()
	defer w.stateAccess.Unlock()
	state := t.holder.load()
	if state == nil || w.suspended.Load() || w.pause != nil && w.pause.IsNetworkPaused() {
		return false
	}
	return state.link.RebindIfSessionStale()
}

// QuiesceForShutdown closes the socket ahead of the close pass (SPEC 030). It
// does not wait: the caller walks every endpoint, and a suspend that hangs
// behind a dead detour must not hold the walk. Close runs the full teardown and
// does not depend on it.
func (t tunnelOpsLx) QuiesceForShutdown() {
	go t.Suspend()
}

// Close releases the tunnel for good.
func (t tunnelOpsLx) Close() error {
	return t.release()
}
