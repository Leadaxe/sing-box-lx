# Plan

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

1. The core: a hook in `common/lxtaildrop` called on the partial file right after it is opened (`protocol/tailscale/taildrop.go`, `// lx:` blocks), and `disable_taildrop` that keeps the core away from its folder (§5.4).
2. One walk of a folder's path for this task and [183](../183-LXD_FOREIGN_DIRS/SPEC.md): links resolved component by component, the accepted owners as a parameter (`lxd/trustdir*.go`).
3. The daemon: `tailscale.taildrop_owner` (§2), the daemon's own folders created and claimed (§3, §4.1), the check of a folder (§4.2), the `422` of a connection's folder (§4.3), `disable_taildrop` in the core's copy for a folder that cannot be used, the start pass (§5.2).
4. Tests without root on a fake file system; tests with real owners under root, run by a `sudo` step of lx-ci.
5. `docs-lx/lxd-daemon(.ru).md`, statuses, the changelog.
