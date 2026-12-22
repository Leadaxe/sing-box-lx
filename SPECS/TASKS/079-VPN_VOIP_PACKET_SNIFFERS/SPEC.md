# SPEC: 079 — VPN_VOIP_PACKET_SNIFFERS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [SNIFF](../../FEATURES/016-SNIFF/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — sniffers `openvpn`, `ike`, `sip`; the fourth, `tailscale`, is replaced on the 1.15 line by upstream's `tailscale-disco` |
| Status | D (done) — owner's decision 2026-09-05 ("OpenVPN, IKEv2/IPsec, Tailscale, SIP — we do them; nothing else"); code, units, `lx-build`, `check`, a run of all four through the binary; not run on the router; in the field since `v1.14.0-lx.33` with no complaints, closed by the owner 2026-09-24 |
| Branch | `lx` |
| Base | `3f1e8d710` (v1.14.0-lx.31) + uncommitted [078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.md) |
| Related | [078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.md) (model and order), [009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) (decoy `ip=sip` gets its own name) |

> 🔀 **The 1.15 line:** since the sync of 2026-12-19 the Tailscale disco sniffer is upstream's
> (`common/sniff/tailscale.go`), and its name in `sniffer` and `protocol` is `tailscale-disco`. The
> former name `tailscale` is a load error in `sniffer` (`unknown sniffer: tailscale`) and matches nothing in
> `protocol` ([155 §5a](../155-UPSTREAM_MIGRATION_1_15/SPEC.md)).

**Touches:** `constant/protocol.go`, `route/route.go` (default packet and
stream lists), `route/rule/rule_action.go` (names) — under the same markers
`lx:begin sniff-lx`; new `common/sniff/{openvpn,ike,sip}_lx.go` + tests;
rows in `docs/configuration/route/sniff{,.zh}.md`; shared page
`docs-lx/lx-sniff.md` / `.ru.md`. Promises of other features are not affected.

## Why

Before this task a router did not recognise the VPN tunnels and calls of LAN devices: the
upstream set of sniffers is made for web and torrents. Port rules do not replace
them: VPN clients work on arbitrary ports, and the bittorrent rule stands above
any port rule. [Task 078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.md) covered
WireGuard; this task adds the other protocols whose first client packet has an
unambiguous shape.

Selected by the criterion "the shape is determined by the protocol, not by a heuristic":

| Name | Network | First client packet | Why it is unambiguous |
|-----|------|----------------------|-------------------|
| `openvpn` | UDP, TCP | `P_CONTROL_HARD_RESET_CLIENT_V2/V3` | opcode in the top 5 bits (`0x38`/`0x50`), session id 8 bytes; without tls-auth exactly 14 bytes with an empty ack array and packet-id 0; with tls-crypt — replay packet-id `1` and net-time; with tls-auth — an HMAC of known lengths, followed by packet-id `1` and net-time; net-time is the client's clock, only "past 2010" is required of it, the clock of our device is not consulted; TCP — the same behind a 2-byte length |
| `ike` | UDP | ISAKMP `IKE_SA_INIT` (v2) / `Identity Protection`, `Aggressive` (v1) | SPIr = 0, version `0x20`/`0x10`, exchange type 34 / 2 / 4, Initiator flag, message id 0, length field == packet size; on 4500 a 4-byte non-ESP marker comes first |
| `tailscale-disco` (upstream) | UDP | disco ping | magic `TS💬` (6 bytes), 32-byte key, 24-byte nonce → ≥ 62 bytes, also inside a peer relay; sets `client: tailscale`; the Tailscale tunnel itself is WireGuard, caught by [SPEC 078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.md) |
| `sip` | UDP, TCP | request line | `METHOD sip:… SIP/2.0\r\n`, the method from RFC 3261/3262/3265/3428/3515/3903; host from the Request-URI → `Domain` |

Rejected (owner's decision): RTP/RTCP (weak shape), L2TP/PPTP (obsolete),
obfuscated transports (recognising them is the job of a DPI, not ours), KCP, VNC
(the server speaks first).

## Requirements

- R1. Each sniffer is a separate `*_lx.go` file; upstream sniffer files are not
  edited (P2 of the feature).
- R2. Order in the default lists: packet — after upstream's
  `WireGuard, TailscaleDisco` and our `WireGuardLx`, before `UTP`: `OpenVPN, IKE, SIP`;
  stream — after `RDP`: `SIP, OpenVPN`. No
  new sniffer may intercept a vector from the upstream tests (`quic`, `stun`,
  `dns`, `utp`, `dtls`, `ntp`, `http`, `tls`, `ssh`, `rdp`) and vice versa —
  checked by cross-tests. The lists are defaults and have no option: `sniff`
  without `sniffer: [...]` in any config yields these names and `Domain` from
  `sip` ([FEATURE 016](../../FEATURES/016-SNIFF/FEATURE.md#difference-from-upstream-by-default)).
- R3. `sip` sets `Domain` = host from the Request-URI (without `user@`, port and
  parameters) — so the decoy `ip=sip` ([009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md)) and an ordinary SIP call are routed
  by domain rules in the same way.
- R4. The OpenVPN TCP variant is a stream sniffer: 2 bytes of length, then the same check;
  too few bytes → `ErrNeedMoreData`.
- R5. The names `openvpn`, `ike`, `sip` and upstream's `tailscale-disco` are available in `sniffer: [...]` and in the `protocol:` of rules.
- R6. Shared documentation: the page `docs-lx/lx-sniff.md` + `.ru.md` — a table of all
  fork sniffers ([078](../078-WIREGUARD_PACKET_SNIFFER/SPEC.md) + 079), what each provides (`protocol`/`domain`/`client`),
  the default order, the "first packet of the flow" limitation, an example of router rules.

## Acceptance criteria

- [x] Units: positive vectors of all shapes from the table (OpenVPN plain/tls-auth/
  tls-crypt/TCP; IKEv2 on 500 and 4500, IKEv1 main/aggressive; disco; SIP INVITE/
  REGISTER with a domain), negative: foreign vectors + size/field shifts.
- [x] Cross-test: the default lists on all vectors give the expected name.
- [x] `go test ./common/sniff/ ./route/...` + `-race`; `go vet`; `lx-build`;
  `sing-box check` with the four names in `sniffer` and `protocol`.
- [x] A run through the `direct` inbound of the `lx-build` binary: synthetic but
  shape-valid packets of all four protocols → `sniffed packet protocol:
  openvpn|ike|tailscale|sip, domain: apteka.ru`, each hit its own rule. Not run
  against a live OpenVPN/IKE server (no stand).
- [x] Rows in the upstream docs sniff.md/.zh.md; page `docs-lx/lx-sniff{,.ru}.md`;
  link from `docs-lx/lx-config.md`.
