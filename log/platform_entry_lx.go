package log

import (
	"context"
	"strings"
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
}

// GluedMessage builds the string a PlatformWriter without WriteLogEntry gets for
// this line, whenever it is called. It is the bare message for an entry without
// SinceStart, Tag and connection: such a line did not come through the log of the core.
func (e PlatformEntry) GluedMessage() string {
	hasConnection := e.ConnectionID != 0 || !e.ConnectionStart.IsZero()
	if e.SinceStart == 0 && e.Tag == "" && !hasConnection {
		return e.Message
	}
	ctx := context.Background()
	if hasConnection {
		// Format counts the age of the connection up to now, the line has its own.
		ctx = ContextWithID(ctx, ID{ID: e.ConnectionID, CreatedAt: time.Now().Add(-e.Time.Sub(e.ConnectionStart))})
	}
	formatter := Formatter{BaseTime: e.Time.Add(-e.SinceStart), DisableLineBreak: true}
	return formatter.Format(ctx, e.Level, e.Tag, e.Message, e.Time)
}

// PlatformEntryWriter is an optional extension of PlatformWriter. A receiver that
// implements it gets every line through WriteLogEntry and none through WriteMessage.
// Each receiver is checked on its own, the others are not affected.
type PlatformEntryWriter interface {
	PlatformWriter
	WriteLogEntry(entry PlatformEntry)
}

func (f *defaultFactory) writePlatform(writers []PlatformWriter, ctx context.Context, level Level, tag string, message string, timestamp time.Time) {
	var (
		glued    string
		hasGlued bool
	)
	for _, writer := range writers {
		entryWriter, isEntryWriter := writer.(PlatformEntryWriter)
		if !isEntryWriter {
			if !hasGlued {
				glued, hasGlued = f.platformFormatter.Format(ctx, level, tag, message, timestamp), true
			}
			writer.WriteMessage(level, glued)
			continue
		}
		var id ID
		if ctx != nil {
			id, _ = IDFromContext(ctx)
		}
		entryWriter.WriteLogEntry(PlatformEntry{
			Time:            timestamp,
			SinceStart:      timestamp.Sub(f.platformFormatter.BaseTime),
			Level:           level,
			Tag:             tag,
			ConnectionID:    id.ID,
			ConnectionStart: id.CreatedAt,
			Message:         strings.TrimRight(message, "\r\n"),
		})
	}
}
