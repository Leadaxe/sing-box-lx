//go:build with_lx_command

package daemon

import (
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/urltest"
	"github.com/sagernet/sing-box/protocol/group"
	N "github.com/sagernet/sing/common/network"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// lx: SPEC 168 §6.1 — GetGroups and SubscribeGroups carry the lean list, GetGroup
// one group with the full status.

// statusGroup is a urltest group of the test: a balancer with a pool, a node for
// UDP apart, the run state, the settings and the penalties of its members.
type statusGroup struct {
	listedOutbound
	members     []adapter.Outbound
	selected    string
	selectedUDP string
	pool        []group.PoolSlot
	lastEnd     time.Time
}

func (g *statusGroup) Type() string { return "urltest" }

func (g *statusGroup) All() []string {
	tags := make([]string, 0, len(g.members))
	for _, member := range g.members {
		tags = append(tags, member.Tag())
	}
	return tags
}

func (g *statusGroup) Selected(network string) adapter.Outbound {
	tag := g.selected
	if network == N.NetworkUDP && g.selectedUDP != "" {
		tag = g.selectedUDP
	}
	for _, member := range g.members {
		if member.Tag() == tag {
			return member
		}
	}
	return nil
}

func (g *statusGroup) AttachConnection(io.Closer) func() { return func() {} }
func (g *statusGroup) Mode() string                      { return "balancer" }
func (g *statusGroup) SelectedUDPLx() string             { return g.selectedUDP }
func (g *statusGroup) Pool() []group.PoolSlot            { return g.pool }
func (g *statusGroup) ToleranceLx() (uint16, bool)       { return 50, true }
func (g *statusGroup) IntervalLx() time.Duration         { return 3 * time.Minute }

func (g *statusGroup) RunStateLx() (bool, bool, bool, time.Time) {
	return true, true, true, g.lastEnd
}

func (g *statusGroup) PenaltiesLx() map[string]int32 {
	penalties := make(map[string]int32)
	for _, member := range g.members {
		penalties[member.Tag()] = 2
	}
	return penalties
}

func newGroupListService(t *testing.T) (*StartedService, *statusGroup) {
	t.Helper()
	storage := urltest.NewHistoryStorage()
	outbounds := []adapter.Outbound{}
	var members []adapter.Outbound
	for i := range 15 {
		member := &listedOutbound{tag: fmt.Sprintf("n%02d", i)}
		members = append(members, member)
		outbounds = append(outbounds, member)
		storage.StoreURLTestHistory(member.tag, &adapter.URLTestHistory{Time: time.Unix(1000, 0), Delay: uint16(100 + i)})
	}
	big := &statusGroup{
		listedOutbound: listedOutbound{tag: "big"},
		members:        members,
		selected:       "n12",
		selectedUDP:    "n14",
		pool:           []group.PoolSlot{{Slot: 0, Tag: "n12"}, {Slot: 1, Tag: "n03"}, {Slot: 2, Tag: "n07"}},
		lastEnd:        time.Unix(2000, 0),
	}
	small := &statusGroup{
		listedOutbound: listedOutbound{tag: "small"},
		members:        members[:3],
		selected:       "n01",
		selectedUDP:    "n01",
	}
	outbounds = append(outbounds, big, small)
	service := &StartedService{
		serviceStatus: &ServiceStatus{Status: ServiceStatus_STARTED},
		instance: &Instance{
			ctx:                   context.Background(),
			urlTestHistoryStorage: storage,
			outboundManager:       &listingOutboundManager{outbounds: outbounds},
		},
	}
	return service, big
}

func groupByTag(t *testing.T, groups *Groups, tag string) *Group {
	t.Helper()
	for _, g := range groups.Group {
		if g.Tag == tag {
			return g
		}
	}
	t.Fatalf("no group %s in %v", tag, groups)
	return nil
}

func itemTags(items []*GroupItem) []string {
	tags := make([]string, 0, len(items))
	for _, item := range items {
		tags = append(tags, item.Tag)
	}
	return tags
}

func TestGetGroups_leanList_LX(t *testing.T) {
	service, _ := newGroupListService(t)
	groups, err := service.GetGroups(context.Background(), &emptypb.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	big := groupByTag(t, groups, "big")
	want := "[n12 n14 n00 n01 n02 n03 n04 n05 n06 n07]"
	if got := fmt.Sprint(itemTags(big.Items)); got != want {
		t.Fatalf("items: %s, want %s (selected, selected_udp, the rest in config order, 10)", got, want)
	}
	if big.ItemsTotal != 15 || big.PoolSize != 3 {
		t.Fatalf("items_total %d, pool_size %d", big.ItemsTotal, big.PoolSize)
	}
	if big.Mode != "balancer" || big.Selected != "n12" || big.SelectedUdp != "n14" {
		t.Fatalf("list fields: %+v", big)
	}
	if big.Tolerance != 0 || big.Hold || big.IntervalSeconds != 0 || big.CheckRunning ||
		big.CheckForced || big.CheckUrgent || big.LastCheckTime != 0 {
		t.Fatalf("the list carries no settings or run state: %+v", big)
	}
	for _, item := range big.Items {
		if item.Penalties != 0 {
			t.Fatalf("the list carries no penalties: %+v", item)
		}
		if item.UrlTestDelay == 0 || item.UrlTestTime != 1000 {
			t.Fatalf("the item keeps its last measurement: %+v", item)
		}
	}

	small := groupByTag(t, groups, "small")
	if got := fmt.Sprint(itemTags(small.Items)); got != "[n01 n00 n02]" || small.ItemsTotal != 3 {
		t.Fatalf("small group: %s, items_total %d", got, small.ItemsTotal)
	}
}

func TestLeanGroupItems_LX(t *testing.T) {
	var items []*GroupItem
	for i := range 12 {
		items = append(items, &GroupItem{Tag: fmt.Sprintf("n%02d", i)})
	}
	for _, testCase := range []struct {
		selected, selectedUDP, want string
	}{
		{"", "", "[n00 n01 n02 n03 n04 n05 n06 n07 n08 n09]"},
		{"n11", "", "[n11 n00 n01 n02 n03 n04 n05 n06 n07 n08]"},
		{"n11", "n11", "[n11 n00 n01 n02 n03 n04 n05 n06 n07 n08]"},
		{"n02", "n10", "[n02 n10 n00 n01 n03 n04 n05 n06 n07 n08]"},
		{"gone", "n11", "[n11 n00 n01 n02 n03 n04 n05 n06 n07 n08]"},
	} {
		if got := fmt.Sprint(itemTags(leanGroupItemsLx(items, testCase.selected, testCase.selectedUDP))); got != testCase.want {
			t.Fatalf("selected %q, selected_udp %q: %s, want %s", testCase.selected, testCase.selectedUDP, got, testCase.want)
		}
	}
}

func TestGetGroup_fullStatus_LX(t *testing.T) {
	service, _ := newGroupListService(t)
	g, err := service.GetGroup(context.Background(), &GetGroupRequest{Tag: "big"})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Items) != 15 || g.ItemsTotal != 15 || g.PoolSize != 3 {
		t.Fatalf("items %d, items_total %d, pool_size %d", len(g.Items), g.ItemsTotal, g.PoolSize)
	}
	for i, item := range g.Items {
		if item.Tag != fmt.Sprintf("n%02d", i) || item.Penalties != 2 {
			t.Fatalf("item %d in config order with its penalties: %+v", i, item)
		}
	}
	if g.Tolerance != 50 || !g.Hold || g.IntervalSeconds != 180 || !g.CheckRunning ||
		!g.CheckForced || !g.CheckUrgent || g.LastCheckTime != 2000 {
		t.Fatalf("settings and run state: %+v", g)
	}
	if g.Mode != "balancer" || g.Selected != "n12" || g.SelectedUdp != "n14" {
		t.Fatalf("list fields: %+v", g)
	}

	for _, testCase := range []struct {
		tag  string
		code codes.Code
	}{
		{"", codes.InvalidArgument},
		{"missing", codes.NotFound},
		{"n01", codes.NotFound}, // a node, not a group
	} {
		_, err = service.GetGroup(context.Background(), &GetGroupRequest{Tag: testCase.tag})
		if status.Code(err) != testCase.code {
			t.Fatalf("tag %q: %v, want %s", testCase.tag, err, testCase.code)
		}
	}

	service.serviceStatus = &ServiceStatus{Status: ServiceStatus_IDLE}
	if _, err = service.GetGroup(context.Background(), &GetGroupRequest{Tag: "big"}); status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("not started: %v", err)
	}
}
