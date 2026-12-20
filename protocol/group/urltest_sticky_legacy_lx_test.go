// lx:begin SPEC 019 round_robin: the sticky lists written before base_domain

package group

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
)

// legacyInputs are connections of every shape: a name, a name in capitals, an IP, an
// IP in place of the name, no program, nothing at all.
func legacyInputs() []struct {
	ctx         context.Context
	destination M.Socksaddr
} {
	source := M.Socksaddr{Addr: netip.MustParseAddr("192.168.1.7"), Port: 51000}
	withMetadata := func(domain, process string, source M.Socksaddr) context.Context {
		metadata := &adapter.InboundContext{Domain: domain, Source: source}
		if process != "" {
			metadata.ProcessInfo = &adapter.ConnectionOwner{ProcessPaths: []string{process}}
		}
		return adapter.WithContext(context.Background(), metadata)
	}
	return []struct {
		ctx         context.Context
		destination M.Socksaddr
	}{
		{withMetadata("www.example.com", "/usr/bin/app", source), M.ParseSocksaddrHostPort("203.0.113.7", 443)},
		{withMetadata("auth.example.com", "/usr/bin/app", source), M.ParseSocksaddrHostPort("203.0.113.8", 443)},
		{withMetadata("WWW.Example.com.", "", source), M.ParseSocksaddrHostPort("2001:db8::7", 8443)},
		{withMetadata("", "/usr/bin/app", source), M.ParseSocksaddrHostPort("203.0.113.7", 443)},
		{withMetadata("192.0.2.1", "/usr/bin/app", M.Socksaddr{}), M.ParseSocksaddrHostPort("192.0.2.1", 80)},
		{context.Background(), M.ParseSocksaddrHostPort("dial.example.org", 443)},
		{context.Background(), M.Socksaddr{}},
	}
}

// The slot hash and the table key of the lists written before base_domain, recorded on
// the core before it (778f0e050): the same slots and the same records.
func TestStickyLegacy_keys(t *testing.T) {
	lists := [][]string{
		{C.URLTestStickyProcess, C.URLTestStickyDomain},
		{C.URLTestStickyDomain},
		{C.URLTestStickyProcess},
		{C.URLTestStickySourceIP, C.URLTestStickyDestIP, C.URLTestStickyDestPort},
		{C.URLTestStickyDestPort, C.URLTestStickyDomain, C.URLTestStickyDestIP},
	}
	var got strings.Builder
	for _, list := range lists {
		b := &balancer{stickyHash: list}
		for _, input := range legacyInputs() {
			key := b.rrKeyOf(input.ctx, input.destination)
			fmt.Fprintf(&got, "%016x %016x\n", key.sticky, key.table)
		}
	}
	if got.String() != legacyKeys {
		t.Fatalf("the keys of an old list changed:\n%s", got.String())
	}
}

// The shifts of ["process","domain"] on a course of refusals and answers, recorded on
// the core before base_domain (778f0e050). Each step: the host, whether it answered,
// the shift and the mark of its key, the dials of every node so far.
func TestStickyLegacy_shifts(t *testing.T) {
	f := newShiftFixture(t, []string{"a", "b", "c", "d"}, []string{"a", "b", "c"})
	for _, node := range []string{"a", "b", "c"} {
		f.fb[node].set(&f.fb[node].openFail, "dead.example.com", true)
	}
	f.fb["a"].set(&f.fb["a"].openFail, "www.example.com", true)
	f.fb["b"].set(&f.fb["b"].openFail, "api.example.com", true)
	f.fb["b"].set(&f.fb["b"].silent, "auth.example.com", true)
	f.fb["c"].set(&f.fb["c"].silent, "auth.example.com", true)
	var got strings.Builder
	for round := 0; round < 6; round++ {
		if round == 4 {
			f.s.balancer.rrResetMarks()
		}
		for _, host := range []string{"www.example.com", "dead.example.com", "api.example.com", "auth.example.com"} {
			metadata := &adapter.InboundContext{Domain: host, ProcessInfo: &adapter.ConnectionOwner{ProcessPaths: []string{"/usr/bin/app"}}}
			ctx := adapter.WithContext(context.Background(), metadata)
			_, answered := f.dial(t, ctx, host)
			f.waitCheck(t)
			shift, marked := f.shift(ctx, host)
			fmt.Fprintf(&got, "%s %t %d %t %d/%d/%d\n", host, answered, shift, marked, f.dials("a"), f.dials("b"), f.dials("c"))
		}
	}
	if got.String() != legacyShifts {
		t.Fatalf("the shifts of an old list changed:\n%s", got.String())
	}
}

