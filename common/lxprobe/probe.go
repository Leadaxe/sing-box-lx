// Package lxprobe wakes the tunnel endpoints on the path of one node and waits for
// them before the node is measured (lx: SPEC 015 §3.8).
//
// A measurement of one node asked for by a person or an app answers whether the
// node works. The wait is not part of the measured time. The probes of a urltest
// group do not go through here: a group never waits for a member (SPEC 019, K2).
package lxprobe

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

// Core is the running core the node belongs to.
type Core struct {
	Context   context.Context
	Outbounds adapter.OutboundManager
	Endpoints adapter.EndpointManager
}

func (c Core) chain(tag string) []adapter.Endpoint {
	if tag == "" || c.Outbounds == nil || c.Endpoints == nil {
		return nil
	}
	return adapter.EndpointChain(c.Outbounds, c.Endpoints, tag)
}

func (c Core) hold(ctx context.Context, chain []adapter.Endpoint) (release func(), err error) {
	holder := service.FromContext[adapter.EndpointHolder](c.Context)
	if holder == nil || len(chain) == 0 {
		return func() {}, nil
	}
	return holder.HoldEndpoints(ctx, chain)
}

// Hold only keeps the on_demand endpoints tag leads to awake until release: for a
// call that shows the wait for the tunnel itself. release is never nil.
func (c Core) Hold(ctx context.Context, tag string) (release func()) {
	release, _ = c.hold(ctx, c.chain(tag)) // it fails with ctx only, and so does the call
	return release
}

// Node is the path of the node being measured, awake until Release.
type Node struct {
	tag     string
	chain   []adapter.Endpoint
	started time.Time
	release func()
}

// Release gives the endpoints back to what the routing wants. It may be called twice.
func (p *Node) Release() { p.release() }

// Prepare wakes the endpoints tag leads to, dependencies first, and waits until
// every one is up. A group is not waited for. The deadline of ctx bounds the wait;
// without one it is not longer than C.TCPTimeout. The Node is set with an error too.
func (c Core) Prepare(ctx context.Context, tag string) (*Node, error) {
	probe := &Node{tag: tag, chain: c.chain(tag), started: time.Now(), release: func() {}}
	if len(probe.chain) == 0 {
		return probe, nil
	}
	if _, bounded := ctx.Deadline(); !bounded {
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
	release, err := c.hold(ctx, probe.chain)
	if err != nil {
		return probe, probe.refusal(ctx, probe.chain[len(probe.chain)-1], err)
	}
	probe.release = release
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
func (p *Node) refusal(ctx context.Context, node adapter.Endpoint, err error) error {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	if ctx.Err() != nil {
		reason := p.downReason(node)
		if reason == "" {
			reason = p.progress(node)
		}
		if reason != "" {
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

// progress is what node has been waiting for since the measurement was asked for: its
// attempt may last longer than the caller's time, and there is no error of it yet.
func (p *Node) progress(node adapter.Endpoint) string {
	reporter, isReporter := node.(adapter.EndpointProgressReporter)
	if !isReporter {
		return ""
	}
	progress := reporter.EndpointProgress()
	if progress == "" {
		return ""
	}
	return progress + " for " + time.Since(p.started).Round(100*time.Millisecond).String()
}

// Explain adds to a measurement that ran out of time what a node of the path says
// is wrong with it.
func (p *Node) Explain(err error) error {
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
func (p *Node) downReason(node adapter.Endpoint) string {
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
