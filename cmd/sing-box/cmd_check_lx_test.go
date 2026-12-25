package main

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

// SPEC 207: the command is a check for errors; the check before a reload asks
// whether the config would start.
func TestCheckContext(t *testing.T) {
	require.False(t, adapter.IsConfigCheck(checkContext(context.Background())), "the check before a reload")
	checkForStart = false // what `sing-box check` does
	t.Cleanup(func() { checkForStart = true })
	require.True(t, adapter.IsConfigCheck(checkContext(context.Background())))
}
