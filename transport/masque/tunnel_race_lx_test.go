package masque

import (
	"context"
	"errors"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 §15, G12 — HTTP/2 that has started next to HTTP/3 is an attempt
// of lx.sniff_guard of its own.

func newRaceGuardClient(t *testing.T) *Client {
	t.Helper()
	guard := lxsniffguard.New(lxsniffguard.Config{
		Policy: option.LXSniffGuardResolved{TLS: option.LXSniffGuardSectionResolved{
			Method:      option.LXSniffGuardTLSRecordFragment,
			DetourTypes: map[string]string{option.LXSniffGuardDirect: option.LXSniffGuardClean},
		}},
		Nodes: map[string]lxsniffguard.NodeInfo{"warp": {Type: "masque-client", SNIMismatch: true}},
	})
	return newTestClient(ClientLXOptions{SniffGuardDial: guard.Node("warp").Dial}, newTestClientHandler())
}

func decideTLS(ctx context.Context) bool {
	return lxsniffguard.AttemptFromContext(ctx).Decide(lxsniffguard.ProtoTLS, lxsniffguard.Path{Direct: true}, true).Protect
}

func TestTunnelRaceGuardRetriesFastError(t *testing.T) {
	client := newRaceGuardClient(t)
	var decisions []bool
	records := make(map[*adapter.CarrierRecord]bool)
	// As in the race: inside the attempt of the whole opening, which the other
	// version is still running under.
	require.NoError(t, client.lx.SniffGuardDial(t.Context(), func(ctx context.Context) error {
		return client.guardLowerLx(ctx, func(ctx context.Context) error {
			decisions = append(decisions, decideTLS(ctx))
			records[adapter.CarrierRecordFromContext(ctx)] = true
			if len(decisions) == 1 {
				return errors.New("bad certificate")
			}
			return nil
		})
	}))
	require.Equal(t, []bool{false, true}, decisions)
	require.Len(t, records, 2, "a carrier record per attempt")
}

func TestTunnelRaceGuardIgnoresLoser(t *testing.T) {
	client := newRaceGuardClient(t)
	decide := func(cause error) (protect bool) {
		ctx, cancel := context.WithCancelCause(t.Context())
		defer cancel(nil)
		_ = client.guardLowerLx(ctx, func(ctx context.Context) error {
			protect = decideTLS(ctx)
			cancel(cause)
			return ctx.Err()
		})
		return protect
	}
	require.False(t, decide(transportHTTP.ErrTunnelRaceLostLx))
	require.False(t, decide(context.DeadlineExceeded), "the cancel by the victory of HTTP/3 left no pending pair")
	require.True(t, decide(nil), "a failure of HTTP/2 itself does")
}

// A network change is no outcome either: not for HTTP/2 next to HTTP/3, not for
// an opening on HTTP/2 alone.
func TestTunnelRaceGuardIgnoresNetworkChange(t *testing.T) {
	client := newRaceGuardClient(t)
	ctx, opened := client.openingLx(t.Context())
	defer opened()
	_ = client.guardLowerLx(ctx, func(ctx context.Context) error {
		require.False(t, decideTLS(ctx))
		client.holdReconnectLx()()
		require.Error(t, ctx.Err(), "a network change ends the opening")
		return ctx.Err()
	})
	_ = client.guardLowerLx(t.Context(), func(ctx context.Context) error {
		require.False(t, decideTLS(ctx), "a network change left a pending pair")
		return nil
	})
}

// SPEC 110 §15, G13: a refused registration is the answer of WARP, not damage on
// the path: the guard neither retries it nor remembers it.
func TestTunnelRaceGuardIgnoresRefusal(t *testing.T) {
	client := newRaceGuardClient(t)
	calls := 0
	refused := E.Cause1(transportHTTP.ErrRegistrationRefusedLx, errors.New("remote error: tls: unknown certificate"))
	for range 2 {
		require.ErrorIs(t, client.guardLowerLx(t.Context(), func(ctx context.Context) error {
			calls++
			require.False(t, decideTLS(ctx))
			return refused
		}), transportHTTP.ErrRegistrationRefusedLx)
	}
	require.Equal(t, 2, calls)
}
