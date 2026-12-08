package daemon

import (
	"context"
	"encoding/binary"
	"net"
	"sync"
	"testing"

	"github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/certificate"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/adapter/outbound"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/hosts"
	"github.com/sagernet/sing-box/protocol/block"
	"github.com/sagernet/sing-box/protocol/direct"
	"github.com/sagernet/sing-box/protocol/group"
	"github.com/sagernet/sing-box/protocol/socks"
	"github.com/sagernet/sing/service"

	"google.golang.org/grpc"
)

// lx: SPEC 139 §3.5 — the stand of the routed STUN test, shared by the
// with_lx_command tests and the stub test: a loopback STUN responder, a real
// box built from a JSON config, and a recording stream.

// startSTUNResponder answers every Binding request with a success response
// carrying XOR-MAPPED-ADDRESS of the request's source. It returns the
// listener's port and the number of requests answered.
func startSTUNResponder(t *testing.T) (uint16, func() int) {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var access sync.Mutex
	var answered int
	done := make(chan struct{})
	go func() {
		defer close(done)
		buffer := make([]byte, 1500)
		for {
			n, source, err := conn.ReadFrom(buffer)
			if err != nil {
				return
			}
			if n < 20 || binary.BigEndian.Uint16(buffer[0:2]) != 0x0001 {
				continue
			}
			udpSource := source.(*net.UDPAddr)
			ip := udpSource.IP.To4()
			response := make([]byte, 20+12)
			binary.BigEndian.PutUint16(response[0:2], 0x0101)
			binary.BigEndian.PutUint16(response[2:4], 12)
			copy(response[4:20], buffer[4:20]) // magic cookie and transaction ID
			binary.BigEndian.PutUint16(response[20:22], 0x0020)
			binary.BigEndian.PutUint16(response[22:24], 8)
			response[25] = 0x01
			binary.BigEndian.PutUint16(response[26:28], uint16(udpSource.Port)^0x2112)
			cookie := []byte{0x21, 0x12, 0xA4, 0x42}
			for i := 0; i < 4; i++ {
				response[28+i] = ip[i] ^ cookie[i]
			}
			if _, err := conn.WriteTo(response, source); err == nil {
				access.Lock()
				answered++
				access.Unlock()
			}
		}
	}()
	t.Cleanup(func() {
		conn.Close()
		<-done
	})
	return uint16(conn.LocalAddr().(*net.UDPAddr).Port), func() int {
		access.Lock()
		defer access.Unlock()
		return answered
	}
}

// stunService builds a box from the config and a STARTED service over it.
func stunService(t *testing.T, config string) *StartedService {
	t.Helper()
	outboundRegistry := outbound.NewRegistry()
	direct.RegisterOutbound(outboundRegistry)
	block.RegisterOutbound(outboundRegistry)
	socks.RegisterOutbound(outboundRegistry)
	group.RegisterSelector(outboundRegistry)
	dnsRegistry := dns.NewTransportRegistry()
	hosts.RegisterTransport(dnsRegistry)
	ctx := box.Context(context.Background(), inbound.NewRegistry(), outboundRegistry, endpoint.NewRegistry(), dnsRegistry, boxservice.NewRegistry(), certificate.NewRegistry())
	options, err := parseConfig(ctx, config)
	if err != nil {
		t.Fatalf("parse config: %v", err)
	}
	instance, err := box.New(box.Options{Context: ctx, Options: options})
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
		},
	}
}

// stunTestConfig: route.final is a block outbound that cannot reach the
// responder; stun.test goes direct, reject.stun.test is rejected, slow.stun.test
// goes through a SOCKS server that answers nothing (slowSocks is its address).
func stunTestConfig(slowSocks string) string {
	return `{
  "log": {"disabled": true},
  "dns": {
    "servers": [{"type": "hosts", "tag": "hosts", "predefined": {
      "stun.test": "127.0.0.1", "reject.stun.test": "127.0.0.1", "slow.stun.test": "127.0.0.1"
    }}],
    "final": "hosts"
  },
  "outbounds": [
    {"type": "block", "tag": "blocked"},
    {"type": "direct", "tag": "direct"},
    {"type": "socks", "tag": "slow", "server": "127.0.0.1", "server_port": ` + portOf(slowSocks) + `}
  ],
  "route": {
    "final": "blocked",
    "default_domain_resolver": "hosts",
    "rules": [
      {"domain": ["reject.stun.test"], "action": "reject"},
      {"domain": ["slow.stun.test"], "outbound": "slow"},
      {"domain": ["stun.test"], "outbound": "direct"}
    ]
  }
}`
}

func portOf(address string) string {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return "1"
	}
	return port
}

type recordingSTUNStream struct {
	grpc.ServerStream
	ctx    context.Context
	access sync.Mutex
	events []*STUNTestProgress
}

func newRecordingSTUNStream(ctx context.Context) *recordingSTUNStream {
	return &recordingSTUNStream{ctx: ctx}
}

func (s *recordingSTUNStream) Context() context.Context { return s.ctx }

func (s *recordingSTUNStream) Send(event *STUNTestProgress) error {
	s.access.Lock()
	defer s.access.Unlock()
	s.events = append(s.events, event)
	return nil
}

func (s *recordingSTUNStream) all() []*STUNTestProgress {
	s.access.Lock()
	defer s.access.Unlock()
	return append([]*STUNTestProgress(nil), s.events...)
}

func (s *recordingSTUNStream) final() *STUNTestProgress {
	events := s.all()
	if len(events) == 0 {
		return nil
	}
	return events[len(events)-1]
}
