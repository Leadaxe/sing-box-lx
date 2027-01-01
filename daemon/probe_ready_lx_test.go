//go:build with_lx_command

package daemon

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// SPEC 015 §3.8 — a measurement of one node waits for its tunnel. The tunnels and
// the reference manager are stand-ins; the live ones are in
// probe_ready_live_lx_test.go.

type waitedEndpoint struct {
	probeEndpoint
	kind     string
	deps     []string
	disabled bool
	wait     func(ctx context.Context) error
	reason   string
	waits    atomic.Int32
}

func (e *waitedEndpoint) Type() string               { return e.kind }
func (e *waitedEndpoint) Dependencies() []string     { return e.deps }
func (e *waitedEndpoint) SetEnabled(bool) error      { return nil }
func (e *waitedEndpoint) Enabled() bool              { return !e.disabled }
func (e *waitedEndpoint) EndpointDownReason() string { return e.reason }

func (e *waitedEndpoint) WaitEndpointUp(ctx context.Context) error {
	e.waits.Add(1)
	if e.disabled {
		return errors.New("switched off")
	}
	return e.wait(ctx)
}

type countingHolder struct {
	access sync.Mutex
	held   []string
	active int
}

func (h *countingHolder) HoldEndpoints(_ context.Context, endpoints []adapter.Endpoint) (func(), error) {
	h.access.Lock()
	defer h.access.Unlock()
	h.held = nil
	for _, node := range endpoints {
		h.held = append(h.held, node.Tag())
	}
	h.active++
	return sync.OnceFunc(func() {
		h.access.Lock()
		h.active--
		h.access.Unlock()
	}), nil
}

func newWaitService(holder adapter.EndpointHolder, nodes ...*waitedEndpoint) *StartedService {
	started := newProbeService(&probeDialer{})
	started.instance.ctx = service.ContextWith(context.Background(), holder)
	endpoints := make(map[string]adapter.Outbound)
	for _, node := range nodes {
		node.dialer = &probeDialer{}
		if node.kind == "" {
			node.kind = "tunnel"
		}
		endpoints[node.tag] = node
	}
	started.instance.outboundManager = &probeOutboundManager{byTag: endpoints}
	return started
}

func upAfter(delay time.Duration) func(context.Context) error {
	return func(ctx context.Context) error {
		select {
		case <-time.After(delay):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func neverUp(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func probeTarget(t *testing.T) string {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(target.Close)
	return target.URL
}

// The wait is outside the measured time, and the nodes are held until the end of the call.
func TestProbeReady_waitIsNotMeasured(t *testing.T) {
	const wait = 700 * time.Millisecond
	link := probeTarget(t)
	holder := &countingHolder{}
	upper := &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "upper"}, deps: []string{"lower"}, wait: upAfter(wait)}
	lower := &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "lower"}, wait: func(context.Context) error {
		if upper.waits.Load() != 0 {
			return errors.New("the upper node was waited for first")
		}
		return nil
	}}
	started := newWaitService(holder, upper, lower)

	response, err := started.URLTestOutbound(t.Context(), &URLTestOutboundRequest{OutboundTag: "upper", Link: link, Timeout: 10000})
	require.NoError(t, err)
	require.Empty(t, response.Error)
	require.Less(t, response.Delay, uint32(wait.Milliseconds()))
	require.Equal(t, []string{"lower", "upper"}, holder.held)
	require.Zero(t, holder.active)

	upper.waits.Store(0)
	fetched, err := started.GetURLViaOutbound(t.Context(), &GetURLViaOutboundRequest{OutboundTag: "upper", Link: link, Timeout: 10000})
	require.NoError(t, err)
	require.Empty(t, fetched.Error)
	require.Less(t, fetched.ElapsedMs, uint32(wait.Milliseconds()))
	require.Zero(t, holder.active)
}

// A dead node answers at the deadline with its own words, a node below it is named.
func TestProbeReady_deadline(t *testing.T) {
	link := probeTarget(t)
	holder := &countingHolder{}
	upper := &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "upper"}, deps: []string{"dead"}, wait: upAfter(0)}
	dead := &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "dead"}, wait: neverUp, reason: "connection refused"}
	started := newWaitService(holder, upper, dead)
	for tag, want := range map[string]string{
		"dead":  "endpoint is not ready yet: connection refused",
		"upper": "endpoint/tunnel[dead]: endpoint is not ready yet: connection refused",
	} {
		begin := time.Now()
		response, err := started.URLTestOutbound(t.Context(), &URLTestOutboundRequest{OutboundTag: tag, Link: link, Timeout: 300})
		require.NoError(t, err)
		require.Equal(t, want, response.Error)
		require.InDelta(t, 300, time.Since(begin).Milliseconds(), 250)
		fetched, err := started.GetURLViaOutbound(t.Context(), &GetURLViaOutboundRequest{OutboundTag: tag, Link: link, Timeout: 300})
		require.NoError(t, err)
		require.Equal(t, want, fetched.Error)
	}
	require.Zero(t, holder.active)
	require.Zero(t, upper.waits.Load())
}

