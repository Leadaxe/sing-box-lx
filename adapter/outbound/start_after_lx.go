package outbound

import (
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common"
	F "github.com/sagernet/sing/common/format"
)

// startOrderLx returns what each node starts after: its dependencies, and those
// of adapter.StartAfterLx that exist and close no loop. The others are skipped
// with a warning: the node finds its detour by the tag when it dials, and fails
// then on its own. lx
func (m *endpointsLx) startOrderLx(outbounds []adapter.Outbound) func(adapter.Outbound) []string {
	dependencies := make(map[string][]string, len(outbounds))
	for _, outbound := range outbounds {
		dependencies[outbound.Tag()] = outbound.Dependencies()
	}
	for _, outbound := range outbounds {
		late, isLate := outbound.(adapter.StartAfterLx)
		if !isLate {
			continue
		}
		tag := outbound.Tag()
		accepted := common.Uniq(dependencies[tag])
		for _, dependency := range late.StartAfterLx() {
			problem := ""
			if _, loaded := dependencies[dependency]; !loaded {
				problem = "is not found"
			} else if leadsTo(dependencies, dependency, tag) {
				problem = "leads back to it"
			}
			if problem != "" {
				m.warnings = append(m.warnings, F.ToString(outbound.Type(), "[", tag, "]: the detour ", dependency, " ", problem, ", the start goes on without it"))
				continue
			}
			accepted = append(accepted, dependency)
			dependencies[tag] = accepted
		}
	}
	return func(outbound adapter.Outbound) []string { return dependencies[outbound.Tag()] }
}

func leadsTo(dependencies map[string][]string, from string, target string) bool {
	visited := make(map[string]bool)
	var visit func(tag string) bool
	visit = func(tag string) bool {
		if tag == target {
			return true
		}
		if visited[tag] {
			return false
		}
		visited[tag] = true
		return common.Any(dependencies[tag], visit)
	}
	return visit(from)
}
