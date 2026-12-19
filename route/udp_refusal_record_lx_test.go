//go:build with_lx_command

package route

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/refusal"
	"github.com/sagernet/sing/service"
)

// SPEC 191 R3: a repeat is the same record of SPEC 189, with the domain and the
// application the first attempt had.
func TestUDPRefusal_R3_OneRecordGrows(t *testing.T) {
	s := newURStand(t, urDomainRule)
	store := refusal.NewStore(context.Background())
	s.router.ctx = service.ContextWithPtr(context.Background(), store)
	s.refused("the whole ClientHello", urHello)
	for key, entry := range s.router.udpRefusalsLx.entries {
		entry.processInfo = &adapter.ConnectionOwner{PackageNames: []string{"com.android.chrome"}}
		s.router.udpRefusalsLx.entries[key] = entry
	}
	s.refused("a fragment", urFragment)
	s.refused("a fragment", urFragment)
	var cursor refusal.Cursor
	changed, _ := store.Changes(&cursor)
	// The first attempt of the stand has no application, the repeats have one.
	if len(changed) != 2 || changed[1].Count != 2 {
		t.Fatalf("records: %+v", changed)
	}
	repeat := changed[1]
	if repeat.Domain != "google.com" || repeat.Protocol != "quic" || repeat.RuleIndex != 1 || repeat.ProcessInfo == nil || repeat.Source.String() != urSource {
		t.Errorf("the repeat: %+v", repeat)
	}
}
