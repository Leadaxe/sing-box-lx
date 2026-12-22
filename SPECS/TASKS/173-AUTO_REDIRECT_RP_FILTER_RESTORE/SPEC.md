# SPEC: 173 — AUTO_REDIRECT_RP_FILTER_RESTORE

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream: sing-tun zeroes `rp_filter` and does not restore it |
| Status | I (implemented) — released in `v1.14.7-lx.46`; verified in a network namespace on an ubuntu runner; not run on a router |
| Touches | Linux with `auto_redirect` (OpenWrt routers through the launcher, Linux desktop), tags `v1.14.6-lx.41` … `v1.14.7-lx.45`; fixed in `v1.14.7-lx.46`. Android and macOS — no |
| Decision | owner 2026-12-02: take it into lx.47; it went in earlier, in lx.46 (sing-tun `a7cbc75`). Owner 2026-12-09: the change of values is written to the log (§Contract, item 5), shipped in `v1.14.8-lx.53`; we do not restore after an emergency stop |

## Problem

When a tun with `auto_redirect` starts, sing-tun writes `rp_filter=0` into all entries of
`/proc/sys/net/ipv4/conf`: `all`, `default`, `lo` and every interface. After
sing-box stops, the values were not restored, and the reverse path check on the
machine stayed off until reboot. On OpenWrt `all` and `default` are 1 by default,
so after the core stops the router lost its protection against source address
spoofing with no message in the log.

## Where the defect is

- `submodules/sing-tun/redirect_linux.go`, `enableForwarding`: a loop over
  `/proc/sys/net/ipv4/conf/*` writing `0`. It came with upstream's `7247a83`
  (2026-11-29). Two minutes before it, upstream, in commit `0ec7ffa`, removed
  the restoration of the forwarding keys on close, deliberately; rp_filter
  was added already without restoration. The reason is not named in commits or issues.
- In `up/dev` of sing-tun (f1dd9d4) it is the same.
- Not a defect: `tun_linux.go` sets `rp_filter=2` on its own tun, and
  `protocol/bridge/netfilter_linux.go` on its own interface; the keys disappear
  together with the interface. Pure `auto_route` does not touch the global keys.

## Contract

1. Before zeroing, the nonzero `rp_filter` values of all `conf` entries are
   remembered, except the own TUN: sing-tun itself sets its value, and the key
   disappears together with the interface.
2. When the last auto-redirect in this network namespace is closed (a shared
   registry per process, keyed by `NetNs`), the values are restored.
3. A key is restored only if it still holds `0`: one changed by someone while
   running is not touched.
4. `ip_forward`, ipv6 `forwarding`, `accept_ra` stay as in upstream —
   enabled after closing.
5. The change of values leaves a trace in the inbound log (owner's decision
   2026-12-09), at level `info`:
   - before writing `0`, if there is something to remember:
     `auto_redirect: setting rp_filter to 0 (was: all=1, default=1, eth0=2)` —
     the keys that this start remembered, and their values;
   - if nothing is remembered in the network namespace (all keys except the own TUN are already `0`):
     `auto_redirect: rp_filter is already 0 everywhere, nothing to restore on stop`.
     This is the trace of an emergency stop of a previous run, or of a machine without
     a reverse path check. A second auto-redirect of the same process in the same
     namespace that finds the first one's zeros does not write the line;
   - on restore: `auto_redirect: rp_filter restored (all=1, default=1, eth0=2)` —
     only the keys actually written. Keys changed by someone while running
     are listed at the end of the same line:
     `; left alone, changed while running: eth0=1`; if not a single one is restored,
     the line starts with `auto_redirect: rp_filter not restored`;
   - a write rejected on restore is a `warn`:
     `auto_redirect: restore rp_filter of eth0 to 2: <error>`;
   - the key of a vanished interface is skipped without a line; when
     there was nothing to remember, stopping writes nothing.
   The order in the lists: `all`, `default`, then the interfaces by name.

