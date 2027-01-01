package route

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	R "github.com/sagernet/sing-box/route/rule"
)

// lx: FEATURE 016 — the names the default sniffer lists of the router give.
// The lists themselves are under test: common/sniff only checks a copy.

func ovpnPlainReset() []byte {
	return append([]byte{0x38, 1, 2, 3, 4, 5, 6, 7, 8}, 0, 0, 0, 0, 0)
}

func TestDefaultPacketSniffersLX(t *testing.T) {
	// A handshake initiation with a client id in the reserved bytes (WARP):
	// UTP refuses only the zero ones and takes this for ST_DATA when asked first.
	wireGuard, err := hex.DecodeString("0100cdef" + strings.Repeat("6c3b96c0", 28) + strings.Repeat("00", 32))
	if err != nil {
		t.Fatal(err)
	}
	ike := make([]byte, 228)
	copy(ike, "initiate")
	ike[16], ike[17], ike[18], ike[19] = 33, 0x20, 34, 0x08
	binary.BigEndian.PutUint32(ike[24:], uint32(len(ike)))
	disco := append([]byte("TS\xf0\x9f\x92\xac"), []byte(strings.Repeat("k", 96))...)
	// Mainline DHT ping (BEP 5): valid bencode dictionary with t/y/q/a and a
	// 20-byte id. The first byte is 'd' (0x64), which neither uTP (low nibble
	// is the version, 4 != 1) nor UDPTracker (8-byte magic) claims.
	dht := []byte("d1:ad2:id20:aaaaaaaaaaaaaaaaaaaae1:q4:ping1:t2:aa1:y1:qe")
	utpControl, err := hex.DecodeString("21001ecb6817f2805d044fd700100000dbd03029")
	if err != nil {
		t.Fatal(err)
	}
	trackerControl, err := hex.DecodeString("00000417271019800000000000000001")
	if err != nil {
		t.Fatal(err)
	}
	dnsControl, err := hex.DecodeString("abcd0100000100000000000001610000010001")
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		packet []byte
		want   string
	}{
		"wireguard":   {wireGuard, C.ProtocolWireGuard},
		"openvpn":     {ovpnPlainReset(), C.ProtocolOpenVPN},
		"ike":         {ike, C.ProtocolIKE},
		"disco":       {disco, C.ProtocolTailscaleDisco},
		"sip":         {[]byte("OPTIONS sip:alice@example.com SIP/2.0\r\n\r\n"), C.ProtocolSIP},
		"dht":         {dht, C.ProtocolBitTorrent},
		"dht-error":   {[]byte("d1:eli201e4:faile1:t2:aa1:y1:ee"), C.ProtocolBitTorrent},
		"utp-control": {utpControl, C.ProtocolBitTorrent},
		"tracker":     {trackerControl, C.ProtocolBitTorrent},
		"dns-control": {dnsControl, C.ProtocolDNS},
	} {
		var metadata adapter.InboundContext
		if err := sniff.PeekPacket(context.Background(), &metadata, tc.packet, defaultPacketSniffers...); err != nil {
			t.Errorf("%s: %v", name, err)
		} else if metadata.Protocol != tc.want {
			t.Errorf("%s: named %s", name, metadata.Protocol)
		}
	}
	var metadata adapter.InboundContext
	if err := sniff.UTP(context.Background(), &metadata, wireGuard); err != nil {
		t.Fatal("the vector no longer tells the order: UTP refuses it: ", err)
	}
}

func TestDefaultStreamSniffersLX(t *testing.T) {
	reset := ovpnPlainReset()
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"http":    {[]byte("GET / HTTP/1.1\r\nHost: example.com\r\n\r\n"), C.ProtocolHTTP},
		"sip":     {[]byte("OPTIONS sip:alice@example.com SIP/2.0\r\n\r\n"), C.ProtocolSIP},
		"openvpn": {append([]byte{0, byte(len(reset))}, reset...), C.ProtocolOpenVPN},
	} {
		client, server := net.Pipe()
		go client.Write(tc.data)
		router := &Router{logger: log.NewNOPFactory().NewLogger("router")}
		var metadata adapter.InboundContext
		buffer, _, _, err := router.actionSniff(context.Background(), &metadata, &R.RuleActionSniff{Timeout: time.Second}, server, nil, nil, nil)
		client.Close()
		server.Close()
		if err != nil {
			t.Fatal(name, ": ", err)
		}
		if buffer != nil {
			buffer.Release()
		}
		if metadata.Protocol != tc.want {
			t.Errorf("%s: named %q", name, metadata.Protocol)
		}
	}
}
