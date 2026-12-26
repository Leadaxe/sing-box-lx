//go:build with_lx_command

package daemon

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/certificate"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/adapter/outbound"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/local"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/direct"
	"github.com/sagernet/sing-box/protocol/group"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
)

// lx: SPECS/TASKS/167-RULE_MATCH_COUNTERS — per-rule match counters over a real
// box, read back through GetRules. Test names carry the rule numbers of SPEC §2.

const ruleHitsConfig = `{
  "log": {"disabled": true},
  "dns": {
    "servers": [{"type": "local", "tag": "local"}],
    "rules": [
      {"domain": ["never.dns.test"], "action": "reject"},
      {"domain": ["reject.dns.test"], "action": "reject"}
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
      {"network": "udp", "port": 53, "action": "hijack-dns"},
      {"ip_cidr": ["127.0.0.1/32"], "port": 1, "action": "route-options", "udp_timeout": "1m"},
      {"ip_cidr": ["127.0.0.1/32"], "port": 1, "action": "route", "outbound": "sel"},
      {"domain": ["never.test"], "action": "reject"}
    ]
  }
}`

type nopPlatformWriter struct{}

func (nopPlatformWriter) WriteMessage(log.Level, string) {}

func ruleHitsService(t *testing.T) (*StartedService, adapter.Router, adapter.DNSRouter) {
	return ruleHitsServiceWith(t, ruleHitsConfig)
}

// ruleHitsServiceWith starts a box the way the daemon does: the platform log
// writer brings up the connection tracker that per-rule traffic reads (П8).
func ruleHitsServiceWith(t *testing.T, config string) (*StartedService, adapter.Router, adapter.DNSRouter) {
	t.Helper()
	outboundRegistry := outbound.NewRegistry()
	direct.RegisterOutbound(outboundRegistry)
	group.RegisterSelector(outboundRegistry)
	dnsRegistry := dns.NewTransportRegistry()
	local.RegisterTransport(dnsRegistry)
	ctx := box.Context(context.Background(), inbound.NewRegistry(), outboundRegistry, endpoint.NewRegistry(), dnsRegistry, boxservice.NewRegistry(), certificate.NewRegistry())
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	// The platform log writer also turns the cache file on; keep it out of the tree.
	options.Experimental = &option.ExperimentalOptions{CacheFile: &option.CacheFileOptions{Path: filepath.Join(t.TempDir(), "cache.db")}}
	instance, err := box.New(box.Options{Context: ctx, Options: options, PlatformLogWriter: nopPlatformWriter{}})
	if err != nil {
		t.Fatalf("box.New: %v", err)
	}
	if err := instance.Start(); err != nil {
		t.Fatalf("box.Start: %v", err)
	}
	t.Cleanup(func() { instance.Close() })
	router := service.FromContext[adapter.Router](ctx)
	started := &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance: &Instance{
			ctx:                   ctx,
			urlTestHistoryStorage: urltest.NewHistoryStorage(),
			outboundManager:       service.FromContext[adapter.OutboundManager](ctx),
			endpointManager:       service.FromContext[adapter.EndpointManager](ctx),
			router:                router,
			trafficManager:        service.PtrFromContext[trafficcontrol.Manager](ctx),
		},
	}
	return started, router, service.FromContext[adapter.DNSRouter](ctx)
}

// counts reads GetRules and splits the counters into the route and DNS tables,
// checking that every entry carries its own index.
func counts(t *testing.T, s *StartedService) (route, dnsCounts []uint64) {
	t.Helper()
	list, err := s.GetRules(context.Background(), nil)
	if err != nil {
		t.Fatalf("GetRules: %v", err)
	}
	for _, rule := range list.Rules {
		table := &route
		if rule.IsDNS {
			table = &dnsCounts
		}
		if int(rule.Index) != len(*table) {
			t.Fatalf("rule %+v: index %d, want %d", rule, rule.Index, len(*table))
		}
		*table = append(*table, rule.MatchCount)
	}
	return
}

