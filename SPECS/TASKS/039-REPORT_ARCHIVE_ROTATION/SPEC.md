# SPEC: 039 — REPORT_ARCHIVE_ROTATION

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — an upstream bug, fixed on our side |
| Status | C (complete) |
| Branch | `lx` |
| Related | [[SPECS/TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT]] (OOM reports as an analysis tool) |

The upstream report archives — `files/oom_reports` and `files/crash_reports` — grow
**without limit**: every event creates a new folder, old ones are never deleted.
A single recurring failure eats the user's disk in batches of ~750 KB.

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
`goroutine.pb`, `block.pb`, `go.log` and a copy of the config (~105 KB). Hence the cost of growth: hundreds
of MB within weeks on a regular failure.

Upstream provides an export of reports outward (`CreateZipArchive`, age encryption), but
leaves deletion to the client, and the client cleans only what it exported. Everything not
exported lies there forever.

## 2. The fix

`pruneReports(dir, keepCount, keepBytes)` in `experimental/libbox/report.go` — the shared file
of both paths, so one function covers both OOM and crash. The call is inserted **before**
`nextAvailableReportPath` in both places.

The limits (constants in the same place):

| Limit | Value | Meaning |
|---|---|---|
| `maxReportCount` | 32 | usually fires first: 32 × ~750 KB ≈ 24 MB |
| `maxReportBytes` | 64 MB | insurance against several abnormally fat reports |

Both apply; deletion goes on until both conditions are met at once. The trim is to
`keepCount-1`, so that after the new report is written the archive holds exactly `keepCount`,
not `keepCount+1` every time.

### Deletion order — by mtime, NOT by name

The report names look sortable (`2006-01-02T15-04-05`), but on a collision
`nextAvailableReportPath` adds a suffix `-1..-1000`, and lexicographic order
breaks: `…-05-2` sorts **after** `…-05-10`. Sorting by name would delete the wrong
folders. So the order is by modification time; folders with an unreadable mtime are treated as
the oldest and are deleted first.

### Best-effort

The rotation runs on the crash/OOM write path, that is, in an already degraded process.
Any error (an unreadable directory, a deletion refusal) is skipped, not returned:
losing one report is better than losing the report the whole write was done for.
A missing directory is a no-op: the trim is called before the first write too.

Files that are not directories are not touched and do not count toward the budget — a foreign
file can sit in the reports directory.

## 3. Upstream touch zone

All three files are **pure upstream** (`98b2ecd7`, `4bccd6fa`, `53e87a7e`; there were no commits of ours
in them). So the insertions are marked `// lx:begin report-rotation` / `// lx:end`:

| File | Insertion |
|---|---|
| `experimental/libbox/report.go` | `pruneReports` + `reportDirSize` + the limit constants |
| `experimental/libbox/oom_report.go` | one call line in `WriteReport` |
| `experimental/libbox/log.go` | one call line in `archiveCrashReport` |

The report-writing logic, the format, the names and the export outward are unchanged — only
deletion of old ones was added.

**Removal condition:** upstream introduces its own rotation of the report archives (either one). Then
our call and the function are deleted, and the limits are taken from upstream. Until then we keep the fix —
see the register in [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md).

## 4. Acceptance criteria

- [x] The rotation is called on both paths — OOM and crash.
- [x] The two limits are independent: exceeding either deletes old reports.
- [x] The deletion order is by mtime; a regression test catches sorting by name
      on suffixed names (`…-05-2` is newer than `…-05-10`).
- [x] Foreign files in the directory are not deleted and not counted in the budget.
- [x] A missing directory is a no-op, the directory is not created.
- [x] `go build ./...` and `-tags with_lx_command`, `gofmt -l` — green.
- [x] Field check: after release, make sure the archive on the device stays
      within the limit (right now it has 575 reports accumulated before the fix) — not run; in the field with `v1.14.0-lx.17-rc.2` without complaints, dropped by the owner 2026-09-24

## 5. What remains

**The fix does not delete the accumulated 427 MB by itself** — the trim fires only when the next
report is written, and the OOM events on the device stopped on 15 July. The existing archive
will either be cleaned at the very first new report, or it has to be cleaned manually/from the client.
