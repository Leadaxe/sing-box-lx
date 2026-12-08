//go:build with_lxd && darwin

package lxd

import "path/filepath"

// launchdProgram reads the program of the launchd job label from its plist:
// the plist is what launchd executes, and its format is ours, unlike the text
// of `launchctl print` (SPEC 129 §2.8).
func launchdProgram(label string, user bool) (string, error) {
	scope := systemScope()
	if user {
		scope = userScope()
	}
	program, _, err := readPlistProgram(filepath.Join(filepath.Dir(scope.plist), label+".plist"))
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(program); err == nil {
		program = resolved
	}
	return program, nil
}

// ServiceUpdateCommand is the `commands.update` entry install writes into
// daemon.json (SPEC 129 §2.8): the updater of the binary the service runs,
// the root-owned copy in the system scope and the installing binary itself
// in the user scope. "" when that binary cannot be named.
func ServiceUpdateCommand(user bool, execDir string) string {
	if execDir == "" {
		execDir = defaultExecDir
	}
	program := filepath.Join(execDir, execCopyName)
	if user {
		own, err := resolveOwnExecutable()
		if err != nil {
			return ""
		}
		program = own
	}
	return shellQuoteArg(program) + " lxd update"
}
