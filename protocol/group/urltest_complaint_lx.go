package group

// lx:begin SPEC 168 complaints
//
// An error of a connection through a member proves nothing about the member by
// itself (ALGORITHM of SPEC 168, A2, A3): it is a complaint. A complaint starts a
// run of the group out of schedule, in which the member is probed over TCP, and
// only that probe changes the history and the selection.
//
// Limits (U3, F9): by complaints of one kind a member is probed at most once per
// gap. A complaint that comes while a run of the group is in flight starts nothing
// and spends nothing (C4): the gap counts from a probe that started.

import (
	"context"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"
	N "github.com/sagernet/sing/common/network"
)

const (
	// complaintGapTCP is G_tcp: the least time between two probes of a member by
	// complaints about its TCP opens (F9).
	complaintGapTCP = 15 * time.Second
	// complaintGapUDP is G_udp: the same for UDP opens (U3).
	complaintGapUDP = 60 * time.Second
)

// complaintLimits keeps, per member and kind of complaint, the rrClock reading of
// the last probe started by a complaint.
type complaintLimits struct {
	access sync.Mutex
	last   map[string]int64
}

// claim reports whether a complaint of network about tag may start a probe now,
// and records it.
func (l *complaintLimits) claim(tag string, network string, now time.Time) bool {
	gap := complaintGapTCP
	if network == N.NetworkUDP {
		gap = complaintGapUDP
	}
	key := network + "\x00" + tag
	l.access.Lock()
	defer l.access.Unlock()
	if last, ok := l.last[key]; ok && now.Sub(rrTime(last)) < gap {
		return false
	}
	if l.last == nil {
		l.last = make(map[string]int64)
	}
	l.last[key] = rrClock(now)
	return true
}

// complainer is the part of a mode that answers a complaint: the run out of
// schedule in which the members are probed whatever the age of their history
// (C4).
type complainer interface {
	complaintRun(ctx context.Context, members ...adapter.Outbound)
}

// complain takes a complaint about member from a connection of network. A
// connection test (SPEC 139) complains about nothing.
func (g *URLTestGroup) complain(ctx context.Context, member adapter.Outbound, network string) {
	g.complainAll(ctx, network, member)
}

// complainAll takes the complaints of one connection about members: each member
// has its own gap, and the members whose gap passed are probed in one run (S5:
// both members of a second attempt that failed too).
func (g *URLTestGroup) complainAll(ctx context.Context, network string, members ...adapter.Outbound) {
	if lxtrace.IsProbe(ctx) {
		return
	}
	mode, ok := g.pol().(complainer)
	if !ok {
		return
	}
	var claimed []adapter.Outbound
	go g.runGated(func() bool {
		now := time.Now()
		for _, member := range members {
			if member != nil && g.complaints.claim(member.Tag(), network, now) {
				claimed = append(claimed, member)
			}
		}
		return len(claimed) > 0
	}, func() {
		mode.complaintRun(g.ctx, claimed...)
	})
}

// lx:end SPEC 168
