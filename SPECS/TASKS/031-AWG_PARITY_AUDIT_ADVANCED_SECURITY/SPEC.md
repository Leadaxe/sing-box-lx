# SPEC: 031 — AWG_PARITY_AUDIT_ADVANCED_SECURITY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | Q (question/research) — an AWG parity audit and the `AdvancedSecurity` parameter |
| Status | C (complete) — nothing to implement, see §5 |
| Checked tree | `submodules/wireguard-go` (HEAD `d892107`, sagernet base + the LX AWG graft); on the 1.15 line the parameters are applied by [`transport/wireguard/awg_layer.go`](../../../transport/wireguard/awg_layer.go) |
| Related | [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.md) · [SPEC 005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md) · [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) · [SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) · [SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) · [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) · [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) |

The fork's client implements all 16 AWG2 obfuscation parameters (§2). The only missing
parameter, `AdvancedSecurity`, is server-side, the client does not need it (§5).

The check was done in July 2026 against AWG2. In August 2026 Amnezia released AmneziaWG 3.0 and 3.1
with new keys (§3); they are implemented in
[SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md).

The former folder name is `031-AWG2_TIMED_JUNK_J_ITIME`: the original "timed junk
J1–J3/Itime" feature was withdrawn, AmneziaWG has no such parameters (§3,
[HISTORY.md](HISTORY.md)).

## Contents

