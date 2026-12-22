//go:build with_lx_command

package daemon

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/common/lxtrace"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 139 §3.6 — StartNetworkQualityTest through the router. With an
// empty outboundTag every TCP connection of the test enters the router as an
// ordinary one over a net.Pipe (inbound type lx-nq-test, destination as the
// test dials it), under a probe trace without stages: rules, groups and
// detours decide for each connection, and the rule counters do not count it.
// A tag keeps the upstream path.

// networkQualityTestInboundType marks the routed quality test in the
// connection list (SPEC 139 §3.6, §5.8).
const networkQualityTestInboundType = lxtrace.InboundTypeNetworkQualityTest

// networkQualityRefusalWait bounds how long a broken pipe waits for the
// router's reason: the router closes the pipe before it reports why.
const networkQualityRefusalWait = 200 * time.Millisecond

// networkQualityCloseWait bounds how long the end of the test waits for the
// router to unwind the connections it still holds.
const networkQualityCloseWait = 2 * time.Second

// networkQualityTestSlot lets one routed quality test run at a time: two
// tests share the channel and understate each other's speed (SPEC 139 §3.6).
var networkQualityTestSlot = make(chan struct{}, 1)

var errNetworkQualityHTTP3 = errors.New("http3 through the router is not supported, pass an outbound tag")

// guardNetworkQualityTestLx runs the test through the router on a guarded stream (see
// runGuardedStream): the call comes back here with that stream and goes on as upstream.
// With a tag the test holds no slot and handled is false.
func (s *StartedService) guardNetworkQualityTestLx(request *NetworkQualityTestRequest, stream grpc.ServerStreamingServer[NetworkQualityTestProgress]) (handled bool, err error) {
	if _, isGuarded := stream.(*guardedStream[NetworkQualityTestProgress]); isGuarded || request.OutboundTag != "" {
		return false, nil
	}
	return true, runGuardedStream(stream, func(stream *guardedStream[NetworkQualityTestProgress]) error {
		return s.StartNetworkQualityTest(request, stream)
	})
}

// networkQualityDialerLx returns the dialer StartNetworkQualityTest uses and
// the release of the test's limits. With a tag it returns upstream as is;
// done is true when the lx path already answered the request (no router,
// http3, busy) and err is what the handler returns.
func (s *StartedService) networkQualityDialerLx(instance *Instance, request *NetworkQualityTestRequest, stream grpc.ServerStreamingServer[NetworkQualityTestProgress], upstream dialer.ResolveDialer) (dialer.ResolveDialer, func(), bool, error) {
	if request.OutboundTag != "" {
		return upstream, func() {}, false, nil
	}
	if instance == nil || instance.router == nil {
		// The test never falls back to route.final (SPEC 139 §3.6).
		return nil, nil, true, status.Error(codes.Unavailable, "router not available")
	}
	if request.Http3 {
		return nil, nil, true, stream.Send(&NetworkQualityTestProgress{IsFinal: true, Error: errNetworkQualityHTTP3.Error()})
	}
	select {
	case networkQualityTestSlot <- struct{}{}:
	default:
		return nil, nil, true, stream.Send(&NetworkQualityTestProgress{IsFinal: true, Error: errConnectionTestBusy.Error()})
	}
	select {
	case connectionTestSlots <- struct{}{}:
	default:
		<-networkQualityTestSlot
		return nil, nil, true, stream.Send(&NetworkQualityTestProgress{IsFinal: true, Error: errConnectionTestBusy.Error()})
	}
	ctx, cancel := context.WithCancel(stream.Context())
	routerDialer := &networkQualityRouterDialer{
		instance: instance,
		ctx:      ctx,
		routes:   make(map[*networkQualityPipeConn]struct{}),
	}
	release := func() {
		cancel()
		routerDialer.closeAll()
		<-connectionTestSlots
		<-networkQualityTestSlot
	}
	return routerDialer, release, false, nil
}

// networkQualityRouterDialer brings each TCP connection of the test into the
// router. The route lives on the test ctx, not on the dial ctx of net/http,
// which ends with the dial.
type networkQualityRouterDialer struct {
	instance *Instance
	ctx      context.Context

	access sync.Mutex
	closed bool
	routes map[*networkQualityPipeConn]struct{} // connections the router has not closed yet
}

