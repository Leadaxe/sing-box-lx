package group

import (
	"context"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// SPEC 166, SPEC 168 — since upstream 37fffa325 a failed dial in
// URLTest.DialContext erases the leaf's history and re-selects at once
// (PerformUpdateCheck, which interrupts the group's connections when the
// selection changes). Every routed connection of ours goes through this code
// (SPEC 140); in fastest no failed open erases the history or moves the selection
// (I8, S5): only the probe of the complaint and the penalties do.

type reselectCloser struct{ closed atomic.Bool }

func (c *reselectCloser) Close() error {
	c.closed.Store(true)
	return nil
}

func newReselectTest(t *testing.T, nodes []*penaltyDialNode, delays map[string]uint16) (*URLTest, *URLTestGroup, *reselectCloser) {
	t.Helper()
	g := newPenaltyTestGroup(t, nodes, delays)
	closer := &reselectCloser{}
	g.interruptGroup.Add(closer, false)
	s := &URLTest{outbound: g.outbound, logger: log.NewNOPFactory().NewLogger("test"), group: g}
	return s, g, closer
}

// I8, I9, S5 — a dead path: the second attempt carries the connection, the member
// gets a penalty, the selection and the history stay, nothing is interrupted.
func TestDial_I8_S5_deadPathKeepsSelectionAndHistory(t *testing.T) {
	dead := &penaltyDialNode{tag: "dead", err: syscall.EHOSTUNREACH, typ: "socks"}
	alive := &penaltyDialNode{tag: "alive", addr: "server"}
	s, g, closer := newReselectTest(t, []*penaltyDialNode{dead, alive}, map[string]uint16{"dead": 10, "alive": 50})
	g.selectedOutboundTCP.Store(dead)
	g.checking.Store(true) // no complaint run: only the reaction of the open itself

	conn, err := s.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddrHostPort("example.org", 443))
	if err != nil {
		t.Fatal("the second attempt must carry the connection: ", err)
	}
	conn.Close()
	if g.selectedOutboundTCP.Load() != adapter.Outbound(dead) {
		t.Fatal("the selection does not follow the second attempt (I9)")
	}
	if closer.closed.Load() {
		t.Fatal("an error of an open interrupts nothing")
	}
	if g.penaltyOf("dead") != 1 {
		t.Fatalf("the dead node gets its penalty, got %d", g.penaltyOf("dead"))
	}
	if g.history.LoadURLTestHistory("dead") == nil {
		t.Fatal("an error of an open erases no history (I8)")
	}
}

// S5, scenario 33 — a refused open through a direct node is no longer the site's
// answer by the type of the node: the second attempt names the culprit (no split
// into "dead path" and "site answer", §11 item 16).
func TestDial_S5_refusedDirectGetsSecondAttempt(t *testing.T) {
	site := &penaltyDialNode{tag: "site", err: syscall.ECONNREFUSED}
	other := &penaltyDialNode{tag: "other", addr: "server"}
	s, g, closer := newReselectTest(t, []*penaltyDialNode{site, other}, map[string]uint16{"site": 10, "other": 50})
	g.selectedOutboundTCP.Store(site)
	g.checking.Store(true)

	conn, err := s.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddrHostPort("example.org", 443))
	if err != nil {
		t.Fatal("the second attempt opens through other: ", err)
	}
	conn.Close()
	if other.dials.Load() != 1 || g.penaltyOf("site") != 1 {
		t.Fatalf("one second attempt and a penalty: dials=%d p=%d", other.dials.Load(), g.penaltyOf("site"))
	}
	if g.history.LoadURLTestHistory("site") == nil || g.selectedOutboundTCP.Load() != adapter.Outbound(site) || closer.closed.Load() {
		t.Fatal("the history and the selection stay, nothing is interrupted")
	}
}

// The router calls PerformUpdateCheck of every urltest group of the chain on a
// failed open (route/conn.go). round_robin keeps no single selection: it
// re-selects nothing and interrupts nothing.
func TestRoundRobinPerformUpdateCheckIsNoop(t *testing.T) {
	a := &penaltyDialNode{tag: "a", addr: "server"}
	b := &penaltyDialNode{tag: "b", addr: "server"}
	s, g, closer := newReselectTest(t, []*penaltyDialNode{a, b}, map[string]uint16{"a": 50, "b": 10})
	g.balancer = &balancer{poolSize: 2}
	g.selectedOutboundTCP.Store(a)

	s.PerformUpdateCheck()
	if g.selectedOutboundTCP.Load() != adapter.Outbound(a) || closer.closed.Load() {
		t.Fatal("round_robin must not re-select or interrupt on PerformUpdateCheck")
	}
}
