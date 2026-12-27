package masque

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 204, O10 — a pause taken back before the cut opening has returned is
// not the failure of that opening: the next one begins at once.
func TestAroundOpenQuickSleepAndWake(t *testing.T) {
	t.Parallel()
	httpClient, err := transportHTTP.NewClient(transportHTTP.ClientOptions{Server: M.ParseSocksaddr("127.0.0.1:1"), Version: 1})
	require.NoError(t, err)
	begun := make(chan struct{}, 16)
	var client *Client
	client, err = NewClient(ClientOptions{
		Context:    t.Context(),
		Logger:     logger.NOP(),
		HTTPClient: httpClient,
		LX: ClientLXOptions{AroundOpen: func(ctx context.Context, open func(ctx context.Context) (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
			begun <- struct{}{}
			<-ctx.Done()
			client.Resume()
			return nil, ctx.Err()
		}},
	})
	require.NoError(t, err)
	client.Start()
	defer client.Close()
	<-begun
	for range 20 {
		client.Suspend()
		select {
		case <-begun:
		case <-time.After(reconnectBackoffInitial / 2):
			t.Fatal("the next opening waits for a pause after a failure")
		}
		require.Empty(t, client.StatusLx().LastError)
	}
}

// lx: SPEC 204, O10 — a pause that is over before the watch of the opening looks
// ends the opening all the same.
func TestAroundOpenPauseUnseen(t *testing.T) {
	t.Parallel()
	httpClient, err := transportHTTP.NewClient(transportHTTP.ClientOptions{Server: M.ParseSocksaddr("127.0.0.1:1"), Version: 1})
	require.NoError(t, err)
	client, err := NewClient(ClientOptions{Context: t.Context(), Logger: logger.NOP(), HTTPClient: httpClient})
	require.NoError(t, err)
	before := client.lxReset.pauses
	client.Suspend()
	client.Resume()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	client.cancelInterruptedLx(ctx, cancel, before)
	require.ErrorIs(t, ctx.Err(), context.Canceled)
	require.True(t, client.restarting, "not a failed attempt")
}

// lx: SPEC 204, O9 — an opening that asks for one more is not a failure: the next
// begins at once, with a deadline of its own.
func TestAroundOpenReopen(t *testing.T) {
	t.Parallel()
	httpClient, err := transportHTTP.NewClient(transportHTTP.ClientOptions{Server: M.ParseSocksaddr("127.0.0.1:1"), Version: 1})
	require.NoError(t, err)
	deadlines := make(chan time.Time)
	client, err := NewClient(ClientOptions{
		Context:    t.Context(),
		Logger:     logger.NOP(),
		HTTPClient: httpClient,
		LX: ClientLXOptions{AroundOpen: func(ctx context.Context, open func(ctx context.Context) (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
			deadline, _ := ctx.Deadline()
			select {
			case deadlines <- deadline:
				return nil, ErrReopenLx
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}},
	})
	require.NoError(t, err)
	client.Start()
	defer client.Close()
	last := <-deadlines
	for range 5 {
		select {
		case deadline := <-deadlines:
			require.True(t, deadline.After(last))
			last = deadline
		case <-time.After(reconnectBackoffInitial / 2):
			t.Fatal("the next opening waits for a pause after a failure")
		}
		status := client.StatusLx()
		require.Empty(t, status.LastError)
		require.Equal(t, adapter.EndpointStateConnecting, status.State)
	}
}

// lx: SPEC 204, O17 — which ends of an attempt are those of an open tunnel by
// itself, and that a pause is told.
func TestBroken(t *testing.T) {
	t.Parallel()
	silence := E.New("timeout: no recent network activity")
	for name, test := range map[string]struct {
		established bool
		err         error
		want        int
	}{
		"silence":               {established: true, err: silence, want: 1},
		"the end of the tunnel": {established: true, err: io.EOF, want: 1},
		"not open":              {err: silence},
		"refused registration":  {established: true, err: E.Cause1(transportHTTP.ErrRegistrationRefusedLx, silence)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var broken int
			client := &Client{lx: ClientLXOptions{Broken: func() { broken++ }}}
			client.attemptEndedLx(test.established, test.err)
			require.Equal(t, test.want, broken)
		})
	}
	var paused int
	client := &Client{lx: ClientLXOptions{Paused: func() { paused++ }}}
	client.pausedLx()
	require.Equal(t, 1, paused)
}
