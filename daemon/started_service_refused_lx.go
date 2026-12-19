//go:build with_lx_command

package daemon

import (
	"strconv"
	"time"

	"github.com/sagernet/sing-box/common/refusal"
	"github.com/sagernet/sing/service"
)

const minRefusedInterval = time.Second // SPEC 189 S2

// refusedEventsLx feeds the refusals of SPEC 189 into a SubscribeConnections
// stream that asked for them. It reads the state of the store when the stream
// is ready to send, so a slow client costs routing nothing (S3). A nil value is
// a stream that did not ask.
type refusedEventsLx struct {
	store  *refusal.Store
	cursor refusal.Cursor
	lastAt time.Time
}

func newRefusedEventsLx(request *SubscribeConnectionsRequest, boxService *Instance) *refusedEventsLx {
	if !request.GetIncludeRefused() {
		return nil
	}
	store := service.PtrFromContext[refusal.Store](boxService.ctx)
	if store == nil {
		return nil
	}
	return &refusedEventsLx{store: store}
}

func (r *refusedEventsLx) included() bool { return r != nil }

// next returns every entry on the first call and the changes on the later ones,
// at most once a second.
func (r *refusedEventsLx) next() []*ConnectionEvent {
	if r == nil || time.Since(r.lastAt) < minRefusedInterval {
		return nil
	}
	r.lastAt = time.Now()
	changed, removed := r.store.Changes(&r.cursor)
	events := make([]*ConnectionEvent, 0, len(changed)+len(removed))
	for _, id := range removed {
		events = append(events, &ConnectionEvent{Type: ConnectionEventType_CONNECTION_EVENT_REFUSED_REMOVED, Id: refusedID(id)})
	}
	for i := range changed {
		connection := refusedToProto(&changed[i])
		events = append(events, &ConnectionEvent{Type: ConnectionEventType_CONNECTION_EVENT_REFUSED, Id: connection.Id, Connection: connection})
	}
	return events
}

func refusedID(id int64) string {
	return "refused-" + strconv.FormatInt(id, 10)
}

func refusedToProto(entry *refusal.Entry) *Connection {
	firstAt, lastAt := entry.FirstAt.UnixMilli(), entry.LastAt.UnixMilli()
	proto := &Connection{
		Id:          refusedID(entry.ID),
		Network:     entry.Network,
		Inbound:     entry.Inbound,
		InboundType: entry.InboundType,
		Domain:      entry.Domain,
		Protocol:    entry.Protocol,
		User:        entry.User,
		CreatedAt:   firstAt,
		ClosedAt:    lastAt,
		Rule:        entry.Rule,
		Refused: &ConnectionRefusal{
			RuleIndex: uint32(entry.RuleIndex),
			Method:    entry.Method,
			Count:     entry.Count,
			FirstAt:   firstAt,
			LastAt:    lastAt,
			QueryType: uint32(entry.QueryType),
		},
	}
	if entry.Source.IsValid() {
		proto.Source = entry.Source.String()
	}
	if entry.Destination.IsValid() {
		proto.Destination = entry.Destination.String()
		if entry.Destination.IsIPv4() {
			proto.IpVersion = 4
		} else if entry.Destination.IsIPv6() {
			proto.IpVersion = 6
		}
	}
	if owner := entry.ProcessInfo; owner != nil {
		proto.ProcessInfo = &ProcessInfo{
			ProcessId:    owner.ProcessID,
			UserId:       owner.UserId,
			UserName:     owner.UserName,
			ProcessPath:  firstOrEmpty(owner.ProcessPaths),
			PackageNames: owner.PackageNames,
		}
	}
	return proto
}
