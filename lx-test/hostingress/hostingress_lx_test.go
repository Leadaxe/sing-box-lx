//go:build with_lx_command

// Package hostingress is the end-to-end stand of SPEC 188: a peer opens
// connections to the tunnel address of the device over a real tunnel on loopback,
// and a stand-in for the tun port records what would reach the applications.
//
// When upstream asks route.rules itself, the checks of this package decide whether
// our patch can go (SPECS/TASKS/188-HOST_INGRESS_RULES/SPEC.md, "When we remove it").
package hostingress

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/refusal"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	singjson "github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

const (
	device4, device6 = "10.99.0.1", "fd99::1"
	peer4, peer6     = "10.99.0.2", "fd99::2"
	tun4, tun6       = "172.19.0.1", "fdfe:dcba:9876::1"

	ruleClosed  = `{"inbound":"tunnel","action":"reject"}`
	ruleDevice  = `{"inbound":"tunnel","ip_cidr":["127.0.0.0/8","::1/128"],"outbound":"direct"}`
	ruleSniff   = `{"action":"sniff"}`
	ruleDNS     = `{"type":"logical","mode":"or","rules":[{"protocol":"dns"},{"port":53}],"action":"hijack-dns"}`
	ruleKDE     = `{"inbound":"tunnel","network":"udp","port":1716,"outbound":"direct"}`
	ruleNoSSH   = `{"protocol":"ssh","action":"reject"}`
	ruleAllowed = ruleDevice + "," + ruleClosed
)

// The six checks of the spec, over WireGuard, for every protocol and IP version.
func TestHostIngress(t *testing.T) {
	for _, testCase := range []struct {
		name, rules string
		delivered   bool
		rule        string // of the entries in the connection list
	}{
		{"1 closed", ruleClosed, false, ""},
		{"2 access to the device", ruleAllowed, true, "direct"},
		{"3 sniff, closed", ruleSniff + "," + ruleDNS + "," + ruleClosed, false, ""},
		{"4 sniff, access to the device", ruleSniff + "," + ruleDNS + "," + ruleAllowed, true, "direct"},
		{"5 no rule, final is a tunnel", "", true, "device"},
		{"KDE Connect, no rule for TCP", ruleKDE, true, ""},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			s := newStand(t, wireGuardPair(t), testCase.rules)
			s.check(t, testCase.delivered, testCase.rule, true)
		})
	}
}

// Every other tunnel type that has a server side in the core calls the same
// function with a context of its own.
func TestHostIngressTunnelTypes(t *testing.T) {
	for _, tunnel := range []struct {
		name string
		pair func(t *testing.T) string
		ipv6 bool
	}{
		{"openvpn", openVPNPair, true},
		{"ikev2", ikev2Pair, true},
		{"masque", masquePair, true},
	} {
		t.Run(tunnel.name, func(t *testing.T) {
			pair := tunnel.pair(t)
			t.Run("closed", func(t *testing.T) {
				newStand(t, pair, ruleClosed).check(t, false, "", tunnel.ipv6)
			})
			t.Run("access to the device", func(t *testing.T) {
				newStand(t, pair, ruleAllowed).check(t, true, "direct", tunnel.ipv6)
			})
		})
	}
}

// The two types without a server side in the core: the rules find the endpoint by
// the tag in the context it passes to adapter.JudgeHostFlow (E3).
func TestHostIngressContextTag(t *testing.T) {
	for _, testCase := range []struct{ options, field string }{
		{`{"type":"tailscale","tag":"tunnel","state_directory":"` + t.TempDir() + `"}`, "ctx"},
		{`{"type":"openconnect","tag":"tunnel","server":"https://127.0.0.1:1"}`, "loopContext"},
	} {
		ctx := include.Context(context.Background())
		options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(`{"log":{"disabled":true},"endpoints":[`+testCase.options+`]}`))
		require.NoError(t, err)
		instance, err := box.New(box.Options{Context: ctx, Options: options})
		require.NoError(t, err)
		endpoint, loaded := instance.Outbound().Outbound("tunnel")
		require.True(t, loaded)
		field := reflect.ValueOf(endpoint).Elem().FieldByName(testCase.field)
		require.True(t, field.IsValid(), testCase.options)
		metadata := adapter.ContextFrom(*(*context.Context)(field.Addr().UnsafePointer()))
		require.NotNil(t, metadata, testCase.options)
		require.Equal(t, "tunnel", metadata.Outbound)
		instance.Close()
	}
}

