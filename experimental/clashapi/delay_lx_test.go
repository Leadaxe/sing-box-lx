package clashapi

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/certificate"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/clashmode"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
)

type delayTestOutbound struct {
	adapter.Outbound
	dial func(context.Context, string, M.Socksaddr) (net.Conn, error)
}

func (o *delayTestOutbound) Tag() string            { return "direct" }
func (o *delayTestOutbound) Dependencies() []string { return nil }
func (o *delayTestOutbound) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return o.dial(ctx, network, destination)
}

type delayTestGroup struct {
	adapter.OutboundGroup
	member adapter.Outbound
}

func (g *delayTestGroup) Tag() string                      { return "selector" }
func (g *delayTestGroup) All() []string                    { return []string{g.member.Tag()} }
func (g *delayTestGroup) Selected(string) adapter.Outbound { return g.member }

type delayTestOutbounds struct {
	adapter.OutboundManager
	members []adapter.Outbound
}

func (m *delayTestOutbounds) Outbound(tag string) (adapter.Outbound, bool) {
	for _, o := range m.members {
		if o.Tag() == tag {
			return o, true
		}
	}
	return nil, false
}

func (m *delayTestOutbounds) Outbounds() []adapter.Outbound { return m.members }

func newDelayTestAPI(t *testing.T, ctx context.Context, trustedPEM []byte, outbound *delayTestOutbound) *httptest.Server {
	t.Helper()
	ctx = service.ContextWithDefaultRegistry(ctx)
	logFactory := log.NewNOPFactory()
	if trustedPEM != nil {
		store, err := certificate.NewStore(ctx, logFactory.Logger(), option.CertificateOptions{
			Store:       C.CertificateStoreNone,
			Certificate: []string{string(trustedPEM)},
		})
		if err != nil {
			t.Fatal(err)
		}
		service.MustRegister[adapter.CertificateStore](ctx, store)
	}
	service.MustRegister[adapter.OutboundManager](ctx, &delayTestOutbounds{
		members: []adapter.Outbound{outbound, &delayTestGroup{member: outbound}},
	})
	service.MustRegisterPtr(ctx, urltest.NewHistoryStorage())
	service.MustRegisterPtr(ctx, new(trafficcontrol.Manager))
	service.MustRegisterPtr(ctx, new(clashmode.Manager))

	server, err := NewServer(ctx, logFactory, option.ClashAPIOptions{})
	if err != nil {
		t.Fatal(err)
	}
	api := httptest.NewUnstartedServer(nil)
	api.Config = server.(*Server).httpServer
	api.Start()
	t.Cleanup(api.Close)
	return api
}

func unrelatedDelayTestCA(t *testing.T) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		BasicConstraintsValid: true,
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestDelayCustomCA(t *testing.T) {
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// The proxy endpoint treats a delay rounded down to zero as an error.
		time.Sleep(2 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(target.Close)
	var dialer net.Dialer
	outbound := &delayTestOutbound{dial: func(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
		return dialer.DialContext(ctx, network, destination.String())
	}}
	trustedPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: target.Certificate().Raw})
	for _, tc := range []struct {
		name      string
		roots     []byte
		wantTrust bool
	}{
		{name: "trusted", roots: trustedPEM, wantTrust: true},
		{name: "unrelated_CA", roots: unrelatedDelayTestCA(t)},
		{name: "system_roots"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			api := newDelayTestAPI(t, t.Context(), tc.roots, outbound)
			for _, route := range []struct {
				path string
				key  string
			}{
				{path: "/proxies/direct/delay", key: "delay"},
				{path: "/group/selector/delay", key: "direct"},
			} {
				t.Run(route.key, func(t *testing.T) {
					response, err := api.Client().Get(api.URL + route.path + "?timeout=2000&url=" + url.QueryEscape(target.URL))
					if err != nil {
						t.Fatal(err)
					}
					defer response.Body.Close()
					if !tc.wantTrust && route.key == "delay" {
						if response.StatusCode != http.StatusServiceUnavailable {
							t.Fatalf("untrusted proxy probe returned %s, want 503", response.Status)
						}
						return
					}
					if response.StatusCode != http.StatusOK {
						t.Fatalf("probe returned %s, want 200", response.Status)
					}
					var delays map[string]uint16
					if err := json.NewDecoder(response.Body).Decode(&delays); err != nil {
						t.Fatal(err)
					}
					if tc.wantTrust && delays[route.key] == 0 || !tc.wantTrust && len(delays) != 0 {
						t.Fatalf("want trust %t, got delays %v", tc.wantTrust, delays)
					}
				})
			}
		})
	}
}

// The single probe keeps the upstream lifetime: it is bound to the core and to its own
// timeout, not to the HTTP request, so a client that leaves does not erase the history.
func TestProxyDelayCancellation(t *testing.T) {
	for _, reason := range []string{"timeout", "core"} {
		t.Run(reason, func(t *testing.T) {
			coreCtx, cancelCore := context.WithCancel(t.Context())
			defer cancelCore()
			started := make(chan struct{})
			finished := make(chan error, 1)
			outbound := &delayTestOutbound{dial: func(ctx context.Context, _ string, _ M.Socksaddr) (net.Conn, error) {
				close(started)
				<-ctx.Done()
				finished <- ctx.Err()
				return nil, ctx.Err()
			}}
			api := newDelayTestAPI(t, coreCtx, nil, outbound)
			timeout := "5000"
			if reason == "timeout" {
				timeout = "50"
			}
			responses := make(chan int, 1)
			go func() {
				response, err := api.Client().Get(api.URL + "/proxies/direct/delay?timeout=" + timeout)
				if err != nil {
					responses <- 0
					return
				}
				response.Body.Close()
				responses <- response.StatusCode
			}()
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("probe did not start")
			}
			var wantErr error = context.Canceled
			if reason == "timeout" {
				wantErr = context.DeadlineExceeded
			} else {
				cancelCore()
			}
			select {
			case err := <-finished:
				if !errors.Is(err, wantErr) {
					t.Fatalf("probe stopped with %v, want %v", err, wantErr)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("probe did not stop")
			}
			select {
			case status := <-responses:
				if reason == "timeout" && status != http.StatusGatewayTimeout {
					t.Fatalf("timeout returned HTTP %d, want 504", status)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("HTTP request did not stop")
			}
		})
	}
}
