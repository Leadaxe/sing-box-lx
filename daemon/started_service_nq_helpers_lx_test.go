package daemon

import (
	"context"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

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
	"github.com/sagernet/sing-box/dns/transport/hosts"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/block"
	"github.com/sagernet/sing-box/protocol/direct"
	"github.com/sagernet/sing-box/protocol/group"
	"github.com/sagernet/sing/service"

	"google.golang.org/grpc"
)

// lx: SPEC 139 §3.6 — the stand of the routed network quality test, shared by
// the with_lx_command tests and the stub test: a loopback HTTP server serving
// a networkquality description and its endpoints, a real box with the
// connection tracker, and a recording stream.

// startNQServer serves the description at /config and the small, large and
// upload endpoints on host (a name the stand's hosts DNS maps to loopback).
// It returns the listener's port and the number of requests served.
func startNQServer(t *testing.T, host string) (string, func() int64) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	base := "http://" + host + ":" + port
	var served atomic.Int64
	chunk := make([]byte, 64*1024)
	mux := http.NewServeMux()
	mux.HandleFunc("/config", func(writer http.ResponseWriter, request *http.Request) {
		served.Add(1)
		writer.Header().Set("Content-Type", "application/json")
		io.WriteString(writer, `{"version":1,"urls":{"small_https_download_url":"`+base+`/small","large_https_download_url":"`+base+`/large","https_upload_url":"`+base+`/upload"}}`)
	})
	mux.HandleFunc("/small", func(writer http.ResponseWriter, request *http.Request) {
		served.Add(1)
		writer.Write(chunk[:1])
	})
	mux.HandleFunc("/large", func(writer http.ResponseWriter, request *http.Request) {
		served.Add(1)
		for i := 0; i < 1024; i++ { // 64 MiB at most; the client stops earlier
			if _, err := writer.Write(chunk); err != nil {
				return
			}
		}
	})
	mux.HandleFunc("/upload", func(writer http.ResponseWriter, request *http.Request) {
		served.Add(1)
		io.Copy(io.Discard, request.Body)
	})
	server := &http.Server{Handler: mux}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	return port, served.Load
}

type nqPlatformWriter struct{}

func (nqPlatformWriter) WriteMessage(log.Level, string) {}

// nqService builds a box from the config the way the daemon does (the
// platform log writer brings up the connection tracker) and a STARTED service.
func nqService(t *testing.T, config string) *StartedService {
	t.Helper()
	outboundRegistry := outbound.NewRegistry()
	direct.RegisterOutbound(outboundRegistry)
	block.RegisterOutbound(outboundRegistry)
	group.RegisterSelector(outboundRegistry)
	dnsRegistry := dns.NewTransportRegistry()
	hosts.RegisterTransport(dnsRegistry)
	ctx := box.Context(context.Background(), inbound.NewRegistry(), outboundRegistry, endpoint.NewRegistry(), dnsRegistry, boxservice.NewRegistry(), certificate.NewRegistry())
	options, err := parseConfig(ctx, config)
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	// The platform log writer also turns the cache file on; keep it out of the tree.
	options.Experimental = &option.ExperimentalOptions{CacheFile: &option.CacheFileOptions{Path: filepath.Join(t.TempDir(), "cache.db")}}
	instance, err := box.New(box.Options{Context: ctx, Options: options, PlatformLogWriter: nqPlatformWriter{}})
	if err != nil {
		t.Fatalf("box.New: %v", err)
	}
	if err := instance.Start(); err != nil {
		t.Fatalf("box.Start: %v", err)
	}
	t.Cleanup(func() { instance.Close() })
	return &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance: &Instance{
			ctx:                   ctx,
			urlTestHistoryStorage: urltest.NewHistoryStorage(),
			outboundManager:       service.FromContext[adapter.OutboundManager](ctx),
			endpointManager:       service.FromContext[adapter.EndpointManager](ctx),
			router:                service.FromContext[adapter.Router](ctx),
			trafficManager:        service.PtrFromContext[trafficcontrol.Manager](ctx),
		},
	}
}

// nqTestConfig: route.final is a block outbound that cannot reach the server;
// nq.test goes direct, reject.nq.test is rejected. The selectors serve the
// manual group tests of the connection test (SPEC 139 §4): outer → inner →
// direct.
const nqTestConfig = `{
  "log": {"disabled": true},
  "dns": {
    "servers": [{"type": "hosts", "tag": "hosts", "predefined": {
      "nq.test": "127.0.0.1", "reject.nq.test": "127.0.0.1"
    }}],
    "final": "hosts"
  },
  "outbounds": [
    {"type": "block", "tag": "blocked"},
    {"type": "direct", "tag": "direct"},
    {"type": "selector", "tag": "inner", "outbounds": ["direct", "blocked"], "default": "direct"},
    {"type": "selector", "tag": "outer", "outbounds": ["inner", "blocked"], "default": "inner"}
  ],
  "route": {
    "final": "blocked",
    "default_domain_resolver": "hosts",
    "rules": [
      {"domain": ["reject.nq.test"], "action": "reject"},
      {"domain": ["nq.test"], "outbound": "direct"}
    ]
  }
}`

type recordingNQStream struct {
	grpc.ServerStream
	ctx    context.Context
	access sync.Mutex
	events []*NetworkQualityTestProgress
}

func newRecordingNQStream(ctx context.Context) *recordingNQStream {
	return &recordingNQStream{ctx: ctx}
}

func (s *recordingNQStream) Context() context.Context { return s.ctx }

func (s *recordingNQStream) Send(event *NetworkQualityTestProgress) error {
	s.access.Lock()
	defer s.access.Unlock()
	s.events = append(s.events, event)
	return nil
}

func (s *recordingNQStream) final() *NetworkQualityTestProgress {
	s.access.Lock()
	defer s.access.Unlock()
	if len(s.events) == 0 {
		return nil
	}
	return s.events[len(s.events)-1]
}

// nqWatchConnections records every connection the tracker opens from now on.
// The tracker's own closed list is cleared on every GC cycle (upstream
// cleanup.Add), which a quality test triggers, so the test reads the events.
func nqWatchConnections(t *testing.T, s *StartedService) func() []*trafficcontrol.TrackerMetadata {
	t.Helper()
	manager := s.instance.trafficManager
	subscription, done, err := manager.SubscribeEvents()
	if err != nil {
		t.Fatal(err)
	}
	var access sync.Mutex
	var connections []*trafficcontrol.TrackerMetadata
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case event, ok := <-subscription:
				if !ok {
					return
				}
				if event.Type == trafficcontrol.ConnectionEventNew {
					access.Lock()
					connections = append(connections, event.Metadata)
					access.Unlock()
				}
			case <-done:
				return
			}
		}
	}()
	t.Cleanup(func() {
		manager.UnSubscribeEvents(subscription)
		<-stopped
	})
	return func() []*trafficcontrol.TrackerMetadata {
		access.Lock()
		defer access.Unlock()
		return append([]*trafficcontrol.TrackerMetadata(nil), connections...)
	}
}