// A name rule above the allowing one (S11): the full pass decides, the sender is
// loopback.
func TestHostIngressFullPass(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	s := newStand(t, wireGuardPair(t), ruleSniff+","+ruleNoSSH+","+ruleAllowed)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := s.peer.DialContext(ctx, "tcp", M.SocksaddrFrom(netip.MustParseAddr(device4), uint16(listener.Addr().(*net.TCPAddr).Port)))
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.Write([]byte("GET / HTTP/1.1\r\nHost: a.test\r\n\r\n"))
	require.NoError(t, err)
	require.NoError(t, listener.(*net.TCPListener).SetDeadline(time.Now().Add(10*time.Second)))
	accepted, err := listener.Accept()
	require.NoError(t, err)
	defer accepted.Close()
	require.True(t, netip.MustParseAddrPort(accepted.RemoteAddr().String()).Addr().IsLoopback())
	require.Empty(t, s.port.packets())
}

// E1, I3: without a tun port of the device the pass steps aside, as with
// `stack: system`. The full pass still refuses once and still dials loopback.
func TestHostIngressWithoutPort(t *testing.T) {
	pair := wireGuardPair(t)
	t.Run("closed", func(t *testing.T) {
		s := newStandWithPort(t, pair, ruleClosed, nil)
		for _, f := range []flow{{"tcp", false}, {"tcp", true}, {"udp", false}, {"udp", true}} {
			s.send(t, f)
		}
		refused := func() map[string]int64 {
			counts := make(map[string]int64)
			entries, _ := s.refused.Changes(new(refusal.Cursor))
			for _, entry := range entries {
				// the full pass knows the destination as loopback (A2)
				require.True(t, entry.Destination.Addr.IsLoopback())
				counts[fmt.Sprint(entry.Network, " ", entry.Source.Addr)] += entry.Count
			}
			return counts
		}
		want := map[string]int64{"tcp " + peer4: 1, "tcp " + peer6: 1, "udp " + peer4: 1, "udp " + peer6: 1}
		require.Eventually(t, func() bool { return len(refused()) == len(want) }, 5*time.Second, 10*time.Millisecond)
		require.Equal(t, want, refused())
	})
	t.Run("access to the device", func(t *testing.T) {
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		require.NoError(t, err)
		defer listener.Close()
		s := newStandWithPort(t, pair, ruleAllowed, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		conn, err := s.peer.DialContext(ctx, "tcp", M.SocksaddrFrom(netip.MustParseAddr(device4), uint16(listener.Addr().(*net.TCPAddr).Port)))
		require.NoError(t, err)
		defer conn.Close()
		require.NoError(t, listener.(*net.TCPListener).SetDeadline(time.Now().Add(10*time.Second)))
		accepted, err := listener.Accept()
		require.NoError(t, err)
		defer accepted.Close()
		require.True(t, netip.MustParseAddrPort(accepted.RemoteAddr().String()).Addr().IsLoopback())
	})
}

// D3, V3: the repeats of a refused packet are neither judged nor recorded again.
func TestHostIngressRefusedOnce(t *testing.T) {
	s := newStand(t, wireGuardPair(t), ruleClosed)
	destination := M.SocksaddrFrom(netip.MustParseAddr(device4), 1716)
	conn, err := s.peer.ListenPacket(context.Background(), destination)
	require.NoError(t, err)
	defer conn.Close()
	for range 20 {
		_, err = conn.WriteTo([]byte("hello"), destination.UDPAddr())
		require.NoError(t, err)
		time.Sleep(5 * time.Millisecond)
	}
	// a later flow is refused after them
	s.send(t, flow{"icmp", false})
	s.waitRefusal(t, flow{"icmp", false})
	s.waitRefusal(t, flow{"udp", false})
	require.Empty(t, s.port.packets())
}

// 6: a delivered flow is closed from the connection list.
func TestHostIngressCloseFromList(t *testing.T) {
	s := newStand(t, wireGuardPair(t), "")
	s.send(t, flow{"udp", false})
	entry := s.entry(t, flow{"udp", false})
	require.Equal(t, "no rule", entry.Rule.String())
	response, err := http.Get("http://" + s.controller + "/connections")
	require.NoError(t, err)
	defer response.Body.Close()
	listed, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Contains(t, string(listed), `"rule":"no rule =\u003e device"`)
	require.Contains(t, string(listed), `"chains":["device"]`)
	require.NoError(t, s.traffic.Connection(entry.ID).Close())
	require.Eventually(t, func() bool {
		return s.traffic.ConnectionsLen() == 0 && len(s.traffic.ClosedConnections()) == 1
	}, 5*time.Second, 10*time.Millisecond)
	upload, _ := s.traffic.RuleTrafficLx(s.router.Rules())
	require.Equal(t, []int64{0}, upload, "the bytes are not those of route.final")
}

type flow struct {
	network string
	ipv6    bool
}

func (f flow) String() string {
	if f.ipv6 {
		return f.network + "6"
	}
	return f.network + "4"
}

func (f flow) pick(ipv4 string, ipv6 string) netip.Addr {
	if f.ipv6 {
		return netip.MustParseAddr(ipv6)
	}
	return netip.MustParseAddr(ipv4)
}

type stand struct {
	controller string
	router     adapter.Router
	peer       adapter.Outbound
	port       *hostPort
	traffic    *trafficcontrol.Manager
	refused    *refusal.Store
}

func (s *stand) check(t *testing.T, delivered bool, outbound string, ipv6 bool) {
	for _, network := range []string{"tcp", "udp", "icmp"} {
		for _, version := range []bool{false, true} {
			if version && !ipv6 {
				continue
			}
			f := flow{network, version}
			t.Run(f.String(), func(t *testing.T) {
				s.send(t, f)
				if !delivered {
					// the record of the refusal shows that the packet came and was judged
					s.waitRefusal(t, f)
					require.Empty(t, s.port.packets())
					return
				}
				want := fmt.Sprint(f.network, " ", f.pick(peer4, peer6), " -> ", f.pick(tun4, tun6))
				require.Eventually(t, func() bool { return s.port.packets()[want] > 0 }, 5*time.Second, 10*time.Millisecond, "%s is not in %v", want, s.port.packets())
				entry := s.entry(t, f)
				if outbound != "" {
					require.Equal(t, outbound, entry.Outbound)
				}
				require.Equal(t, "tunnel", entry.Metadata.Inbound)
				require.Positive(t, entry.Upload.Load())
			})
		}
	}
}

// send opens a flow of the peer to the device; nobody answers it.
func (s *stand) send(t *testing.T, f flow) {
	destination := M.SocksaddrFrom(f.pick(device4, device6), 1716)
	switch f.network {
	case "tcp":
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		done := make(chan struct{})
		go func() {
			defer close(done)
			conn, err := s.peer.DialContext(ctx, "tcp", destination)
			if err == nil {
				conn.Close()
			}
		}()
		t.Cleanup(func() { cancel(); <-done })
	case "udp":
		conn, err := s.peer.ListenPacket(context.Background(), destination)
		require.NoError(t, err)
		t.Cleanup(func() { conn.Close() })
		_, err = conn.WriteTo([]byte("hello"), destination.UDPAddr())
		require.NoError(t, err)
	case "icmp":
		require.NoError(t, s.peer.(tun.Port).WritePackets([][]byte{echoRequest(f.pick(peer4, peer6), destination.Addr)}))
	}
}

func (s *stand) entry(t *testing.T, f flow) (found *trafficcontrol.TrackerMetadata) {
	require.Eventually(t, func() bool {
		for _, entry := range s.traffic.Connections() {
			if entry.Metadata.Network == f.network && entry.Metadata.Source.Addr == f.pick(peer4, peer6) && entry.Metadata.Destination.Addr == f.pick(device4, device6) {
				found = entry
				return true
			}
		}
		return false
	}, 5*time.Second, 10*time.Millisecond, "%s is not in the connection list", f)
	return found
}

func (s *stand) waitRefusal(t *testing.T, f flow) {
	require.Eventually(t, func() bool {
		entries, _ := s.refused.Changes(new(refusal.Cursor))
		for _, entry := range entries {
			if entry.Network == f.network && entry.Inbound == "tunnel" && entry.Source.Addr == f.pick(peer4, peer6) && entry.Destination.Addr == f.pick(device4, device6) {
				return entry.Count == 1
			}
		}
		return false
	}, 5*time.Second, 10*time.Millisecond, "%s is not among the refusals", f)
}

func newStand(t *testing.T, endpoints string, rules string) *stand {
	return newStandWithPort(t, endpoints, rules, &hostPort{seen: make(map[string]int)})
}

func newStandWithPort(t *testing.T, endpoints string, rules string, port *hostPort) *stand {
	controller := fmt.Sprint("127.0.0.1:", freePort(t))
	ctx := include.Context(context.Background())
	options, err := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(`{
"log":{"level":"debug","output":"`+t.TempDir()+`/box.log"},
"experimental":{"clash_api":{"external_controller":"`+controller+`"}},
"endpoints":[`+endpoints+`],
"outbounds":[{"type":"direct","tag":"direct"},{"type":"socks","tag":"vpn","server":"127.0.0.1","server_port":9}],
"route":{"final":"vpn","rules":[`+rules+`]}}`))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	t.Cleanup(func() { instance.Close() })
	require.NoError(t, instance.Start())
	s := &stand{
		controller: controller,
		router:     instance.Router(),
		port:       port,
		traffic:    service.PtrFromContext[trafficcontrol.Manager](ctx),
		refused:    service.PtrFromContext[refusal.Store](ctx),
	}
	if port != nil {
		instance.Network().RegisterHostPort(port)
	}
	s.peer, _ = instance.Outbound().Outbound("peer")
	require.NotNil(t, s.peer)
	require.Eventually(t, func() bool { // a client gets its address when the tunnel is up
		ipv4, _ := s.peer.(tun.Port).PortAddresses()
		return ipv4 == netip.MustParseAddr(peer4)
	}, 10*time.Second, 10*time.Millisecond, "the tunnel is not up")
	require.NotNil(t, s.traffic)
	require.NotNil(t, s.refused)
	return s
}