func equalCounts(a, b []uint64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func waitCounts(t *testing.T, s *StartedService, want []uint64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		route, _ := counts(t, s)
		if equalCounts(route, want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("route counts = %v, want %v", route, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func preMatch(router adapter.Router, network string, destination string) adapter.PreMatchAction {
	return router.PreMatch(adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: "tun",
		Network:     network,
		Source:      M.ParseSocksaddr("172.19.0.2:40000"),
		Destination: M.ParseSocksaddr(destination),
	}, nil).Action
}

// П7, контракт: a fresh core lists every rule with its index and a zero count,
// zeros included, and closes each list with its final.
func TestRuleHits_P7_ZerosListed_LX(t *testing.T) {
	s, _, _ := ruleHitsService(t)
	route, dnsCounts := counts(t, s)
	if !equalCounts(route, []uint64{0, 0, 0, 0, 0, 0}) || !equalCounts(dnsCounts, []uint64{0, 0, 0}) {
		t.Fatalf("fresh counts: route %v, dns %v", route, dnsCounts)
	}
	list, err := s.GetRules(context.Background(), nil)
	if err != nil {
		t.Fatalf("GetRules: %v", err)
	}
	var finals []*Rule
	for _, rule := range list.Rules {
		if rule.Type == "final" {
			finals = append(finals, rule)
		}
	}
	if len(finals) != 2 || list.Rules[5] != finals[0] || list.Rules[len(list.Rules)-1] != finals[1] {
		t.Fatalf("the final entries are not last in their lists: %v", list.Rules)
	}
	if f := finals[0]; f.IsDNS || f.Index != 5 || f.Payload != "sel" || f.Action != "route" {
		t.Fatalf("route final: %+v", f)
	}
	if f := finals[1]; !f.IsDNS || f.Index != 2 || f.Payload != "local" || f.Action != "route" {
		t.Fatalf("dns final: %+v", f)
	}
}

// П3: a final verdict of the TUN pre-match counts once, for the rule that made
// it; a flow without a verdict counts nothing there.
func TestRuleHits_P3_PreMatchVerdict_LX(t *testing.T) {
	s, router, _ := ruleHitsService(t)
	if action := preMatch(router, N.NetworkTCP, "10.0.0.1:443"); action != adapter.PreMatchReject {
		t.Fatalf("reject rule: action %v", action)
	}
	if action := preMatch(router, N.NetworkUDP, "10.0.0.53:53"); action != adapter.PreMatchHijackDNS {
		t.Fatalf("hijack-dns rule: action %v", action)
	}
	// route-options then route to a non-flow outbound: Continue, nothing counted.
	if action := preMatch(router, N.NetworkTCP, "127.0.0.1:1"); action != adapter.PreMatchContinue {
		t.Fatalf("route rule: action %v", action)
	}
	// No rule matches: the final outbound, Continue, nothing counted.
	if action := preMatch(router, N.NetworkTCP, "10.9.9.9:80"); action != adapter.PreMatchContinue {
		t.Fatalf("final: action %v", action)
	}
	waitCounts(t, s, []uint64{1, 1, 0, 0, 0, 0})
}

// П1 + П3: a flow that continued past the pre-match is counted once by the main
// matching — the non-final route-options counts as well as the route rule.
func TestRuleHits_P1_MainMatchCountsOnce_LX(t *testing.T) {
	s, router, _ := ruleHitsService(t)
	metadata := adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: "tun",
		Network:     N.NetworkTCP,
		Source:      M.ParseSocksaddr("172.19.0.2:40001"),
		Destination: M.ParseSocksaddr("127.0.0.1:1"),
	}
	if action := router.PreMatch(metadata, nil).Action; action != adapter.PreMatchContinue {
		t.Fatalf("pre-match: action %v", action)
	}
	for i := 0; i < 3; i++ {
		client, server := net.Pipe()
		defer client.Close()
		done := make(chan struct{})
		router.RouteConnectionEx(context.Background(), server, metadata, func(error) { close(done) })
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("the connection to a closed port did not finish")
		}
	}
	waitCounts(t, s, []uint64{0, 0, 3, 3, 0, 0})
}

// П5: a connection test through the router matches rules without counting them.
func TestRuleHits_P5_ConnectionTestNotCounted_LX(t *testing.T) {
	s, _, _ := ruleHitsService(t)
	stream := newRecordingStream(context.Background())
	err := s.StartConnectionTest(&ConnectionTestRequest{Link: "http://127.0.0.1:1/", Depth: ConnectionTestDepth_DEPTH_ROUTE}, stream)
	if err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if route := findStage(stream.finalStages(), "route"); route == nil || attrOf(route, "rule") == "final" {
		t.Fatalf("the test did not match a rule: %v", route)
	}
	route, _ := counts(t, s)
	if !equalCounts(route, []uint64{0, 0, 0, 0, 0, 0}) {
		t.Fatalf("a connection test was counted: %v", route)
	}
}

// П4: a DNS rule counts per query; a rule that never matched stays at zero.
func TestRuleHits_P4_DNSRule_LX(t *testing.T) {
	s, _, dnsRouter := ruleHitsService(t)
	for _, qtype := range []uint16{mDNS.TypeA, mDNS.TypeAAAA} {
		message := new(mDNS.Msg)
		message.SetQuestion("reject.dns.test.", qtype)
		ctx := adapter.WithContext(context.Background(), &adapter.InboundContext{})
		_, _ = dnsRouter.Exchange(ctx, message, adapter.DNSQueryOptions{})
	}
	_, dnsCounts := counts(t, s)
	if !equalCounts(dnsCounts, []uint64{0, 2, 0}) {
		t.Fatalf("dns counts = %v, want [0 2 0] (A and AAAA are two matches)", dnsCounts)
	}
}

func routeTCP(t *testing.T, router adapter.Router, destination string) (net.Conn, chan struct{}) {
	t.Helper()
	client, server := net.Pipe()
	done := make(chan struct{})
	router.RouteConnectionEx(context.Background(), server, adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: "tun",
		Network:     N.NetworkTCP,
		Source:      M.ParseSocksaddr("172.19.0.2:40002"),
		Destination: M.ParseSocksaddr(destination),
	}, func(error) { close(done) })
	return client, done
}

