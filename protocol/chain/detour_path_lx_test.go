package chain

import (
	"net"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 073 §4, SPEC 017 — the detour path the connection list shows for a
// connection routed to a node of a chain position, not to the chain itself. It
// must name what the dial goes through.

// shownDetour is the Detour of a connection routed to tag.
func (s *stand) shownDetour(tag string, picks ...string) string {
	s.t.Helper()
	manager := trafficcontrol.NewManager()
	manager.SetOutboundManagerLx(s.outbound)
	node, loaded := s.outbound.Outbound(tag)
	if !loaded {
		s.t.Fatalf("no outbound %s", tag)
	}
	cell := new(adapter.ActualOutboundLx)
	for i := 0; i < len(picks); i += 2 {
		picked, _ := s.outbound.Outbound(picks[i+1])
		cell.Pick(picks[i], picked)
	}
	client, server := net.Pipe()
	defer server.Close()
	conn := manager.RoutedConnection(s.ctx, client, adapter.InboundContext{
		Network:          N.NetworkTCP,
		OutboundChain:    []adapter.Outbound{node},
		ActualOutboundLx: cell,
	}, nil, node)
	defer conn.Close()
	return strings.Join(conn.(trafficcontrol.Tracker).Metadata().Detour, " ")
}

func assertDetour(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("detour path:\n got  %s\n want %s", got, want)
	}
}

func TestDetourPathDisabledPosition(t *testing.T) {
	s := newStand(t)
	s.fake("in")
	s.fake("mid")
	s.fake("exit")
	s.chain("virt", "in", "mid", "exit")
	s.build()
	c := s.chainOf("virt")
	c.directDialer = fakeDirectDialer{}
	c.directOnce.Do(func() {})
	assertTrace(t, s.dial("exit"), "exit[virt#1]", "mid[virt#0]", "in[]")
	assertDetour(t, s.shownDetour("exit"), "virt#1 mid virt#0 in")

	requireNoError(t, c.SetPositionEnabled(1, false))
	assertTrace(t, s.dial("exit"), "exit[virt#1]", "in[]")
	assertDetour(t, s.shownDetour("exit"), "virt#1 virt#0 in")

	// The entry is off too: the last hop dials the real network itself.
	requireNoError(t, c.SetPositionEnabled(0, false))
	assertTrace(t, s.dial("exit"), "exit[virt#1]", "direct-fallback")
	assertDetour(t, s.shownDetour("exit"), "virt#1 virt#0")
	// A chain of its own reports positions only.
	assertDetour(t, s.shownDetour("virt"), "exit")
}

func TestDetourPathDirectOnPosition(t *testing.T) {
	s := newStand(t)
	s.fake("in")
	s.add("direct", C.TypeDirect, &option.DirectOutboundOptions{})
	s.fake("exit")
	s.chain("virt", "in", "direct", "exit")
	s.build()
	assertTrace(t, s.dial("exit"), "exit[virt#1]", "in[]")
	assertDetour(t, s.shownDetour("exit"), "virt#1 virt#0 in")
}

func TestDetourPathGroupPicksDirect(t *testing.T) {
	s := newStand(t)
	s.fake("in")
	s.add("direct", C.TypeDirect, &option.DirectOutboundOptions{})
	s.fake("m1")
	s.fake("m2")
	s.selector("inner", "m1", "direct", "m2")
	s.selector("sel", "direct", "inner")
	s.fake("exit")
	s.chain("virt", "in", "sel", "exit")
	s.build()
	assertTrace(t, s.dial("exit"), "exit[virt#1]", "in[]")
	assertDetour(t, s.shownDetour("exit"), "virt#1 sel virt#0 in")

	// The selected member of a nested group, not its first one.
	s.selectIn("sel", "inner")
	s.selectIn("inner", "m2")
	assertTrace(t, s.dial("exit"), "exit[virt#1]", "m2[virt#0]", "in[]")
	assertDetour(t, s.shownDetour("exit"), "virt#1 sel inner m2 virt#0 in")
	s.selectIn("inner", "direct")
	assertTrace(t, s.dial("exit"), "exit[virt#1]", "in[]")
	assertDetour(t, s.shownDetour("exit"), "virt#1 sel inner virt#0 in")

	// What a per-connection group picked for this connection wins.
	assertDetour(t, s.shownDetour("exit", "inner", "m1"), "virt#1 sel inner m1 virt#0 in")
	assertDetour(t, s.shownDetour("exit", "sel", "direct"), "virt#1 sel virt#0 in")
}

func TestDetourPathDirectOnEntry(t *testing.T) {
	s := newStand(t)
	s.add("direct", C.TypeDirect, &option.DirectOutboundOptions{})
	s.fake("m")
	s.selector("sel", "direct", "m")
	s.fake("exit")
	s.chain("virt", "sel", "exit")
	s.build()
	// On the entry direct is a node like any other.
	assertTrace(t, s.dial("exit"), "exit[virt#0]", "direct[]")
	assertDetour(t, s.shownDetour("exit"), "virt#0 sel direct")
}
