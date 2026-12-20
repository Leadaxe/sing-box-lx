// lx:begin SPEC 019 round_robin: base_domain, chains of sticky_hash and the default list

package group

import (
	"context"
	"net/netip"
	"slices"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
)

// StickyHashForTest is the list the group runs with: for the tests over a live box.
func (s *URLTest) StickyHashForTest() []string {
	return s.balancer.stickyHash
}

func TestStickyChain_startErrors(t *testing.T) {
	for _, test := range []struct {
		list []string
		want string // "" — the list is accepted
	}{
		{[]string{"process", "domain"}, ""},
		{[]string{"process|source_ip", "base_domain|process|dest_ip"}, ""},
		{[]string{"domain|base_domain|source_ip|dest_ip|dest_port|process"}, ""},
		{[]string{"domain", "base_domain"}, ""},
		{[]string{"none"}, ""},
		{[]string{"none", "process"}, `urltest sticky_hash: "none" must be the only component (it disables stickiness)`},
		{[]string{"process|none"}, `urltest sticky_hash: "none" must be the only component (it disables stickiness)`},
		{[]string{"none|process"}, `urltest sticky_hash: "none" must be the only component (it disables stickiness)`},
		{[]string{"none", "none"}, `urltest sticky_hash: "none" must be the only component (it disables stickiness)`},
		{[]string{"registrable_domain"}, "unknown urltest sticky_hash component: registrable_domain"},
		{[]string{"process|bogus"}, "unknown urltest sticky_hash component: bogus"},
		{[]string{"process |domain"}, "unknown urltest sticky_hash component: process "},
		{[]string{"process||domain"}, `urltest sticky_hash: empty component in "process||domain"`},
		{[]string{"|process"}, `urltest sticky_hash: empty component in "|process"`},
		{[]string{"process|"}, `urltest sticky_hash: empty component in "process|"`},
		{[]string{"|"}, `urltest sticky_hash: empty component in "|"`},
		{[]string{"process", ""}, `urltest sticky_hash: empty component in ""`},
	} {
		_, err := newBalancer(option.URLTestOutboundOptions{
			Mode: C.URLTestModeBalancer, Balancer: &option.URLTestBalancerOptions{StickyHash: test.list},
		})
		var got string
		if err != nil {
			got = err.Error()
		}
		if got != test.want {
			t.Errorf("%q: %q, want %q", test.list, got, test.want)
		}
	}
}

// The default list where the core knows the program and where it does not, with a
// name and without (SPEC §2).
func TestStickyChain_default(t *testing.T) {
	b, err := newBalancer(option.URLTestOutboundOptions{Mode: C.URLTestModeBalancer})
	if err != nil {
		t.Fatal(err)
	}
	destination := M.ParseSocksaddrHostPort("203.0.113.7", 443)
	for _, test := range []struct {
		name, process, domain string
		key                   string
		site                  bool
	}{
		{"phone, a name", "/app", "www.example.com", "/app\x00example.com", true},
		{"phone, no name", "/app", "", "/app\x00/app", false},
		{"phone, an address for a name", "/app", "203.0.113.7", "/app\x00/app", false},
		{"router, a name", "", "www.example.com", "192.168.1.7\x00example.com", true},
		{"router, no name", "", "", "192.168.1.7\x00203.0.113.7", false},
	} {
		metadata := &adapter.InboundContext{Domain: test.domain, Source: M.Socksaddr{Addr: netip.MustParseAddr("192.168.1.7"), Port: 51000}}
		if test.process != "" {
			metadata.ProcessInfo = &adapter.ConnectionOwner{ProcessPaths: []string{test.process}}
		}
		ctx := adapter.WithContext(context.Background(), metadata)
		key := b.rrKeyOf(ctx, destination)
		if key.sticky != hashKey(test.key) || b.stickyKey(ctx, destination) != test.key {
			t.Errorf("%s: the key is %q, want %q", test.name, b.stickyKey(ctx, destination), test.key)
		}
		if (key.base != 0) != test.site {
			t.Errorf("%s: base key %v, want %v", test.name, key.base != 0, test.site)
		}
	}
}

