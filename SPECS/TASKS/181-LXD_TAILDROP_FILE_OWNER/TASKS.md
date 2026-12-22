# Tasks

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

- [x] The core's hook and `disable_taildrop`, with tests in `protocol/tailscale` (the mode of the final file, a resumed receive, a failing hook, no hook, the owner under root, a disabled node).
- [x] The walk of a folder's path, shared with 183, with a table test.
- [x] `tailscale.taildrop_owner`: values, the texts that turn Taildrop off, `nobody` missing.
- [x] The daemon's folders: created root's with the owner's group `0750`, a foreign entry moved aside once, regrouped on the next start.
- [x] The check of a folder (§4.2) and its `WARN`; `disable_taildrop` in the core's copy; no fallback folder.
- [x] `422` for a connection's `taildrop_directory` among the daemon's directories.
- [x] The start pass gives received files to the owner.
- [x] The `sudo` step of lx-ci for the root tests.
- [x] `docs-lx/lxd-daemon(.ru).md`, statuses, the changelog.
- [x] §6: a non-root daemon checks the folder and the chain above by [183](../183-LXD_FOREIGN_DIRS/SPEC.md) §2.1.
- [ ] A run on a router (OpenWrt, a USB disk `vfat`) — not done.
