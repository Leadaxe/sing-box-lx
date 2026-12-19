//go:build with_lx_command

package daemon

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/refusal"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
	"google.golang.org/grpc"
)

// lx: SPECS/TASKS/189-REFUSED_CONNECTIONS — refusals over a real box, read back
// through SubscribeRefused. Test names carry the rule numbers of ALGORITHM.md.

const refusedConfig = `{
  "log": {"disabled": true},
  "dns": {
    "servers": [{"type": "local", "tag": "local"}],
    "rules": [
      {"domain": ["refused.dns.test"], "action": "reject"},
      {"domain": ["dropped.dns.test"], "action": "reject", "method": "drop"},
      {"domain": ["answered.dns.test"], "action": "predefined", "rcode": "NXDOMAIN"}
    ]
  },
  "outbounds": [
    {"type": "direct", "tag": "direct"},
    {"type": "selector", "tag": "sel", "outbounds": ["direct"]}
  ],
  "route": {
    "final": "sel",
    "rules": [
      {"ip_cidr": ["10.0.0.1/32"], "action": "reject"},
      {"ip_cidr": ["10.0.0.2/32"], "action": "reject", "method": "drop"},
      {"ip_cidr": ["10.0.0.3/32"], "action": "reject", "method": "reply"},
      {"ip_cidr": ["10.0.0.4/32"], "action": "sniff", "timeout": "1s"},
      {"domain": ["ads.test"], "action": "reject"},
      {"ip_cidr": ["127.0.0.1/32"], "action": "route", "outbound": "sel"}
    ]
  }
}`

type refusedStream struct {
	grpc.ServerStream
	ctx     context.Context
	updates chan *RefusedUpdate
}

func (s *refusedStream) Context() context.Context { return s.ctx }

func (s *refusedStream) Send(update *RefusedUpdate) error {
	s.updates <- update
	return nil
}

func subscribeRefused(t *testing.T, s *StartedService) *refusedStream {
	t.Helper()
	if s.ctx == nil {
		s.ctx = context.Background()
	}
	ctx, cancel := context.WithCancel(context.Background())
	stream := &refusedStream{ctx: ctx, updates: make(chan *RefusedUpdate, 16)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = s.SubscribeRefused(&SubscribeRefusedRequest{Interval: 1}, stream)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return stream
}

func (s *refusedStream) next(t *testing.T) *RefusedUpdate {
	t.Helper()
	select {
	case update := <-s.updates:
		return update
	case <-time.After(5 * time.Second):
		t.Fatal("no update")
		return nil
	}
}

func refusedSnapshot(t *testing.T, s *StartedService) []*RefusedEntry {
	t.Helper()
	update := subscribeRefused(t, s).next(t)
	if !update.Snapshot {
		t.Fatal("the first update is not a snapshot")
	}
	return update.Entries
}

func expectOne(t *testing.T, entries []*RefusedEntry) *RefusedEntry {
	t.Helper()
	if len(entries) != 1 {
		t.Fatalf("entries = %v, want one", entries)
	}
	return entries[0]
}

func tunMetadata(network string, destination string) adapter.InboundContext {
	return adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: "tun",
		Network:     network,
		Source:      M.ParseSocksaddr("172.19.0.2:40000"),
		Destination: M.ParseSocksaddr(destination),
		ProcessInfo: &adapter.ConnectionOwner{UserId: 10100, PackageNames: []string{"com.example"}},
	}
}