// hostPort stands in for the tun of the device.
type hostPort struct {
	access sync.Mutex
	seen   map[string]int
}

func (p *hostPort) RoutedPort() {}

func (p *hostPort) PortAddresses() (netip.Addr, netip.Addr) {
	return netip.MustParseAddr(tun4), netip.MustParseAddr(tun6)
}

func (p *hostPort) PortMTU() uint32               { return 1500 }
func (p *hostPort) AttachReturn(tun.Return) error { return nil }
func (p *hostPort) DetachReturn(tun.Return) error { return nil }

func (p *hostPort) WritePackets(packets [][]byte) error {
	p.access.Lock()
	defer p.access.Unlock()
	for _, packet := range packets {
		protocol, source, destination := packet[9], packet[12:16], packet[16:20]
		if packet[0]>>4 == 6 {
			protocol, source, destination = packet[6], packet[8:24], packet[24:40]
		}
		network := map[uint8]string{1: "icmp", 6: "tcp", 17: "udp", 58: "icmp"}[protocol]
		from, _ := netip.AddrFromSlice(source)
		to, _ := netip.AddrFromSlice(destination)
		p.seen[fmt.Sprint(network, " ", from, " -> ", to)]++
	}
	return nil
}

func (p *hostPort) packets() map[string]int {
	p.access.Lock()
	defer p.access.Unlock()
	packets := make(map[string]int, len(p.seen))
	for packet, count := range p.seen {
		packets[packet] = count
	}
	return packets
}