func (d *networkQualityRouterDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	if N.NetworkName(network) != N.NetworkTCP {
		return nil, E.New("network quality test through the router: ", network, " is not supported")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	metadata, err := connectionTestMetadata(d.instance, nil, N.NetworkTCP)
	if err != nil {
		return nil, err
	}
	metadata.InboundType = networkQualityTestInboundType
	metadata.Destination = destination // a domain stays a domain: the router resolves it by its rules

	clientConn, serverConn := net.Pipe()
	conn := &networkQualityPipeConn{Conn: clientConn, dialer: d, routeDone: make(chan struct{})}
	d.access.Lock()
	if d.closed {
		d.access.Unlock()
		clientConn.Close()
		serverConn.Close()
		return nil, net.ErrClosed
	}
	d.routes[conn] = struct{}{}
	d.access.Unlock()

	// One trace per connection: a probe (the rule counters skip a traced
	// connection, groups change no state) with no emitter, so no stage is
	// streamed and the stage cap of one connection never hides another.
	routeCtx := lxtrace.With(d.ctx, lxtrace.New(lxtrace.Options{
		Probe:     true,
		Depth:     lxtrace.DepthHTTP,
		Outbounds: d.instance.outboundManager, // the stream ctx carries no service registry
	}))
	go d.instance.router.RouteConnectionEx(routeCtx, serverConn, metadata, N.OnceClose(conn.onRouteClosed))
	return conn, nil
}

func (d *networkQualityRouterDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, E.New("network quality test through the router: udp is not supported")
}

func (d *networkQualityRouterDialer) QueryOptions() adapter.DNSQueryOptions {
	return adapter.DNSQueryOptions{}
}

// closeAll closes the connections the router still holds and gives it a
// moment to unwind them, so the test does not outlive its connections.
func (d *networkQualityRouterDialer) closeAll() {
	d.access.Lock()
	d.closed = true
	conns := make([]*networkQualityPipeConn, 0, len(d.routes))
	for conn := range d.routes {
		conns = append(conns, conn)
	}
	d.access.Unlock()
	deadline := time.NewTimer(networkQualityCloseWait)
	defer deadline.Stop()
	for _, conn := range conns {
		conn.Close()
	}
	for _, conn := range conns {
		select {
		case <-conn.routeDone:
		case <-deadline.C:
			return
		}
	}
}

// networkQualityPipeConn is the client end of a routed connection. The router
// refuses a connection (reject rule, missing outbound, failed first hop) after
// the HTTP client already holds the pipe; a pipe closed by such a refusal
// reads and writes the router's reason instead of a bare EOF, so the reason
// reaches the upstream error of the test.
type networkQualityPipeConn struct {
	net.Conn
	dialer *networkQualityRouterDialer

	received      atomic.Bool // data came back: the path was up
	closedLocally atomic.Bool

	routeDone chan struct{}
	access    sync.Mutex
	routeErr  error
}

func (c *networkQualityPipeConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if n > 0 {
		c.received.Store(true)
	}
	if err != nil {
		err = c.refusal(err)
	}
	return n, err
}

func (c *networkQualityPipeConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	if err != nil {
		err = c.refusal(err)
	}
	return n, err
}

func (c *networkQualityPipeConn) Close() error {
	c.closedLocally.Store(true)
	return c.Conn.Close()
}

func (c *networkQualityPipeConn) onRouteClosed(err error) {
	c.access.Lock()
	c.routeErr = err
	c.access.Unlock()
	close(c.routeDone)
	c.dialer.access.Lock()
	delete(c.dialer.routes, c)
	c.dialer.access.Unlock()
}

// refusal returns the router's reason for a pipe the router closed before any
// data came back; any other error is returned as is.
func (c *networkQualityPipeConn) refusal(err error) error {
	if c.received.Load() || c.closedLocally.Load() || !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrClosedPipe) {
		return err
	}
	wait := time.NewTimer(networkQualityRefusalWait)
	defer wait.Stop()
	select {
	case <-c.routeDone:
	case <-wait.C:
	}
	c.access.Lock()
	routeErr := c.routeErr
	c.access.Unlock()
	if routeErr == nil || c.closedLocally.Load() {
		return err
	}
	return routeErr
}
