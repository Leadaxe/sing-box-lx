//go:build with_lx_idle_suspend

package wireguard_test

// lx: SPEC 210 — chains under a ceiling of built devices they do not fit in. The
// upper node is built and quiet, its socket is dialed through the lower one, which
// is not built, and the ceiling is full. Nothing answers on the other side.

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// chainStepLimit is over the deadline of a detour dial (15 s): a step may wait for
// the dial, not longer.
const chainStepLimit = 20 * time.Second

func chainStep(t *testing.T, name string, step func()) bool {
	start, done := time.Now(), make(chan struct{})
	go func() {
		defer close(done)
		step()
	}()
	select {
	case <-done:
		t.Log(name, "took", time.Since(start).Round(time.Millisecond))
		return true
	case <-time.After(chainStepLimit):
		t.Error(name, "hangs")
		return false
	}
}

func startTightChains(t *testing.T, chains int, overflow string) *box.Box {
	var endpoints []string
	port := chainUDPPort(t)
	for i := range chains {
		outerKey, _ := chainKeyPair(t)
		innerKey, _ := chainKeyPair(t)
		_, outerPeer := chainKeyPair(t)
		_, innerPeer := chainKeyPair(t)
		endpoints = append(endpoints, fmt.Sprintf(`
	 {"type":"wireguard","tag":"outer%[1]d","address":["10.9%[1]d.0.2/24"],"private_key":%[2]q,"peers":[{"address":"127.0.0.1","port":%[3]d,"public_key":%[4]q,"allowed_ips":["10.9%[1]d.0.1/32"]}]},
	 {"type":"wireguard","tag":"inner%[1]d","mtu":1280,"jc":2,"jmin":8,"jmax":16,"detour":"outer%[1]d","address":["10.8%[1]d.0.2/24"],"private_key":%[5]q,"peers":[{"address":"10.9%[1]d.0.1","port":51820,"public_key":%[6]q,"allowed_ips":["10.8%[1]d.0.1/32"]}]}`,
			i, outerKey, port, outerPeer, innerKey, innerPeer))
	}
	ctx, cancel := context.WithCancel(service.ExtendContext(include.Context(context.Background())))
	t.Cleanup(cancel)
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(fmt.Sprintf(`{
	"log":{"level":"error"},
	"lx":{"wg":{"idle":{"suspend":"1h","lazy_build":true,"build_max":%d,"build_overflow":%q}}},
	"endpoints":[%s],
	"outbounds":[{"type":"direct","tag":"direct"}]}`, chains, overflow, strings.Join(endpoints, ","))))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	require.NoError(t, instance.Start())
	return instance
}

func tightEndpoint(t *testing.T, instance *box.Box, tag string) chainEndpoint {
	endpoint, loaded := instance.Outbound().Outbound(tag)
	require.True(t, loaded)
	return endpoint.(chainEndpoint)
}

func TestWGChain_tightCeiling(t *testing.T) {
	for _, chains := range []int{1, 2} {
		for name, step := range map[string]func(upper chainEndpoint){
			"switch": func(upper chainEndpoint) { _ = upper.(adapter.EndpointToggle).SetEnabled(false) },
			"tick":   func(upper chainEndpoint) { upper.SuspendIfIdle(false, time.Nanosecond, 0) },
			"close":  nil,
		} {
			t.Run(fmt.Sprint(name, "-", chains), func(t *testing.T) {
				t.Parallel()
				instance := startTightChains(t, chains, "wait")
				for i := range chains {
					upper := tightEndpoint(t, instance, fmt.Sprint("inner", i))
					go func() {
						conn, err := upper.ListenPacket(context.Background(), M.ParseSocksaddr(fmt.Sprintf("10.8%d.0.1:9", i)))
						if err == nil {
							conn.WriteTo([]byte("x"), M.ParseSocksaddr(fmt.Sprintf("10.8%d.0.1:9", i)).UDPAddr())
						}
					}()
				}
				time.Sleep(3 * time.Second) // the waiter looks for a victim every second
				for i := range chains {
					t.Log(i, tightEndpoint(t, instance, fmt.Sprint("inner", i)).IdleState().State, "over", tightEndpoint(t, instance, fmt.Sprint("outer", i)).IdleState().State)
				}
				if state := tightEndpoint(t, instance, "inner0").IdleState().State; chains == 1 && state != adapter.EndpointStateUp {
					t.Error("the upper node of the only chain is ", state) // two chains share the slots as they come
				}
				if step != nil {
					chainStep(t, name, func() { step(tightEndpoint(t, instance, "inner0")) })
				}
				chainStep(t, "close of the core", func() { instance.Close() })
			})
		}
	}
}

// With build_overflow "build" the chain is built over the ceiling at once.
func TestWGChain_tightCeilingBuildsOver(t *testing.T) {
	instance := startTightChains(t, 1, "build")
	upper, lower := tightEndpoint(t, instance, "inner0"), tightEndpoint(t, instance, "outer0")
	conn, err := upper.ListenPacket(context.Background(), M.ParseSocksaddr("10.80.0.1:9"))
	require.NoError(t, err)
	_, err = conn.WriteTo([]byte("x"), M.ParseSocksaddr("10.80.0.1:9").UDPAddr())
	require.NoError(t, err)
	built := func() bool {
		return upper.IdleState().State == adapter.EndpointStateUp && lower.IdleState().State == adapter.EndpointStateUp
	}
	for deadline := time.Now().Add(5 * time.Second); !built() && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if !built() {
		t.Error("not built: ", upper.IdleState().State, " over ", lower.IdleState().State)
	}
	chainStep(t, "close of the core", func() { instance.Close() })
}
