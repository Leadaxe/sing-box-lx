package main

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
)

// checkForStart: check() is asked whether the config would start, not whether
// it has errors (SPEC 207), as `sing-box run` does before a reload. A broken
// lazy node does not stop a start.
var checkForStart = true

func checkContext(ctx context.Context) context.Context {
	if checkForStart {
		return ctx
	}
	return adapter.ContextWithConfigCheck(ctx)
}
