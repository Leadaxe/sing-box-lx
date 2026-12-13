package wireguard

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
	"github.com/sagernet/wireguard-go/conn"
	"github.com/sagernet/wireguard-go/device"

	"go4.org/netipx"
)

type Endpoint struct {
	options        EndpointOptions
	peers          []peerConfig
	ipcConf        string
	allowedAddress []netip.Prefix
	tunDevice      Device
	returnDevice   *returnDeviceWrapper
	device         *device.Device
	allowedIPs     *device.AllowedIPs
	egressPool     *tun.UDPEgressPool
	pause          pause.Manager
	pauseCallback  *list.Element[pause.Callback]
	resumeErr      common.TypedValue[error]
	// lx: SPEC 071 — detached pause application. onPauseUpdated must never
	// block inside the pause manager's lock; events apply asynchronously,
	// serialized by pauseOpAccess, latest pauseSeq stamp wins. Close/Teardown
	// bump the stamp under the same mutex so a queued application can never
	// touch a device that is being shut down. pauseApplyHookForTest replaces
	// the device side effect in unit tests (seam precedent: resumeErrHook).
	pauseOpAccess         sync.Mutex
	pauseSeq              atomic.Uint64
	pauseApplyHookForTest func(int)
	// lx: SPEC 020 — true while the protocol layer holds this device down for
	// idle-suspend. onPauseUpdated must not Up() a suspended device: a
	// screen-off/on or network pause/wake cycle would otherwise resurrect it
	// behind the protocol state machine's back (started=false, idleAsleep
	// unchanged), making it unsuspendable until restart.
	suspended atomic.Bool
	quiesced  atomic.Bool // lx: SPEC 030 — the shutdown pre-pass was requested; endpoint_quiesce_lx.go
	// lx: SPEC 020 level 3 — the recipe for rebuilding the tun device after a
	// Teardown released it (Device/netstack objects are one-shot: their Close
	// closes channels and runs under a sync.Once). inet4/inet6 are the port
	// addresses cached from the device so PortAddresses() never has to touch a
	// possibly-nil tunDevice.
	deviceOptions DeviceOptions
	inet4Address  netip.Addr
	inet6Address  netip.Addr
	// lx: SPEC 020 — test seam standing in for a device.Up() failure, which needs
	// a real bind to reproduce. Nil in production.
	resumeErrHook func() error
	// lx: SPEC 145 — session start for the per-peer status (peer_session_lx.go).
	session peerSession
	// lx: issue #75 — guards the load and the store of tunDevice, returnDevice,
	// device, allowedIPs and the cached port addresses; never held across a call
	// on a device (endpoint_snapshot_lx.go).
	deviceAccess sync.RWMutex
}

// SetResumeErrHookForTest injects a Resume failure. Test-only.
func (e *Endpoint) SetResumeErrHookForTest(hook func() error) {
	e.resumeErrHook = hook
}

