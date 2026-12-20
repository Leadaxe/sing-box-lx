package daemon

import (
	"strings"
	"time"

	"github.com/sagernet/sing-box/log"
)

var _ log.PlatformEntryWriter = (*StartedService)(nil)

// WriteLogEntry receives the lines of the core. The service keeps and sends objects
// only, the glued string is built for the reports of SavedLog.
func (s *StartedService) WriteLogEntry(entry log.PlatformEntry) {
	s.writeLogEntry(&entry)
}

// newLogEntry makes an entry of a text that did not come through the log of the core:
// the error of a start, a line of the application.
func newLogEntry(level log.Level, message string) *log.PlatformEntry {
	return &log.PlatformEntry{Time: time.Now(), Level: level, Message: message}
}

func buildLogMessage(entry *log.PlatformEntry) *Log_Message {
	message := &Log_Message{
		Level:           LogLevel(entry.Level),
		Message:         strings.TrimRight(entry.Message, "\r\n"),
		TimeUnixMilli:   entry.Time.UnixMilli(),
		Tag:             entry.Tag,
		ConnectionID:    entry.ConnectionID,
		SinceStartMilli: entry.SinceStart.Milliseconds(),
	}
	if !entry.ConnectionStart.IsZero() {
		message.ConnectionStartUnixMilli = entry.ConnectionStart.UnixMilli()
	}
	return message
}
