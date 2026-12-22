package masque

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 — lx.masque.receive_queue reaches the tunnel client; without the
// key, and without the lx block, there is no queue.
func TestReceiveQueueKeyReachesClient(t *testing.T) {
	t.Parallel()
	require.Zero(t, applyLXClientOptions(context.Background(), "warp", masque.ClientOptions{}).LX.ReceiveQueue)
	for _, size := range []int{0, 512} {
		resolved, err := option.ResolveLX(&option.Options{LX: &option.LXOptions{MASQUE: &option.LXMASQUEOptions{ReceiveQueue: size}}})
		require.NoError(t, err)
		ctx := service.ContextWithPtr(context.Background(), resolved)
		require.Equal(t, size, applyLXClientOptions(ctx, "warp", masque.ClientOptions{}).LX.ReceiveQueue)
	}
}