const legacyKeys = `eba11ea6b009001e eba11ea6b009001e
c113737b6c8791eb c113737b6c8791eb
95537e92842c76c9 95537e92842c76c9
8cc5765a3b56d6e6 08d23ae5ef4f23d5
4fb6962156362b75 4fb6962156362b75
9a8f6c1175fb395d 9a8f6c1175fb395d
af63bd4c8601b7df af63bd4c8601b7df
acc7e7b8b7a0236b acc7e7b8b7a0236b
20086e14ca92e65c 20086e14ca92e65c
8b611e8b53c53bbf 8b611e8b53c53bbf
cbf29ce484222325 8a85c60eae6e8ac8
714ef6f9d3c78218 714ef6f9d3c78218
94ab67d88b1bc4bf 94ab67d88b1bc4bf
cbf29ce484222325 cbf29ce484222325
4676ac67c8d11e82 3f9f87465389ac4a
4676ac67c8d11e82 290247f4d250cab7
cbf29ce484222325 8c1bade137296687
4676ac67c8d11e82 04611927d23f6ca9
4676ac67c8d11e82 82449c83ed307f61
cbf29ce484222325 23bd23db2e6aee27
cbf29ce484222325 cbf29ce484222325
b35acb844f2233e0 e63eb6300ed64470
3fc0935bf4ccedad 11d019132e7646ac
4e2a12c99a6cc499 551670a5019fccab
b35acb844f2233e0 b35acb844f2233e0
2c6f957079da7a86 07065f08db519a25
36e8fcd8c28ca90a 796075679b47df68
08328807b4eb6fed 08328807b4eb6fed
7e0d93567fbd5061 7e0d93567fbd5061
65ffec21f88dd639 65ffec21f88dd639
d61516d334f73890 d61516d334f73890
e16b2ab2a94ae9d9 e16b2ab2a94ae9d9
ecb88a4c357b1f8d ecb88a4c357b1f8d
d334d2d6d025bf0c d334d2d6d025bf0c
08328807b4eb6fed 08328807b4eb6fed
`

const legacyShifts = `www.example.com true 1 false 1/1/0
dead.example.com false 1 false 1/2/1
api.example.com true 0 false 2/2/1
auth.example.com false 0 false 2/2/2
www.example.com true 1 false 2/3/2
dead.example.com false 2 false 3/3/3
api.example.com true 0 false 4/3/3
auth.example.com false 1 false 4/3/4
www.example.com true 1 false 4/4/4
dead.example.com false 0 true 5/4/4
api.example.com true 0 false 6/4/4
auth.example.com true 1 false 7/4/4
www.example.com true 1 false 7/5/4
dead.example.com false 0 true 7/6/4
api.example.com true 0 false 8/6/4
auth.example.com true 1 false 9/6/4
www.example.com true 1 false 9/7/4
dead.example.com false 1 false 9/8/5
api.example.com true 0 false 10/8/5
auth.example.com true 1 false 11/8/5
www.example.com true 1 false 11/9/5
dead.example.com false 2 false 12/9/6
api.example.com true 0 false 13/9/6
auth.example.com true 1 false 14/9/6
`

// lx:end SPEC 019
