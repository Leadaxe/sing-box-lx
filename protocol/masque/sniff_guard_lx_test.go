package masque

// lx: SPEC 060 — the `auto` legs under lx.sniff_guard: h3 lives by the quic
// label, h2 by the tls label; a fast h3 failure is redone with the opposite
// decision before the fallback, a silent one falls back to h2 and leaves its
// pending pair to the next h3 leg.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"

	"github.com/stretchr/testify/require"
)

var errPinned = errors.New("remote endpoint has a different public key than pinned")

type nopCloser struct{}

func (nopCloser) Close() error { return nil }

func sniffGuardOutbound(t *testing.T) (*Outbound, *lxsniffguard.Node) {
	t.Helper()
	section := func(method string) option.LXSniffGuardSectionResolved {
		return option.LXSniffGuardSectionResolved{Method: method, Delay: 300 * time.Millisecond, DetourTypes: map[string]string{
			option.LXSniffGuardDirect:   option.LXSniffGuardClean,
			option.LXSniffGuardWildcard: option.LXSniffGuardSuspect,
		}}
	}
	g := lxsniffguard.New(lxsniffguard.Config{
		Policy: option.LXSniffGuardResolved{
			TLS:  section(option.LXSniffGuardTLSRecordFragment),
			QUIC: section(option.LXSniffGuardQUICDecoy),
		},
		Nodes: map[string]lxsniffguard.NodeInfo{"warp": {Type: "masque", SNIMismatch: true}},
	})
	require.NotNil(t, g)
	o := newAutoOutbound(true, "h3")
	o.sniffGuard = g.Node("warp")
	return o, o.sniffGuard
}

// guardLegs scripts one attempt of each leg: the handshake marks the attempt
// on the direct path and h3(protect) / h2(protect) is its outcome.
func guardLegs(calls *[]string, h3 func(ctx context.Context, protect bool) error, h2 func(protect bool) error) *connectLegs {
	var access sync.Mutex
	note := func(leg string, protect bool) {
		access.Lock()
		*calls = append(*calls, fmt.Sprint(leg, ":", protect))
		access.Unlock()
	}
	return &connectLegs{
		h3Once: func(ctx context.Context, budget time.Duration) (io.Closer, masque.IpConn, error) {
			if budget > 0 { // as connectH3Once bounds the QUIC handshake
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, budget)
				defer cancel()
			}
			protect := lxsniffguard.AttemptFromContext(ctx).Decide(lxsniffguard.ProtoQUIC, lxsniffguard.Path{Direct: true}, true).Protect
			note("h3", protect)
			if err := h3(ctx, protect); err != nil {
				return nil, nil, err
			}
			return nopCloser{}, nil, nil
		},
		h2Once: func(ctx context.Context) (io.Closer, masque.IpConn, error) {
			protect := lxsniffguard.AttemptFromContext(ctx).Decide(lxsniffguard.ProtoTLS, lxsniffguard.Path{Direct: true}, true).Protect
			note("h2", protect)
			if err := h2(protect); err != nil {
				return nil, nil, err
			}
			return nopCloser{}, nil, nil
		},
	}
}

func protectedOnly(_ context.Context, protect bool) error {
	if protect {
		return nil
	}
	return errPinned
}

func h2Alive(bool) error { return nil }

// A fast h3 failure is redone with the opposite decision inside the leg; the
// pair moves the quic label and leaves the tls one alone.
func TestAutoH3FastFailureRetriedBeforeFallback(t *testing.T) {
	o, node := sniffGuardOutbound(t)
	o.autoH3Delay = time.Second
	var calls []string
	o.legsForTest = guardLegs(&calls, protectedOnly, h2Alive)

	_, _, network, err := o.connect(context.Background(), "h3")
	require.NoError(t, err)
	require.Equal(t, "h3", network)
	require.Equal(t, "h3:false,h3:true", strings.Join(calls, ","))
	require.True(t, node.Peek(lxsniffguard.ProtoQUIC, lxsniffguard.Path{Direct: true}).Protect)
	require.False(t, node.Peek(lxsniffguard.ProtoTLS, lxsniffguard.Path{Direct: true}).Protect)

	// Both decisions fail fast: two h3 attempts, then the fallback to h2.
	calls = nil
	o.forgetNetwork()
	o.legsForTest = guardLegs(&calls, func(context.Context, bool) error { return errPinned }, h2Alive)
	_, _, network, err = o.connect(context.Background(), "h3")
	require.NoError(t, err)
	require.Equal(t, "h2", network)
	require.Equal(t, "h3:true,h3:false,h2:false", strings.Join(calls, ","))
}

