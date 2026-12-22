# SPEC: 132 — LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) (narrowing of the self-check of [100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) §2.8 / [103](../103-LXD_WINDOWS_SERVICE/SPEC.md) §2.11)

| Field | Value |
|------|----------|
| Type | B (bug) — a false WARN with advice that cannot be followed on Linux ([issue #40](https://github.com/Leadaxe/sing-box-lx/issues/40)) |
| Status | D (done) — released in `v1.14.3-lx.21`; 2026-10-14, the owner's decision the same day; closed by the owner 2026-11-14 |

## 1. Defect

`sing-box run` as root on Linux printed at every start:

```
WARN lxd: running as root from /tmp/mnt/opkg_flash/entware/root/sing-box/sing-box (uid 0, mode 0775): /: owned by uid 0, mode 0777, must be root-owned and not group/world-writable — not the launchd service (ppid 4480, XPC_SERVICE_NAME ""), starting anyway; the service would refuse this binary: run `sing-box lxd --service=install` to reinstall from a root-owned copy (or --service=copy)
```

Source: Asus Merlin + Entware, lx.16; the same in lx.20. On Linux every statement of the line is false: there is no launchd;
there is no service that "would refuse": the strict branch requires a launchd label and is unreachable; `--service=install`
only prints a recipe, `--service=copy` is "macOS only". On Merlin `/` = `0777`, no path
passes the invariant, and the WARN cannot be removed.

## 2. The owner's decision

The self-check is needed where the service is installed by the core itself and executes a file at a path
chosen by the installer: macOS (LaunchDaemon, a copy in `/Library/PrivilegedHelperTools`) and Windows (an SCM service
under `LocalSystem`, a protected copy in `<ProgramFiles>\sing-box-lxd`). On the other
platforms (Linux, including OpenWrt, and other unix) there is no check: neither a refusal nor a WARN.

Rationale: on Linux `--service` prints a recipe ([SPEC 057](../057-LXD_MTLS_SERVICE/SPEC.md)), the path in the unit is chosen by the operator; there is no
installer error for the sake of which the §2.8 refusal exists, and a WARN whose advice cannot be followed protects nothing.

## 3. Implementation

- `platformSelfCheckEnv` for macOS — `lxd/selfcheck_darwin.go` (`with_lxd && darwin`), moved from
  `execsafe_unix.go` unchanged.
- `lxd/selfcheck_other.go` (`with_lxd && !darwin && !windows`) — an empty environment: not privileged →
  `evaluateSelfCheck` stays silent. Replaces the stub in `execsafe_other.go`.
- `lstatOwner` and the invariant (`checkRootOwnedChain`, `unixSelfCheckEnv`) stay on all unix: they
  are used by the copy and status on darwin, and the table `TestInvariantSelfCheck` runs the decision on Linux CI.
- `lxd --allow-unsafe-exec` outside macOS/Windows affects nothing (there is nothing to refuse).
- The test `TestSelfCheckOffOutsideServicePlatforms` (`selfcheck_other_test.go`): as root and with
  `allowUnsafe` — no INFO, no WARN, no error.

Upstream files are not touched.

## 4. Verification

- `go vet` of the packages `lxd` and `cmd/sing-box` under `LX_TAGS` for linux, darwin, windows; the tests
  `SelfCheck|Invariant` on darwin; the `lxd` test binary compiles for linux/arm64.
- A live check on Merlin is up to the reporter of issue #40 (no such line in the startup log).
