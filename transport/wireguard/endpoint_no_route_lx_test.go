//go:build with_gvisor

package wireguard

// lx: SPEC 227 — a device that stays up without a default route.

import (
	"context"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
)

// silentServer counts the handshake initiations and answers none.
type silentServer struct {
	net.PacketConn
	initiations atomic.Int32
}

func newSilentServer(t *testing.T) *silentServer {
	socket, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { socket.Close() })
	s := &silentServer{PacketConn: socket}
	go func() {
		buffer := make([]byte, 2048)
		for {
			count, _, readErr := socket.ReadFrom(buffer)
			if readErr != nil {
				return
			}
			if count == 148 && buffer[0] == 1 {
				s.initiations.Add(1)
			}
		}
	}()
	return s
}

func (s *silentServer) wait(count int32, within time.Duration) bool {
	for deadline := time.Now().Add(within); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if s.initiations.Load() >= count {
			return true
		}
	}
	return false
}

// newSilentPeerEndpoint starts an endpoint that sends its first handshake to the
// server at once.
func newSilentPeerEndpoint(t *testing.T, phone bool) (*Endpoint, *silentServer, pause.Manager) {
	ctx := pause.WithDefaultManager(context.Background())
	if phone {
		ctx = service.ContextWith[adapter.PlatformInterface](ctx, phonePlatform{})
	}
	endpointDialer, err := dialer.NewDefault(ctx, option.DialerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	server := newSilentServer(t)
	e := newUpTestEndpoint(t, ctx, endpointDialer, 0)
	t.Cleanup(func() { e.Close() })
	e.peers[0].endpoint = netip.MustParseAddrPort(server.LocalAddr().String())
	if err = e.Start(); err != nil {
		t.Fatal(err)
	}
	e.up.Wait()
	if !server.wait(1, 2*time.Second) {
		t.Fatal("no handshake after the start")
	}
	return e, server, pause.ManagerFromContext(ctx)
}

// beforeRetry is less than the retry timer of a handshake, pastRetry is more.
const (
	beforeRetry = 3 * time.Second
	pastRetry   = 7 * time.Second
)

// Without a default route a lost handshake is repeated by its timer. On a phone
// nothing is sent, and a sleeping device sends nothing anywhere.
func TestNoRoute_handshakeRepeated(t *testing.T) {
	for name, test := range map[string]struct {
		phone, asleep, repeated bool
	}{
		"router":        {repeated: true},
		"phone":         {phone: true},
		"router asleep": {asleep: true},
	} {
		t.Run(name, func(t *testing.T) {
			_, server, manager := newSilentPeerEndpoint(t, test.phone)
			manager.NetworkPause()
			if test.asleep {
				manager.DevicePause()
			}
			if repeated := server.wait(2, pastRetry); repeated != test.repeated {
				t.Fatalf("the handshake was repeated: %v", repeated)
			}
			if test.asleep {
				manager.DeviceWake() // and there is still no route
				if !server.wait(2, time.Second) {
					t.Fatal("the device is awake, and its timers wait for a route")
				}
			}
		})
	}
}

// The handshake starts anew with the reset that follows the return of the route,
// once.
func TestNoRoute_handshakeOnReturn(t *testing.T) {
	e, server, manager := newSilentPeerEndpoint(t, false)
	manager.NetworkPause()
	manager.NetworkWake()
	if err := e.BindUpdate(); err != nil {
		t.Fatal(err)
	}
	if !server.wait(2, beforeRetry) {
		t.Fatal("the handshake waits for its retry timer")
	}
	if err := e.BindUpdate(); err != nil {
		t.Fatal(err)
	}
	if server.wait(3, 500*time.Millisecond) {
		t.Fatal("a reset without a return of the route started a handshake")
	}
}

// A socket that could not be opened without a route is opened on its return.
func TestNoRoute_socketRefused(t *testing.T) {
	busy, err := net.ListenPacket("udp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	port := uint16(busy.LocalAddr().(*net.UDPAddr).Port)
	ctx := pause.WithDefaultManager(context.Background())
	manager := pause.ManagerFromContext(ctx)
	endpointDialer, err := dialer.NewDefault(ctx, option.DialerOptions{})
	if err != nil {
		t.Fatal(err)
	}
	manager.NetworkPause()
	e := newUpTestEndpoint(t, ctx, endpointDialer, port)
	defer e.Close()
	if err = e.Start(); err != nil {
		t.Fatal(err)
	}
	e.up.Wait()
	busy.Close()
	manager.NetworkWake()
	if !waitUDPPort(port, true, 5*time.Second) {
		t.Fatal("the route has come, the device is down")
	}
}

// A paused network does not end the wait for the device, and its end is not
// waited for.
func TestDevicePause_waitActive(t *testing.T) {
	ctx := pause.WithDefaultManager(context.Background())
	manager := pause.ManagerFromContext(ctx)
	waiter := devicePause{manager, ctx}
	manager.NetworkPause()
	within(t, time.Second, "the wait without a route", func() error { waiter.WaitActive(); return nil })

	manager.DevicePause()
	done := make(chan struct{})
	go func() {
		waiter.WaitActive()
		close(done)
	}()
	manager.NetworkWake()
	manager.NetworkPause()
	select {
	case <-done:
		t.Fatal("the device sleeps, the wait is over")
	case <-time.After(200 * time.Millisecond):
	}
	manager.DeviceWake()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the device is awake, the wait goes on")
	}
}

type countingLogger struct {
	logger.ContextLogger
	errors int
}

func (l *countingLogger) Error(...any) { l.errors++ }

// Without a route a kind of a send error is logged once a minute, every other
// error always. With a route nothing is held back.
func TestNoRoute_errorsInLog(t *testing.T) {
	ctx := pause.WithDefaultManager(context.Background())
	manager := pause.ManagerFromContext(ctx)
	counting := &countingLogger{ContextLogger: logger.NOP()}
	e := &Endpoint{options: EndpointOptions{Context: ctx, Logger: counting}}
	e.deviceContext()
	l := e.newNoRouteLogger()
	const data, bind = "%v - Failed to send data packets: %v", "Unable to update bind: %v"
	passed := func(format string) (count int) {
		for range 10 {
			if l.pass(format) {
				count++
			}
		}
		return
	}
	if count := passed(data); count != 10 {
		t.Fatalf("with a route: %d of 10", count)
	}
	manager.NetworkPause()
	if count := passed(data); count != 1 {
		t.Fatalf("without a route: %d", count)
	}
	if count := passed(bind); count != 10 {
		t.Fatalf("an error that is not of a send: %d of 10", count)
	}
	for range 10 {
		l.Error("connect to server")
	}
	if counting.errors != 1 {
		t.Fatalf("errors of the detour: %d", counting.errors)
	}
}
