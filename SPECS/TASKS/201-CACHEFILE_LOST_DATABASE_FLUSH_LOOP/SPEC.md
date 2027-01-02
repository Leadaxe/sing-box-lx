# SPEC: 201 — CACHEFILE_LOST_DATABASE_FLUSH_LOOP

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream: a `cache-file` left without a database repeats the flush of delayed writes forever |
| Status | I (implemented) — in releases since `v1.15.0-lx.1-rc.9`. Checked: a unit test under `-race`, red before the fix (204 warnings in 1.2 s), green after; not run on a device |
| Source | found by reading during the code inspection of 2026-12-22, next to the fix of task [147](../147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md) ([HISTORY](HISTORY.md)) |
| Lines | 1.15 (`lx-1.15`) only: on 1.14 `cache-file` does not gather writes in a queue, this code is not there |
| Build tag | — (the `experimental/cachefile` core, always built) |

## 1. Problem

On the 1.15 line `cache-file` gathers the writes of the DNS cache and `rdrc` in a queue and flushes them in one batch. Since upstream `4814fd655` (it came into `lx-1.15` as `a86977b1d`) a batch that could not be written goes back into the queue.

If the `cache.db` database is corrupted, the core removes the file and creates a new one (`resetDB`). When the file cannot be removed or opened — no permission, the disk is full or read-only — the core logs the error `reset database` and stays without a database for the rest of its life. Nobody tries to open it again. After that:

- every flush gets `ErrDatabaseNotOpen`, logs `save cache: …` and puts all the writes back into the queue;
- the queue grows with every new name and has no limit;
- once the queue reaches `buffer_size` (1 MB by default), every DNS answer starts a flush: a copy of the whole queue and a line in the log.

It affects configs with `store_dns` or `store_rdrc`.

## 2. Behaviour

| Case | Before | Now |
|---|---|---|
| No database: corrupted and not created anew | the queue grows, the flush repeats without end | the flush drops the queue without a log line; the line `reset database` has already reported the error |
| The database is open, a write failed | the writes stay in the queue until the next flush | the same, as upstream |
| The database is corrupted and created anew | the writes stay in the queue and get into the new database | the same, as upstream |

DNS works without the database too: the answers are not saved to disk and do not survive a restart.

## 3. Implementation

- `experimental/cachefile/lost_database_lx.go` — `dropPendingWithoutDatabase` (a new file);
- `experimental/cachefile/pending.go` — the call at the start of `Flush` (`// lx: SPEC 201`), next to the check of task 147.

## 4. Removal condition

Upstream itself stops putting the writes back when there is no database, or tries to open it again. On every upstream merge look at `Flush` in `pending.go` and `resetDB` in `cache.go`; before removal run `TestLostDatabaseDropsPendingWrites` without the fix.

## 5. Acceptance

1. `TestLostDatabaseDropsPendingWrites`: the database is corrupted, in place of the file there is a directory that cannot be removed; the DNS and `rdrc` writes are dropped, there are no `save cache` lines.
2. `TestFailedFlushKeepsPendingWrites`: a write error with the database in place leaves the write in the queue.

Both are in `experimental/cachefile/lost_database_lx_test.go`; the package runs in lx-ci under `-race`.

## 6. Related

- [147](../147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md) — the same queue in an instance whose file was taken over by a newer one.