func NewEndpoint(options EndpointOptions) (*Endpoint, error) {
	if options.PrivateKey == "" {
		return nil, E.New("missing private key")
	}
	privateKeyBytes, err := base64.StdEncoding.DecodeString(options.PrivateKey)
	if err != nil {
		return nil, E.Cause(err, "decode private key")
	}
	privateKey := hex.EncodeToString(privateKeyBytes)
	ipcConf := "private_key=" + privateKey
	if options.ListenPort != 0 {
		ipcConf += "\nlisten_port=" + F.ToString(options.ListenPort)
	}
	// lx:begin awg
	// Append AmneziaWG 2.0 device-global obfuscation lines (jc=/h1=/i1=…) to the
	// device IpcSet config. awgIpcLines is tag-gated: with `with_awg` it formats
	// the params; without it, a non-empty AWG config returns an explicit error.
	awgLines, err := awgIpcLines(options.AmneziaWG)
	if err != nil {
		return nil, err
	}
	ipcConf += awgLines
	// lx:end awg
	var peers []peerConfig
	for peerIndex, rawPeer := range options.Peers {
		// lx: awg — the keepalive is a spec string ("N" / "min-max" / "");
		// the range form is AWG 3.x and tag-gated like the other AWG fields.
		keepalive, err := awgKeepaliveSpec(rawPeer.PersistentKeepaliveInterval)
		if err != nil {
			return nil, E.Cause(err, "persistent_keepalive_interval for peer ", peerIndex)
		}
		peer := peerConfig{
			allowedIPs: rawPeer.AllowedIPs,
			keepalive:  keepalive,
		}
		if rawPeer.Endpoint.Addr.IsValid() {
			peer.endpoint = rawPeer.Endpoint.AddrPort()
		} else if rawPeer.Endpoint.IsDomain() {
			peer.destination = rawPeer.Endpoint
		}
		publicKeyBytes, err := base64.StdEncoding.DecodeString(rawPeer.PublicKey)
		if err != nil {
			return nil, E.Cause(err, "decode public key for peer ", peerIndex)
		}
		peer.publicKeyHex = hex.EncodeToString(publicKeyBytes)
		if rawPeer.PreSharedKey != "" {
			preSharedKeyBytes, err := base64.StdEncoding.DecodeString(rawPeer.PreSharedKey)
			if err != nil {
				return nil, E.Cause(err, "decode pre shared key for peer ", peerIndex)
			}
			peer.preSharedKeyHex = hex.EncodeToString(preSharedKeyBytes)
		}
		if len(rawPeer.AllowedIPs) == 0 {
			return nil, E.New("missing allowed ips for peer ", peerIndex)
		}
		if len(rawPeer.Reserved) > 0 {
			if len(rawPeer.Reserved) != 3 {
				return nil, E.New("invalid reserved value for peer ", peerIndex, ", required 3 bytes, got ", len(rawPeer.Reserved))
			}
			copy(peer.reserved[:], rawPeer.Reserved[:])
		}
		peers = append(peers, peer)
	}
	var allowedPrefixBuilder netipx.IPSetBuilder
	for _, peer := range options.Peers {
		for _, prefix := range peer.AllowedIPs {
			allowedPrefixBuilder.AddPrefix(prefix)
		}
	}
	allowedIPSet, err := allowedPrefixBuilder.IPSet()
	if err != nil {
		return nil, err
	}
	allowedAddresses := allowedIPSet.Prefixes()
	// lx:begin awg
	// AmneziaWG's s4 prepends junk bytes to every transport (data) message, so an
	// AWG endpoint needs a lower MTU than plain WireGuard (see docs-lx/lx-config.md
	// §2). s3 pads only cookie-reply messages (device.paddings.cookie), never data
	// packets, so it is NOT part of the per-transport overhead (SPEC 022 #8).
	// awgJunk = the per-transport-packet overhead = s4.
	awgJunk := options.AmneziaWG.S4
	// lx:end awg
	if options.MTU == 0 {
		options.MTU = 1408
		// lx: when AWG junk is active the plain 1408 default already overflows the
		// path, so fall back to the recommended AWG client MTU instead of shipping
		// (and then warning about) a value we picked ourselves.
		if awgJunk > 0 {
			options.MTU = 1280
		}
	}
	// lx:begin awg
	// Warn when an explicitly-set MTU is still too high for the junk overhead: the
	// handshake succeeds but transport packets fail with EMSGSIZE ("sendmsg:
	// message too long"). The path budget assumes a conservative 1492-byte (PPPoE)
	// path; raw Ethernet is 1500.
	if awgJunk > 0 {
		const pathMTU = 1492
		const wgOverhead = 28 + 32 // UDP/IP + WireGuard transport header
		if budget := pathMTU - wgOverhead - int(awgJunk); int(options.MTU) > budget {
			options.Logger.Warn(fmt.Sprintf(
				"amneziawg: mtu %d may be too high for s4 junk (%d bytes); "+
					"transport packets can exceed a %d-byte path and fail with "+
					"\"message too long\". Consider mtu <= %d (or 1280). See docs-lx/lx-config.md",
				options.MTU, awgJunk, pathMTU, budget,
			))
		}
	}
	// lx:end awg
	deviceOptions := DeviceOptions{
		Context:         options.Context,
		Logger:          options.Logger,
		System:          options.System,
		Handler:         options.Handler,
		UDPTimeout:      options.UDPTimeout,
		ICMPTimeout:     options.ICMPTimeout,
		UDPMapping:      options.UDPMapping,
		UDPFiltering:    options.UDPFiltering,
		UDPNATMax:       options.UDPNATMax,
		InterfaceFinder: options.InterfaceFinder,
		CreateDialer:    options.CreateDialer,
		Name:            options.Name,
		MTU:             options.MTU,
		Address:         options.Address,
		AllowedAddress:  allowedAddresses,
	}
	// lx:begin lazy-build
	if options.LazyDevice {
		return newLazyEndpoint(options, peers, ipcConf, allowedAddresses, deviceOptions), nil
	}
	// lx:end lazy-build
	tunDevice, err := NewDevice(deviceOptions)
	if err != nil {
		return nil, E.Cause(err, "create WireGuard device")
	}
	return &Endpoint{
		options:        options,
		peers:          peers,
		ipcConf:        ipcConf,
		allowedAddress: allowedAddresses,
		tunDevice:      tunDevice,
		returnDevice:   &returnDeviceWrapper{Device: tunDevice},
		// lx: SPEC 020 teardown — keep the recipe so a torn-down endpoint can be
		// rebuilt in place (the tun device and its netstack are one-shot objects).
		deviceOptions: deviceOptions,
		inet4Address:  tunDevice.Inet4Address(),
		inet6Address:  tunDevice.Inet6Address(),
	}, nil
}

