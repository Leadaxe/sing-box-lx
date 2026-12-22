# SPEC: 124 — LXD_DEFAULT_EXEC_DIR_CREATE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — `lxd --service=install`/`copy` do not work on a clean macOS |
| Status | D (done) — 2026-10-10, released in `v1.14.3-lx.15`: code, a table test without root ([IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md)); a live run on a clean Mac is ahead; closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | `with_lxd` (the lx file `lxd/service_darwin.go`) |
| Source | A field failure: MacBook Pro 2016 (Intel), macOS 12.7.6, core `1.14.3-lx.14` |
| Related | [100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) (the root-owned copy, §2.3 — the item "the default directory is not created" is replaced by this SPEC) |

`install` and `copy` create the missing `/Library/PrivilegedHelperTools` `root:wheel 0755`
if only it is missing and `/Library` passes the root-owned chain check.

## 1. The problem

`sudo sing-box lxd --service=install` on a clean macOS:

```
FATAL exec dir /Library/PrivilegedHelperTools does not exist; it is part of macOS —
recreate it root:wheel 0755 (sudo mkdir -m 0755 /Library/PrivilegedHelperTools) or pass --exec-dir
```

macOS does not create `/Library/PrivilegedHelperTools` when the system is installed — it is created by
SMJobBless on the first install of someone's root helper. On a Mac where no helper program
has been installed, the directory does not exist. [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) considered it part of the system and forbade creating it.
`--service=copy` (the copy for TUN in the launcher's classic mode), the Install button in
the launcher and `install-macos.sh` fail the same way — they all call the core; the launcher builds the command correctly.

## 2. Behavior

The core creates the missing directory itself (the owner's decision of 2026-10-10). `sudo mkdir -m 0755`
in `/Library` gives the same as SMJobBless would create: security does not change, and no manual step is
needed on every clean Mac.

1. **install, copy** with the default directory: if only the last component is missing, and
   the parent `/Library` exists and passes the invariant [100 §2.2](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) along the whole chain from `/`, the
   directory is created the same way as for `--exec-dir` (`ensureRootOwnedDir`, `dirCreate`):
   `os.Mkdir`, an explicit chown `0:0`, chmod `0755`, then `checkRootOwnedChain` on the final
   path. It prints `lxd: created /Library/PrivilegedHelperTools (root:wheel 0755)`.
2. **Only the last component.** No `/Library` — a refusal
   `exec dir …: its parent /Library does not exist; it is part of macOS — the system is damaged; pass --exec-dir`.
   `/Library` does not pass the invariant — a refusal with the violation, as before. Nothing is created.
3. **An existing directory** is checked as before: not root, write for group/other,
   a symlink, not a directory — a refusal. Permissions are not rewritten. The sticky bit (`1755` from SMJobBless)
   is allowed; `0755` without it is created.
4. **`--dry-run`** (`planCopy`, `planExecCopy` from `printPlan`) for a missing default
   prints `lxd: would create /Library/PrivilegedHelperTools (root:wheel 0755)` instead of a refusal.
5. **status, uninstall** do not create the directory and do not check it for absence: status is
   `NOT INSTALLED`, uninstall has nothing to remove, no error.
6. **`--exec-dir`** — unchanged (all missing components are created).

## 3. Acceptance criteria

- A `serviceEnv` table test without root (like [100 §2.7](../100-LXD_ROOT_OWNED_BINARY/SPEC.md)): a missing default → created on
  install and copy (`0755`, the `created` line); dry-run copy and install — `would create`, no
  directory; status/uninstall — no error, no directory; no parent — a refusal, the parent is not created;
  an unsafe parent — a refusal before creation; an existing foreign directory and a symlink — a refusal,
  in dry-run too.
- The existing tests of [SPEC 100](../100-LXD_ROOT_OWNED_BINARY/SPEC.md) are green.
- Zero upstream files.
