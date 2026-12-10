package wireguard

import (
	"context"
	"io"
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"

	"github.com/sagernet/sing-tun"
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

// flowsTestHandler accepts every flow into the stack and holds each TCP
// connection until release is closed, then closes it and reports it done.
type flowsTestHandler struct {
	accepted chan net.Conn
	release  chan struct{}
}

func (h *flowsTestHandler) JudgeFlow(network uint8, source netip.AddrPort, destination netip.AddrPort, firstPacket []byte) tun.FlowVerdict {
	return tun.FlowVerdict{Action: tun.ActionAccept}
}

func (h *flowsTestHandler) NewDNSPacket(payload []byte, source M.Socksaddr, destination M.Socksaddr, writer N.PacketWriter) {
}

func (h *flowsTestHandler) NewConnectionEx(ctx context.Context, conn net.Conn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	_ = N.ReportHandshakeSuccess(conn) // as the router does once the outbound is up
	h.accepted <- conn
	<-h.release
	conn.Close()
	if onClose != nil {
		onClose(nil)
	}
}

func (h *flowsTestHandler) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	conn.Close()
	if onClose != nil {
		onClose(nil)
	}
}

// A connection a peer opens into the stack counts on the accepting side until
// the handler reports it closed (on 1.14 the gVisor gauge counted it too).
func TestActiveTCPFlows_peerOpenedConnectionCounts(t *testing.T) {
	serverPrivate, serverPublic := newPeerStatusKey(t)
	clientPrivate, clientPublic := newPeerStatusKey(t)
	serverPort := freeUDPPort(t)

	handler := &flowsTestHandler{accepted: make(chan net.Conn, 1), release: make(chan struct{})}
	server := startPeerStatusEndpoint(t, EndpointOptions{
		Address:    []netip.Prefix{netip.MustParsePrefix("10.99.4.1/32")},
		PrivateKey: serverPrivate,
		ListenPort: serverPort,
		Handler:    handler,
		UDPTimeout: time.Minute, // a stack with a handler runs a UDP NAT
		Peers: []PeerOptions{{
			PublicKey:  clientPublic,
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.99.4.2/32")},
		}},
	})
	client := startPeerStatusEndpoint(t, EndpointOptions{
		Address:    []netip.Prefix{netip.MustParsePrefix("10.99.4.2/32")},
		PrivateKey: clientPrivate,
		Peers: []PeerOptions{{
			Endpoint:   M.ParseSocksaddr("127.0.0.1:" + strconv.Itoa(int(serverPort))),
			PublicKey:  serverPublic,
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.99.4.1/32")},
		}},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	conn, err := client.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("10.99.4.1:7001"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	select {
	case <-handler.accepted:
	case <-time.After(10 * time.Second):
		t.Fatal("the server stack did not hand the connection to its handler")
	}
	if flows := server.ActiveTCPFlows(); flows != 1 {
		close(handler.release)
		t.Fatalf("a connection opened by the peer: %d flows on the accepting side, want 1", flows)
	}
	close(handler.release)
	deadline := time.Now().Add(5 * time.Second)
	for server.ActiveTCPFlows() != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("after the handler closed it: %d flows, want 0", server.ActiveTCPFlows())
		}
		time.Sleep(10 * time.Millisecond)
	}
}