// lx:begin idle-suspend
// Teardown releases EVERYTHING this endpoint holds — the wireguard device AND
// the tun device with its gVisor netstack (~5.9 MB) — while keeping the recipe
// (options/peers/ipcConf) so Rebuild can bring it back. SPEC 020 level 3: the
// tick calls it for an endpoint that has been asleep past lx.wg.idle.teardown.
// Idempotent; the endpoint stays flagged suspended (only a dial rebuilds it).
func (e *Endpoint) Teardown() {
	e.suspended.Store(true)
	// lx: SPEC 071 — same shutdown guard as Close: invalidate queued pause
	// applications and release the device under pauseOpAccess.
	e.pauseOpAccess.Lock()
	e.pauseSeq.Add(1)
	if e.device != nil {
		e.device.Down()
		e.device.Close()
		e.storeDevice(nil) // issue #75
	}
	e.resetSession() // lx: SPEC 145 — a rebuilt device counts from zero
	// lx: SPEC 020 level 3 — a rebuilt device has not failed a resume.
	e.resumeErr.Store(nil)
	e.pauseOpAccess.Unlock()
	e.closeTunDevice()
	e.storeAllowedIPs(nil) // issue #75
	if e.pauseCallback != nil {
		e.pause.UnregisterCallback(e.pauseCallback)
		e.pauseCallback = nil
	}
}

// Rebuild recreates the tun device (and its netstack) after a Teardown, leaving
// the caller to run Start again. Peers keep whatever endpoints were resolved
// before the teardown, so a rebuild does not re-resolve unless a peer is
// domain-based and was never resolved. lx: SPEC 020 level 3.
func (e *Endpoint) Rebuild() error {
	if e.loadTunDevice() != nil {
		return nil // never torn down (or already rebuilt)
	}
	tunDevice, err := newDeviceFn(e.deviceOptions) // lx: SPEC 097 — counted in tests
	if err != nil {
		return E.Cause(err, "rebuild WireGuard device")
	}
	// The fresh return-path wrapper inherits the attached L3 return path; the
	// swap is exclusive with AttachReturn (issue #75, endpoint_snapshot_lx.go).
	e.installTunDevice(tunDevice)
	e.suspended.Store(false)
	return nil
}

// TornDown reports whether the tun device is currently released (level 3).
func (e *Endpoint) TornDown() bool {
	return e.loadTunDevice() == nil
}

// lx:end idle-suspend

