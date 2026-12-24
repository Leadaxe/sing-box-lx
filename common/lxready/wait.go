// Package lxready is the bring-up window of a client endpoint whose tunnel
// comes up in the background (lx: SPEC 110 §15, H1–H6).
//
// The client endpoints of upstream — openvpn, openconnect, sstp, ikev2 —
// refuse a connection at once, without on_demand, until their tunnel is up.
// Their tunnel clients are external libraries: they give one wait for
// readiness that runs through failed attempts and do not tell a running
// attempt from a failed one. So a connection is not held by a time of its
// own, which would hang every connection to a dead server: the endpoint has
// one window, opened when it is first seen not ready after it was ready or
// started, and connections wait for the tunnel until the window ends. After
// that the refusal at once is back until the tunnel has been seen ready.
//
// The masque-client endpoint has finer rules of its own
// (protocol/masque/ready_wait_lx.go): its tunnel client is in the tree.
package lxready

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"weak"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
)

// Timeout is the length of a bring-up window: the wait of upstream's
// on_demand path. A variable for the tests.
var Timeout = C.TCPTimeout

// Held reports whether a dial with ctx waits for the tunnel. A delay
// measurement does not: the wait would end up in its record, and a urltest
// group rechecks a member that was not ready (SPEC 019, K1).
func Held(ctx context.Context) bool {
	return !urltest.IsMeasureLx(ctx)
}

// Window is the bring-up window of one endpoint.
type Window struct {
	// down is set while the endpoint has been seen not ready and not ready
	// again since; the path of a ready endpoint only loads it.
	down   atomic.Bool
	access sync.Mutex
	// end is when the window of the current not-ready period ends; it is in
	// the past once the window is over or closed.
	end time.Time
}

var windows sync.Map // weak.Pointer[T] of an endpoint -> *Window

// WindowOf returns the window of an endpoint. It lives as long as the
// endpoint: the endpoint structs are upstream's and get no field for it.
func WindowOf[T any](endpoint *T) *Window {
	key := weak.Make(endpoint)
	if window, loaded := windows.Load(key); loaded {
		return window.(*Window)
	}
	window, loaded := windows.LoadOrStore(key, &Window{})
	if !loaded {
		runtime.AddCleanup(endpoint, func(key weak.Pointer[T]) { windows.Delete(key) }, key)
	}
	return window.(*Window)
}

// Ready takes a dial that found the endpoint ready: the next time it is seen
// not ready, a new window opens.
func (w *Window) Ready() {
	if !w.down.Load() {
		return
	}
	w.access.Lock()
	w.down.Store(false)
	w.access.Unlock()
}

// Wait takes a dial that found the endpoint not ready. The first one of a
// not-ready period opens the window; a dial inside it waits until the endpoint
// accepts dials or the window ends, a dial after it does not wait.
//
// A nil result leaves the dial to the endpoint: it goes on if the tunnel is
// up and gets the endpoint's own refusal otherwise. The error is the end of
// ctx. A terminal error of the client, such as rejected credentials, or a
// closed client closes the window.
func (w *Window) Wait(ctx context.Context, endpoint adapter.EndpointReadyWaiter) error {
	now := time.Now()
	w.access.Lock()
	if !w.down.Load() {
		w.down.Store(true)
		w.end = now.Add(Timeout)
	}
	end := w.end
	w.access.Unlock()
	if !now.Before(end) {
		return nil
	}
	waitCtx, cancel := context.WithDeadline(ctx, end)
	err := endpoint.WaitEndpointReady(waitCtx)
	ended := waitCtx.Err() != nil
	cancel()
	switch {
	case err == nil:
		w.Ready()
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	case ended:
		return nil
	default:
		w.access.Lock()
		if w.down.Load() && w.end.Equal(end) {
			w.end = time.Time{}
		}
		w.access.Unlock()
		return nil
	}
}
