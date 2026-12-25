package main

import (
	"context"
	"os"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

// checkForStart: check() is asked whether the config would start, not whether
// it has errors (SPEC 207): `sing-box run` before a reload, and lxd before it
// applies a config. A broken lazy node does not stop a start.
var checkForStart = true

func checkContext(ctx context.Context) context.Context {
	if checkForStart || os.Getenv(C.LXCheckForStartEnv) != "" {
		return ctx
	}
	return adapter.ContextWithConfigCheck(ctx)
}
