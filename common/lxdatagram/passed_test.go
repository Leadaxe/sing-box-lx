package lxdatagram

import (
	"testing"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 110 §15, G13 — a connection the server has answered on is no failure
// of the path, however early it closes.
func TestDialedHandshakePassed(t *testing.T) {
	timers := manualTimers(t)
	s := newGuardedSeam(t)
	for range 2 {
		ctx, dialed := ContextWithDialed(s.ctx)
		conn, err := s.dialer.DialContext(ctx, N.NetworkUDP, M.ParseSocksaddr("1.1.1.1:443"))
		require.NoError(t, err)
		require.NoError(t, conn.Close())
		dialed.HandshakePassed()
	}
	s.offer()
	for i, conn := range s.carried.conns {
		require.False(t, conn.decoyFirst(), "connection %d", i)
	}
	require.True(t, (*timers)[0].isStopped())
}

// A context without a guarded connection.
func TestDialedNothing(t *testing.T) {
	_, dialed := ContextWithDialed(t.Context())
	dialed.HandshakePassed()
}
