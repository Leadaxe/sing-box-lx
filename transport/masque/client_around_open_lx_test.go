package masque

import (
	"context"
	"io"
	"sync/atomic"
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

// lx: SPEC 204, F5 — an opening that asks for one more begins it at once, and the
// pauses between the failed ones around it grow as without it. A network change and a
// sleep of the device during a pause begin them anew; the sleep is told before the
// opening that follows, once.
func TestAroundOpenReopenPaced(t *testing.T) {
	t.Parallel()
	httpClient, err := transportHTTP.NewClient(transportHTTP.ClientOptions{Server: M.ParseSocksaddr("127.0.0.1:1"), Version: 1})
	require.NoError(t, err)
	begun := make(chan time.Time, 16)
	var (
		opening int
		clock   atomic.Int64
		slept   atomic.Int64
	)
	client, err := NewClient(ClientOptions{
		Context:    t.Context(),
		Logger:     logger.NOP(),
		HTTPClient: httpClient,
		LX: ClientLXOptions{
			AroundOpen: func(ctx context.Context, open func(ctx context.Context) (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
				begun <- time.Now()
				opening++
				if opening%2 == 1 {
					return nil, ErrReopenLx
				}
				return nil, io.EOF
			},
			Slept:   func() { slept.Add(1) },
			WallNow: func() time.Time { return time.Now().Add(time.Duration(clock.Load())) },
		},
	})
	require.NoError(t, err)
	client.Start()
	defer client.Close()
	last := <-begun
	requirePauses := func(seconds ...float64) {
		t.Helper()
		for _, pause := range seconds {
			next := <-begun
			require.InDelta(t, pause, next.Sub(last).Seconds(), 0.5)
			last = next
		}
	}
	requirePauses(0, 1, 0, 2, 0)
	require.Zero(t, slept.Load())
	time.Sleep(100 * time.Millisecond) // the pause of 4 s has begun
	client.RestartSession()
	requirePauses(0.1, 0, 1, 0, 2, 0)
	require.Zero(t, slept.Load())
	time.Sleep(100 * time.Millisecond)
	clock.Store(int64(wakeDriftLx + time.Second)) // the two clocks are not read at the same instant
	requirePauses(4, 0)
	require.EqualValues(t, 1, slept.Load())
	requirePauses(1, 0, 2, 0)
	require.EqualValues(t, 1, slept.Load())
}

// lx: SPEC 204, O17 — which ends of an attempt are those of an open tunnel by
// itself, and that a pause is told.
func TestBroken(t *testing.T) {
	t.Parallel()
	silence := E.New("timeout: no recent network activity")
	for name, test := range map[string]struct {
		around bool
		err    error
		want   int
	}{
		"silence":               {around: true, err: silence, want: 1},
		"the end of the tunnel": {around: true, err: io.EOF, want: 1},
		"not open":              {err: silence},
		"refused registration":  {around: true, err: E.Cause1(transportHTTP.ErrRegistrationRefusedLx, silence)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var broken int
			client := &Client{lx: ClientLXOptions{Broken: func() { broken++ }}}
			client.lxTunnel.around = test.around
			client.attemptEndedLx(false, test.err)
			require.Equal(t, test.want, broken)
		})
	}
	var paused int
	client := &Client{lx: ClientLXOptions{Paused: func() { paused++ }}}
	client.pausedLx()
	require.Equal(t, 1, paused)
}

// brokenStream is a tunnel whose server is gone.
type brokenStream struct{}

func (brokenStream) Read([]byte) (int, error)    { return 0, errGone }
func (brokenStream) Write(p []byte) (int, error) { return len(p), nil }
func (brokenStream) Close() error                { return nil }

var errGone = E.New("gone")

// A tunnel that ends before the server has assigned its addresses was open too.
func TestBrokenBeforeReady(t *testing.T) {
	t.Parallel()
	httpClient, err := transportHTTP.NewClient(transportHTTP.ClientOptions{Server: M.ParseSocksaddr("127.0.0.1:1"), Version: 1})
	require.NoError(t, err)
	broken := make(chan struct{}, 10)
	client, err := NewClient(ClientOptions{
		Context:    t.Context(),
		Logger:     logger.NOP(),
		HTTPClient: httpClient,
		Handler:    headroomHandler{},
		LX: ClientLXOptions{
			AroundOpen: func(context.Context, func(ctx context.Context) (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
				return brokenStream{}, nil
			},
			Broken: func() { broken <- struct{}{} },
		},
	})
	require.NoError(t, err)
	client.Start()
	defer client.Close()
	select {
	case <-broken:
	case <-time.After(5 * time.Second):
		t.Fatal("not told")
	}
	require.False(t, client.Ready())
}

type headroomHandler struct{ ClientHandler }

func (headroomHandler) FrontHeadroom() int { return 0 }
