//go:build with_tailscale

package tailscale

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tailscale"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

var errTrapped = errors.New("trapped")

// trapOutbound refuses every dial and keeps its destination.
type trapOutbound struct {
	adapter.Outbound
	access sync.Mutex
	dials  []string
}

func (o *trapOutbound) Tag() string { return "trap" }

func (o *trapOutbound) DialContext(_ context.Context, _ string, destination M.Socksaddr) (net.Conn, error) {
	o.access.Lock()
	defer o.access.Unlock()
	o.dials = append(o.dials, destination.String())
	return nil, errTrapped
}

func (o *trapOutbound) take() []string {
	o.access.Lock()
	defer o.access.Unlock()
	dials := o.dials
	o.dials = nil
	return dials
}

type trapOutbounds struct {
	adapter.OutboundManager
	traps map[string]*trapOutbound
}

func (m *trapOutbounds) Outbound(tag string) (adapter.Outbound, bool) {
	trap, loaded := m.traps[tag]
	return trap, loaded
}

func (m *trapOutbounds) BindReference(reference option.OutboundReference, tag *string) error {
	if tag != nil {
		*tag = reference.Tag
	}
	return nil
}

type trapNetwork struct{ adapter.NetworkManager }

func (trapNetwork) InterfaceFinder() control.InterfaceFinder {
	return control.NewDefaultInterfaceFinder()
}
func (trapNetwork) AutoDetectInterface() bool                                { return false }
func (trapNetwork) AutoDetectInterfaceFunc(**control.Interface) control.Func { return nil }
func (trapNetwork) ProtectFunc() control.Func                                { return nil }
func (trapNetwork) AutoRedirectOutputMark() uint32                           { return 0 }
func (trapNetwork) AutoRedirectOutputMarkFunc() control.Func                 { return nil }
func (trapNetwork) DefaultOptions() adapter.NetworkOptions                   { return adapter.NetworkOptions{} }

func (trapNetwork) InterfaceMonitor() tun.DefaultInterfaceMonitor { return nil }
func (trapNetwork) UpdateInterfaces() error                         { return nil }

type trapEndpoints struct{ adapter.EndpointManager }

func (trapEndpoints) Endpoints() []adapter.Endpoint { return nil }

type trapTransports struct{ adapter.DNSTransportManager }

func (trapTransports) Transports() []adapter.DNSTransport { return nil }
func (trapTransports) Default() adapter.DNSTransport      { return nil }

type trapDNS struct{ adapter.DNSRouter }

func (trapDNS) Lookup(context.Context, string, adapter.DNSQueryOptions) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("192.0.2.53")}, nil
}

// A node behind a detour shows its address neither to the control server nor to
// a DERP relay; derp_dialer sends DERP another way when it is set.
func TestDetourCarriesControlAndDERP_LX(t *testing.T) {
	for name, derpDialer := range map[string]*option.DialerOptions{
		"detour":      nil,
		"derp_dialer": {Detour: option.OutboundReference{Tag: "other"}},
	} {
		t.Run(name, func(t *testing.T) {
			outbounds := &trapOutbounds{traps: map[string]*trapOutbound{"trap": {}, "other": {}}}
			ctx := service.ContextWith[adapter.OutboundManager](t.Context(), outbounds)
			ctx = service.ContextWith[adapter.NetworkManager](ctx, trapNetwork{})
			ctx = service.ContextWith[adapter.EndpointManager](ctx, trapEndpoints{})
			ctx = service.ContextWith[adapter.DNSRouter](ctx, trapDNS{})
			ctx = service.ContextWith[adapter.DNSTransportManager](ctx, trapTransports{})
			options := option.TailscaleEndpointOptions{StateDirectory: t.TempDir(), TaildropDirectory: t.TempDir(), DERPDialer: derpDialer}
			options.Detour = option.OutboundReference{Tag: "trap"}
			if derpDialer != nil {
				options.DERPRegion = 1
			}
			created, err := NewEndpoint(ctx, nil, log.NewNOPFactory().Logger(), "ts", options)
			if err != nil {
				t.Fatal(err)
			}
			var started *tailscale.StartOptions
			previous := startClientLx
			startClientLx = func(_ *tailscale.Client, _ context.Context, options tailscale.StartOptions) error {
				started = &options
				return errTrapped
			}
			defer func() { startClientLx = previous }()
			scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
			defer scope.Close()
			for _, stage := range adapter.ListStartStages {
				if err := created.Start(stage, scope); err != nil {
					t.Fatal(err)
				}
			}
			if started == nil {
				t.Fatal("the client was not started: ", created.(*Endpoint).startFailure.Load().err)
			}
			for purpose, dialer := range map[string]N.Dialer{"control": started.ControlDialer, "derp": started.Environment.DERPDialer} {
				destination := M.ParseSocksaddr("192.0.2.1:443")
				_, _ = dialer.DialContext(t.Context(), N.NetworkTCP, destination)
				want := map[string][]string{"trap": {destination.String()}}
				if purpose == "derp" && derpDialer != nil {
					want = map[string][]string{"other": {destination.String()}}
				}
				for tag, trap := range outbounds.traps {
					if dials := trap.take(); !slices.Equal(dials, want[tag]) {
						t.Errorf("%s: %s dialed %v, want %v", purpose, tag, dials, want[tag])
					}
				}
			}
		})
	}
}
