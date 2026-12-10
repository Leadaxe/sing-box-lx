# FEATURE 003 — AWG — the AmneziaWG 2.0 / 3.x client endpoint

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature |
| Build tag | `with_awg` |
| State | ✅ DEVICE-VERIFIED: works against live AWG2 and AWG 3.1 servers, AWG3 also as a node in the owner's launcher (lx.33, 35.67 Mbit/s, task 080); full client parity with amneziawg-go v3.1 — 16 AWG2 obfuscation parameters + 9 AWG 3.x keys + the peer's ranged keepalive (tasks 031, 080, 081) |

## Purpose

An obfuscated WireGuard endpoint. Plain WG is recognized by its signature:
fixed message types in the first byte, characteristic packet sizes,
a predictable handshake sequence. AWG changes the shape of packets
so that this signature is absent — with the cryptography and
the semantics of WireGuard fully preserved.

The client must match the server **byte for byte**: the obfuscation is symmetric,
and a mismatch of any parameter means the handshake does not happen at all.

## Controlled parameters

All of them are inside the endpoint block of type `wireguard`. All 16 obfuscation
parameters of AmneziaWG 2.0 and all 9 keys of AmneziaWG 3.x are covered (plus the ranged form of
the peer's `persistent_keepalive_interval`).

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

The CPS mini-language is case-sensitive, **the order matters**: a sequence
of static bytes, counters, timestamps and random blocks. The typical
use of `i1` is a snapshot of a real protocol (for example a QUIC Initial),
so that the first packet of the connection looks like someone else's legitimate traffic.

### Masquerade — the declarative form of `i1`

| Key | Values | Required | Meaning |
|------|----------|-----------|-------|
| `ip` | `quic` · `dns` · `stun` · `sip` | with any of the three | Which protocol the first packet masquerades as |
| `id` | domain | `quic` only | The domain in the decoy. Optional for `dns`/`sip` — without it a pseudo-domain is generated; ignored for `stun` |
| `ib` | `chrome` · `firefox` · `curl` (`chrome-full` is experimental, not for client UIs) | no | The client profile; accepted only together with `ip=quic` |

Instead of composing a CPS string by hand, the user names the protocol, the domain
and the client — the decoy is assembled for them.

For `ip=quic` the decoy is not a static blob but a **live generator**: before every
WireGuard handshake (start, rekey, wake-up, reconnect) a fresh QUIC
Initial is assembled with new connection IDs, random, key share and frame layout. `ib` sets
the **QUIC ClientHello and the browser's layout**: `chrome` — Chrome 155 without a post-quantum
key share, Chrome's extensions and transport parameters in QUIC, frames split and
shuffled as in Chrome; `firefox` — Firefox 148 from a capture, header and padding as in
Firefox; `curl` and no key — a common short ClientHello. All three get through to
WARP where plain WireGuard does not come up (checked on a device on LTE,
2026-10-09); passage holds the whole ClientHello in one packet under the MTU, not its
contents. `chrome-full` (ML-KEM, a packet larger than the MTU) is for stands only. `dns`/`sip`
remain static templates and do not get through to WARP — they are for servers that respond to
such a decoy. The browser profiles require a build with TLS imitation support; without it
they silently degrade to the common one.

The `sip` profile is two-packet: the decoy takes both `i1` (INVITE) and `i2`
(the reply of the same dialog), so an explicit `i2` together with `ip=sip` is rejected.

### The masquerade burst and `detour`

The whole burst before initiation — the `ip` decoy, the static `i1`…`i5`, the `jc` junk — is needed on
the first mile. Through a `detour` the first mile sees the carrier protocol, and a relay with Xray sniffing
parses the `ip=quic` decoy as the first datagram of an association and sends it to the SNI from `id`
(issue #64). The burst is sent on any path, including through a `detour`; the `lx.awg_masquerade` key
of task 153 (`all`/`direct`, lx.31–lx.32) was removed in task 060 (owner 2026-11-07), and any value of it
is a load error. A sniffing relay is covered by the `quic` section of the `lx.sniff_guard` block
(feature [019-SNIFF_GUARD](../019-SNIFF_GUARD/FEATURE.md)), method `decoy_first_byte`: a `0x00` byte goes before the
QUIC-shaped burst (`ip: quic` or a static `i1` with a QUIC dump) if the path label at the moment of socket creation is `suspect`.
There is no repeat — handshake retries go over the same socket, the relay has already decided by the first datagram;
the handshake outcome does not move the label, `quic.delay` does not apply to AWG. The `ip: dns|stun|sip` bursts and ordinary junk get no byte.
The server fields (`s1`–`s4`, `h1`–`h4`, header protection, trailers) are not touched.

### AWG 3.x — header protection, padding, trailers, timings

The second layer on top of AWG2, released as amneziawg-go v3.0/v3.1 (2026-07/08); the Amnezia
container `amnezia-awg2` with `protocol_version` 3.x exports exactly this set.
Task [080](../../TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md).

| Key | Type | Default | Side | Meaning |
|------|-----|--------|---------|-------|
| `header_protection_key` | base64 (32 bytes) | empty (off) | **server** | A header cipher for every packet (ChaCha20; nonce = the first 12 bytes of the `s1`–`s4` padding, so each of them is ≥ 12). Hides the type, the receiver index and the counter — `h1`–`h4` can then be left at `1`–`4` |
| `content_padding_addition` | integer **or** `"min-max"` | empty (off) | client | An addition of zeros inside the AEAD of every data packet instead of 16-byte alignment; bounded by the "UDP window" (the largest datagram seen on the path) |
| `random_trailers` | bool | false | client | A random trailer on handshake messages and (by the window rule) inside data packets |
| `disable_cookies` | bool | false | client | Do not send a cookie reply and do not require mac2 under load |
| `rekey_after_time` · `rekey_timeout` · `reject_after_time` · `keepalive_timeout` · `max_handshake_attempts` | integer **or** `"min-max"` | empty (the WireGuard constants 120/5/180/10/18) | client | Ranged overrides of timings; the value is re-picked from the range on every use |
| `peers[].persistent_keepalive_interval` | integer **or** `"min-max"` | 0 | client | A WireGuard number or an AWG3 range |

Only `header_protection_key` is server-side — a mismatch gives a silent "the node does not
come up", like any AWG2 parameter. The rest are local client behavior.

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

**Outgoing path:**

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

**Incoming path:** a packet from the wire → type recognition by the magic headers →
padding removal → standard WireGuard decryption → routing.

The link between parameters: **`s1`–`s4` shift the position of the magic header**
in the packet. This is the source of a whole class of edge cases — the parameters are not independent,
padding and headers are read from the same buffer.

## Rules and guarantees

- **`id`/`ip`/`ib` are mutually exclusive with an explicit `i1`.** A config that sets both
  is rejected at validation — before the tunnel starts.
- **`ip` is required** if `id` or `ib` is set.
- **`jmin > jmax` is rejected at load.** An inverted range
  used to kill the process in a background goroutine; now it is a config error.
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
  datagram (SPEC 081). The wire does not change; the uplink depends on the server's receiver.
- **AWG 3.x obfuscation applies to all send paths** — TUN read, injection
  from the userspace stack (`InputPackets`; on the 1.14 line `InputPacket` from gVisor), the priority message, keepalive; including the
  first batch after start, read before the config is applied (it is carried over to the
  current padding and does not go out in the old layout, as in the reference).
- **Plain WireGuard is not affected.** All obfuscations are activated only by
  the set parameters; a config without them behaves like standard WG.

## Boundaries

- **Client obfuscation parity is full, including AWG 3.1.** All the
  parameters that official AmneziaWG accepts in a client config are supported:
  `jc`/`jmin`/`jmax`, `s1`–`s4`, `h1`–`h4`, `i1`–`i5` (including the full language for describing
  decoys), `header_protection_key`, `content_padding_addition`, `random_trailers`,
  `disable_cookies`, five ranged timings and the peer's ranged keepalive.
  A profile exported from Amnezia (`.conf` or `vpn://`) is carried into the config
  without loss, and the tunnel to a server on official AmneziaWG comes up. Verification
  against the official implementations — [031](../../TASKS/031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md)
  (AWG2) and [080](../../TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md) (AWG3).
- **`AdvancedSecurity` is not supported and not required.** The only parameter
  of the official config outside the list above. It is a server knob: it belongs to
  parsing **incoming** connections (the server marks that the client came with
  obfuscation) and does not affect what the client sends. In a client profile it has
  no meaning — [031](../../TASKS/031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md) §5.
- **Masquerade works only through decoy slots** (`i1`, plus `i2` for the
  `sip` profile). Mechanisms based on `s1`–`s4` are unfit for this task against the
  target scenario (WARP).
- **Client side only.** The fork does not do a server implementation.

## Tasks of the feature

| Task | Role | Status |
|--------|------|--------|
| [003 — AWG2_CLIENT_ENDPOINT](../../TASKS/003-AWG2_CLIENT_ENDPOINT/SPEC.md) | The base endpoint: `s1`–`s4`, `h1`–`h4`, `i1`–`i5` | C |
| [005 — AWG2_RANGED_MAGIC_HEADERS](../../TASKS/005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md) | The ranged form `"min-max"` for `h1`–`h4` | C |
| [008 — AWG_JUNK_PARAM_VALIDATION](../../TASKS/008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) | Fail-fast on `jmin > jmax` | C |
| [009 — WIRESOCK_MASQUERADE_PROFILES](../../TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) | Masquerade `id`/`ip`/`ib`: `quic` — a fresh browser Initial for every handshake (chrome/firefox/curl device-verified on LTE, lx.13), dns/stun/sip — static CPS | C |
| [025 — AWG_TRANSPORT_PADDING_OVERRUN](../../TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) | A class of crashes from padding values | C |
| [026 — AWG_MAGIC_VS_RESERVED_CLEAR](../../TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) | Magic is preserved with small padding | C |
| [031 — AWG_PARITY_AUDIT_ADVANCED_SECURITY](../../TASKS/031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md) | The AWG2 parity check (full, 16/16); `AdvancedSecurity` is a server field, not a gap. §3/§3.1 about "v3 keys" are outdated — see 080 | C |
| [080 — AWG3_HEADER_PROTECTION_TIMINGS](../../TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md) | AWG 3.0/3.1: `header_protection_key`, `content_padding_addition`, `random_trailers`, `disable_cookies`, ranged timings and keepalive; a port of amneziawg-go v3.1 into the graft | C |
| [081 — AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION](../../TASKS/081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md) | Receive: a data packet with a live receiver index is classified before handshake candidates — the downlink does not lose packets with wide `h1–h4` (the exact AWG2 size, AWG 3.1 `random_trailers`) | C |
| [007 — AWG_OVER_WIREGUARD_DETOUR_GUARD](../../TASKS/007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) | The AWG-over-WG guard — removed, the cause is eliminated | C |
| [101 — WG_HANDSHAKE_GSO_RETRY_LOG_NOISE](../../TASKS/101-WG_HANDSHAKE_GSO_RETRY_LOG_NOISE/SPEC.md) | UDP GSO on the handshake paths of the wireguard-go fork. Part 1: a successful resend without GSO is Verbose, not ERROR (LxBox #95). Part 2: the burst before initiation goes one datagram per bind call — 1–3 byte junk no longer ends up in GSO and does not hang cards with hardware segmentation (issue #82) | I |
| [153 — AWG_MASQUERADE_OVER_DETOUR](../../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md) | The fork hook `SetHandshakeBurstFunc` (the burst as bare payloads before headroom) and the burst filter — the seam for the `lx.quic_sniff_decoy` byte before a QUIC-shaped burst (issue #64, two field reports of 2026-11-03). The `lx.awg_masquerade` key (`all`/`direct`) was removed in task 060, owner 2026-11-07; the `lx.quic_sniff_decoy` key was removed in the same task, owner 2026-11-13, the decoy is now `lx.sniff_guard.quic` | C |
| [112 — TAILSCALE_DIRECT_PATH_SEND_HEADROOM](../../TASKS/112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md) | The 8-byte headroom before the datagram in `Bind.Send()` is restored on all send paths: the graft zeroed it, and a Tailscale node (the same fork) did not send traffic over the direct UDP path (issue #33) | C |

Configuration examples — [docs-lx/lx-config.md](../../../docs-lx/lx-config.md)
and `EXAMPLES.md` in task 009.

## Documentation

A primer on the mechanics and the implementation in the fork — `docs-lx/amneziawg-explained.md` / `.ru.md`: the three layers of AWG, the MTU budget, the graft and validation, an `awg.conf` ↔ endpoint example, the upstream's position.

## Maintenance notes

- **The wire format lives in a separate fork** connected as a submodule.
  Format changes go there, and removal of our patches happens by bumping the
  submodule version, not by a core merge — see
  [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md).
- **The class of defects here is "a value from the config".** A parameter passes
  parsing but breaks the runtime at a boundary: zero, the maximum, an inverted min/max,
  an overlap of padding and header. Check every new parameter
  at the boundaries, not only at a typical value.
- **The symptom of a mismatch is "the node does not come up".** The obfuscation is symmetric,
  so any error looks the same: the handshake does not pass,
  there are no diagnostics. Verification is possible only against a real server.
