package log

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"
)

type gluedLine struct {
	level   Level
	message string
}

// gluedWriter is a receiver as upstream knows it.
type gluedWriter struct {
	access sync.Mutex
	lines  []gluedLine
}

func (w *gluedWriter) WriteMessage(level Level, message string) {
	w.access.Lock()
	defer w.access.Unlock()
	w.lines = append(w.lines, gluedLine{level, message})
}

// The strings below are literals on purpose: they were recorded on the code
// before SPEC 192 and hold the glued form byte for byte.
var goldenLines = []struct {
	level   Level
	tag     string
	withID  bool
	message string
	glued   string
}{
	{LevelInfo, "outbound/vless[proxy-1]", true, "connected to example.com:443", "\x1b[36mINFO\x1b[0m[0012] [\x1b[38;5;119m2817463920\x1b[0m 2m0s] outbound/vless[proxy-1]: connected to example.com:443"},
	{LevelError, "dns", false, "exchange failed\n", "\x1b[31mERROR\x1b[0m[0012] dns: exchange failed"},
	{LevelWarn, "", false, "no tag", "\x1b[33mWARN\x1b[0m[0012] no tag"},
	{LevelTrace, "", true, "", "\x1b[37mTRACE\x1b[0m[0012] [\x1b[38;5;119m2817463920\x1b[0m 2m0s] "},
}

const goldenID = 2817463920

func goldenContext(withID bool) context.Context {
	if !withID {
		return context.Background()
	}
	return ContextWithID(context.Background(), ID{ID: goldenID, CreatedAt: time.Now().Add(-2*time.Minute - 50*time.Millisecond)})
}

func newGoldenFactory(writer PlatformWriter) *defaultFactory {
	return NewDefaultFactory(
		context.Background(),
		Formatter{BaseTime: time.Now().Add(-12*time.Second - 50*time.Millisecond)},
		io.Discard, "", writer, false,
	).(*defaultFactory)
}

func writeGoldenLines(factory Factory) {
	for _, line := range goldenLines {
		factory.NewLogger(line.tag).(*observableLogger).Log(goldenContext(line.withID), line.level, []any{line.message})
	}
}

func checkGluedLines(t *testing.T, writer *gluedWriter) {
	t.Helper()
	writer.access.Lock()
	defer writer.access.Unlock()
	if len(writer.lines) != len(goldenLines) {
		t.Fatalf("got %d lines, want %d: %q", len(writer.lines), len(goldenLines), writer.lines)
	}
	for i, line := range goldenLines {
		if writer.lines[i].level != line.level || writer.lines[i].message != line.glued {
			t.Errorf("line %d: got %d %q, want %d %q", i, writer.lines[i].level, writer.lines[i].message, line.level, line.glued)
		}
	}
}

func TestPlatformWriterGluedLine(t *testing.T) {
	for _, pending := range []bool{false, true} {
		writer := &gluedWriter{}
		factory := newGoldenFactory(writer)
		if pending {
			writeGoldenLines(factory)
			if len(writer.lines) != 0 {
				t.Fatal("a line was written before Start")
			}
		}
		if err := factory.Start(); err != nil {
			t.Fatal(err)
		}
		if !pending {
			writeGoldenLines(factory)
		}
		checkGluedLines(t, writer)
		factory.Close()
	}
}

// entryWriter takes the object; WriteMessage must stay unused.
type entryWriter struct {
	gluedWriter
	entries []PlatformEntry
}

func (w *entryWriter) WriteLogEntry(entry PlatformEntry) {
	w.access.Lock()
	defer w.access.Unlock()
	w.entries = append(w.entries, entry)
}

func checkEntries(t *testing.T, writer *entryWriter, begin time.Time, end time.Time) {
	t.Helper()
	writer.access.Lock()
	defer writer.access.Unlock()
	if len(writer.lines) != 0 {
		t.Errorf("WriteMessage was called for a receiver of objects: %q", writer.lines)
	}
	if len(writer.entries) != len(goldenLines) {
		t.Fatalf("got %d entries, want %d", len(writer.entries), len(goldenLines))
	}
	for i, line := range goldenLines {
		entry := writer.entries[i]
		if entry.Time.Before(begin) || entry.Time.After(end) {
			t.Errorf("entry %d: time %v is not between %v and %v", i, entry.Time, begin, end)
		}
		// The glued string of the same line holds whole seconds, padded to four digits.
		if glued, seconds := entry.GluedMessage(), fmt.Sprintf("[%04d] ", entry.SinceStart/time.Second); !strings.Contains(glued, seconds) ||
			entry.SinceStart < 12*time.Second+50*time.Millisecond || entry.SinceStart >= 13*time.Second {
			t.Errorf("entry %d: %v since the start, the glued string is %q", i, entry.SinceStart, glued)
		}
		if entry.Level != line.level || entry.Tag != line.tag {
			t.Errorf("entry %d: level %d, tag %q", i, entry.Level, entry.Tag)
		}
		if entry.Message != strings.TrimSuffix(line.message, "\n") || strings.Contains(entry.Message, "\x1b") {
			t.Errorf("entry %d: message %q", i, entry.Message)
		}
		if line.withID {
			age := entry.Time.Sub(entry.ConnectionStart)
			if entry.ConnectionID != goldenID || age < 2*time.Minute || age > 2*time.Minute+time.Second {
				t.Errorf("entry %d: connection %d, age %v", i, entry.ConnectionID, age)
			}
		} else if entry.ConnectionID != 0 || !entry.ConnectionStart.IsZero() {
			t.Errorf("entry %d: connection %d since %v for a line without one", i, entry.ConnectionID, entry.ConnectionStart)
		}
	}
}