func (e *Endpoint) Start(postStart bool) error {
	hasDomainPeer := common.Any(e.peers, func(peer peerConfig) bool {
		return peer.destination.IsDomain()
	})
	if postStart != hasDomainPeer {
		return nil
	}
	var bind conn.Bind
	// lx: SPEC 060 — how the sniff guard learns which path the burst is on.
	var burstPath func() (lxsniffguard.Path, any, error)
	udpListener, isUDPListener := common.Cast[dialer.UDPListener](e.options.Dialer)
	if isUDPListener {
		listenerControl, egressEnabled := udpListener.UDPListenerControl()
		standardBind := conn.NewStdNetBind(listenerControl).(*conn.StdNetBind)
		if e.options.ListenPort == 0 && len(e.peers) == 1 && e.peers[0].endpoint.IsValid() {
			standardBind.SetSinglePeerMode()
			e.connectStandardBind(standardBind) // lx: SPEC 160 — lx.wg.connected_socket
		}
		// lx: SPEC 158 part 2 — lx.wg.buffers.read_datagram_count
		if err := e.tuneStandardBind(standardBind); err != nil {
			return err
		}
		if egressEnabled {
			egressPoolOptions := e.options.EgressPoolOptions
			egressPoolOptions.Control = listenerControl
			e.egressPool = tun.NewUDPEgressPool(egressPoolOptions)
			standardBind.SetEgressProvider(e.egressPool)
		}
		powerManager := service.FromContext[*powerreport.Manager](e.options.Context)
		if powerManager != nil {
			recorder := powerManager.Recorder()
			if recorder != nil {
				attribution := &powerreport.Attribution{Endpoint: e.options.Tag}
				counter := recorder.TrafficCounter(powerreport.TrafficEndpoint, e.options.Tag)
				standardBind.SetIOActivityFuncs(func(size int) {
					counter.CountIn(int64(size))
					recorder.Touch(powerreport.DirectionInbound, size, attribution)
				}, func(size int) {
					counter.CountOut(int64(size))
					recorder.Touch(powerreport.DirectionOutbound, size, attribution)
				})
			}
		}
		bind = standardBind
		burstPath = func() (lxsniffguard.Path, any, error) { return lxsniffguard.Path{Direct: true}, nil, nil }
	} else {
		var (
			destination = M.Socksaddr{Addr: netip.IPv4Unspecified()}
			reserved    [3]uint8
		)
		if len(e.peers) == 1 {
			reserved = e.peers[0].reserved
			if e.peers[0].endpoint.IsValid() {
				destination = M.SocksaddrFromNetIP(e.peers[0].endpoint)
			}
		}
		clientBind := NewClientBind(e.options.Context, e.options.Logger, e.options.Dialer, destination, reserved)
		bind = clientBind
		burstPath = clientBind.Path
	}
	if isUDPListener || len(e.peers) > 1 {
		for _, peer := range e.peers {
			if peer.endpoint.IsValid() && peer.reserved != [3]uint8{} {
				bind.SetReservedForEndpoint(peer.endpoint, peer.reserved)
			}
		}
	}
	err := e.tunDevice.Start()
	if err != nil {
		return err
	}
	logger := &device.Logger{
		Verbosef: func(format string, args ...any) {
			e.options.Logger.Debug(fmt.Sprintf(strings.ToLower(format), args...))
		},
		Errorf: func(format string, args ...any) {
			e.options.Logger.Error(fmt.Sprintf(strings.ToLower(format), args...))
		},
	}
	wgDevice := device.NewDevice(e.options.Context, e.returnDevice, bind, logger, e.options.Workers)
	e.tuneDevice(wgDevice) // lx: SPEC 158 part 2 — lx.wg.buffers.send_by_mtu
	// lx: SPEC 041 — passive self-heal: on handshake give-up the device rebinds
	// its socket (fresh ephemeral port unless the user pinned listen_port) and
	// re-initiates, so a dead NAT/DPI flow entry cannot hold the endpoint in
	// ERR until a manual reconnect.
	wgDevice.SetGiveUpRebind(true, e.options.ListenPort == 0)
	// lx: SPEC 009 — the ip=quic masquerade decoy is generated per handshake
	// (fresh DCID/ciphertext each time) instead of a static i1 CPS blob.
	if decoy := awgDecoyFunc(e.options.AmneziaWG, e.options.Logger); decoy != nil {
		wgDevice.SetDecoyPacketsFunc(decoy)
	}
	// lx: SPEC 060 — a QUIC-shaped masquerade burst goes out behind the
	// sniff decoy byte on the paths lx.sniff_guard protects.
	if e.options.AmneziaWG.IsSet() {
		if filter := newHandshakeBurstFilter(lxsniffguard.FromContext(e.options.Context).Node(e.options.Tag), burstPath, e.options.Logger); filter != nil {
			wgDevice.SetHandshakeBurstFunc(filter)
		}
	}
	e.tunDevice.SetDevice(wgDevice)
	domainPeers := make(map[device.NoisePublicKey]*peerConfig)
	for peerIndex, peer := range e.peers {
		if !peer.destination.IsDomain() {
			continue
		}
		var publicKey device.NoisePublicKey
		err = publicKey.FromHex(peer.publicKeyHex)
		if err != nil {
			wgDevice.Close()
			return E.Cause(err, "decode public key for peer ", peerIndex)
		}
		domainPeers[publicKey] = &e.peers[peerIndex]
	}
	if len(domainPeers) > 0 {
		wgDevice.SetEndpointResolverFunc(func(publicKey device.NoisePublicKey) ([]conn.Endpoint, error) {
			peer, found := domainPeers[publicKey]
			if !found {
				return nil, nil
			}
			addresses, lookupErr := e.options.ResolvePeer(peer.destination.Fqdn)
			if lookupErr != nil {
				return nil, lookupErr
			}
			endpoints := make([]conn.Endpoint, 0, len(addresses))
			for _, address := range addresses {
				destination := netip.AddrPortFrom(address, peer.destination.Port)
				if peer.reserved != ([3]uint8{}) {
					bind.SetReservedForEndpoint(destination, peer.reserved)
				}
				endpoint, parseErr := bind.ParseEndpoint(destination.String())
				if parseErr != nil {
					return nil, parseErr
				}
				endpoints = append(endpoints, endpoint)
			}
			return endpoints, nil
		})
	}
	var ipcConf strings.Builder
	ipcConf.WriteString(e.ipcConf)
	for _, peer := range e.peers {
		ipcConf.WriteString(peer.GenerateIpcLines())
	}
	err = wgDevice.IpcSet(ipcConf.String())
	if err != nil {
		wgDevice.Close()
		return E.Cause(err, "setup wireguard: \n", ipcConf.String())
	}
	e.storeDevice(wgDevice) // lx: issue #75
	e.pause = service.FromContext[pause.Manager](e.options.Context)
	if e.pause != nil {
		e.pauseCallback = e.pause.RegisterCallback(e.onPauseUpdated)
	}
	e.storeAllowedIPs(wgDevice.AllowedIPs()) // lx: issue #75
	return nil
}

