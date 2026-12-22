# PLAN: 079 — VPN_VOIP_PACKET_SNIFFERS

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

> 🔀 The plan of the first implementation. On the 1.15 line the Tailscale disco sniffer is upstream's, `tailscale-disco`; `tailscale_lx.go` and `ProtocolTailscale` are gone ([SPEC.md](SPEC.md)).

## Files

| File | Contents |
|------|----------|
| `common/sniff/openvpn_lx.go` | `OpenVPN` (packet) + `OpenVPNStream` (TCP, 2-byte length → same check) |
| `common/sniff/ike_lx.go` | `IKE` (packet): ISAKMP header, non-ESP marker on 4500 |
| `common/sniff/tailscale_lx.go` | `TailscaleDisco` (packet): magic + minimum length |
| `common/sniff/sip_lx.go` | `SIP` (packet) + `SIPStream` (TCP): request line, `Domain` from the Request-URI |
| `common/sniff/*_lx_test.go` | vectors + cross-test against the upstream sniffers |
| `constant/protocol.go` | `ProtocolOpenVPN`, `ProtocolIKE`, `ProtocolTailscale`, `ProtocolSIP` (into the `sniff-wireguard` block → rename the marker to `sniff-lx`) |
| `route/route.go` | packet defaults after `WireGuard`; stream defaults after `RDP` |
| `route/rule/rule_action.go` | four `case`s |
| `docs/configuration/route/sniff{,.zh}.md` | table rows |
| `docs-lx/lx-sniff.md`, `.ru.md` | shared page (R6) |

## Shape checks

**OpenVPN (UDP).** `b0 & 0x07 == 0` (key_id 0) and `b0 >> 3 ∈ {7, 10}`:
- plain: `len == 14`, `b[9] == 0` (ack count), `b[10:14] == 0` (packet-id);
- tls-crypt / tls-crypt-v2: `len >= 49`, `be32(b[9:13]) == 1`, `be32(b[13:17])`
  in the window [2010-01-01, now+1d];
- tls-auth: for H ∈ {16, 20, 28, 32, 48, 64}: `len == 22+H`, `be32(b[9+H:]) == 1`,
  `b[17+H] == 0`, `b[18+H:22+H] == 0`.
TCP: `be16(b[0:2]) == len-2`, then the same checks on `b[2:]`; for the stream — `Peek(2)`,
then `Peek(2+n)`; too few bytes → `ErrNeedMoreData`.

**IKE (UDP).** If `b[0:4] == 0` and `len >= 32` → shift by 4 (non-ESP on 4500).
28-byte header: SPIi ≠ 0, SPIr == 0, `version == 0x20 && exch == 34 && flags == 0x08`
or `version == 0x10 && exch ∈ {2, 4} && flags == 0`, `msgid == 0`,
`be32(length) == len(rest)`, next payload ≠ 0.

**Tailscale disco.** `b[0:6] == "TS\xf0\x9f\x92\xac"`, `len >= 78`.

**SIP.** First line up to `\r\n` (limit 1 KB): three tokens, the third is `SIP/2.0`,
the first is one of the methods, the second starts with `sip:`/`sips:`/`tel:`. `Domain` = host
from `sip[s]:[user@]host[:port][;params]`, only for `sip`/`sips`, LDH filter.
Stream — the same parsing through `bufio.Peek`, too few bytes → `ErrNeedMoreData`.

## Order and collisions

- `OpenVPN` `0x38/0x50`: uTP rejects versions 8/0 → no overlap; DTLS `0x16`, QUIC `≥0x80`.
- `IKE` starts with a random SPI: the only protection is SPIr == 0 + version + length; that is enough.
- `SIP` text: `DomainNameQuery` must reject it (in a test); stream — after `HTTPHost`
  (`http.ReadRequest` does not accept `SIP/2.0`, checked by a test).
- `TailscaleDisco` — a magic value, no collisions.

## Risks

- tls-auth with a non-standard HMAC length (e.g. `auth none` or whirlpool) is not recognized — accepted.
- OpenVPN behind `tls-crypt-v2` with `--tls-crypt-v2-verify` does not change the first packet — fine.
- SIP over TLS (5061) is `tls`, not our case.
