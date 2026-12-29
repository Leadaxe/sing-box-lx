package vmess

import (
	"runtime"

	"golang.org/x/sys/cpu"
)

// autoSecurityLx is the cipher of `security: "auto"` under TLS (lx: SPEC 215).
// Upstream takes "zero" there, and Xray servers since v26.7.11 have none.
//
// The choice is the one of Xray's client (common/protocol/headers.go):
// AES-128-GCM where the processor accelerates it, ChaCha20-Poly1305 where it
// does not. sing-vmess goes by the architecture alone, and on an arm64 without
// AES, a Raspberry Pi 4 for one, it would take AES in software. Where the
// features are not known the choice is left to it.
func autoSecurityLx() string {
	return autoSecurityOnLx(runtime.GOOS, runtime.GOARCH, goUsesAESLx())
}

// goUsesAES is false where the processor may have AES but Go does not use it.
func autoSecurityOnLx(goos string, goarch string, goUsesAES bool) string {
	var hasAESGCM bool
	switch goarch {
	case "amd64":
		hasAESGCM = cpu.X86.HasAES && cpu.X86.HasPCLMULQDQ && cpu.X86.HasSSE41 && cpu.X86.HasSSSE3
	case "arm64":
		switch goos {
		case "android", "darwin", "freebsd", "ios", "linux", "netbsd", "openbsd", "windows":
			hasAESGCM = cpu.ARM64.HasAES && cpu.ARM64.HasPMULL
		default: // x/sys/cpu does not read them there
			return "auto"
		}
	default:
		return "auto"
	}
	if hasAESGCM && goUsesAES {
		return "aes-128-gcm"
	}
	return "chacha20-poly1305"
}
