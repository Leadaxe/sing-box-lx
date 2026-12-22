//go:build with_lx_command

package daemon

import (
	"context"
	"errors"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/common/lxtrace"
	"github.com/sagernet/sing-box/common/stun"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 139 §3.5 — StartSTUNTest through the router. With an empty
// outboundTag the STUN client writes into a packet pipe that enters the router
// as an ordinary UDP connection (inbound type lx-stun-test, destination the
// server as given), under a probe trace: the route, group, dial and deeper
// stages stream next to the upstream progress. A tag keeps the upstream path.

// stunTestInboundType marks the routed STUN test in the connection list
// (SPEC 139 §3.5, §5.8).
const stunTestInboundType = lxtrace.InboundTypeSTUNTest

// stunTestMaxRuntime is a safety cap, not a test timeout: upstream's STUN test
// has none, and its NAT type detection reads a missing reply as an answer
// (two failed round trips of 7×RTO each, RTO = 3×latency). A cap near the
// connection test's 15 s would cut a slow path short and report a stricter
// NAT type than the real one.
const stunTestMaxRuntime = 2 * time.Minute

// startSTUNTestLx handles StartSTUNTest when the request goes through the
// router; handled is false when the upstream path should run (a tag is set).
func (s *StartedService) startSTUNTestLx(instance *Instance, request *STUNTestRequest, stream grpc.ServerStreamingServer[STUNTestProgress]) (bool, error) {
	if request.OutboundTag != "" {
		return false, nil
	}
	if instance == nil || instance.router == nil {
		// The test never falls back to route.final (SPEC 139 §3.5).
		return true, status.Error(codes.Unavailable, "router not available")
	}
	select {
	case connectionTestSlots <- struct{}{}:
	default:
		return true, stream.Send(&STUNTestProgress{IsFinal: true, Error: errConnectionTestBusy.Error(), Routed: true})
	}
	return true, runGuardedStream(stream, func(stream *guardedStream[STUNTestProgress]) error {
		defer func() { <-connectionTestSlots }()
		test := &stunTest{
			instance:  instance,
			stream:    stream,
			dialDone:  make(chan struct{}),
			routeDone: make(chan struct{}),
		}
		return test.run(request.Server)
	})
}

// stunServerAddress parses the server as stun.Run does, so the routed
// destination is the address the client writes to; a domain stays a domain.
func stunServerAddress(server string) M.Socksaddr {
	if server == "" {
		server = stun.DefaultServer
	}
	address := M.ParseSocksaddr(server)
	if address.Port == 0 {
		address.Port = 3478
	}
	return address
}

type stunTest struct {
	instance *Instance
	stream   grpc.ServerStreamingServer[STUNTestProgress]
	tr       *lxtrace.Trace
	cancel   context.CancelFunc

	// the last upstream progress, repeated next to every stage (§3.5 "Stream")
	sendAccess   sync.Mutex
	sendFailed   bool
	phase        int32
	externalAddr string
	latencyMs    int32
	natMapping   int32
	natFiltering int32

	dialDone     chan struct{} // closed once the first-hop dial ended, OK or not
	dialDoneOnce sync.Once
	dialOK       atomic.Bool

	routeDone     chan struct{} // closed once the router reported the connection closed
	routeDoneOnce sync.Once
	routeAccess   sync.Mutex
	routeErr      error
}

func (t *stunTest) run(server string) error {
	streamCtx := t.stream.Context()
	timeoutCtx, cancelTimeout := context.WithTimeout(streamCtx, stunTestMaxRuntime)
	defer cancelTimeout()
	ctx, cancel := context.WithCancel(timeoutCtx)
	defer cancel()
	t.cancel = cancel

	destination := stunServerAddress(server)
	metadata, err := connectionTestMetadata(t.instance, nil, N.NetworkUDP)
	if err != nil {
		return t.sendFinal(&STUNTestProgress{IsFinal: true, Error: err.Error(), Routed: true})
	}
	metadata.InboundType = stunTestInboundType
	metadata.Destination = destination

	t.tr = lxtrace.New(lxtrace.Options{
		Probe:     true,
		Depth:     lxtrace.DepthHTTP, // the full path: nothing stops at the route decision
		Emit:      t.emit,
		Outbounds: t.instance.outboundManager, // the stream ctx carries no service registry
	})
	ctx = lxtrace.With(ctx, t.tr)

	client, pipeServer := newPacketPipe(metadata.Source)
	defer client.Close()
	go t.instance.router.RoutePacketConnectionEx(ctx, pipeServer, metadata, N.OnceClose(t.onRouteClosed))

	result, stunErr := stun.Run(stun.Options{
		Server:     server,
		Dialer:     &stunPipeDialer{conn: client},
		Context:    ctx,
		OnProgress: t.sendProgress,
	})
	if stunErr != nil && !t.dialOK.Load() {
		// The STUN timeout started with the first packet, while the route,
		// its lookups and the first-hop dial were still running: the outcome
		// of the path is the answer when it failed (§3.5 "Errors").
		t.waitRoute(ctx)
	}

	t.routeAccess.Lock()
	routeErr := t.routeErr
	t.routeAccess.Unlock()
	refused := stunErr != nil && routeErr != nil && !t.dialOK.Load()
	if refused && !t.tr.RouteRecorded() {
		// A reject rule (or a missing outbound) returns before Routed runs.
		beginRefusedRoute(ctx, destination, metadata).End(routeErr)
	}

	var cause error
	switch {
	case errors.Is(timeoutCtx.Err(), context.DeadlineExceeded):
		cause = errConnectionTestTimeout
	case stunErr != nil && !refused:
		cause = stunErr // a stage still open when STUN gave up ends with its error
	}
	summary := t.tr.Finish(cause)
	client.Close()
	cancel()

	if streamCtx.Err() != nil {
		return nil // the client closed the stream: nothing is sent
	}
	t.sendAccess.Lock()
	failed := t.sendFailed
	t.sendAccess.Unlock()
	if failed {
		return nil
	}
	// The emitter has stopped; stage ends it could not queue go out before
	// the final message.
	for _, snapshot := range summary.Dropped {
		t.sendStage(snapshot)
	}

	var final *STUNTestProgress
	if stunErr != nil {
		final = &STUNTestProgress{IsFinal: true, Error: stunErr.Error(), RootCause: summary.RootCause}
		if refused {
			final.Error = routeErr.Error()
		}
	} else {
		final = NewSTUNTestResult(result) // the path was completed: rootCause 0
	}
	final.Routed = true
	final.StagesTruncated = summary.Truncated
	err = t.sendFinal(final)
	t.waitRouteClosed()
	return err
}

// waitRoute waits for the outcome of the path: the router closing the
// connection (a refusal) or the end of the first-hop dial. A failed dial is
// followed by the router's onClose, which carries the error. The wait is
// bounded by the connection test's default timeout, not by the safety cap.
func (t *stunTest) waitRoute(ctx context.Context) {
	limit := time.NewTimer(connectionTestDefaultTimeout)
	defer limit.Stop()
	select {
	case <-limit.C: // a dial that still hangs: the STUN error stands
	case <-t.routeDone:
	case <-t.dialDone:
		if t.dialOK.Load() {
			return
		}
		select {
		case <-t.routeDone:
		case <-time.After(time.Second):
		case <-ctx.Done():
		}
	case <-ctx.Done():
	}
}

// waitRouteClosed lets the router's goroutines unwind after the pipe closed,
// so the test does not outlive its connection.
func (t *stunTest) waitRouteClosed() {
	select {
	case <-t.routeDone:
	case <-time.After(2 * time.Second):
	}
}

func (t *stunTest) onRouteClosed(err error) {
	t.routeAccess.Lock()
	t.routeErr = err
	t.routeAccess.Unlock()
	t.routeDoneOnce.Do(func() { close(t.routeDone) })
}

// sendProgress is the upstream OnProgress: it remembers the fields a stage
// message repeats.
func (t *stunTest) sendProgress(progress stun.Progress) {
	message := NewSTUNTestProgress(progress)
	message.Routed = true
	t.sendAccess.Lock()
	defer t.sendAccess.Unlock()
	t.phase = message.Phase
	t.externalAddr = message.ExternalAddr
	t.latencyMs = message.LatencyMs
	t.natMapping = message.NatMapping
	t.natFiltering = message.NatFiltering
	t.sendLocked(message)
}

// emit receives every stage snapshot from the trace's emitter goroutine.
func (t *stunTest) emit(snapshot lxtrace.StageSnapshot) {
	if snapshot.Kind == stageDial && snapshot.Parent == 0 && snapshot.Result != lxtrace.Running {
		if snapshot.Result == lxtrace.OK {
			t.dialOK.Store(true)
		}
		t.dialDoneOnce.Do(func() { close(t.dialDone) })
	}
	t.sendStage(snapshot)
}

// sendStage sends a stage next to a repeat of the last progress fields, so a
// client that does not know the stage field sees a duplicate progress.
func (t *stunTest) sendStage(snapshot lxtrace.StageSnapshot) {
	t.sendAccess.Lock()
	defer t.sendAccess.Unlock()
	t.sendLocked(&STUNTestProgress{
		Phase:        t.phase,
		ExternalAddr: t.externalAddr,
		LatencyMs:    t.latencyMs,
		NatMapping:   t.natMapping,
		NatFiltering: t.natFiltering,
		Stage:        connectionTestStageToProto(snapshot),
		Routed:       true,
	})
}

func (t *stunTest) sendFinal(message *STUNTestProgress) error {
	t.sendAccess.Lock()
	defer t.sendAccess.Unlock()
	return t.stream.Send(message)
}

func (t *stunTest) sendLocked(message *STUNTestProgress) {
	if t.sendFailed {
		return
	}
	if err := t.stream.Send(message); err != nil {
		t.sendFailed = true
		if t.cancel != nil {
			t.cancel()
		}
	}
}

// stunPipeDialer hands stun.Run the client end of the pipe: the one socket of
// the test, opened once.
type stunPipeDialer struct {
	conn net.PacketConn
	used atomic.Bool
}

func (d *stunPipeDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, os.ErrInvalid
}

func (d *stunPipeDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	if d.used.Swap(true) {
		return nil, E.New("stun test: the packet pipe is already open")
	}
	return d.conn, nil
}
