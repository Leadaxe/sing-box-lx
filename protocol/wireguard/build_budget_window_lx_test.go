package wireguard

// lx: SPEC 210 — the window between "the victim does not dial" and its sleep.

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// windowDialer is the detour of the victim to the shared lower node. It fails at
// once until it is let through.
type windowDialer struct {
	N.Dialer
	lower   *Endpoint
	pass    atomic.Bool
	entered chan struct{}
}

func (d *windowDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	if !d.pass.Load() {
		return nil, net.ErrClosed
	}
	select {
	case d.entered <- struct{}{}:
	default:
	}
	return d.lower.ListenPacket(ctx, destination)
}

// A dial of the lower node holds its lock and wants the only slot; the victim
// starts to dial its socket through the same lower node right after the look.
func TestBuildBudget_victimDialsAfterTheLook(t *testing.T) {
	countDeviceBuilds(t)
	budget := newTestBudgetOverflow(t, 1, nil, option.LXBuildOverflowWait)
	lower := makeLazyTestEndpoint(t, "lower", budget, nil)
	dialer := &windowDialer{lower: lower, entered: make(chan struct{}, 1)}
	victim := makeLazyTestEndpoint(t, "victim", budget, dialer)
	startLazy(t, lower)
	startLazy(t, victim)
	dialOnce(victim)
	prepareVictimSocket(t, victim)
	assertState(t, victim, adapter.EndpointStateUp)

	reached := make(chan struct{}, 1)
	evictionHook = func(w *Endpoint) {
		if w != victim {
			return
		}
		dialer.pass.Store(true)
		dialVictimSocket(victim)
		select {
		case <-dialer.entered:
			time.Sleep(100 * time.Millisecond) // to the lock of the lower node
		case <-time.After(1500 * time.Millisecond):
		}
		select {
		case reached <- struct{}{}:
		default:
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		dialOnce(lower)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the dial of the lower node and the dial of the victim wait for each other")
	}
	evictionHook = nil
	select {
	case <-reached:
	default:
		t.Fatal("the window was not reached")
	}
	assertState(t, lower, adapter.EndpointStateUp)
	assertState(t, victim, adapter.EndpointStateTornDown)
	_ = victim.Close()
	_ = lower.Close()
}

// prepareVictimSocket raises the device: the fake one does not do it itself. The
// receive loop dials every second from here on.
func prepareVictimSocket(t *testing.T, w *Endpoint) {
	if err := w.endpoint.Resume(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
}

func dialVictimSocket(*Endpoint) {}
