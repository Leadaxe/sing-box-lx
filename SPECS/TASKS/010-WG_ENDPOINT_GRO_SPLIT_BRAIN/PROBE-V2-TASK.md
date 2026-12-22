# 010 — Task for the core team: probe v2 (output to the core log, not stderr)

> 🌐 Русская версия: **[PROBE-V2-TASK.ru.md](PROBE-V2-TASK.ru.md)**.

**To:** the `sing-box-lx` team (an edit of the `wireguard-go` submodule + `transport/wireguard/endpoint.go`).
**From:** a run of probe v1 on a real device (LxBox, 2026-06-21).
**Why:** probe v1 on the test phone is **silent** — not because of a bug in the logic, but
because of the output channel. We need v2 with output to a channel that is visible on Android.

## Contents

- [UPDATE 2026-06-21 (after the v2 run): v2.1 is needed — `Errorf`, not `Verbosef`](#update-2026-06-21-after-the-v2-run-v21-is-needed--errorf-not-verbosef)
- [What happened on the device (facts of the run)](#what-happened-on-the-device-facts-of-the-run)
- [Root of the silence: Go stderr on this Android goes to `/dev/null`](#root-of-the-silence-go-stderr-on-this-android-goes-to-devnull)
- [What WORKS as a channel: the sing-box core log (PlatformInterface)](#what-works-as-a-channel-the-sing-box-core-log-platforminterface)
- [Task: probe v2](#task-probe-v2)
- [Build and handover (as with v1)](#build-and-handover-as-with-v1)
- [How to read the result (no changes to SPEC.md)](#how-to-read-the-result-no-changes-to-specmd)
- [Status of the LxBox side (ready, reusable)](#status-of-the-lxbox-side-ready-reusable)

---

## UPDATE 2026-06-21 (after the v2 run): v2.1 is needed — `Errorf`, not `Verbosef`

Probe **v2** (`endpoint.go:260-264`, `logger.Verbosef("LX-GRO-PROBE …")`) was run on
the same CPH2411/Android 15 — and is **silent again**. The cause was established on hardware
and is final:

**On Android the DEBUG level does not reach platform forwarding at all.** Facts of the run:
- `endpoint.go:228-229` `Verbosef` → `e.options.Logger.**Debug**(strings.ToLower(...))`.
- I raised the config `log.level` to `debug` (`PUT /config`, confirmed by
  `{"level":"debug"}`, the core brought the endpoint up again) → in the LxBox core log
  (`GET /logs?source=core`, 500 records) there are **zero `debug` records** — only
  `info`/`error`. That is, the whole DEBUG class is cut off in the libbox path before the observer,
  although `log/observable.go:140-141` looks like an unconditional
  `platformWriter.WriteMessage` (in the real .aar build debug does not pass anyway).
- Control: `endpoint/wireguard[…]: outbound connection` (this is **INFO**) arrives
  in batches; `error` records arrive. So the core-log channel is alive, and it is exactly the
  **level** that does not pass.
- Additionally: the format goes through `strings.ToLower` (`endpoint.go:229`) → the
  line would arrive as `lx-gro-probe …` (lower case) — keep that in mind when searching, but this is
  secondary: at DEBUG it is absent anyway.

**What to do (v2.1) — a minimal edit of `endpoint.go`:** raise the level of the
probe line from `Verbosef` (Debug) to **`Errorf`** (Error) — Error on Android
**is confirmed to reach** the core log. That is, lines 262-263:

```go
// before:
logger.Verbosef("LX-GRO-PROBE: GOOS=%s txOffload4=%v rxOffload4=%v txOffload6=%v rxOffload6=%v dispatch=%s",
    goos, tx4, rx4, tx6, rx6, dispatch)
// after (v2.1):
logger.Errorf("LX-GRO-PROBE: GOOS=%s txOffload4=%v rxOffload4=%v txOffload6=%v rxOffload6=%v dispatch=%s",
    goos, tx4, rx4, tx6, rx6, dispatch)
```

`Errorf` → `e.options.Logger.Error` (`endpoint.go:231-232`). NB: there is also
`strings.ToLower` there — the resulting line will be `lx-gro-probe: goos=…`; take it with
`q=gro-probe` (lowercase). This is a diagnostic probe, temporary — the Error level is acceptable for
it (the line is not there in production).

**What is NOT needed (checked in vain on the LxBox side):**
- Raising the config `log.level` — DEBUG does not pass on Android anyway.
- Bypassing the trace/DEBUG filter in `BoxService.writeDebugMessage` (LxBox Kotlin) — the line
  does not reach it, it is cut off earlier by the level.

The channel (core log) and the place of the log (after `IpcSet`, a cast of `*conn.StdNetBind`) from v2 are
**correct, do not touch**. Exactly one thing changes: `Verbosef` → `Errorf`.

---

## What happened on the device (facts of the run)

Probe v1 (`gro-probe.patch`, submodule branch `gro-probe-010` @ `21423f6`) was built,
embedded into LxBox, installed and run:

| Parameter | Value |
|---|---|
| Device | OnePlus **CPH2411**, **Android 15** (SDK 35), arm64-v8a, ColorOS |
| Build | release APK with the probe `.aar` (`libbox-gro-probe-010.aar`, sha `4006811a…`), vc 2714 |
| Profile | WARP endpoint **without `detour`** (`🔥⛈️ WARP (AWG 1.5)`, peer `162.159.192.6:854`, single-peer → `isConnect=true`) |
| What is confirmed | **`StdNetBind.Open` was called** — the endpoint came up, there was a handshake and traffic (`down_total` reached 5.8 MB; core log: `endpoint/wireguard[🔥⛈️ WARP (AWG 1.5)]: outbound connection to …`) |
| What did NOT work | **the `LX-GRO-PROBE` probe line did not appear anywhere** — not in logcat, not in `stderr.log`, not in the core/app logs |

The marker is in the binary (checked: `strings libbox.so | grep LX-GRO-PROBE` = 2 in
arm64). So the probe code is in the build, the path was executed — **the output itself is silent**.

---

## Root of the silence: Go stderr on this Android goes to `/dev/null`

Probe v1 writes through `fmt.Fprintf(os.Stderr, …)`. On the LxBox side, stderr is caught
through `Libbox.redirectStderr(File(filesDir, "stderr.log"))` (best-effort,
`BoxApplication.initializeLibbox`). On **CPH2411/ColorOS/Android 15** this redirect
in fact **does not fill the file**:

- `stderr.log` is **missing/empty** — the Debug API `GET /files/local?name=stderr.log`
  consistently returns `not_found` (it reads `getApplicationDocumentsDirectory()/stderr.log`
  = the same `filesDir` that redirectStderr writes to — the path is right, the file is simply not there).
- The probe is not in logcat either (Android by default sends an app's stdout/stderr
  to `/dev/null`; `setprop log.redirect-stdio true` is **forbidden** to non-root adb on
  ColorOS, `Failed to set property … See dmesg`).
- `run-as` is **forbidden** (a release APK is not debuggable → the sandbox is unavailable).
- There is **no** `redirectStderr failed` warning in logcat → the redirect does not fail loudly, but does
  not work either (dup2 onto a closed fd 2 is typical Android app behavior; a silent
  no-op).

Conclusion: **the stderr channel on the real target device is unsuitable for the probe.**
The instruction from `PROBE.md` ("`adb logcat | grep LX-GRO-PROBE`") assumed
"stderr → logcat", which is wrong on this OEM.

---

## What WORKS as a channel: the sing-box core log (PlatformInterface)

The only channel out of the core that **is confirmed to reach** the observer on the device
is the regular sing-box log. It is visible through the LxBox Debug API
`GET /logs?source=core` (live records `endpoint/wireguard[…]: outbound connection`,
`router: …` and the like were taken in real time).

In `wireguard-go` this channel is already wired next to the bind
(`transport/wireguard/endpoint.go`):

```go
// endpoint.go ~227
logger := &device.Logger{
    Verbosef: func(format string, args ...any) {
        e.options.Logger.Debug(fmt.Sprintf(strings.ToLower(format), args...))
    },
    Errorf:   func(format string, args ...any) {
        e.options.Logger.Error(fmt.Sprintf(strings.ToLower(format), args...))
    },
}
wgDevice := device.NewDevice(e.options.Context, deviceInput, bind, logger, e.options.Workers)
```

`device.Logger.Verbosef/Errorf` → `options.Logger.Debug/Error` → **core log → visible
in `/logs?source=core`.** This is the target channel for probe v2.

---

## Task: probe v2

The goal is the same as v1 (see `SPEC.md` step 0): **take `txOffload`/`rxOffload`/`dispatch`
for the WG endpoint socket on android**. Only the output transport changes.

**Requirement:** the probe line must go to `device.Logger` (→ core log), NOT to
`os.Stderr`.

The difficulty: `StdNetBind` is created in `endpoint.go` (the fork ~200-215) **earlier** than
`device.Logger` (~227), and the logger is not passed into the bind — that is why v1 took `os.Stderr`
(there is no logger at hand in `Open`). Options, the core team's choice (either is acceptable):

1. **Log on the `endpoint.go` side after `bind.Open`/after `NewDevice`.**
   `StdNetBind` already keeps `ipv4TxOffload/ipv4RxOffload/ipv6TxOffload/ipv6RxOffload`
   as fields (see the v1 patch — they are set in `Open`). Add a getter on the bind
   (e.g. `OffloadState() (tx4, rx4, tx6, rx6 bool)`) and right after the device is up
   call `logger.Verbosef("LX-GRO-PROBE: GOOS=%s tx=%v rx=%v dispatch=%s", …)`.
   Clean, does not pull the logger into the conn package.

2. **Pass a light log hook into `StdNetBind`.** A function field
   `OnProbe func(string)` on the bind, set from `endpoint.go` before `Open`; inside
   `Open` call it instead of `fmt.Fprintf(os.Stderr, …)`. The hook closes over
   `e.options.Logger.Debug`.

Keep the line format as in v1 (one line per v4/v6 socket), marker `LX-GRO-PROBE`,
fields `GOOS / txOffload / rxOffload / dispatch`. `dispatch` is `single` on android,
`split` on linux (the `groProbeDispatch()` logic from v1 is carried over unchanged).

**Level:** through `Verbosef` (→ `options.Logger.Debug`). On the device we will take
`GET /logs?source=core` — the debug level passes in the core log (checked: INFO/router
are visible; the LxBox core log does not cut debug on this channel when core_logs is on).

NB on the LxBox side: so that the debug lines definitely arrive, on the device we will turn on
`core_logs_enabled=true` (App Settings → Diagnostics) before the run — this is our
zone, it needs no separate action from the core.

**Do not touch:** the offload logic itself (`controlfns_linux.go` / `features_linux.go` /
`bind_std.go` dispatch). This is **only a measurement**, not a fix. The fix (gate
`UDP_GRO` behind `!android`) is a separate step after v2 gives the
`rxOffload` fact.

---

## Build and handover (as with v1)

```bash
# in the wireguard-go submodule: branch gro-probe-010, a new commit on top of 21423f6
# in the main repo: branch lx-gro-probe-010 bumps the submodule pin
gh workflow run lx-build.yml -f target=android-aar -f branch=lx-gro-probe-010
gh run download <run-id> -D dist/lx-gro-probe-010
```

Hand over the updated `libbox-gro-probe-010.aar` (+ update the sha in `PROBE.md`). The LxBox side
is ready: the APK wiring, the WARP-without-detour profile and the run playbook are already debugged — a repeat
run = embed the new `.aar`, rebuild the release APK, bring up the WARP endpoint, take
`GET /logs?source=core | grep LX-GRO-PROBE`.

---

## How to read the result (no changes to SPEC.md)

| core-log line | Conclusion | Next |
|---|---|---|
| `rxOffload=true` (+ `dispatch=single`) | GRO is set, not parsed — **root no. 1 confirmed** | fix: gate `UDP_GRO` behind `!android` |
| `rxOffload=false` | GRO does not activate — **root no. 1 is dead** | candidate no. 2 (a silent handover, `monitor.go`) |

---

## Status of the LxBox side (ready, reusable)

- The probe `.aar` goes into `app/android/app/libs/libbox.aar` (a backup of the real core
  `v1.13.13-lx.12` in `/tmp/libbox-real-lx12.aar.bak`). **Restore it before the release.**
- Build: `flutter build apk --release --split-per-abi --target-platform android-arm64`
  **directly** (NOT through `build-local-apk.sh` — its `fetch-libbox.sh` would wipe out the probe).
  The signature `CN=BoxVPN` → `adb install -r` goes on top without an uninstall; vc 2714 > 2702.
- The run through the Debug API (token, port — in LxBox `project_dev_endpoints`):
  `POST /action/start-vpn` → `POST /action/switch-node?tag=<WARP urlenc>` →
  traffic → `GET /logs?source=core&q=LX-GRO-PROBE`.
