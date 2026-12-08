//go:build with_lxd && !darwin

package lxd

import E "github.com/sagernet/sing/common/exceptions"

// launchdProgram exists on macOS only (update_launchd_darwin.go).
func launchdProgram(label string, user bool) (string, error) {
	return "", E.New("launchd is the init of macOS")
}

// ServiceUpdateCommand: only the macOS installer writes `commands.update`
// (SPEC 129 §2.8); the OpenWrt installer is a script, Windows has no commands.
func ServiceUpdateCommand(user bool, execDir string) string {
	return ""
}
