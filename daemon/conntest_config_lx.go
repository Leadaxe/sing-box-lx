//go:build with_lx_command

package daemon

import (
	"sync"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json"
)

// conntestConfigLx is what the connection tests of a running core (SPEC 139) read from
// its config snapshot. The snapshot does not change while the core runs, and parsing it
// takes tens of milliseconds and megabytes of garbage on a profile of a thousand nodes:
// it is parsed once, by the first test, and only the parts the tests use are kept.
type conntestConfigLx struct {
	optionsOnce   sync.Once
	options       *option.Options
	multiplexOnce sync.Once
	multiplexTags map[string]bool
}

// conntestOptionsLx returns the TUN inbounds and the route rules of the running config,
// nil without a captured config.
func (i *Instance) conntestOptionsLx() *option.Options {
	config := &i.conntestConfigLx
	config.optionsOnce.Do(func() {
		if i.runningConfig == "" {
			return
		}
		parsed, err := parseConfig(i.ctx, i.runningConfig)
		if err != nil {
			return
		}
		config.options = &option.Options{
			Inbounds: common.Filter(parsed.Inbounds, func(inbound option.Inbound) bool { return inbound.Type == C.TypeTun }),
		}
		if parsed.Route != nil {
			config.options.Route = &option.RouteOptions{Rules: parsed.Route.Rules}
		}
	})
	return config.options
}

// multiplexedLx reports whether the outbound tag runs over sing-mux. The outbound does
// not expose it, so it is read from the running config; without a captured config it
// reports false.
func (i *Instance) multiplexedLx(tag string) bool {
	state := &i.conntestConfigLx
	state.multiplexOnce.Do(func() {
		var config struct {
			Outbounds []struct {
				Tag       string `json:"tag"`
				Multiplex *struct {
					Enabled bool `json:"enabled"`
				} `json:"multiplex"`
				Transport *struct {
					Type string `json:"type"`
				} `json:"transport"`
			} `json:"outbounds"`
		}
		if i.runningConfig == "" || json.Unmarshal([]byte(i.runningConfig), &config) != nil {
			return
		}
		for _, outbound := range config.Outbounds {
			// The gRPC transport keeps one grpc.ClientConn per outbound and
			// multiplexes every stream over it, as sing-mux does.
			if outbound.Multiplex != nil && outbound.Multiplex.Enabled || outbound.Transport != nil && outbound.Transport.Type == C.V2RayTransportTypeGRPC {
				if state.multiplexTags == nil {
					state.multiplexTags = make(map[string]bool)
				}
				state.multiplexTags[outbound.Tag] = true
			}
		}
	})
	return state.multiplexTags[tag]
}
