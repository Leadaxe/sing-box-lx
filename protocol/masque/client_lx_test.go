package masque

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/transport/masque"

	"github.com/stretchr/testify/require"
)

// Without lx.sniff_guard the endpoint's options reach the tunnel client as
// the config wrote them.
func TestApplyLXClientOptionsWithoutSniffGuard(t *testing.T) {
	t.Parallel()
	options := masque.ClientOptions{
		Path:                 "/",
		Protocol:             "cf-connect-ip",
		Address:              []netip.Prefix{netip.MustParsePrefix("172.16.0.2/32")},
		OmitCapsuleContextID: true,
	}
	result := applyLXClientOptions(context.Background(), "warp", options)
	require.Nil(t, result.LX.SniffGuardDial)
	result.LX = options.LX
	require.Equal(t, options, result)
}
