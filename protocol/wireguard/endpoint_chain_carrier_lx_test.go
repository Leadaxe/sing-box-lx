package wireguard_test

// lx: SPEC 223 — a live chain on loopback whose lower endpoint loses a handshake
// when the network changes.

import (
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
)

// initiationRelay stands in front of a WireGuard server 60 ms away and loses as
// many initiations as it is told to.
type initiationRelay struct {
	lose atomic.Int32
}

func (r *initiationRelay) start(t *testing.T, server int) int {
	const delay = 30 * time.Millisecond
	front, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	var access sync.Mutex
	servers := make(map[string]*net.UDPConn) // by the address of the client
	t.Cleanup(func() {
		front.Close()
		access.Lock()
		defer access.Unlock()
		for _, conn := range servers {
			conn.Close()
		}
	})
	serverOf := func(client *net.UDPAddr) *net.UDPConn {
		access.Lock()
		defer access.Unlock()
		if conn := servers[client.String()]; conn != nil {
			return conn
		}
		conn, dialErr := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: server})
		if dialErr != nil {
			return nil
		}
		servers[client.String()] = conn
		go func() {
			for {
				answer := make([]byte, 2048)
				n, readErr := conn.Read(answer)
				if readErr != nil {
					return
				}
				time.AfterFunc(delay, func() { front.WriteToUDP(answer[:n], client) })
			}
		}()
		return conn
	}
	go func() {
		for {
			datagram := make([]byte, 2048)
			n, client, readErr := front.ReadFromUDP(datagram)
			if readErr != nil {
				return
			}
			if datagram[0] == 1 && r.lose.Add(-1) >= 0 {
				continue
			}
			if conn := serverOf(client); conn != nil {
				time.AfterFunc(delay, func() { conn.Write(datagram[:n]) })
			}
		}
	}()
	return front.LocalAddr().(*net.UDPAddr).Port
}

// The lower endpoint loses its first handshake in the new network, and the second
// report of Android makes both endpoints repeat theirs. The initiation of the
// upper one that waited below and its repetition left together then: the server
// answered the one that was of no use any more, and the chain was silent for five
// more seconds, in about every other round.
func TestWGChain_lowerLosesHandshake(t *testing.T) {
	relay := new(initiationRelay)
	chain := newWGChainTo(t, "outer", "10.90.0.1", relay)
	chain.open().Close()
	manager := chain.outer.(interface{ PauseForTest() pause.Manager }).PauseForTest()
	for round := range 8 {
		manager.NetworkPause()
		time.Sleep(50 * time.Millisecond)
		relay.lose.Store(1)
		manager.NetworkWake()
		chain.outer.InterfaceUpdated(t.Context())
		chain.inner.InterfaceUpdated(t.Context())
		time.Sleep(200 * time.Millisecond)
		again := time.AfterFunc(time.Second, func() {
			first, second := chain.inner, chain.outer
			if round%2 == 0 {
				first, second = second, first
			}
			first.InterfaceUpdated(t.Context())
			time.Sleep(5 * time.Millisecond)
			second.InterfaceUpdated(t.Context())
		})
		began := time.Now()
		conn, err := chain.inner.DialContext(t.Context(), N.NetworkTCP, chain.echo)
		require.NoError(t, err)
		_, err = conn.Write([]byte("ping"))
		require.NoError(t, err)
		_, err = io.ReadFull(conn, make([]byte, 4))
		require.NoError(t, err)
		require.Less(t, time.Since(began), 4*time.Second, "round %d", round)
		conn.Close()
		again.Stop()
		time.Sleep(300 * time.Millisecond)
	}
}
