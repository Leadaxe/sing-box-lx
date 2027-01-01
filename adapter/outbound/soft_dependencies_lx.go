package outbound

// lx: SPEC 175 — a missing or circular dependency stops the box, as upstream
// has it, except for a node that can start without it
// (adapter.SoftDependenciesLx). Upstream counts the detour of a Tailscale
// endpoint as a dependency since v1.14.13. Before, a config with such a detour
// started, and a ring through a group even works while the group has another
// node selected.

import (
	"strings"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
)

// sortOutboundsLx takes the broken soft dependencies out and sorts the rest.
func sortOutboundsLx(outbounds []adapter.Outbound) ([]adapter.Outbound, error) {
	byTag := make(map[string]adapter.Outbound, len(outbounds))
	for _, outbound := range outbounds {
		byTag[outbound.Tag()] = outbound
	}
	for _, outbound := range outbounds {
		soft, isSoft := outbound.(adapter.SoftDependenciesLx)
		if !isSoft {
			continue
		}
		err := checkDependencies(byTag, outbound)
		if err != nil {
			soft.DropDependenciesLx(err)
		}
	}
	return sortOutbounds(outbounds)
}

// checkDependencies reports a dependency of start that does not exist, or the
// ring that leads from start back to it.
func checkDependencies(byTag map[string]adapter.Outbound, start adapter.Outbound) error {
	visited := make(map[string]bool)
	var visit func(path []string, outbound adapter.Outbound) error
	visit = func(path []string, outbound adapter.Outbound) error {
		for _, dependency := range outbound.Dependencies() {
			if dependency == start.Tag() {
				return E.New("circular dependency: ", strings.Join(path, " -> "), " -> ", dependency)
			}
			next, loaded := byTag[dependency]
			if !loaded {
				if outbound == start {
					return E.New("dependency not found: ", dependency)
				}
				continue
			}
			if visited[dependency] {
				continue
			}
			visited[dependency] = true
			err := visit(append(path[:len(path):len(path)], dependency), next)
			if err != nil {
				return err
			}
		}
		return nil
	}
	return visit([]string{start.Tag()}, start)
}
