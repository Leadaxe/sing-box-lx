// lx:begin SPEC 019 round_robin: sticky_hash through a live box

package group_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/group"
	"github.com/sagernet/sing/common/json"
)

// The config decoder re-marshals the options of an outbound and loses the difference
// between [] and no key, so the list is checked the way a config goes: JSON, box.New.
func TestStickyBox(t *testing.T) {
	defaultList := []string{"process|source_ip", "base_domain|process|dest_ip"}
	for _, test := range []struct {
		name, balancer string
		want           []string
		err            string
	}{
		{"no balancer", ``, defaultList, ""},
		{"no key", `,"balancer":{"pool":2}`, defaultList, ""},
		{"empty", `,"balancer":{"sticky_hash":[]}`, defaultList, ""},
		{"none", `,"balancer":{"sticky_hash":["none"]}`, nil, ""},
		{"old", `,"balancer":{"sticky_hash":["process","domain"]}`, []string{"process", "domain"}, ""},
		{"chain", `,"balancer":{"sticky_hash":["source_ip","base_domain|dest_ip"]}`, []string{"source_ip", "base_domain|dest_ip"}, ""},
		{"none in a chain", `,"balancer":{"sticky_hash":["process|none"]}`, nil, `"none" must be the only component`},
		{"empty component", `,"balancer":{"sticky_hash":["process||domain"]}`, nil, `empty component in "process||domain"`},
		{"unknown", `,"balancer":{"sticky_hash":["base_domain|host"]}`, nil, "unknown urltest sticky_hash component: host"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(include.Context(context.Background()))
			defer cancel()
			options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(`{
				"log": {"disabled": true},
				"outbounds": [
					{"type": "direct", "tag": "a"},
					{"type": "direct", "tag": "b"},
					{"type": "urltest", "tag": "auto", "outbounds": ["a", "b"], "mode": "balancer"`+test.balancer+`}
				]
			}`))
			if err != nil {
				t.Fatal(err)
			}
			instance, err := box.New(box.Options{Context: ctx, Options: options})
			if test.err != "" {
				if err == nil {
					instance.Close()
					t.Fatal("the config must not start")
				}
				if !strings.Contains(err.Error(), test.err) {
					t.Fatalf("got %q, want %q in it", err, test.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			defer instance.Close()
			outbound, _ := instance.Outbound().Outbound("auto")
			if got := outbound.(*group.URLTest).StickyHashForTest(); !slices.Equal(got, test.want) {
				t.Fatalf("got %q, want %q", got, test.want)
			}
		})
	}
}

// lx:end SPEC 019
