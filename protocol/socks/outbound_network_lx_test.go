package socks

import (
	"context"
	"slices"
	"testing"

	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 200 — the guard of the seam in NewOutbound: without it the SOCKS4
// cases report UDP and the udp-only config starts.
func TestLxOutboundNetworkByVersion(t *testing.T) {
	tests := []struct {
		name    string
		options option.SOCKSOutboundOptions
		want    []string
		wantErr string
	}{
		{
			name: "socks4 default network",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       "4",
			},
			want: []string{N.NetworkTCP},
		},
		{
			name: "socks4a default network",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       "4a",
			},
			want: []string{N.NetworkTCP},
		},
		{
			name: "socks4 explicit udp without uot returns error",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       "4",
				Network:       option.NetworkList(N.NetworkUDP),
			},
			wantErr: "socks4 does not support UDP",
		},
		{
			name: "socks4 explicit udp with uot returns error",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       "4",
				Network:       option.NetworkList(N.NetworkUDP),
				UDPOverTCP:    &option.UDPOverTCPOptions{Enabled: true},
			},
			wantErr: "socks4 does not support UDP",
		},
		{
			name: "socks4a explicit udp without uot returns error",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       "4a",
				Network:       option.NetworkList(N.NetworkUDP),
			},
			wantErr: "socks4a does not support UDP; enable udp_over_tcp or use version 5",
		},
		{
			name: "socks4a explicit udp with uot enabled",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       "4a",
				Network:       option.NetworkList(N.NetworkUDP),
				UDPOverTCP:    &option.UDPOverTCPOptions{Enabled: true},
			},
			want: []string{N.NetworkUDP},
		},
		{
			name: "socks4 with uot enabled stays tcp only",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       "4",
				UDPOverTCP:    &option.UDPOverTCPOptions{Enabled: true},
			},
			want: []string{N.NetworkTCP},
		},
		{
			name: "socks4a with uot enabled",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       "4a",
				UDPOverTCP:    &option.UDPOverTCPOptions{Enabled: true},
			},
			want: []string{N.NetworkTCP, N.NetworkUDP},
		},
		{
			name: "socks5 default network",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       "5",
			},
			want: []string{N.NetworkTCP, N.NetworkUDP},
		},
		{
			name: "empty version defaults to socks5",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
			},
			want: []string{N.NetworkTCP, N.NetworkUDP},
		},
		{
			name: "socks5 explicit tcp",
			options: option.SOCKSOutboundOptions{
				ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1080},
				Version:       "5",
				Network:       option.NetworkList(N.NetworkTCP),
			},
			want: []string{N.NetworkTCP},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := NewOutbound(context.Background(), nil, nil, "socks-test", tc.options)
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("expected error, got nil (networks=%v)", out.Network())
				}
				if err.Error() != tc.wantErr {
					t.Fatalf("error = %q, want %q", err.Error(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := out.Network(); !slices.Equal(got, tc.want) {
				t.Fatalf("Network() = %v, want %v", got, tc.want)
			}
		})
	}
}
