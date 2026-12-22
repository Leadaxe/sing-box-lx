//go:build with_awg

package wireguard

import (
	"context"
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

type warnRecorder struct {
	log.ContextLogger
	warnings []string
}

func (r *warnRecorder) Warn(args ...any) {
	r.warnings = append(r.warnings, fmt.Sprint(args...))
}

// lx: SPEC 003 — the MTU NewEndpoint picks and the warning it gives, at the
// edges of the budget 1492 − 28 − 32 − s4.
func TestNewEndpointAWGMTU(t *testing.T) {
	t.Parallel()
	const warning = "amneziawg: mtu %d may be too high for s4 junk (%d bytes); " +
		"transport packets can exceed a 1492-byte path and fail with " +
		"\"message too long\". Consider mtu <= %d (or 1280). See docs-lx/lx-config.md"
	for _, tc := range []struct {
		mtu, s4, want uint32
		budget        int // 0 = no warning
	}{
		{mtu: 0, s4: 0, want: 1408},
		{mtu: 1500, s4: 0, want: 1500},
		{mtu: 0, s4: 1, want: 1280},
		{mtu: 0, s4: 152, want: 1280},
		{mtu: 0, s4: 153, want: 1280, budget: 1279},
		{mtu: 1200, s4: 60, want: 1200},
		{mtu: 1372, s4: 60, want: 1372},
		{mtu: 1373, s4: 60, want: 1373, budget: 1372},
		{mtu: 1408, s4: 24, want: 1408},
		{mtu: 1408, s4: 25, want: 1408, budget: 1407},
	} {
		recorder := &warnRecorder{ContextLogger: log.NewNOPFactory().NewLogger("")}
		e, err := NewEndpoint(EndpointOptions{
			Context:    context.Background(),
			Logger:     recorder,
			PrivateKey: base64.StdEncoding.EncodeToString(make([]byte, 32)),
			MTU:        tc.mtu,
			AmneziaWG:  option.AmneziaWGOptions{S4: tc.s4},
			LazyDevice: true, // no device: only the options matter here
		})
		require.NoError(t, err)
		var want []string
		if tc.budget != 0 {
			want = []string{fmt.Sprintf(warning, tc.want, tc.s4, tc.budget)}
		}
		require.Equal(t, tc.want, e.options.MTU, "mtu %d s4 %d", tc.mtu, tc.s4)
		require.Equal(t, want, recorder.warnings, "mtu %d s4 %d", tc.mtu, tc.s4)
	}
}
