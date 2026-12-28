# SPEC: 194 — CLASH_API_DELAY_CORE_CONTEXT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: the Clash API delay test ignores the `certificate` section |
| Status | I (implemented) — package tests and a loopback stand on both lines; not checked on a device. Released in `v1.14.10-lx.59` |
| Source | [issue #96](https://github.com/Leadaxe/sing-box-lx/issues/96) (Grey0808, with a fix branch and tests), 2026-12-21. Taken by the owner's decision of 2026-12-21; a task of its own by the owner's word of 2026-12-21 |

## Problem

A root certificate from the `certificate` section is trusted by the traffic and by
the groups' own checks, but not by the delay test of the Clash API:

| Route | Upstream with a trusted root in `certificate` |
|-------|-----------------------------------------------|
| `GET /proxies/{name}/delay` | 503 `An error occurred in the delay test` |
| `GET /group/{name}/delay`, `selector` | 200 `{}` |
| `GET /group/{name}/delay`, `urltest` | 200 `{}` |

A panel shows the node as dead. The handlers measure outside the core context: the
HTTP server has no `BaseContext`, so a request context carries none of the core's
values, and the single test starts from `context.Background()`. The HTTPS test then
finds neither the certificate store nor the NTP clock of the core.

## Fix

- The Clash API HTTP server gives its requests the core context (`BaseContext`).
  The group test already runs in the request context and now sees the store.
- The single test starts from the core context (`server.ctx`), not from the
  request: as upstream, it runs to its own timeout and records the history even
  if the panel has gone.

Without the `certificate` section the behavior is upstream's. The TLS check is
not weakened: a foreign root and a config without the section are refused as before.

Code: `experimental/clashapi/server.go` and `experimental/clashapi/proxies.go`, one
`// lx: SPEC 194` line each; guard `experimental/clashapi/delay_lx_test.go`, which runs
in `lx-ci`. Both lines, `lx` and `lx-1.15`.

## Acceptance

1. With a trusted root in `certificate`, all three routes return a delay.
2. With a foreign root and without the section, all three are refused as before.
3. The single test is stopped by its timeout and by the core, not by the client leaving.
   On 1.15 a client that leaves before the measurement has begun, while the node's tunnel is waited for, ends
   the wait; the history is not touched ([SPEC 015 §3.8](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md#38-a-measurement-of-one-node-waits-for-its-tunnel)).

## Next to it

The same defect in our command protocol is not a hotfix and is recorded in its own
tasks: the node test `URLTestOutbound` —
[015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md), the diagnostic fetch
`GetURLViaOutbound` — [058](../058-GET_URL_VIA_OUTBOUND/SPEC.md).

## Upstream

Removal condition: upstream itself gives the delay handlers the core context (a base
context of the server or of the test). On a merge check both markers; before removal
run `delay_lx_test.go`.
