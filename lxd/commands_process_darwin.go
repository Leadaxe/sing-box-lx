//go:build with_lxd && darwin

package lxd

import (
	"strconv"

	"golang.org/x/sys/unix"
)

// processStamp tells a process from a later one with the same pid: its start
// time. "" when it cannot be read.
func processStamp(pid int) string {
	process, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || int(process.Proc.P_pid) != pid {
		return ""
	}
	started := process.Proc.P_starttime
	return strconv.FormatInt(int64(started.Sec), 10) + "." + strconv.FormatInt(int64(started.Usec), 10)
}
