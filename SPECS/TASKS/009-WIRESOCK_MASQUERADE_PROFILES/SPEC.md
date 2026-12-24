# SPEC: 009 — WIRESOCK_MASQUERADE_PROFILES

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) |
| Status | C (complete) |

Declarative masquerade fields `Id` / `Ip` / `Ib` (domain / protocol / browser) —
from [WireSock Secure Connect](https://www.wiresock.net/) — which at the config level
expand into an AmneziaWG `I1` CPS string. Instead of a hand-written `i1=<b 0x...>` the user
sets a domain, a protocol and a browser, and the engine builds a decoy packet of the needed protocol.

An extension of [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md)
and [SPEC 005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md).
Tag `with_awg`; new files in the lx zones; the decoy goes out in the burst of our AmneziaWG layer (§2).

## Contents

- [1. What this is](#1-what-this-is)
- [2. Mechanism — I1 CPS](#2-mechanism--i1-cps)
- [3. Profiles](#3-profiles)
- [4. Browser (`Ib`)](#4-browser-ib)
- [5. Validation (fail-fast)](#5-validation-fail-fast)
- [6. Files (zones)](#6-files-zones)
- [7. Acceptance criteria](#7-acceptance-criteria)
- [8. Active probing — the boundary of one-sided masquerade (hypotheses)](#8-active-probing--the-boundary-of-one-sided-masquerade-hypotheses)
- [9. QUIC — one Initial (multi-packet was considered and rejected twice)](#9-quic--one-initial-multi-packet-was-considered-and-rejected-twice)
- [10. Out of scope](#10-out-of-scope)
- [11. References](#11-references)

---

## 1. What this is

`Id/Ip/Ib` is a declarative wrapper over `I1`. At the root of the endpoint the user sets:

```jsonc
{ "type": "wireguard", /* ... */ "id": "www.google.com", "ip": "quic", "ib": "chrome" }
```

and gets a decoy packet before every handshake, as if they had written `i1` by hand. The generators live
entirely in the option/transport layer.

| Field | Name | Meaning |
|-------|------|---------|
| `Id` | **Domain** | the masquerade domain (a mass-market legitimate one: `www.google.com`, `ozon.ru`…). Goes onto the wire as SNI / QNAME / SIP host |
| `Ip` | **Protocol** | the masquerade protocol: quic \| **dns** \| **stun** \| **sip** |
| `Ib` | **Browser** | `chrome` \| `chrome-full` \| `firefox` \| `curl`. Validated; only with `ip=quic`. Sets both the TLS fingerprint of the ClientHello (uTLS, tag `with_utls`) and the frame layout of the Initial: `chrome` — Chrome 155 without a PQ key_share, one 1250 B Initial; `chrome-full` — for stands only, not implemented in clients: Chrome 155 with X25519MLKEM768, one Initial of ~2 KB (IP fragmentation, does not pass on LTE); `firefox` — Firefox 148 from a capture of 149, neqo header; `""`/`curl` and a build without `with_utls` — generic CH. See §3.1, §4 |

The naming is WireSock's own (`i`nterface domain/protocol/browser); `ip` is
"protocol", not an IP address. Only WireSock and this core understand these keys; they
cannot change (the input contract). The result is a standard AmneziaWG `i1` CPS tag.

---

## 2. Mechanism — I1 CPS

For `dns`/`stun`/`sip` a CPS string is generated in the option/transport layer. The path: option →
`masqueI1` → `newAWGLayer` → `parsePacketTemplate` ([`awg_template.go`](../../../transport/wireguard/awg_template.go)):
the string takes the place of `i1`. For `ip=quic` there is no string: the layer keeps the generator from
`awgDecoyFunc` and calls it in `burst`, before every initiation, so every handshake gets a fresh Initial.
The decoy is a datagram of its own ahead of the handshake and carries no real data.

CPS engine semantics (`parseTemplateTag`): `<b 0xHEX>` static
bytes · `<r N>` N cryptographically random bytes · `<rc N>` ASCII letters · `<rd N>` digits. The decoy
is self-contained — it is a `<b>` skeleton plus, where needed, `<r>/<rc>/<rd>` entropy. The tags are those of
amneziawg-go; on the 1.14 line they are in the `wireguard-go` fork (`device/obf.go`).

S1–S4 padding is not used. The feature simplifies connecting to Cloudflare WARP, where init/response
must stay bit for bit as in plain WG, otherwise the server rejects the handshake.

---

## 3. Profiles

All profiles are our own client-initiated generators: `quic` — a fragmented QUIC
Initial (§3.1), `stun` — a WebRTC Binding Request (§3.2), `dns` — a client DNS query (§3.3),
`sip` — the first packet of a call: a full INVITE (i1), §3.2. The structure is a standard SIP call setup
(RFC 3261 §17). The LDH validator of the domain matches the
WireSock reference ([`amneziawg-install`](https://github.com/wiresock/amneziawg-install), MIT),
`quic_handshake.rs::is_valid_sni_hostname`.

**Device result (test phone, LTE with an active DPI):** at the time of the past runs only
`quic` passed (~340 ms); `stun` (Binding Request and the full WebRTC variant with
MESSAGE-INTEGRITY) and `dns` (query QR=0, QTYPE HTTPS) — Timeout. `sip` was then a single
packet and was not checked separately.

**Working hypothesis.** Why `dns`/`stun`/`sip` ended in Timeout is
not established for certain. The assumption is "the DPI cuts STUN/DNS/SIP to the WARP edge
`162.159.x:2408` as a protocol class" (raw STUN/DNS/SIP to a data-center IP is anomalous by
destination), but this is not proven. `sip` was for a time a pair i1 = INVITE, i2 = `100 Trying`;
on 2026-10-09 the second half was removed: `100 Trying` is the server's reply, the client does not send it, and
the WireSock server side (`amneziawg-proxy`) answers the INVITE with its own `100 Trying`.
The profile is designed to work with `junk`. Against WARP `sip` and `dns` do not work: the run of
2026-10-09 on LTE, §3.1. The working mechanism against WARP is `quic`; `dns`/`stun`/`sip`
are implemented in the right client-initiated form and kept for other servers.

### 3.1 QUIC — one Initial with a whole ClientHello

`ip=quic` emits a full QUIC Initial (RFC 9001) with a ClientHello where `Id` goes as the SNI.
The whole ClientHello lies in one Initial; the header and the layout of the CRYPTO frames repeat the stack
of the browser whose fingerprint the ClientHello carries (`Ib`, §4). The references are the captures in
`transport/wireguard/testdata/` (Chrome 147, Firefox 149; a README with the origin) and a capture of
Chrome 133 from LxBox §618:

| `Ib` | ClientHello | Frame layout | Header | Datagram |
|---|---|---|---|---|
| `chrome` | Chrome 155 without a PQ key_share (~470 B) | **chaos** — like `QuicChaosProtector` in quiche | SCID 0, pn_len 1, pn=1 | 1250 B |
| `chrome-full` (stands only) | Chrome 155 with X25519MLKEM768 (~1.75 KB) | chaos | the same | ~1.9–2.1 KB, one QUIC packet, the IP layer cuts it into 2 fragments |
| `firefox` | Firefox 148/149 without PQ (~665 B) | **flat** — one CRYPTO, no PADDING inside | SCID 3 bytes, pn_len 2, pn random, a QUIC packet sized to the frames + zeros after it up to 1252 (neqo) | 1252 B |
| `""` / `curl` | generic (~294 B) | flat + PADDING inside (ngtcp2 / quic-go) | SCID 0, pn_len 1, pn=0 | 1250 B |

**The decoy is generated for every handshake.** For `ip=quic` there is no static `i1`:
the layer has a generator (`awgLayer.decoy`) and before every
handshake initiation — start, rekey every 120 s, wake-up, reconnect — it calls it and sends a fresh
Initial with new DCID/SCID, TLS random, key_share, layout and ciphertext. A static `<b>` blob
(as it was before 2026-10-09) repeated one and the same datagram byte for byte every two minutes: a hash signature
for the DPI, a replay of the Initial of an already open connection for a QUIC-aware node, and a constant DCID
as a device identifier. The `dns`/`stun`/`sip` profiles stay a static CPS with `<r>` entropy: their
bytes are not bound by an AEAD, the engine randomizes them itself. For QUIC `id`/`ip`/`ib` are the parameters
of a live generator, not a one-time substitution of `i1`.

**Device-verified (LTE).** 2026-10-09, phone CPH2411, Tele2, Wi-Fi off, the app's VPN
stopped, the owner's check on the nodes of the folder `EXP-009 rc.1` (the rc.1 blobs as a static `i1` in
core lx.11, every node with its own WARP account): `P` (plain WG, the control) — does not work;
`ib=chrome` — works; `ib=firefox` — works; `ib=curl`/generic — works;
`ib=chrome-full` — does not work. The owner's decision: the schemes `chrome` (Chrome 155 without PQ,
the Chrome QUIC ClientHello, chaos layout, one 1250-byte Initial), `firefox` (Firefox 148 from a
capture of 149, SCID 3, pn_len 2, 1252 bytes with zeros after the packet) and `curl`/generic (a ClientHello
of ~294 bytes, one CRYPTO + PADDING, 1250 bytes) are considered confirmed on the device.
The common denominator of all passing forms is the whole ClientHello in one Initial under the MTU; the content of the
ClientHello and the frame layout do not affect passing the LTE DPI. The same day on the same stand
`ip=dns` (an EDNS query without options) and `ip=sip` (one INVITE) to WARP — do not work: as in the
June run, only a decoy in the QUIC form passes to the WARP endpoint `:2408`; `dns`/`sip`
remain for servers that answer such a decoy (WireSock `amneziawg-proxy` in the modes
`dns`/`sip`), do not use them against WARP. `chrome-full` is unfit on a mobile network: a fragmented IP packet does not reach
WARP (consistent with the partial pass of F in §618 on the wire). On the Mac (wire,
10-08 23:52) `chrome` 6/6 with the control 0/3.

**Chaos layout** is a step-by-step copy of `QuicChaosProtector::BuildDataPacket`
(`quiche/quic/core/quic_chaos_protector.cc`), with the quiche constants: the original CRYPTO is cut
2–10 times at a random point of a random frame (up to 11 CRYPTO in total; the first cut always succeeds, the next ones may land on a one-byte piece and be lost, as in Chrome), 2–10 PING are added,
the PADDING budget is smeared in random pieces before the frames, then the whole list of frames is
shuffled with Fisher–Yates. The order is not fixed: the frame with `offset=0` is sometimes first and sometimes
not, like in live Chrome. The only generator parameter is the datagram size range
(`quicGenParams`); the number of frames and PING is not configurable, it is Chrome's own.

**Why one packet.** The LxBox field runs §617/§618 (Mac, LTE): the order of CRYPTO frames
does not matter — an in-order and a shuffled Initial pass equally; what gets choked is an initiation in
which the ClientHello is smeared over several Initials (including a byte-for-byte copy of the three packets
of live Chrome with ML-KEM). So `chrome-full` does not repeat Chrome's three-packet first burst,
but puts the same ClientHello into one Initial larger than the MTU: at the QUIC level it is one packet, on the
wire — two IP fragments. The price is a dependence on IP fragments passing on the path (§618: F
passed partially). The explanation "the DPI parses the first frame as the beginning and fails open"
was refuted by §617.

`i1` is a decoy (src=nil, sent before the WG handshake); it does not complete a real TLS handshake,
its job is a valid first packet of a QUIC session to a CDN before the flow.

Invariants (checked by reverse parsing in the tests):
- **chaos** (`chrome`, `chrome-full`): 2 ≤ CRYPTO ≤ 11, 2 ≤ PING ≤ 10, PADDING is present, pn=1, SCID
  empty; on a sample of 200 packets `offset=0` occurs both first and not first;
- **flat** (`firefox`, `""`, `curl`): exactly one CRYPTO with `offset=0`, it is first, no PING;
  `firefox` — SCID 3, pn_len 2, zeros after the packet, no PADDING inside; generic — a PADDING tail
  inside, pn=0;
- **parity with the captures** (`TestQUICInitialCaptureParity`): both `.bin` files are decrypted by our
  crypto (known-answer), the extension set and the transport parameter set of the generated ClientHello
  match the capture (Firefox — and the extension order too); for `chrome-full` and the captures the first key_share
  is a hybrid;
- **dynamics** (`TestAWGLayerQUICDynamicDecoy`): for `ip=quic` the layer has no templates, the burst is
  one Initial per call with different DCID and ciphertext; `dns` and `stun` are one packet in the place of `i1`,
  `sip` leaves `i2` to the user (`TestAWGLayerStaticProfiles`);
- **I4.** The union of the CRYPTO frames by offset = a continuous valid ClientHello `[0..N)`,
  with no holes/overlaps, the SNI in place.

The crypto is RFC 9001 §5 (HKDF-Extract by DCID → `client in` → `quic key/iv/hp`,
AES-128-GCM, header protection; pn_len 1 or 2 by profile). A fresh DCID/SCID + TLS random +
an ephemeral x25519 on every call → different ciphertext. The packet is 1250 B (length field 1232) for chrome and
generic, 1252 B for firefox; `chrome-full` grows to fit the ClientHello (+128 B of headroom for chaos).

### 3.2 DNS / STUN / SIP

- **dns** — a client DNS query. Flags `0x0100` (QR=0, RD=1; byte2 zero), QDCOUNT=1,
  ARCOUNT=1; QNAME from `Id`, QTYPE HTTPS (`0x0041`, RR type 65 — the most frequent query of a
  modern browser), QCLASS IN; an OPT RR (TYPE `0x0029`, CLASS=1232, TTL=0, DO=0,
  RDLENGTH 0 — no options, like a stub resolver) → the whole datagram parses as one DNS query
  with no tail. The TXID `<r 2>` is fresh per packet. The former unknown EDNS option `0xFDE9` with 40
  random bytes (a legacy of the WireSock server S1 tail) was removed on 2026-10-09: no
  resolver sends that, a dissector flags it. A query, not a response: the client sends the query first.
  The generator is `masqueDNSQueryCPS`.
- **stun** — a WebRTC Binding Request. type `0x0001`, magic cookie `0x2112A442`, a fresh
  txn; attributes USERNAME (`0x0006`), ICE-CONTROLLING (`0x802a`), PRIORITY (`0x0024`),
  SOFTWARE (`0x8022` = `libwebrtc`), MESSAGE-INTEGRITY (`0x0008`, HMAC-SHA1), FINGERPRINT
  (`0x8028`, CRC-32). A request, not a response: the client sends exactly a request first.
  MESSAGE-INTEGRITY is structurally valid, but over an arbitrary ICE key (the decoy has no real password —
  an on-path DPI will not check the HMAC anyway). Fresh entropy per call; it carries no
  hostname. The generator is `stun_request_awg.go`.
- **sip** — the first packet of a SIP call (call setup, RFC 3261 §17): i1 = a full INVITE
  (request line + Via(branch=z9hG4bK)/To(no tag)/From(tag)/Call-ID/CSeq:N INVITE/Max-Forwards:70/
  Contact/Content-Type/`Content-Length: 0`, no SDP body), one self-contained valid
  UDP datagram; `i2` is empty. History of the forms: fragmenting one INVITE (head→i1, SDP→i2) left
  every datagram broken (UDP does not reassemble); a pair INVITE (i1) + `100 Trying` (i2) put a
  server reply into the client slot — a UAC never sends `100 Trying`, and the WireSock server side
  answers the INVITE with its own `100 Trying` (removed on 2026-10-09). The dialog identifiers
  (branch/tag/Call-ID/CSeq) are baked into `<b>` (`newSIPDialog` → `masqueSIPInviteCPS`), so that the
  headers of one message agree. The user names (display + local) and (if `Id`
  is empty) the host are pronounceable `PseudoGen` strings, fresh per generation; this is not a hardcode of
  the RFC example `alice@atlanta.com`/`bob@biloxi.com` (it is a public DPI beacon). `Id` is optional:
  set → host, empty → `pgHost()`. An explicit user `i2` next to `id/ip/ib` passes through
  as is. The generator is `sip_invite_awg.go`.
  Requires junk (`jc/jmin/jmax > 0`): the profile is designed to be sent together with junk packets in
  the same pre-handshake burst.

---

## 4. Browser (`Ib`)

`Ib` is validated (`chrome|chrome-full|firefox|curl`, only with `ip=quic`) and controls the
JA3/JA4 of the ClientHello (a build with `with_utls`) and the frame layout of the Initial (§3.1):

- **`ib=""` / `ib=curl`** → our own generic ClientHello (~294 B). uTLS has no
  curl-QUIC fingerprint, so curl degrades to generic. Flat layout.
- **`ib=chrome`** → a ClientHello through uTLS (the fork submodule `submodules/utls`, the same as for
  REALITY): the preset `HelloChrome_155` describes Chrome's TCP ClientHello, while the browser's QUIC ClientHello
  is different, so the spec is rebuilt from the captures of Chrome 133 (LxBox §618) and Chrome 147
  (`testdata/chrome_147_initial.bin`): ciphers — only the three TLS 1.3 ones (no GREASE and no TLS 1.2); groups
  `X25519, P-256, P-384` without GREASE; extensions exactly the 11 that Chrome sends in QUIC:
  `server_name`, `supported_groups`, ALPN `h3`, `signature_algorithms` (9 algorithms from the capture),
  `key_share`, `psk_key_exchange_modes`, `supported_versions`, `compress_certificate`, ALPS `h3`,
  GREASE ECH and `quic_transport_parameters` (57) with Chrome's parameters: `initial_rtt` (0x3127,
  always sent, the value from a plausible range), `max_datagram_frame_size` 65536,
  `version_information` v1+GREASE, `max_udp_payload_size` 1472, limits 6/15 MB, 100/103 streams,
  idle 30 s, an empty `initial_source_connection_id`, a GREASE parameter of random length 0–15;
  the parameter order is shuffled on every call (quiche shuffles: 133 and 147 differ).
  Not sent, as with Chrome in QUIC: GREASE extensions, `trust_anchors` (not in 147),
  `ec_point_formats`, `status_request`, SCT, `session_ticket`, `extended_master_secret`,
  `renegotiation_info`; `pre_shared_key`/`early_data`/token are attributes of a repeat visit. The hybrid
  `X25519MLKEM768` (~1.2 KB) is removed from supported_groups and key_share — the ClientHello (~470 B)
  fits into one 1250 B Initial; this is the fingerprint of Chrome 155 with
  `PostQuantumKeyAgreementEnabled=false`. Chaos layout, SCID empty, pn_len 1, pn=1.
- **`ib=chrome-full`** — a mode for stands only, the owner's decision 2026-10-09: it is not implemented in clients
  (LxBox, launcher, presets) and is not surfaced in the UI.
  The same QUIC spec, the hybrid key_share is kept first in key_share (ClientHello ~1.75 KB),
  one Initial of ~1.9–2.1 KB, larger than the MTU. The fingerprint of current Chrome; the datagram is not Chrome's
  (Chrome sends three of 1250), the choice is justified in §3.1. Does not pass on LTE (2026-10-09, §3.1):
  IP fragments do not reach WARP; not checked against a WireSock server on quinn (>1480 bytes).
- **`ib=firefox`** → the preset `HelloFirefox_148`, rebuilt for QUIC from a capture of Firefox 149
  (`testdata/firefox_149_initial.bin`): three TLS 1.3 ciphers in NSS order; 15 extensions in
  capture order (NSS orders them differently in QUIC than in TCP): `extended_master_secret`,
  `delegated_credentials`, `record_size_limit`, ALPN `h3`, `status_request`,
  `signature_algorithms` (11), `renegotiation_info`, `compress_certificate`, `server_name`,
  `key_share` (X25519, P-256), `supported_versions`, `supported_groups` (X25519, P-256, P-384,
  P-521 — no FFDHE), `psk_key_exchange_modes`, `quic_transport_parameters`, GREASE ECH; no
  `ec_point_formats`, SCT, `session_ticket`. The transport parameters are 13 from the capture in id order:
  idle 30 s, `initial_max_data` 24 MB, bidi_local 12 MB, bidi_remote/uni 1 MB, 100/100 streams,
  `max_ack_delay` 20, `active_connection_id_limit` 8, `initial_source_connection_id` = SCID (3
  bytes), `version_information`, `min_ack_delay` (draft, 1000), `max_datagram_frame_size` 65535.
  The PQ hybrid is cut (one packet). The neqo header: SCID 3 bytes, pn_len 2, pn random, zeros
  after the packet up to 1252. Flat layout. Device-verified on LTE 2026-10-09 (§3.1).
- **The GREASE version** in `version_information` is computed by us: `(rand & 0xf0f0f0f0) | 0x0a0a0a0a`
  (the helper of the utls fork sets `| 0x0a0a0a0a` without a mask and gives the form `?a?a?a?a` in 1 case out of 256).

**A valid QUIC ClientHello is needed for servers that answer the decoy.** Before 2026-10-09 the uTLS path (since
2026-06-18) sent a TCP ClientHello inside the Initial: without extension 57, with TLS 1.2 ciphers and
TCP extensions. On WARP this did not show (Cloudflare silently drops the decoy, §9), but
the WireSock server side — `amneziawg-proxy/src/quic_handshake.rs` — runs a
QUIC server on `quinn-proto`+`rustls`: it decrypts the Initial, parses the ClientHello, picks a
certificate by SNI and answers with a server flight (Initial + Handshake with the certificate),
so that an observer sees the server's reply too. `rustls` rejects a ClientHello without `quic_transport_parameters` —
instead of a certificate a `CONNECTION_CLOSE` with a TLS alert would go out, that is, a QUIC session
cut by the server at the first packet. The generic ClientHello (`ib=""`) did not have this defect.
- Without the `with_utls` tag `ib=chrome/chrome-full/firefox` degrade to the generic CH (a stub file);
  the layout still follows `Ib`.

Code: `quic_clienthello_utls_awg.go` (+ stub `…_utls_stub_awg.go`), the layout is in
`quic_initial_awg.go`.

---

## 5. Validation (fail-fast)

- **Mutual exclusion with `I1`** — both `i1` and `id/ip/ib` set → an error.
- **`Ip ∈ {quic,dns,stun,sip}`** (lower); empty while `Id`/`Ib` is set → an error.
- **`Id` is required only for `quic`** (SNI); optional for `dns` (QNAME or a pseudo-domain) and for
  `sip` (set → SIP host, empty → a pseudo-host is generated) and `stun` (hostname-less).
- **The strict LDH check** applies whenever `Id` is set (labels alnum+hyphen+`_`,
  no edge hyphen, ≤63, total ≤253, a trailing dot is ok). This is a security boundary: the domain goes into
  SIP text / DNS QNAME / TLS SNI — control bytes (`\r\n\0\t`) and SIP/URI metacharacters
  (`> ; @ "`) would give an injection. It matches `is_valid_sni_hostname`.
- **`Ib` ∈ {chrome,chrome-full,firefox,curl}** (lower) and only with `ip=quic`; otherwise an error.

---

## 6. Files (zones)

| File | Zone | What |
|------|------|------|
| `option/wireguard_awg.go` | lx | the fields `Id/Ip/Ib` |
| `transport/wireguard/masque_awg.go` | lx, `with_awg` | the `masqueI1` dispatcher + validation + DNS query + `cpsBuilder` |
| `transport/wireguard/quic_initial_awg.go` | lx, `with_awg` | QUIC Initial: varint, randomized frame plan (I1–I4) + `quicGenParams`, RFC 9001 assembly |
| `transport/wireguard/quic_clienthello_awg.go` | lx, `with_awg` | generic TLS 1.3 ClientHello (SNI=`Id`) + dispatch by `Ib` |
| `transport/wireguard/quic_clienthello_utls_awg.go` | lx, `with_awg && with_utls` | uTLS browser ClientHello (chrome/chrome-full/firefox JA3, §4) |
| `transport/wireguard/testdata/` | lx | captures of Chrome 147 / Firefox 149 (BSD-3, from wiresock-boringtun), README |
| `transport/wireguard/awg_layer.go` | lx, `with_awg` | the `masqueI1` call in `newAWGLayer`; `burst` — the generated decoy, the templates, the junk |
| `transport/wireguard/awg_template.go` | lx, `with_awg` | the CPS engine: parsing and building of `i1`–`i5` |
| `transport/wireguard/quic_clienthello_utls_stub_awg.go` | lx, `with_awg && !with_utls` | a fallback to generic when uTLS is not built |
| `transport/wireguard/quic_crypto_awg.go` | lx, `with_awg` | HKDF / AES-128-GCM / header protection |
| `transport/wireguard/stun_request_awg.go` | lx, `with_awg` | STUN WebRTC Binding Request (FINGERPRINT + MESSAGE-INTEGRITY) |
| `transport/wireguard/sip_invite_awg.go` | lx, `with_awg` | the first packet of a SIP call: a full INVITE (i1), no SDP |
| `transport/wireguard/pseudo_gen_awg.go` | lx, `with_awg` | pronounceable pseudo-names/host/IP (for SIP) |
| `transport/wireguard/device_awg.go` | lx, `with_awg` | `awgDecoyFunc` — the decoy generator for every handshake initiation |
| `transport/wireguard/masque_awg_test.go`, `quic_initial_awg_test.go`, `quic_clienthello_utls_awg_test.go`, `device_awg_test.go` | lx, `with_awg` | tests |

---

## 7. Acceptance criteria

- **Structural validity of each profile** (by reverse parsing, not a tautology): QUIC —
  our own output is AEAD-decrypted (the tag matches), the frame walk gives 2–11 CRYPTO + ≥2
  PING + PADDING for the chaos profiles, the CRYPTO frames reassemble into a valid
  ClientHello with SNI=`Id` (I4); DNS — a valid EDNS query (QR=0, QNAME=`Id`, QTYPE HTTPS,
  OPT with RDLENGTH 0, no tails); STUN — a Binding Request (cookie, the attributes tile the message,
  FINGERPRINT CRC-32 matches, USERNAME + MESSAGE-INTEGRITY are present); SIP — i1 is a valid
  INVITE request (request line `INVITE ... SIP/2.0`, Via/Max-Forwards/From/To-without-tag/Call-ID/
  CSeq/Contact, `Content-Length: 0`, no SDP body), i2 is empty, names are not hardcoded.
- **QUIC randomization:** the chaos layout is fresh on every call; the census (2–11 CRYPTO, 2–10
  PING, PADDING) and the I4 assembly hold on every sample (a stress test), two generations → different
  fragment offsets (no fixed signature); on 200 samples `offset=0` is sometimes first and sometimes not.
  The variable datagram size (`quicGenParams`) holds the same.
- **Uniqueness:** two QUIC calls with one SNI → different DCID/TLS random → different
  ciphertext; two STUN calls → different txn/ufrag/key → a different blob.
- **`Ib` JA3 and layout (a build with `with_utls`):** `ib=chrome` → three TLS 1.3 ciphers, 11 extensions
  of Chrome's QUIC set without GREASE extensions, Chrome's TP set (ignoring GREASE ids), key_share
  X25519, chaos, pn=1, 1250 B; `ib=chrome-full` → the hybrid first in key_share, the ClientHello and
  the datagram > 1250 B, chaos; `ib=firefox` → three NSS ciphers, 15 extensions in capture order, groups
  without PQ and FFDHE, Firefox's TP set, SCID 3 bytes = `initial_source_connection_id`, pn_len 2, zeros
  after the packet, 1252 B, flat; `ib=""`/`curl` → generic ~294 B, flat, pn=0. Parity with the
  captures of `testdata/` (decryption by our crypto, the extension/TP sets). Without `with_utls`
  chrome/chrome-full/firefox degrade to generic (the stub compiles and is tested).
- **A long domain:** a valid LDH domain of any length (≤253) is generated without error (the PADDING
  budget absorbs the difference; the CH grows with the SNI length, the invariants hold).
- **The CPS is accepted by the real engine:** `newAWGLayer` with `dns`, `stun` and `sip` builds the packet through
  `parsePacketTemplate` (`TestAWGLayerStaticProfiles`).
- **Validation:** a conflict with `I1`, an unknown `Ip`, an empty `Id` for quic,
  a control byte/metacharacter in the domain, `Ib` outside the set / not with quic — errors; no panic.
- **Gating:** `Id/Ip/Ib` without `with_awg` → "awg support not built".
- **Regression:** plain WG and an explicit `I1` without masquerade — byte for byte.
- `go build` (without tags and with `-tags with_awg`) ok; `go test -tags with_awg ./transport/wireguard/...`
  green; `gofmt -l` of the lx files is empty.
- **Device smoke:** a node with `ip=quic` with a fragmented Initial brings the tunnel up and carries
  real traffic through an active DPI — verified live.

---

## 8. Active probing — the boundary of one-sided masquerade (hypotheses)

This section is hypotheses, not device facts. The device facts we have are exactly those in §3: `quic`
passes (~340 ms), `dns`/`stun`/`sip` — Timeout even after the direction was fixed to
client-initiated. This section explains the mechanism under the empirical conclusion of §3 and why it
limits a one-sided (client-only) decoy. We do not observe the DPI's internal logic,
so everything below is a model, not a measurement.

**H3 (thesis, high confidence).** A one-sided decoy works only if the target server
answers this protocol on the same port. The client emits only the client side of the
protocol; it cannot answer a check. This is structurally unavoidable (see §2:
the decoy is a self-contained datagram with no ciphertext tail;
the client answers only a valid
WG handshake, not an arbitrary protocol check). This is the "(protocol + destination)" of §3,
brought down to a mechanism. H3 holds under any of the three causal models below.

The specific reason `dns`/`stun`/`sip` to the WARP edge `162.159.x:2408` fail is not
observable by us and is compatible with at least three DPI models:

1. **Passive destination reputation (the model §3 supports).** Raw
   DNS/STUN/SIP to a data-center IP is anomalous in itself (DNS lives on a `:53` resolver, STUN — on a
   STUN server) and is cut as a protocol-to-destination class, with no check and no reply.
   Under this model `quic` passes not because someone answered, but because QUIC/HTTP3-to-a-CDN is an
   expected traffic picture by shape (no responder is needed at all).
2. **A passive protocol allowlist per destination class** — a special case of (1): to a data-center
   IP an expected set is allowed, QUIC is in it, raw DNS/STUN/SIP is not.
3. **Active probing (the least confirmed model).** Having seen a decoy, the DPI itself sends a check
   packet to the same 5-tuple (its own QUIC Initial / a version-negotiation trigger, a DNS query,
   a STUN Binding Request, a SIP OPTIONS) and waits for a protocol-correct reply. Then:

   H1 (active-check hypothesis, medium confidence). If the DPI actively probes a
   `quic` decoy and the Cloudflare edge answers QUIC on this 5-tuple, the probe
   is satisfied and the flow is classified as legitimate QUIC: someone else's responder
   answers it, not the client.

   H2 (active-check hypothesis, medium confidence). On the same `162.159.x:2408` there is no
   DNS resolver, STUN server or SIP UA. An active probe over these protocols will not get
   a protocol-correct reply with any client decoy.

**The weak link of H1 is an unchecked condition.** `:2408` is the WireGuard port of WARP. Whether the
Cloudflare edge answers QUIC/HTTP3 on exactly this UDP port (and not on the standard `:443`) is not
confirmed by a packet capture. That the edge speaks QUIC across the fleet does not prove that this port answers a QUIC
Initial. Test T3 checks the condition.

**The overall conclusion and its condition.** Under the active model, `dns`/`stun`/`sip` need a
controlled server with a probe responder (the two-sided model of WireSock `amneziawg-proxy`, see
§11), and they are applicable only to self-hosted AmneziaWG, not to WARP. But if the DPI is passive
(the §3 model), a responder fixes nothing: the problem is not the absence of a reply, but that raw
DNS/STUN/SIP to a data-center IP are anomalous by destination — only a protocol-appropriate
destination (DNS on `:53`, etc.) helps, not a co-located responder on the same WG port. The conclusion
"non-QUIC needs a self-hosted responder" is correct only under the active model and stays
a hypothesis. So the code makes one decoy packet, and `i2..i5` are left free
for self-hosted/multi-decoy.

The destination reputation is described in more detail in `transport/wireguard/masque_awg.go` (the DNS generator) and in
§3; this section generalizes them into a probe model. The server side / probe response is out of scope (§10).
The source of the device facts is LxBox task 146; the habr article 1047080 describes WireSock's two-sided model
architecturally (without byte specs and without measurements) — it confirms the
mechanism of H3, but does not serve as device evidence.

### 8.1 Falsifiable device tests

The same phone + LTE/WARP DPI that gave §3. All decoys are in `i1` unless stated otherwise; `jc`/junk and
the real WG handshake are a constant.

- **T1 — destination vs protocol (tests H2/H3).** Point `ip=dns` (and separately `stun`,
  `sip`) at a self-hosted AmneziaWG whose host runs the matching responder on
  the same UDP port. *Prediction:* they pass, whereas to WARP `:2408` — Timeout → confirms
  H2+H3. If they fail even with a co-located responder → H2/H3 (in the active form) are refuted (the blocker
  is another — e.g. a signature of raw protocol-to-any-data-center).
- **T2 — active probe vs passive reputation.** On a controlled server, log incoming
  UDP on the WARP 5-tuple after every decoy. *Under the active model:* after a QUIC decoy an unsolicited
  incoming QUIC-shaped probe is visible (not from the WG server). If there is no probe, and `dns`/`stun`/`sip` still
  fail → the active probe is refuted, the mechanism is passive destination reputation (H3 holds in a
  weak form).
- **T3 — the "free responder" control for QUIC (tests H1).** Point a `ip=quic` decoy at an
  IP/port without a QUIC responder (a plain UDP echo or `:2408` of a non-Cloudflare host). *Prediction:*
  `ip=quic` starts to Timeout, like dns/stun/sip — meaning the success was carried by the Cloudflare responder, not
  by the QUIC bytes themselves. If `quic` still passes → H1 is refuted. T3 is the only thing that
  removes the weak link of H1 (`:2408` vs `:443`).

---

## 9. QUIC — one Initial (multi-packet was considered and rejected twice)

`ip=quic` emits one Initial (the slots `i1..i5` are not used) with a whole ClientHello inside — for any
`Ib`, including `chrome-full`, where the datagram grows past the MTU for this (§3.1).

**Rejected (1): two independent Initials with different DCIDs (i1+i2).** Implemented and device-verified
as safe for the WARP handshake, but wrong by QUIC design: every DCID is a separate
QUIC connection, two Initials read as two abandoned connections. A continuation of the same connection
(a 1-RTT short header with the same DCID) is impossible: the short header is device-blocked (commit `64ce4a47`),
and 1-RTT before the server's reply is an impossible QUIC state. (`masqueQUICSecondInitialCPS` was removed.)

**Rejected (2): a ClientHello smeared over several Initials of one DCID, like Chrome with
ML-KEM.** The LxBox field run §618 (Mac, wire, 2026-10-08): all multi-packet forms — two
Initials in order, boundaries by SNI, exactly 1200 B, with a token, a byte-for-byte copy of three packets of live
Chrome 133 — are choked on wartune.mail.ru and most domains (the exception is apteka.ru);
only the forms where the whole ClientHello went in one QUIC packet pass, including one Initial
larger than the MTU with IP fragmentation. A multi-packet initiation also "poisons" the 5-tuple for
several minutes. The discriminating test "two packets, the first carries a whole ClientHello" (D) was not run
at the time of writing; the wording of the cause (the number of packets or an incomplete first Initial) is open,
and does not affect the implementation — both variants lead to one Initial.

**A remark about the burst.** The decoy and the templates `i1..i5` are sent as
independent UDP datagrams before the genuine initiation: the module hands the layer a finished
initiation, MACs included (`linkPeer.SendInitiation` in `link_lx.go`), the burst goes out ahead of it, each datagram in a
send of its own, and nothing of it gets into the initiation, which without `S1`–`S4` and `H1`–`H4` is a stock WG one.
Cloudflare reacts only to a valid initiation and drops the decoy as non-WG noise. So no decoy
changes the handshake.

---

## 10. Out of scope

- `dns`/`stun` fragmentation (a separate task if needed).
- The server side / probe response (client-only) — but see §8: the non-QUIC profiles make sense
  only with your own responder server (that is the server side, out of scope of this spec).
- A byte-identical imitation of a specific traffic capture (randomization lowers the signature).
- Multi-packet QUIC (i1+i2 with different DCIDs; a ClientHello over several Initials) — considered and rejected (§9).
- The behavioral plane (timing / variability of sizes between connections) — a separate
  direction, if passive shape becomes insufficient.

---

## 11. References

- RFC 9000 §16 (varint), §14.1 (Initial ≥1200), §17.2.2 (Initial), §19.6 (CRYPTO), §19.7 (PING), §19.1 (PADDING)
- RFC 9001 §5 (Initial secrets), §5.4 (header protection) · RFC 6891 (EDNS OPT) · RFC 5389 (STUN) · RFC 3261 (SIP)
- WireSock open source (the dns/stun/sip structure): <https://github.com/wiresock/amneziawg-install> (`amneziawg-proxy/src/transform.rs`, `quic_handshake.rs`)
- CPS engine: `transport/wireguard/awg_template.go`; the original — amneziawg-go `device/obf*.go`
- Wiring: `transport/wireguard/awg_layer.go`, `device_awg.go`, `option/wireguard_awg.go`
