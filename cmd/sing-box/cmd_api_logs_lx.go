package main

import (
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/log"
)

// apiLogLine prints a log object in the form the console of the core has. A core
// before SPEC 192 sends that form itself, its lines have no time.
func apiLogLine(message *daemon.Log_Message) string {
	if message.GetTimeUnixMilli() == 0 {
		return message.GetMessage()
	}
	entry := log.PlatformEntry{
		Time:         time.UnixMilli(message.GetTimeUnixMilli()),
		SinceStart:   time.Duration(message.GetSinceStartMilli()) * time.Millisecond,
		Level:        log.Level(message.GetLevel()),
		Tag:          message.GetTag(),
		ConnectionID: message.GetConnectionID(),
		Message:      message.GetMessage(),
	}
	if message.GetConnectionStartUnixMilli() != 0 {
		entry.ConnectionStart = time.UnixMilli(message.GetConnectionStartUnixMilli())
	}
	return entry.GluedMessage()
}
