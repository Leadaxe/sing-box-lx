package main

import (
	"github.com/sagernet/sing-box/daemon"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 168 §6.1 — the group list carries at most 10 members of a group, so
// `api group show` reads the one group through GetGroup. A daemon built without
// with_lx_command answers Unimplemented and still sends the full list.
func fetchGroupsForShowLx(client daemon.StartedServiceClient, groupTag string) ([]*daemon.Group, error) {
	group, err := client.GetGroup(globalCtx, &daemon.GetGroupRequest{Tag: groupTag})
	switch status.Code(err) {
	case codes.OK:
		return []*daemon.Group{group}, nil
	case codes.NotFound:
		return nil, nil
	case codes.Unimplemented:
		return fetchGroups(client)
	default:
		return nil, err
	}
}
