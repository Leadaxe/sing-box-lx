# EXAMPLES — WireSock-style masquerade `id` / `ip` / `ib`

> 🌐 Русская версия: **[EXAMPLES.ru.md](EXAMPLES.ru.md)**.

A practical how-to for the masquerade fields ([SPEC 009](SPEC.md)). This is a wrapper over AmneziaWG `i1`:
instead of a hand-written CPS string `i1=<b 0x...>` you write a domain/protocol/browser, and the
engine builds a decoy packet of the chosen protocol and sends it as `i1` before the handshake.

Requires a build with `with_awg`. Without the tag, any `id`/`ip`/`ib` is rejected:
`AmneziaWG (awg) support is not included in this build, rebuild with -tags with_awg`.

## Contents

- [1. Three fields](#1-three-fields)
- [2. Examples by profile](#2-examples-by-profile)
- [3. What to choose](#3-what-to-choose)
- [4. Checking](#4-checking)
- [5. Common errors (verbatim messages)](#5-common-errors-verbatim-messages)
- [6. Limitations](#6-limitations)

---

## 1. Three fields

| Field | Name | Values | Required |
|-------|------|--------|----------|
| `id` | domain | LDH host (`www.google.com`, `ozon.ru`, `_dmarc.example.com`) | **required only for `quic`** (SNI); optional for `dns` (QNAME or pseudo-domain), `sip` (host or pseudo-host) and `stun` (ignored) |
| `ip` | protocol | `quic` \| `dns` \| `stun` \| `sip` | yes |
| `ib` | browser | `chrome` \| `firefox` \| `curl`; `chrome-full` is for stands only, not for clients | no (only with `ip=quic`) |

Minimum: `ip` always; plus `id` for `quic`. For `dns`/`sip`/`stun`, `ip` alone is enough
(`id` is optional: for `sip` a pseudo-host is generated without it, for `stun` it does not go into the packet).
If `id` is set, it is always validated (LDH).

### Where `id` ends up on the wire

| `ip` | decoy packet | `id` visible on the wire? |
|------|--------------|-----------------------------|
| `dns` | EDNS OPT query (QR=0), `id` = **QNAME** | **yes**, in clear text |
| `sip` | SIP INVITE request, `id` = **host** in the URI (or a pseudo-host) | **yes** (if set), in clear text |
| `quic` | fragmented QUIC Initial, `id` = **SNI** in the ClientHello | **yes** — the DPI derives the keys from the DCID and reads the SNI (if it reassembles the fragments in order) |
| `stun` | STUN Binding Success Response | **no** — STUN has no field for a domain |

**Conclusion:** `ip=dns`/`ip=sip`/`ip=quic` carry the domain onto the wire (`id` as QNAME /
SIP host / SNI respectively). `stun` gives a decoy without a domain (masquerade by the
*shape* of the protocol, not by the host name).

---

## 2. Examples by profile

All examples omit `log`/`outbounds`/`route` — only the endpoint fields are kept.
Substitute your own `private_key` / `peers` / `address`.

### 2.1 QUIC (for Cloudflare WARP)

```jsonc
{
  "type": "wireguard",
  "tag": "warp",
  "mtu": 1280,
  "address": ["172.16.0.2/32", "2606:4700:110:8000::2/128"],
  "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70,
  "id": "www.google.com",
  "ip": "quic",
  "ib": "chrome",
  "peers": [
    {
      "address": "engage.cloudflareclient.com",
      "port": 2408,
      "public_key": "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
      "allowed_ips": ["0.0.0.0/0", "::/0"],
      "persistent_keepalive_interval": 25
    }
  ]
}
```

Generates a **QUIC Initial** (RFC 9001) with a whole ClientHello, where `id` (`www.google.com`) is
the **SNI**. `ib` sets the fingerprint and the layout: `chrome` is Chrome 155 without a PQ key_share,
one 1250-byte packet, with the ClientHello cut into 2–11 CRYPTO frames with PING and PADDING
scattered between them, like `QuicChaosProtector` in Chrome; `chrome-full` is Chrome 155 with
`X25519MLKEM768`, one Initial about 2 KB over the MTU (IP fragmentation); `firefox` / `curl` /
empty — one CRYPTO frame plus PADDING. The generator is `quic_initial_awg.go`,
`quic_clienthello_awg.go`, `quic_clienthello_utls_awg.go`, `quic_crypto_awg.go`.

`id` is **required** for `quic` (it becomes the SNI in the ClientHello). The minimal
form is `"id": "<domain>", "ip": "quic"` (plus the optional `"ib"`):

```jsonc
{ /* ...endpoint... */ "jc": 4, "jmin": 40, "jmax": 70, "id": "www.google.com", "ip": "quic", "ib": "chrome" }
```

### 2.2 DNS (the domain is visible on the wire)

```jsonc
{
  "type": "wireguard",
  "tag": "awg-dns",
  "mtu": 1280,
  "address": ["10.0.0.2/32"],
  "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70,
  "id": "www.google.com",
  "ip": "dns",
  "peers": [
    { "address": "192.0.2.1", "port": 51820,
      "public_key": "<server-public-key-base64>",
      "allowed_ips": ["0.0.0.0/0"], "persistent_keepalive_interval": 25 }
  ]
}
```

Generates a client DNS **query** (~43 bytes): a DNS header (QR=0, RD=1), a question with
QNAME = `www.google.com` and QTYPE HTTPS (type 65), an OPT RR (TYPE 41, UDP size 1232) with no options —
the shape of a stub-resolver query. It parses as one valid DNS query with no trailing bytes. **`id` here is
the QNAME, visible to the DPI.**

**Not confirmed against WARP DPI.** On the test LTE/WARP DPI, `ip=dns` is a Timeout (like `stun`):
the DPI cuts DNS/STUN to the WARP edge `:2408` as a protocol class (raw DNS lives on :53, not on
a data-center IP). For WARP use `ip=quic`. `ip=dns` is kept for other providers
whose DPI only checks that the packet is well-formed.

### 2.3 STUN

```jsonc
{
  "type": "wireguard", "tag": "awg-stun", "mtu": 1280,
  "address": ["10.0.0.2/32"], "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70,
  "id": "stun.l.google.com",
  "ip": "stun",
  "peers": [
    { "address": "192.0.2.1", "port": 51820,
      "public_key": "<server-public-key-base64>",
      "allowed_ips": ["0.0.0.0/0"], "persistent_keepalive_interval": 25 }
  ]
}
```

Generates a STUN Binding Success Response (52 bytes): type `0x0101`, magic cookie
`0x2112A442`, a random transaction ID, XOR-MAPPED-ADDRESS + SOFTWARE. **`id`
is validated but does not go into the STUN packet** (there is no field for a domain).

### 2.4 SIP (the domain is visible on the wire)

```jsonc
{
  "type": "wireguard", "tag": "awg-sip", "mtu": 1280,
  "address": ["10.0.0.2/32"], "private_key": "<client-private-key-base64>",
  "jc": 4, "jmin": 40, "jmax": 70,
  "id": "pbx.example.com",
  "ip": "sip",
  "peers": [
    { "address": "192.0.2.1", "port": 51820,
      "public_key": "<server-public-key-base64>",
      "allowed_ips": ["0.0.0.0/0"], "persistent_keepalive_interval": 25 }
  ]
}
```

Generates the first packet of a SIP call: **i1 is a full INVITE**
(`INVITE sip:<user>@pbx.example.com SIP/2.0`, Via(branch)/To/From(tag)/Call-ID/CSeq:N INVITE/
Max-Forwards:70/Contact, `Content-Length: 0`, no SDP), one valid datagram; `i2` is empty
(`100 Trying` is the server's reply, the client does not send it). User names are pronounceable
pseudo-strings (not hardcoded, not the RFC beacon alice/bob).
**`id` is the host in the URI, visible to the DPI.** `id` for sip is **optional**: without it a
plausible pseudo-host is generated.

**Needs `junk`.** The profile is designed for `jc/jmin/jmax > 0` (set in the example above) — SIP decoys
go out together with the junk packets in one pre-handshake burst.

**Status against WARP DPI: does not work** (LTE, 2026-10-09, one INVITE, own WARP key per node) —
like `dns`. Only `ip=quic` gets through to WARP; `sip`/`dns` are for servers that answer such a
decoy (WireSock `amneziawg-proxy`).

---

## 3. What to choose

- **Connecting to WARP under a real DPI** → `ip=quic`, `id=<popular domain>`,
  `ib=chrome`. One QUIC Initial with a Chrome 155 ClientHello and `id` as the SNI; device-verified
  against a real LTE DPI (2026-10-09, rc.1 form). `ib=chrome-full` is for stands only and is not implemented in clients: the same with an ML-KEM key_share
  at the cost of IP fragmentation; it does not pass on LTE.
- **You need the DPI to see an "allowed" domain** → `ip=quic`/`ip=dns`/`ip=sip` with a
  regionally popular `id` (SNI / QNAME / SIP host).
- **STUN** is a niche option (looks like a STUN server reply); it carries no domain.

---

## 4. Checking

```sh
# build with all the needed tags
go build -tags "with_wireguard with_gvisor with_awg" -o ./sing-box ./cmd/sing-box

# check the config
./sing-box check -c config.json      # empty = ok
```

Mapping to `awg.conf` (WireSock/awg-quick): the `id`/`ip`/`ib` fields are the analog of
`I1` from `[Interface]`, only in declarative form. You cannot set `i1` and
`id`/`ip`/`ib` at the same time.

---

## 5. Common errors (verbatim messages)

| Config | Error |
|--------|-------|
| `i1` **and** `id`/`ip`/`ib` together | `amneziawg: id/ip/ib masquerade conflicts with an explicit i1; use one or the other` |
| `id` is set, `ip` is not | `amneziawg: ip (masquerade protocol) is required when id/ib is set; one of quic\|dns\|stun\|sip` |
| `ip` is not in the set | `amneziawg: unknown masquerade protocol "ftp"; one of quic\|dns\|stun\|sip` |
| `ip=quic` without `id` | `amneziawg: id (masquerade domain) is required for ip=quic (it becomes the ClientHello SNI)` |
| `ip=dns` without `id` | **not an error** — a pseudo-domain (QNAME) is generated |
| `ip=sip` without `id` | **not an error** — `id` is optional, a pseudo-host is generated |
| `ip=stun` without `id` | **not an error** — `id` is optional, a decoy without a domain |
| a domain with `\r\n`/`;`/`@`/space | `amneziawg: invalid masquerade domain "...": illegal character (only a-z A-Z 0-9 - _ allowed)` |
| `ib` is not in the set | `amneziawg: unknown masquerade browser "safari"; one of chrome\|chrome-full\|firefox\|curl` |
| `ib` with `ip≠quic` | `amneziawg: ib (browser) is only meaningful with ip=quic, got ip="dns"` |
| without `with_awg` | `AmneziaWG (awg) support is not included in this build, rebuild with -tags with_awg` |

The domain goes through **strict LDH validation** (like SNI in WireSock): labels from
`a-z A-Z 0-9 - _`, ≤63 bytes, no hyphen at the edges; the whole name ≤253, no leading dot;
one trailing dot is allowed. This is a security boundary — the domain goes into SIP text and into
the DNS QNAME, so control bytes and metacharacters are rejected (injection protection).

---

## 6. Limitations

- This is a **decoy before the handshake**, not a full protocol session. One packet of the right
  shape, then ordinary AWG traffic.
- **`id` must route to the same place as the WG endpoint.** Any domain routing on the path (our own core
  on a router with a QUIC sniffer, LxBox/the launcher with domain rules) classifies a UDP flow by its
  first packet — that is, by the decoy SNI — and sends the whole 5-tuple, WG handshake included, to the route
  of that domain. Checked on 2026-10-09: behind a router with the rule "`.ru` via a Russian provider", a decoy with
  `wartune.mail.ru`/`mail.com`/Amazon broke the tunnel to WARP, with `login.microsoftonline.com` it
  worked, and plain WG worked. This is a routing property, not a decoy one.
- **QUIC reveals the SNI**: `id` goes onto the wire as the SNI in the ClientHello. `stun` does not
  carry a domain (see §1). Passing relies on a valid Initial with a whole ClientHello at the head of the flow,
  not on hiding the SNI and not on frame order (field runs §617/§618).
- **`ib` sets the fingerprint and the layout** (with the `with_utls` tag): `chrome`/`chrome-full` —
  Chrome 155 JA3/JA4 and a chaos frame layout, `firefox` — Firefox 148 (from a capture of 149) and a flat layout,
  `curl`/empty — a generic ClientHello and a flat layout.
- A byte-for-byte replay of WireSock traffic is **not** done: the entropy is ours
  (cryptographically random `<r>`, for QUIC fresh DCID/random/x25519 per call), not
  a payload-seeded PRNG (this is a standalone I1, not the server S1–S4 padding).
- Field check: `ip=quic` (fragmented Initial) is **device-proven against a
  real LTE DPI**. For `dns`/`stun`/`sip`, no systematic field A/B check
  against a specific DPI was done — what is confirmed is acceptance by the engine, structural
  validity and `sing-box check`.

See also: [SPEC.md](SPEC.md),
[IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md),
the short version is in `docs-lx/lx-config.md` (section "Masquerade id/ip/ib").