func echoRequest(source netip.Addr, destination netip.Addr) []byte {
	if source.Is4() {
		packet := []byte{0x45, 0, 0, 28, 0, 1, 0, 0, 64, 1, 0, 0}
		packet = append(append(packet, source.AsSlice()...), destination.AsSlice()...)
		binary.BigEndian.PutUint16(packet[10:], checksum(packet))
		return append(packet, echo(8, nil)...)
	}
	message := echo(128, append(append(source.AsSlice(), destination.AsSlice()...), 0, 0, 0, 8, 0, 0, 0, 58))
	packet := []byte{0x60, 0, 0, 0, 0, 8, 58, 64}
	packet = append(append(packet, source.AsSlice()...), destination.AsSlice()...)
	return append(packet, message...)
}

func echo(messageType byte, pseudoHeader []byte) []byte {
	message := []byte{messageType, 0, 0, 0, 0, 7, 0, 1}
	binary.BigEndian.PutUint16(message[2:], checksum(append(pseudoHeader, message...)))
	return message
}

func checksum(content []byte) uint16 {
	var sum uint32
	for i := 0; i < len(content); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(content[i:]))
	}
	for sum>>16 != 0 {
		sum = sum&0xffff + sum>>16
	}
	return ^uint16(sum)
}

// freePort is free for both TCP and UDP.
func freePort(t *testing.T) int {
	for range 100 {
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		require.NoError(t, err)
		port := listener.Addr().(*net.TCPAddr).Port
		conn, err := net.ListenPacket("udp4", listener.Addr().String())
		listener.Close()
		if err != nil {
			continue
		}
		conn.Close()
		return port
	}
	t.Fatal("no free port")
	return 0
}

