//go:build with_lx_command

package daemon

import (
	"context"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 139 §3.6, criteria 17–20 — the network quality test through the
// router on a loopback stand (nqTestConfig), and §4 criterion 22 — a manual
// group given as the outboundTag of the connection test.

func nqRequest(port string) *NetworkQualityTestRequest {
	return &NetworkQualityTestRequest{
		ConfigURL:         "http://nq.test:" + port + "/config",
		Serial:            true,
		MaxRuntimeSeconds: 2,
	}
}

// Criteria 17 and 19: route.final cannot reach the server, a domain rule sends
// nq.test direct. The empty tag runs the test through the router and returns a
// result; its connections are in the list under lx-nq-test through direct; the
// rule counters do not move. The tag of route.final fails as before.
func TestStartNetworkQualityTest_ThroughRouter_LX(t *testing.T) {
	port, served := startNQServer(t, "nq.test")
	service := nqService(t, nqTestConfig)
	connections := nqWatchConnections(t, service)
	routeBefore, dnsBefore := counts(t, service)

	stream := newRecordingNQStream(context.Background())
	if err := service.StartNetworkQualityTest(nqRequest(port), stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	final := stream.final()
	if final == nil || !final.IsFinal || final.Error != "" {
		t.Fatalf("final = %v, want a result", final)
	}
	if final.DownloadCapacity == 0 || final.UploadCapacity == 0 {
		t.Fatalf("final = %v, want both capacities measured", final)
	}
	if served() == 0 {
		t.Fatal("the server was not reached")
	}

	for deadline := time.Now().Add(time.Second); len(connections()) == 0 && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond) // the events reach the watcher asynchronously
	}
	var routed int
	for _, connection := range connections() {
		if connection.Metadata.InboundType != networkQualityTestInboundType {
			continue
		}
		routed++
		if connection.Outbound != "direct" {
			t.Fatalf("connection %v went through %q, want direct", connection.Metadata.Destination, connection.Outbound)
		}
		if !connection.Metadata.Destination.IsFqdn() || connection.Metadata.Destination.Fqdn != "nq.test" {
			t.Fatalf("destination = %v, want the domain as dialed", connection.Metadata.Destination)
		}
	}
	if routed == 0 {
		t.Fatal("no connection of the test in the connection list")
	}
	t.Logf("result: download %d bps, upload %d bps; %d routed connections", final.DownloadCapacity, final.UploadCapacity, routed)

	routeAfter, dnsAfter := counts(t, service)
	if !slices.Equal(routeBefore, routeAfter) || !slices.Equal(dnsBefore, dnsAfter) {
		t.Fatalf("rule counters moved: route %v → %v, dns %v → %v", routeBefore, routeAfter, dnsBefore, dnsAfter)
	}
	if upload, download := traffic(t, service); slices.Max(upload) != 0 || slices.Max(download) != 0 {
		t.Fatalf("the test's bytes were counted for a rule: %v/%v", upload, download)
	}
	// The same connection without the probe trace is counted: the check above
	// is not vacuous.
	clientConn, serverConn := net.Pipe()
	routeDone := make(chan struct{})
	service.instance.router.RouteConnectionEx(context.Background(), serverConn, adapter.InboundContext{
		InboundType: networkQualityTestInboundType,
		Network:     N.NetworkTCP,
		Source:      M.ParseSocksaddr("127.0.0.1:50000"),
		Destination: M.ParseSocksaddr("nq.test:" + port),
	}, N.OnceClose(func(error) { close(routeDone) }))
	clientConn.Close()
	<-routeDone
	if routeProduction, _ := counts(t, service); slices.Equal(routeProduction, routeAfter) {
		t.Fatalf("a production connection did not move the counters: %v", routeProduction)
	}

	// The tag of route.final: the upstream path, every connection on block.
	request := nqRequest(port)
	request.OutboundTag = "blocked"
	stream = newRecordingNQStream(context.Background())
	if err := service.StartNetworkQualityTest(request, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if final := stream.final(); final == nil || !final.IsFinal || final.Error == "" {
		t.Fatalf("final = %v, want the upstream failure through route.final", final)
	}
}

// Criterion 18: a reject rule for the description host — the refusal of the
// rule is the error, not a bare EOF of the broken connection.
func TestStartNetworkQualityTest_RejectRule_LX(t *testing.T) {
	port, served := startNQServer(t, "reject.nq.test")
	service := nqService(t, nqTestConfig)

	request := nqRequest(port)
	request.ConfigURL = "http://reject.nq.test:" + port + "/config"
	stream := newRecordingNQStream(context.Background())
	if err := service.StartNetworkQualityTest(request, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	final := stream.final()
	if final == nil || !final.IsFinal {
		t.Fatalf("final = %v, want a final message", final)
	}
	t.Logf("error: %s", final.Error)
	if !strings.Contains(final.Error, "rejected") {
		t.Fatalf("error = %q, want the reject rule's refusal", final.Error)
	}
	if served() != 0 {
		t.Fatal("the server was reached past the reject rule")
	}
}

// Criterion 19: a second routed quality test while one runs is busy; a
// connection test next to it starts; with every test slot taken the routed
// quality test is busy too.
func TestStartNetworkQualityTest_Busy_LX(t *testing.T) {
	port, _ := startNQServer(t, "nq.test")
	service := nqService(t, nqTestConfig)

	firstDone := make(chan *NetworkQualityTestProgress, 1)
	go func() {
		stream := newRecordingNQStream(context.Background())
		request := nqRequest(port)
		request.MaxRuntimeSeconds = 3
		if err := service.StartNetworkQualityTest(request, stream); err != nil {
			t.Errorf("transport error: %v", err)
		}
		firstDone <- stream.final()
	}()
	deadline := time.Now().Add(5 * time.Second)
	for len(networkQualityTestSlot) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the first test did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}

	stream := newRecordingNQStream(context.Background())
	if err := service.StartNetworkQualityTest(nqRequest(port), stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if final := stream.final(); final == nil || !final.IsFinal || final.Error != "busy" {
		t.Fatalf("second test: final = %v, want busy", final)
	}

	connectionStream := newRecordingStream(context.Background())
	if err := service.StartConnectionTest(&ConnectionTestRequest{Link: "http://nq.test:" + port + "/small"}, connectionStream); err != nil {
		t.Fatalf("connection test transport error: %v", err)
	}
	if result := connectionStream.result(); result == nil || result.Error != "" || result.HttpStatus != 200 {
		t.Fatalf("connection test next to a quality test: %v", result)
	}

	if final := <-firstDone; final == nil || final.Error != "" {
		t.Fatalf("first test: final = %v, want a result", final)
	}
	if len(networkQualityTestSlot) != 0 || len(connectionTestSlots) != 0 {
		t.Fatal("the test did not release its limits")
	}

	for i := 0; i < connectionTestConcurrency; i++ {
		connectionTestSlots <- struct{}{}
	}
	defer func() {
		for i := 0; i < connectionTestConcurrency; i++ {
			<-connectionTestSlots
		}
	}()
	stream = newRecordingNQStream(context.Background())
	if err := service.StartNetworkQualityTest(nqRequest(port), stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if final := stream.final(); final == nil || final.Error != "busy" {
		t.Fatalf("no test slot: final = %v, want busy", final)
	}
	if len(networkQualityTestSlot) != 0 {
		t.Fatal("a busy answer kept the quality test slot")
	}
}

// Criterion 20: http3 with an empty tag is an error before any slot or
// connection; without a router the call is Unavailable.
func TestStartNetworkQualityTest_HTTP3AndNoRouter_LX(t *testing.T) {
	port, served := startNQServer(t, "nq.test")
	service := nqService(t, nqTestConfig)
	connections := nqWatchConnections(t, service)

	request := nqRequest(port)
	request.Http3 = true
	stream := newRecordingNQStream(context.Background())
	if err := service.StartNetworkQualityTest(request, stream); err != nil {
		t.Fatalf("transport error: %v", err)
	}
	if final := stream.final(); final == nil || !final.IsFinal || final.Error != errNetworkQualityHTTP3.Error() {
		t.Fatalf("final = %v, want the http3 error", final)
	}
	for _, connection := range connections() {
		if connection.Metadata.InboundType == networkQualityTestInboundType {
			t.Fatalf("a connection left: %v", connection.Metadata.Destination)
		}
	}
	if served() != 0 || len(networkQualityTestSlot) != 0 || len(connectionTestSlots) != 0 {
		t.Fatal("the http3 refusal reached the server or took a slot")
	}

	service.instance.router = nil
	err := service.StartNetworkQualityTest(nqRequest(port), newRecordingNQStream(context.Background()))
	if status.Code(err) != codes.Unavailable {
		t.Fatalf("err = %v, want Unavailable without a router", err)
	}
}

// The dialer itself: UDP is refused, and a refused pipe reads the router's
// reason only until data came back.
func TestNetworkQualityRouterDialer_LX(t *testing.T) {
	service := nqService(t, nqTestConfig)
	routerDialer := &networkQualityRouterDialer{instance: service.instance, ctx: context.Background(), routes: make(map[*networkQualityPipeConn]struct{})}
	if _, err := routerDialer.DialContext(context.Background(), N.NetworkUDP, M.ParseSocksaddr("nq.test:1")); err == nil {
		t.Fatal("udp dial accepted")
	}
	if _, err := routerDialer.ListenPacket(context.Background(), M.ParseSocksaddr("nq.test:1")); err == nil {
		t.Fatal("ListenPacket accepted")
	}
	conn, err := routerDialer.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("reject.nq.test:80"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_, err = conn.Write([]byte("GET / HTTP/1.1\r\nHost: reject.nq.test\r\n\r\n"))
	if err == nil {
		_, err = conn.Read(make([]byte, 1))
	}
	if err == nil || !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("err = %v, want the rule's refusal", err)
	}
	routerDialer.closeAll()
}

// Criterion 22: a manual group as the outboundTag of the connection test —
// one `group` stage per selector of the chain, `dial` names the node with its
// type and via_group; the connection goes through the group.
func TestStartConnectionTest_SelectorTag_LX(t *testing.T) {
	port, served := startNQServer(t, "nq.test")
	service := nqService(t, nqTestConfig)
	for _, testCase := range []struct {
		tag    string
		groups []string
	}{
		{"inner", []string{"inner"}},
		{"outer", []string{"outer", "inner"}},
	} {
		before := served()
		stream := newRecordingStream(context.Background())
		if err := service.StartConnectionTest(&ConnectionTestRequest{Link: "http://nq.test:" + port + "/small", OutboundTag: testCase.tag}, stream); err != nil {
			t.Fatalf("%s: transport error: %v", testCase.tag, err)
		}
		if result := stream.result(); result == nil || result.Error != "" || result.HttpStatus != 200 {
			t.Fatalf("%s: result = %v", testCase.tag, result)
		}
		if served() == before {
			t.Fatalf("%s: the server was not reached", testCase.tag)
		}
		stages := stream.finalStages()
		var groups []string
		for _, stage := range stages {
			if stage.Kind != "group" {
				continue
			}
			groups = append(groups, stage.Subject)
			if stage.Parent != 0 || attrOf(stage, "type") != "selector" || attrOf(stage, "selected") == "" {
				t.Fatalf("%s: group stage = %v", testCase.tag, stage)
			}
		}
		if !slices.Equal(groups, testCase.groups) {
			t.Fatalf("%s: group stages %v, want %v (stages %v)", testCase.tag, groups, testCase.groups, kindsOf(stages))
		}
		dial := findStage(stages, "dial")
		if dial == nil || dial.Parent != 0 || dial.Subject != "direct" || attrOf(dial, "type") != "direct" || dial.Result != ConnectionTestStageResult_STAGE_OK {
			t.Fatalf("%s: dial stage = %v, want OK direct", testCase.tag, dial)
		}
		if via := attrOf(dial, "via_group"); via != strings.Join(testCase.groups, ",") {
			t.Fatalf("%s: via_group = %q, want %q", testCase.tag, via, strings.Join(testCase.groups, ","))
		}
	}
}