// R1 after sniff, with the name that the sniffer found; I1: not in the
// connection list.
func TestRefused_R1_AfterSniff_LX(t *testing.T) {
	s, router, _ := ruleHitsServiceWith(t, refusedConfig)
	for range 3 {
		client, server := net.Pipe()
		done := make(chan struct{})
		go client.Write([]byte("GET / HTTP/1.1\r\nHost: ads.test\r\n\r\n"))
		router.RouteConnectionEx(context.Background(), server, tunMetadata(N.NetworkTCP, "10.0.0.4:80"), func(error) { close(done) })
		waitDone(t, done)
		client.Close()
	}
	entry := expectOne(t, refusedSnapshot(t, s))
	if entry.Count != 3 || entry.Network != "tcp" || entry.Domain != "ads.test" || entry.Destination != "10.0.0.4:80" ||
		entry.Protocol != "http" || entry.RuleIndex != 4 || entry.Rule == "" || entry.Method != "reject" ||
		entry.Inbound != "tun-in" || entry.Source != "172.19.0.2:40000" || entry.ProcessInfo.GetPackageNames()[0] != "com.example" ||
		entry.FirstAt == 0 || entry.LastAt < entry.FirstAt {
		t.Fatalf("entry = %v", entry)
	}
	manager := s.instance.trafficManager
	if len(manager.Connections()) != 0 || len(manager.ClosedConnections()) != 0 {
		t.Fatal("I1: a refusal got into the connection list")
	}
	route, _ := counts(t, s)
	if route[4] != 3 {
		t.Fatalf("I2: rule counters = %v", route)
	}
}

func TestRefused_R1_UDP_LX(t *testing.T) {
	s, router, _ := ruleHitsServiceWith(t, refusedConfig)
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer packetConn.Close()
	done := make(chan struct{})
	router.RoutePacketConnectionEx(context.Background(), bufio.NewPacketConn(packetConn), tunMetadata(N.NetworkUDP, "10.0.0.1:443"), func(error) { close(done) })
	waitDone(t, done)
	if entry := expectOne(t, refusedSnapshot(t, s)); entry.Network != "udp" || entry.RuleIndex != 0 {
		t.Fatalf("entry = %v", entry)
	}
}

// R2: the early pass, TCP, UDP and ping; R5: what is not a refusal.
func TestRefused_R2_R5_PreMatch_LX(t *testing.T) {
	s, router, _ := ruleHitsServiceWith(t, refusedConfig)
	pre := func(network, destination string) adapter.PreMatchAction {
		return router.PreMatch(tunMetadata(network, destination), nil).Action
	}
	for _, network := range []string{N.NetworkTCP, N.NetworkUDP, N.NetworkICMP} {
		if action := pre(network, "10.0.0.1:0"); action != adapter.PreMatchReject {
			t.Fatalf("%s: action %v", network, action)
		}
	}
	if action := pre(N.NetworkTCP, "10.0.0.2:443"); action != adapter.PreMatchDrop {
		t.Fatalf("drop: action %v", action)
	}
	if action := pre(N.NetworkICMP, "10.0.0.3:0"); action != adapter.PreMatchContinue {
		t.Fatalf("reply: action %v", action)
	}
	pre(N.NetworkTCP, "127.0.0.1:1")
	pre(N.NetworkTCP, "10.9.9.9:80")
	entries := refusedSnapshot(t, s)
	if len(entries) != 4 {
		t.Fatalf("entries = %v, want tcp, udp, icmp and the drop", entries)
	}
	for i, want := range []string{"tcp reject", "udp reject", "icmp reject", "tcp drop"} {
		if got := entries[i].Network + " " + entries[i].Method; got != want {
			t.Fatalf("entry %d = %s, want %s", i, got, want)
		}
	}
}

// R2: a flow the auto_redirect queue hands on to the tun is recorded there once.
func TestRefused_R2_Queue_LX(t *testing.T) {
	s, router, _ := ruleHitsServiceWith(t, refusedConfig)
	metadata := tunMetadata(N.NetworkUDP, "10.0.0.1:443")
	metadata.PreMatchQueueLx = true
	router.PreMatch(metadata, nil)
	metadata.PreMatchQueueLx = false
	router.PreMatch(metadata, nil)
	if entry := expectOne(t, refusedSnapshot(t, s)); entry.Count != 1 {
		t.Fatalf("count = %d, want 1", entry.Count)
	}
}

