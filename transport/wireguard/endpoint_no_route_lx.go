package wireguard

// lx: SPEC 226, SPEC 227 — a network without a default route.
//
// The network manager pauses the network when there is no default route, and
// upstream keeps the device of an endpoint down meanwhile. A router or a server
// that serves a local network needs no default route: its peers are reachable all
// the same. So the pause does not touch the device, neither at the start nor
// later, and its timers run on. Where the platform reports the default interface
// (the applications of a phone) no default interface means no network, and
// upstream's rules hold: the device is down and waits for one.
//
// The device is told when the route is back. Upstream's Down and Up used to do
// two things on the way: they began the handshakes anew and forgot the sessions
// of the network before. NetworkReturned does both for the sessions that need it
// and leaves the peers of the local network theirs.

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
	"github.com/sagernet/wireguard-go/device"
)

// deviceContext is the context the device is built with. It settles whether the
// endpoint works without a default route, and then the timers of the device wait
// for the end of a device pause only.
func (e *Endpoint) deviceContext() context.Context {
	ctx := e.options.Context
	platform := service.FromContext[adapter.PlatformInterface](ctx)
	e.needsNoRoute.Store(platform == nil || !platform.UsePlatformDefaultInterfaceMonitor())
	manager := service.FromContext[pause.Manager](ctx)
	if manager == nil || !e.needsNoRoute.Load() {
		return ctx
	}
	return service.ContextWith[pause.Manager](service.ExtendContext(ctx), devicePause{manager, ctx})
}

// heldByPause reports whether a pause of the network keeps the device down.
func (e *Endpoint) heldByPause() bool {
	return e.pause != nil && e.pause.IsNetworkPaused() && !e.needsNoRoute.Load()
}

// staysUp takes a pause event of an endpoint that works without a default route.
// The end of the pause goes on to upstream's handler all the same: a socket that
// could not be opened without a route is opened by it.
func (e *Endpoint) staysUp(event int) bool {
	if !e.needsNoRoute.Load() {
		return false
	}
	if event == pause.EventNetworkWake {
		e.routeReturned.Store(true)
		return false
	}
	return true
}

// renewSessions follows a BindUpdate with the result err. The network manager
// resets the network right after the end of the pause.
func (e *Endpoint) renewSessions(wgDevice *device.Device, err error) error {
	if err == nil && e.routeReturned.Swap(false) {
		wgDevice.NetworkReturned()
	}
	return err
}

// devicePause is a pause manager whose WaitActive waits for the end of a device
// pause and not for a network.
type devicePause struct {
	pause.Manager
	ctx context.Context
}

func (p devicePause) WaitActive() {
	if !p.IsDevicePaused() {
		return
	}
	awake := make(chan struct{}, 1)
	callback := p.RegisterCallback(func(event int) {
		if event == pause.EventDeviceWake {
			select {
			case awake <- struct{}{}:
			default:
			}
		}
	})
	defer p.UnregisterCallback(callback)
	if !p.IsDevicePaused() {
		return
	}
	select {
	case <-awake:
	case <-p.ctx.Done():
	}
}

// noRouteErrorInterval is how often an error of one kind is logged while there
// is no default route.
const noRouteErrorInterval = time.Minute

// noRouteLogger is the logger of the device and of its detour socket. A peer
// beyond the lost route fails every datagram sent to it, and the device logs
// every failure. Without a default route one line a minute of each kind is enough.
type noRouteLogger struct {
	logger.ContextLogger
	endpoint *Endpoint
	access   sync.Mutex
	logged   map[string]time.Time
}

func (e *Endpoint) newNoRouteLogger() *noRouteLogger {
	return &noRouteLogger{ContextLogger: e.options.Logger, endpoint: e, logged: make(map[string]time.Time)}
}

// Error takes the errors of the detour socket.
func (l *noRouteLogger) Error(args ...any) {
	if l.pass("detour") {
		l.ContextLogger.Error(args...)
	}
}

// pass reports whether an error of this kind, for the device the format of its
// message, is logged now. The errors that are not of a send always are.
func (l *noRouteLogger) pass(kind string) bool {
	manager := service.FromContext[pause.Manager](l.endpoint.options.Context)
	if manager == nil || !manager.IsNetworkPaused() || !l.endpoint.needsNoRoute.Load() ||
		kind != "detour" && !strings.Contains(kind, "Failed to send") && !strings.Contains(kind, "Failed to resolve") {
		return true
	}
	l.access.Lock()
	defer l.access.Unlock()
	if time.Since(l.logged[kind]) < noRouteErrorInterval {
		return false
	}
	l.logged[kind] = time.Now()
	return true
}
