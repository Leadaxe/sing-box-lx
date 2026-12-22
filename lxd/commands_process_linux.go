//go:build with_lxd && linux

package lxd

import (
	"os"
	"strconv"
	"strings"
)

// processStamp tells a process from a later one with the same pid: the boot
// of the host and the start time in ticks since it (field 22 of
// /proc/<pid>/stat). "" when it cannot be read.
func processStamp(pid int) string {
	boot, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	stat, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return ""
	}
	// The name in field 2 may hold spaces and brackets: count after its last
	// one, where field 3 is the first.
	fields := strings.Fields(string(stat[strings.LastIndexByte(string(stat), ')')+1:]))
	if len(fields) < 20 {
		return ""
	}
	return strings.TrimSpace(string(boot)) + "/" + fields[19]
}
