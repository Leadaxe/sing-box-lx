# SPEC: 207 — AWG_CHECK_AT_BUILD

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — ours: `sing-box check` passed AmneziaWG parameters the start of the core refused |
| Status | I (implemented) — on `lx`, not released; package tests and `sing-box check` of a built core. The 1.15 line has had it since `v1.15.0-lx.1-rc.12`, in its own AmneziaWG layer |
| Source | the launcher's check of the core, 2026-12-25 |
| Related | [008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) (sizes, checked at load before) |

## Problem

The templates `i1`–`i5` and the overlap of `h1`–`h4` were read only by the device, at the start. So a
subscription with one bad server, for example with the counter `<c>` of old AmneziaWG versions in `i3`:

| Step | Before |
|------|--------|
| `sing-box check` | passes |
| start of the core | fails as a whole: `failed to parse I3: unknown tag <c>`, no VPN at all |
| the same with `lx.wg.idle.lazy_build` | the core starts, the node fails at the first connection |

An app that checks nodes before it puts them into the config could not find the bad one.
A `private_key`, `public_key` or `pre_shared_key` of a wrong length behaved the same way.

## Fix

Everything the start of the device refuses is refused when the endpoint is built. `sing-box check` builds
endpoints, so it shows the error with the type and tag of the node and the name of the field:

```
initialize endpoint[0] wireguard[awg-bad]: amneziawg: failed to parse I3: unknown tag <c>
```

| What | Error |
|------|-------|
| `i1`–`i5`: an unknown or empty tag, a missing `>`, a bad argument | `amneziawg: failed to parse I3: …` |
| `i1`–`i5`: a line break inside | `amneziawg: i5 must not contain a line break` |
| `h1`–`h4` that overlap; an unset header stands at its WireGuard value | `amneziawg: failed to merge with device: headers must not overlap: h1 and h4` |
| a key that is not 32 bytes | `parse public key for peer 0: …` |

- One parser. The check is `IpcSet` of the wireguard-go fork on a bare device (`device.CheckObfuscation`):
  no socket, no tun, no goroutines. The check and the start cannot disagree.
- A lazy endpoint is checked too: its device is built later, its parameters are read at once.
- The line break: the parameters go to the device as lines `key=value`, and what followed a break became
  a line of its own.

A config with such a node still does not load, as before; now it is known which node and why, before the
start. No config that worked stops working.

Code: `checkAWGLines` in `transport/wireguard/device_awg.go`, `transport/wireguard/endpoint_check_lx.go`,
one `// lx: SPEC 207` insertion in `NewEndpoint`; in the fork `device/check_obfuscation_lx.go`.

## Check

- `TestNewEndpointChecksDeviceConfig`: every row of the table on an ordinary and on a lazy endpoint.
- `TestCheckObfuscation` in the fork.
- `sing-box check` of a built core on a config with `<c>` in `i3`, ordinary and lazy: exit code 1 and the
  text above; without `<c>` — 0.
