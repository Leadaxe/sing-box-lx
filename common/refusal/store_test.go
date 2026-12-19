package refusal

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
)

// SPECS/TASKS/189-REFUSED_CONNECTIONS. Test names carry the rule numbers of
// ALGORITHM.md.

func sample() Refusal {
	return Refusal{
		Network:     "tcp",
		Inbound:     "tun-in",
		Source:      M.ParseSocksaddr("172.19.0.2:40000"),
		Destination: M.ParseSocksaddr("192.0.2.1:443"),
		Domain:      "ads.example.com",
		ProcessInfo: &adapter.ConnectionOwner{PackageNames: []string{"com.example"}, UserId: 10100},
		RuleIndex:   3,
		Method:      MethodReject,
	}
}

func TestE2_IdenticalMerged(t *testing.T) {
	store := NewStore(context.Background())
	for i := range 36 {
		refusal := sample()
		refusal.Source.Port = uint16(40000 + i)
		refusal.Destination = M.ParseSocksaddr(fmt.Sprintf("192.0.2.%d:443", i+1))
		if i == 35 {
			refusal.Method = MethodDrop
		}
		store.Record(refusal)
	}
	entries, _ := store.Changes(new(Cursor))
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.Count != 36 || entry.Method != MethodDrop || entry.Destination.String() != "192.0.2.36:443" || entry.LastAt.Before(entry.FirstAt) {
		t.Fatalf("entry = %+v", entry)
	}
}

func TestKey_DifferentKept(t *testing.T) {
	changes := map[string]func(*Refusal){
		"rule":        func(r *Refusal) { r.RuleIndex = 4 },
		"network":     func(r *Refusal) { r.Network = "udp" },
		"inbound":     func(r *Refusal) { r.Inbound = "wg" },
		"application": func(r *Refusal) { r.ProcessInfo = &adapter.ConnectionOwner{PackageNames: []string{"org.other"}} },
		"path":        func(r *Refusal) { r.ProcessInfo = &adapter.ConnectionOwner{ProcessPaths: []string{"/bin/curl"}} },
		"user id":     func(r *Refusal) { r.ProcessInfo = &adapter.ConnectionOwner{UserId: 0} },
		"no owner":    func(r *Refusal) { r.ProcessInfo = nil },
		"domain":      func(r *Refusal) { r.Domain = "other.example.com" },
		"address":     func(r *Refusal) { r.Domain = "" },
		"port":        func(r *Refusal) { r.Destination.Port = 80 },
		"query type":  func(r *Refusal) { r.QueryType = 28 },
		"source":      func(r *Refusal) { r.Source = M.ParseSocksaddr("10.0.0.5:40000") },
	}
	store := NewStore(context.Background())
	store.Record(sample())
	for _, change := range changes {
		refusal := sample()
		change(&refusal)
		store.Record(refusal)
	}
	if entries, _ := store.Changes(new(Cursor)); len(entries) != len(changes)+1 {
		t.Fatalf("entries = %d, want %d", len(entries), len(changes)+1)
	}
}

func TestKey_LocalSourceAndCaseMerged(t *testing.T) {
	store := NewStore(context.Background())
	for _, source := range []string{"127.0.0.1:40000", "[::1]:40001"} {
		for _, domain := range []string{"ads.example.com", "AdS.eXample.com"} {
			refusal := sample()
			refusal.Source = M.ParseSocksaddr(source)
			refusal.Domain = domain
			store.Record(refusal)
		}
	}
	if entries, _ := store.Changes(new(Cursor)); len(entries) != 1 || entries[0].Count != 4 {
		t.Fatalf("entries = %+v, want one with the count 4", entries)
	}
}

func recordPort(store *Store, port int) {
	refusal := sample()
	refusal.Destination.Port = uint16(port)
	store.Record(refusal)
}

func TestE3_OldestReplaced(t *testing.T) {
	store := NewStore(context.Background())
	var cursor Cursor
	for port := range Limit {
		recordPort(store, port)
	}
	if entries, removed := store.Changes(&cursor); len(entries) != Limit || len(removed) != 0 {
		t.Fatalf("full store: %d entries, %d removed", len(entries), len(removed))
	}
	recordPort(store, 0) // refreshed, so port 1 is now the oldest
	recordPort(store, Limit)
	entries, removed := store.Changes(&cursor)
	if len(entries) != 2 || entries[0].Destination.Port != 0 || entries[0].Count != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if len(removed) != 1 || removed[0] != 2 {
		t.Fatalf("removed = %v, want the entry of port 1", removed)
	}
	for port := range 10000 {
		recordPort(store, 20000+port)
	}
	if entries, _ = store.Changes(new(Cursor)); len(entries) != Limit || len(store.index) != Limit {
		t.Fatalf("after a flood: %d entries, %d keys", len(entries), len(store.index))
	}
}

func TestS1_SnapshotThenChanges(t *testing.T) {
	store := NewStore(context.Background())
	recordPort(store, 1)
	recordPort(store, 2)
	var cursor Cursor
	if entries, _ := store.Changes(&cursor); len(entries) != 2 {
		t.Fatalf("snapshot = %d entries", len(entries))
	}
	if entries, removed := store.Changes(&cursor); entries != nil || removed != nil {
		t.Fatalf("nothing happened, got %v %v", entries, removed)
	}
	for range 1000 {
		recordPort(store, 1)
	}
	entries, _ := store.Changes(&cursor)
	if len(entries) != 1 || entries[0].Count != 1001 || entries[0].ID != 1 {
		t.Fatalf("S2: a thousand refusals of one key must be one change: %+v", entries)
	}
}

// An entry that came and went between two reads was never sent, so it is not
// reported as removed either.
func TestS1_UnsentNotRemoved(t *testing.T) {
	store := NewStore(context.Background())
	var cursor Cursor
	store.Changes(&cursor)
	for port := range Limit + 10 {
		recordPort(store, port)
	}
	if entries, removed := store.Changes(&cursor); len(entries) != Limit || len(removed) != 0 {
		t.Fatalf("%d entries, removed %v", len(entries), removed)
	}
}

func TestConcurrent(t *testing.T) {
	store := NewStore(context.Background())
	var group sync.WaitGroup
	for worker := range 8 {
		group.Go(func() {
			for i := range 2000 {
				recordPort(store, worker*100+i%700)
			}
		})
	}
	var cursor Cursor
	for range 200 {
		store.Changes(&cursor)
	}
	group.Wait()
	var total int64
	entries, _ := store.Changes(new(Cursor))
	for _, entry := range entries {
		total += entry.Count
	}
	if total > 16000 || len(entries) > Limit {
		t.Fatalf("total %d, entries %d", total, len(entries))
	}
}

func TestNilStore(t *testing.T) {
	var store *Store
	store.Record(sample())
	if entries, removed := store.Changes(new(Cursor)); entries != nil || removed != nil {
		t.Fatal("a nil store must be empty")
	}
}

func BenchmarkRecordKnown(b *testing.B) {
	store := NewStore(context.Background())
	refusal := sample()
	b.ReportAllocs()
	for b.Loop() {
		store.Record(refusal)
	}
}

func BenchmarkRecordNewFull(b *testing.B) {
	store := NewStore(context.Background())
	b.ReportAllocs()
	var i int
	for b.Loop() {
		i++
		recordPort(store, i%50000)
	}
}
