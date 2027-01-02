# SPEC: 202 — STATUS_TRAFFIC_AFTER_RESTART

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: the speed in the status stream is negative after a restart of the core |
| Status | I (implemented) — in releases since `v1.14.10-lx.60` and `v1.15.0-lx.1-rc.9`; package test on both lines, not checked on a device |
| Source | Check of the reference documents against the code, 2026-12-22; there were no reports from users. Taken by the AI PM's decision of 2026-12-22, under the owner's rule of the same day for bugs that get in people's way |

## Problem

`SubscribeStatus` sends the traffic totals of the core and the speed, which is the
difference of two totals in a row. A client keeps the stream open across a restart or a
config reload. The totals of the new core start from zero, the previous total stays from
the old one:

| Between two frames | Upstream | Expected |
|--------------------|----------|----------|
| The core stopped, the old total was 400 bytes | speed −400 | 0 |
| The core was replaced, the new one has carried 100 bytes | −300 | 100 |
| The core was replaced, the new one has carried 1000 bytes | 600 | 1000 |

An app that shows the speed from this stream shows a negative number for one frame, the
larger the more traffic the old core had carried.

## Fix

The stream remembers which core the previous totals belong to. When the core is another
one, or there is none, the difference is counted from zero. Within one core the totals
only grow, so a speed below zero is not possible.

The first frame of a stream carries zero speed, as in upstream.

Code: `daemon/status_traffic_lx.go` (the totals together with the core they were read
from) and two `// lx: SPEC 202` insertions in `SubscribeStatus`
(`daemon/started_service.go`); guard `daemon/status_traffic_lx_test.go`, run in `lx-ci`.
Both lines, `lx` and `lx-1.15`. The format of the answer does not change.

## Acceptance

1. The three rows of the table: the expected column.
2. A core started after a pause: the first frame with it carries the traffic it has
   carried since its start.
3. The same core in two frames in a row: the difference of its totals, as before.
4. The guard is red without the insertions and green with them.

## Upstream

Removal condition: upstream itself counts the speed after a restart from zero of the new
core. On a merge check `SubscribeStatus`; before removal run `status_traffic_lx_test.go`.
