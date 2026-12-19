package libbox

import (
	"context"
	"slices"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
)

// RefusedEntry is one or more identical connections or DNS queries ended by a
// reject rule (SPEC 189). Network is tcp, udp, icmp or dns; QueryType is set for
// dns only. RuleIndex is the position in route.rules, for dns in dns.rules.
// Method is reject (an answer of refusal) or drop (silence). Times are unix
// milliseconds.
type RefusedEntry struct {
	ID          int64
	Network     string
	Inbound     string
	InboundType string
	Source      string
	Destination string
	Domain      string
	Protocol    string
	User        string
	QueryType   int32
	RuleIndex   int32
	Rule        string
	Method      string
	Count       int64
	FirstAt     int64
	LastAt      int64
	ProcessInfo *ProcessInfo
}

type RefusedEntryIterator interface {
	Next() *RefusedEntry
	HasNext() bool
}

type RefusedIDIterator interface {
	Next() int64
	HasNext() bool
}

// RefusedUpdate carries new and updated entries and the IDs of those replaced.
// With Snapshot set the client drops what it holds: the first update of a stream,
// also after a reconnect.
type RefusedUpdate struct {
	Snapshot bool
	entries  []*RefusedEntry
	removed  []int64
}

func (u *RefusedUpdate) Entries() RefusedEntryIterator {
	return newIterator(u.entries)
}

func (u *RefusedUpdate) Removed() RefusedIDIterator {
	return newIterator(u.removed)
}

// RefusedHandler is separate from CommandClientHandler, so a client written
// before SPEC 189 still compiles.
type RefusedHandler interface {
	WriteRefused(update *RefusedUpdate)
}

// SetRefusedHandler subscribes the client to CommandRefused; the updates come at
// StatusInterval, at most once a second.
func (o *CommandClientOptions) SetRefusedHandler(handler RefusedHandler) {
	if !slices.Contains(o.commands, CommandRefused) {
		o.AddCommand(CommandRefused)
	}
	o.refusedHandler = handler
}

func (c *CommandClient) handleRefusedStream(client daemon.StartedServiceClient, ctx context.Context) {
	handler := c.options.refusedHandler
	if handler == nil {
		return
	}
	stream, err := client.SubscribeRefused(ctx, &daemon.SubscribeRefusedRequest{Interval: c.options.StatusInterval})
	if err != nil {
		c.handler.Disconnected(E.Cause(err, "subscribe refused").Error())
		return
	}
	for {
		update, err := stream.Recv()
		if err != nil {
			c.handler.Disconnected(E.Cause(err, "refused stream recv").Error())
			return
		}
		handler.WriteRefused(refusedUpdateFromGRPC(update))
	}
}

func refusedUpdateFromGRPC(update *daemon.RefusedUpdate) *RefusedUpdate {
	result := &RefusedUpdate{Snapshot: update.Snapshot, removed: update.Removed}
	for _, entry := range update.Entries {
		converted := &RefusedEntry{
			ID:          entry.Id,
			Network:     entry.Network,
			Inbound:     entry.Inbound,
			InboundType: entry.InboundType,
			Source:      entry.Source,
			Destination: entry.Destination,
			Domain:      entry.Domain,
			Protocol:    entry.Protocol,
			User:        entry.User,
			QueryType:   int32(entry.QueryType),
			RuleIndex:   int32(entry.RuleIndex),
			Rule:        entry.Rule,
			Method:      entry.Method,
			Count:       entry.Count,
			FirstAt:     entry.FirstAt,
			LastAt:      entry.LastAt,
		}
		if entry.ProcessInfo != nil {
			converted.ProcessInfo = &ProcessInfo{
				ProcessID:    int64(entry.ProcessInfo.ProcessId),
				UserID:       entry.ProcessInfo.UserId,
				UserName:     entry.ProcessInfo.UserName,
				ProcessPath:  entry.ProcessInfo.ProcessPath,
				packageNames: entry.ProcessInfo.PackageNames,
			}
		}
		result.entries = append(result.entries, converted)
	}
	return result
}
