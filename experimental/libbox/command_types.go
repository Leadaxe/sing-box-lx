package libbox

import (
	"context"
	"sync"

	"github.com/sagernet/sing-box/daemon"
	M "github.com/sagernet/sing/common/metadata"
)

type streamSession struct {
	ctx       context.Context
	cancel    context.CancelFunc
	closeOnce sync.Once
	closeDone chan struct{}
}

func (s *streamSession) Close() error {
	s.closeOnce.Do(s.cancel)
	<-s.closeDone
	return nil
}

type StatusMessage struct {
	Memory           int64
	MemoryRuntime    int64 // lx: SPEC 148 — Go runtime memory; Memory stays the process RSS
	Goroutines       int32
	ConnectionsIn    int32
	ConnectionsOut   int32
	TrafficAvailable bool
	Uplink           int64
	Downlink         int64
	UplinkTotal      int64
	DownlinkTotal    int64
}

type SystemProxyStatus struct {
	Available bool
	Enabled   bool
}

type OutboundGroup struct {
	Tag        string
	Type       string
	Selectable bool
	Selected   string
	IsExpand   bool
	Items      []OutboundGroupItem
	// lx: SPEC 168 — the node UDP goes through in a urltest group of mode: fastest,
	// set only when it differs from Selected.
	SelectedUDP string
	// lx: SPEC 168 — the tolerance (ms) and the hold of a fastest group, the
	// interval of the runs (s), the state of the runs. Filled by GetGroup only.
	Tolerance       int32
	Hold            bool
	IntervalSeconds int64
	CheckRunning    bool
	CheckForced     bool
	CheckUrgent     bool
	LastCheckTime   int64
	// lx: SPEC 168 §6.1 — the number of members (GetGroups carries at most 10 of
	// them) and the size of the rotation pool of a balancer.
	ItemsTotal int32
	PoolSize   int32
}

type OutboundGroupItem struct {
	Tag          string
	Type         string
	URLTestTime  int64
	URLTestDelay int32
	// lx:begin lx_command
	// SPEC 097: WG/AWG endpoint state and seconds since its last dial; empty /
	// 0 for other outbounds and outside GetOutbounds.
	EndpointState    string
	IdleSinceSeconds int64
	// SPEC 168: the penalties of the member in its fastest group, the halving
	// applied; 0 outside GetGroup.
	Penalties int32
	// lx:end lx_command
}

type ProcessInfo struct {
	ProcessID    int64
	UserID       int32
	UserName     string
	ProcessPath  string
	PackageNames []string
}

type Connection struct {
	ID                 string
	Inbound            string
	InboundType        string
	IPVersion          int32
	Network            string
	Source             string
	Destination        string
	Domain             string
	DisplayDestination string
	Protocol           string
	User               string
	FromOutbound       string
	CreatedAt          int64
	ClosedAt           int64
	Uplink             int64
	Downlink           int64
	UplinkTotal        int64
	DownlinkTotal      int64
	Rule               string
	Outbound           string
	OutboundType       string
	Chain              []string
	// lx: SPEC 017 — the transport detour tail of the final outbound, the part
	// Chain omits by design. Order: final outbound → outward; empty when the
	// outbound has no detour. Full physical path from the node = Chain[0] ⊕ Detour.
	Detour         []string
	HasProcessInfo bool
	ProcessInfo    ProcessInfo
	// lx: SPEC 189 — set if a reject rule ended it
	HasRefused bool
	Refused    ConnectionRefusal
}

func connectionDisplayDestination(destination string, domain string) string {
	destinationAddr := M.ParseSocksaddr(destination)
	if destinationAddr.IsIP() && domain != "" {
		destinationAddr = M.Socksaddr{
			Fqdn: domain,
			Port: destinationAddr.Port,
		}
		return destinationAddr.String()
	}
	return destination
}

func statusMessageFromGRPC(status *daemon.Status) StatusMessage {
	if status == nil {
		return StatusMessage{}
	}
	return StatusMessage{
		Memory:           int64(status.Memory),
		MemoryRuntime:    int64(status.MemoryRuntime), // lx: SPEC 148
		Goroutines:       status.Goroutines,
		ConnectionsIn:    status.ConnectionsIn,
		ConnectionsOut:   status.ConnectionsOut,
		TrafficAvailable: status.TrafficAvailable,
		Uplink:           status.Uplink,
		Downlink:         status.Downlink,
		UplinkTotal:      status.UplinkTotal,
		DownlinkTotal:    status.DownlinkTotal,
	}
}

