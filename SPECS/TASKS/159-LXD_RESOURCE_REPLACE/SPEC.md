# SPEC: 159 — LXD_RESOURCE_REPLACE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — guard B2 of [SPEC 063](../063-LXD_RESOURCE_STORE/SPEC.md) did not allow updating a rule set on a machine while its config references it |
| Status | I (implemented) — shipped in `v1.14.4-lx.36`; code, units and a live run on macOS 2026-11-23; not checked on OpenWrt |
| Source | The owner's router, daemon 1.14.4-lx.35, 2026-11-23: on Deploy the launcher (its SPEC 185) uploads updated `.srs`, the daemon answers 409. Owner's decisions 2026-11-23: fix it in the daemon; check + replace; keep the previous copy until the new one has started at least once; leave 409 for busy non-rule-sets |
| Build tag | `with_lxd` |

## Contents

- [1. Problem](#1-problem)
- [2. Solution](#2-solution)
- [3. Client (launcher)](#3-client-launcher)
- [4. Verification](#4-verification)
- [5. Out of scope](#5-out-of-scope)

## 1. Problem

An updated rule set did not reach the machine while its config references it:
`PUT /admin/resources/{name}` answered 409 if `/resources/<name>` appears in the active
config or in last-good. Stopping the core did not help: last-good on disk keeps referencing
the file.

The guard protected the rollback: a config the daemon can roll back to must come up. A new rule set
under the same name does not interfere with that as long as the core can load it.

## 2. Solution

### 2.1. `PUT` answers for a busy name

| Name | What happened | Answer |
|---|---|---|
| `.srs` / `.json` | the same bytes as on disk | **200**, nothing changes |
| `.srs` / `.json` | the core cannot load it (check before the swap) | **422**, the file is as before |
| `.srs` / `.json` | the running core re-read the new rule set | **200**, `"replace": "confirmed"` |
| `.srs` / `.json` | the running core did not accept the rule set within 10 s | **422**, the file is returned to the previous one |
| `.srs` / `.json` | there is nobody to confirm | **200**, `"replace": "pending"` |
| another extension | — | **409**, as in [SPEC 063](../063-LXD_RESOURCE_STORE/SPEC.md) |

`DELETE` of a busy name — 409, as before. A free name is written without a check and without a copy,
as before: a config that starts to reference it will be checked by `apply`.

### 2.2. Check before the swap

`checkRuleSetContent` (`lxd/resource_check.go`) follows the same path as
`LocalRuleSet.reloadFile`: decoding (`srs.Read` for `.srs`, `PlainRuleSetCompat` for
`.json`), `Upgrade()`, building each rule through `rule.NewHeadlessRule`. The format is by
extension, like the core without an explicit `format`. A rule set with a rule that does not build (a bad
regular expression) does not reach the disk.

The check does not show whether a specific config will accept the rule set: the DNS router can reject a rule set
for its rule both at start and on a live re-read. Only the core decides this, so the daemon keeps
the previous copy.

### 2.3. The previous copy

Before the swap the current bytes are set aside in `resources/.prev-<name>` (hidden from the list,
unreachable through REST). The copy lives until the core confirms the new rule set, and always holds
the last confirmed version: re-uploading an unconfirmed rule set does not overwrite it.

**The core is running, loads this file and watches it.** The daemon finds in the active config the rule sets
of `type: local` with this path, subscribes to their updates (`RegisterCallback`) and after
the swap waits. The core re-reads the file itself (`fswatch` → `reloadFile`); a successful reload
calls the subscribers.

The core does not watch every rule set. Since upstream 1.14.8 there is one file watcher for all
local rule sets (`RuleSetUpdater`), and at start it takes only those that at least one rule references:
a route rule, a DNS rule, `route_address_set` or
`route_exclude_address_set` of the TUN. A rule set declared in the config without a single reference is not
re-read by the core, and its content is thrown away after start. The daemon asks the rule set itself about this
(`ReloadsOnChangeLx` in `route/rule/rule_set_local_lx.go`) and waits only for those the core
watches.

All rule sets responded — the copy is deleted, `confirmed`. Not responded in 10 s — the previous bytes
are put back in place, 422; the reason for the core's refusal is in its log (`reload rule-set <tag>: …`).

**There is nobody to confirm** — the core is stopped, or the file is referenced only by last-good, or
the path in the config is written differently from how the daemon reports it, or the rule set is declared but no rule
uses it. The copy waits (`pending`):

- the first successful core start (`apply`, `start`/`rollback`, daemon load) deletes all
  copies — whatever lies on disk, the core came up with it;
- the first failed start puts all copies back in place before the next attempt:
  - `apply` → the rollback to last-good already goes on the previous bytes. The rollback is performed even when
    the config being applied matches last-good and only the resources differed (before — fatal);
  - `start`/`rollback` and daemon load → one retry on the previous bytes.

The copies survive a daemon restart: loading follows the same scheme.

### 2.4. Decisions

- **Confirmation through a subscription, not through patching upstream.** `RegisterCallback` is a regular
  interface of `adapter.RuleSet`. The upstream `route/rule` files are untouched; next to them lies one
  file of ours, `rule_set_local_lx.go`, with a method that answers whether the core watches the rule set.
- **Timeout → refusal, not "pending".** If the core did not accept the rule set on the fly, the next start will not
  come up with it either; a refusal on `PUT` affects one rule set, not the whole `apply`. The cost: on a machine
  where file watching did not start (`watch rule-set file` in the core log), a replace on the fly
  answers 422 — there the rule set is changed while the core is stopped.
- **A failed start puts all copies back at once,** without working out which rule set is to blame:
  the unconfirmed must not take part in the rollback. A lost update will be seen by the client by the
  sha256 in the list and uploaded again.
- **Locking.** The check, the swap and the wait go under `applyAccess`: `apply` does not wedge in
  between the swap and the confirmation. The request body is read before the lock is taken.

### 2.5. Windows paths in the busy check

`resourceReferenced` looked in the config text for `/resources/<name>`. A config with native
Windows paths contains `\\resources\\<name>` (a backslash escaped in JSON), and the name
was considered free: the [SPEC 063](../063-LXD_RESOURCE_STORE/SPEC.md) guard did not fire on Windows, and the replace went past the check and
the previous copy. The separators are normalized to `/` before the comparison (`referencesResource`).
Found by the `test-windows` job in lx-ci.

## 3. Client (launcher)

No capability flag is introduced. `PUT` as before:

- 200 — the rule set is on the machine; `replace: confirmed` — the core already works on it, `pending` — takes
  effect at the core start, the field is absent — the name is free or the bytes are the same;
- 409 — a daemon from before this task, or the file is not a rule set: the rule set stays at the previous version;
- 422 — the rule set is not fit (text in `error`): show it to the user, consider it not updated.

A request can take up to 10 s.

## 4. Verification

- `lxd/resource_check_test.go` — the `checkRuleSetContent` table, a replace under the active config
  and under last-good, a broken rule set (422, bytes as before), a free name without a check.
- `lxd/resource_replace_test.go`:
  - `TestReplaceConfirmedByRunningCore` / `TestReplaceRefusedByRunningCore` — a real
    `rule.LocalRuleSet` with a rule reference and upstream's `RuleSetUpdater`, which watches
    the file: an accepted rule set matches the new domains, a rejected one (the DNS rule validator) is put back
    on disk, in memory the previous rules;
  - `TestReplaceUnreferencedSetIsPending` — the same rule set without a reference: the answer is `pending` at once,
    without waiting, the new bytes are on disk, the previous copy lies there;
  - `TestPendingReplaceConfirmedByStart`, `TestPendingReplaceRevertedByFailedStart`,
    `TestApplyRevertsPendingReplaceAndFallsBack`, `TestBootRevertsPendingReplace` — the fate of
    the copy on each start path;
  - `TestResourceStoreKeepsOldestPrevious`, `TestCheckRuleSetContentBuildsRules`,
    `TestReplaceSameBytesIsNoop`.
- `lxd/resources_test.go`: a busy `geoip.db` — 409, does not change;
  `TestResourceReferencedByWindowsPath` — a path with `\\` and with `/`.
- `go test -race -tags with_lxd ./lxd/` ✅; a `cmd/sing-box` build under `LX_TAGS` ✅.
- Live run on macOS 2026-11-23 (a binary from `lx` under `LX_TAGS`, a separate `lxd` on
  loopback: a mixed inbound, `direct`, two local rule sets — in a route rule and in a DNS rule):
  - a good rule set with the core running → `confirmed` in 0.11 s, a request through the proxy at once goes
    by the new rules, no copy;
  - a rule set with `ip_cidr` under a DNS rule (passes the daemon's check) → the core writes
    `reload rule-set d: Legacy Address Filter Fields in DNS rules is deprecated…`, 422 after
    10 s, the previous bytes on disk, the core works;
  - the core stopped → `pending`, `.prev-a.srs` lies there; `start` → the copy is deleted, the rules are new;
  - `pending` + `apply` of a config that does not start because of a busy port → `rolled_back: true`,
    the previous bytes are in place, last-good came up on them.
- `GOOS=windows go vet -tags with_lxd ./lxd/` ✅; the tests themselves run on Windows only in lx-ci.
- Not checked: OpenWrt and the owner's router. After the sync with upstream 1.14.8 (the shared watcher) the tests are green in lx-ci on Linux and Windows; on macOS they were not run, and the live run of 2026-11-23 was not repeated.

## 5. Out of scope

- Versioning of resources (B3 of [SPEC 063](../063-LXD_RESOURCE_STORE/SPEC.md)): there is one copy and it lives only until confirmation.
- Replacing busy files of other types.
- A truncated tail of `.srs` that the decoder does not read to the end: the core reads such a file.
