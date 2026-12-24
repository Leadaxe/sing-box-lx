# SPEC: 071 — WG_BIND_DIAL_PAUSE_DEADLOCK → absorbed by task 072

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) |
| Status | C (complete) — shipped in `v1.14.0-lx.27-rc.2`; merged into [SPEC 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) on 2026-08-18, further changes go there |

> **The 1.15 line since 2026-12-24** (WireGuard is `sing-wireguard`, Tailscale is `sing-tailscale`: [SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). The dial of a detour socket is bounded by `C.TCPTimeout` in [`link_detour_lx.go`](../../../transport/wireguard/link_detour_lx.go).

This task is merged into [072-WG_DETOUR_LIFECYCLE_FREEZE](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md),
the single owner of the family of field failures in the WG endpoint lifecycle
(owner's decision 2026-08-18, see [HISTORY](../072-WG_DETOUR_LIFECYCLE_FREEZE/HISTORY.md)).

The bounded dial in `ClientBind.connect()`
(`transport/wireguard/client_bind.go`, the `// lx: SPEC 071` marker) is in force. The detached
dispatch of pause events is removed: upstream `cc022098f` runs the handler in a goroutine
itself. The field dump of 2026-08-17 showed two holes that made the dial
bound ineffective (the [SPEC 050](../050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) watchdog being removed when the raise failed, without breaking the pipe;
a 15-second deadline cutting a live stream through the request ctx) — they are closed
by mechanisms 3–4 of [task 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md). Current state, verification and removal
conditions are in SPEC.md of [task 072](../072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md). The full original text is in the git history of this
file.
