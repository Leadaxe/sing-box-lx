# SPEC: 060 — TLS_FRAGMENT_AUTO_ON_DETOUR

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [019-SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.md) · [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — `lx.sniff_guard`: protecting TLS and QUIC from destination substitution by SNI; one config block that learns from connection outcomes instead of two earlier mechanisms |
| Status | C (complete) — accepted by the owner 2026-11-14. The code is in `lx` since 2026-11-13, released in `v1.14.4-lx.34`: the build under `LX_TAGS` and without tags is clean, tests of the affected packages are green, the loopback stands of §6 and the AmneziaWG stand have passed ([TEST_PLAN.md](TEST_PLAN.md)), remarks of the acceptance check are fixed ([IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md) §6). Not checked on a live network: masque/WARP through a sniffing relay, a router with a transparent proxy. The earlier mechanisms are in [HISTORY.md](HISTORY.md) |
| Zone | the shared TLS layer, the datagram layer of QUIC clients, the outbound wrapper at registration, the root `lx` block |
| Build tag | — |
| Source | [LxBox#215](https://github.com/Leadaxe/LxBox/issues/215) (the default under `detour` gets in the way on a network where the detour leads to `direct`); discussion with the owner 2026-11-12/13; cross-check with the Xray-core code `c456141` |

What the feature does, its promises and the full set of keys are in [FEATURE 019](../../FEATURES/019-SNIFF_GUARD/FEATURE.md).
Here: how it is built in code, what is removed and how it is verified.

## Contents

- [1. What is removed](#1-what-is-removed)
- [2. Config](#2-config)
- [3. Path label](#3-path-label)
- [4. Decision and retry](#4-decision-and-retry)
- [5. `sni_mismatch`](#5-sni_mismatch)
- [6. Verification (DoD)](#6-verification-dod)
- [7. Open items](#7-open-items)

## 1. What is removed

| Before | After |
|---|---|
| ClientHello split by default when the node has a `detour` in the config: the `DialedThroughDetour` flag is carried as a field through `ClientOptions` in eight protocols, the decision is in `applyDetourFragmentDefault` | No default (P1). The field and the function are deleted; the protection decision comes from the path label through the dial context |
| `lx.quic_sniff_decoy` `{mode, outbound_type, detour_type, send}` and the `clean → armed → decoy` memory per "consumer + relay type" pair | The key is a load error. The memory is a shared label per relay tag and protocol (§3) |
| `send: retry` / `always` | Gone: "always" = start state `suspect`, "after a failure" = start state `clean` |
| A conn with an unknown carrier was treated as "not suitable" | Kept: the path is unknown — no protection and no label (§3) |

**Transition.** There is no backward compatibility. The earlier mechanisms go away differently:

- `lx.quic_sniff_decoy` in a config is a load error, visible at once;
- the default under `detour` disappears silently: a config without the block loads, but TLS nodes
  through sniffing relays (the 38/38 matrix from [TEST_PLAN.md](TEST_PLAN.md)) stop coming up.
  Everyone who writes a config is affected: LxBox, singbox-launcher, hand-written configs.

So the task includes: the first line of the release notes and of `docs-lx/lx-changelog.md` is
about the removed default, with a ready replacement block; `docs-lx/lx-config.md` / `.ru.md` §13
is rewritten for `lx.sniff_guard`; the core bump in LxBox and in the launcher goes together with
their config generators.

What stays: an explicit node-level `record_fragment: false` as the node's choice ([156](../156-RECORD_FRAGMENT_EXPLICIT_FALSE/SPEC.md)); the split itself on the 1.15 line is one key, `fragment: "segment" | "disorder" | "record"`;
the record of the dial carrier (type and tag of the nearest non-group outbound) and the check
"a core socket under conn" — the path detection rests on them; the QUIC seams of masque,
hysteria2/tuic, trusttunnel, XHTTP and AmneziaWG — only the source of the decision changes; the
30 s window by which the hysteria2/tuic seam judges the handshake outcome inside `sing-quic` — it reports to the label store.

## 2. Config

The shape and semantics of the keys are in FEATURE 019, section "Controlled parameters". For
implementation:

- `option`: a new `lx.sniff_guard` structure; strict parsing (an unknown key is an error);
  `nodes.sni_mismatch` without the key (and without a `nodes` block) is `true`, only an explicit
  `false` removes the filter; `outbound_type` is a union `false | []string`; `true`, an empty list
  and an unknown type are errors, a known type without protection support is allowed; a
  `detour_type` map with the key `"*"` and values `never|clean|suspect`; groups as keys are
  forbidden, an unknown type is a load error.
- An empty `outbound_type` list is caught on raw JSON, before the general parsing: badjson
  collapses `[]` into nil, and after parsing it is indistinguishable from "no key" (that is, from
  "no filter"). Tested with a live `box.New`, not by reading the structure.
- `delay` is a positive duration; zero and negative are errors; there is no lower bound of 200 ms
  (the budget of another sniffer may be shorter).
- `persist: true` without an enabled `experimental.cache_file` is a load error.
- "Load error" here and in FEATURE 019 is an error that `sing-box check` catches. Two checks do
  not fit into the `option` parsing and are done in `box.New`, before anything starts: an unknown
  type in the map (needs the outbound and endpoint registries of the build — as it was for
  `lx.quic_sniff_decoy.detour_type` in `box_lx.go`) and `persist` without `cache_file` (needs a
  neighboring config section). The DoD includes a test of both through `check`.
- `lx.quic_sniff_decoy` is a load error with a hint pointing to `lx.sniff_guard.quic`.
- Canonicalization: a block where both sections have no method is equivalent to no block; `nodes`
  with `sni_mismatch: true` and without `outbound_type` is equivalent to no `nodes`.

## 3. Path label

- **Key:** `direct` or a carrier tag + protocol (`tls` / `quic`).
  - `direct` — a core socket under conn (no detour, a detour to `direct`, a group with `direct`
    selected);
  - the carrier tag — from the carrier record;
  - a non-core socket and no record — the path is unknown: no protection, no label, no retries.
    The decoy policy behaved the same way; silently treating such a conn as direct is not
    allowed — the start policy `direct` would apply to a connection with an unknown path.
- **States:** `never` (no label is kept, no retries, the hook does not intervene), `clean`,
  `suspect`; the start state comes from the section map, then from the shared one.
- **Store:** one per box, key → state and time of the last probe for descent; next to it, for
  each node, a "pending pair": the path key, the decision of the last failed attempt, the time.
  Apply creates a new box — without `persist` the labels on it start from the start states.
- **Who moves the label:** only a node with a mismatched SNI (§5), computed at load regardless of
  the `nodes.sni_mismatch` filter. A node with a matching SNI gets protection by the label only
  with `nodes.sni_mismatch: false` and does not move the label.
- **Personal refusal of a node** — for a node with a matching SNI on a `suspect` label (such a
  node is wrapped only with `nodes.sni_mismatch: false`, by default there is none): a failure
  with protection (an attempt with the handshake mark) yields an attempt without protection — a
  fast retry or a pending pair, by the same mechanism, no more than once per 10 minutes per node.
  A success without protection sets the flag "node × path key → without protection"; the label
  does not change. Symmetrically: for a node with the flag, a failure without protection yields
  an attempt with protection (the same per-node window, one for both directions), and a success
  with it clears the flag — the node follows the label again. Without the reverse pair the refusal would stay forever after a random failure, also for a node that the sniffer harms with a matching SNI
  (the relay's DNS returns a different address for the name). The rules are the same as for the
  label: the handshake mark is mandatory, a pending pair lives 10 minutes. The flag is stored next
  to the pending pairs, lives with the box, is not written to the cache, and is cleared by a key
  reset (network change for local paths, change of the relay fingerprint). On a `clean` label a
  node without the flag does not retry. Setting and clearing write an info line, like a label
  transition.
- **What goes into a pair:** only an attempt in which the handshake took place and the block's
  decision was applied to it (§4, the mark in the context). A dial on a ready session, a node
  with an explicit choice under `override: false`, a node to which the method does not apply —
  are left out.
- **Transition** only by a pair on one node: a failure with decision X, then a success with
  decision ¬X → label = `suspect` if ¬X = "with protection", otherwise `clean`. The node's pending
  pair is reset by any other outcome of an attempt with a handshake on the pair's protocol; an
  outcome on the other protocol leaves it (masque `auto`: the h2 leg on `tls` after a silent h3
  on `quic`).
- **Pending pair:** lifetime 10 minutes; one dial takes it (once taken, the node has no pair until
  its outcome), parallel dials of the same node follow the label and do not touch the pair; the
  outcome of a dial started before the pair appeared does not close it.
- **Probe for descent:** on a `suspect` label an attempt without protection (a fast retry or a
  pending pair) is allowed no more than once per 10 minutes per key. Outside the window a failure
  on `suspect` gives neither a retry nor a pending pair. On `clean` there is no limit: there the
  retry with protection is the node's working path.
- **Reset on network change:** keys `direct` and of carriers without encryption (`socks`, `http`
  without TLS) → start; pending pairs on these keys are dropped. The event is the network-change
  callback that the router already uses.
- **Reset by relay:** the carrier fingerprint is type, address, server port. Within one box the
  config does not change, and applying a new config (both in `lxd` and in libbox) creates a new
  box, so the fingerprint needs to be checked only when the `persist` cache is loaded; without
  `persist` the labels of the new box start from the start states.
- **`persist`:** keys of encrypted carriers are written to the cache file
  (`experimental.cache_file`, a separate bucket) together with the fingerprint on a label
  transition and are read at box start; a record with a different fingerprint or for a tag that is
  not in the config is discarded; a record for a path that the map now declares `never` is not
  applied. The keys from the item "network change" are not written.
- **Log:** an info line per transition: key, old → new, node, outcomes of both attempts of the
  pair.

## 4. Decision and retry

- **Outbound wrapper** at registration is the shared decision point: before the dial it takes the
  path key, decides (the label or the node's pending pair), puts the decision and an empty mark
  into the context; after the dial it reads the mark, classifies the outcome and updates the pair
  and the label. Nodes outside `nodes` get no wrapper. The wrapper repeats the method set of the
  inner outbound one to one (checked by reflection at creation); if the set does not match — for
  example, upstream added a method to a type — the node stays without a wrapper with a warn in the
  log, rather than with a silently hidden method. Groups are not wrapped.
- **A nested dial does not see someone else's attempt.** On the `detour` seam after the carrier
  record the node's attempt is hidden: the relay's handshake is not the node's handshake. The same
  applies to resolving the server's domain inside a dial (DoH/DoT transport).
- **Handshake mark.** The layer that performs the handshake (the TLS hook, the QUIC seam) writes
  into the mark: the handshake took place, the decision was applied or not. A wrapper without the
  mark does not count the outcome and does not retry — this cuts off dials on a ready session and
  target errors after the handshake (HTTP CONNECT, mux stream).
- **A fast error** of an attempt with the mark (not `net.Error.Timeout()`, not
  `context.DeadlineExceeded`, the caller's context is alive) on a node that moves the label — a
  retry in the same dial with the opposite decision, if the probe window allows it (§3). A node
  with a matching SNI retries only on a `suspect` label: without protection while there is no
  refusal, and with protection when there is one (personal refusal, §3).
  **A timeout** — a pending pair, a retry on the node's next dial.
- **TLS:** a hook in the shared `ClientHandshake` (and in `defaultDialer`, which calls the
  handshake bypassing it) reads the decision from the context and wraps the conn with a method
  (`tlsfragment` for `record_fragment`/`fragment`, a new two-piece writer for `delay`). The
  decision travels with the conn, not with the node's shared `Config`: two parallel handshakes may
  get a different shape. The std and uTLS engines (REALITY goes through uTLS) see the wrapped conn
  and do not put their own node-level split on top; for this each of the two engines has a few
  `// lx: SPEC 060` lines, including the flag "the node made an explicit choice" (an explicit
  `false` cannot otherwise be recovered from a ready `Config`). A node without support (naive,
  `engine` apple/windows) or with an explicit choice under `override: false` — the hook does not
  intervene and marks "decision not applied". With `override: true` the hook removes the node's
  `fragment` split and sets the shape by decision, including "no split" on `clean`.
- **QUIC:** the existing seams take the decision not from the decoy policy but from the context;
  the `delay` method is a conn wrapper in `common/lxdatagram`, shared by all seams: the second
  Initial of the first flight (second in order, no later than 100 ms after the first and before
  the first read) leaves no earlier than "first Initial + `delay`". If there was no second Initial
  (the ClientHello fit into one, or the datagrams are obfuscated by Salamander and the Initial
  cannot be recognized), the seam withdraws the attempt's mark: it is not counted and not
  retried — also for an unprotected attempt, otherwise the `clean` path would get empty retries.
- **Where the handshake is relative to the dial** — differs per protocol, and the mark is set by
  whoever performs the handshake:

  | Protocol | Handshake | Retry | Outcome |
  |---|---|---|---|
  | vless, trojan, vmess, shadowtls, http with TLS — without mux | in every dial | in the same dial | dial error |
  | the same with mux, anytls, trusttunnel h2 | when the session comes up; other dials — on a ready one | in the dial that brings the session up | error of the whole wrapper dial, including a target error in the first stream of a new session (§7) |
  | `masque-client` (the 1.15 line) | the endpoint's loop, not a dial: h3 — the UDP dialer `lxdatagram.Dialer` by the node's tag, h2 — the tunnel opening inside `Node.Dial` (`transport/masque/client_lx.go`) | in the seam, one repeat of the tunnel opening | h2 — the tunnel opening error; h3 — by the lifetime of the conn, as in hysteria2 |
  | the temporary tunnel of `handshake_detour` ([204](../204-MASQUE_HANDSHAKE_DETOUR/ALGORITHM.md), O15) | the opening of a tunnel over h2 through the jump server, inside `Node.DialSeries` of the endpoint | in the seam, up to 3 handshakes, two of them protected | the error of the opening; to `clean` only after two protected failures in a row; an opening ended by the endpoint is withdrawn |
  | the `masque` outbound (the 1.14 line) | own seams `connectH3Once` / `connectH2Once`, not through `DialContext` | in the seam: its own `Node.Dial` around one leg attempt; h3 — before the fallback to h2 in `auto` | session bring-up error, without the first stream |
  | trusttunnel with QUIC, XHTTP h3 | own seams when the session comes up | in the seam, its own `Node.Dial` | QUIC handshake error |
  | XHTTP h2 and HTTP/1.1 | when a pooled connection comes up; in `packet-up` after the node's dial has returned | in the seam (`sniffGuardTLSDialer`), its own `Node.Dial` around TCP and TLS | TCP or TLS error, without the first stream |
  | hysteria2, tuic | inside `sing-quic`, with the context of outbound construction, not of the dial; the result is not visible | no | the dialer seam takes the node by tag (`Node.Begin`) and reports: success — by a timer, when the connection has lived 30 s or survived a port hop; failure (closed earlier than 30 s) — at the next new connection. The report goes with the mark of the same attempt, with its network epoch |
  | wireguard (AmneziaWG) | the masquerade packet before the WG handshake | no | does not move the label; the decision (`Peek`): through a `detour` once per socket generation, without one at every handshake (the same stream; `transport/wireguard/handshake_burst_lx.go`) |

  A node protected by its own seam leaves no mark in the outbound wrapper: the inner `Node.Dial`
  replaces the attempt in the context. The hysteria2 port hop is recognized by the hop context
  matching the construction context — this relies on the `sing-quic` internals and is re-checked
  at its bump; the first socket that carries the handshake is protected; the sockets of the next
  hops carry no handshake and are not touched, the realm mode (`ListenPacket`) is not guarded by
  the block.
- **`masque` outbound (1.14), `auto`:** h3 and h2 are different keys (`quic` and `tls`). A quickly failed h3 is
  retried with the opposite decision, then falls back to h2; a silent h3 falls back to h2, and the
  pending pair stays for the next h3 leg.
- **AmneziaWG:** the handshake outcome does not move the label (a handshake retry goes into the
  same UDP stream, the relay has already decided). The `delay` method does not apply to the
  packet — the node goes as without the block. An endpoint with `ip: "quic"` or a non-empty `i1`
  falls under the block; before which packet to send the byte is decided by the packet shape check
  at send time (QUIC-shaped only).

## 5. `sni_mismatch`

Computed when the node is loaded: the name that goes into the ClientHello or Initial (for
REALITY — its `server_name`, with ECH — the outer name) against the `server` host; the rules are
the FEATURE 019 table. REALITY, masque with a WARP profile and AWG QUIC masquerade are always
"mismatch"; `disable_sni` and hysteria2 with Salamander are "match" (the sniffer has nothing to
read). The result is stored on the node and serves two purposes: the `nodes.sni_mismatch` filter
(default `true`: a node with a match is not wrapped) and the right to move the label (§3).

## 6. Verification (DoD)

- Units, config: parsing and errors (including `outbound_type: []` with a live `box.New`, an
  unknown type, `delay` ≤ 0, `persist` without `cache_file`); an unknown type in the map and
  `persist` without `cache_file` are caught by `sing-box check`; canonicalization; the map and its
  override by a section; `sni_mismatch` by the table; the filter default — `true` without the key
  and without a `nodes` block, an explicit `false` removes the filter.
- Units, label: transitions by pairs; a dead node does not move the label; a node with a matching
  SNI does not move the label, on `clean` does not retry, on `suspect` (with
  `sni_mismatch: false`) after "failed with protection, passed without" gets a personal refusal,
  while a node with a masquerade SNI on the same path stays protected; the refusal is cleared by
  the reverse pair and by a key reset, is not written to the cache, the probe window is shared by
  both directions; an attempt without the handshake mark (ready session, target error) does not
  go into a pair; `never` and an unknown path — no protection, no retries; the lifetime of a
  pending pair; two parallel dials of one node — one takes the pair; the probe-for-descent window.
- Units, label life: reset on network change of local keys only; reset on change of the relay
  fingerprint; `persist` — write, read, no local keys in the cache, a record with a foreign
  fingerprint is discarded.
- Units, node keys (P6): an explicit `record_fragment: false` under the block goes without a
  split; `override: true` — a split on `suspect` with a node-level `false`, no split on `clean`
  with a node-level `true`.
- AmneziaWG: the decision comes from the label at the moment the socket is created; the handshake
  outcome does not move the label; `quic.delay` has no effect on the node.
- TLS: the handshake structure on the wire against each method (`record_fragment` — the first
  record does not contain the whole ClientHello; `delay` — the first piece breaks off inside the
  SNI); a server without a sniffer accepts all methods. The Xray sniffer itself — only on a
  stand: copying its code into tests is forbidden by the rule on foreign code.
- Stand, relay: loopback Xray with `destOverride` without `routeOnly` (as in HISTORY, decoy
  §5–6): h2 and h3 through a sniffing relay come up with the `suspect` label; with `clean` the
  first attempt fails, the second passes, a transition is in the log; masque `auto` — the leg
  order from §4.
- Stand, direct path: Xray as a transparent proxy in front of the client (sniffing with
  `destOverride`) — a node with a masquerade SNI without protection goes to the wrong place, with
  `record_fragment`, `delay` and `fragment` it passes.
- The results of both stands are in [TEST_PLAN.md](TEST_PLAN.md), run 2026-11-13; the stand is
  `lx-test/sniffguard/`.
- Without the block the ClientHello is byte for byte upstream's (P1), including through `detour`.
- Documentation and release notes from §1 "Transition".
- Build under `LX_TAGS`, `gofmt`, tests of the affected packages.

## 7. Open items

- The default `delay` value (300 ms) — check on a stand that the Xray budget of 200 ms with jitter
  is covered by it.
- The lifetime of a pending pair and the probe-for-descent window (both 10 minutes) are constants,
  chosen with a margin over the URL-test interval; revisit by field logs of transitions.
- The decoy byte through `socks` with UDP-over-TCP broke the tunnel without a sniffer (report
  2026-11-06) — the cause on the carrier is not analyzed; in LxBox configs this path is `never`.
- trusttunnel h2 and `http` with TLS: the wrapper judges the whole dial, so a target
  error in the first stream of a freshly brought-up session (for `http`, a refusal of CONNECT)
  counts into the pair: on `clean` it gives a retry, on `suspect` it spends the probe window. For masque h2 and XHTTP this is closed by its own `Node.Dial` around the session bring-up; whether to move the
  same to these two is decided after a stand.
- The hysteria2/tuic report (`Report`) may pick up a pending pair taken by a parallel attempt of
  the same node — an edge case, not covered by a test.
- shadowtls v3: whether the server accepts a ClientHello split into records is not checked (a
  node-level `fragment: "record"` would break it the same way) — check P2 on a stand.
- The direct path of shadowtls v2/v3 and of nodes with `tcp_fast_open` is determined as unknown
  (the core socket is hidden by a wrapper) — no protection; whether to fix the detection is
  decided after a stand.
- The full gRPC transport and handshakes started after the dial returns (gRPC lite, HTTP h2, early
  data) do not go into a pair: the first hook does not see them, the later ones are late for the
  attempt's outcome.
- A stuck `suspect` after a random failure with the `delay`/`fragment` method is cleared only by
  the reverse pair; whether the label needs an expiry is decided by field data.
- The size threshold from the 2026-08-12 measurements — see HISTORY, not explained.