// Without a timeout of the caller the wait has one of its own, also under a deadline of
// the gRPC call: that one takes the answer with the reason away.
func TestProbeReady_defaultLimit(t *testing.T) {
	var limit time.Duration
	node := &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "node"}, wait: func(ctx context.Context) error {
		deadline, _ := ctx.Deadline()
		limit = time.Until(deadline)
		return nil
	}}
	started := newWaitService(&countingHolder{}, node)
	link := probeTarget(t)
	call, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	for _, ctx := range []context.Context{t.Context(), call} {
		limit = 0
		response, err := started.URLTestOutbound(ctx, &URLTestOutboundRequest{OutboundTag: "node", Link: link})
		require.NoError(t, err)
		require.Empty(t, response.Error)
		require.InDelta(t, C.TCPTimeout.Seconds(), limit.Seconds(), 1)
		limit = 0
		fetched, err := started.GetURLViaOutbound(ctx, &GetURLViaOutboundRequest{OutboundTag: "node", Link: link})
		require.NoError(t, err)
		require.Empty(t, fetched.Error)
		require.InDelta(t, C.TCPTimeout.Seconds(), limit.Seconds(), 1)
	}
}

// A switched-off node and a refusal for good answer at once, over a dead node below too.
func TestProbeReady_refusedAtOnce(t *testing.T) {
	link := probeTarget(t)
	dead := &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "dead"}, wait: neverUp}
	off := &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "off"}, deps: []string{"dead"}, disabled: true}
	refused := &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "refused"}, wait: func(context.Context) error { return errors.New("key rejected") }}
	holder := &countingHolder{}
	started := newWaitService(holder, dead, off, refused)
	for tag, want := range map[string]string{"off": "switched off", "refused": "key rejected"} {
		begin := time.Now()
		response, err := started.URLTestOutbound(t.Context(), &URLTestOutboundRequest{OutboundTag: tag, Link: link, Timeout: 10000})
		require.NoError(t, err)
		require.Equal(t, want, response.Error)
		require.Less(t, time.Since(begin), 5*time.Second)
	}
	require.Zero(t, holder.active)
}

// The end of the call ends the wait and gives the node back.
func TestProbeReady_canceled(t *testing.T) {
	holder := &countingHolder{}
	started := newWaitService(holder, &waitedEndpoint{probeEndpoint: probeEndpoint{tag: "dead"}, wait: neverUp, reason: "connection refused"})
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(100*time.Millisecond, cancel)
	begin := time.Now()
	response, err := started.URLTestOutbound(ctx, &URLTestOutboundRequest{OutboundTag: "dead", Link: probeTarget(t), Timeout: 10000})
	require.NoError(t, err)
	require.Equal(t, context.Canceled.Error(), response.Error)
	require.Less(t, time.Since(begin), 5*time.Second)
	require.Zero(t, holder.active)
}

// loginEndpoint is a VPN client that asks for a login while it is waited for.
type loginEndpoint struct {
	probeEndpoint
	access  sync.Mutex
	pending bool
	updated chan struct{}
}

func (e *loginEndpoint) WaitEndpointReady(ctx context.Context) error { return neverUp(ctx) }

func (e *loginEndpoint) StatusUpdated() <-chan struct{} {
	e.access.Lock()
	defer e.access.Unlock()
	return e.updated
}

func (e *loginEndpoint) VPNStatus() adapter.VPNStatus {
	e.access.Lock()
	defer e.access.Unlock()
	if e.pending {
		return adapter.VPNStatus{AuthChallenge: &adapter.VPNAuthChallenge{ID: "1"}}
	}
	return adapter.VPNStatus{LastError: "connection refused"}
}

func (e *loginEndpoint) ask() {
	e.access.Lock()
	defer e.access.Unlock()
	e.pending = true
	close(e.updated)
	e.updated = make(chan struct{})
}

// A VPN client that waits for a login will not come up by itself; one that does
// not is given the time of the call, and says what its last attempt ended with.
func TestProbeReady_vpn(t *testing.T) {
	node := &loginEndpoint{probeEndpoint: probeEndpoint{tag: "vpn", dialer: &probeDialer{}}, updated: make(chan struct{})}
	started := newWaitService(&countingHolder{})
	started.instance.outboundManager = &probeOutboundManager{byTag: map[string]adapter.Outbound{"vpn": node}}
	response, err := started.URLTestOutbound(t.Context(), &URLTestOutboundRequest{OutboundTag: "vpn", Timeout: 200})
	require.NoError(t, err)
	require.Equal(t, "endpoint is not ready yet: connection refused", response.Error)

	time.AfterFunc(100*time.Millisecond, node.ask)
	begin := time.Now()
	response, err = started.URLTestOutbound(t.Context(), &URLTestOutboundRequest{OutboundTag: "vpn", Timeout: 10000})
	require.NoError(t, err)
	require.Equal(t, endpoint.ErrLoginRequired.Error(), response.Error)
	require.Less(t, time.Since(begin), 5*time.Second)
}
