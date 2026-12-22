//go:build with_lx_idle_suspend

// lx:begin idle-suspend
package route

import (
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

// countingManager is a minimal adapter.OutboundManager that records how many
// times the walk reads it (via Default), so a test can tell a recompute from a
// cache hit. Only the three methods the walk uses are implemented; the rest come
// from the embedded nil interface and must never be called.
type countingManager struct {
	adapter.OutboundManager
	defaultCalls int
}

func (m *countingManager) Default() adapter.Outbound {
	m.defaultCalls++
	return &stubOutbound{tag: "final"}
}

func (m *countingManager) Outbound(tag string) (adapter.Outbound, bool) {
	return &stubOutbound{tag: tag}, true
}
func (m *countingManager) Outbounds() []adapter.Outbound { return nil }

func TestReachCache_recomputesOnlyWhenDirty(t *testing.T) {
	mgr := &countingManager{}
	r := &Router{outbound: mgr}
	r.reachDirty.Store(true) // initial state, as NewRouter sets it

	// First call: dirty → recompute (1 walk).
	r.reachableOutbounds()
	if mgr.defaultCalls != 1 {
		t.Fatalf("first call should walk once, got %d walks", mgr.defaultCalls)
	}

	// Subsequent calls without an event: served from cache, no further walk.
	r.reachableOutbounds()
	r.reachableOutbounds()
	if mgr.defaultCalls != 1 {
		t.Fatalf("cached calls must not walk again, got %d walks", mgr.defaultCalls)
	}

	// After an event invalidates: next call recomputes once more.
	r.InvalidateReachability()
	r.reachableOutbounds()
	if mgr.defaultCalls != 2 {
		t.Fatalf("after invalidation, expected a second walk, got %d", mgr.defaultCalls)
	}
	// And then caches again.
	r.reachableOutbounds()
	if mgr.defaultCalls != 2 {
		t.Fatalf("should be cached again after recompute, got %d", mgr.defaultCalls)
	}
}

func TestReachCache_resultIsCorrect(t *testing.T) {
	mgr := &countingManager{}
	r := &Router{outbound: mgr}
	r.reachDirty.Store(true)
	got := r.reachableOutbounds()
	if !got["final"] {
		t.Fatalf("final outbound must be reachable, got %v", keys(got))
	}
}

func TestReachCache_invalidateIsLockFree(t *testing.T) {
	// InvalidateReachability must be safe to call concurrently (it is a lone atomic
	// store). This is a smoke test that it does not deadlock / panic under churn.
	r := &Router{outbound: &countingManager{}}
	r.reachDirty.Store(true)
	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			r.InvalidateReachability()
		}
		close(done)
	}()
	for i := 0; i < 1000; i++ {
		r.reachableOutbounds()
	}
	<-done
}

// racingManager hands the first walk the tree as it was and holds that walk
// until the test releases it, so an event and a second walk fit in between.
type racingManager struct {
	countingManager
	access  sync.Mutex
	final   string
	walks   int
	started chan struct{}
	release chan struct{}
}

func (m *racingManager) Default() adapter.Outbound {
	m.access.Lock()
	m.walks++
	first := m.walks == 1
	tag := m.final
	m.access.Unlock()
	if first {
		close(m.started)
		<-m.release
	}
	return &stubOutbound{tag: tag}
}

func (m *racingManager) setFinal(tag string) {
	m.access.Lock()
	m.final = tag
	m.access.Unlock()
}

// A walk that began before an event must not overwrite the result of a walk
// that began after it: the flag is already clean, so the stale set would stay
// until the next event.
func TestReachCache_staleWalkDoesNotOutliveEvent(t *testing.T) {
	for _, secondReader := range []bool{true, false} {
		mgr := &racingManager{final: "old", started: make(chan struct{}), release: make(chan struct{})}
		r := &Router{outbound: mgr}
		r.reachDirty.Store(true)
		done := make(chan struct{})
		go func() {
			r.reachableOutbounds()
			close(done)
		}()
		<-mgr.started
		mgr.setFinal("new")
		r.InvalidateReachability()
		if secondReader {
			if got := r.reachableOutbounds(); !got["new"] || got["old"] {
				t.Fatalf("a walk after the event must see the new tree, got %v", keys(got))
			}
		}
		close(mgr.release)
		<-done
		if got := r.reachableOutbounds(); !got["new"] || got["old"] {
			t.Fatalf("second reader %v: the stale walk outlived the event, got %v", secondReader, keys(got))
		}
		mgr.access.Lock()
		walks := mgr.walks
		mgr.access.Unlock()
		r.reachableOutbounds()
		if mgr.walks != walks {
			t.Fatalf("second reader %v: the settled set must be served from the cache", secondReader)
		}
	}
}

// lx:end idle-suspend
