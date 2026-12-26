//go:build !with_lx_command

package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 139 §3.7 — without with_lx_command MatchRoute answers Unimplemented.
func TestMatchRouteStub_LX(t *testing.T) {
	_, err := new(StartedService).MatchRoute(context.Background(), &MatchRouteRequest{Target: "example.org"})
	require.Equal(t, codes.Unimplemented, status.Code(err))
}
