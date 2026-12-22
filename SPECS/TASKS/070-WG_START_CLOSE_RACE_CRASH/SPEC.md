# SPEC: 070 — WG_START_CLOSE_RACE_CRASH → absorbed by task 072

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) |
| Status | C (complete) — shipped in `v1.14.0-lx.27-rc.2`; merged into [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) on 2026-08-18, further changes go there |

This task is merged into [072-WG_DETOUR_LIFECYCLE_FREEZE](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md),
the single owner of the family of field failures in the WG endpoint lifecycle
(owner's decision 2026-08-18, see [HISTORY](../072-WG_DETOUR_LIFECYCLE_FREEZE/HISTORY.md)).

The mechanism is in force: `Start(stage)` under `resumeMu` with the `closing` gate
(`protocol/wireguard/endpoint.go`, the `// lx: SPEC 070` marker). The idempotence of
`Box.Close` is upstream's own since `Scope.Close`; our CAS in `box.go` is gone. Current state,
verification and removal conditions are in SPEC.md of [task 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md). The full original text is
in the git history of this file.