// A silent h3 falls back to h2 as before; its pending pair goes to the next
// h3 leg, which then goes with the opposite decision.
func TestAutoSilentH3LeavesPairForNextH3Leg(t *testing.T) {
	o, node := sniffGuardOutbound(t)
	o.autoH3Delay = 30 * time.Millisecond
	var calls []string
	silentUnprotected := func(ctx context.Context, protect bool) error {
		if protect {
			return nil
		}
		<-ctx.Done()
		return ctx.Err()
	}
	legs := guardLegs(&calls, silentUnprotected, h2Alive)
	// The abandoned h3 leg leaves its pending pair when its Node.Dial returns,
	// after connect has already returned on h2: wait for exactly that moment.
	h3Settled := make(chan struct{}, 4)
	legs.h3 = func(ctx context.Context, budget time.Duration) (io.Closer, masque.IpConn, error) {
		defer func() { h3Settled <- struct{}{} }()
		return o.connectH3WithBudget(ctx, budget)
	}
	legs.h2 = o.connectH2
	o.legsForTest = legs

	_, _, network, err := o.connect(context.Background(), "h3")
	require.NoError(t, err)
	require.Equal(t, "h2", network)
	<-h3Settled
	require.Equal(t, "h3:false,h2:false", strings.Join(calls, ","))

	calls = nil
	// The budget only has to outlast a protected leg that answers at once,
	// however slowly the goroutine is scheduled (-race on a busy runner).
	o.autoH3Delay = time.Second
	_, _, network, err = o.connect(context.Background(), "h3")
	require.NoError(t, err)
	require.Equal(t, "h3", network)
	require.Equal(t, "h3:true", strings.Join(calls, ","), "the next h3 leg takes the pending pair")
	require.True(t, node.Peek(lxsniffguard.ProtoQUIC, lxsniffguard.Path{Direct: true}).Protect)
	require.False(t, node.Peek(lxsniffguard.ProtoTLS, lxsniffguard.Path{Direct: true}).Protect, "the h2 leg is another label")
}

// silentH3Legs scripts an h3 leg that is silent without protection and
// answers with it, over the real lx.sniff_guard legs; settled receives once
// the abandoned h3 leg has left its pending pair. beforeH2 runs ahead of
// each h2 leg.
func silentH3Legs(o *Outbound, calls *[]string, beforeH2 func()) (settled chan struct{}) {
	silentUnprotected := func(ctx context.Context, protect bool) error {
		if protect {
			return nil
		}
		<-ctx.Done()
		return ctx.Err()
	}
	legs := guardLegs(calls, silentUnprotected, h2Alive)
	settled = make(chan struct{}, 4)
	legs.h3 = func(ctx context.Context, budget time.Duration) (io.Closer, masque.IpConn, error) {
		defer func() { settled <- struct{}{} }()
		return o.connectH3WithBudget(ctx, budget)
	}
	legs.h2 = func(ctx context.Context) (io.Closer, masque.IpConn, error) {
		beforeH2()
		return o.connectH2(ctx)
	}
	o.legsForTest = legs
	return settled
}

// The fallback h2 leg starts only after the abandoned h3 leg left its pair
// (its handshake budget ran out before h2 answered): the h2
// success on the tls label does not close the quic pair.
func TestAutoSilentH3PairSurvivesLaterH2Leg(t *testing.T) {
	o, node := sniffGuardOutbound(t)
	o.autoH3Delay = 30 * time.Millisecond
	var calls []string
	var settled chan struct{}
	first := true
	settled = silentH3Legs(o, &calls, func() {
		if first {
			first = false
			<-settled
		}
	})

	_, _, network, err := o.connect(context.Background(), "h3")
	require.NoError(t, err)
	require.Equal(t, "h2", network)
	require.Equal(t, "h3:false,h2:false", strings.Join(calls, ","))

	calls = nil
	o.autoH3Delay = time.Second
	_, _, network, err = o.connect(context.Background(), "h3")
	require.NoError(t, err)
	require.Equal(t, "h3", network, "the next h3 leg takes the pending pair")
	require.Equal(t, "h3:true", strings.Join(calls, ","))
	require.True(t, node.Peek(lxsniffguard.ProtoQUIC, lxsniffguard.Path{Direct: true}).Protect)
}

// A bring-up on the remembered h2 between the silent h3 and the next h3 leg
// does not close the quic pair either.
func TestAutoRememberedH2KeepsQUICPair(t *testing.T) {
	o, node := sniffGuardOutbound(t)
	o.autoH3Delay = 30 * time.Millisecond
	var calls []string
	settled := silentH3Legs(o, &calls, func() {})

	_, _, network, err := o.connect(context.Background(), "h3")
	require.NoError(t, err)
	require.Equal(t, "h2", network)
	<-settled
	require.Equal(t, "h2", o.effectiveNetwork())
	_, _, network, err = o.connect(context.Background(), o.effectiveNetwork())
	require.NoError(t, err)
	require.Equal(t, "h2", network)
	require.Equal(t, "h3:false,h2:false,h2:false", strings.Join(calls, ","))

	calls = nil
	o.autoH3Delay = time.Second
	_, _, network, err = o.connect(context.Background(), "h3")
	require.NoError(t, err)
	require.Equal(t, "h3", network, "the next h3 leg takes the pending pair")
	require.Equal(t, "h3:true", strings.Join(calls, ","))
	require.True(t, node.Peek(lxsniffguard.ProtoQUIC, lxsniffguard.Path{Direct: true}).Protect)
}

// Without the guard the legs run once each, as upstream.
func TestAutoLegsWithoutGuard(t *testing.T) {
	o := newAutoOutbound(true, "h3")
	o.autoH3Delay = time.Second
	var calls []string
	o.legsForTest = guardLegs(&calls, func(context.Context, bool) error { return errPinned }, h2Alive)
	_, _, network, err := o.connect(context.Background(), "h3")
	require.NoError(t, err)
	require.Equal(t, "h2", network)
	require.Equal(t, "h3:false,h2:false", strings.Join(calls, ","))
}
