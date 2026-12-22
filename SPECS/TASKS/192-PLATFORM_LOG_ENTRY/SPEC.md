# SPEC: 192 — PLATFORM_LOG_ENTRY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) |
| Status | I (implemented) — in `lx` and `lx-1.15`, released in `v1.14.10-lx.58` and `v1.15.0-lx.1-rc.7`; covered by the tests of [Acceptance](#acceptance). Not checked in L×Box and the launcher: neither reads the fields yet. The lines differ, see [The line 1.14](#the-line-114) |
| Source | [issue #94](https://github.com/Leadaxe/sing-box-lx/issues/94) (cyannuk): a program that embeds the core gets log lines with terminal colour codes and with the seconds since the core started in place of the clock. The owner's decisions of 2026-12-20 are in [Decisions](#decisions) |

## Contents

- [Problem](#problem)
- [Behaviour](#behaviour)
- [Cost of a merge](#cost-of-a-merge)
- [Not covered](#not-covered)
- [Decisions](#decisions)
- [Acceptance](#acceptance)
- [Related](#related)

## Problem

A program that has the core inside it gives the core a log receiver
(`PlatformWriter`): an object the core calls with every log line. L×Box and the
`lxd` daemon do so through the shared layer in `daemon`, a third-party Go program
does it directly, in `box.Options.PlatformLogWriter`.

The receiver gets one ready string, and its form is fixed in the core; the `log`
section of the config does not apply to it:

```
\x1b[36mINFO\x1b[0m[0012] [\x1b[38;5;119m2817463920\x1b[0m 32ms] outbound/vless[proxy-1]: connected to example.com:443
```

| What is wrong | Who is hit |
|---|---|
| Terminal colour codes in the text | everyone with a receiver; L×Box and the launcher cut them out on their side |
| The time is the seconds since the core started; the moment of the event is not passed at all | L×Box, the launcher through `lxd`, a third-party program: their log has no clock. The tail of the log the daemon keeps comes to a client at once, so the client cannot restore the time by the moment of arrival |
| The level, the source and the connection number are glued into the text | a client that filters or groups the log parses the text |

## Behaviour

### What the core knows about a log line

| Field | What it is | Example |
|---|---|---|
| time | the moment the core wrote the line, wall clock | `2026-12-20 14:32:07.412` |
| since core start | the time from the start of the core to the event; the `[0012]` of the glued string | `12.412 s` |
| level | `panic`, `fatal`, `error`, `warn`, `info`, `debug`, `trace` | `info` |
| tag | the part of the core that wrote the line; empty for a line without one | `outbound/vless[proxy-1]`, `dns`, `router` |
| connection number | only for a line that belongs to a connection, otherwise 0 | `2817463920` |
| connection start | the moment that connection began; the "how long it lasts" of the glued string is counted from it | `14:32:07.380` |
| message | the text itself: no colour codes, no prefixes, no line break at the end | `connected to example.com:443` |

### A receiver that asks for the object gets the object

- A receiver may have one more method beside `WriteMessage`: it takes a log line
  as an object with the seven fields above. The core checks for the method on every
  receiver by itself.
- A receiver with the method gets every line through it and gets no call of
  `WriteMessage` for that line. A receiver without the method gets the glued
  string through `WriteMessage`, byte for byte as upstream builds it.
- Each receiver is served by what it has itself: the order in which receivers
  were given to the core, their number and the moment a receiver was attached
  (`AttachPlatformWriter`) change nothing for the others.
- The glued string is built only when at least one receiver without the method
  is there, and once per line, not per receiver. A core whose receivers all take
  the object does not build it.
- The object gives no form of time and no colours: the one who shows the log
  chooses them. Nothing is added to the config.

### Clients behind the shared layer (`daemon`: L×Box, `lxd`)

The shared layer is one receiver for all its subscribers. It takes, keeps and
sends objects only; there is no glued form and nothing to ask for.

| | Before the change | After it |
|---|---|---|
| The request of `SubscribeLog` | empty | empty |
| `Log.Message.level` | the level | the level |
| `Log.Message.message` | the glued string with colour codes | the message alone, no codes and no prefixes |
| New fields of `Log.Message`: time, time since core start, tag, connection number, connection start | — | filled |

- The tail of the log kept by the daemon comes the same way, each line with its
  own time.
- The new fields take the numbers the fork uses for its own fields in upstream
  messages (100 and up), so that they do not meet a field upstream adds later.
  The time fields carry their unit in the name.
- libbox: `LogEntry` gets the same fields, there is no option to set.
- The power and the out-of-memory reports of libbox are text files: their lines
  are built from the objects when a report is written, in the same form as before the change.
- `sing-box api logs` prints what it printed before the change: it builds the line from the
  object.
- A line that did not come through the log of the core — the error of a failed
  start, a line the application itself wrote through libbox — has the text, the
  level and the time of the moment it was written; the tag, the connection and
  the time since core start are empty.

### The line 1.14

The line 1.14 keeps both forms: a subscriber asks for the object with the flag
`structured` = 100 of the request of `SubscribeLog`, in libbox with the option
`CommandClientOptions.StructuredLog`; without it the glued string comes. A
client that sends the flag works with both lines: 1.15 ignores it and always
sends the object.

### How to connect

A Go program with the core inside gives its receiver to `box.New`. The method
`WriteLogEntry` is the request for the object, there is no other switch:

```go
type appLog struct{}

// WriteMessage is required by log.PlatformWriter. It is not called for a receiver
// that has WriteLogEntry.
func (appLog) WriteMessage(level log.Level, message string) {}

func (appLog) WriteLogEntry(entry log.PlatformEntry) {
	fmt.Println(
		entry.Time.Format("15:04:05.000"),
		log.FormatLevel(entry.Level),
		entry.Tag,
		entry.Message,
	)
}

instance, err := box.New(box.Options{
	Context:           ctx,
	Options:           options,
	PlatformLogWriter: appLog{},
})
```

A receiver for a core that already exists: `instance.LogFactory().AttachPlatformWriter(appLog{})`.

A client of the daemon (the launcher, any gRPC client) subscribes as before and
reads the fields:

```go
stream, err := client.SubscribeLog(ctx, &emptypb.Empty{})
if err != nil {
	return err
}
for {
	update, err := stream.Recv()
	if err != nil {
		return err
	}
	if update.Reset_ {
		clearLog()
	}
	for _, line := range update.Messages {
		if line.TimeUnixMilli == 0 {
			showGlued(line.Message) // an older core
			continue
		}
		show(time.UnixMilli(line.TimeUnixMilli), line.Level, line.Tag, line.Message)
	}
}
```

L×Box gets the same in the `LogEntry` of the command client:

```kotlin
fun show(entry: LogEntry) {
    if (entry.timeUnixMilli == 0L) {
        showGlued(entry.message) // an older core
        return
    }
    val time = Instant.ofEpochMilli(entry.timeUnixMilli)
    addRow(time, entry.level, entry.tag, entry.connectionID, entry.message)
}
```

### Names in the code

| Where | Name |
|---|---|
| The optional method of a receiver | `WriteLogEntry(entry log.PlatformEntry)`, the interface `log.PlatformEntryWriter` |
| The object | `log.PlatformEntry`: `Time`, `SinceStart`, `Level`, `Tag`, `ConnectionID`, `ConnectionStart`, `Message`; its method `GluedMessage()` builds the string a receiver without the method gets |
| `Log.Message` | `timeUnixMilli` = 100, `tag` = 101, `connectionID` = 102, `connectionStartUnixMilli` = 103, `sinceStartMilli` = 104 |
| libbox | `LogEntry`: `TimeUnixMilli`, `Tag`, `ConnectionID`, `ConnectionStartUnixMilli`, `SinceStartMilli` |

### A client and a core of different versions

| Client | Core | What the client gets |
|---|---|---|
| reads the object | 1.15 with this change | the object |
| reads the object | older | the glued string, the time field is 0 — by the zero time the client sees that the object did not come and shows the line as one string |
| does not know the object | 1.15 with this change | the level and the message alone: no time, no source, no colours — until the client is updated |

The core comes first, the new versions of L×Box and the launcher after it.

## Cost of a merge

Upstream files with `// lx:` edits: `log/observable.go` (one block in `output`),
`daemon/started_service.go` (the types of the log subscriber, `SubscribeLog`,
`WriteMessage`, `SavedLog`), `daemon/log_ring.go` (the type of an element),
`daemon/started_service.proto` (the fields; `*.pb.go` is
regenerated), `experimental/libbox/command_client.go` (the fields of `LogEntry`, one
call), `cmd/sing-box/cmd_api_logs.go` (the printed line).
The rest is in `*_lx.go`.

## Not covered

- The log file and the console: their form is set by the `log` section of the
  config, as before.
- The log stream of the Clash API and the internal subscription to the log
  (`Subscribe`): unchanged.
- L×Box and the launcher showing the log from the fields: a separate change in
  each of them, after the core.

## Decisions

The owner, 2026-12-20:

- "получается решение которое нам не решает вопроы" — the change of the author
  as it stood (two optional methods on the receiver: colours off and a format of
  time, both read once from the first receiver) helps only a program that embeds
  the core directly; our clients go through the shared layer and would get
  nothing.
- On "the form is chosen by the first receiver": "это тоже не правильно" — each
  receiver gets its own.
- "чистый текст только тому кто попросил" — the shared layer does not switch
  everyone to plain text. Holds on the line 1.14; on 1.15 replaced by the last
  two decisions below.
- "думаю что цвет/время/сообщение все можно объектом давать" — the object in
  place of a string in a requested format; the tag is a field of its own.
- "да нужно" — to the question whether the object needs the seconds since the
  start of the core, the `[0012]` of the glued string.
- "если это наша прослойка и наши потребители то пусть тексты не регистрирует и
  не хранит — только объекты" — the shared layer keeps no ready strings.
- On the glued string for clients that do not ask: "они должны будут в новых
  версиях переписать журналы, а не пользоваться старым. старый я предлагаю
  закрыть"; on the order and the line: "сначала ядро, потом новые клиенты. Делай
  все в 1.15,  1.14 не делай", "да 1.14 пусть хранит 2 копии".

Rejected: a format of time passed to the core as a string and glued into the
text — the client then cannot show the time in its own form and zone, and a
second client with another format needs a second string.

The idea and a part of the code are the author's; he is the co-author of the
commit.

## Acceptance

1. The author's case: a Go program without the shared layer gives `box.New` a
   receiver with the new method and gets the level, the time, the tag, the
   connection number and the message as separate values; the message has no
   colour codes.
2. A receiver without the method, alone and next to a receiver with it, gets
   strings equal byte for byte to those of the code before the change; the
   reverse order of the two and a late `AttachPlatformWriter` give the same.
3. With only receivers that take the object the glued string is not built.
4. `SubscribeLog`: the fields filled, `message` without codes and prefixes; the
   same for the saved tail, each line with its own time.
5. Several subscribers at once, under load: each gets every line as an object.
6. libbox: `LogEntry` has the fields; with an older core it has the string and a
   zero time. `sing-box api logs` prints the same line as before the change.
7. Tests of the `log` package and of the log path of `daemon` under `-race`; the
   `log` package is in the list of `lx-ci`.
8. Both lines: `lx` and `lx-1.15`.

## Related

- [issue #94](https://github.com/Leadaxe/sing-box-lx/issues/94) — the request
  and the author's change.
- [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md) — the daemon API
  the log stream belongs to.
