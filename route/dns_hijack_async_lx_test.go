// SPEC 046. HijackDNSPacket is invoked synchronously from the stack packet
// loop. Upstream dispatches the exchange off the caller since 04b42a812; this
// guard runs the real DNS router and transports over a dial that hangs (a DNS
// server behind a dead detour) and fails if the loop is blocked again.
//
// The two transports cover the two branches of queryMultiplexer.dispatch: udp
// goes through exchangeAsync, the call 04b42a812 moved off the caller; tcp,
// which probes connection reuse first, goes through exchangeSingle. Undoing
// 04b42a812 alone turns only udp red.
package route

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
)

// hungDialer never connects: every dial lasts until its context ends.
type hungDialer struct {
	dials atomic.Int32
}

func (d *hungDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	d.dials.Add(1)
	<-ctx.Done()
	return nil, ctx.Err()
}

func (d *hungDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

type singleTransportManager struct {
	adapter.DNSTransportManager
	transport adapter.DNSTransport
}

func (m *singleTransportManager) Default() adapter.DNSTransport {
	return m.transport
}

func TestHijackDNSPacket_hungDialDoesNotBlockCaller(t *testing.T) {
	server := M.ParseSocksaddr("192.0.2.1:53")
	logger := log.NewNOPFactory().NewLogger("test")
	for name, newTransport := range map[string]func(dialer *hungDialer) adapter.DNSTransport{
		C.DNSTypeUDP: func(dialer *hungDialer) adapter.DNSTransport {
			return transport.NewUDPRaw(logger, dns.NewTransportAdapter(C.DNSTypeUDP, "dead", nil), dialer, server)
		},
		C.DNSTypeTCP: func(dialer *hungDialer) adapter.DNSTransport {
			return transport.NewTCPRaw(dns.NewTransportAdapter(C.DNSTypeTCP, "dead", nil), dialer, server)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dialer := &hungDialer{}
			// The hung exchanges end with the test, not with the DNS timeout.
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			ctx = service.ContextWith[adapter.DNSTransportManager](ctx, &singleTransportManager{transport: newTransport(dialer)})
			dnsRouter, err := dns.NewRouter(ctx, log.NewNOPFactory(), option.DNSOptions{})
			if err != nil {
				t.Fatal(err)
			}
			r := &Router{logger: logger, dns: dnsRouter}

			// Unique names: each one is an exchange of its own, and all but the
			// first also wait for the dial that is already in flight.
			returned := make(chan struct{})
			go func() {
				defer close(returned)
				for i := range 8 {
					var message mDNS.Msg
					message.SetQuestion(fmt.Sprintf("host%d.example.com.", i), mDNS.TypeA)
					payload, packErr := message.Pack()
					if packErr != nil {
						t.Error(packErr)
						return
					}
					r.HijackDNSPacket(ctx, payload, nil, adapter.InboundContext{})
				}
			}()
			select {
			case <-returned:
			case <-time.After(2 * time.Second):
				t.Fatal("HijackDNSPacket blocked on a hung dial")
			}
			// The queries did reach the hung dial.
			for deadline := time.Now().Add(2 * time.Second); dialer.dials.Load() == 0; time.Sleep(time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("no query reached the transport")
				}
			}
		})
	}
}
