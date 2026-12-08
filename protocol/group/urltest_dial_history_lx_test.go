// lx:begin SPEC 140, SPEC 168 a failed dial of fastest through a nested member

package group

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// fastest whose member is a selector over a leaf: a failed dial through it erases
// nothing (I8) — the second attempt goes through the other member and the penalty
// is counted under the leaf (L14).
func TestDialHistory_I8_nestedMemberKeepsLeaf(t *testing.T) {
	leaf := &penaltyDialNode{tag: "leaf", err: E.New("dial failed")}
	other := &penaltyDialNode{tag: "other", addr: "server"}
	sel := &penaltyGroupNode{penaltyDialNode: penaltyDialNode{tag: "sel", err: E.New("dial failed")}, selected: leaf}
	g := newPenaltyTestGroup(t, []*penaltyDialNode{other}, map[string]uint16{"other": 50})
	g.outbounds = []adapter.Outbound{sel, other}
	g.outbound.(*fakeManager).byTag["sel"] = sel
	g.outbound.(*fakeManager).byTag["leaf"] = leaf
	g.history.StoreURLTestHistory("leaf", &adapter.URLTestHistory{Time: time.Now(), Delay: 10})
	g.selectedOutboundTCP.Store(sel)
	g.checking.Store(true) // no complaint run
	s := &URLTest{outbound: g.outbound, logger: log.NewNOPFactory().NewLogger("test"), group: g}
	conn, err := s.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddrHostPort("example.org", 443))
	if err != nil {
		t.Fatal("the second attempt through other: ", err)
	}
	conn.Close()
	if g.history.LoadURLTestHistory("leaf") == nil {
		t.Fatal("the history of the leaf survives the failed dial (I8)")
	}
	if g.penaltyOf("leaf") != 1 {
		t.Fatal("the penalty is counted under the leaf of the member (L14)")
	}
}

// lx:end SPEC 140, SPEC 168
