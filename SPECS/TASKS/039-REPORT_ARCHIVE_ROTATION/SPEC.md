# SPEC: 039 — REPORT_ARCHIVE_ROTATION

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — an upstream bug, fixed on our side |
| Status | C (complete) |
| Branch | `lx` |
| Related | [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (OOM reports as an analysis tool) |

Before this task the report archives — `files/oom_reports` and `files/crash_reports` — grew
without limit: every event created a new folder, old ones were never deleted.
A single recurring failure took another ~750 KB of the user's disk each time it fired.

A measurement on a device (OPPO CPH2411, 2026-07-27):

```
575 reports, 427 MB in files/oom_reports    ← over 19 days (2026-06-27 .. 07-15)
 10 reports, 2.4 MB in files/crash_reports
```

The peak is 94 reports in a single day (6 July). Not one was deleted.

The fix: before a new report is written, the archive is trimmed to the last `N` folders and `M` MB.
Shipped in `v1.14.0-lx.17-rc.2`.

## 1. Cause

`WriteReport` (OOM) and `archiveCrashReport` (crash) are built the same way: create a directory,
get a free name through `nextAvailableReportPath`, write. There is no step to delete the old ones
in either path.

A report is heavy: an OOM snapshot carries two pprof profiles (`heap.pb`, `allocs.pb` — ~580 KB each),
`goroutine.pb`, `block.pb`, `go.log` and a copy of the config (~105 KB). So on a regular failure the archive grew to 427 MB in 19 days.

Upstream can export reports (`CreateZipArchive`, age encryption) and leaves deletion to the
client. The client cleans only what it exported; nobody deletes the rest.

## 2. The fix

`pruneReports(dir, keepCount, keepBytes)` in `experimental/libbox/report_prune_lx.go` is shared
by all paths, so one function covers the OOM, crash and power report (`power_reports`)
archives. It is called **before** a new report appears:

| How a report gets into the archive | Where the trim is |
|---|---|
| The OOM draft of the previous session: `Recorder.Start` on every start of the command server, `PromoteOOMDraft` from the app | `acceptOOMDraftInto` — the draft is accepted but not moved yet |
| A manual OOM report: `Recorder.WriteReport` | the owner callback of `OOMRecorderOptions`, called on the archive directory |
| A crash report | `archiveCrashReport` |
| A power report: closing the recorder moves its only draft | `PowerReportOptions`, at the start of the recorder |

A draft that is not accepted (no pressure events, another app version) leaves the archive alone.

The limits are the same for each of the three archives (constants in the same place):

| Limit | Value | Meaning |
|---|---|---|
| `maxReportCount` | 32 | usually fires first: 32 × ~750 KB ≈ 24 MB |
| `maxReportBytes` | 64 MB | insurance against several abnormally large reports |

Both apply; deletion goes on until both conditions are met at once. The trim is to
`keepCount-1`, so that after the new report is written the archive holds exactly `keepCount`,
not `keepCount+1` every time.

### Deletion order — by mtime, not by name

The report names look sortable (`2006-01-02T15-04-05`), but on a collision
`nextAvailableReportPath` adds a suffix `-1..-1000`, and lexicographic order
breaks: `…-05-2` sorts after `…-05-10`. Sorting by name would delete the wrong
folders. So the order is by modification time; folders with an unreadable mtime are treated as
the oldest and are deleted first.

### Best-effort

The rotation runs on the crash/OOM write path, that is, in an already degraded process.
It skips any error (an unreadable directory, a deletion refusal) and does not return it, so
that a failed trim does not prevent the new report from being written.
A missing directory is a no-op: the trim is called before the first write too.

Files that are not directories are not touched and do not count toward the budget — a foreign
file can sit in the reports directory.

## 3. Upstream touch zone

The function itself lives in our `experimental/libbox/report_prune_lx.go` (`pruneReports`, `reportDirSize`, the limit constants;
the same build constraint as `report.go`). The files below are **upstream**, the insertions are marked `// lx: SPEC 039`. The recorders themselves (`service/oomkiller`, `service/powerreport`) are untouched:

| File | Insertion |
|---|---|
| `experimental/libbox/oom_report.go` | `acceptOOMDraftInto` and its two uses (`OOMRecorderOptions`, `PromoteOOMDraftAt`), the trim in the owner callback |
| `experimental/libbox/power_report.go` | one call line in `PowerReportOptions` |
| `experimental/libbox/log.go` | one call line in `archiveCrashReport` |

The report-writing logic, the format, the names and the export outward are unchanged — only
deletion of old ones was added.

**Removal condition:** upstream introduces its own rotation of the report archives (any of the three). Then
our call and the function are deleted, and the limits are taken from upstream. Until then we keep the fix —
see the register in [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md).

## 4. Acceptance criteria

- [x] The rotation is called on the OOM paths (a draft moved by the recorder and by the app, a manual
      report), the crash path and the power report path; the wiring, except crash, is held by
      `report_rotation_wiring_lx_test.go`.
- [x] The two limits are independent: exceeding either deletes old reports.
- [x] The deletion order is by mtime; a regression test catches sorting by name
      on suffixed names (`…-05-2` is newer than `…-05-10`).
- [x] Foreign files in the directory are not deleted and not counted in the budget.
- [x] A missing directory is a no-op, the directory is not created.
- [x] `go build ./...` and `-tags with_lx_command`, `gofmt -l` — green.
- [x] Field check: after release, make sure the archive on the device stays
      within the limit (575 reports had accumulated there before the fix) — not run; in the field since `v1.14.0-lx.17-rc.2` without complaints, dropped by the owner 2026-09-24

## 5. What remains

The fix does not delete an already accumulated archive (427 MB on the measured device) at once:
the trim fires only when the next report is written, and the OOM events there stopped on 15 July.
The archive will be cleaned at the first new report; earlier — only manually or from the client.