func (e *Endpoint) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if !destination.Addr.IsValid() {
		return nil, E.Cause(os.ErrInvalid, "invalid non-IP destination")
	}
	if err := e.resumeErr.Load(); err != nil {
		return nil, err
	}
	return e.dialTunDevice(ctx, network, destination) // lx: SPEC 020 level 3 + issue #75 — nil-safe, one read of tunDevice; upstream: e.tunDevice.DialContext
}

func (e *Endpoint) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	if !destination.Addr.IsValid() {
		return nil, E.Cause(os.ErrInvalid, "invalid non-IP destination")
	}
	if err := e.resumeErr.Load(); err != nil {
		return nil, err
	}
	return e.listenTunDevice(ctx, destination) // lx: SPEC 020 level 3 + issue #75 — upstream: e.tunDevice.ListenPacket
}

func (e *Endpoint) upLocked() error {
	err := e.device.Up()
	e.resumeErr.Store(err)
	return err
}

func (e *Endpoint) Close() error {
	if e.pauseCallback != nil {
		e.pause.UnregisterCallback(e.pauseCallback)
		e.pauseCallback = nil
	}
	if e.egressPool != nil {
		e.egressPool.Close()
		e.egressPool = nil
	}
	// lx: SPEC 071 — shut the device down under pauseOpAccess with the stamp
	// bumped, so a queued pause application (now asynchronous) can never run
	// against a device that is being closed. The synchronous callback got this
	// guarantee implicitly from UnregisterCallback waiting out the in-flight
	// emit; detaching the work moves the guarantee here.
	e.pauseOpAccess.Lock()
	defer e.pauseOpAccess.Unlock()
	e.pauseSeq.Add(1)
	if e.device != nil {
		e.device.Down()
		e.device.Close()
		e.storeDevice(nil) // lx: issue #75
		return nil
	}
	return e.closeTunDevice() // lx: SPEC 020 level 3 — see endpoint_close_lx.go
}

// lx:begin awg
// Suspend brings the WireGuard device down without closing it, stopping the
// (junk) handshake machinery. Used by the selector guard to neutralise an
// AmneziaWG endpoint when a group it detours through switches to a WireGuard
// member. Idempotent — a nil device (never started / already closed) is a no-op.
//
// SPEC 020 reuses Suspend for idle-suspend: device.Down() closes the UDP socket,
// which makes RoutineReceiveIncoming exit and release its bufsArrs (the dominant
// per-endpoint heap / GC-scan holder, ~8 MB per recv-worker). The trade-off is
// that Down zeroes the crypto session, so Resume pays a fresh handshake.
func (e *Endpoint) Suspend() {
	e.suspended.Store(true)
	if wgDevice := e.loadDevice(); wgDevice != nil { // issue #75
		wgDevice.Down()
		e.markSessionDown() // lx: SPEC 145
	}
}

