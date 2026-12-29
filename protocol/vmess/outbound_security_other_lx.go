//go:build !android || !arm64

package vmess

func goUsesAESLx() bool { return true }