// Whether the destination is in the sticky key already, and whether the site has a
// record, is decided by the component that gave the value, not by the list.
func TestStickyChain_takenValue(t *testing.T) {
	ctx := func(process, domain string) context.Context {
		metadata := &adapter.InboundContext{Domain: domain}
		if process != "" {
			metadata.ProcessInfo = &adapter.ConnectionOwner{ProcessPaths: []string{process}}
		}
		return adapter.WithContext(context.Background(), metadata)
	}
	destination := M.ParseSocksaddrHostPort("203.0.113.7", 443)
	for _, test := range []struct {
		list            []string
		process, domain string
		inKey, site     bool
		label           string
	}{
		{[]string{"domain"}, "", "www.example.com", true, false, "www.example.com"},
		{[]string{"process|domain"}, "/app", "www.example.com", false, false, "www.example.com"},
		{[]string{"process|domain"}, "", "www.example.com", true, false, "www.example.com"},
		{[]string{"process|dest_ip"}, "/app", "", false, false, "203.0.113.7"},
		{[]string{"process|dest_ip"}, "", "", true, false, "203.0.113.7"},
		{[]string{"base_domain"}, "", "www.example.com", false, true, "www.example.com"},
		{[]string{"process|base_domain"}, "/app", "www.example.com", false, false, "www.example.com"},
		{[]string{"process|base_domain"}, "", "www.example.com", false, true, "www.example.com"},
		{[]string{"domain", "base_domain"}, "", "www.example.com", true, false, "www.example.com"},
		{[]string{"base_domain", "domain"}, "", "www.example.com", true, false, "www.example.com"},
		{[]string{"base_domain", "process|domain"}, "/app", "www.example.com", false, true, "www.example.com"},
		{[]string{"base_domain", "process|domain"}, "", "www.example.com", true, false, "www.example.com"},
		{[]string{"base_domain|dest_port"}, "", "", false, false, "203.0.113.7:443"},
	} {
		b := &balancer{stickyHash: test.list}
		key := b.rrKeyOf(ctx(test.process, test.domain), destination)
		if (key.table == key.sticky) != test.inKey || (key.base != 0) != test.site || key.label() != test.label {
			t.Errorf("%q process %q domain %q: in the key %v, site %v, label %s", test.list, test.process, test.domain, key.table == key.sticky, key.base != 0, key.label())
		}
	}
}

// The hosts of a site have one slot and records of their own; another program and
// another node in a neighbour slot change nothing; the name comes from the request,
// not from the address the router resolved it to.
func TestStickyBaseDomain_slot(t *testing.T) {
	b := rrBalancer(t, 6, []string{C.URLTestStickyProcess, C.URLTestStickyBaseDomain})
	slots := []string{"a", "b", "c", "d", "e", "f"}
	b.setSlots(slots)
	_, resolve := resolveFrom(append(slices.Clone(slots), "replacement")...)
	destination := M.Socksaddr{Addr: netip.MustParseAddr("192.0.2.1"), Port: 443}
	withHost := func(host, process string) context.Context {
		return adapter.WithContext(context.Background(), &adapter.InboundContext{
			Domain: host, ProcessInfo: &adapter.ConnectionOwner{ProcessPaths: []string{process}},
		})
	}
	www, auth := withHost("www.example.co.uk", "chrome.exe"), withHost("auth.example.co.uk", "chrome.exe")
	key, sibling := b.rrKeyOf(www, destination), b.rrKeyOf(auth, destination)
	want := hashKey("chrome.exe\x00example.co.uk")
	if key.sticky != want || sibling.sticky != want {
		t.Fatalf("the hosts of a site share the slot hash: %+v %+v", key, sibling)
	}
	if key.table == sibling.table || key.base == 0 || key.base != sibling.base || key.base == key.table || key.base == key.sticky {
		t.Fatalf("a record per host and one for the site: %+v %+v", key, sibling)
	}
	if b.rrKeyOf(withHost("auth.example.co.uk", "msedge.exe"), destination).sticky == want {
		t.Fatal("the program is a component of its own")
	}
	if b.rrKeyOf(www, destDomain("unrelated.net")).sticky != want {
		t.Fatal("the name of the request goes before the destination of the dial")
	}
	if b.rrKeyOf(context.Background(), destDomain("www.example.co.uk")).sticky != hashKey("\x00example.co.uk") {
		t.Fatal("without metadata the name is that of the dial")
	}
	chosen := int(want % uint64(len(slots)))
	if got := b.pick(www, destination, nil, resolve).Tag(); got != slots[chosen] {
		t.Fatalf("picked %s, want %s", got, slots[chosen])
	}
	slots[(chosen+1)%len(slots)] = "replacement"
	b.setSlots(slots)
	if got := b.pick(auth, destination, nil, resolve).Tag(); got != slots[chosen] {
		t.Fatalf("another slot changed its node: picked %s, want %s", got, slots[chosen])
	}
}

// Connections with no name, base_domain alone: one slot, a record per address, no
// record of a site.
func TestStickyBaseDomain_noName(t *testing.T) {
	b := rrBalancer(t, 6, []string{C.URLTestStickyBaseDomain})
	one, two := b.rrKeyOf(context.Background(), siteAddr("192.0.2.7")), b.rrKeyOf(context.Background(), siteAddr("2001:db8::2"))
	if one.sticky != hashKey("") || two.sticky != one.sticky || one.table == two.table || one.base != 0 || two.base != 0 {
		t.Fatalf("addresses: %+v %+v", one, two)
	}
	if key := b.rrKeyOf(context.Background(), M.Socksaddr{}); key.sticky != one.sticky || key.table != key.sticky || key.base != 0 {
		t.Fatalf("no destination: %+v", key)
	}
}

// lx:end SPEC 019
