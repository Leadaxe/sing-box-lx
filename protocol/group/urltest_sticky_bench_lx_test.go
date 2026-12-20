// lx:begin SPEC 019 round_robin: the price of the sticky key of a connection

package group

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
)

func BenchmarkStickyKey(b *testing.B) {
	source := M.ParseSocksaddrHostPort("192.168.1.7", 51000)
	destination := M.ParseSocksaddrHostPort("203.0.113.7", 443)
	for _, list := range []struct {
		name   string
		sticky []string
		domain string
	}{
		{"process,domain", []string{"process", "domain"}, "www.shop.example.co.uk"},
		{"process,domain/ip", []string{"process", "domain"}, ""},
		{"default", []string{"process|source_ip", "base_domain|process|dest_ip"}, "www.shop.example.co.uk"},
		{"default/capitals", []string{"process|source_ip", "base_domain|process|dest_ip"}, "WWW.Shop.Example.co.uk"},
		{"default/idn", []string{"process|source_ip", "base_domain|process|dest_ip"}, "www.bücher.de"},
		{"default/ip", []string{"process|source_ip", "base_domain|process|dest_ip"}, ""},
	} {
		b.Run(list.name, func(b *testing.B) {
			balancer := &balancer{poolSize: 3, stickyHash: list.sticky}
			ctx := adapter.WithContext(context.Background(), &adapter.InboundContext{
				Source: source, Domain: list.domain,
				ProcessInfo: &adapter.ConnectionOwner{ProcessPaths: []string{"/usr/bin/app"}},
			})
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				if !balancer.rrKeyOf(ctx, destination).valid {
					b.Fatal("no key")
				}
			}
		})
	}
}

// lx:end SPEC 019
