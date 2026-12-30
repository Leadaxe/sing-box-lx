package masque

import (
	"testing"
	"time"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 221 — which pauses a connection cuts.
func TestCutPauseLx(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		err   error
		since time.Duration
		cut   bool
	}{
		"failed attempt":       {E.New("no answer"), pauseCutAfterLx, true},
		"failed a moment ago":  {E.New("no answer"), pauseCutAfterLx / 2, false},
		"refused registration": {E.Cause(transportHTTP.ErrRegistrationRefusedLx, "connect"), time.Minute, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client := &Client{logger: logger.NOP(), stateUpdated: make(chan struct{}), lastError: test.err}
			client.pauseBeganLx()
			client.lxPause.since = time.Now().Add(-test.since)
			updated := client.stateUpdated
			client.CutPauseLx()
			select {
			case <-updated:
				require.True(t, test.cut)
				require.NoError(t, client.lastError)
			default:
				require.False(t, test.cut)
				require.ErrorIs(t, client.lastError, test.err)
			}
		})
	}
}
