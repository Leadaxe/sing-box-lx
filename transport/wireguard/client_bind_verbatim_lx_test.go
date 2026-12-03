//go:build with_awg

package wireguard

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/wireguard-go/device"
)

// lx: SPEC 026 — a WARP peer (reserved set) with AmneziaWG decoys, through
// ClientBind, the bind of an endpoint with a detour. The decoy i1 imitates a
// QUIC long header; bytes 1-3 are its version. It reaches the wire as
// configured, and only the initiation carries the reserved bytes.
func TestClientBindReservedLeavesBurstVerbatim(t *testing.T) {
	server, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close() })
	serverAddr := server.LocalAddr().(*net.UDPAddr).AddrPort()

	i1 := []byte{0xc0, 0x00, 0x00, 0x00, 0x01, 0x08, 0x11, 0x22, 0x33, 0x44}
	reserved := [3]uint8{0xa1, 0xb2, 0xc3}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	self, peer := genKeypair(t), genKeypair(t)
	bind := NewClientBind(ctx, logger.NOP(), loopbackDialer{listenPort: reserveLoopbackUDPPort(t)}, M.SocksaddrFromNetIP(serverAddr), reserved)
	dev := device.NewDevice(ctx, newChannelTUN("verbatim", 1420), bind, &device.Logger{
		Verbosef: func(string, ...any) {},
		Errorf:   func(string, ...any) {},
	}, 1)
	t.Cleanup(dev.Close)
	ipc := fmt.Sprintf(
		"private_key=%s\njc=2\njmin=16\njmax=16\ni1=<b 0x%s>\nreplace_peers=true\npublic_key=%s\nendpoint=%s\nallowed_ip=10.0.0.2/32\npersistent_keepalive_interval=1\n",
		hex.EncodeToString(self.private[:]), hex.EncodeToString(i1), hex.EncodeToString(peer.public[:]), serverAddr)
	if err = dev.IpcSet(ipc); err != nil {
		t.Fatal(err)
	}
	if err = dev.Up(); err != nil {
		t.Fatal(err)
	}

	// i1, two junk datagrams, the initiation.
	var datagrams [][]byte
	server.SetReadDeadline(time.Now().Add(10 * time.Second))
	for len(datagrams) < 4 {
		buffer := make([]byte, 2048)
		n, _, readErr := server.ReadFromUDP(buffer)
		if readErr != nil {
			t.Fatalf("read datagram %d: %v", len(datagrams), readErr)
		}
		datagrams = append(datagrams, buffer[:n])
	}
	if !bytes.Equal(datagrams[0], i1) {
		t.Fatalf("i1 on the wire is %x, configured %x", datagrams[0], i1)
	}
	for index := 1; index <= 2; index++ {
		if len(datagrams[index]) != 16 || bytes.Equal(datagrams[index][1:4], reserved[:]) {
			t.Fatalf("junk datagram %d: %x", index, datagrams[index])
		}
	}
	initiation := datagrams[3]
	if len(initiation) != device.MessageInitiationSize || initiation[0] != 1 || !bytes.Equal(initiation[1:4], reserved[:]) {
		t.Fatalf("initiation is %d bytes starting with %x, want type 1 followed by reserved %x", len(initiation), initiation[:4], reserved)
	}
}
