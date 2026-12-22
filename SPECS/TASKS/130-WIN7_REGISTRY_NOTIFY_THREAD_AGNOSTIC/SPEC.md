# SPEC: 130 — WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) (removal condition)

| Field | Value |
|------|----------|
| Type | B (bug) — an upstream sing-tun defect `bca4bf0`, came with the v1.14.3 sync (lx.14) |
| Status | D (done) — released in `v1.14.3-lx.16`; a patch in the fork `submodules/sing-tun`, cross-build windows/386 and amd64; the check on Win7 is up to the reporter of [issue #38](https://github.com/Leadaxe/sing-box-lx/issues/38); closed by the owner 2026-11-14. The patch was removed by sync [166](../051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26, the owner's decision): upstream sing-tun `0f4b046` deleted the registry watcher together with DNS server tracking, the fork's `monitor_windows.go` equals upstream's |

The `windows-7` build with `v1.14.3-lx.14` and `lx.15` does not start on Windows 7:

```
FATAL start service: initialize network: watch registry key
SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces: The parameter is incorrect.
```

## 1. Cause

Upstream sing-tun `bca4bf0` ("Detect DNS server changes in default interface
monitor") added to `monitor_windows.go` a watcher on the keys
`Tcpip{,6}\Parameters\Interfaces` via `RegNotifyChangeKeyValue` with the filter
`REG_NOTIFY_THREAD_AGNOSTIC`. The flag appeared in Windows 8; Windows 7 answers it with
`ERROR_INVALID_PARAMETER`. The registration error is fatal for
`NetworkUpdateMonitor.Start`, and the core does not start.

Upstream keeps this code in `dev` too as of 2026-10-12. Win7 is a regular target of our
release (`lx-release.yml`, the `windows-7` leg on a patched Go).

## 2. Fix

`submodules/sing-tun/monitor_windows.go`, the `// lx: SPEC 130` blocks:

1. The registration tries the filter with `REG_NOTIFY_THREAD_AGNOSTIC`; on
   `ERROR_INVALID_PARAMETER` it drops the flag and retries. The watcher
   remembers the decision, and later re-registrations go without the flag.
2. Without the flag the notification is canceled when the registering thread dies. So
   all registrations (the initial ones and the re-registration after an event) are done in
   the loop's goroutine, pinned by `runtime.LockOSThread()` for the whole lifetime of
   the watcher; an initial registration error is returned to the caller through a
   channel with the same text: `watch registry key <path>: …`.

On Windows 8+ the flag is accepted on the first try. The behavior differs from
upstream in one thing: the registration happens on a dedicated thread.

## 3. Removal condition

The patch is removed when upstream sing-tun stops requiring `REG_NOTIFY_THREAD_AGNOSTIC` (a fallback
or dropping the flag) or drops Windows 7 support in sing-box builds
together with us. On a submodule merge: a conflict in `monitor_windows.go` = check the
registration against this section.

## 4. Verification

- `GOOS=windows GOARCH=386 go vet .` and `GOOS=windows GOARCH=amd64 go build ./...`
  in the submodule — green.
- Live: the `windows-7` build of the next tag on the reporter's machine starts,
  with no `watch registry key` in the log.