- [1. The question](#1-the-question)
- [2. The answer: obfuscation parity is complete — 16 of 16](#2-the-answer-obfuscation-parity-is-complete--16-of-16)
- [3. What AWG does not have (withdrawn hypotheses)](#3-what-awg-does-not-have-withdrawn-hypotheses)
- [4. The practical answer about compatibility](#4-the-practical-answer-about-compatibility)
- [5. `AdvancedSecurity` — a server-side field, out of the client's scope](#5-advancedsecurity--a-server-side-field-out-of-the-clients-scope)
- [6. Acceptance criteria](#6-acceptance-criteria)
- [7. Open questions](#7-open-questions)
- [8. Sources](#8-sources)

## 1. The question

Are all AWG parameters implemented in the fork? The answer must be verifiable against the
sources of the official implementations.

## 2. The answer: obfuscation parity is complete — 16 of 16

AmneziaWG has no normative specification (no RFC, no whitepaper — unlike
WireGuard). The protocol is defined by implementations, so the reference is the intersection
of the official implementations. Checked against three sources:

| Source | Role | Set of obfuscation parameters |
|---|---|---|
| `amneziawg-tools` `src/config.c` | what the user writes in `.conf` (closest to a config spec) | `Jc Jmin Jmax` · `S1–S4` · `H1–H4` · `I1–I5` · `AdvancedSecurity` |
| `amneziawg-linux-kernel-module` `src/uapi/wireguard.h` | the netlink contract | `WGDEVICE_A_{JC,JMIN,JMAX,S1..S4,H1..H4,I1..I5}` · `WGPEER_A_ADVANCED_SECURITY` |
| our core (`option/wireguard_awg.go` → `transport/wireguard/awg_layer.go`; at the time of the check `option/` → `device_awg.go` → `device/uapi.go`) | — | `jc jmin jmax` · `s1–s4` · `h1–h4` · `i1–i5` |

All 16 AWG obfuscation parameters are implemented in our tree, end to end:
config → layer → datagram. The `I1–I5` CPS mini-language matches 1:1 — the same 8 tags
(`b, d, ds, dz, r, rc, rd, t`), `parseTemplateTag` in `awg_template.go`; checked against upstream's `obfBuilders`.

The set also has `AdvancedSecurity`, but that is a server-side field, not applicable to a
client (§5): on the client side parity is complete.

**Introspection** existed only where there is a UAPI, in the `wireguard-go` fork (the 1.14 line). Its get path returns all
16 parameters, including `i1..i5` — they are emitted by the loop `sendf("i%d=%s", …)` in `device/uapi.go`, not by
separate `sendf("i1=…")` calls, so an audit by grepping for literals can easily
miss them. Checked by a live `IpcSet` → `IpcGet` run, not by grep:
`device/lx_ipcget_awg_test.go` (`TestIpcGetReportsAWGParams`) — pins all 16 keys
in the output and the absence of unset slots (`i2`/`i4`). `sing-wireguard` of the 1.15 line has no UAPI and nothing to read
the parameters back from; that each of them acts is held by `awg_reference_test.go`.

## 3. What AWG does not have (withdrawn hypotheses)

**`J1`, `J2`, `J3`, `Itime` — do not exist.** Not in `amneziawg-go`, not in
`amneziawg-tools`, not in the kernel module. The original version of this spec described them
as "a late layer of advanced security" by mistake: the code does not confirm this.

**The "advanced" keys from the `master` branch of `amneziawg-go`** —
`header_protection_key`, `content_padding_addition`, `rekey_after_time`,
`rekey_timeout`, `reject_after_time`, `keepalive_timeout`,
`max_handshake_attempts` — are not part of AWG2. At the time of the check `amneziawg-tools` did
not send them and the kernel module did not know them: it was unreleased development of the Go branch.
In August 2026 Amnezia released them as AmneziaWG 3.0 (amneziawg-go v3.0.0, tools
v3.0.20260730) and 3.1 (`random_trailers` and `disable_cookies` were added; amneziawg-go
v3.1.20260812+, tools v3.1.20260812), with netlink attributes for the kernel module and an
export in the `amnezia-awg2` container (`protocol_version: "3.1"`). An AWG 3.x server requires
them. In the fork they are implemented in [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md).

The `master` of one implementation does not define the protocol: check against `amneziawg-tools`
(the user-facing set) with a cross-check against the kernel module.

Some of these keys (`rekey_after_time`, `keepalive_timeout`,
`max_handshake_attempts`) are local WireGuard timings turned into
settings: they are not negotiated with the peer and do not affect compatibility.

### 3.1 `content_padding_addition` and `header_protection_key` — a review on the merits

These two keys change the packet on the wire, so they are reviewed separately.

**Both are symmetric, both require a server with the same setting.** `content_padding_addition`
changes the payload length before `Seal`, `header_protection_key` XORs (ChaCha20)
`header[0:16]` of the transport packet, covering type + receiver index + counter. A receiver
that does not know them cannot parse the packet. Consequences:

- on WARP the keys are not applicable — the server there is Cloudflare, plain
  WireGuard ([SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md));
- on AWG2 servers neither — only AmneziaWG 3.x has these keys.

**`content_padding_addition` does not close the multiple-of-16 grid on bulk traffic.** This is
true already for the base alignment, without the addition. `calculatePaddingSize` of `wireguard-go` (`device/send.go`) is
clamped by MTU, and `seal` in `sing-wireguard` counts the same way:

```go
paddedSize := ((lastUnit + PaddingMultiple - 1) & ^(PaddingMultiple - 1))
if paddedSize > mtu { paddedSize = mtu }
return paddedSize - lastUnit
```

On a full-MTU packet `lastUnit == mtu`, `paddedSize` is clamped to `mtu`, the addition = 0.
On bulk traffic, where packets hit the MTU, there is nothing to pad with: the parameter
degenerates to zero and would close the grid only on small packets.

**Conclusion:** for AWG2 servers these keys are not needed, for AWG 3.x servers they are mandatory
and implemented in [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md).

## 4. The practical answer about compatibility

Our client connects to any server on official AmneziaWG (the Go implementation or the kernel
module, AWG2 versions): the set of obfuscation parameters is complete.

All of this works under the `with_awg` build tag;
without it a config with any AWG field is rejected when it is loaded
(`newAWGLayer` in `transport/wireguard/device_stub_awg.go`).

## 5. `AdvancedSecurity` — a server-side field, out of the client's scope

`AdvancedSecurity` is the only parameter of the official implementations that we do not have.
It does not need to be implemented: it is a server-side field, not an obfuscation switch.

### 5.1 Device level — not set by the user at all

`wg->advanced_security` is derived automatically: setting any
junk parameter over netlink sets it to `true` (`netlink.c:780+`, 10+ identical places):

```c
if (info->attrs[WGDEVICE_A_JC]) {
	wg->advanced_security = true;
	wg->jc = nla_get_u16(info->attrs[WGDEVICE_A_JC]);
}
```

The code sets it to `false` nowhere; there is no separate device attribute for it.
It has one meaning: "AWG parameters are set on this device". For us this fact is
known from the presence of the parameters in the config, and
[SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) rests on it (our validation is unconditional — stricter
than the `device.c:562` gate, which in the module skips the checks when the flag is off).

### 5.2 Peer level — about incoming connections, the server role

It is computed when parsing an incoming handshake initiation (`noise.c:601`):

```c
bool advanced_security = wg->advanced_security &&
	mh_validate(SKB_TYPE_LE32(skb), &wg->headers[MSGIDX_HANDSHAKE_INIT]);
...
peer->advanced_security = advanced_security;          // noise.c:633
```

`mh_validate` checks the magic header of the incoming packet. The field records the fact
"this peer sent an obfuscated handshake": this is how a server tells AWG clients from
plain WG clients on one interface; the value goes to
`wg_genl_mcast_peer_unknown(...)` (the unknown-peer notification).

In `.conf` (`[Peer] AdvancedSecurity = true`) the field is needed by the server, to mark a
specific client as AWG in advance. The placement of the sections says the same:
all 16 obfuscation parameters are in `[Interface]`, while `AdvancedSecurity` is
the only one in `[Peer]` (`config.c:587`, the `ctx->is_peer_section` branch).

### 5.3 Why the client does not need it

- On the send path it is absent: the field does not occur in `send.c`/`receive.c`, sending does
  not depend on it.
- In a client config `[Peer]` describes the server; the client does not parse incoming
  initiations in this role and does not send unknown-peer notifications.
- The fork is client-first ([CONSTITUTION](../../CONSTITUTION.md)) — the server side is out of scope.

## 6. Acceptance criteria

The task is research — there is one criterion: the answer is obtained and substantiated with references to
the code of three implementations (§2–§5). Done, no code change is required.

A side result covered by a test in the `wireguard-go` fork: `device/lx_ipcget_awg_test.go`
(`TestIpcGetReportsAWGParams`) — an `IpcSet` → `IpcGet` round trip over all 16 keys.

## 7. Open questions

None. All questions were closed by reading the code, a live stand was not needed:

- ~~Is `AdvancedSecurity` needed in practice?~~ — no: a server-side field, §5.
- ~~Is there an analogue of the flag in the released `amneziawg-go`?~~ — the question was dropped together with
  the previous one; it is not in the UAPI of the `master` branch, and the client does not need it.
- ~~A get-path divergence (`i1..i5` are not returned by our UAPI)~~ — there was no
  divergence: the parameters are returned by the loop `i%d=`, confirmed by a live round-trip test
  (see §2). A false finding from grepping for the literals `sendf("i1=`.
- ~~"Everything the official AWG server can do, can we do?"~~ — yes, on the client side:
  16/16 obfuscation (§2), the 17th `AdvancedSecurity` is server-side and does not affect the send path
  (§5). The fork cannot be an AWG server (tell incoming AWG clients apart,
  send unknown-peer notifications) — that is out of the fork's scope.
- ~~`content_padding_addition` / `header_protection_key` from v3.0.0 — port them?~~ —
  yes, done in [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md) after the release of AWG 3.x.
  Before the release there was nothing to connect to; where the keys do not apply — §3.1.

## 8. Sources

All checked by downloading the sources (not from documentation and not from memory):

- `amnezia-vpn/amneziawg-tools` — `src/config.c` (`key_match` — the `.conf` set),
  `src/set.c`, `src/setconf.c`
- `amnezia-vpn/amneziawg-linux-kernel-module` — `src/uapi/wireguard.h`,
  `src/netlink.c`, `src/device.c:562`, `src/noise.c:601-633`, `src/send.c`, `src/receive.c`
- `amnezia-vpn/amneziawg-go` — `device/uapi.go` (the `master` branch; see the caveat in §3)
- our core — `option/wireguard_awg.go`, `transport/wireguard/{awg_layer,awg_template,device_awg}.go`; at the time of
  the check — `transport/wireguard/device_awg.go` and `submodules/wireguard-go/device/{uapi.go,obf.go,obf_*.go,device.go,send.go}`
