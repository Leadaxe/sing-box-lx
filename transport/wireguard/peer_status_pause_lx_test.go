package wireguard

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service/pause"
)

// lx: SPEC 145 — a network pause brings the device Down and the wake brings it
// Up, so the wake starts a new session exactly like Resume does: the status
// must not keep showing the handshake and counters of the destroyed session.
// The pause goes through the real pause manager and the pause handler, on a
// live client/server pair over loopback.

// waitNetworkPaused waits until the pause handler has applied the given state
// under the state mutex, so the Down (or the Up) it guards has run.
func waitNetworkPaused(t *testing.T, e *Endpoint, paused bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		e.stateAccess.Lock()
		applied := e.networkPausedLx == paused
		e.stateAccess.Unlock()
		if applied {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the pause handler did not apply paused=%v", paused)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitClientHandshake sends a datagram into the tunnel until the client sees a
// handshake no older than notBefore, and returns that status.
func waitClientHandshake(t *testing.T, client *Endpoint, packetConn net.PacketConn, target net.Addr, notBefore time.Time) adapter.PeerStatus {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		_, _ = packetConn.WriteTo([]byte("ping"), target)
		statuses := client.PeerStatuses()
		if len(statuses) == 1 && !statuses[0].LastHandshake.IsZero() &&
			!statuses[0].LastHandshake.Before(notBefore.Truncate(time.Second)) {
			return statuses[0]
		}
		if time.Now().After(deadline) {
			t.Fatalf("no handshake after %v: %+v", notBefore, statuses)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestPeerStatuses_networkWakeStartsSession(t *testing.T) {
	serverPrivate, serverPublic := newPeerStatusKey(t)
	clientPrivate, clientPublic := newPeerStatusKey(t)
	serverPort := freeUDPPort(t)
	startPeerStatusEndpoint(t, EndpointOptions{
		Address:    []netip.Prefix{netip.MustParsePrefix("10.99.3.1/32")},
		PrivateKey: serverPrivate,
		ListenPort: serverPort,
		Peers: []PeerOptions{{
			PublicKey:  clientPublic,
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.99.3.2/32")},
		}},
	})
	ctx := pause.WithDefaultManager(context.Background())
	client := startPeerStatusEndpoint(t, EndpointOptions{
		Context:    ctx,
		Address:    []netip.Prefix{netip.MustParsePrefix("10.99.3.2/32")},
		PrivateKey: clientPrivate,
		Peers: []PeerOptions{{
			Endpoint:   M.ParseSocksaddr("127.0.0.1:" + strconv.Itoa(int(serverPort))),
			PublicKey:  serverPublic,
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.99.3.1/32")},
		}},
	})
	manager := pause.ManagerFromContext(ctx)

	packetConn, err := client.ListenPacket(context.Background(), M.ParseSocksaddr("10.99.3.1:9"))
	if err != nil {
		t.Fatal(err)
	}
	defer packetConn.Close()
	target := M.ParseSocksaddr("10.99.3.1:9").UDPAddr()
	beforePause := waitClientHandshake(t, client, packetConn, target, time.Time{})

	manager.NetworkPause()
	waitNetworkPaused(t, client, true)
	if paused := client.PeerStatuses(); len(paused) != 1 || !paused[0].LastHandshake.Equal(beforePause.LastHandshake) {
		t.Fatalf("while paused the previous session is still reported: %+v", paused)
	}

	woken := time.Now()
	manager.NetworkWake()
	waitNetworkPaused(t, client, false)
	afterWake := client.PeerStatuses()
	if len(afterWake) != 1 || !afterWake[0].LastHandshake.IsZero() || afterWake[0].SessionRxBytes != 0 ||
		afterWake[0].RxBytes < beforePause.RxBytes {
		t.Fatalf("after the network wake: no handshake, session rx from zero, totals kept: before %+v after %+v", beforePause, afterWake)
	}
	fresh := waitClientHandshake(t, client, packetConn, target, woken)
	if fresh.SessionRxBytes == 0 || fresh.SessionRxBytes >= fresh.RxBytes {
		t.Fatalf("the new session counts from the wake: %+v", fresh)
	}
}
