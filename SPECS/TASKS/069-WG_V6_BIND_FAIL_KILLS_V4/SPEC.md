# SPEC: 069 — WG_V6_BIND_FAIL_KILLS_V4

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

**Touches:** P10 — this task owns the promise (a per-family bind failure must not kill the sibling family); P1 — the registry entry carries the removal condition. Adjacent [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) is not modified, but every one of its rebind triggers goes through the same `Open` path this task fixes.

| Field | Value |
|------|----------|
| Type | B (bug) — upstream `wireguard-go` behaviour gap (`StdNetBind.Open`), triggered by an upstream `sing` asymmetry on Windows; kills all WG/AWG endpoints on affected machines |
| Status | D (done) — fix + unit tests green (darwin, `-race`), `GOOS=windows` cross-build and vet clean (vet warnings are pre-existing upstream RIO code); not run on the reporting client's machine, in the field since `v1.14.0-lx.27-rc.1` with no reports, closed by the owner on 2026-09-24 |
| Branch | `lx` |
| Base | superproject `53a0a51d7`, submodule `wireguard-go` `334cad0` (`lx-awg2-v005`) |
| Related | [041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) (its give-up/early/nudge triggers multiply the exposure of this bug), [026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) (same file, both bind paths), [010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) (prior `conn/` hotfix, since removed) |

**Touches (code), the 1.15 line:** the predicate `familyUnavailable` in our fork `submodules/sing-wireguard`
([`udp/family_lx_windows.go`](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/udp/family_lx_windows.go), `udp/family_lx.go`), asked by
`ListenPair` in `udp/listen.go`. The 1.14 line: fork submodule
`submodules/wireguard-go` only — `conn/bind_std.go` (`Open`, marker `// lx: SPEC 069`), new
`conn/lx_family_default.go` + `conn/lx_family_windows.go` (platform predicate) with tests.
The rest of the sing-box tree and `sing` are not touched.

## Contents

