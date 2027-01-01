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

// chainRelays are the relays of a chain and what makes it differ from a usual one.
type chainRelays struct {
	outer, inner  initiationRelay
	outerOptions  string // of the endpoint `outer`, with a comma at the end
	clientOptions string // of the box, the same
	chain         bool   // `inner` gets its way from an outbound `chain`, not from `detour`
}

// initiationRelay stands in front of a WireGuard server 60 ms away, loses as many
// initiations as it is told to and notes when the others come.
type initiationRelay struct {
	lose    atomic.Int32
	access  sync.Mutex
	arrived []time.Time
}

// requireApart checks that no initiation has come right behind another one.
func (r *initiationRelay) requireApart(t *testing.T) {
	t.Helper()
	r.access.Lock()
	defer r.access.Unlock()
	require.NotEmpty(t, r.arrived)
	for i := 1; i < len(r.arrived); i++ {
		require.Greater(t, r.arrived[i].Sub(r.arrived[i-1]), 50*time.Millisecond, "initiation %d", i)
	}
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
			if datagram[0] == 1 {
				if r.lose.Add(-1) >= 0 {
					continue
				}
				r.access.Lock()
				r.arrived = append(r.arrived, time.Now())
				r.access.Unlock()
			}
			if conn := serverOf(client); conn != nil {
				time.AfterFunc(delay, func() { conn.Write(datagram[:n]) })
			}
		}
	}()
	return front.LocalAddr().(*net.UDPAddr).Port
}

// networkAgain is the second report of Android about the same network.
func (c *wgChain) networkAgain(upperFirst bool) {
	first, second := c.outer, c.inner
	if upperFirst {
		first, second = second, first
	}
	first.InterfaceUpdated(c.t.Context())
	time.Sleep(5 * time.Millisecond)
	second.InterfaceUpdated(c.t.Context())
}

// recovers opens a connection and checks that it answers within limit.
func (c *wgChain) recovers(limit time.Duration) {
	c.t.Helper()
	began := time.Now()
	conn, err := c.inner.DialContext(c.t.Context(), N.NetworkTCP, c.echo)
	require.NoError(c.t, err)
	defer conn.Close()
	_, err = conn.Write([]byte("ping"))
	require.NoError(c.t, err)
	_, err = io.ReadFull(conn, make([]byte, 4))
	require.NoError(c.t, err)
	require.Less(c.t, time.Since(began), limit)
}

// losesHandshake: the lower endpoint loses its first handshake in the new network,
// and the second report makes both endpoints repeat theirs. The initiation of the
// upper one that waited below and its repetition left together then: the server
// answered the one that was of no use any more, and the chain was silent for five
// more seconds, in about every other round.
func (c *wgChain) losesHandshake(relays *chainRelays, rounds int) {
	c.open().Close()
	manager := c.outer.(interface{ PauseForTest() pause.Manager }).PauseForTest()
	for round := range rounds {
		manager.NetworkPause()
		time.Sleep(50 * time.Millisecond)
		relays.outer.lose.Store(1)
		manager.NetworkWake()
		c.outer.InterfaceUpdated(c.t.Context())
		c.inner.InterfaceUpdated(c.t.Context())
		time.Sleep(200 * time.Millisecond)
		again := time.AfterFunc(time.Second, func() { c.networkAgain(round%2 == 1) })
		c.recovers(4 * time.Second)
		again.Stop()
		time.Sleep(300 * time.Millisecond)
	}
	relays.inner.requireApart(c.t)
}

func TestWGChain_lowerLosesHandshake(t *testing.T) {
	relays := new(chainRelays)
	newWGChainTo(t, "outer", "10.90.0.1", relays).losesHandshake(relays, 6)
}

// The handshake of the lower endpoint gives up after three seconds and drops its
// queue. The repetition of the upper one five seconds after the first has to start
// it anew: nothing would come for one that waited for a session then.
func TestWGChain_lowerGivesUp(t *testing.T) {
	relays := &chainRelays{outerOptions: `"rekey_timeout":1,"max_handshake_attempts":1,`}
	chain := newWGChainTo(t, "outer", "10.90.0.1", relays)
	relays.outer.lose.Store(3)
	chain.recovers(6500 * time.Millisecond)
	relays.inner.requireApart(t)
}

// Both endpoints sleep, and the network changes meanwhile. The lower one still has
// its session when the first initiation of the upper one is made, and forgets it
// when that initiation wakes it.
func TestWGChain_lowerWokenInAnotherNetwork(t *testing.T) {
	relays := new(chainRelays)
	chain := newWGChainTo(t, "outer", "10.90.0.1", relays)
	chain.open().Close()
	for round := range 3 {
		chain.requireBothSleep()
		chain.networkAgain(false)
		time.Sleep(200 * time.Millisecond)
		relays.outer.lose.Store(1)
		again := time.AfterFunc(time.Second, func() { chain.networkAgain(round%2 == 1) })
		chain.recovers(4 * time.Second)
		again.Stop()
	}
	relays.inner.requireApart(t)
}
