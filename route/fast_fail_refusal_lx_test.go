//go:build with_lx_command

package route

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/common/refusal"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 189 R2 under lx.fast_fail (SPEC 187): a reject rule executed in the
// lookahead is a refusal, a flow its tunnel cannot carry is not — no reject rule
// ended it.
func TestFastFail_Refusals(t *testing.T) {
	router, _ := newFastFailRouterLx(t, ffOn, "wg-v4", `[
		{"action":"sniff","tcp_lookahead":true},
		{"port":25,"action":"reject"}]`)
	store := refusal.NewStore(context.Background())
	router.ctx = service.ContextWithPtr(router.ctx, store)
	ffRun(t, router,
		ffCase{name: "a reject rule in the lookahead", destination: ffV6Port25, want: ffReject},
		ffCase{name: "refused by the final outbound", destination: ffV6, want: ffReject},
	)
	entries, _ := store.Changes(new(refusal.Cursor))
	if len(entries) != 1 || entries[0].RuleIndex != 1 || entries[0].Count != 1 {
		t.Fatalf("refusals %+v, want one by rule 1", entries)
	}
}
