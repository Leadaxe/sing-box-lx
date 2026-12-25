package main

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

// SPEC 207: only the command itself is a check for errors; the check before a
// reload and the one lxd runs ask whether the config would start.
func TestCheckContext(t *testing.T) {
	require.False(t, adapter.IsConfigCheck(checkContext(context.Background())), "the check before a reload")
	checkForStart = false // what `sing-box check` does
	t.Cleanup(func() { checkForStart = true })
	require.True(t, adapter.IsConfigCheck(checkContext(context.Background())))
	t.Setenv(C.LXCheckForStartEnv, "1")
	require.False(t, adapter.IsConfigCheck(checkContext(context.Background())), "the check of lxd")
}
