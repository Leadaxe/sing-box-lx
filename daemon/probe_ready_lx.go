//go:build with_lx_command

package daemon

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/endpoint"
	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service"
)

// SPEC 015 §3.8 — a measurement of one node (URLTestOutbound, GetURLViaOutbound)
// asked for by a person answers whether the node works, so it wakes the tunnel
// endpoints on the path of the node and waits for them, dependencies first. The
// wait is not part of the delay. The probes of a urltest group do not go through
// here: a group never waits for a member (SPEC 019, K2).

// probedNode is the path of the node being measured, awake until release.
type probedNode struct {
	tag     string
	chain   []adapter.Endpoint
	started time.Time
	release func()
}

// prepareProbeLx wakes the endpoints tag leads to and waits until every one is up.
// bounded says that ctx carries the caller's timeout; without one the wait is not
// longer than C.TCPTimeout. release is set with an error too.
func (i *Instance) prepareProbeLx(ctx context.Context, tag string, bounded bool) (*probedNode, error) {
	probe := &probedNode{tag: tag, started: time.Now(), release: func() {}}
	probe.chain = adapter.EndpointChain(i.outboundManager, i.endpointManager, tag)
	if len(probe.chain) == 0 {
		return probe, nil
	}
	if !bounded {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, C.TCPTimeout)
		defer cancel()
	}
	// A switched-off node anywhere on the path answers at once, whatever the
	// nodes below it do.
	for _, node := range probe.chain {
		if toggle, isToggle := node.(adapter.EndpointToggle); isToggle && !toggle.Enabled() {
			if err := waitEndpointUp(ctx, node); err != nil {
				return probe, probe.refusal(ctx, node, err)
			}
		}
	}
	if holder := service.FromContext[adapter.EndpointHolder](i.ctx); holder != nil {
		release, err := holder.HoldEndpoints(ctx, probe.chain)
		if err != nil {
			return probe, probe.refusal(ctx, probe.chain[len(probe.chain)-1], err)
		}
		probe.release = release
	}
	for _, node := range probe.chain {
		if err := waitEndpointUp(ctx, node); err != nil {
			return probe, probe.refusal(ctx, node, err)
		}
	}
	return probe, nil
}

// waitEndpointUp waits until node accepts a dial. A VPN client that asks for a
// login does not come up by itself, and it refuses a dial at once then: so does
// the wait.
func waitEndpointUp(ctx context.Context, node adapter.Endpoint) error {
	if waiter, isWaiter := node.(adapter.EndpointUpWaiter); isWaiter {
		return waiter.WaitEndpointUp(ctx)
	}
	waiter, isWaiter := node.(adapter.EndpointReadyWaiter)
	if !isWaiter {
		return nil
	}
	provider, isVPN := node.(adapter.VPNEndpoint)
	if !isVPN {
		return waiter.WaitEndpointReady(ctx)
	}
	waitCtx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	go func() {
		for {
			updated := provider.StatusUpdated()
			if provider.VPNStatus().AuthChallenge != nil {
				cancel(endpoint.ErrLoginRequired)
				return
			}
			select {
			case <-waitCtx.Done():
				return
			case <-updated:
			}
		}
	}()
	err := waiter.WaitEndpointReady(waitCtx)
	if err != nil && ctx.Err() == nil && errors.Is(context.Cause(waitCtx), endpoint.ErrLoginRequired) {
		return endpoint.ErrLoginRequired
	}
	return err
}

// refusal is the answer when node did not come up: the error of a node that has
// given up, or, once the time is over, what the node says of its last attempt.
func (p *probedNode) refusal(ctx context.Context, node adapter.Endpoint, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	if ctx.Err() != nil {
		if reason := p.downReason(node); reason != "" {
			err = E.New("endpoint is not ready yet: ", reason)
		} else {
			err = E.New("endpoint is not ready yet")
		}
	}
	if node.Tag() != p.tag {
		return E.Cause(err, "endpoint/", node.Type(), "[", node.Tag(), "]")
	}
	return err
}

// explain adds to a measurement that ran out of time what a node of the path says
// is wrong with it.
func (p *probedNode) explain(err error) error {
	if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, os.ErrDeadlineExceeded) && !E.IsTimeout(err) {
		return err
	}
	for _, node := range p.chain {
		reason := p.downReason(node)
		if reason == "" {
			continue
		}
		if node.Tag() != p.tag {
			return E.Cause(err, "endpoint/", node.Type(), "[", node.Tag(), "]: ", reason)
		}
		return E.Cause(err, reason)
	}
	return err
}

// downReason is what node says about a tunnel that is not up; empty when it is up
// or says nothing.
func (p *probedNode) downReason(node adapter.Endpoint) string {
	switch reporter := node.(type) {
	case adapter.EndpointDownReporter:
		return reporter.EndpointDownReason()
	case adapter.MASQUEStatusReporter:
		status := reporter.MASQUEStatus()
		if status.State == adapter.EndpointStateUp {
			return ""
		}
		onDemand, isOnDemand := node.(adapter.OnDemandEndpoint)
		if isOnDemand && onDemand.OnDemand() && status.LastErrorTime.Before(p.started) {
			return "" // the error of a time before the sleep
		}
		return status.LastError
	case adapter.VPNEndpoint:
		status := reporter.VPNStatus()
		switch {
		case status.TunnelInfo != nil:
			return ""
		case status.Error != "":
			return status.Error
		default:
			return status.LastError
		}
	default:
		return ""
	}
}
