//go:build !with_awg

package wireguard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Without with_awg the plain-number keepalive still works (upstream
// behaviour), the AWG 3.x range form is rejected like every AWG field.
func TestAwgKeepaliveStub(t *testing.T) {
	t.Parallel()
	got, _, err := awgKeepalive("25")
	require.NoError(t, err)
	require.Equal(t, 25*time.Second, got)
	got, _, err = awgKeepalive("")
	require.NoError(t, err)
	require.Zero(t, got)
	_, _, err = awgKeepalive("70000")
	require.ErrorContains(t, err, "out of range")
	_, _, err = awgKeepalive("25-35")
	require.Error(t, err)
	require.ErrorContains(t, err, "with_awg")
}