Limits: interfaces created while running inherit `default=0` and
keep it; on SIGKILL or a process crash there is no restoration.
An overlap of two sing-box processes is not supported, but does not occur either:
`sing-box run` (SIGHUP), the daemon (`StartOrReloadService`, lxd `/admin/apply`)
and the launcher (classic, procd `stop → start`) close the old core before the start
of the new one.

## Implementation

The sing-tun fork (`Leadaxe/sing-tun-lx`, branch `lx`, `a7cbc75`): a new file
`redirect_rpfilter_linux.go` (`saveRPFilter`, `restoreRPFilter`) and three
`// lx:` insertions in `redirect_linux.go` — a call to save in
`enableForwarding` and to restore in both branches of `Close` (in the nft branch —
inside `runInNetworkNamespace`). The log lines (item 5 of the contract) are written
in the same place, in `saveRPFilter` and `restoreRPFilter`, through the auto-redirect logger;
there are no new insertions in an upstream file. The line about the change is written before the
write itself, hence "setting" in it; a write that the Linux kernel rejected is
flagged by the upstream code right away with the warning `write /proc/sys/…`.

## Removal condition

Upstream starts restoring `rp_filter` when auto-redirect closes or
stops zeroing it. On the sing-tun merge check `enableForwarding` and
`Close` in `redirect_linux.go`. The `lx-1.15` line has the same zeroing and
the same change of ours, with the same removal condition.

## Acceptance

A GitHub Actions Ubuntu runner, a separate network namespace with a veth, initial
values `all=1 default=1 lo=0 vn=2` (run 46935348852):

| Scenario | lx.45 after stop | with the change |
|---|---|---|
| start → stop | `all=0 default=0 vn=0` | the original ones |
| start → SIGHUP → stop | `all=0 default=0 vn=0` | the original ones |
| `vn` changed by hand while running | `all=0 default=0 vn=1` | `all=1 default=1 vn=1` |

Not run live: the iptables branch (OpenWrt without fw4), the tun's own `netns`
option, two auto-redirects in one process.

The log lines (item 5) are verified by the `TestRPFilterLog*` tests in
`redirect_rpfilter_linux_test.go` of the fork: a directory in a temporary folder
instead of `/proc/sys/net/ipv4/conf`, the texts of the lines are compared verbatim —
save and restore, all zeros, the own TUN, a second owner, a changed and a
vanished key, a rejected write. The tests run in `lx-ci` (Linux) and
were run on NanoPi. With a real `/proc` and a running `auto_redirect`
the lines were not captured live.

## Possible development (not doing)

The owner's decision 2026-12-02: recorded as an option, not taken into work.
The owner's decision 2026-12-09: we do not do restoration after SIGKILL and a crash,
the topic is closed; instead — a trace in the log (item 5 of the contract).

**Restoration after SIGKILL and a crash (closed).** The original values live
only in the process memory. After SIGKILL (procd finishes with it on the `stop`
timeout, the launcher — after the soft stop timeout), a crash or OOM the keys
stay `0`. The next start finds zeros, has nothing to remember, and after a
clean stop the protection does not come back either — until reboot. It is solved by
a state file in `/run` (tmpfs, cleared by a reboot together with
`sysctl`): on saving, the original values are written there too; if the file already
exists, the values are taken from it, not from the current zeros; on restoration
the file is deleted. About 30 lines in `redirect_rpfilter_linux.go`, with no new
insertions in an upstream file. Check: SIGKILL → start → stop → the values are
the original ones.

**Rejected: relaxing only some of the interfaces.** Only its own tun
will not do: the effective value is `max(all, interface)`, so `all`
still has to be lowered, and the redirected packets are dropped on the
input interface (LAN), not on the tun. The loose mode `2` instead of `0` will not
do either: WireGuard and other tunnels often have routes in separate policy routing
tables, and the source check in loose mode may not find them
(owner 2026-12-02). So while running — `0` everywhere, as in upstream.
