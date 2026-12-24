package lxsniffguard

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// dialSeries dials the node once, up to five handshakes; outcomes are theirs in
// order, the last one repeated.
func dialSeries(node *Node, path Path, outcomes ...error) (decisions []bool, err error) {
	err = node.DialSeries(context.Background(), func(error) bool { return len(decisions) < 5 }, func(ctx context.Context) error {
		decisions = append(decisions, AttemptFromContext(ctx).Decide(ProtoTLS, path, true).Protect)
		return outcomes[min(len(decisions), len(outcomes))-1]
	})
	return
}

func TestDialSeries(t *testing.T) {
	const clean, suspect = option.LXSniffGuardClean, option.LXSniffGuardSuspect
	for _, test := range []struct {
		name     string
		path     Path
		outcomes []error
		want     []bool // protected
		label    string
		next     bool // the first handshake of the next dial
	}{
		{"clean, passes", pathDirect, []error{nil}, []bool{false}, clean, false},
		{"clean, the first protected passes", pathDirect, []error{errRefused, nil}, []bool{false, true}, suspect, true},
		{"clean, the second protected passes", pathDirect, []error{errRefused, errRefused, nil}, []bool{false, true, true}, suspect, true},
		{"clean, a late protected one passes", pathDirect, []error{errRefused, errRefused, errRefused, errRefused, nil}, []bool{false, true, true, true, true}, suspect, true},
		{"clean, none passes", pathDirect, []error{errRefused}, []bool{false, true, true, true, true}, clean, false},
		{"clean, no answer", pathDirect, []error{context.DeadlineExceeded}, []bool{false}, clean, true},
		{"clean, no answer to the protected", pathDirect, []error{errRefused, context.DeadlineExceeded}, []bool{false, true}, clean, false},
		{"suspect, passes", pathRelay, []error{nil}, []bool{true}, suspect, true},
		{"suspect, a failure by chance", pathRelay, []error{errRefused, nil}, []bool{true, true}, suspect, true},
		{"suspect, passes without protection", pathRelay, []error{errRefused, errRefused, nil}, []bool{true, true, false}, clean, false},
		{"suspect, a late protected one passes", pathRelay, []error{errRefused, errRefused, errRefused, nil}, []bool{true, true, false, true}, suspect, true},
		{"suspect, none passes", pathRelay, []error{errRefused}, []bool{true, true, false, true, true}, suspect, true},
		{"suspect, no answer", pathRelay, []error{context.DeadlineExceeded}, []bool{true}, suspect, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			g, clock := newTestGuard(t, nil)
			node := g.Node("cover")
			decisions, err := dialSeries(node, test.path, test.outcomes...)
			require.Equal(t, test.want, decisions)
			require.Equal(t, test.outcomes[min(len(decisions), len(test.outcomes))-1], err)
			require.Equal(t, test.label, stateOf(g, ProtoTLS, test.path))
			clock.Advance(time.Second)
			decisions, err = dialSeries(node, test.path, nil)
			require.NoError(t, err)
			require.Equal(t, []bool{test.next}, decisions)
		})
	}
}

// The dial after a silent one completes the pair, even by its second handshake.
func TestDialSeriesPendingPair(t *testing.T) {
	g, clock := newTestGuard(t, nil)
	node := g.Node("cover")
	_, err := dialSeries(node, pathDirect, context.DeadlineExceeded)
	require.Error(t, err)
	clock.Advance(time.Second)
	decisions, err := dialSeries(node, pathDirect, errRefused, nil)
	require.NoError(t, err)
	require.Equal(t, []bool{true, true}, decisions)
	require.Equal(t, option.LXSniffGuardSuspect, stateOf(g, ProtoTLS, pathDirect))
	require.Nil(t, node.pending)
}

// Without a mark nothing is repeated, a withdrawn attempt included.
func TestDialSeriesWithoutMark(t *testing.T) {
	g, _ := newTestGuard(t, nil)
	node := g.Node("cover")
	for _, decide := range []func(*Attempt){
		func(*Attempt) {},
		func(attempt *Attempt) { attempt.Decide(ProtoTLS, pathRelay, false) },
		func(attempt *Attempt) {
			attempt.Decide(ProtoTLS, pathRelay, true)
			attempt.Withdraw()
		},
	} {
		calls := 0
		require.ErrorIs(t, node.DialSeries(context.Background(), func(error) bool { return true }, func(ctx context.Context) error {
			calls++
			decide(AttemptFromContext(ctx))
			return errRefused
		}), errRefused)
		require.Equal(t, 1, calls)
		require.Nil(t, node.pending)
	}
	var off *Node
	require.ErrorIs(t, off.DialSeries(context.Background(), func(error) bool { return true }, func(context.Context) error { return errRefused }), errRefused)
}
