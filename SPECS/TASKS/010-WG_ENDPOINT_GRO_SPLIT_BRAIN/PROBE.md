# 010 — Probe core for LxBox: measuring `rxOffload` on Android

> 🌐 Русская версия: **[PROBE.ru.md](PROBE.ru.md)**.

A test (NOT release) core with a temporary diagnostic log. The goal is one fact:
**does the Android core set `rxOffload` for the WG endpoint socket**. It decides
which of the two candidates to fix (see `SPEC.md`, step 0).

---

## What is in the core (probe v2.1)

> **Channel evolution:** v1 wrote to `os.Stderr` → on CPH2411/ColorOS it goes to
> `/dev/null` (silent). v2 moved to `device.Logger` → core log, but through `Verbosef`
> (DEBUG level) — and **DEBUG is cut off inside the libbox path on Android** (checked
> empirically: with `log.level=debug` the core log has zero debug records, INFO/Error go through).
> **v2.1 writes through `Errorf` (Error level), which does reach the core log on Android.**
> The full analysis is in `PROBE-V2-TASK.md`.

- `submodules/wireguard-go/conn/bind_std.go`: `StdNetBind.Open` no longer prints
  to stderr; instead there is an `OffloadState()` getter that returns `ipv4/ipv6 Tx/RxOffload` +
  `dispatch`. The offload logic is not touched.
- `transport/wireguard/endpoint.go`: right after `IpcSet` (the device is up, `bind.Open`
  has run) it logs a line through `logger.Errorf` (→ `options.Logger.Error` →
  core log). Only the no-detour path (`*conn.StdNetBind`); the detour path (`ClientBind`)
  has no offload and prints no line.

Line format (one line; the `Errorf` wrapper runs the format through `strings.ToLower`,
so the line arrives in **lower case**, the marker is `lx-gro-probe`):

```
lx-gro-probe: goos=android txoffload4=<bool> rxoffload4=<bool> txoffload6=<bool> rxoffload6=<bool> dispatch=<split|single>
```

- `rxoffload4`/`rxoffload6` — the main field: whether GRO got enabled on receive.
- `dispatch` — which RX branch the dispatcher takes: `single` = a single `ReadMsgUDP` without
  GRO parsing (the bug), `split` = parsing of coalesced messages.
- On Android we expect `goos=android` and `dispatch=single` always. The only question is
  `rxoffload*`.

---

## Ready artifact (built by CI)

The probe `.aar` is built through on-demand CI (`gh workflow run lx-build.yml
-f target=android-aar -f branch=lx-gro-probe-010`) and lies in the local tree:

| File | SDK | sha256 (v2.1) |
|------|-----|--------|
| `dist/lx-gro-probe-010/libbox-gro-probe-010.aar` | 23 (main) | `9f609cac40782065bcc0d3c9ebde6f6ad969246a177b010c4bb13cff61cd2ad1` |
| `dist/lx-gro-probe-010/libbox-legacy-gro-probe-010.aar` | 21 (legacy) | `432d3e0a6f8200214b3c99a486ee2d32872df18836b9cd93efa657763c9befcb` |

Built from `lx-gro-probe-010` @ `6177c6b2` (v2.1, `Errorf`) — confirmed from the CI
checkout log. The `LX-GRO-PROBE` marker is compiled into `libbox.so`.
Put the `.aar` into the app's `app/libs/`, build a debug APK — and go on to the run.

## Where the probe comes from

- **submodule** `wireguard-go`: branch `gro-probe-010`, commit `21423f6` (the probe log in
  `conn/bind_std.go`). The base lx pin is `27290b6`.
- **main repo**: branch `lx-gro-probe-010` bumps the submodule pin to the probe commit. `lx`
  is not touched (on it there is only the CI file `lx-build.yml`).
- The bare probe diff is next to it: `gro-probe.patch`.

Rebuild at any time:
```bash
gh workflow run lx-build.yml -f target=android-aar -f branch=lx-gro-probe-010
gh run download <run-id> -D dist/lx-gro-probe-010
```

## How to run (the LxBox team)

1. Put the ready `.aar` (see above) into the app build.
2. Turn on the core log: **App Settings → Diagnostics → `core_logs_enabled=true`**.
   (Do NOT change the `log.level` — the probe goes through Error, and Error reaches the core log
   on Android regardless of `log.level`.)
3. Bring up a profile with a **WG endpoint without `detour`** (the very config where the download
   is dead).
4. Start the tunnel, let traffic pass, take the core log through the Debug API
   (the line is in **lower case** — search by `gro-probe`):

   ```bash
   GET /logs?source=core&q=gro-probe
   ```

5. Copy the `lx-gro-probe: …` line and send it back to us.

> Note: the line is written once when the device comes up (tunnel start), after
> `IpcSet`. If the core log is empty — either the path went through `ClientBind` (check that the
> endpoint is **without** `detour`), or `core_logs_enabled` is not turned on.

---

## How to read the result

| core-log line | Conclusion | Next |
|---|---|---|
| `rxoffload4/6=true` (+ `dispatch=single`) | GRO is set but not parsed — **root no. 1 confirmed** | fix the submodule (gate `UDP_GRO` behind `!android`) |
| `rxoffload4/6=false` | GRO does not activate on this core — **root no. 1 is dead** | switch to candidate no. 2 (a silent handover, `monitor.go`) |

A bonus for a physical repro (optional): run on **stable Wi-Fi** and on
**cellular** — if the download is dead only on cellular / during switches, that favors
candidate no. 2 regardless of `rxOffload`.

---

## After the measurement

The probe is temporary. Remove from `bind_std.go`: the two `fmt.Fprintf(... "LX-GRO-PROBE" ...)`
lines, the function `groProbeDispatch()`, the `os` import (if it was added only for the
probe). This is a submodule edit — it must not get into the release core.
