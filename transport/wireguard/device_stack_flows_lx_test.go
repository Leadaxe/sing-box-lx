package wireguard

import (
	"context"
	"io"
	"net/netip"
	"strconv"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 020 (issue #75) — the idle gate's "live TCP flows" count on a real
// client/server pair over loopback. A quiet established connection (a push
// socket) must keep the count at one; closing it must bring the count back to
// zero, so the endpoint is idle again at once.
func TestActiveTCPFlows_quietConnectionCounts(t *testing.T) {
	serverPrivate, serverPublic := newPeerStatusKey(t)
	clientPrivate, clientPublic := newPeerStatusKey(t)
	serverPort := freeUDPPort(t)

	server := startPeerStatusEndpoint(t, EndpointOptions{
		Address:    []netip.Prefix{netip.MustParsePrefix("10.99.3.1/32")},
		PrivateKey: serverPrivate,
		ListenPort: serverPort,
		Peers: []PeerOptions{{
			PublicKey:  clientPublic,
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.99.3.2/32")},
		}},
	})
	client := startPeerStatusEndpoint(t, EndpointOptions{
		Address:    []netip.Prefix{netip.MustParsePrefix("10.99.3.2/32")},
		PrivateKey: clientPrivate,
		Peers: []PeerOptions{{
			Endpoint:   M.ParseSocksaddr("127.0.0.1:" + strconv.Itoa(int(serverPort))),
			PublicKey:  serverPublic,
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.99.3.1/32")},
		}},
	})

	serverDevice, isStack := server.loadTunDevice().(*stackDevice)
	if !isStack {
		t.Fatalf("server device is %T, want the userspace stack", server.loadTunDevice())
	}
	listener, err := serverDevice.stack.ListenTCP(netip.MustParseAddrPort("10.99.3.1:7000"))
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan error, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			accepted <- acceptErr
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("hi"))
		accepted <- nil
		// Stays quiet until the client goes away.
		_, _ = io.Copy(io.Discard, conn)
	}()

	if flows := client.ActiveTCPFlows(); flows != 0 {
		t.Fatalf("before any connection: %d flows", flows)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("10.99.3.1:7000"))
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	greeting := make([]byte, 2)
	if _, err = io.ReadFull(conn, greeting); err != nil {
		t.Fatal(err)
	}
	if err = <-accepted; err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // quiet: no bytes move
	if flows := client.ActiveTCPFlows(); flows != 1 {
		t.Fatalf("a quiet established connection: %d flows, want 1", flows)
	}
	_ = conn.Close()
	_ = conn.Close() // a second Close must not count twice
	if flows := client.ActiveTCPFlows(); flows != 0 {
		t.Fatalf("after close: %d flows, want 0", flows)
	}
}