func TestPlatformEntryFields(t *testing.T) {
	for _, pending := range []bool{false, true} {
		writer := &entryWriter{}
		factory := newGoldenFactory(writer)
		begin := time.Now()
		if pending {
			writeGoldenLines(factory)
		} else if err := factory.Start(); err != nil {
			t.Fatal(err)
		}
		end := time.Now()
		if pending {
			// The time of a line held until Start is the moment it was logged.
			time.Sleep(20 * time.Millisecond)
			if err := factory.Start(); err != nil {
				t.Fatal(err)
			}
		} else {
			writeGoldenLines(factory)
			end = time.Now()
		}
		checkEntries(t, writer, begin, end)
		for i, entry := range writer.entries {
			if glued := entry.GluedMessage(); glued != goldenLines[i].glued {
				t.Errorf("entry %d: GluedMessage %q, want %q", i, glued, goldenLines[i].glued)
			}
		}
		factory.Close()
	}
}

// Each receiver gets its own form whatever the order and the moment it came.
func TestPlatformWritersMixed(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		gluedFirst bool
		late       bool
		pending    bool
	}{
		{name: "glued first", gluedFirst: true},
		{name: "entry first"},
		{name: "glued first, late", gluedFirst: true, late: true},
		{name: "entry first, late", late: true},
		{name: "glued first, pending", gluedFirst: true, pending: true},
		{name: "entry first, pending", pending: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			glued, secondGlued, entry := &gluedWriter{}, &gluedWriter{}, &entryWriter{}
			writers := []PlatformWriter{entry, glued}
			if testCase.gluedFirst {
				writers = []PlatformWriter{glued, entry}
			}
			factory := newGoldenFactory(writers[0])
			defer factory.Close()
			begin := time.Now()
			if testCase.pending {
				writeGoldenLines(factory)
			}
			if !testCase.late {
				factory.AttachPlatformWriter(writers[1])
				factory.AttachPlatformWriter(secondGlued)
			}
			if err := factory.Start(); err != nil {
				t.Fatal(err)
			}
			if testCase.late {
				factory.AttachPlatformWriter(writers[1])
				factory.AttachPlatformWriter(secondGlued)
			}
			if !testCase.pending {
				writeGoldenLines(factory)
			}
			checkGluedLines(t, glued)
			checkGluedLines(t, secondGlued)
			checkEntries(t, entry, begin, time.Now())
			for i := range glued.lines {
				if unsafe.StringData(glued.lines[i].message) != unsafe.StringData(secondGlued.lines[i].message) {
					t.Errorf("line %d: the glued string was built for each receiver", i)
				}
			}
		})
	}
}

func TestPlatformEntryTrailingLineBreaks(t *testing.T) {
	writer := &entryWriter{}
	factory := newGoldenFactory(writer)
	if err := factory.Start(); err != nil {
		t.Fatal(err)
	}
	defer factory.Close()
	factory.Logger().Info("text\r\n\n")
	if message := writer.entries[0].Message; message != "text" {
		t.Fatalf("message %q", message)
	}
}

type discardEntryWriter struct{}

func (discardEntryWriter) WriteMessage(Level, string)  {}
func (discardEntryWriter) WriteLogEntry(PlatformEntry) {}

// With only receivers of objects the glued string is not built: building it allocates.
func TestPlatformEntryBuildsNoString(t *testing.T) {
	factory := newGoldenFactory(discardEntryWriter{})
	writers, ctx := factory.loadPlatformWriters(), goldenContext(true)
	allocations := testing.AllocsPerRun(100, func() {
		factory.writePlatform(writers, ctx, LevelInfo, "dns", "text", time.Now())
	})
	if allocations != 0 {
		t.Fatalf("%v allocations per line", allocations)
	}
}
