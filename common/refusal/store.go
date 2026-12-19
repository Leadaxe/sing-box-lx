// Package refusal keeps the connections and DNS queries a `reject` rule ended
// (SPEC 189). Such a connection never gets an outbound, so it never reaches
// common/trafficcontrol. Identical refusals are merged into one entry.
package refusal

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"
)

// Limit is the number of entries kept (E3), the same as trafficcontrol keeps of
// closed connections.
const Limit = 1000

// NetworkDNS is the network of a DNS query refused by dns.rules.
const NetworkDNS = "dns"

const (
	MethodReject = "reject"
	MethodDrop   = "drop"
)

// Refusal is one connection or query ended by a rule.
type Refusal struct {
	Network     string // tcp, udp, icmp or NetworkDNS
	Inbound     string
	InboundType string
	Source      M.Socksaddr
	Destination M.Socksaddr // empty for a DNS query
	Domain      string
	Protocol    string
	User        string
	QueryType   uint16 // DNS query only
	ProcessInfo *adapter.ConnectionOwner
	RuleIndex   int
	Rule        string
	Method      string
}

// Entry is one or more identical refusals; the fields outside the key are those
// of the last one.
type Entry struct {
	ID int64
	Refusal
	Count   int64
	FirstAt time.Time
	LastAt  time.Time
}

type key struct {
	ruleIndex   int
	network     string
	inbound     string
	application string
	userID      int32
	host        string
	address     netip.Addr
	port        uint16
	queryType   uint16
	source      netip.Addr
}

// keyOf leaves the source out when it is this device: an application reaches the
// tun from its IPv4 and its IPv6 address. Rules match a name in any case, so the
// key folds it.
func keyOf(refusal *Refusal, localSource bool) key {
	k := key{
		ruleIndex: refusal.RuleIndex,
		network:   refusal.Network,
		inbound:   refusal.Inbound,
		port:      refusal.Destination.Port,
		queryType: refusal.QueryType,
		userID:    -1,
	}
	if !localSource {
		k.source = refusal.Source.Addr
	}
	switch {
	case refusal.Domain != "":
		k.host = strings.ToLower(refusal.Domain)
	case refusal.Destination.Fqdn != "":
		k.host = strings.ToLower(refusal.Destination.Fqdn)
	default:
		k.address = refusal.Destination.Addr
	}
	if owner := refusal.ProcessInfo; owner != nil {
		switch {
		case len(owner.PackageNames) > 0:
			k.application = owner.PackageNames[0]
		case len(owner.ProcessPaths) > 0:
			k.application = owner.ProcessPaths[0]
		default:
			k.userID = owner.UserId
		}
	}
	return k
}

type record struct {
	key     key
	entry   Entry
	version uint64
}

// Store holds the entries in the order of their last refusal, oldest first. A
// nil Store ignores everything.
type Store struct {
	ctx       context.Context
	access    sync.Mutex
	records   list.List[*record]
	index     map[key]*list.Element[*record]
	lastID    int64
	version   uint64
	evictions uint64
}

func NewStore(ctx context.Context) *Store {
	return &Store{ctx: ctx, index: make(map[key]*list.Element[*record])}
}

func (s *Store) Record(refusal Refusal) {
	if s == nil {
		return
	}
	now := time.Now()
	k := keyOf(&refusal, s.isLocal(refusal.Source.Addr))
	s.access.Lock()
	defer s.access.Unlock()
	s.version++
	if element, loaded := s.index[k]; loaded {
		current := element.Value
		current.entry.Refusal = refusal
		current.entry.Count++
		current.entry.LastAt = now
		current.version = s.version
		s.records.MoveToBack(element)
		return
	}
	if s.records.Len() >= Limit {
		oldest := s.records.Front()
		delete(s.index, oldest.Value.key)
		s.records.Remove(oldest)
		s.evictions++
	}
	s.lastID++
	s.index[k] = s.records.PushBack(&record{
		key:     k,
		entry:   Entry{ID: s.lastID, Refusal: refusal, Count: 1, FirstAt: now, LastAt: now},
		version: s.version,
	})
}

func (s *Store) isLocal(source netip.Addr) bool {
	if source.IsLoopback() {
		return true
	}
	platformInterface := service.FromContext[adapter.PlatformInterface](s.ctx)
	if platformInterface != nil && slices.Contains(platformInterface.MyInterfaceAddress(), source) {
		return true
	}
	network := service.FromContext[adapter.NetworkManager](s.ctx)
	if network == nil {
		return false
	}
	for _, netInterface := range network.InterfaceFinder().Interfaces() {
		for _, prefix := range netInterface.Addresses {
			if prefix.Addr() == source {
				return true
			}
		}
	}
	return false
}

// Cursor is what one subscriber has already been given.
type Cursor struct {
	version   uint64
	evictions uint64
	sent      map[int64]struct{}
}

// Changes returns the entries that are new or updated since the cursor, oldest
// first, and the IDs of those replaced, then moves the cursor. The first call
// with a zero Cursor returns every entry.
func (s *Store) Changes(cursor *Cursor) (changed []Entry, removed []int64) {
	if s == nil {
		return nil, nil
	}
	s.access.Lock()
	defer s.access.Unlock()
	if cursor.sent == nil {
		cursor.sent = make(map[int64]struct{})
	}
	if cursor.version == s.version {
		return nil, nil
	}
	var first *list.Element[*record]
	for element := s.records.Back(); element != nil && element.Value.version > cursor.version; element = element.Prev() {
		first = element
	}
	for element := first; element != nil; element = element.Next() {
		changed = append(changed, element.Value.entry)
		cursor.sent[element.Value.entry.ID] = struct{}{}
	}
	if cursor.evictions != s.evictions {
		current := make(map[int64]struct{}, s.records.Len())
		for element := s.records.Front(); element != nil; element = element.Next() {
			current[element.Value.entry.ID] = struct{}{}
		}
		for id := range cursor.sent {
			if _, loaded := current[id]; !loaded {
				removed = append(removed, id)
				delete(cursor.sent, id)
			}
		}
	}
	cursor.version = s.version
	cursor.evictions = s.evictions
	return
}
