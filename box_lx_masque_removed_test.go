package box_test

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 — the `masque` outbound of the 1.14 line is gone: a config that
// still has one does not load, the node is written as a masque-client endpoint.
func TestMASQUEOutboundRemoved(t *testing.T) {
	t.Parallel()
	ctx := include.Context(context.Background())
	_, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(`{"outbounds": [
		{"type": "masque", "tag": "warp", "server": "162.159.192.1", "server_port": 443, "ip": "172.16.0.2"}]}`))
	require.ErrorContains(t, err, "unknown outbound type: masque")
}
