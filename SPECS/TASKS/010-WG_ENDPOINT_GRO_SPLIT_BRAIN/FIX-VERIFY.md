# 010 — Verifying the fix (GRO split-brain) on hardware

> 🌐 Русская версия: **[FIX-VERIFY.ru.md](FIX-VERIFY.ru.md)**.

The fix from SPEC step 1 is applied. This `.aar` = **fix + probe** (the probe is kept
on purpose, so the run shows that the fix set `rxoffload=false`).

## What is in the fix

A gate behind `!android` (TX/GSO are not touched):
- `controlfns_linux.go`: `setsockopt(UDP_GRO)` is skipped on android.
- `features_linux.go`: `rxOffload` is not read on android → always `false`.

submodule `wg-gro-android-fix` @ `fb8d8d8` (clean fix) →
verify variant `wg-gro-android-fix-verify` @ `08947cc` (fix + probe getter).

## Artifact (verify)

| File | SDK | sha256 |
|------|-----|--------|
| `dist/lx-wg-gro-fix-verify/libbox-gro-fix-verify.aar` | 23 | `b454c35b08aa7ada6634a41278fa6caf281a7a5a64488231f757c4df48d3d098` |
| `dist/lx-wg-gro-fix-verify/libbox-legacy-gro-fix-verify.aar` | 21 | `6eacc5b2b6c2166d35531a58404964e3e61404a8d458b631958b55b680cbe2c1` |

Built from `lx-wg-gro-fix-verify` @ `9996dc0a`; submodule `08947cc` — confirmed
from the CI checkout log. The probe marker is compiled in.

## Run (the same as for the probe)

1. Embed the `.aar`, `core_logs_enabled=true`.
2. A WARP endpoint **without `detour`** (the same node where the download was dead).
3. Pass traffic, take the core log: `GET /logs?source=core&q=gro-probe`.
4. **Run a real download** (a dense flow) and compare with the previous run.

## Acceptance criterion

| Signal | Conclusion |
|---|---|
| `rxoffload4=false rxoffload6=false` (+ `dispatch=single`) | the fix took effect — GRO is off on android |
| **the download came alive** (comparable to `detour: direct`), upload is alive | **the fix is confirmed on hardware** |

If `rxoffload` became `false` **but the download is still dead** → GRO was not the only
cause; we open candidate no. 2 (a silent handover, `monitor.go`) — see `SPEC.md`.

## After confirmation

- the probe is removed (the endpoint.go Errorf line + the OffloadState getter) — it is temporary.
- the clean fix goes into `lx` on merge: submodule `wg-gro-android-fix` (`fb8d8d8`),
  main — a pin bump without the probe.
- the temporary branches (`*-verify`, `gro-probe-010`, `lx-gro-probe-010`) are deleted.
