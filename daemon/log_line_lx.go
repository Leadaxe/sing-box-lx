package daemon

import (
	"strings"
	"time"

	"github.com/sagernet/sing-box/log"
)

var _ log.PlatformEntryWriter = (*StartedService)(nil)

// logLine is a log line in both forms a subscriber of SubscribeLog may ask for.
// The embedded entry holds the glued string, as upstream keeps it.
type logLine struct {
	log.Entry
	message                  string // a part of Entry.Message, not a second copy of the text
	tag                      string
	timeUnixMilli            int64
	connectionStartUnixMilli int64
	sinceStartMilli          int64
	connectionID             uint32
}

// WriteLogEntry receives the lines of the core. The glued string is built here, at
// the moment of the line: it counts the age of the connection.
func (s *StartedService) WriteLogEntry(entry log.PlatformEntry) {
	glued := entry.GluedMessage()
	line := &logLine{
		Entry:           log.Entry{Level: entry.Level, Message: glued},
		message:         entry.Message,
		tag:             entry.Tag,
		timeUnixMilli:   entry.Time.UnixMilli(),
		sinceStartMilli: entry.SinceStart.Milliseconds(),
		connectionID:    entry.ConnectionID,
	}
	if trimmed := strings.TrimRight(glued, "\r\n"); strings.HasSuffix(trimmed, entry.Message) {
		line.message = trimmed[len(trimmed)-len(entry.Message):]
	}
	if !entry.ConnectionStart.IsZero() {
		line.connectionStartUnixMilli = entry.ConnectionStart.UnixMilli()
	}
	s.writeLogLine(line)
}

// newLogLine makes a line of a text that did not come through the log of the core:
// the error of a start, a line of the application.
func newLogLine(level log.Level, message string) *logLine {
	return &logLine{
		Entry:         log.Entry{Level: level, Message: message},
		message:       strings.TrimRight(message, "\r\n"),
		timeUnixMilli: time.Now().UnixMilli(),
	}
}

func (l *logLine) build(request *SubscribeLogRequest) *Log_Message {
	if !request.GetStructured() {
		return &Log_Message{
			Level:   LogLevel(l.Level),
			Message: l.Message,
		}
	}
	return &Log_Message{
		Level:                    LogLevel(l.Level),
		Message:                  l.message,
		TimeUnixMilli:            l.timeUnixMilli,
		Tag:                      l.tag,
		ConnectionID:             l.connectionID,
		ConnectionStartUnixMilli: l.connectionStartUnixMilli,
		SinceStartMilli:          l.sinceStartMilli,
	}
}
