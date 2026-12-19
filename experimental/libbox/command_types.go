package libbox

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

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
	s.closeOnce.Do(func() {
		s.cancel()
	})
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
	itemList        []*OutboundGroupItem

	// lx: SPEC 168 §6.1 — the number of members (GetGroups carries at most 10 of
	// them) and the size of the rotation pool of a balancer.
	ItemsTotal int32
	PoolSize   int32
}

func (g *OutboundGroup) GetItems() OutboundGroupItemIterator {
	return newIterator(g.itemList)
}

type OutboundGroupIterator interface {
	Next() *OutboundGroup
	HasNext() bool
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

type OutboundGroupItemIterator interface {
	Next() *OutboundGroupItem
	HasNext() bool
}

const (
	ConnectionStateAll = iota
	ConnectionStateActive
	ConnectionStateClosed
)

const (
	ConnectionEventNew = iota
	ConnectionEventUpdate
	ConnectionEventClosed
)

const (
	closedConnectionMaxAge = int64((5 * time.Minute) / time.Millisecond)
)

type ConnectionEvent struct {
	Type          int32
	ID            string
	Connection    *Connection
	UplinkDelta   int64
	DownlinkDelta int64
	ClosedAt      int64
}

type ConnectionEvents struct {
	Reset           bool
	RefusedIncluded bool // lx: SPEC 189 — with Reset: the core reports refusals
	events          []*ConnectionEvent
}

func (c *ConnectionEvents) Iterator() ConnectionEventIterator {
	return newIterator(c.events)
}

type ConnectionEventIterator interface {
	Next() *ConnectionEvent
	HasNext() bool
}

// Connections is the client-side accumulator for the CommandConnections stream. A single
// *Connections may be driven by one subscriber's goroutine while another goroutine reads it
// (Iterator/SortBy from the UI) — so every method touching the shared state below takes
// access. lx: SPEC 016 — without it, two concurrent CommandConnections subscribers race
// connectionMap (write at ApplyEvents vs range) → Go's "concurrent map iteration and map
// write" fatal error, an unrecoverable process abort. This is the UI/command channel, not
// the data plane, so an uncontended Lock (~20ns) is free; correctness over micro-cost.
type Connections struct {
	access           sync.Mutex
	connectionMap    map[string]*Connection
	input            []Connection
	filtered         []Connection
	filterStateValue int32 // lx: SPEC 016 — renamed from filterState to free that name for the private method
	filterApplied    bool
}

func NewConnections() *Connections {
	return &Connections{
		connectionMap: make(map[string]*Connection),
	}
}

func (c *Connections) ApplyEvents(events *ConnectionEvents) {
	if events == nil {
		return
	}
	c.access.Lock()
	defer c.access.Unlock()
	if events.Reset {
		c.connectionMap = make(map[string]*Connection)
	}

	for _, event := range events.events {
		switch event.Type {
		case ConnectionEventNew:
			if event.Connection != nil {
				conn := *event.Connection
				c.connectionMap[event.ID] = &conn
			}
		case ConnectionEventUpdate:
			if conn, ok := c.connectionMap[event.ID]; ok {
				conn.Uplink = event.UplinkDelta
				conn.Downlink = event.DownlinkDelta
				conn.UplinkTotal += event.UplinkDelta
				conn.DownlinkTotal += event.DownlinkDelta
			}
		case ConnectionEventClosed:
			if event.Connection != nil {
				conn := *event.Connection
				conn.ClosedAt = event.ClosedAt
				conn.Uplink = 0
				conn.Downlink = 0
				c.connectionMap[event.ID] = &conn
				continue
			}
			if conn, ok := c.connectionMap[event.ID]; ok {
				conn.ClosedAt = event.ClosedAt
				conn.Uplink = 0
				conn.Downlink = 0
			}
		// lx:begin SPEC 189
		case ConnectionEventRefused:
			if event.Connection != nil {
				conn := *event.Connection
				c.connectionMap[event.ID] = &conn
			}
		case ConnectionEventRefusedRemoved:
			delete(c.connectionMap, event.ID)
			// lx:end SPEC 189
		}
	}

	c.evictClosedConnections(time.Now().UnixMilli())
	c.input = c.input[:0]
	for _, conn := range c.connectionMap {
		c.input = append(c.input, *conn)
	}
	if c.filterApplied {
		c.filterState(c.filterStateValue) // lx: SPEC 016 — private, lock already held by ApplyEvents
	} else {
		c.filtered = c.filtered[:0]
		c.filtered = append(c.filtered, c.input...)
	}
}

func (c *Connections) evictClosedConnections(nowMilliseconds int64) {
	for id, conn := range c.connectionMap {
		if conn.ClosedAt == 0 || conn.Refused != nil { // lx: SPEC 189 — the core removes refusals itself
			continue
		}
		if nowMilliseconds-conn.ClosedAt > closedConnectionMaxAge {
			delete(c.connectionMap, id)
		}
	}
}

// FilterState is the exported entry (gomobile binding) — it takes the lock. ApplyEvents
// calls the private filterState directly because it already holds the lock; sync.Mutex is
// not reentrant, so calling the exported method from there would deadlock. lx: SPEC 016.
func (c *Connections) FilterState(state int32) {
	c.access.Lock()
	defer c.access.Unlock()
	c.filterState(state)
}

func (c *Connections) filterState(state int32) {
	c.filterApplied = true
	c.filterStateValue = state
	c.filtered = c.filtered[:0]
	switch state {
	case ConnectionStateAll:
		c.filtered = append(c.filtered, c.input...)
	case ConnectionStateActive:
		for _, connection := range c.input {
			if connection.ClosedAt == 0 {
				c.filtered = append(c.filtered, connection)
			}
		}
	case ConnectionStateClosed:
		for _, connection := range c.input {
			if connection.ClosedAt != 0 && connection.Refused == nil { // lx: SPEC 189
				c.filtered = append(c.filtered, connection)
			}
		}
	// lx:begin SPEC 189
	case ConnectionStateRefused:
		for _, connection := range c.input {
			if connection.Refused != nil {
				c.filtered = append(c.filtered, connection)
			}
		}
		// lx:end SPEC 189
	}
}

func (c *Connections) SortByDate() {
	c.access.Lock()
	defer c.access.Unlock()
	slices.SortStableFunc(c.filtered, func(x, y Connection) int {
		if x.CreatedAt < y.CreatedAt {
			return 1
		} else if x.CreatedAt > y.CreatedAt {
			return -1
		} else {
			return strings.Compare(y.ID, x.ID)
		}
	})
}

func (c *Connections) SortByTraffic() {
	c.access.Lock()
	defer c.access.Unlock()
	slices.SortStableFunc(c.filtered, func(x, y Connection) int {
		xTraffic := x.Uplink + x.Downlink
		yTraffic := y.Uplink + y.Downlink
		if xTraffic < yTraffic {
			return 1
		} else if xTraffic > yTraffic {
			return -1
		} else {
			return strings.Compare(y.ID, x.ID)
		}
	})
}

func (c *Connections) SortByTrafficTotal() {
	c.access.Lock()
	defer c.access.Unlock()
	slices.SortStableFunc(c.filtered, func(x, y Connection) int {
		xTraffic := x.UplinkTotal + x.DownlinkTotal
		yTraffic := y.UplinkTotal + y.DownlinkTotal
		if xTraffic < yTraffic {
			return 1
		} else if xTraffic > yTraffic {
			return -1
		} else {
			return strings.Compare(y.ID, x.ID)
		}
	})
}

// Iterator hands a snapshot to the gomobile caller. The caller walks the iterator OUTSIDE
// this Go call (the binding crosses the language boundary per Next()), by which time the
// lock is released — so it must iterate a COPY, not the live c.filtered that a concurrent
// ApplyEvents/SortBy may be rewriting. lx: SPEC 016.
func (c *Connections) Iterator() ConnectionIterator {
	c.access.Lock()
	defer c.access.Unlock()
	return newPtrIterator(append([]Connection(nil), c.filtered...))
}

type ProcessInfo struct {
	ProcessID    int64
	UserID       int32
	UserName     string
	ProcessPath  string
	packageNames []string
}

func (p *ProcessInfo) PackageNames() StringIterator {
	return newIterator(p.packageNames)
}

type Connection struct {
	ID            string
	Inbound       string
	InboundType   string
	IPVersion     int32
	Network       string
	Source        string
	Destination   string
	Domain        string
	Protocol      string
	User          string
	FromOutbound  string
	CreatedAt     int64
	ClosedAt      int64
	Uplink        int64
	Downlink      int64
	UplinkTotal   int64
	DownlinkTotal int64
	Rule          string
	Outbound      string
	OutboundType  string
	chainList     []string
	detourList    []string // lx: SPEC 017 — transport detour tail of the final outbound
	ProcessInfo   *ProcessInfo
	Refused       *ConnectionRefusal // lx: SPEC 189 — set if a reject rule ended it
}

func (c *Connection) Chain() StringIterator {
	return newIterator(c.chainList)
}

// Detour returns the transport detour tail of the final outbound (SPEC 017) — the part
// Chain omits by design. Order: final outbound → outward; empty when the outbound has no
// detour. Full physical path from the node = Chain().first ⊕ Detour().
func (c *Connection) Detour() StringIterator {
	return newIterator(c.detourList)
}

func (c *Connection) DisplayDestination() string {
	destination := M.ParseSocksaddr(c.Destination)
	if destination.IsIP() && c.Domain != "" {
		destination = M.Socksaddr{
			Fqdn: c.Domain,
			Port: destination.Port,
		}
		return destination.String()
	}
	return c.Destination
}

type ConnectionIterator interface {
	Next() *Connection
	HasNext() bool
}

func statusMessageFromGRPC(status *daemon.Status) *StatusMessage {
	if status == nil {
		return nil
	}
	return &StatusMessage{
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

func outboundGroupIteratorFromGRPC(groups *daemon.Groups) OutboundGroupIterator {
	if groups == nil || len(groups.Group) == 0 {
		return newIterator([]*OutboundGroup{})
	}
	var libboxGroups []*OutboundGroup
	for _, g := range groups.Group {
		libboxGroup := &OutboundGroup{
			Tag:         g.Tag,
			Type:        g.Type,
			Selectable:  g.Selectable,
			Selected:    g.Selected,
			IsExpand:    g.IsExpand,
			SelectedUDP: g.SelectedUdp, // lx: SPEC 168
			// lx: SPEC 168 — the tolerance, the hold, the interval and the state of the runs
			Tolerance:       g.Tolerance,
			Hold:            g.Hold,
			IntervalSeconds: g.IntervalSeconds,
			CheckRunning:    g.CheckRunning,
			CheckForced:     g.CheckForced,
			CheckUrgent:     g.CheckUrgent,
			LastCheckTime:   g.LastCheckTime,
			ItemsTotal:      g.ItemsTotal, // lx: SPEC 168 §6.1
			PoolSize:        g.PoolSize,
		}
		for _, item := range g.Items {
			libboxGroup.itemList = append(libboxGroup.itemList, &OutboundGroupItem{
				Tag:          item.Tag,
				Type:         item.Type,
				URLTestTime:  item.UrlTestTime,
				URLTestDelay: item.UrlTestDelay,
				Penalties:    item.Penalties, // lx: SPEC 168
			})
		}
		libboxGroups = append(libboxGroups, libboxGroup)
	}
	return newIterator(libboxGroups)
}

func outboundGroupItemListFromGRPC(list *daemon.OutboundList) OutboundGroupItemIterator {
	if list == nil || len(list.Outbounds) == 0 {
		return newIterator([]*OutboundGroupItem{})
	}
	var items []*OutboundGroupItem
	for _, ob := range list.Outbounds {
		items = append(items, &OutboundGroupItem{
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
	return newIterator(items)
}

func connectionFromGRPC(conn *daemon.Connection) Connection {
	var processInfo *ProcessInfo
	if conn.ProcessInfo != nil {
		processInfo = &ProcessInfo{
			ProcessID:    int64(conn.ProcessInfo.ProcessId),
			UserID:       conn.ProcessInfo.UserId,
			UserName:     conn.ProcessInfo.UserName,
			ProcessPath:  conn.ProcessInfo.ProcessPath,
			packageNames: conn.ProcessInfo.PackageNames,
		}
	}
	return Connection{
		ID:            conn.Id,
		Inbound:       conn.Inbound,
		InboundType:   conn.InboundType,
		IPVersion:     conn.IpVersion,
		Network:       conn.Network,
		Source:        conn.Source,
		Destination:   conn.Destination,
		Domain:        conn.Domain,
		Protocol:      conn.Protocol,
		User:          conn.User,
		FromOutbound:  conn.FromOutbound,
		CreatedAt:     conn.CreatedAt,
		ClosedAt:      conn.ClosedAt,
		Uplink:        conn.Uplink,
		Downlink:      conn.Downlink,
		UplinkTotal:   conn.UplinkTotal,
		DownlinkTotal: conn.DownlinkTotal,
		Rule:          conn.Rule,
		Outbound:      conn.Outbound,
		OutboundType:  conn.OutboundType,
		chainList:     conn.ChainList,
		detourList:    conn.DetourList, // lx: SPEC 017
		ProcessInfo:   processInfo,
		Refused:       connectionRefusalFromGRPC(conn.Refused), // lx: SPEC 189
	}
}

func connectionEventFromGRPC(event *daemon.ConnectionEvent) *ConnectionEvent {
	if event == nil {
		return nil
	}
	libboxEvent := &ConnectionEvent{
		Type:          int32(event.Type),
		ID:            event.Id,
		UplinkDelta:   event.UplinkDelta,
		DownlinkDelta: event.DownlinkDelta,
		ClosedAt:      event.ClosedAt,
	}
	if event.Connection != nil {
		conn := connectionFromGRPC(event.Connection)
		libboxEvent.Connection = &conn
	}
	return libboxEvent
}

func connectionEventsFromGRPC(events *daemon.ConnectionEvents) *ConnectionEvents {
	if events == nil {
		return nil
	}
	libboxEvents := &ConnectionEvents{
		RefusedIncluded: events.RefusedIncluded, // lx: SPEC 189
		Reset:           events.Reset_,
	}
	for _, event := range events.Events {
		if libboxEvent := connectionEventFromGRPC(event); libboxEvent != nil {
			libboxEvents.events = append(libboxEvents.events, libboxEvent)
		}
	}
	return libboxEvents
}

func systemProxyStatusFromGRPC(status *daemon.SystemProxyStatus) *SystemProxyStatus {
	if status == nil {
		return nil
	}
	return &SystemProxyStatus{
		Available: status.Available,
		Enabled:   status.Enabled,
	}
}