func waitDone(t *testing.T, done chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the routed connection did not finish")
	}
}

// П7: a connection no rule routes counts for the final, after the rules; a DNS
// query no rule matches counts for the DNS final.
func TestRuleHits_P7_FinalCounted_LX(t *testing.T) {
	s, router, dnsRouter := ruleHitsService(t)
	for i := 0; i < 2; i++ {
		client, done := routeTCP(t, router, "127.0.0.1:2")
		waitDone(t, done)
		client.Close()
	}
	waitCounts(t, s, []uint64{0, 0, 0, 0, 0, 2})
	message := new(mDNS.Msg)
	message.SetQuestion("final.dns.test.", mDNS.TypeA)
	ctx, cancel := context.WithTimeout(adapter.WithContext(context.Background(), &adapter.InboundContext{}), time.Second)
	defer cancel()
	_, _ = dnsRouter.Exchange(ctx, message, adapter.DNSQueryOptions{})
	if _, dnsCounts := counts(t, s); !equalCounts(dnsCounts, []uint64{0, 0, 1}) {
		t.Fatalf("dns counts = %v, want [0 0 1]", dnsCounts)
	}
}

// П3а: a pre-match of the auto_redirect queue counts only the verdicts that keep
// the flow out of the TUN.
func TestRuleHits_P3a_QueuePreMatch_LX(t *testing.T) {
	s, router, _ := ruleHitsService(t)
	queue := func(network string, destination string) adapter.PreMatchAction {
		return router.PreMatch(adapter.InboundContext{
			Inbound:         "tun-in",
			InboundType:     "tun",
			Network:         network,
			Source:          M.ParseSocksaddr("172.19.0.2:40003"),
			Destination:     M.ParseSocksaddr(destination),
			PreMatchQueueLx: true,
		}, nil).Action
	}
	if action := queue(N.NetworkTCP, "10.0.0.1:443"); action != adapter.PreMatchReject {
		t.Fatalf("tcp reject: action %v", action)
	}
	if action := queue(N.NetworkUDP, "10.0.0.1:443"); action != adapter.PreMatchReject {
		t.Fatalf("udp reject: action %v", action)
	}
	if action := queue(N.NetworkUDP, "10.0.0.53:53"); action != adapter.PreMatchHijackDNS {
		t.Fatalf("hijack-dns: action %v", action)
	}
	waitCounts(t, s, []uint64{1, 0, 0, 0, 0, 0})
}

const ruleTrafficConfig = `{
  "log": {"disabled": true},
  "outbounds": [{"type": "direct", "tag": "direct"}],
  "route": {
    "final": "direct",
    "rules": [
      {"ip_cidr": ["127.0.0.1/32"], "port": %d, "action": "route", "outbound": "direct"}
    ]
  }
}`

