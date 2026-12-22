# Plan

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

1. The walk of [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) with root and the daemon's user accepted; the check of a log file (§2.3).
2. A gate on the controller: the functions off now, one `WARN` per turn off, `/admin/info.path_problems`, the `503` text (§3).
3. `core.dir` (§4.6): `PrepareDaemonDirs` records instead of refusing, `EnterCoreDir` does not enter a folder that fails, apply, start, rollback and the boot check again and answer `503`.
4. `resources.dir` (§4.4), `tailscale.dir` (§4.3), the core's log (§4.1), the daemon's log (§4.2), DHCP leases (§4.7).
5. Tests: the folders made untrusted by mode without root, another owner under root.
6. `docs-lx/lxd-daemon(.ru).md`, statuses, the changelog.
7. The state directory (§4.8), waiting for start errors and the control address (§4.9, §4.10), the restart limits of the service templates (§4.11); the Taildrop folders of a non-root daemon by §2.1 ([181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §6).
