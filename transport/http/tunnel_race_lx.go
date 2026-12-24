package http

import (
	"context"
	"errors"
	"net"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 110 §15, G12 — HTTP/2 starts next to an HTTP/3 that has not opened
// the tunnel within the wait, and the first answer wins. Upstream drops HTTP/3
// at the end of the wait; on a lossy network its answer is often a second away.
// Only the openings of a caller that asks for it race (WithTunnelRaceLx).

// ErrTunnelRaceLostLx is the cause of the context of a version whose tunnel is
// not needed any more: the other one has answered first, or, for HTTP/3, the
// attempt has ended after its wait.
var ErrTunnelRaceLostLx = E.New("another HTTP version was faster")

type tunnelRaceKeyLx struct{}

// tunnelRaceLx names its client: through a detour the context of an opening
// reaches other HTTP clients.
type tunnelRaceLx struct {
	owner *Client
	delay time.Duration
	lower func(ctx context.Context, open func(ctx context.Context) error) error
	// lowerOnly marks the opening of the versions below HTTP/3.
	lowerOnly bool
}

// WithTunnelRaceLx lets the versions race in the tunnels this client opens
// with ctx: HTTP/2 starts once HTTP/3 has run for delay, or for half of the time
// ctx has left when that is less. A non-nil lower runs
// the opening of the lower versions while HTTP/3 is running too; it may call
// open more than once. Without a fallback there is nothing to race.
func (c *Client) WithTunnelRaceLx(ctx context.Context, delay time.Duration, lower func(ctx context.Context, open func(ctx context.Context) error) error) context.Context {
	if c.http3 == nil || c.disableVersionFallback || delay <= 0 {
		return ctx
	}
	return context.WithValue(ctx, tunnelRaceKeyLx{}, tunnelRaceLx{owner: c, delay: delay, lower: lower})
}

func (c *Client) tunnelRaceLx(ctx context.Context) (race tunnelRaceLx, isSet bool) {
	race, isSet = ctx.Value(tunnelRaceKeyLx{}).(tunnelRaceLx)
	return race, isSet && race.owner == c
}

func (c *Client) racesHTTP3Lx(ctx context.Context) bool {
	race, isSet := c.tunnelRaceLx(ctx)
	return isSet && !race.lowerOnly && c.http3Available() && !c.http3ExtendedConnectUnsupported.Load()
}

func (c *Client) skipsHTTP3Lx(ctx context.Context) bool {
	race, isSet := c.tunnelRaceLx(ctx)
	return isSet && race.lowerOnly
}

type tunnelLegLx struct {
	conn   net.Conn
	stream DatagramStream
	err    error
}

// dropTunnelLegLx closes what a cancelled version has still opened, and the
// connection it leaves without streams.
func dropTunnelLegLx(done <-chan tunnelLegLx, closeIdle func()) {
	leg := <-done
	if leg.conn != nil {
		leg.conn.Close()
	}
	if leg.stream != nil {
		leg.stream.Close()
	}
	closeIdle()
}

func (c *Client) openTunnelRaceLx(ctx context.Context, request *ClientTunnelRequest) (net.Conn, DatagramStream, error) {
	race, _ := c.tunnelRaceLx(ctx)
	limit := handshakeTimeoutLx
	if deadline, isSet := ctx.Deadline(); isSet {
		limit = time.Until(deadline)
	}
	if ctx.Err() != nil { // nothing to learn about HTTP/3
		return nil, nil, ctx.Err()
	}
	if limit <= 0 { // the timer of ctx is late
		return nil, nil, context.DeadlineExceeded
	}
	delay := min(race.delay, limit/2)
	// The context of HTTP/3 has no deadline to halve (openStream) and ends
	// only by cancelHTTP3, with a cause that tells what to do with the
	// connection (retireLateLx, lateAnswerLx).
	http3Ctx, cancelHTTP3 := context.WithCancelCause(context.WithoutCancel(ctx))
	http3Done := make(chan tunnelLegLx, 1)
	go func() {
		stream, err := c.openTunnelHTTP3Lx(c.WithHTTP3FallbackTimeoutLx(http3Ctx, limit), request)
		http3Done <- tunnelLegLx{stream: stream, err: err}
	}()
	lowerCtx := context.WithValue(ctx, tunnelRaceKeyLx{}, tunnelRaceLx{owner: c, lowerOnly: true})
	wait := time.NewTimer(delay)
	defer wait.Stop()
	select {
	case leg := <-http3Done:
		cancelHTTP3(nil)
		if leg.err == nil {
			c.clearHTTP3Broken()
			return nil, leg.stream, nil
		}
		if ctx.Err() != nil { // a network change, which has closed the connection
			return nil, nil, ctx.Err()
		}
		if c.warpLx && !errors.Is(leg.err, errHTTP3ExtendedConnectUnsupported) { // G13
			if !c.leavesHTTP3Lx(ctx, leg.err) {
				return nil, nil, leg.err
			}
			return c.openTunnel(lowerCtx, request)
		}
		c.http3FailureLx.store(leg.err)
		switch {
		case errors.Is(leg.err, errHTTP3ExtendedConnectUnsupported):
			c.http3ExtendedConnectUnsupported.Store(true)
		case errors.Is(leg.err, ErrHTTP3Unavailable):
			c.markHTTP3BrokenLx(ctx)
		default:
			return nil, nil, leg.err
		}
		return c.openTunnel(lowerCtx, request)
	case <-ctx.Done():
		cancelHTTP3(nil) // no verdict on the connection: the wait has not ended
		go dropTunnelLegLx(http3Done, func() {})
		return nil, nil, ctx.Err()
	case <-wait.C:
	}
	c.markHTTP3BrokenLx(ctx)
	http3Failure := &HTTP3FailureLx{Err: E.Cause1(ErrHTTP3Unavailable, E.New("no answer in ", delay)), At: time.Now()}
	lowerCtx, cancelLower := context.WithCancelCause(lowerCtx)
	lowerDone := make(chan tunnelLegLx, 1)
	go func() {
		var leg tunnelLegLx
		open := func(ctx context.Context) error {
			leg.conn, leg.stream, leg.err = c.openTunnel(ctx, request)
			return leg.err
		}
		if race.lower != nil {
			leg.err = race.lower(lowerCtx, open)
		} else {
			open(lowerCtx)
		}
		lowerDone <- leg
	}()
	http3Running, lowerRunning := true, true
	loseHTTP3 := func() {
		c.http3FailureLx.last.Store(http3Failure)
		cancelHTTP3(ErrTunnelRaceLostLx)
		if http3Running {
			go dropTunnelLegLx(http3Done, c.http3.CloseIdleConnections)
		}
	}
	loseLower := func() {
		cancelLower(ErrTunnelRaceLostLx)
		if lowerRunning {
			go dropTunnelLegLx(lowerDone, c.closeIdleLowerLx)
		}
	}
	var lowerErr error
	for http3Running || lowerRunning {
		select {
		case leg := <-http3Done:
			http3Running = false
			if leg.err == nil {
				cancelHTTP3(nil)
				c.clearHTTP3Broken()
				loseLower()
				return nil, leg.stream, nil
			}
			if errors.Is(leg.err, ErrRegistrationRefusedLx) { // G13: HTTP/2 would hear the same
				cancelHTTP3(nil)
				c.clearHTTP3Broken()
				loseLower()
				return nil, nil, leg.err
			}
			http3Failure = &HTTP3FailureLx{Err: leg.err, At: time.Now()}
			if errors.Is(leg.err, errHTTP3ExtendedConnectUnsupported) {
				c.http3ExtendedConnectUnsupported.Store(true)
			} else if answered, _ := http3AnsweredLx(leg.err); answered && c.warpLx { // G13
				c.http3.CloseIdleConnections()
			}
		case leg := <-lowerDone:
			lowerRunning = false
			if leg.err == nil {
				cancelLower(nil)
				loseHTTP3()
				return leg.conn, leg.stream, nil
			}
			lowerErr = leg.err
			if errors.Is(lowerErr, ErrRegistrationRefusedLx) { // G13: so would HTTP/3
				cancelLower(nil)
				loseHTTP3()
				return nil, nil, lowerErr
			}
		case <-ctx.Done():
			loseHTTP3()
			loseLower()
			if lowerErr == nil {
				lowerErr = ctx.Err()
			}
			return nil, nil, lowerErr
		}
	}
	loseHTTP3()
	loseLower()
	return nil, nil, lowerErr
}

// markHTTP3BrokenLx is markHTTP3Broken for an opening that a network change may
// cancel at this very moment: ctx is cancelled before ResetConnections clears the
// memory, so a mark that comes after the clearing sees that and takes itself
// back.
func (c *Client) markHTTP3BrokenLx(ctx context.Context) {
	c.markHTTP3Broken()
	if ctx.Err() != nil {
		c.clearHTTP3Broken()
	}
}

func (c *Client) closeIdleLowerLx() {
	if c.http2 != nil {
		c.http2.CloseIdleConnections()
	}
}