- [Problem (field report, 2026-08-14)](#problem-field-report-2026-08-14)
- [Root cause (full chain)](#root-cause-full-chain)
- [Fix](#fix)
- [What was not done, and why](#what-was-not-done-and-why)
- [Verification](#verification)
- [Removal condition (P1)](#removal-condition-p1)

## Problem (field report, 2026-08-14)

On a Windows machine (desktop launcher, core `1.14.0-lx.25-rc.1`) every
WireGuard/AmneziaWG endpoint did not work from the moment the core started. The log has
this pair of lines for each endpoint:

```
ERROR endpoint/wireguard[ansi-sweden-awg]: unable to update bind: listen udp6 [::]:55449: An invalid argument was supplied.
ERROR endpoint/wireguard[ansi-sweden-awg]: peer(CCF8…30V0) - failed to send handshake initiation: address family not supported by protocol
```

The handshake never leaves the machine. The profile is IPv4-only (server
`13.140.10.218:32535`, client address `10.8.1.35/32`). An info-level capture
tied the failure to the first route event, before `sing-box started`:

```
15:44:50 INFO  network: updated default interface Беспроводная сеть, index 9
15:44:50 ERROR endpoint/wireguard[ansi-sweden-awg]: unable to update bind: listen udp6 [::]:52593: An invalid argument was supplied.
15:44:52 INFO  sing-box started (1.84s)
```

### Machine portrait (established from `netsh`, two captures)

- Default interface is Wi-Fi «Беспроводная сеть», ifIndex 9 — and that
  index is absent from `netsh interface ipv6 show interface` in both captures. The
  adapter has the IPv6 protocol unchecked: it does not exist in the v6 stack.
- No interface on the machine has a global IPv6 address (`show address`:
  link-locals and one Amnezia ULA only). The host has no external IPv6
  connectivity.
- Such machines are common: corporate images and "network optimizer" tools uncheck
  IPv6 on the adapter.

### Ruled out experimentally during diagnosis

- `"::/0"` in `peers[].allowed_ips` — removing it changes nothing (two
  endpoints, with and without, fail identically). Allowed-IPs are inner
  routing; the failing socket is the outer bind.
- TUN without an IPv6 address — adding `fdfe:dcba:9876::1/126` to the TUN
  did not help (the failing setsockopt targets the Wi-Fi adapter, not
  the TUN) and made things worse: the OS started resolving AAAA and dialing
  v6 (`dial tcp [2a00:…]: An invalid argument was supplied` on direct-out —
  0 such dials in the log before the address, 8 and 6 after).
- `SetSinglePeerMode()` — a no-op on Windows (`msgx_default.go`), the
  darwin-only implementation is irrelevant here.
- "The monitor picked our own TUN as default" — refuted by the info log
  (index 9 is the physical Wi-Fi).
- [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) self-heal as the driver — refuted: all bind errors in all
  captured logs are the `InterfaceUpdated` format (`unable to update
  bind`); the self-heal path logs `Failed self-heal rebind (trigger=…)`
  and there are no such lines. The failure reproduces on the plain
  upstream path; 041 merely adds more visits to the same broken code.

## Root cause (full chain)

This is the analysis of the 1.14 line, on `wireguard-go`. The 1.15 line has the same weak spot:
the interface bind of step 1 is there (`UDPListenerControl` of the endpoint's dialer), upstream's
`ListenPair` tolerates only `EAFNOSUPPORT`, and `Transport.Bind` closes the old sockets before it
opens the new ones.

1. **sing-box wires an interface-bind control into the WG listener.**
   `DefaultDialer.UDPListenerControl()` (upstream-identical code) hands the
   dialer's listener control — which includes
   `NetworkManager.AutoDetectInterfaceFunc()` — to
   `conn.NewStdNetBind(listenerControl)`
   (`transport/wireguard/endpoint.go:271`). Every socket the bind opens is
   bound to the current default interface.

2. **On Windows that bind is `setsockopt(IPV6_UNICAST_IF, ifIndex)`** —
   `sing/common/control/bind_windows.go`. The syscall requires the target
   interface to be part of the v6 stack. Index 9 is not → **WSAEINVAL**
   («An invalid argument was supplied»), deterministically, on every call.

3. **An upstream `sing` asymmetry lets the error escape only for `[::]`.**
   The same `bind_windows.go` swallows a `bind6` failure when the listener
   address is the `""` wildcard (comment: *"workaround for windows disable
   interface ipv6"* — the author knew this exact machine state), but returns it for an explicit address. `listenNet` in `wireguard-go`
   formats the v6 wildcard as `"[::]:port"` → the hard branch → the error
   reaches `Open`.

4. **`StdNetBind.Open` tolerated only `EAFNOSUPPORT` as a per-family
   failure** (`conn/bind_std.go`). WSAEINVAL is not it, so `Open` closed
   the already open, working v4 socket and returned the error.

5. **`Device.BindUpdate` closes the old bind before opening the new one**
   (`device/device.go:748`). By the time `Open` fails, the previous
   sockets are gone; `BindUpdate` sets `netc.port = 0` and returns. The device
   is left with no sockets. Every subsequent
   `Send` finds `s.ipv4 == nil && s.ipv6 == nil` → `EAFNOSUPPORT` → the
   second log line. Handshake retries go to a dead bind forever; the next
   route event repeats the same failure.

6. **Exposure.** Upstream walks this path only on route events — rare, and
   the first one arrives during startup on this machine, so the tunnel is
   dead from t=0. Our [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) adds give-up/early/nudge rebinds on top:
   more visits to the same broken path (though, per the logs, the field
   incident is fully explained by `InterfaceUpdated` alone).

Secondary latent defects found in the same block while fixing:

- **Unconditional `v4conn.Close()`** in both the `EADDRINUSE` retry branch
  and the v6-error branch — a nil dereference whenever v4 had itself
  degraded away (possible upstream too: v4 `EAFNOSUPPORT` + v6 `EADDRINUSE`).
- **Port clobber on the degradation path**: `v6conn, port, err =
  listenNet(…)` returns `(nil, 0, err)` on failure, so the multi-assignment
  wipes the surviving v4 socket's port with 0 and `Open` reports port 0 to
  the device. Latent in the upstream `EAFNOSUPPORT` path as well; found by our own unit test.

## Fix

On the 1.15 line (`sing-wireguard`) the tunnel on Windows listens on the family that opened:

- the failure of one family leaves the other one working when it means "no such family here": the
  codes of the 1.14 predicate, `WSAEINVAL`, `WSAEADDRNOTAVAIL` and `EAFNOSUPPORT`. Any other error,
  a busy port among them, fails the start;
- the port is taken from the socket that exists;
- on other systems only `EAFNOSUPPORT` is tolerated, as upstream;
- the degradation is silent. It shows at the point of use: a send towards the missing family
  gives `no UDP socket for <address>`.

A tunnel with `detour` does not listen and is not affected.

### The 1.14 line

One mechanism: a platform predicate deciding "this error means the address
family is unavailable here", used symmetrically for both families.

```
conn/lx_family_default.go   (!windows)  EAFNOSUPPORT               — bit-for-bit upstream
conn/lx_family_windows.go   (windows)   EAFNOSUPPORT | WSAEINVAL | WSAEADDRNOTAVAIL
```

- `WSAEINVAL` — the reported case: interface-bind control on an adapter
  outside the v6 stack.
- `WSAEADDRNOTAVAIL` — the same machine state reached via a globally
  disabled v6 stack (registry `DisabledComponents`), where the wildcard
  bind itself fails.
- Non-Windows behaviour is unchanged: on Unix an `EINVAL` from bind is an error of the
  call itself and fails the whole `Open` (covered by `TestOpenStillFailsOnEINVAL`).

`Open` changes (`// lx: SPEC 069`):

- both family filters go through `bindFamilyUnavailable(err)`;
- `v4conn.Close()` in both error branches is nil-guarded;
- the surviving v4 port is captured before the v6 listen and restored when
  the v6 listen fails on the degradation path (the clobber above);
- if both families are unavailable, `len(fns) == 0` → the existing
  `return EAFNOSUPPORT` — `BindUpdate` reports as before.

Degradation is silent, matching the upstream `EAFNOSUPPORT` precedent
(`Open` has no logger). The failed family is visible at the point of use: a `Send` toward a v6 endpoint returns `EAFNOSUPPORT`.

### Behaviour after the fix on the reported machine

`Open` keeps the v4 socket, handshakes leave on IPv4, the tunnel comes up
with no user-side configuration change. The v6-family sockets do not
exist — the same state as on a host with no v6 stack, and WireGuard works with it.

## What was not done, and why

- **No error-swallowing wrapper around `UDPListenerControl` in sing-box**
  (earlier candidate, rejected). Swallowing the control error would
  produce a v6 socket that exists but is *not bound to the default
  interface*; under `auto_route` its egress follows the routing table into
  our own TUN — a silent routing loop for any future v6 endpoint. So the unusable socket is not created at all.
- **The `sing` submodule asymmetry (`""` vs `"[::]"`) is left to
  upstream.** With the predicate in place the asymmetry is harmless to us,
  and we keep zero patches in that submodule.
- **v6 dial errors on direct-out are not touched.** `dial tcp [2a00:…]:
  An invalid argument` is a correct "no v6 through this interface" signal
  on this machine; masking it belongs to DNS strategy (`ipv4_only`), not
  to the dialer.
- **No retry of a failed socket reopening** (both `InterfaceUpdated`
  and the self-heal of [SPEC 041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) log and give up, leaving the tunnel
  without a socket until the next trigger; the same on both lines). A separate problem, out of scope: a retry
  goroutine has to negotiate the `resumeMu` idle-suspend machine
  ([SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md)/[030](../030-FAST_BOX_SHUTDOWN/SPEC.md)) and deserves its own design. This fix removes the known
  deterministic cause of that failure.

## Verification

On the 1.15 line `TestFamilyUnavailable` checks the codes, on Windows in lx-ci; such a machine has not
been tried. The list below is the 1.14 line.

- **Unit, cross-platform** (`conn/lx_family_test.go`, darwin `-race`
  green):
  - `TestOpenKeepsV4WhenV6FamilyUnavailable` — injected family failure on
    `udp6`; `Open` succeeds, v4 socket present and carries
    packets (loopback sink), v6 `Send` returns `EAFNOSUPPORT`, port ≠ 0
    (this assertion is what caught the port clobber);
  - `TestOpenKeepsV6WhenV4FamilyUnavailable` (env-gated on v6 presence);
  - `TestOpenFailsWhenBothFamiliesUnavailable` — both gone →
    `EAFNOSUPPORT` as before.
- **Unit, per-platform predicate:**
  - `!windows`: `EAFNOSUPPORT` true; `EINVAL`/`EADDRNOTAVAIL`/`EADDRINUSE`
    false; plus `TestOpenStillFailsOnEINVAL` covering the unchanged Unix
    contract;
  - `windows`: `WSAEINVAL`/`WSAEADDRNOTAVAIL`/`EAFNOSUPPORT` true (wrapped
    forms included), `WSAECONNREFUSED`/`EADDRINUSE` false; plus
    `TestOpenKeepsV4OnWSAEINVAL` — the field scenario end-to-end, red on
    the pre-fix base (runs on a Windows host/CI).
- **Builds:** darwin `go build`/`go test ./conn/ -race` green;
  `GOOS=windows go build ./conn/... ./device/...` green; `GOOS=windows go
  vet ./conn/` — only pre-existing upstream RIO `unsafe.Pointer` warnings
  (`bind_windows.go`, untouched).
- **Superproject:** `go build ./transport/wireguard/ ./protocol/wireguard/`
  and `go test ./transport/wireguard/` green via the local `replace`.
- **Pending (field):** a build on the reporting client's machine — expect
  the error pair gone and the handshake leaving on IPv4 with no adapter
  changes. In a core before `v1.14.0-lx.27-rc.1` the client-side workaround is: re-enable the
  IPv6 protocol checkbox on the default adapter (puts it back into the v6
  stack, making `IPV6_UNICAST_IF` valid); with no external v6 on that
  network, `"strategy": "ipv4_only"` in DNS is the correct configuration
  either way, and the `fdfe::` TUN address should be reverted.

## Removal condition (P1)

Upstream `sing-wireguard` makes `ListenPair` survive the failure of one family beyond
`EAFNOSUPPORT`: then the predicate is removed. Watch the error handling
in `udp/listen.go` on every submodule bump. On the 1.14 line the same place is the `listenNet` calls in
`conn/bind_std.go`: an upstream rewrite of that block silently drops the patch (three-way merge, our
authorship). The `sing`-side asymmetry healing (`"[::]"` treated like `""`) would also
defuse the reported case but does not by itself lift the fix: any
other stable per-family error would recreate the same socketless device.
