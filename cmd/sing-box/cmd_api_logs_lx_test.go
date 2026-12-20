package main

import (
	"testing"

	"github.com/sagernet/sing-box/daemon"
)

func TestAPILogLine(t *testing.T) {
	const glued = "\x1b[36mINFO\x1b[0m[0012] [\x1b[38;5;119m2817463920\x1b[0m 2m0s] outbound/vless[proxy-1]: connected to example.com:443"
	for _, testCase := range []struct {
		name     string
		message  *daemon.Log_Message
		expected string
	}{
		{"object", &daemon.Log_Message{
			Level: daemon.LogLevel_INFO, Message: "connected to example.com:443", Tag: "outbound/vless[proxy-1]",
			TimeUnixMilli: 1797777127412, SinceStartMilli: 12412, ConnectionID: 2817463920, ConnectionStartUnixMilli: 1797777127412 - 120050,
		}, glued},
		{"past the log of the core", &daemon.Log_Message{Level: daemon.LogLevel_ERROR, Message: "start service: no route", TimeUnixMilli: 1797777127412}, "start service: no route"},
		{"old core", &daemon.Log_Message{Level: daemon.LogLevel_INFO, Message: glued}, glued},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			if line := apiLogLine(testCase.message); line != testCase.expected {
				t.Fatalf("got %q, want %q", line, testCase.expected)
			}
		})
	}
}
