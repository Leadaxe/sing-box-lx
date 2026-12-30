# FEATURE 022 — SECURITY — what root may do and what it must not

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Process feature (permanent work of the fork) |
| Build tag | — (the rules apply to every feature) |
| State | Live register |

## Purpose

The feature holds the rules for everything the daemon `lxd` does as root with a path or with data from
outside, and the register of tasks that introduced them.

The daemon runs as root and embeds the core, so whatever either of them does with a path, it does as
root. A mistake there gives root to another user of the machine.

A task belongs to its product feature first; when it also sets or applies a rule from here, it
carries a second link: `**Features:** LXD_DAEMON · SECURITY`.

## Whom we defend against

| Who | What they can do |
|-----|------------------|
| A local unprivileged user on the same machine (`nobody`, another service, a second login) | create files and folders where the system lets them: `/tmp`, their home, a folder with write for group or other; put a link in place of a path the daemon is about to use; take a name before the daemon does |
| A peer of the tailnet | send a file over Taildrop: its bytes and its name, dot files included |
| The network | anything not behind the daemon's authentication |

The rules do not defend against root on the machine and the operator who edits `daemon.json`.
They already have everything the daemon has; a rule that tries to stop them only makes the
daemon harder to run.

## Rules and guarantees

Tasks refer to the rules by the numbers 2.1–2.6; the numbers do not change.

Each rule names the task that introduced it. A new place in the code that falls under a rule
follows it as written; changing a rule is a task of its own.

### 2.1 Root runs only what is root's, along the whole path

Root executes a file only if every component from `/` down to the file itself is a real
directory or file (not a link), belongs to root and has no write bit for group and others.

- **The service binary**: the service runs a root-owned copy; the copy is checked when it is
  placed, and the daemon checks its own binary at start (macOS; Windows by owner and ACL).
- **Hooks**: the check runs before every run, not once at start: a script replaced after the
  daemon started must not slip through.
- **Named commands** run text the operator wrote into `daemon.json`; the client passes only a
  name. The operator is trusted ([Whom we defend against](#whom-we-defend-against)), so the text itself is not checked.

Source: [100](../../TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md) (the invariant and the service
binary), [103](../../TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md) (Windows),
[135](../../TASKS/135-LXD_HOOKS/SPEC.md) (hooks), [128](../../TASKS/128-LXD_COMMANDS/SPEC.md)
(named commands).

### 2.2 Root writes, truncates and deletes only in a trusted folder

A **trusted folder** is one that no one but root (or the daemon's own user) can change:

- its owner is root or the daemon's user;
- no one else writes it: no write bit for group and others;
- a sticky folder above it (`/tmp`) is allowed: others create entries in it but cannot
  remove or replace root's;
- a link on the path is allowed only if it belongs to root or the daemon's user.

Root creates, writes, truncates and deletes files only inside a trusted folder. Otherwise
whoever owns the folder can put a link in place of a file and make root write or delete
somewhere else.

Source: [183](../../TASKS/183-LXD_FOREIGN_DIRS/SPEC.md).

### 2.3 No trusted folder — the function is skipped

When a function has no trusted folder to work in, it does not start: one `WARN` names the folder
and what is wrong with it, and nothing else happens. There is no workaround and no fallback
folder. The daemon and its other functions keep working.

The owner's words: "Taildrop is a function. If we could not make and get the
folder… then Taildrop simply does not come up."

Source: [181](../../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md),
[183](../../TASKS/183-LXD_FOREIGN_DIRS/SPEC.md).

### 2.4 What comes from outside is not root's

Data that arrives from outside and lands on disk does not belong to root. A file received over
Taildrop belongs to `taildrop_owner` (an unprivileged user, `nobody` by default) with mode
`0600`; the folders it lands in stay root's, and only root writes them. A root-owned file passes
every check of the kind in 2.1, so a file from a peer that ended up root's would be one step
away from running as root.

Source: [181](../../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md).

### 2.5 Files the daemon creates get the least rights

A file the daemon creates gets the narrowest mode its readers need and never an execute bit. The
one exception is the hook stubs (`0755`): the admin turns the stub into the script in place, and
the check of 2.1 before every run needs an executable file.
The exception is the hook stubs in `<state_dir>/hooks/` (`0755`): root runs them after the check of 2.1.

Source: [180](../../TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md),
[181](../../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md).

### 2.6 The config gets of the machine what the administrator allows

An option of the config that needs more of the machine than carrying traffic works only when the
host allows it. Under the daemon it is `security.allowed_features` of `daemon.json`, empty by
default; an Android app allows what its user has chosen. A refusal costs one feature or one node, not the config, and
the refusal says what to write to allow it.

Source: [219](../../TASKS/219-SECURITY_FEATURES/SPEC.md).

## How to apply

- **Every new task** in which root writes, truncates, deletes or runs something by a path, or
  accepts data from outside, is checked against rules 2.1–2.6 while its `SPEC.md` is written. The
  task gets a second link to SECURITY and a line in the register below.
- **A task that cannot follow a rule** says so in its `SPEC.md` and gets the owner's decision;
  a rule is not bent in the code silently.
- **Audits.** Security is one of the axes of [AUDITS](../010-AUDITS/FEATURE.md); a finding
  on that axis is checked against rules 2.1–2.6, and a fix that sets a new rule adds it here.

## Tasks of the feature

| Task | What it closes | Status |
|------|----------------|--------|
| [100 — LXD_ROOT_OWNED_BINARY](../../TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md) | The macOS service ran a binary a user could replace as root; root now runs only a root-owned copy, checked along the whole path | D |
| [181 — LXD_TAILDROP_FILE_OWNER](../../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md) | A file from a tailnet peer was root's; received files now belong to an unprivileged owner, the folders stay root's, and a folder that cannot be used turns Taildrop off | I |
| [183 — LXD_FOREIGN_DIRS](../../TASKS/183-LXD_FOREIGN_DIRS/SPEC.md) | The daemon wrote and deleted in folders other users could change; it now works only in trusted folders and skips the function otherwise; an untrusted state directory refuses the start | I |
| [219 — SECURITY_FEATURES](../../TASKS/219-SECURITY_FEATURES/SPEC.md) | The options of the config that need a permission of the host. The administrator of the daemon allows them in `daemon.json`, an Android app allows what its user has chosen; a refusal costs one feature or one node | I |

### Security in tasks of other features

These tasks belong to their product feature; security is one part of them, so they carry no
second link. A change to them is checked against rules 2.1–2.6.

| Task | Its security part |
|------|-------------------|
| [057 — LXD_MTLS_SERVICE](../../TASKS/057-LXD_MTLS_SERVICE/SPEC.md) | mTLS on the control channel; a client enrolls with a one-time code |
| [103 — LXD_WINDOWS_SERVICE](../../TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md) | The rule of 2.1 on Windows: the service runs a protected copy under Program Files |
| [128 — LXD_COMMANDS](../../TASKS/128-LXD_COMMANDS/SPEC.md) | A client runs only commands the admin listed, by name and without arguments |
| [129 — LXD_UPDATE](../../TASKS/129-LXD_UPDATE/SPEC.md) | The core updates only from a release archive with a checksum check and a check of the new binary |
| [135 — LXD_HOOKS](../../TASKS/135-LXD_HOOKS/SPEC.md) | The check of 2.1 before every run of a hook |
| [176 — LXD_TAILSCALE_STATE_GC](../../TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md) | The daemon deletes Tailscale state directories without following links |
