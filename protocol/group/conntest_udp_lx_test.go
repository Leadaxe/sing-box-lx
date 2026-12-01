//go:build with_lx_command

package group

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-box/common/lxtrace"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 139 §3.5, criterion 15 — a UDP pick of a urltest group whose UDP
// node differs from the TCP one (SPEC 168, selected_udp): the `group` stage
// names the node UDP goes through, for a flat member and for a member that is
// itself a group.

type udpLeafNode struct {
	adapter.Outbound
	tag string
}

func (n *udpLeafNode) Type() string           { return C.TypeDirect }
func (n *udpLeafNode) Tag() string            { return n.tag }
func (n *udpLeafNode) Network() []string      { return []string{N.NetworkTCP, N.NetworkUDP} }
func (n *udpLeafNode) Dependencies() []string { return nil }
func (n *udpLeafNode) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, E.New("tcp is not used here")
}

func (n *udpLeafNode) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return net.ListenPacket("udp4", "127.0.0.1:0")
}

// udpSplitGroup is a nested group whose TCP and UDP selections differ.
type udpSplitGroup struct {
	udpLeafNode
	tcp, udp adapter.Outbound
}

func (g *udpSplitGroup) Type() string  { return C.TypeURLTest }
func (g *udpSplitGroup) All() []string { return []string{g.tcp.Tag(), g.udp.Tag()} }
func (g *udpSplitGroup) Selected(network string) adapter.Outbound {
	if network == N.NetworkUDP {
		return g.udp
	}
	return g.tcp
}
func (g *udpSplitGroup) AttachConnection(io.Closer) func() { return func() {} }
func (g *udpSplitGroup) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return g.udp.ListenPacket(ctx, destination)
}

func udpSplitURLTest(members []adapter.Outbound, tcp, udp adapter.Outbound) *URLTest {
	byTag := make(map[string]adapter.Outbound, len(members))
	for _, member := range members {
		byTag[member.Tag()] = member
	}
	g := &URLTestGroup{
		ctx:            context.Background(),
		outbound:       &fakeManager{byTag: byTag},
		logger:         logger.NOP(),
		outbounds:      members,
		interval:       time.Minute,
		history:        urltest.NewHistoryStorage(),
		interruptGroup: interrupt.NewGroup(),
	}
	g.groupTag = "auto"
	g.selectedOutboundTCP.Store(tcp)
	g.selectedOutboundUDP.Store(udp)
	return &URLTest{outbound: g.outbound, logger: log.NewNOPFactory().NewLogger("test"), group: g}
}

func udpGroupStage(t *testing.T, s *URLTest) lxtrace.StageSnapshot {
	t.Helper()
	ctx, trace := probeTrace()
	conn, err := s.ListenPacket(ctx, M.ParseSocksaddrHostPort("stun.example", 3478))
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	for _, stage := range trace.Finish(nil).Stages {
		if stage.Kind == "group" {
			return stage
		}
	}
	t.Fatal("no group stage")
	return lxtrace.StageSnapshot{}
}

func TestTraceGroupUDPPick_Flat_LX(t *testing.T) {
	tcpNode := &udpLeafNode{tag: "tcp-node"}
	udpNode := &udpLeafNode{tag: "udp-node"}
	stage := udpGroupStage(t, udpSplitURLTest([]adapter.Outbound{tcpNode, udpNode}, tcpNode, udpNode))
	if stageAttr(stage, "selected") != "udp-node" {
		t.Fatalf("group stage = %+v, want selected udp-node", stage)
	}
}

func TestTraceGroupUDPPick_NestedGroup_LX(t *testing.T) {
	tcpLeaf := &udpLeafNode{tag: "tcp-leaf"}
	udpLeaf := &udpLeafNode{tag: "udp-leaf"}
	inner := &udpSplitGroup{udpLeafNode: udpLeafNode{tag: "inner"}, tcp: tcpLeaf, udp: udpLeaf}
	stage := udpGroupStage(t, udpSplitURLTest([]adapter.Outbound{inner}, inner, inner))
	if stageAttr(stage, "selected") != "udp-leaf" || stageAttr(stage, "member") != "inner" {
		t.Fatalf("group stage = %+v, want selected udp-leaf through member inner", stage)
	}
}
