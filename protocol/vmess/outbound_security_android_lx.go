//go:build android && arm64

package vmess

import _ "unsafe" // for go:linkname

// hwCapLx is what crypto/aes goes by. The variable is kept open for linkname,
// see internal/cpu/cpu_arm64_hwcap.go.
//
//go:linkname hwCapLx internal/cpu.HWCap
var hwCapLx uint

// goUsesAESLx reports whether Go's AES-GCM is the accelerated one. A library in
// an Android app gets no auxiliary vector from the loader, and Go reads it from
// /proc/self/auxv, which an app may be denied. Go then takes AES in software,
// while x/sys/cpu asks the processor and still says it has AES.
func goUsesAESLx() bool {
	const aesAndPMULL = 1<<3 | 1<<4 // HWCAP_AES, HWCAP_PMULL
	return hwCapLx&aesAndPMULL == aesAndPMULL
}
