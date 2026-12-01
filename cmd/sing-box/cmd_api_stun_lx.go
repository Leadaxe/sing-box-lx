//go:build with_lx_command

package main

import (
	"fmt"
	"os"

	"github.com/sagernet/sing-box/daemon"
)

// lx: SPEC 139 §3.5 — `sing-box api stun` prints the stages of a test that
// went through the router (an empty --outbound), as `api connection-test`
// prints them, and the root cause of a routed failure.

var stunStageTreeLx = newConnectionTestTree()

// writeSTUNStageLx prints a stage message and reports that it was one, so the
// caller skips its repeated progress fields. On the final message of a routed
// test it prints the root cause and lets the caller go on.
func writeSTUNStageLx(progress *daemon.STUNTestProgress) bool {
	if stage := progress.GetStage(); stage != nil {
		if stderrIsTerminal {
			os.Stderr.WriteString("\r\x1b[K") // clear the progress line before the stage line
		}
		os.Stdout.WriteString(stunStageTreeLx.formatStage(stage) + "\n")
		return true
	}
	if progress.GetIsFinal() && progress.GetRouted() && progress.GetError() != "" {
		if rootCause := progress.GetRootCause(); rootCause != 0 {
			if stderrIsTerminal {
				os.Stderr.WriteString("\r\x1b[K")
			}
			line := fmt.Sprintf("root cause: stage %d", rootCause)
			if stage := stunStageTreeLx.stage[rootCause]; stage != nil {
				line += " " + stage.GetKind()
				if stage.GetSubject() != "" {
					line += " " + stage.GetSubject()
				}
			}
			os.Stdout.WriteString(line + "\n")
		}
	}
	return false
}