func wireGuardPair(t *testing.T) string {
	deviceKey, err := wgtypes.GeneratePrivateKey()
	require.NoError(t, err)
	peerKey, err := wgtypes.GeneratePrivateKey()
	require.NoError(t, err)
	port := freePort(t)
	return fmt.Sprintf(`{"type":"wireguard","tag":"tunnel","address":["10.99.0.1/32","fd99::1/128"],"private_key":"%s","listen_port":%d,"peers":[{"public_key":"%s","allowed_ips":["10.99.0.2/32","fd99::2/128"]}]},
{"type":"wireguard","tag":"peer","address":["10.99.0.2/32","fd99::2/128"],"private_key":"%s","peers":[{"address":"127.0.0.1","port":%d,"public_key":"%s","allowed_ips":["0.0.0.0/0","::/0"]}]}`,
		deviceKey, port, peerKey.PublicKey(), peerKey, port, deviceKey.PublicKey())
}

func openVPNPair(t *testing.T) string {
	secret := make([]byte, 256)
	_, err := rand.Read(secret)
	require.NoError(t, err)
	lines := []string{"-----BEGIN OpenVPN Static key V1-----"}
	for i := 0; i < len(secret); i += 16 {
		lines = append(lines, hex.EncodeToString(secret[i:i+16]))
	}
	key, _ := json.Marshal(append(lines, "-----END OpenVPN Static key V1-----"))
	port := freePort(t)
	common := fmt.Sprintf(`"mode":"static_key","network":"tcp","static_key":%s,"cipher":"AES-256-CBC","auth":"SHA256"`, key)
	return fmt.Sprintf(`{"type":"openvpn-server","tag":"tunnel","listen":"127.0.0.1","listen_port":%d,"address":["10.99.0.1/30","fd99::1/64"],"peer_address":"10.99.0.2","peer_address_ipv6":"fd99::2",%s},
{"type":"openvpn-client","tag":"peer","server":"127.0.0.1","server_port":%d,"address":["10.99.0.2/30","fd99::2/64"],"peer_address":"10.99.0.1","peer_address_ipv6":"fd99::1",%s}`, port, common, port, common)
}

func ikev2Pair(t *testing.T) string {
	port, natPort := freePort(t), freePort(t)
	return fmt.Sprintf(`{"type":"ikev2-server","tag":"tunnel","listen":"127.0.0.1","listen_port":%d,"nat_traversal_port":%d,"local_id":"device.test","pre_shared_key":"stand","address":["10.99.0.1/24","fd99::1/64"]},
{"type":"ikev2-client","tag":"peer","server":"127.0.0.1","server_port":%d,"nat_traversal_port":%d,"transport":"udp","local_id":"peer.test","remote_id":"device.test","pre_shared_key":"stand"}`, port, natPort, port, natPort)
}

func masquePair(t *testing.T) string {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "device.test"},
		DNSNames:     []string{"device.test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	require.NoError(t, err)
	keyContent, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	lines := func(blockType string, content []byte) string {
		encoded, _ := json.Marshal(strings.Split(strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: content}))), "\n"))
		return string(encoded)
	}
	port := freePort(t)
	return fmt.Sprintf(`{"type":"masque-server","tag":"tunnel","listen":"127.0.0.1","listen_port":%d,"version":[2],"address":["10.99.0.1/24","fd99::1/64"],"tls":{"enabled":true,"server_name":"device.test","certificate":%s,"key":%s}},
{"type":"masque-client","tag":"peer","server":"127.0.0.1","server_port":%d,"version":2,"tls":{"enabled":true,"server_name":"device.test","certificate":%s}}`,
		port, lines("CERTIFICATE", certificate), lines("PRIVATE KEY", keyContent), port, lines("CERTIFICATE", certificate))
}
