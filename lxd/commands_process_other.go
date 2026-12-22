//go:build with_lxd && unix && !linux && !darwin

package lxd

// processStamp is not read here: the pid alone decides (runAlive).
func processStamp(pid int) string { return "" }
