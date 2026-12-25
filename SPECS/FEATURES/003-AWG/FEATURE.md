# FEATURE 003 — AWG — the AmneziaWG 2.0 / 3.x client endpoint

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | `with_awg` |
| State | ✅ Checked on a device against live AWG2 and AWG 3.1 servers. Full client parity with amneziawg-go v3.1: 16 AWG2 obfuscation parameters, 9 AWG 3.x keys and the ranged keepalive of the peer |

## Contents

- [Purpose](#purpose)
- [Controlled parameters](#controlled-parameters)
  - [Junk packets before the handshake](#junk-packets-before-the-handshake)
  - [Padding (extra junk inside messages)](#padding-extra-junk-inside-messages)
  - [Magic headers — substitution of message types](#magic-headers--substitution-of-message-types)
  - [CPS — controlled packet sequences](#cps--controlled-packet-sequences)
  - [Masquerade — the declarative form of `i1`](#masquerade--the-declarative-form-of-i1)
  - [The masquerade burst and `detour`](#the-masquerade-burst-and-detour)
  - [AWG 3.x — header protection, padding, trailers, timings](#awg-3x--header-protection-padding-trailers-timings)
  - [Build](#build)
- [Inputs](#inputs)
- [Outputs](#outputs)
- [Data flow](#data-flow)
- [Rules and guarantees](#rules-and-guarantees)
- [Boundaries](#boundaries)
- [Tasks of the feature](#tasks-of-the-feature)
- [Documentation](#documentation)
- [Maintenance notes](#maintenance-notes)

## Purpose

The feature adds AmneziaWG obfuscation to the `wireguard` endpoint: packets change their shape and stop
looking like WireGuard, while the cryptography and semantics of WireGuard stay the same.

Plain WG is recognized by its signature: fixed message types in the first byte, characteristic packet
sizes, a predictable handshake sequence. AWG removes this signature.

The client must match the server byte for byte. The obfuscation is symmetric, and a mismatch of any
parameter means that the handshake does not happen at all.

## Controlled parameters

All of them are inside the endpoint block of type `wireguard`. They cover the 16
obfuscation parameters of AmneziaWG 2.0, the 9 keys of AmneziaWG 3.x and the ranged form of the peer's
`persistent_keepalive_interval`.

### Junk packets before the handshake

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `jc` | integer | 0 (off) | How many junk packets to send before the handshake |
| `jmin` | integer | 0 | The minimum size of a junk packet, bytes |
| `jmax` | integer | 0 | The maximum size, bytes |

### Padding (extra junk inside messages)

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `s1` | integer | 0 | Junk before the handshake init message |
| `s2` | integer | 0 | Junk before the response message |
| `s3` | integer | 0 | Junk in the cookie message |
| `s4` | integer | 0 | Junk in transport packets (every data packet) |

### Magic headers — substitution of message types

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `h1` | integer **or** `"min-max"` | the standard WG type | The type of the init message |
| `h2` | integer **or** `"min-max"` | standard | The type of the response message |
| `h3` | integer **or** `"min-max"` | standard | The type of the cookie message |
| `h4` | integer **or** `"min-max"` | standard | The type of the transport message |

The ranged form `"min-max"` (AWG 2.0) means the value is chosen
from the interval — this is how exports of awg2 servers write it.

### CPS — controlled packet sequences

| Key | Type | Default | Meaning |
|------|-----|--------|-------|
| `i1`…`i5` | a mini-language string | empty | A decoy packet sent at a given moment |

A CPS string is a sequence of static bytes, counters, timestamps and random blocks. The mini-language
is case-sensitive, and the order of elements matters. The typical use of `i1` is a snapshot of a real protocol (for example a QUIC Initial),
so that the first packet of the connection looks like someone else's legitimate traffic.

### Masquerade — the declarative form of `i1`

| Key | Values | Required | Meaning |
|------|----------|-----------|-------|
| `ip` | `quic` · `dns` · `stun` · `sip` | with any of the three | Which protocol the first packet masquerades as |
| `id` | domain | `quic` only | The domain in the decoy. Optional for `dns`/`sip` — without it a pseudo-domain is generated; ignored for `stun` |
| `ib` | `chrome` · `firefox` · `curl` (`chrome-full` — for stands only) | no | The client profile; accepted only together with `ip=quic` |

Instead of composing a CPS string by hand, the user names the protocol, the domain
and the client — the decoy is assembled for them.

For `ip=quic` the decoy is generated anew before every WireGuard handshake (start, rekey, wake-up,
reconnect): a fresh QUIC Initial with new connection IDs, random, key share and frame layout. `ib` sets
the QUIC ClientHello and the layout of the browser:

| `ib` | What the decoy looks like |
|------|---------------------------|
| `chrome` | Chrome 155 without a post-quantum key share: Chrome's extensions and transport parameters, frames split and shuffled as in Chrome |
| `firefox` | Firefox 148 from a capture: header and padding as in Firefox |
| `curl` or no key | A common short ClientHello |
| `chrome-full` | Chrome with ML-KEM; the packet is larger than the MTU |

The first three get through to WARP where plain WireGuard does not come up (checked on a device on LTE,
2026-10-09): what matters is that the whole ClientHello fits in one packet under the MTU, not its
contents. The browser profiles require a build with TLS imitation support; without it they silently
degrade to the common ClientHello.

The `dns`, `stun` and `sip` decoys are static templates. They do not get through to WARP and are meant
for servers that respond to such a decoy.

Every decoy takes only the `i1` slot. An explicit `i1` next to `id`/`ip`/`ib` is a load error; explicit
`i2`–`i5` are sent as written. `sip` is one INVITE without a body: a real caller sends its next packet
only after the server's reply.

### The masquerade burst and `detour`

The whole burst before initiation — the `ip` decoy, the static `i1`…`i5`, the `jc` junk — is sent on any
path, including through a `detour`. The first mile then sees the carrier protocol, and the burst is not
needed there.

> ⚠️ A relay with Xray sniffing parses the `ip=quic` decoy as the first datagram of the association and
> sends the whole association to the SNI from `id`: the tunnel does not come up
> ([issue #64](https://github.com/Leadaxe/sing-box-lx/issues/64)). Such a relay is covered by the `quic`
> section of `lx.sniff_guard`, method `decoy_first_byte`
> (see [SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.md)).

How `decoy_first_byte` works with AWG:

- a `0x00` byte goes before a QUIC-shaped burst (`ip: quic` or a static `i1` with a QUIC dump) if the
  path label is `suspect` when the socket is created;
- the byte is sent once: handshake retries go over the same socket, and the relay has already decided by
  the first datagram;
- the handshake outcome does not move the label, and `quic.delay` does not apply to AWG;
- the `ip: dns|stun|sip` bursts and ordinary junk get no byte;
- the server fields (`s1`–`s4`, `h1`–`h4`, header protection, trailers) are not touched.

The `lx.awg_masquerade` key does not exist: any value of it is a load error ([SPEC 153](../../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md)).

### AWG 3.x — header protection, padding, trailers, timings

The second layer on top of AWG2, released as amneziawg-go v3.0/v3.1 (2026-07/08); the Amnezia
container `amnezia-awg2` with `protocol_version` 3.x exports exactly this set.
The analysis is in [SPEC 080](../../TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md).

| Key | Type | Default | Side | Meaning |
|------|-----|--------|---------|-------|
| `header_protection_key` | base64 (32 bytes) | empty (off) | server | A header cipher for every packet (ChaCha20; nonce = the first 12 bytes of the `s1`–`s4` padding, so each of them is ≥ 12). Hides the type, the receiver index and the counter — `h1`–`h4` can then be left at `1`–`4` |
| `content_padding_addition` | integer **or** `"min-max"` | empty (off) | client | An addition of zeros inside the AEAD of every data packet instead of 16-byte alignment; bounded by the "UDP window" (the largest datagram seen on the path) |
| `random_trailers` | bool | false | client | A random trailer on handshake messages and (by the window rule) inside data packets |
| `disable_cookies` | bool | false | client | Do not send a cookie reply and do not require mac2 under load |
| `rekey_after_time` · `rekey_timeout` · `reject_after_time` · `keepalive_timeout` · `max_handshake_attempts` | integer **or** `"min-max"` | empty (the WireGuard constants 120/5/180/10/18) | client | Ranged overrides of timings; the value is re-picked from the range on every use |
| `peers[].persistent_keepalive_interval` | integer **or** `"min-max"` | 0 | client | A WireGuard number or an AWG3 range |

Only `header_protection_key` must match the server: on a mismatch the node does not come up and gives no
diagnosis, as with any AWG2 parameter. The rest are local client behavior.

### Build

| Knob | Value |
|-------|----------|
| `with_awg` | Without the tag the AWG fields are rejected at config load with an explicit error — with no silent fallback to plain WG. The ranged `persistent_keepalive_interval` is also an AWG field; a number passes as in upstream |

## Inputs

- **The config** — the parameters above plus the usual fields of a WireGuard endpoint
  (keys, peer, addresses, MTU).
- **Application traffic** — what is routed into this endpoint.
- **Packets from the server** — including handshake responses and transport packets.

## Outputs

- **UDP datagrams on the wire** — obfuscated: with junk packets, padding,
  substituted message types and decoys.
- **Decrypted traffic** back into routing.
- **An error at config load** — if the parameters are inconsistent (see the guarantees).

## Data flow

Outgoing path:

```
config → parameter validation → connection setup
                                       │
        (jc packets of size jmin..jmax — junk before the handshake)
                                       │
        init message: [s1 junk][type from h1][payload]
                                       │
        decoy i1 (if set or assembled from id/ip/ib)
                                       ▼
        transport packets: [s4 junk][type from h4][encrypted data]
```

Incoming path: a packet from the wire → type recognition by the magic headers →
padding removal → standard WireGuard decryption → routing.

The parameters are not independent: `s1`–`s4` shift the position of the magic header in the packet, and
padding and headers are read from the same buffer. A whole class of edge cases comes from this.

## Rules and guarantees

- **`id`/`ip`/`ib` are mutually exclusive with an explicit `i1`.** A config that sets both
  is rejected at validation — before the tunnel starts.
- **`ip` is required** if `id` or `ib` is set.
- **`jmin > jmax` is rejected at load** as a config error ([SPEC 008](../../TASKS/008-AWG_JUNK_PARAM_VALIDATION/SPEC.md)).
- **`i1`–`i5`, `h1`–`h4` and the keys are read when the endpoint is built**, by the device's own parser
  ([SPEC 207](../../TASKS/207-AWG_CHECK_AT_BUILD/SPEC.md)): `sing-box check` names the node and the field. At a
  start a lazy node with such an error is dead with a `WARN`, and the core runs.
- **Sizes that crash the process, take its memory or fit no datagram are rejected at load, naming the
  field:** `jc`, `jmax`, `s1`–`s4`, `persistent_keepalive_interval`. A size that only keeps this node from
  coming up gives a warning in the log, the other nodes work. The numbers are in the same spec, §3.1–3.2.
- **The `id` domain passes a strict format check.** This is a security boundary:
  for `dns` and `sip` the domain goes on the wire inside the protocol structure,
  and foreign characters would mean an injection.
- **Small `s1`–`s4` (0–3) are supported.** With such padding the magic header
  lands on positions that in other scenarios are used for service
  bytes; the feature guarantees that the header is not destroyed.
- **`header_protection_key` requires `s1`–`s4` ≥ 12** — checked both at config load
  (`sing-box check` names the field) and on the device at `IpcSet`, including
  on a partial update, when the key is already set and the padding is narrowed.
- **A data packet with our live receiver index is never assigned as a
  handshake candidate** on receive, whatever the width of `h1`–`h3` and the size of the
  datagram ([SPEC 081](../../TASKS/081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md)). The wire does not change; the uplink depends on the server's receiver.
- **AWG 3.x obfuscation applies to all send paths** — TUN read, injection
  from the gVisor stack (`InputPacket`), the priority message, keepalive; including the
  first batch after start, read before the config is applied (it is carried over to the
  current padding and does not go out in the old layout, as in the reference).
- **Plain WireGuard is not affected.** All obfuscations are activated only by
  the set parameters; a config without them behaves like standard WG.

## Boundaries

- **Client obfuscation parity is full, including AWG 3.1.** All
  parameters that official AmneziaWG accepts in a client config are supported:
  `jc`/`jmin`/`jmax`, `s1`–`s4`, `h1`–`h4`, `i1`–`i5` (including the full language for describing
  decoys), `header_protection_key`, `content_padding_addition`, `random_trailers`,
  `disable_cookies`, five ranged timings and the peer's ranged keepalive.
  A profile exported from Amnezia (`.conf` or `vpn://`) is carried into the config
  without loss, and the tunnel to a server on official AmneziaWG comes up. Verification
  against the official implementations — [SPEC 031](../../TASKS/031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md)
  (AWG2) and [SPEC 080](../../TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md) (AWG3).
- **`AdvancedSecurity` is not supported and not required.** The only parameter
  of the official config outside the list above. It is a server knob: it belongs to
  parsing incoming connections (the server marks that the client came with
  obfuscation) and does not affect what the client sends. In a client profile it has
  no meaning ([SPEC 031](../../TASKS/031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md), §5).
- **Masquerade works only through the `i1` decoy slot.** Mechanisms based on `s1`–`s4` do not fit WARP,
  the target scenario.
- **Client side only.** The fork does not do a server implementation.

## Tasks of the feature

| Task | Role | Status |
|--------|------|--------|
| [003 — AWG2_CLIENT_ENDPOINT](../../TASKS/003-AWG2_CLIENT_ENDPOINT/SPEC.md) | The base endpoint: `s1`–`s4`, `h1`–`h4`, `i1`–`i5` | C |
| [005 — AWG2_RANGED_MAGIC_HEADERS](../../TASKS/005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md) | The ranged form `"min-max"` for `h1`–`h4` | C |
| [008 — AWG_JUNK_PARAM_VALIDATION](../../TASKS/008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) | Fail-fast on `jmin > jmax` and on sizes that crash the process; a warning for sizes the handshake cannot complete with | C |
| [009 — WIRESOCK_MASQUERADE_PROFILES](../../TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) | Masquerade `id`/`ip`/`ib`: `quic` — a fresh browser Initial for every handshake (chrome/firefox/curl device-verified on LTE, lx.13), dns/stun/sip — static CPS | C |
| [025 — AWG_TRANSPORT_PADDING_OVERRUN](../../TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) | A class of crashes from padding values | C |
| [026 — AWG_MAGIC_VS_RESERVED_CLEAR](../../TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) | Magic is preserved with small padding | C |
| [031 — AWG_PARITY_AUDIT_ADVANCED_SECURITY](../../TASKS/031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md) | The AWG2 parity check (full, 16/16); `AdvancedSecurity` is a server field, not a gap. The AWG 3.x keys are in [SPEC 080](../../TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md) | C |
| [080 — AWG3_HEADER_PROTECTION_TIMINGS](../../TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md) | AWG 3.0/3.1: `header_protection_key`, `content_padding_addition`, `random_trailers`, `disable_cookies`, ranged timings and keepalive; a port of amneziawg-go v3.1 into the graft | D |
| [081 — AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION](../../TASKS/081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md) | Receive: a data packet with a live receiver index is classified before handshake candidates — the downlink does not lose packets with wide `h1–h4` (the exact AWG2 size, AWG 3.1 `random_trailers`) | C |
| [007 — AWG_OVER_WIREGUARD_DETOUR_GUARD](../../TASKS/007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) | The guard against AWG over WG; removed, the cause is eliminated | C |
| [101 — WG_HANDSHAKE_GSO_RETRY_LOG_NOISE](../../TASKS/101-WG_HANDSHAKE_GSO_RETRY_LOG_NOISE/SPEC.md) | UDP GSO on the handshake paths of the wireguard-go fork. Part 1: a successful resend without GSO is Verbose, not ERROR (LxBox #95). Part 2: the burst before initiation goes one datagram per bind call — 1–3 byte junk does not end up in GSO and does not hang cards with hardware segmentation (issue #82) | D (part 2 — I) |
| [153 — AWG_MASQUERADE_OVER_DETOUR](../../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md) | The masquerade burst through a `detour`: the fork hook `SetHandshakeBurstFunc` and the burst filter, the seam for the `lx.sniff_guard.quic` byte (issue #64). The task's keys `lx.awg_masquerade` and `lx.quic_sniff_decoy` are removed | C |
| [209 — AWG_COUNTER_TAG](../../TASKS/209-AWG_COUNTER_TAG/SPEC.md) | The packet counter `<c>` in `i1`–`i5`, as in the Linux kernel module | I |
| [207 — AWG_CHECK_AT_BUILD](../../TASKS/207-AWG_CHECK_AT_BUILD/SPEC.md) | What the device refuses at the start is refused when the endpoint is built, so `sing-box check` finds it | I |
| [112 — TAILSCALE_DIRECT_PATH_SEND_HEADROOM](../../TASKS/112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md) | The 8-byte headroom before the datagram in `Bind.Send()` is kept on all send paths: without it a Tailscale node (the same fork) does not send traffic over the direct UDP path (issue #33) | D |

## Documentation

How AWG works and how the fork implements it (the three layers, the MTU budget, validation, an
`awg.conf` ↔ endpoint example) — [docs-lx/amneziawg-explained.md](../../../docs-lx/amneziawg-explained.md).
Config examples — [docs-lx/lx-config.md](../../../docs-lx/lx-config.md#2-amneziawg-203x-awg2-awg3) and
[EXAMPLES.md](../../TASKS/009-WIRESOCK_MASQUERADE_PROFILES/EXAMPLES.md) of [SPEC 009](../../TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md).

## Maintenance notes

- **The wire format lives in a separate fork**, `submodules/wireguard-go`.
  Format changes go there, and removal of our patches happens by bumping the
  submodule version, not by a core merge — see
  [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md).
- **The class of defects here is "a value from the config".** A parameter passes
  parsing but breaks the runtime at a boundary: zero, the maximum, an inverted min/max,
  an overlap of padding and header. Check every new parameter
  at the boundaries, not only at a typical value.
- **A mismatch looks like a node that does not come up.** Any error gives the same picture: the handshake
  does not pass, there are no diagnostics. Verification is possible only against a real server.
