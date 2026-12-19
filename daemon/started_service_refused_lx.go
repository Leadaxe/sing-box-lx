//go:build with_lx_command

package daemon

import (
	"os"
	"time"

	"github.com/sagernet/sing-box/common/refusal"
	"github.com/sagernet/sing/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const minRefusedInterval = time.Second // SPEC 189 S2

// SubscribeRefused streams the refusals of SPEC 189: every entry first, then the
// changes once per interval. It reads the state of the store on a tick, so a slow
// client costs routing nothing (S3).
func (s *StartedService) SubscribeRefused(request *SubscribeRefusedRequest, server grpc.ServerStreamingServer[RefusedUpdate]) error {
	err := s.waitForStarted(server.Context())
	if err != nil {
		return err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()
	if boxService == nil {
		return os.ErrInvalid
	}
	store := service.PtrFromContext[refusal.Store](boxService.ctx)
	if store == nil {
		return status.Error(codes.Unimplemented, "refusal tracking not available")
	}
	var cursor refusal.Cursor
	err = server.Send(refusedUpdate(store, &cursor, true))
	if err != nil {
		return err
	}
	ticker := time.NewTicker(max(time.Duration(request.GetInterval()), minRefusedInterval))
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-server.Context().Done():
			return server.Context().Err()
		case <-boxService.ctx.Done():
			return nil
		case <-ticker.C:
			update := refusedUpdate(store, &cursor, false)
			if len(update.Entries) == 0 && len(update.Removed) == 0 {
				continue
			}
			err = server.Send(update)
			if err != nil {
				return err
			}
		}
	}
}

func refusedUpdate(store *refusal.Store, cursor *refusal.Cursor, snapshot bool) *RefusedUpdate {
	changed, removed := store.Changes(cursor)
	update := &RefusedUpdate{Snapshot: snapshot, Removed: removed}
	for i := range changed {
		update.Entries = append(update.Entries, refusedEntryToProto(&changed[i]))
	}
	return update
}

func refusedEntryToProto(entry *refusal.Entry) *RefusedEntry {
	proto := &RefusedEntry{
		Id:          entry.ID,
		Network:     entry.Network,
		Inbound:     entry.Inbound,
		InboundType: entry.InboundType,
		Domain:      entry.Domain,
		Protocol:    entry.Protocol,
		User:        entry.User,
		QueryType:   uint32(entry.QueryType),
		RuleIndex:   uint32(entry.RuleIndex),
		Rule:        entry.Rule,
		Method:      entry.Method,
		Count:       entry.Count,
		FirstAt:     entry.FirstAt.UnixMilli(),
		LastAt:      entry.LastAt.UnixMilli(),
	}
	if entry.Source.IsValid() {
		proto.Source = entry.Source.String()
	}
	if entry.Destination.IsValid() {
		proto.Destination = entry.Destination.String()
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
