package masque

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 196 — R1, R3, R4: a fixed 1408 over HTTP/3 for an mtu above it,
// the configured mtu otherwise.
func TestTunnelMTULx(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		mtu   uint32
		vhttp string
		want  uint32
	}{
		{1440, "h3", 1408},
		{1500, "h3", 1408},
		{1409, "h3", 1408},
		{1408, "h3", 1408},
		{1280, "h3", 1280},
		{1440, "h2", 1440},
		{1440, "h1", 1440},
		{1280, "h2", 1280},
	} {
		require.Equal(t, test.want, TunnelMTULx(test.mtu, test.vhttp), "mtu %d over %s", test.mtu, test.vhttp)
	}
}