// echoServer answers every byte it reads; it returns the port it listens on.
func echoServer(t *testing.T) uint16 {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()
	return uint16(listener.Addr().(*net.TCPAddr).Port)
}

func echo(t *testing.T, conn net.Conn, size int) {
	t.Helper()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	go conn.Write(make([]byte, size))
	if _, err := io.ReadFull(conn, make([]byte, size)); err != nil {
		t.Fatalf("read the echo: %v", err)
	}
}

func traffic(t *testing.T, s *StartedService) (upload, download []int64) {
	t.Helper()
	list, err := s.GetRules(context.Background(), nil)
	if err != nil {
		t.Fatalf("GetRules: %v", err)
	}
	for _, rule := range list.Rules {
		if !rule.IsDNS {
			upload = append(upload, rule.Upload)
			download = append(download, rule.Download)
		}
	}
	return
}

func waitTraffic(t *testing.T, s *StartedService, upload, download []int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		gotUpload, gotDownload := traffic(t, s)
		if slices.Equal(gotUpload, upload) && slices.Equal(gotDownload, download) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("traffic = %v/%v, want %v/%v", gotUpload, gotDownload, upload, download)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// П8: the bytes of a connection go to the rule that chose its route, or to the
// final; an open connection is counted live, a closed one stays in the sum.
func TestRuleHits_P8_TrafficPerRule_LX(t *testing.T) {
	rulePort := echoServer(t)
	finalPort := echoServer(t)
	s, router, _ := ruleHitsServiceWith(t, fmt.Sprintf(ruleTrafficConfig, rulePort))
	ruleConn, ruleDone := routeTCP(t, router, fmt.Sprintf("127.0.0.1:%d", rulePort))
	finalConn, finalDone := routeTCP(t, router, fmt.Sprintf("127.0.0.1:%d", finalPort))
	echo(t, ruleConn, 100)
	echo(t, finalConn, 300)
	waitTraffic(t, s, []int64{100, 300}, []int64{100, 300})
	ruleConn.Close()
	finalConn.Close()
	waitDone(t, ruleDone)
	waitDone(t, finalDone)
	waitTraffic(t, s, []int64{100, 300}, []int64{100, 300})
	ruleConn, ruleDone = routeTCP(t, router, fmt.Sprintf("127.0.0.1:%d", rulePort))
	echo(t, ruleConn, 50)
	// The bytes are counted after their write has returned, so the echo is here
	// a moment earlier; a close in between leaves them out of the sum.
	waitTraffic(t, s, []int64{150, 300}, []int64{150, 300})
	ruleConn.Close()
	waitDone(t, ruleDone)
	waitTraffic(t, s, []int64{150, 300}, []int64{150, 300})
	if hits, _ := counts(t, s); !equalCounts(hits, []uint64{2, 1}) {
		t.Fatalf("matches = %v, want [2 1]", hits)
	}
}

// П5 + П8: the connection of a test counts neither as a match nor as traffic of its rule.
func TestRuleHits_P8_ConnectionTestTrafficNotCounted_LX(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Write(make([]byte, 1000))
	}))
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	s, router, _ := ruleHitsServiceWith(t, fmt.Sprintf(ruleTrafficConfig, port))
	stream := newRecordingStream(context.Background())
	if err := s.StartConnectionTest(&ConnectionTestRequest{Link: server.URL}, stream); err != nil {
		t.Fatal(err)
	}
	if result := stream.result(); result == nil || result.HttpStatus != http.StatusOK || len(result.Body) != 1000 {
		t.Fatalf("result = %v", result)
	}
	for deadline := time.Now().Add(5 * time.Second); s.instance.trafficManager.ConnectionsLen() != 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the connection of the test is still open")
		}
	}
	// The bytes are counted after their write has returned, which may be after
	// the close; the total takes them in then as well.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		_, download := s.instance.trafficManager.Total()
		if download >= 1000 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the test was not tracked: total download %d", download)
		}
	}
	waitTraffic(t, s, []int64{0, 0}, []int64{0, 0})
	conn, done := routeTCP(t, router, fmt.Sprintf("127.0.0.1:%d", port))
	conn.Close()
	waitDone(t, done)
	waitCounts(t, s, []uint64{1, 0})
}
