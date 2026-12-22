# Plan

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

The logic is in [ALGORITHM.md](ALGORITHM.md); the code is written by its rules after the owner
approves them.

## Contents

- [1. Where the refusal is made: the router, not sing-tun](#1-where-the-refusal-is-made-the-router-not-sing-tun)
- [2. New files](#2-new-files)
- [3. Edits of upstream files](#3-edits-of-upstream-files)
- [4. Build tag](#4-build-tag)
- [5. Tests](#5-tests)
- [6. Documentation at implementation](#6-documentation-at-implementation)
- [7. The 1.15 line: `auto` and `ipv6_probe`](#7-the-115-line-auto-and-ipv6_probe)

## 1. Where the refusal is made: the router, not sing-tun

The sing-tun fork submodule is not touched. Every stack already carries a reject verdict of
the early pass to the application:

- `flow_dispatch.go`, `judgeAndInstall`: `ActionReject` → `stageReject` → `flow_reject.go`
  builds RST|ACK for TCP and ICMP port unreachable for UDP. The dispatcher sits in front of the
  `system` stack (`stack_system.go`, `dispatchIPv4/6`) and of `gvisor` and `mixed`
  (`LinkEndpointFilter` in `stack_gvisor_filter.go`), and it remembers the verdict for the flow.
- `nfqueue_linux.go` (`auto_redirect`): `ActionReject` for TCP sets the reset mark, for UDP the
  packet goes on into the TUN and gets the dispatcher's answer.

The alternative — in `createFlow` turn `createFlowUnsupported` (no port address of the
version) into a reject — is rejected: it changes upstream behaviour for every config without a
switch, it does not reach TCP behind `sniff` (the early pass stops before the outbound) nor
an outbound that is not a packet port, and it adds a patch to the fork in a hot file of
upstream. The answer of the outbound is computed in the core, from the facts of the
outbound, so the upstream `PreMatchFlow(network, destination)` signature and its upstream
implementations stay as they are: the narrowing of `tcp_lookahead` does not fit through that
signature anyway.

## 2. New files

| File | What |
|---|---|
| `option/lx_fast_fail.go` | `LXFastFail` (`true` / `false` / object) and `LXTCPLookahead` (`true` / `false` / object, `ip_version` list) with their `UnmarshalJSON` and the errors of C5; `resolveLXFastFail` and the cross check C6 over `options.Route.Rules`, called from `ResolveLX`; the resolved form in `LXResolved` |
| `route/fast_fail_lx.go` | the judgement J1–J8, the group resolution of J1, the lookahead steps L1–L4, the log line G1. The facts are asked through a small interface of the package: `FastFailAddressesLx() (inet4, inet6 netip.Addr, mtu uint32, known bool)` (the MTU is for J4) and `FastFailAllowedLx(address netip.Addr) bool`. The judgement with F is the wrapper `preMatchFlowLx` around the upstream `preMatchFlow` |
| `protocol/wireguard/fast_fail_lx.go` | both methods: the cached port addresses (`PortAddresses()` of the transport, served from the config copy) and the static prefix list |
| `transport/wireguard/fast_fail_lx.go` | `AllowedContainsLx`: a binary search over `allowedAddress` (a static sorted list, set at construction, also for a lazy endpoint) |
| `protocol/openvpn/fast_fail_lx.go` | `FastFailAddressesLx` from the session state: `known` only while the tunnel is configured; a pushed `block-ipv6` drops IPv6 |
| `protocol/openconnect/fast_fail_lx.go` | `FastFailAddressesLx` from the session state |
| `protocol/masque/fast_fail_lx.go` (the 1.15 line) | `FastFailAddressesLx` of the `masque-client` endpoint: `address` from the client options in any state; without it the session state, `known` only while the client is `Ready`. The accessor `StaticAddressesLx` sits in `transport/masque/client_lx.go`; no upstream file is edited |
| `option/lx_fast_fail_test.go`, `route/fast_fail_lx_test.go`, `route/fast_fail_hits_lx_test.go`, `*/fast_fail_lx_test.go` in the packages of the facts | the tests of §5 |

## 3. Edits of upstream files

Each one behind `// lx:begin SPEC 187` … `// lx:end SPEC 187` or a one-line `// lx: SPEC 187`,
in a separate commit:

1. `route/route.go`, `PreMatch`:
   - the `sniff` case, before `return continueResult` for TCP: a TCP flow with `tcp_lookahead`
     turned on and an IP version the line admits enters the lookahead and goes to the next rule
     (L1); a `reject` rule in the lookahead keeps its upstream verdict (L3);
   - the head of the action switch: in the lookahead the step is done by `route/fast_fail_lx.go`
     (L3), the upstream cases are not entered;
   - after the rule loop, before the call for `route.final`: in the lookahead — L4.
   The result of the lookahead is formed before the deferred [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) counter reads it (H2).
2. `route/route.go`, `PreMatch`: the calls of `preMatchFlow` for the `route` action and for
   `route.final` are replaced by `preMatchFlowLx` — the judgement J with F (U2, T2), `refuse` →
   `PreMatchReject`, then the upstream `preMatchFlow`. `preMatchFlow` itself is not edited: the
   `bypass` branch calls it too, and that branch is not judged (ALGORITHM U2).
3. `option/rule_action.go`: the field `TCPLookahead *LXTCPLookahead json:"tcp_lookahead,omitempty"`
   of `RouteActionSniff`.
4. `route/rule/rule_action.go`: the field of `RuleActionSniff` and its copy in
   `NewRuleAction`.
5. `route/router.go`: the resolved `lx.fast_fail` read once from the context in `NewRouter`.
   If a context lookup per new flow proves cheap enough in the benchmark of §5, this edit is
   dropped.
6. `option/rule.go`, `Rule.UnmarshalJSONContext`, a short block: the check of `tcp_lookahead` on the raw JSON of
   the rule. The rule action reaches its decoder through `badjson`, whose re-marshal drops an
   empty list: without this line `{"ip_version": []}` would silently mean "both versions, no
   check" instead of the error of C5.

`option/lx.go` is our file: the `FastFail` field of `LXOptions` and the call in `ResolveLX` go
behind `// lx:` like the other sub-blocks.

The merge zone: `PreMatch` and `preMatchFlow` of `route/route.go` (upstream changes this file
often; the blocks of [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) are already there), the struct `RouteActionSniff`. On the 1.15
line `PreMatch` has the same form, the transfer is a cherry-pick.

## 4. Build tag

None, by CONSTITUTION §3.2: the keys are off by default, and a config without them behaves as
upstream. The isolation is the lx files of §2 and the marked blocks of §3. The [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md)
counters stay behind `with_lx_command` as now.

## 5. Tests

- Option tests: every form of C1–C4, every error text of C5–C6, the canonical form C8.
- Early pass tests with fake outbounds and the real `Router.PreMatch`: the scenarios S1–S20,
  one test per rule with its number in the name (`TestFastFail_L3_Reject`, …); a red run
  without each upstream insertion.
- The judgement of a lazy and of a torn-down WireGuard endpoint: no build, no wake (J3, I3).
- The [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) counters under fast-fail: H1–H4 (build with `with_lx_command`).
- A benchmark of `PreMatch` with and without fast-fail.
- `./route/`, `./option/` and `./protocol/wireguard/` are already in the lx-ci lists; the tests of
  `./protocol/openvpn/` and `./protocol/openconnect/` are added to them.
- The NanoPi stand by the matrix of `.work/v6-stand-2026-12-19/` (stacks `system`, `gvisor`,
  `mixed`; exits WireGuard without IPv6, `direct`, VLESS without IPv6; `sniff` first with and
  without `tcp_lookahead`; TCP to `:80`, `:443`, dual stack, UDP over IPv6): through a
  subagent, after telling the owner (he switches the Mac's exit on the router).
- A build of L×Box with this core on the Android emulator, `system` stack: TCP over IPv6
  refused and moved to IPv4; whether an application gets "connection refused" on UDP from the
  ICMP.

## 6. Documentation at implementation

- `docs-lx/lx-config.md` / `.ru.md` — the `lx.fast_fail` block and the `tcp_lookahead` key,
  with the recommendation for generators: refusals without a name above `sniff`.
- A line in `docs-lx/lx-changelog.md` in the section of the release.
- FEATURE 023 status, the Roadmap, the feature index.

## 7. The 1.15 line: `auto` and `ipv6_probe`

Branch `lx-1.15`; starts only after the owner approves ALGORITHM §10. The 1.14 line does not
change. The files of §2 already exist on `lx-1.15` (`route/fast_fail_lx.go`,
`option/lx_fast_fail.go`, `protocol/{wireguard,openvpn,openconnect,masque}/fast_fail_lx.go`);
the work extends them and adds lx files, without new upstream insertions where an existing
`// lx: SPEC 187` block can carry it.

1. **The form.** `option/lx_fast_fail.go`: the object `{auto, ipv6_probe}` with defaults for a
   key not named (K1–K5), the error texts of K6, the key `network` of `tcp_lookahead` and the
   cross check K8, the canonical form K9. `exclude: []` must reach the parser as an empty list
   (`badjson`, §3 item 6). Option tests per rule number; the flat form of the 1.14 line as a
   red case.
2. **The facts of `auto`.**
   - `network` (AU3): read the network list the main pass checks in `resolveOutbound`, plus
     `socks` 4/4a without `udp_over_tcp`; no new interface on outbounds if the existing one
     gives the list.
   - `direct` (AU1): the addresses of `bind_interface` or of the default interface from the
     interface monitor, cached and taken again on its callback; scopes by the destination.
   - `socks` 4/4a (AU1): from the options of the outbound, in an lx file of `protocol/socks`.
   - `tailscale` (AU2): the routes of the current netmap, in an lx file of the endpoint.
3. **The probe.** A new lx file in `route/` (for example `route/fast_fail_probe_lx.go`): the
   mark per outbound object (PR2), at most one probe per outbound (PR5), the TLS 1.3 handshake
   with X25519MLKEM768 through `DialContext` of the outbound to all `addresses` at once (PR4),
   `ttl` and the reset (PR6, PR7), the log lines (PR10). The judgement reads the mark without
   waiting (§10.7).
4. **The trigger.** "The first bytes through the node over IPv4": a hook after the first read
   of a routed connection, on the pattern of the first-byte hook of
   `round_robin` in [SPEC 019](../019-URLTEST/SPEC.md) (`protocol/group/urltest_rr_firstbyte_lx.go`) and the
   dial hooks of [SPEC 139](../139-CONNECTION_TEST/SPEC.md) in `route/conn.go`; it costs nothing
   after the first read. "The first IPv6 flow": from the judgement itself (PR3).
5. **The reset.** `direct` and tunnels out of `exclude`: on the interface monitor callback and
   when the outbound under `detour` resolves differently; proxies: only a new outbound object.
6. **Tests.** The scenarios S23–S40 with the rule numbers in the names; the probe against a
   local TLS server on `::1` through a fake outbound, a server that answers and one that keeps
   silent; the trigger once per outbound; `go vet`, `gofmt`, packages green with `LX_TAGS` and
   without tags; new packages (`./protocol/socks/`, `./protocol/tailscale/`) added to the lx-ci
   lists if their tests are not there.
7. **Stands.** A node without IPv6 and a path that cuts large IPv6 packets (`masque-client` over
   HTTP/3, MTU 1440, out of `exclude`): IPv6 refused, the application answers over IPv4; through
   a subagent, after telling the owner.
8. **Documentation.** `docs-lx/lx-config.md` / `.ru.md` (the 1.15 form), the changelog line of
   the 1.15 release, FEATURE 023, the generators of L×Box (the form of the 1.14 line does not load
   on the 1.15 line).
