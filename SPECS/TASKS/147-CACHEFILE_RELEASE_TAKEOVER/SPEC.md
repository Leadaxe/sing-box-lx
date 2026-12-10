# SPEC: 147 — CACHEFILE_RELEASE_TAKEOVER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) (removal condition)

| Field | Value |
|------|----------|
| Type | B (bug) — the upstream `cachefile` holds `cache.db` until the last step of `Scope.Close`; a hung Box of the same process breaks the next start |
| Status | D (done) — 2026-11-01: code and units are in the tree (five tests, two of them red without the hooks); not run on a device; closed by the owner 2026-11-14. Sync [166](../051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): the FakeIP half is removed — upstream `e13e6ce67` writes the metadata synchronously at reservation and does not erase it on read, so `Release` only closes the file and removes the registration, there is no metadata seeding and no test for `FakeIPSaveMetadataAsync`; we keep the in-process takeover of `cache.db` |
| Branch | `lx` |
| Build tag | — (the `experimental/cachefile` core, always built) |
| Source | [issue #61](https://github.com/Leadaxe/sing-box-lx/issues/61): LxBox on Android, `Failed to start service: start or reload service: initialize cache-file: timeout`; users were helped by force-stop and "reset DNS cache" (deleting the file) |
| Related | [146](../146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md) (the close hang itself, found from the dump of the same day), [#50](https://github.com/Leadaxe/sing-box-lx/issues/50), [030](../030-FAST_BOX_SHUTDOWN/SPEC.md) (the close watchdog), LxBox §703 (the app's safety net: delete the file and retry the start once) |

The second layer to 146: whatever hangs in the close of the old Box, the new
Box of the same process must start without losing the cache.

## 1. Cause

- `cachefile.start()` opens bbolt with `Timeout: 1s`, ten attempts; on
  `ErrTimeout` it just retries and after the tenth returns `timeout`.
  Self-healing reacts only to `ErrInvalid`/`ErrChecksum`/`ErrVersionMismatch`,
  it does not cure a lock.
- bbolt holds a `flock` on its own open file description, so a second `Open`
  of the same file **in the same process** conflicts (checked on the pin;
  `bolt_android.go` of the fork — the same `flock` with a fallback
  `F_OFD_SETLK`, the semantics are the same).
- `cache-file` is the first internal service (`box.go`, `preStart`), and
  `Scope.Close` goes in the reverse order of registration: its cleanup runs
  after `service`, `inbound`, `endpoint`, `outbound`, …, `network`. A hang in
  any of them holds the file forever.
- LxBox works in one process: a bounded stop (§668: 2 s on force-stop, 20 s
  on a normal one) abandons the hung Box, the next Start creates a new
  `CommandServer`, and its Box waits for the file for 10 s. The inbound ports
  are free by this moment, `cache.db` is the only exclusive resource behind
  the hang.
- From outside the app cannot fix this: the descriptor belongs to Go,
  releasing the `flock` through `/proc/self/fd` would leave two bbolts on one
  file (the hung one will continue to write when it unhangs: the FakeIP
  metadata timer, rule-set, RDRC). Deleting the file works, but loses FakeIP
  allocations, the selection in groups and the cache of remote rule-sets.

A failed `Box.Start` does not hold the file: on an error `Start` itself calls
`Close`.

## 2. The fix

The ownership of the file stays inside the `experimental/cachefile` package;
`box.go` does not change.

### 2.1 `CacheFile.Release()`

A new file `release_lx.go`. An idempotent `Release()`: stops the timer of the
deferred FakeIP metadata and writes it synchronously, if there is any; under
`dbAccess` sets the flag `released` and takes the pointer to the database;
removes the registration (§2.3); closes bbolt **outside** `dbAccess`
(`db.Close()` waits for a transaction in flight, `view`/`batch`/`update` take
`dbAccess` only for the pointer). The flag is set after the metadata write,
otherwise the write would run into its own `os.ErrClosed`; idempotency is
held by a separate mutex.

After the flag, `view`/`batch`/`update` return `os.ErrClosed` (filtered out by
`Scope.Close`, no noise in the log), `resetDB` does nothing — otherwise a
recovered panic would reopen and lock the file again. bbolt itself is safe
after `Close` (transactions — `ErrDatabaseNotOpen`, a second `Close` — a
no-op); the flag protects specifically against `resetDB`.

### 2.2 FakeIP metadata survives the takeover

`FakeIPMetadata()` at start does not read the key but reads and **deletes**
it; it is written back by `Store.Close` of the fakeip store during the
`scope.Close` of the old Box — the hung Box does not reach it, and for the
taken-over instance the write would already return `ErrClosed`. Without a
countermeasure a session without a single allocation would lose the pointer,
and the next start would do `FakeIPReset` for all allocations.

So `FakeIPMetadata()` puts what it read into the deferred `saveMetadata` (only
if it is empty there, so as not to overwrite something fresher), and
`FakeIPReset()` zeroes them. `Release()` always writes the pointer back. The
reply write of `Store.Close` on the normal path stays, the values coincide:
after every allocation the store sends the full current state.

### 2.3 A registry by path and a takeover at start

A process registry of open instances by `c.path` (already absolute after
`filemanager.BasePath`). `start()` before the `bbolt.Open` loop calls
`Release()` on all foreign instances with the same path (Warn `cache-file:
taking over <path> from a previous instance still holding it`), and registers
itself after a successful open. The cleanup in `Start` is now `c.Release`
instead of a bare `db.Close()`: a normal close also removes the registration
and flushes the metadata, the registry does not accumulate dead instances.
The wait loop stays as protection against a foreign process.

If two Boxes live at the same time (the VPN and an LxBox probe by mistake),
the older one simply loses the cache: writes — `ErrClosed`, reads — empty
values, as `Load*` behave on an error anyway; it cannot corrupt the file.
This matches the app's rule "the VPN matters more than a probe session".

### 2.4 What was rejected

`Release()` as the first step of `Box.Close` (item 2 of the issue): the
registry closes the in-process case entirely, the cross-process one is not
cured by any of the steps, and an early `Release` would break the reply write
of the fakeip store's metadata at every normal stop on all platforms.

## 3. Removal condition

Upstream stops holding `cache.db` until the end of `Scope.Close` (releases
the file before the components or gives cachefile its own takeover) **or**
gives `bbolt.Open` a path without waiting on a lock from the same process. On
merge: a conflict in `Start`/`start` of cachefile = check against §2.

## 4. Verification

- `experimental/cachefile/release_lx_test.go`:
  - `TestTakeoverFromUnreleasedInstance` — A is open and not closed; B on the
    same path starts without waiting (< 900 ms against 10 s), `StoreSelected`
    of A is `os.ErrClosed`, B reads A's data, `checkDatabase` is clean.
    Without `takeOverPath` — red after 9.8 s.
  - `TestReleaseFlushesPendingFakeIPMetadata` — the deferred metadata is in
    the file after `Release()`.
  - `TestFakeIPMetadataSurvivesSessionWithoutAllocations` — a session without
    allocations → the next instance reads the same pointer; after
    `FakeIPReset` — nil. Without the seeding — red.
  - `TestReleaseIdempotentAndResetDBNoop` — a double `Release()`, `ErrClosed`
    on three paths, `resetDB` after release does not reopen the file (a fresh
    `bbolt.Open` on the path passes).
  - `TestNormalCloseUnregisters` — `scope.Close()` removes the registration.
- `go test -race ./experimental/cachefile/` — green; the package is added to
  lx-ci (the step "wireguard endpoint, route, close watchdog, startclose
  stands"), before that its tests ran nowhere.
- Device (LxBox): a probe → a stop with a close longer than 3 s → an
  immediate VPN start → no `initialize cache-file: timeout`, the selection in
  groups is preserved. Left to the owner; after lx.28 the §703 safety net in
  the app should stop firing.

## 5. Files

- `experimental/cachefile/release_lx.go` — the registry, `takeOverPath`, `Release`, the metadata seeding (new)
- `experimental/cachefile/cache.go` — the `releaseState` field, `scope.Add(c.Release)`, `takeOverPath`/`registerCacheFile` in `start`, the flag in `view`/`batch`/`update`/`resetDB` (`// lx: SPEC 147`)
- `experimental/cachefile/fakeip.go` — the seeding in `FakeIPMetadata`, the reset in `FakeIPReset` (`// lx: SPEC 147`)
- `experimental/cachefile/release_lx_test.go` — five tests (new)
- `.github/workflows/lx-ci.yml` — the package in the list of the race run