func TestRefused_R4_DNS_LX(t *testing.T) {
	s, _, dnsRouter := ruleHitsServiceWith(t, refusedConfig)
	ask := func(name string, queryType uint16) {
		message := new(mDNS.Msg)
		message.SetQuestion(name, queryType)
		metadata := tunMetadata(N.NetworkUDP, "172.19.0.1:53")
		_, _ = dnsRouter.Exchange(adapter.WithContext(context.Background(), &metadata), message, adapter.DNSQueryOptions{})
	}
	ask("refused.dns.test.", mDNS.TypeA)
	ask("refused.dns.test.", mDNS.TypeA)
	ask("refused.dns.test.", mDNS.TypeAAAA)
	ask("dropped.dns.test.", mDNS.TypeA)
	ask("answered.dns.test.", mDNS.TypeA)
	entries := refusedSnapshot(t, s)
	if len(entries) != 3 {
		t.Fatalf("entries = %v, want A, AAAA and the drop", entries)
	}
	first := entries[0]
	if first.Network != "dns" || first.Domain != "refused.dns.test" || first.QueryType != uint32(mDNS.TypeA) || first.Count != 2 ||
		first.Destination != "" || first.ProcessInfo.GetPackageNames()[0] != "com.example" {
		t.Fatalf("entry = %v", first)
	}
	if entries[1].QueryType != uint32(mDNS.TypeAAAA) || entries[2].Method != "drop" || entries[2].RuleIndex != 1 {
		t.Fatalf("entries = %v", entries)
	}
}

func TestRefused_R6_ConnectionTest_LX(t *testing.T) {
	s, _, _ := ruleHitsServiceWith(t, refusedConfig)
	stream := newRecordingStream(context.Background())
	if err := s.StartConnectionTest(&ConnectionTestRequest{Link: "http://10.0.0.1/", Depth: ConnectionTestDepth_DEPTH_ROUTE}, stream); err != nil {
		t.Fatal(err)
	}
	if route := findStage(stream.finalStages(), "route"); route == nil {
		t.Fatal("the test did not reach the route stage")
	}
	if entries := refusedSnapshot(t, s); len(entries) != 0 {
		t.Fatalf("a connection test was recorded: %v", entries)
	}
}

// S1, S2, S4: a snapshot, then only what changed, then a snapshot for a new
// stream; a second is the shortest interval.
func TestRefused_S1_S2_S4_Stream_LX(t *testing.T) {
	s, router, _ := ruleHitsServiceWith(t, refusedConfig)
	router.PreMatch(tunMetadata(N.NetworkTCP, "10.0.0.1:1"), nil)
	stream := subscribeRefused(t, s)
	first := stream.next(t)
	entry := expectOne(t, first.Entries)
	started := time.Now()
	router.PreMatch(tunMetadata(N.NetworkTCP, "10.0.0.1:2"), nil)
	for range 100 {
		router.PreMatch(tunMetadata(N.NetworkTCP, "10.0.0.1:3"), nil)
	}
	second := stream.next(t)
	if elapsed := time.Since(started); elapsed < 800*time.Millisecond {
		t.Fatalf("the update came after %v", elapsed)
	}
	if second.Snapshot || len(second.Entries) != 2 || second.Entries[1].Count != 100 {
		t.Fatalf("second update = %v", second)
	}
	for _, changed := range second.Entries {
		if changed.Id == entry.Id {
			t.Fatal("an unchanged entry was sent again")
		}
	}
	if entries := refusedSnapshot(t, s); len(entries) != 3 {
		t.Fatalf("a new stream got %d entries, want all 3", len(entries))
	}
}

// Acceptance 3: a flood leaves the connection list and the counters alone.
func TestRefused_E3_Flood_LX(t *testing.T) {
	s, router, _ := ruleHitsServiceWith(t, refusedConfig)
	const flood = 10000
	for port := range flood {
		metadata := tunMetadata(N.NetworkTCP, "10.0.0.1:0")
		metadata.Destination.Port = uint16(port + 1)
		router.PreMatch(metadata, nil)
	}
	if entries := refusedSnapshot(t, s); len(entries) != refusal.Limit || entries[len(entries)-1].Destination != "10.0.0.1:10000" {
		t.Fatalf("entries = %d", len(entries))
	}
	if route, _ := counts(t, s); route[0] != flood {
		t.Fatalf("rule counter = %d", route[0])
	}
	if manager := service.PtrFromContext[trafficcontrol.Manager](s.instance.ctx); len(manager.ClosedConnections()) != 0 {
		t.Fatal("the flood got into the closed connections")
	}
}
