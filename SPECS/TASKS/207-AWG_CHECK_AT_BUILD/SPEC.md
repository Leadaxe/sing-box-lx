# SPEC: 207 — AWG_CHECK_AT_BUILD

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — ours: `sing-box check` passed AmneziaWG parameters the start of the core refused |
| Status | I (implemented) — in releases since `v1.14.11-lx.62`; package tests and `sing-box check` of a built core. The 1.15 line has had it since `v1.15.0-lx.1-rc.12`, in its own AmneziaWG layer |
| Source | the launcher's check of the core, 2026-12-25 |
| Related | [008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) (sizes, checked at load before) |

## Problem

The templates `i1`–`i5` and the overlap of `h1`–`h4` were read only by the device, at the start. So a
subscription with one bad server, for example with the pause `<wt 10>` of old AmneziaWG versions in `i3`:

| Step | Before |
|------|--------|
| `sing-box check` | passes |
| start of the core | fails as a whole: `failed to parse I3: unknown tag <wt>`, no VPN at all |
| the same with `lx.wg.idle.lazy_build` | the core starts, the node fails at the first connection |

An app that checks nodes before it puts them into the config could not find the bad one.
A `private_key`, `public_key` or `pre_shared_key` of a wrong length behaved the same way.

## Fix

Everything the start of the device refuses is found when the endpoint is built. `sing-box check` builds
endpoints, so it shows the error with the type and tag of the node and the name of the field:

```
initialize endpoint[0] wireguard[awg-bad]: amneziawg: failed to parse I3: unknown tag <wt>
```

| What | Error |
|------|-------|
| `i1`–`i5`: an unknown or empty tag, a missing `>`, a bad argument | `amneziawg: failed to parse I3: …` |
| `i1`–`i5`: a line break inside | `amneziawg: i5 must not contain a line break` |
| `h1`–`h4` that overlap; an unset header stands at its WireGuard value | `amneziawg: failed to merge with device: headers must not overlap: h1 and h4` |
| a key that is not 32 bytes | `parse public key for peer 0: …` |

- One parser. The check is `IpcSet` of the wireguard-go fork on a bare device (`device.CheckObfuscation`):
  no socket, no tun, no goroutines. The check and the start cannot disagree.
- The line break: the parameters go to the device as lines `key=value`, and what followed a break became
  a line of its own.

Whether the error stops the core depends on who asks and on the node, so that a core that started before
goes on starting, with one exception below:

| Who builds the config | Ordinary node | Lazy node (`lx.wg.idle.lazy_build`) |
|-----------------------|---------------|-------------------------------------|
| `sing-box check`, `CheckConfig` of libbox and of the daemon | refused | refused |
| a start, a reload by `SIGHUP` | refused, as before | one `WARN` at the start, the core runs |

```
WARN endpoint/wireguard[awg-bad]: the node does not work, its config is wrong: amneziawg: failed to parse I3: unknown tag <wt>
```

- Such a lazy node stays dead: every connection to it fails, as before, but no device is built for it. So it
  takes no slot of `lx.wg.idle.build_max`, puts no live node to sleep and logs nothing more.
- Lazy nodes exist only in a build with `with_lx_idle_suspend`, that is in the mobile AAR. In the desktop and
  router builds the key is ignored, every node is an ordinary one, and such a config did not start before either.

What stops working: a template of `i1`–`i5` with a line break followed by a valid `key=value`. Such a node
started before, the tail setting another parameter of the device; now it is refused, and a lazy one is dead.

Code: `checkAWGLines` in `transport/wireguard/device_awg.go`, `transport/wireguard/endpoint_check_lx.go`,
`// lx: SPEC 207` insertions in `NewEndpoint`; the mark of a check in `adapter/config_check_lx.go` and
`cmd/sing-box/cmd_check_lx.go`; in the fork `device/check_obfuscation_lx.go`.

## Check

- `TestNewEndpointChecksDeviceConfig`: every row of the first table on an ordinary and on a lazy endpoint, in a
  check and in a start.
- `TestLazyEndpointWithWrongConfig`: the start goes on with one warning; a dial fails without a device, a slot
  of the budget or a line in the log.
- `TestCheckContext`: which callers ask for a check and which for a start. `TestCheckObfuscation` in the fork.
- A built core with an unknown tag in `i3`. Lazy: `check` ends with code 1; `run` starts, another node carries traffic,
  a reload by `SIGHUP` passes. Ordinary: both end with code 1.
