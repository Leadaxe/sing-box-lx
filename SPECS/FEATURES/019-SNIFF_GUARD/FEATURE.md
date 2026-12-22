# FEATURE 019 — SNIFF_GUARD — protection against destination substitution by SNI

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | — (built into the core) |
| State | ✅ In releases since `v1.14.4-lx.34` and `v1.15.0-lx.1-rc.2`, off without a method in the config. Unit tests and loopback stands against the Xray sniffer pass; no field runs |

## Contents

- [Purpose](#purpose)
- [Controlled parameters](#controlled-parameters)
  - [Whom to protect — `nodes`](#whom-to-protect--nodes)
  - [Which paths to trust at start — `detour_type`](#which-paths-to-trust-at-start--detour_type)
  - [How to protect — the `tls` and `quic` sections](#how-to-protect--the-tls-and-quic-sections)
- [Inputs](#inputs)
- [Outputs](#outputs)
  - [What the protection costs](#what-the-protection-costs)
  - [Who supports the protection](#who-supports-the-protection)
- [Data flow](#data-flow)
- [Rules and guarantees](#rules-and-guarantees)
  - [Promises](#promises)
  - [Labels, probes and load errors](#labels-probes-and-load-errors)
- [Boundaries](#boundaries)
- [Tasks of the feature](#tasks-of-the-feature)
- [Documentation](#documentation)
- [Maintenance notes](#maintenance-notes)

## Purpose

The block `lx.sniff_guard` makes the first packet of the TLS and QUIC handshake unreadable to a
sniffer on the path, while the server receives the same handshake. It learns from the outcomes of
connections on which paths this is needed.

A foreign node between the client and the server can read the name from that packet and send the
connection by the name instead of its address. An Xray inbound with `sniffing.destOverride` without
`routeOnly` works this way: it takes the SNI from the TLS ClientHello or the QUIC Initial, puts it in
place of the destination and resolves it again. Such a node can be a relay that `detour` goes
through, or a router with a VPN or a transparent proxy in front of the device. The client does not
see it and cannot reconfigure it.

The substitution is harmless while the SNI is the server's own name. It breaks the connection when
the SNI is a disguise: REALITY with a foreign site, WARP with a fake name, hysteria2 or tuic with a
fake SNI, the QUIC masquerade of AmneziaWG. The connection goes to a foreign host and ends with a
foreign key or certificate, a reset, or silence until the timeout; the node looks dead.

## Controlled parameters

One block in the root `lx`. Without the block, as without a method in a section, there is no protection ([P1](#promises)).

```jsonc
"lx": {
  "sniff_guard": {
    "nodes": {
      "sni_mismatch": true,             // no key = true; false — no filter
      "outbound_type": ["vless", "masque-client"]  // false | no key — no filter
    },
    "detour_type": {                    // no detour = "direct"
      "direct": "clean",
      "ssh":    "clean",
      "socks":  "clean",
      "*":      "suspect"
    },
    "override": false,
    "tls": {
      "method": "record_fragment",      // record_fragment | fragment | delay | off
      "delay": "300ms",
      "persist": true
    },
    "quic": {
      "method": "decoy_first_byte",     // decoy_first_byte | delay | off
      "detour_type": { "socks": "never" },
      "persist": true
    }
  }
}
```

### Whom to protect — `nodes`

Two filters, a node is protected if it passes both.

| Key | Values | No key | Meaning |
|---|---|---|---|
| `sni_mismatch` | `true`, `false` | `true` | `true` — only nodes whose SNI does not match the `server` address; `false` — no filter |
| `outbound_type` | a list of types, `false` | no filter | only nodes of the listed types; `true`, an empty list and an unknown type are a load error; a known type that does not support the protection is allowed and skipped (P3) |

**SNI mismatch** is checked at load, without DNS, by comparing strings (case-insensitive and ignoring a
trailing dot; a subdomain is a different name). The name compared is the one that will really go into the
ClientHello or Initial; with ECH — the outer, public name. It is computed for every node always:
the `sni_mismatch` filter decides whom to protect, while only nodes with a
mismatch can move the path label (P4), whether the filter is on or not. A `nodes` block with `sni_mismatch: true` and no `outbound_type`
is equivalent to no `nodes`. The filter's default turns nothing on by itself: without a method in a section
there is no protection (P1).

| `server` | SNI | Result |
|---|---|---|
| a domain | not set or the same domain | matches |
| a domain | a different name | does not match |
| an IP | a name | does not match |
| an IP | not set | matches — nothing for the sniffer to read |
| any | SNI is not sent (`disable_sni`) | matches — nothing for the sniffer to read |
| hysteria2 with Salamander obfuscation | any | matches — the sniffer cannot read the Initial |
| REALITY, `masque-client` (WARP), AWG QUIC masquerade | any | always does not match |

Known inaccuracies: nodes behind a CDN (`server` is a CDN IP, SNI is their own domain) fall under protection
needlessly, but harmlessly (P2). A node for which the relay's DNS returns a different address for the same name will not get
the protection from the filter; for it there is `outbound_type`.

### Which paths to trust at start — `detour_type`

A map "carrier type → initial state". The carrier is the nearest non-group outbound through
which the connection actually goes (a group expands into the selected member). A node without a
`detour`, with a `detour` to an outbound of type `direct` or to a group where `direct` is currently selected, is of
type `direct`. If a connection does not go over a core socket and the carrier could not be determined, the path
is unknown: there is no protection and no label is kept, as with `never`.

| Value | Meaning |
|---|---|
| `never` | on this path there is never protection: no label is kept, no retries with the opposite decision, node keys work as in upstream |
| `clean` | start without protection |
| `suspect` | start with protection |

The key `"*"` — all types that are not in the map. Groups (`selector`, `urltest`) cannot be keys.
A `tls` or `quic` section can override individual types with its own map, the rest are taken from the shared one.

The map's default: `direct`, `ssh`, `socks` — `clean`; `"*"` — `suspect`.

`"socks": "never"` in the `quic` section of the example is there from experience: through `socks` with UDP-over-TCP
the decoy byte itself broke the tunnel when there was no sniffer (field report 2026-11-06, see
[Maintenance notes](#maintenance-notes)). With the default `clean` such a path also works, but a pair can
turn the protection on for it for a while.

### How to protect — the `tls` and `quic` sections

| Key | Values | No key | Meaning |
|---|---|---|---|
| `tls.method` | `record_fragment`, `fragment`, `delay`, `off` | `off` | see [Outputs](#outputs) |
| `quic.method` | `decoy_first_byte`, `delay`, `off` | `off` | see [Outputs](#outputs) |
| `delay` (in a section) | a positive duration | `300ms` | the pause of the `delay` method of this section. Against Xray it must be more than 200 ms; a smaller value is allowed (another sniffer's budget may be shorter), zero and negative are a load error |
| `persist` (in a section) | `true`, `false` | `false` | save the labels of encrypted relays in `experimental.cache_file`; they survive a restart and applying a new config. `true` without an enabled `cache_file` is a load error |
| `detour_type` (in a section) | a map, as above | the shared map | an override for the protocol |
| `override` (shared) | `true`, `false` | `false` | `true` — the block is stronger than the node's `tls.fragment` (P6); QUIC has no node keys, it does not act there |

The upstream node keys `tls.fragment` (`"segment"`, `"disorder"`, `"record"`) and
`tls.fragment_fallback_delay`, like the former `fragment: true` and `record_fragment` (an explicit
`false` — a refusal), stay and work in any state of the block.

Which method applies to which protocol:

| Method | Applies to | Does not apply to |
|---|---|---|
| `tls.record_fragment`, `tls.fragment`, `tls.delay` | all nodes with TLS over TCP from [the list](#who-supports-the-protection) | naive, system TLS engines |
| `quic.decoy_first_byte` | all QUIC nodes from the list, including AmneziaWG | — |
| `quic.delay` | QUIC nodes whose ClientHello takes two Initial packets | AmneziaWG (the masquerade burst is not a QUIC handshake); a node whose ClientHello fit into one Initial — the method does nothing on it |

A node to which the section's method does not apply goes as without the block and does not move the label.

## Inputs

The dial of a node that passed the `nodes` filters, and the label of its path.

## Outputs

The same handshake sent in one of these forms:

| Method | What goes to the network | Against the Xray sniffer |
|---|---|---|
| `tls.record_fragment` | the ClientHello is cut into two TLS records, the cut inside the first label of the SNI name; both in one write to the socket | the sniffer parses only the first record, it breaks off in the middle of the extensions — "not a ClientHello" on the first attempt |
| `tls.fragment` | the ClientHello as a whole record, but in pieces over TCP segments, waiting for the ACK (on a core socket) or a pause (through a relay) | passes while the pause between the pieces is longer than the sniffer's budget (200 ms). Through a relay this is `fragment_fallback_delay` (500 ms); on a direct path, when the ACK came faster than 20 ms (a sign of a transparent proxy nearby), upstream itself keeps the same pause |
| `tls.delay` | the ClientHello as a whole record, in two pieces, the cut inside the SNI, a `delay` pause between them | the first piece is incomplete, the sniffer waits for the continuation for 200 ms and gives up on timeout |
| `quic.decoy_first_byte` | a one-byte datagram `0x00` before the first Initial | the QUIC sniffer decides by the first datagram: "not QUIC" — it drops out of the flow |
| `quic.delay` | the second Initial is delayed by `delay` | the sniffer assembles the ClientHello from Initial packets within the budget and does not make it |

### What the protection costs

Per handshake: `record_fragment` and `decoy_first_byte` — zero in time; `delay` — a pause on
every protected handshake; `fragment` — the `fragment_fallback_delay` pause through a relay and on
a direct path behind a transparent proxy. After
the handshake the traffic is not touched by any method.

Learning costs separately:

- **The first failure on a `clean` path.** A sniffer that redirects to a resolvable name where nobody
  answers gives not an error but a timeout: the node's first dial hangs until the deadline, the node's first URL test
  fails, the protection arrives from the second dial.
- **A doubled dial.** A fast error of a node that can move the label is repeated in the same
  dial with the opposite decision — a dead node with a fast refusal costs two handshakes
  instead of one. A node with a matching SNI repeats only on a `suspect` path and no more often than once per
  10 minutes.
- **The downgrade probe.** On a `suspect` path a node's failure leads to an attempt without protection; through a
  sniffing relay it will certainly fail, sometimes by timeout. Such a probe is allowed on a path no
  more often than once per 10 minutes; the rest of the time a failure on `suspect` entails nothing.
- **A stuck `suspect`.** A random failure on a clean path (a failure without protection, followed by a success with
  it) sets `suspect`, and only the reverse pair can remove it. For `record_fragment` and
  `decoy_first_byte` this is free; for `delay` and `fragment` — a pause on every handshake, with
  `persist` after a restart too.

### Who supports the protection

- **TLS over TCP:** vless, trojan, vmess, anytls, shadowtls, http with TLS, `masque-client` on h2, trusttunnel
  `h2`, XHTTP on `h2`.
- **QUIC:** `masque-client` on h3, hysteria2, tuic, trusttunnel with QUIC, XHTTP on `h3`, wireguard with the
  QUIC-shaped masquerade of AmneziaWG.
- **Not supported and skipped:** naive, system TLS engines (`engine: apple`, `windows`).

## Data flow

1. **Load.** For each node it is computed whether it passes `nodes` (if not — the block does not exist for it) and
   whether its SNI matches `server` (the right to move the label, P4). The labels of
   encrypted relays are raised from the cache (if `persist`) — only those whose relay fingerprint
   (type, address, port) matches the recorded one.
2. **Dial.** The core determines the connection path: `direct` or the tag of the nearest relay, and the protocol
   (`tls` / `quic`). The label key is path + protocol. No label — it is created in the initial
   state from `detour_type`. A `never` path and an unknown path do not take part further.
3. **Decision.** `clean` — without protection, `suspect` — with protection. The exception is the second step of a pair
   (item 5): a node whose previous attempt on this path failed goes with the opposite
   decision.
4. **The handshake** goes out in the form of the method (or as in upstream). The layer that makes it
   marks that the handshake took place and which decision was applied to it. A dial that landed on an already
   established session leaves no such mark: its outcome does not go into a pair and does not cause a retry.
5. **The outcome** of an attempt with a handshake on a node that can move the label. If it failed:
   - with a fast error — immediately, in the same dial, a retry with the opposite decision;
   - by timeout — the dial returns the error, and the node remembers a pending pair: the opposite
     decision goes to its next dial with a handshake on this path.

   On a `suspect` path the opposite attempt (the downgrade probe) is allowed no more often than once per
   10 minutes per path; outside this window a failure gives neither a retry nor a pending pair.

   A pending pair lives 10 minutes and goes to one dial: parallel dials of the same node
   follow the label. A network change removes pending pairs on the paths it resets.

   A pair "failure + success with the opposite decision" on one node switches the label:
   a failure without protection + a success with protection → `suspect`; a failure with protection + a success without protection →
   `clean`. Any other outcome does not touch the label.

   A node with a matching SNI (it is under protection only with `nodes.sni_mismatch: false`) does not move the label
   and does not retry on a `clean` path. On a
   `suspect` path its failure with protection gives an attempt without protection by the same rules (a fast error —
   in the same dial, a timeout — a pending pair), no more often than once per 10 minutes per node. A success without
   protection sets the node a personal opt-out on this path and protocol; a failure changes nothing. A node with
   an opt-out lives in mirror image: its failure without protection gives an attempt with protection, with the same window, and
   a success with it lifts the opt-out.
6. **A network change** resets the labels of `direct` and of unencrypted carriers to the initial state
   together with the personal opt-outs on these paths. A change of relay under the same tag (a different type, address or
   port) resets its labels and opt-outs. A personal opt-out lives while the core instance lives, and is not
   written to the cache.

`masque-client` with the version fallback goes through this twice, with different protocols: the h3
attempt lives by the label `quic`, the h2 attempt by the label `tls`, one does not affect the other.

## Rules and guarantees

### Promises

- **P1. Without turning it on — upstream behavior.** While a section has no method set, the core itself changes
  not a single byte of the handshake: no decoys, the ClientHello is split only where that is set
  by the upstream node key `tls.fragment`. Witness: a config without the block and without
  node keys — the ClientHello on the wire matches upstream's, through `detour` too. Mutation:
  any protection turned on without an explicit method.
- **P2. The protection does not change the meaning of the handshake for the server.** The server receives a correct TLS
  ClientHello (in one or two records, in one or two segments) or a correct QUIC
  Initial preceded by a datagram that any QUIC server discards. Witness:
  a connection with each method directly to a server without a sniffer passes. Mutation: a method after
  which the server answers with an error with no sniffer on the path. The promise concerns the server, not the
  carrier: an intermediate node can break on the protection itself (a decoy byte through `socks` with
  UDP-over-TCP, DPI on the record split — see [Boundaries](#boundaries)); such a path is closed with the value
  `never` in the map or goes to `clean` by a pair.
- **P3. Those get protected for whom the substitution is harmful.** By default — nodes with a disguising SNI (the SNI does not
  match `server`) that support the protection: a node with its own name passes a sniffing
  relay without it. `nodes.sni_mismatch: false` extends the protection to all nodes that
  support it. A node that does not support the protection is skipped silently and works as without the block.
  Witness: a node with SNI equal to `server` goes without protection by default; a naive node under
  an enabled block loads. Mutation: a load error because of a node without support.
- **P4. The path label moves only on evidence from one node.** A path gets the protection when
  a node without it failed and with it passed; loses it when a node with it failed and without it passed. A dead
  node that fails in both cases does not move the label. Evidence is only:
  - attempts in which the handshake took place and the block's decision was applied to it — a dial that
    landed on an already established session (mux, pool, long QUIC), and a node with its own explicit choice with
    `override: false` do not go into a pair;
  - nodes whose SNI does not match `server`: a node with its own name passes a sniffing
    relay without protection, its outcomes say nothing about the sniffer. This rule does not depend on the
    `nodes.sni_mismatch` filter.

  A node with a matching SNI is under protection only with `nodes.sni_mismatch: false`. Such a node,
  which the protection on a `suspect` path itself hinders (failed with it, passed without it), remembers a
  personal opt-out: after that on this path it goes without protection, the path label
  stays as it was and nothing changes for the other nodes. The reverse pair (failed without protection,
  passed with it) lifts the opt-out, and the node follows the path label again. The label describes the relay, a pair on
  such a node describes only the node itself, so this knowledge stays with the node.

  Witnesses: a mass check of dozens of nodes, some of which are dead, does not remove the protection from a
  sniffing relay; a node with SNI equal to `server` that failed with protection and passed without it does not move the label
  and goes without protection afterwards, while a node with a disguising SNI on the same path still goes
  with it; the same node, having failed without protection and passed with it, loses the opt-out; a fast target error on an already established session does not move the label. Mutation: a failure
  counter not tied to a pair on one node; a pair assembled from attempts without a handshake.
- **P5. Knowledge about a relay is shared and long-lived, knowledge about the local network is not.** The label of an encrypted
  relay is shared by all nodes that go through it and survives a network change. Without `persist`
  it lives while the core instance lives: a restart and applying a new config start from
  the initial states. With `persist` the label survives both, as long as the same relay (type, address, port) is under the same tag.
  The label of the direct path and of unencrypted carriers (`socks`, `http` without
  TLS) is reset on a network change and is not saved. Witness: after a move between networks
  the protection through a VLESS relay stays, the direct path starts over; a saved label is not
  raised if a different server turned out to be under the tag. Mutation: keeping the direct path across
  networks; a label raised from the cache for a different server.
- **P6. The node's choice is stronger than the block, unless the block says otherwise.** The node's explicit choice —
  a `tls.fragment` method or the former `record_fragment`, `false` included — acts as in upstream; the
  block overrides it only with `override`.
  With `override: true`, for a node that passed `nodes`, the form of the handshake is fully determined by the path label:
  on `suspect` — the block's method, on `clean` — no split, even if the node asked for a split. On
  a `never` path the block does not act, and the node keys work as in upstream.
  Witness: a node with `"record_fragment": false` under an enabled block goes without a split.
- **P7. Every transition is visible.** A change of a path label writes a line to the log: the path, the protocol, the old and
  new state, the node on which the pair formed, and the outcomes of both attempts. A node's personal opt-out
  writes the same kind of line: the node, the path, the protocol, the outcomes.

### Labels, probes and load errors

- TLS and QUIC are independent: the label of one protocol does not affect the other.
- A label is shared by all nodes through this path; a pair — only on one node.
- A personal opt-out exists only for a node with a matching SNI, only with `nodes.sni_mismatch: false` and
  only on a `suspect` path: it removes the protection from one node. It is set and lifted by a pair on this node by the same rules as the label:
  the handshake mark is required, a probe — no more often than once per 10 minutes, a pending pair lives
  10 minutes, a reset — on a network change on `direct` and unencrypted paths and on a change of the relay
  fingerprint. It is not written to the cache: it is gathered again by one pair. A node with a disguising SNI
  gets no personal opt-out, its pair moves the path label.
- The key is the relay's tag, not its type: two VLESS relays with different sniffing settings are told apart.
- AmneziaWG: the relay decides by the first datagram of a UDP flow, and the handshake retry goes into the same
  flow, so for wireguard the decision is taken from the label at the moment the socket is created, and the outcome
  of the handshake does not move the label. AmneziaWG itself does not teach the path: if there are no other QUIC nodes on the path,
  the label stays initial. For an AWG node on a path with a `clean` start (direct, `socks`) the protection
  is set explicitly — `suspect` for this type in `quic.detour_type`.
- hysteria2 and tuic do the handshake inside the QUIC library; the core judges its outcome by the connection's
  lifetime: closed earlier than 30 s after the dial — a failure, lived longer — a success.
  A success is counted as soon as the connection has lived 30 s; a failure — when the node opens
  its next new connection. There is no retry in the same dial, a pair is formed through the next dial. For hysteria2 with port hopping the first socket is protected, which
  carries the handshake; the sockets of the following hops carry no handshake and are not touched. The realm mode is not
  guarded.
- AmneziaWG falls under the block with the masquerade `ip: "quic"` or a non-empty `i1`; the byte goes only
  before the QUIC-shaped burst.
- Load errors, all naming the key: an unknown method; `outbound_type` — `true`, an empty
  list or an unknown type; an unknown value in a map; a group or an unknown type as a map
  key; `delay` zero or negative; `persist: true` without `experimental.cache_file`;
  an unknown key in the block; the key `lx.quic_sniff_decoy` (removed without backward compatibility).
- One log line per label transition, info level. There is no separate API.

## Boundaries

- It does not detect a sniffer directly and does not tell it from other causes of failure — only by a pair
  of outcomes on one node. A random failure can form a false pair (see [What the protection costs](#what-the-protection-costs)).
- It does not see a handshake that finished without an error in the wrong place: `tuic` with `insecure` and an SNI
  resolving to a live QUIC host brings up a connection on a foreign server, and the pair counts this
  as a success. `masque-client` with WARP is protected by a key pin, hysteria2 by authentication, TLS nodes by certificate
  verification (without `insecure`).
- It does not reach handshakes that the protocol makes outside the node's dial, with its own long
  context: the full gRPC transport (`grpc` without lite). Such a node goes as without the block.
- On the direct path it does not protect nodes whose core socket is hidden by a wrapper before the handshake:
  shadowtls v2/v3 and any node with `tcp_fast_open`. The path is unknown for them; through `detour` they
  are protected like all others.
- shadowtls v3 without uTLS (the std engine) does the handshake by a function of the shadowtls library, bypassing the
  core's shared TLS layer: such a node is not protected on any path and goes as without the block. With uTLS it is
  protected like the rest.
- With ECH the outer name for comparison with `server` is taken only from the ECH config set in the
  node itself; for `config_path` and ECH from DNS the ordinary `server_name` is compared.
- It does not cure the relay: the regular cure on the relay's side is `"routeOnly": true` in `sniffing`.
- Not tested against sniffers other than Xray. sing-box as a relay does not substitute the destination by sniffing
  and needs no protection. The 200 ms budget is an Xray constant; other sniffers may have
  a different one, and `delay` is tuned for them with the key.
- It does not turn itself on: the protection defaults are the concern of the app that writes the config (LxBox).
- It does not change traffic after the handshake.
- A DPI that drops a protected handshake (a record split as a signature) is not bypassed by the feature,
  but detected: the path label goes to `clean` by a pair.

## Tasks of the feature

| Task | What it did | Status |
|---|---|---|
| [060 — TLS_FRAGMENT_AUTO_ON_DETOUR](../../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) | The block `lx.sniff_guard`; the two mechanisms it replaced are in its [HISTORY](../../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) | C |
| [156 — RECORD_FRAGMENT_EXPLICIT_FALSE](../../TASKS/156-RECORD_FRAGMENT_EXPLICIT_FALSE/SPEC.md) | The node's `record_fragment` tells "not set" from an explicit `false` (P6 relies on it) | D |

Tasks of other features the block relies on:

| Task | What it gives here | Status |
|---|---|---|
| [088 — REALITY_FRAGMENT_BYPASS](../../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md) | The ClientHello split reaches REALITY | D |
| [150 — QUIC_DETOUR_OVERSIZE_DATAGRAM](../../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) | §3.1 — how Xray sniffing behaves on the stand | D |
| [153 — AWG_MASQUERADE_OVER_DETOUR](../../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md) | The QUIC masquerade of AmneziaWG through a sniffing relay | C |

## Documentation

[docs-lx/lx-block.md](../../../docs-lx/lx-block.md) — the section on `lx.sniff_guard`: keys and modes
with examples.

## Maintenance notes

- **The behavior of the Xray sniffer** is the basis of all methods, checked against the Xray-core code `c456141`
  (2026-11-11): the TLS sniffer parses only the first TLS record; an incomplete record is "no clarity",
  waiting within 200 ms and two such answers; the QUIC sniffer decides by the first datagram and
  assembles the ClientHello from Initial packets within the same 200 ms. On a bump of the Xray stand, check
  again: a change of the budget breaks `delay` and `fragment`, parsing of several records breaks
  `record_fragment`.
- **A whole ClientHello is sniffed at any size.** The size threshold from the measurements of 2026-08-12
  (1488 B passes, 1502 B does not) is not explained by the sniffing mechanism — an open fact, see HISTORY 060.
- **A pair requires repeating the same node.** The retry is made around the whole dial of the node, not inside the
  protocol; protocols that postpone the handshake until the first write get no retry in the same dial —
  only in the next one.
- **A dial is not a handshake.** For mux, the anytls pool, XHTTP, `masque-client`, hysteria2, tuic and trusttunnel
  a dial more often lands on a ready session. The mark "the handshake took place with decision X" is set in
  the handshake layer, and a pair without it does not count (P4); a new protocol with a long session must
  set it itself, otherwise its outcomes silently drop out of learning.
- **The QUIC label for hysteria2 and tuic learns more slowly**: a success is counted when the
  connection has lived 30 s, not at the end of the dial.
- **AmneziaWG catches up with the label with a delay.** The decision is taken per socket generation, a new
  generation comes from WireGuard's self-healing, and it does not trigger while traffic goes to the node. A node that failed
  before the path was learned gets the protection after ~15 s without traffic to it (stand 2026-11-13).
- **The decoy byte and the carrier.** Field report 2026-11-06 (LxBox v2.25.20, core lx.32): masque h3
  through `socks` with UDP-over-TCP over an SSH tunnel, no sniffer on the path — the tunnel came up only
  without the byte. Hence `never` for `socks` in the example `quic` section and the caveat in P2. The cause on
  the carrier's side has not been analyzed.
- **The direct path was tested on loopback, not on a router.** The stand `lx-test/sniffguard/` puts
  the Xray sniffer in front of the client through `dokodemo-door` (there is no pf on the stand): without protection the node goes
  to the wrong place, `record_fragment`, `delay` and `fragment` protect. `fragment` relies on the upstream
  rule `writeAndWaitAck`: an ACK faster than 20 ms — keep `fragment_fallback_delay`; if
  upstream removes this rule, `fragment` on the direct path stops protecting. A real router with a
  transparent proxy was not tested.
- **The node's explicit `false`** is kept by the fork ([156](../../TASKS/156-RECORD_FRAGMENT_EXPLICIT_FALSE/SPEC.md)):
  upstream folded `record_fragment` into the `fragment` method and reads the old key as a plain bool, so
  the choice is stored in a field of its own and written back on a re-marshal of the options. When
  upstream drops the old key (scheduled for 1.17), P6 is left with the methods only.
- **Configs written for a core before lx.34 need the block.** `lx.quic_sniff_decoy` is a load error.
  The former ClientHello split under `detour` by default is gone without an error: a config without
  the block loads, and TLS nodes through sniffing relays do not come up. Whoever writes the config
  (LxBox, singbox-launcher, a person) adds the block.