func outboundGroupsFromGRPC(groups *daemon.Groups) []OutboundGroup {
	if groups == nil || len(groups.Group) == 0 {
		return []OutboundGroup{}
	}
	libboxGroups := make([]OutboundGroup, 0, len(groups.Group))
	for _, g := range groups.Group {
		items := make([]OutboundGroupItem, 0, len(g.Items))
		for _, item := range g.Items {
			items = append(items, OutboundGroupItem{
				Tag:          item.Tag,
				Type:         item.Type,
				URLTestTime:  item.UrlTestTime,
				URLTestDelay: item.UrlTestDelay,
				Penalties:    item.Penalties, // lx: SPEC 168
			})
		}
		libboxGroups = append(libboxGroups, OutboundGroup{
			Tag:        g.Tag,
			Type:       g.Type,
			Selectable: g.Selectable,
			Selected:   g.Selected,
			IsExpand:   g.IsExpand,
			Items:      items,
			// lx: SPEC 168 — the UDP node, the tolerance, the hold, the interval and the state of the runs
			SelectedUDP:     g.SelectedUdp,
			Tolerance:       g.Tolerance,
			Hold:            g.Hold,
			IntervalSeconds: g.IntervalSeconds,
			CheckRunning:    g.CheckRunning,
			CheckForced:     g.CheckForced,
			CheckUrgent:     g.CheckUrgent,
			LastCheckTime:   g.LastCheckTime,
			ItemsTotal:      g.ItemsTotal, // lx: SPEC 168 §6.1
			PoolSize:        g.PoolSize,
		})
	}
	return libboxGroups
}

func outboundGroupItemsFromGRPC(list *daemon.OutboundList) []OutboundGroupItem {
	if list == nil || len(list.Outbounds) == 0 {
		return []OutboundGroupItem{}
	}
	items := make([]OutboundGroupItem, 0, len(list.Outbounds))
	for _, ob := range list.Outbounds {
		items = append(items, OutboundGroupItem{
			Tag:          ob.Tag,
			Type:         ob.Type,
			URLTestTime:  ob.UrlTestTime,
			URLTestDelay: ob.UrlTestDelay,
			// lx:begin lx_command
			EndpointState:    ob.EndpointState,
			IdleSinceSeconds: ob.IdleSinceSeconds,
			// lx:end lx_command
		})
	}
	return items
}

func connectionFromGRPC(conn *daemon.Connection) *Connection {
	libboxConn := &Connection{
		ID:                 conn.Id,
		Inbound:            conn.Inbound,
		InboundType:        conn.InboundType,
		IPVersion:          conn.IpVersion,
		Network:            conn.Network,
		Source:             conn.Source,
		Destination:        conn.Destination,
		Domain:             conn.Domain,
		DisplayDestination: connectionDisplayDestination(conn.Destination, conn.Domain),
		Protocol:           conn.Protocol,
		User:               conn.User,
		FromOutbound:       conn.FromOutbound,
		CreatedAt:          conn.CreatedAt,
		ClosedAt:           conn.ClosedAt,
		Uplink:             conn.Uplink,
		Downlink:           conn.Downlink,
		UplinkTotal:        conn.UplinkTotal,
		DownlinkTotal:      conn.DownlinkTotal,
		Rule:               conn.Rule,
		Outbound:           conn.Outbound,
		OutboundType:       conn.OutboundType,
		Chain:              conn.ChainList,
		Detour:             conn.DetourList, // lx: SPEC 017
	}
	if conn.ProcessInfo != nil {
		libboxConn.HasProcessInfo = true
		libboxConn.ProcessInfo = ProcessInfo{
			ProcessID:    int64(conn.ProcessInfo.ProcessId),
			UserID:       conn.ProcessInfo.UserId,
			UserName:     conn.ProcessInfo.UserName,
			ProcessPath:  conn.ProcessInfo.ProcessPath,
			PackageNames: conn.ProcessInfo.PackageNames,
		}
	}
	libboxConn.HasRefused, libboxConn.Refused = connectionRefusalFromGRPC(conn.Refused) // lx: SPEC 189
	return libboxConn
}