// Resume brings a Suspend'd device back up (device.Up()): re-opens the UDP
// socket, re-spawns the recv-workers (re-allocating bufsArrs), and initiates a
// fresh handshake on the next packet. Idempotent and nil-safe. Used by SPEC 020
// idle-suspend to wake an endpoint lazily on the next dial through it.
//
// The error is returned, not swallowed: device.Up() runs BindUpdate as its first
// step, so it fails whenever the UDP socket cannot be re-opened (a network
// transition racing the wake, a protect callback refusing the fd). wireguard-go
// then falls back to deviceStateDown, and a caller that assumed success would
// leave the endpoint marked live over a device that is down — silently
// black-holing every packet routed through it, with no path back up.
func (e *Endpoint) Resume() error {
	e.suspended.Store(false)
	if e.resumeErrHook != nil { // tests only: stand in for a device.Up() failure
		return e.resumeErrHook()
	}
	if wgDevice := e.loadDevice(); wgDevice != nil { // issue #75
		e.markSessionUp() // lx: SPEC 145
		err := wgDevice.Up()
		// lx: SPEC 020 — a woken device clears a failed network resume. The
		// result is recorded under pauseOpAccess, like every other writer: a
		// network-change resume failing in parallel holds the lock across its
		// own Up(), so its stale error cannot land after this one.
		e.pauseOpAccess.Lock()
		e.resumeErr.Store(err)
		e.pauseOpAccess.Unlock()
		return err
	}
	return nil
}

// ActiveTCPFlows reports the number of ESTABLISHED TCP connections inside the
// device's gVisor stack (0 for the system-interface device, which has no
// stack). lx: SPEC 020 — precise, keepalive-immune "live flows" gate for the
// idle tick.
func (e *Endpoint) ActiveTCPFlows() uint64 {
	if counter, ok := e.loadTunDevice().(interface{ CurrentEstablished() uint64 }); ok { // issue #75
		return counter.CurrentEstablished()
	}
	return 0
}

// TransferTotals reports the sum of rx+tx bytes across all peers, read from the
// device's IPC state. The SPEC 020 idle tick compares it between ticks to detect
// traffic on established flows, which never re-enters the protocol dial path.
// NOTE: WireGuard keepalive and rekey traffic moves these counters too — the
// caller must apply a byte threshold, not a bare "changed" check, or a
// persistent_keepalive peer would never be considered idle. Only called for
// suspend candidates (unreachable + dial-idle), so the IpcGet string round-trip
// is off the hot path. Returns 0 for a nil device.
func (e *Endpoint) TransferTotals() uint64 {
	dev := e.loadDevice() // issue #75
	if dev == nil {
		return 0
	}
	ipc, err := dev.IpcGet()
	if err != nil {
		return 0
	}
	var total uint64
	for _, line := range strings.Split(ipc, "\n") {
		if value, ok := strings.CutPrefix(line, "rx_bytes="); ok {
			if n, err := strconv.ParseUint(value, 10, 64); err == nil {
				total += n
			}
		} else if value, ok := strings.CutPrefix(line, "tx_bytes="); ok {
			if n, err := strconv.ParseUint(value, 10, 64); err == nil {
				total += n
			}
		}
	}
	return total
}

// lx:end awg

func (e *Endpoint) Lookup(address netip.Addr) *device.Peer {
	allowedIPs := e.loadAllowedIPs() // lx: issue #75 — one snapshot; upstream reads e.allowedIPs twice
	if allowedIPs == nil {
		return nil
	}
	return allowedIPs.LookupFromPacket(netip.Addr{}, address, nil)
}

