//go:build with_gvisor

package wireguard

// lx: the first Up of a device runs off the start path (endpoint_up_lx.go).

import (
	"context"
	"net"
	"net/netip"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

func newUpTestEndpoint(t *testing.T, ctx context.Context, endpointDialer N.Dialer, listenPort uint16) *Endpoint {
	t.Helper()
	t.Cleanup(SetNewDeviceFnForTest(func(DeviceOptions) (Device, error) { return newFakeDevice(), nil }))
	e, err := NewEndpoint(EndpointOptions{
		Context:    ctx,
		Logger:     logger.NOP(),
		Dialer:     endpointDialer,
		Name:       "wg-up",
		MTU:        1408,
		ListenPort: listenPort,
		Address:    []netip.Prefix{netip.MustParsePrefix("10.0.0.2/32")},
		PrivateKey: "iOx8sYFBnQjKMkTfTBaLZ5+DEHU4S3vzcSLp+HDaOWc=",
		Peers: []PeerOptions{{
			Endpoint:   M.ParseSocksaddr("127.0.0.1:9"),
			PublicKey:  "eBpqZlJmSVBGNW9BOEZ4S3lRZTNQd0RhbWFnZTBTNTA=",
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")},
		}},
		LazyDevice: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// The first handshake goes out of Up itself.
	e.peers[0].keepalive = "25"
	if err = e.Rebuild(); err != nil {
		t.Fatal(err)
	}
	return e
}

func within(t *testing.T, limit time.Duration, what string, run func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- run() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case <-time.After(limit):
		t.Fatalf("%s did not return within %s", what, limit)
	}
}

// hangingDialer is a detour that never answers.
type hangingDialer struct {
	entered chan struct{}
}

func (d hangingDialer) DialContext(ctx context.Context, _ string, destination M.Socksaddr) (net.Conn, error) {
	return nil, net.ErrClosed
}

func (d hangingDialer) ListenPacket(ctx context.Context, _ M.Socksaddr) (net.PacketConn, error) {
	select {
	case d.entered <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

// Start does not wait for the dial of the detour; Close and Teardown end it and
// wait for the Up.
func TestBringUp_closeMidway(t *testing.T) {
	for name, stop := range map[string]func(e *Endpoint) error{
		"close":    (*Endpoint).Close,
		"teardown": func(e *Endpoint) error { e.Teardown(); return nil },
	} {
		t.Run(name, func(t *testing.T) {
			detour := hangingDialer{entered: make(chan struct{}, 1)}
			e := newUpTestEndpoint(t, context.Background(), detour, 0)
			within(t, 2*time.Second, "start", e.Start)
			select {
			case <-detour.entered:
			case <-time.After(5 * time.Second):
				t.Fatal("the device never came up")
			}
			within(t, 8*time.Second, name, func() error { return stop(e) })
			within(t, time.Second, "the wait for the up", func() error { e.up.Wait(); return nil })
			if e.loadDevice() != nil {
				t.Fatal("the device is still there")
			}
			_ = e.Close()
		})
	}
}

// A busy listen_port leaves the node down and the start goes on.
func TestBringUp_busyPort(t *testing.T) {
	busy, err := net.ListenPacket("udp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer busy.Close()
	endpointDialer, err := dialer.NewDefault(context.Background(), option.DialerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	e := newUpTestEndpoint(t, context.Background(), endpointDialer, uint16(busy.LocalAddr().(*net.UDPAddr).Port))
	within(t, 2*time.Second, "start", e.Start)
	within(t, 5*time.Second, "the up", func() error { e.up.Wait(); return nil })
	within(t, 5*time.Second, "close", e.Close)
}

// phonePlatform reports the default interface itself, as an application does.
type phonePlatform struct{ adapter.PlatformInterface }

func (phonePlatform) UsePlatformDefaultInterfaceMonitor() bool { return true }

// SPEC 226, SPEC 227 — without a default route the device is up at once: a server
// and a client of a local network need none, and so does one over a detour. A
// route that comes and goes does not touch the socket.
func TestBringUp_noDefaultRoute(t *testing.T) {
	ctx := pause.WithDefaultManager(context.Background())
	manager := pause.ManagerFromContext(ctx)
	endpointDialer, err := dialer.NewDefault(ctx, option.DialerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	manager.NetworkPause()
	port := freeUDPPort(t)
	e := newUpTestEndpoint(t, ctx, endpointDialer, port)
	defer e.Close()
	if err = e.Start(); err != nil {
		t.Fatal(err)
	}
	e.up.Wait()
	if !udpPortHeld(port) {
		t.Fatal("the device waits for a default route")
	}
	e.Teardown()
	if err = e.Rebuild(); err != nil {
		t.Fatal(err)
	}
	if err = e.Start(); err != nil {
		t.Fatal(err)
	}
	e.up.Wait()
	if !udpPortHeld(port) {
		t.Fatal("the rebuilt device waits for a default route")
	}
	for _, event := range []func(){manager.NetworkWake, manager.NetworkPause, manager.NetworkWake, manager.NetworkPause} {
		event()
		if waitUDPPort(port, false, 300*time.Millisecond) {
			t.Fatal("the default route came or went, and the device is down")
		}
	}

	detour := hangingDialer{entered: make(chan struct{}, 1)}
	client := newUpTestEndpoint(t, ctx, detour, 0)
	defer client.Close()
	if err = client.Start(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-detour.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("a client over a detour waits for a default route")
	}
}

// countingDialer counts the sockets opened through it.
type countingDialer struct {
	N.Dialer
	opened *atomic.Int32
}

func (d countingDialer) UDPListenerControl() (control.Func, bool) {
	return func(string, string, syscall.RawConn) error {
		d.opened.Add(1)
		return nil
	}, false
}

// SPEC 226, SPEC 227 — a reset of the network reopens the socket of a device that
// is up without a default route. On a phone the pause holds the device down.
func TestBindUpdate_noDefaultRoute(t *testing.T) {
	for name, phone := range map[string]bool{"router": false, "phone": true} {
		t.Run(name, func(t *testing.T) {
			ctx := pause.WithDefaultManager(context.Background())
			if phone {
				ctx = service.ContextWith[adapter.PlatformInterface](ctx, phonePlatform{})
			}
			manager := pause.ManagerFromContext(ctx)
			manager.NetworkPause()
			var opened atomic.Int32
			port := freeUDPPort(t)
			e := newUpTestEndpoint(t, ctx, countingDialer{N.SystemDialer, &opened}, port)
			defer e.Close()
			if err := e.Start(); err != nil {
				t.Fatal(err)
			}
			e.up.Wait()
			before := opened.Load()
			if up := before > 0; up == phone {
				t.Fatalf("the device is up after the start: %v", up)
			}
			if err := e.BindUpdate(); err != nil {
				t.Fatal(err)
			}
			if reopened := opened.Load() > before; reopened == phone {
				t.Fatalf("the socket was reopened: %v", reopened)
			}

			manager.NetworkWake()
			if !waitUDPPort(port, true, 5*time.Second) {
				t.Fatal("the route has come, the device is down")
			}
			manager.NetworkPause()
			if down := waitUDPPort(port, false, time.Second); down != phone {
				t.Fatalf("the route is gone, the device is down: %v", down)
			}
			before = opened.Load()
			if err := e.BindUpdate(); err != nil {
				t.Fatal(err)
			}
			if reopened := opened.Load() > before; reopened == phone {
				t.Fatalf("the socket was reopened after the loss of the route: %v", reopened)
			}
		})
	}
}

// On the paused network of a phone the device waits for the wake; after the
// shutdown pre-pass it stays down.
func TestBringUp_pausedAndQuiesced(t *testing.T) {
	ctx := service.ContextWith[adapter.PlatformInterface](pause.WithDefaultManager(context.Background()), phonePlatform{})
	manager := pause.ManagerFromContext(ctx)
	endpointDialer, err := dialer.NewDefault(ctx, option.DialerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	manager.NetworkPause()
	port := freeUDPPort(t)
	e := newUpTestEndpoint(t, ctx, endpointDialer, port)
	defer e.Close()
	if err = e.Start(); err != nil {
		t.Fatal(err)
	}
	e.up.Wait()
	if udpPortHeld(port) {
		t.Fatal("the device came up on a paused network")
	}
	manager.NetworkWake()
	if !waitUDPPort(port, true, 5*time.Second) {
		t.Fatal("the network wake did not bring the device up")
	}

	port = freeUDPPort(t)
	quiesced := newUpTestEndpoint(t, context.Background(), endpointDialer, port)
	defer quiesced.Close()
	quiesced.QuiesceForShutdown()
	if err = quiesced.Start(); err != nil {
		t.Fatal(err)
	}
	quiesced.up.Wait()
	if udpPortHeld(port) {
		t.Fatal("the device came up after the shutdown pre-pass")
	}
}
