# Tasks

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] The gate: entries, one `WARN` per turn off, `path_problems`, `503`.
- [x] `core.dir`: no refusal of the start, no `Chdir` into a folder that fails, `503` on apply, start, rollback, the reason of the boot in `/admin/status`, the core starts after the fix without a restart.
- [x] `resources.dir`: every route `503`, the kept copies untouched, a store that does not refuse the start.
- [x] `tailscale.dir`: no deletion by the collection or on request (`503`), no node folder made in the zone.
- [x] The core's log: `log.output` set to `""` in the core's copy, a missing file created `0600` before the core, the rotation checks first and copies and truncates by descriptor.
- [x] The daemon's log: not taken over from a folder that fails, the default file on macOS and Windows, no rotation once the folder turns bad.
- [x] DHCP leases: regular files only.
- [x] Tests without root and under root; the `sudo` step of [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) runs them.
- [x] `docs-lx/lxd-daemon(.ru).md`, statuses, the changelog.
- [x] The state directory refuses the start (§4.8); start errors wait under a service manager (§4.9); the control address is waited for (§4.10); restart limits in the procd and systemd templates (§4.11).
- [x] [181](../181-LXD_TAILDROP_FILE_OWNER/SPEC.md) §6: a non-root daemon walks its Taildrop folders by the rule of §2.1.
- [ ] A run on a router, under launchd and under the Windows service — not done.
