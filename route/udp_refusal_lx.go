package route

import (
	"context"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"
	C "github.com/sagernet/sing-box/constant"
	R "github.com/sagernet/sing-box/route/rule"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 191 — a QUIC connection refused by a rule stays refused. The client
// repeats the attempt from the same port with a part of its ClientHello; the
// domain cannot be read from that, so the rules on the domain would let the
// repeat through. The rule names in the comments are those of
// SPECS/TASKS/191-QUIC_REFUSAL_MEMORY/ALGORITHM.md.

const (
	udpRefusalLifetimeLx = 30 * time.Second // M3
	udpRefusalLimitLx    = 1024             // M4
)

// udpRefusalKeyLx is the connection as it came to the router (M1).
type udpRefusalKeyLx struct {
	inbound     string
	source      netip.AddrPort
	destination netip.AddrPort
}

func newUDPRefusalKeyLx(metadata *adapter.InboundContext) udpRefusalKeyLx {
	return udpRefusalKeyLx{
		inbound:     metadata.Inbound,
		source:      netip.AddrPortFrom(metadata.Source.Addr.Unmap(), metadata.Source.Port),
		destination: netip.AddrPortFrom(metadata.Destination.Addr.Unmap(), metadata.Destination.Port),
	}
}

func (k udpRefusalKeyLx) valid() bool {
	return k.source.IsValid() && k.destination.IsValid()
}

// udpRefusalLx is what the rules knew about the connection (M2).
type udpRefusalLx struct {
	ruleIndex   int
	destination M.Socksaddr // after a fake address is resolved
	domain      string
	client      string
	processInfo *adapter.ConnectionOwner
}

type udpRefusalEntryLx struct {
	udpRefusalLx
	deadline time.Time
}

// udpRefusalMemoryLx is empty and ready as a zero value.
type udpRefusalMemoryLx struct {
	size    atomic.Int32 // R5
	access  sync.Mutex
	entries map[udpRefusalKeyLx]udpRefusalEntryLx
	cleaned time.Time
}

func (m *udpRefusalMemoryLx) add(key udpRefusalKeyLx, refusal udpRefusalLx, now time.Time) {
	m.access.Lock()
	defer m.access.Unlock()
	if m.entries == nil {
		m.entries = make(map[udpRefusalKeyLx]udpRefusalEntryLx)
		m.cleaned = now
	}
	_, loaded := m.entries[key]
	full := !loaded && len(m.entries) >= udpRefusalLimitLx
	if full || now.Sub(m.cleaned) > udpRefusalLifetimeLx {
		m.clean(now)
		if full && len(m.entries) >= udpRefusalLimitLx {
			m.removeNearest()
		}
	}
	m.entries[key] = udpRefusalEntryLx{refusal, now.Add(udpRefusalLifetimeLx)}
	m.size.Store(int32(len(m.entries)))
}

func (m *udpRefusalMemoryLx) clean(now time.Time) {
	for key, entry := range m.entries {
		if !now.Before(entry.deadline) {
			delete(m.entries, key)
		}
	}
	m.cleaned = now
}

func (m *udpRefusalMemoryLx) removeNearest() {
	var (
		nearest  udpRefusalKeyLx
		deadline time.Time
	)
	for key, entry := range m.entries {
		if deadline.IsZero() || entry.deadline.Before(deadline) {
			nearest, deadline = key, entry.deadline
		}
	}
	delete(m.entries, nearest)
}

// hit finds a live entry and moves its deadline.
func (m *udpRefusalMemoryLx) hit(key udpRefusalKeyLx, now time.Time) (refusal udpRefusalLx, loaded bool) {
	m.access.Lock()
	defer m.access.Unlock()
	entry, loaded := m.entries[key]
	if !loaded {
		if now.Sub(m.cleaned) > udpRefusalLifetimeLx {
			m.clean(now)
			m.size.Store(int32(len(m.entries)))
		}
		return
	}
	if !now.Before(entry.deadline) {
		delete(m.entries, key)
		m.size.Store(int32(len(m.entries)))
		return udpRefusalLx{}, false
	}
	entry.deadline = now.Add(udpRefusalLifetimeLx)
	m.entries[key] = entry
	return entry.udpRefusalLx, true
}

// rememberRefusalLx writes the refusal of a reject rule (W1, W2, W4). The key is
// taken before the rules: they may change the destination.
func (r *Router) rememberRefusalLx(ctx context.Context, key udpRefusalKeyLx, metadata *adapter.InboundContext, ruleIndex int) {
	if metadata.Network != N.NetworkUDP || metadata.Protocol != C.ProtocolQUIC || metadata.PreMatchQueueLx || !key.valid() || lxtrace.From(ctx) != nil {
		return
	}
	if action, isReject := r.rules[ruleIndex].Action().(*R.RuleActionReject); !isReject || action.Method == C.RuleActionRejectMethodReply {
		return
	}
	r.udpRefusalsLx.add(key, udpRefusalLx{ruleIndex, metadata.Destination, metadata.Domain, metadata.Client, metadata.ProcessInfo}, time.Now())
}

// refusedBeforeLx finds the refusal a UDP connection repeats (R1, R2).
func (r *Router) refusedBeforeLx(ctx context.Context, key udpRefusalKeyLx) (udpRefusalLx, bool) {
	if r.udpRefusalsLx.size.Load() == 0 || lxtrace.From(ctx) != nil { // R4, R5
		return udpRefusalLx{}, false
	}
	return r.udpRefusalsLx.hit(key, time.Now())
}

// refuseRepeatLx answers a repeat of a refused connection the way its rule does,
// nil for any other connection (R1, R3).
func (r *Router) refuseRepeatLx(ctx context.Context, key udpRefusalKeyLx, metadata *adapter.InboundContext) error {
	refusal, loaded := r.refusedBeforeLx(ctx, key)
	if !loaded {
		return nil
	}
	metadata.Protocol, metadata.Domain, metadata.Client = C.ProtocolQUIC, refusal.domain, refusal.client
	metadata.Destination, metadata.ProcessInfo = refusal.destination, refusal.processInfo
	rule := r.rules[refusal.ruleIndex]
	r.logger.DebugContext(ctx, "repeat of a refused QUIC connection, match[", refusal.ruleIndex, "] ", rule, " => ", rule.Action())
	r.ruleMatchedLx(ctx, metadata, refusal.ruleIndex)
	return rule.Action().(*R.RuleActionReject).Error(ctx)
}
