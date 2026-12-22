//go:build with_lx_command

package main

import (
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 203 — without a tag the command asks about masque-client endpoints
// only, and an error carries its age.
func TestAPIMasque(t *testing.T) {
	require.Equal(t, []string{"warp"}, masqueEndpointTags([]*daemon.GroupItem{
		{Tag: "wg", Type: C.TypeWireGuard},
		{Tag: "warp", Type: C.TypeMASQUEClient},
		{Tag: "server", Type: C.TypeMASQUEServer},
	}))
	now := time.Unix(1000, 0)
	require.Equal(t, "", formatMasqueError(now, "", 0))
	require.Equal(t, "10s ago: refused", formatMasqueError(now, "refused", 990))
}
