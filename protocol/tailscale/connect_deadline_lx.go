//go:build with_tailscale

package tailscale

// lx:begin SPEC 052 netstack connect deadline

import (
	"context"

	"github.com/sagernet/sing-box/transport/device"
)

// connectContextLx bounds the connect phase of a TCP dial through the
// tailscale stack; the budget and its rationale live in
// transport/device/connect_deadline_lx.go (SPEC 052).
func connectContextLx(ctx context.Context) (context.Context, context.CancelFunc) {
	return device.ConnectContextLx(ctx)
}

// lx:end SPEC 052
