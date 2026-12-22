# SPEC: 182 — LXD_CORE_CLOSE_DEADLINE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — the daemon does not wait forever for a core that does not close |
| Status | I (implemented) 2026-12-11, released in `v1.14.8-lx.53` and `v1.15.0-lx.1-rc.2` — the behavior is approved by the owner on 2026-12-10, with the owner's amendments (the exit follows the watchdog report, the status field, no restart limit in the OpenWrt service templates); on 2026-12-11 the restart limit was set by [183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.11, see rule 10 |
| Branch | `lx` |
| Build tag | `with_lxd`; package `lxd/` |
| Source | Field case 2026-12-10: an apply on a router hung on the close of the old core ([178](../178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md)), and the tunnel did not come back until the service was restarted by hand |

## Contents

- [1. What the user sees and what they should see](#1-what-the-user-sees-and-what-they-should-see)
- [2. Rules](#2-rules)
- [3. Who restarts the daemon](#3-who-restarts-the-daemon)
- [4. Consequences](#4-consequences)
- [5. Out of scope](#5-out-of-scope)
- [6. Tests](#6-tests)
- [7. Files](#7-files)

## 1. What the user sees and what they should see

The daemon closes a core on every apply, stop, rollback, start and service
stop. None of these closes has a limit. When a close does not return, the
request never answers, every later request queues behind it, the tunnel is
down, and the daemon status still says `started` with the old config. A
router reached only through its own tunnel stays unreachable until somebody
restarts the service on site.

| The core did not close… | Before | After |
|---|---|---|
| on an apply | the request hangs forever, no tunnel | the daemon logs it and exits within 30 s; the service brings it back with the last good config; no tunnel for less than a minute |
| on a stop | hangs forever | the daemon restarts within 30 s, the core stays stopped |
| on a rollback or a start | hangs forever | the daemon restarts within 30 s; then rule 8 |
| on a service stop | waits for the init system to kill the process (OpenWrt 5–30 s, macOS 20 s, Windows 10 s, systemd 90 s) | at most 30 s |

The cause of a hang is not the subject of this task: the deadline covers
every hang of this class, known or not.

## 2. Rules

Terms. A *core close* is one call of `Box.Close` on the core's box: from
`Instance.Close` or from `Box.Start` itself when the start failed. *T0* is
the moment it begins. The steps `Instance.Close` takes before the box close
(cancel the context, unregister the pause callback, close the URL-test
history storage) are not under the deadline: they are in-memory work. The *close watchdog* is `common/lxclosewatch`: 20 s after
a close pass begins it logs what has not closed and a goroutine dump
([030](../030-FAST_BOX_SHUTDOWN/SPEC.md) §8).

1. **What is bounded.** Every core close made by the daemon process: the old
   core on an apply (the reload signal included), a stop, a rollback, a
   start, a service stop, and the close of a new core that failed to start.
   Hooks and the start of a new core are outside: a start has no known
   upper bound.
2. **Who arms it.** Only `lxd`. The mobile clients (`libbox`) and the
   upstream desktop daemon (`boxdd`) use the same core and see no change.
3. **When it fires.** At the earlier of two moments, if the close has not
   returned by then:
   - *the report is written*: a close watchdog has fired during this close,
     and every close watchdog armed at that moment has finished writing its
     report;
   - *the hard limit*: T0 + 30 s. It covers a hang outside the watched
     passes and a report that is not finished in time.

   A typical hang therefore ends at T0 + 20 s plus the time to write
   the dump. A close that returns earlier disarms the deadline and nothing
   else happens.
4. **No setting.** 30 s is a constant.
5. **What happens when it fires**, in this order:
   1. One line goes to the daemon log directly, past the `log` section of
      the config (with `"disabled": true` a line through the core logger is
      lost, and its `Fatal` does not exit):
      `lxd: the core did not close within 21s (apply), exiting; the service restarts lxd`
      The duration is the real wait, in whole seconds. The operation is one
      of `apply`, `stop`, `rollback`, `start`, `shutdown`, `boot`; `close`
      names a close outside all of them (no path of the daemon makes one,
      the label is a guard).
   2. A record goes to the state directory: the operation, the time, the
      wait, and whether the core that did not close had failed to start
      (then also the SHA-256 of its config and the version of the daemon).
   3. The process exits with code 1. A Windows service that is being stopped
      reports `Stopped` and ends with code 0 instead
      ([103](../103-LXD_WINDOWS_SERVICE/SPEC.md) §2.10): the stop was asked for.

   Steps 1 and 2 run aside, and the exit waits for them at most 1 s: the
   worst case is T0 + 31 s.
6. **The close is not abandoned inside a live process.**
   [030](../030-FAST_BOX_SHUTDOWN/SPEC.md) §3 forbids exactly that (a
   netstack freed under a running worker is a use-after-free) and calls the
   end of the whole process safe.
7. **The request of the client** that was waiting is cut without an answer.
8. **After the restart** the existing crash path runs: the recovery
   `post_stop` hook, then the usual boot.
   - Apply: the last good config starts, the new one is not applied,
     `interrupted_apply` is `true`.
   - Stop: the core stays stopped (the intent is on disk before the close).
   - Service stop: the process was ending anyway.
   - The core that did not close had failed to start, and the boot would
     start the same config again with the same build (the SHA-256 and the
     version in the record equal those of the boot config and of the running
     daemon): the daemon does not start the core by itself. The status is
     `fatal` with the reason in `last_error`, the control channel works, an
     apply of another config or an explicit start is accepted. Without this
     the daemon would restart in a loop. Another build (after `lxd update`)
     starts the config again: `lxd update` reads `fatal` after its restart as
     a failed update and would roll the new build back.
9. **The status** (`GET /admin/status`) gets a field with the reason:
   `"core_close_timeout": {"operation": "apply", "at": "2026-12-10T12:28:31Z", "waited_seconds": 21}`
   It is present from the restart until the next successful apply or
   explicit start or rollback, which also remove the record. A client that
   does not know the field is not affected.
10. **The OpenWrt and systemd service templates limit quick restarts.** The
    procd service written by the installer (`scripts-lx/openwrt/lxd-openwrt-setup.sh`),
    the one printed by `--service=install` on Linux (`lxd/service_linux.go`)
    and the one in the daemon documentation (`docs-lx/lxd-daemon.md`) set
    `procd_set_param respawn 600 5 10`: a restart 5 s after every exit; an
    exit within 600 s of its start counts, and ten such exits in a row stop
    the service; an exit after 10 minutes of work is restarted always. The
    systemd unit has `StartLimitIntervalSec=600` and `StartLimitBurst=10`
    with `Restart=always`, `RestartSec=2`. The exit on the close deadline
    comes after the core has run, so it is restarted; a start error that a
    restart cannot fix waits inside the daemon and does not use up the tries
    ([183](../183-LXD_FOREIGN_DIRS/SPEC.md) §4.9–§4.11; owner, 2026-12-11).
    It reaches new installs and a rerun of the installer; `lxd update` does
    not rewrite the service file, so a router installed before keeps its
    line (`3600 5 5` for a bare `respawn`). The procd templates also set
    `procd_set_param term_timeout 50`: a stop may take the 31 s of rule 5,
    then the `post_stop` hook with its default 15 s and the 3 s of the
    control planes; procd's own default of 5 s would kill the daemon before
    the line and the record of this task are written.
11. **`interrupted_apply` is reset by a successful apply.** Before this task
    it stayed `true` until the process restarted, even after the next apply
    had succeeded.

## 3. Who restarts the daemon

The daemon does not restart itself; the init system does.

| Platform | Delay | Limit |
|---|---|---|
| OpenWrt (procd) | 5 s | ten exits in a row, each within 600 s of its start: the service templates set `respawn 600 5 10` (rule 10). A bare `respawn` of a service installed before is `3600 5 5` ([`instance.c`](https://github.com/openwrt/procd/blob/master/service/instance.c)): the sixth exit in a row, each less than an hour after its start, leaves the service down until a manual start |
| Linux (systemd) | 2 s | 10 starts in 600 s (`StartLimitIntervalSec=600`, `StartLimitBurst=10`, rule 10) |
| macOS (launchd) | up to 10 s | none |
| Windows (service) | 5 s | none |
| run by hand in a terminal | no restart | — |

## 4. Consequences

- The cause repeats on every apply: each apply costs up to a minute without
  the tunnel, and the new config is never applied. On OpenWrt a service
  installed before this task (a bare `respawn`) stays down after the sixth
  such apply within the hour; with the templates of rule 10 it does not.
  Before this task the first one already left the tunnel down.
- Between the exit and the start the system keeps what the core did not
  remove (traffic redirection rules, the system DNS). It is the state after
  any crash of the process; the boot handles it with the "device busy"
  retry and the recovery hook.
- The `post_stop` hook does not run on this exit; its recovery variant runs
  on the next boot.
- A false positive needs a close that takes more than 20 s and would have
  returned. A usual close takes up to a couple of seconds; 20 s is already
  the threshold of the close watchdog.

## 5. Out of scope

- No "applying" state in the status: during the wait it still says
  `started` with the old config, now for at most 30 s.
- No limit on the start of a new core.
- No answer to the client at the moment of the exit; the reason is in the
  status after the restart. Showing it is the client's work.
- No rewrite of the service file on routers installed before: `lxd
  update` replaces the binary only.
- No setting for the limit.

## 6. Tests

Unit tests; the deadlines in them are shortened (50 ms – 1 min), nothing
waits the real 20–30 s. The exit is a function the tests replace.

`lxd/close_deadline_test.go` — the controller over a service whose cores
report their closes to the deadline, as `Box.Close` does; a core that fails
to start closes twice, as the real one does: inside `Box.Start`, then again
from `Instance.Close`, which returns at once:

- `TestCoreCloseDeadlinePerOperation`, a close that does not return, per
  operation: an apply over a running core (the `pending` marker stays on
  disk), an apply whose new core failed to start (`failed_start`, the
  SHA-256 of the new config), the second close of that core (the same),
  the rollback inside an apply (the SHA-256 of
  the last good config), a stop (`was_running` is `0` on disk before the
  close), a rollback, a start of a core that fails, a service stop, a boot.
  Each case checks the line, the record and an exit with code 1.
- `TestCoreCloseDeadlineExitsAfterWatchdogReport`: a real close watchdog
  with a 100 ms threshold and a hard limit of one minute; the exit follows
  the report, which is in the log before it.
- `TestCoreCloseDeadlineHardLimit`: no report; the exit at the limit, not
  before.
- `TestCoreCloseDeadlineCloseInTime`: closes that return; no exit, no
  record, no deadline left armed.
- `TestCoreCloseDeadlineExitNotHeldByWrites`: the line and the record block
  forever; the exit still comes.
- `TestCoreCloseDeadlineInstallsTheObserver`: a real `StartedService` with
  the deadline installed; a reload and a stop arm it twice and leave it
  disarmed.
- `TestCoreCloseDeadlineArmsTheCloseInsideAFailedStart`: a real
  `StartedService`; an apply of a config whose inbound port is taken. The
  close inside the failed `Box.Start` and the second close of that box arm
  the deadline with `failed_start` and the SHA-256 of that config; the close
  of the running core before them, without.
- `TestCoreCloseDeadlineUnlabelledClose`, `TestWriteDaemonLogLineGoesToStderr`
  (the line goes to the standard error, `FATAL`, no colors).
- The boot: `TestBootAfterApplyCloseTimeout` (the last good config starts,
  `interrupted_apply` is `true`, the status field with its three keys; a
  start keeps `interrupted_apply`; a successful apply removes the record and
  the field and resets `interrupted_apply`, rule 11),
  `TestBootRefusesTheConfigWhoseFailedCoreHung` (the same SHA-256 and
  version: the core does not start, `fatal` with the reason; an explicit
  start is accepted and removes the record),
  `TestBootStartsTheConfigUnderAnotherVersion`,
  `TestBootRefusesWithARecordWithoutVersion` (a record of the old format
  counts as the same version), `TestBootStartsAnotherConfigAfterAFailedCoreHung`,
  `TestRollbackRemovesTheRecord`. The per-operation test checks that the
  version is recorded with a failed start only.

`common/lxclosewatch/reported_test.go`: the signal follows the report; with
two nested watchdogs it waits for the inner one, or for its stop; a fire
that writes no report, a past close and a cancelled subscription give no
signal; a watchdog without a logger is not counted. The existing tests of
the package pass unchanged.

`box_close_observer_lx_test.go`, on a real box: without an observer a start
and a close work as before; with one, `Close` is reported begin then end, a
failed `Start` reports the begin and end of its own close, and a second
`Close` of that box reports again; a removed observer is not called.

`lxd/service_linux_test.go`: the printed procd recipe carries
`procd_set_param respawn 600 5 10` and `term_timeout 50` (rule 10);
`TestServiceStopCoversTheDeadline` keeps the second above the sum it is made of. The installer passes `sh -n`.

Checked red against a build without its part: the deadline never firing
(the per-operation, report and hard-limit tests fail), the boot rule
removed (the refusal test fails), the version not compared (the
another-version test fails), `interrupted_apply` not reset (the boot after
an apply test fails), the report signal removed from the
watchdog (four signal tests and the report test fail), `install` emptied
(the observer test fails), the marked line removed from `Box.Close` (the
box observer tests, the observer test and the failed-start test fail).

Stands with a real daemon process and a test build whose close hangs on a
marker file ([HISTORY](HISTORY.md)) cover what these tests do not: the
`install` call in `Run`, the label of the service stop, the close inside a
failed start on a rollback, a boot and an apply. On macOS a wrapper loop
stood for the init system; on NanoPi (OpenWrt 25.12) procd did: it brought
the daemon back after each of seven exits in a row with `respawn 3600 5 0`,
and left the service down after the sixth with a bare `respawn`.

Not checked: launchd and the Windows service with a real hang; a router
with a live tailnet.

## 7. Files

- `box.go` (upstream) — one marked line at the top of `Box.Close`, before
  the quiesce block: `defer s.observeCloseLx()()`.
- `box_close_observer_lx.go` (new) — the process-wide observer of
  `Box.Close`; without one installed, one atomic load.
- `common/lxclosewatch/watchdog.go` — the watchdog counts itself armed,
  stopped and reported; its log text and order are unchanged.
- `common/lxclosewatch/reported.go` (new) — `Reported()`, the signal that
  the reports are written.
- `lxd/close_deadline.go` (new) — the deadline, the operation labels, the
  line, the record, the boot rule, the status field.
- `lxd/store_close_timeout.go` (new) — `core_close_timeout.json` in the
  state directory, written atomically.
- `lxd/apply.go` — the apply, rollback, start and stop calls go under their
  labels; a successful apply, start or rollback removes the record; a
  successful apply resets `interrupted_apply`.
- `lxd/daemon.go` — `Run` installs the deadline; the service stop and the
  boot go under their labels; the boot reads the record and applies rule 8.
- `lxd/admin.go` — `core_close_timeout` in `GET /admin/status`.
- `lxd/service_linux.go`, `scripts-lx/openwrt/lxd-openwrt-setup.sh`,
  `docs-lx/lxd-daemon.md` and its Russian copy — `respawn 600 5 10` and
  `term_timeout 50`, each with a comment (rule 10).
- Tests: `lxd/close_deadline_test.go`, `common/lxclosewatch/reported_test.go`,
  `box_close_observer_lx_test.go` (new);
  `lxd/service_linux_test.go`.
- `.github/workflows/lx-ci.yml` — the step that runs the root package's
  tests by name now also runs `BoxClose`.
