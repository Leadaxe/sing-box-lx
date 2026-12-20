package log

import (
	"context"
	"strings"
	"sync"
	"time"
)

// PlatformEntry is one log line as separate values.
type PlatformEntry struct {
	// Time is the moment the line was logged.
	Time time.Time
	// SinceStart is the time from the start of the core to Time, the [0012] of the
	// string a PlatformWriter without WriteLogEntry gets.
	SinceStart time.Duration
	Level      Level
	// Tag is the part of the core that logged the line, empty for a line without one.
	Tag string
	// ConnectionID is the number of the connection the line belongs to, 0 for other lines.
	ConnectionID uint32
	// ConnectionStart is the moment that connection began, zero for other lines.
	ConnectionStart time.Time
	// Message is the text alone: no colors, no prefixes, no line break at the end.
	Message string

	glued *gluedMessage
}

// GluedMessage returns the string a PlatformWriter without WriteLogEntry gets for
// this line. It is built on the first call, once for all receivers. It counts the
// age of the connection up to that call, so call it from within WriteLogEntry. It
// is the bare message for an entry that was not made by the core.
func (e PlatformEntry) GluedMessage() string {
	if e.glued == nil {
		return e.Message
	}
	return e.glued.get()
}

// PlatformEntryWriter is an optional extension of PlatformWriter. A receiver that
// implements it gets every line through WriteLogEntry and none through WriteMessage.
// Each receiver is checked on its own, the others are not affected.
type PlatformEntryWriter interface {
	PlatformWriter
	WriteLogEntry(entry PlatformEntry)
}

type gluedMessage struct {
	once      sync.Once
	formatter *Formatter
	id        ID
	hasID     bool
	level     Level
	tag       string
	message   string
	timestamp time.Time
	text      string
}

func (m *gluedMessage) get() string {
	m.once.Do(func() {
		// Not the context of the line: a receiver that keeps the entry must not
		// keep the connection behind it.
		ctx := context.Background()
		if m.hasID {
			ctx = ContextWithID(ctx, m.id)
		}
		m.text = m.formatter.Format(ctx, m.level, m.tag, m.message, m.timestamp)
	})
	return m.text
}

func (f *defaultFactory) writePlatform(writers []PlatformWriter, ctx context.Context, level Level, tag string, message string, timestamp time.Time) {
	glued := &gluedMessage{
		formatter: &f.platformFormatter,
		level:     level,
		tag:       tag,
		message:   message,
		timestamp: timestamp,
	}
	if ctx != nil {
		glued.id, glued.hasID = IDFromContext(ctx)
	}
	for _, writer := range writers {
		entryWriter, isEntryWriter := writer.(PlatformEntryWriter)
		if !isEntryWriter {
			writer.WriteMessage(level, glued.get())
			continue
		}
		entryWriter.WriteLogEntry(PlatformEntry{
			Time:            timestamp,
			SinceStart:      timestamp.Sub(f.platformFormatter.BaseTime),
			Level:           level,
			Tag:             tag,
			ConnectionID:    glued.id.ID,
			ConnectionStart: glued.id.CreatedAt,
			Message:         strings.TrimRight(message, "\r\n"),
			glued:           glued,
		})
	}
}
