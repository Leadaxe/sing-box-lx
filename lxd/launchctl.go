//go:build with_lxd

package lxd

import "strings"

// The text of `launchctl print` is read on darwin by the service report
// (service_darwin.go) and by `lxd update` (update.go, SPEC 129 §2.8); the
// parser carries no build tag so the update flow runs in a test on any host.

// parseLaunchctlPrint reads the job's own top-level fields (one tab deep);
// nested blocks — endpoints, environment — are deeper and ignored.
func parseLaunchctlPrint(output string) (state, pid, program string) {
	for _, line := range strings.Split(output, "\n") {
		if !strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "\t\t") {
			continue
		}
		key, value, found := strings.Cut(strings.TrimSpace(line), " = ")
		if !found {
			continue
		}
		switch key {
		case "state":
			if state == "" {
				state = value
			}
		case "pid":
			if pid == "" {
				pid = value
			}
		case "program":
			if program == "" {
				program = value
			}
		}
	}
	return state, pid, program
}