func (e *Endpoint) BindUpdate() error {
	// lx: SPEC 071 — pauseOpAccess stands in for upstream's stateAccess.
	e.pauseOpAccess.Lock()
	defer e.pauseOpAccess.Unlock()
	wgDevice := e.loadDevice() // lx: issue #75 — one snapshot; upstream reads e.device twice
	if wgDevice == nil || e.pause != nil && e.pause.IsNetworkPaused() {
		return nil
	}
	// lx: SPEC 020/030 — a suspended or quiescing device is not brought up here;
	// its owner wakes it (Resume) or keeps it down.
	if e.resumeErr.Load() != nil && !e.suspended.Load() && !e.quiesced.Load() {
		return e.upLocked()
	}
	return wgDevice.BindUpdate()
}

// lx: SPEC 041 v2 — wake-nudge passthrough: rebind the device's socket now if
// its session is provably dead (see device.RebindIfSessionStale). Nil-safe
// over a torn-down endpoint (SPEC 020 level 3 releases the device).
func (e *Endpoint) RebindIfSessionStale() bool {
	wgDevice := e.loadDevice() // issue #75
	if wgDevice == nil {
		return false
	}
	return wgDevice.RebindIfSessionStale()
}

func (e *Endpoint) onPauseUpdated(event int) {
	// lx: SPEC 071 — the pause manager invokes callbacks while still holding
	// its own lock (sing service/pause), and Down()/Up() can block on device
	// mutexes for as long as a bind close takes (field dump: 54 minutes behind
	// a dead-detour dial). Blocking here therefore freezes pause/wake/network
	// delivery for the whole process. Detach: apply asynchronously with
	// latest-event-wins — pauseSeq stamps the event, and only the goroutine
	// carrying the newest stamp applies under pauseOpAccess, so out-of-order
	// scheduling cannot park the device in a stale state and a burst of
	// pause/wake flips coalesces to its final state.
	seq := e.pauseSeq.Add(1)
	go func() {
		e.pauseOpAccess.Lock()
		defer e.pauseOpAccess.Unlock()
		if e.pauseSeq.Load() != seq {
			return // superseded by a newer event (or invalidated by Close/Teardown)
		}
		e.applyPauseEvent(event)
	}()
}

// applyPauseEvent is the former synchronous body of onPauseUpdated. Runs only
// under pauseOpAccess (lx: SPEC 071).
func (e *Endpoint) applyPauseEvent(event int) {
	if e.pauseApplyHookForTest != nil {
		e.pauseApplyHookForTest(event)
		return
	}
	// lx: SPEC 020 level 3 — a torn-down endpoint has no device at all; the
	// callback is unregistered by Teardown, but a pause event already in flight
	// must not nil-deref.
	if e.device == nil {
		return
	}
	switch event {
	case pause.EventNetworkPause, pause.EventNetworkWake:
		// upstream cc022098f: apply the current pause state, not the event, so
		// a pause and a wake that race each other settle on the latest state.
		if e.pause.IsNetworkPaused() {
			e.device.Down()
			e.markSessionDown() // lx: SPEC 145
		} else {
			// lx: SPEC 020/007 — a suspended device (idle-suspend or AWG guard)
			// stays down through pause/wake cycles; the owning state machine
			// wakes it (resumeOnDial) or keeps it down (guard) on its own terms.
			if e.suspended.Load() {
				return
			}
			// lx: SPEC 030 — the box is closing: a wake after QuiesceForShutdown
			// must not reopen the socket the pre-pass released.
			if e.quiesced.Load() {
				return
			}
			e.markSessionUp() // lx: SPEC 145
			e.upLocked()
		}
	}
}

type peerConfig struct {
	destination     M.Socksaddr
	endpoint        netip.AddrPort
	publicKeyHex    string
	preSharedKeyHex string
	allowedIPs      []netip.Prefix
	keepalive       string // lx: awg — canonical spec, "" = off
	reserved        [3]uint8
}

func (c peerConfig) GenerateIpcLines() string {
	var ipcLines strings.Builder
	ipcLines.WriteString("\npublic_key=" + c.publicKeyHex)
	if c.endpoint.IsValid() {
		ipcLines.WriteString("\nendpoint=" + c.endpoint.String())
	}
	if c.preSharedKeyHex != "" {
		ipcLines.WriteString("\npreshared_key=" + c.preSharedKeyHex)
	}
	for _, allowedIP := range c.allowedIPs {
		ipcLines.WriteString("\nallowed_ip=" + allowedIP.String())
	}
	if c.keepalive != "" {
		ipcLines.WriteString("\npersistent_keepalive_interval=" + c.keepalive)
	}
	return ipcLines.String()
}
