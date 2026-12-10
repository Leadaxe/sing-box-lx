# SPEC 031 — AWG parity audit and the AdvancedSecurity parameter

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | Q (question/research) |
| Status | **C** (complete) — nothing to implement, see §5 |
| Submodule | `submodules/wireguard-go` (HEAD `d892107`, sagernet base + the LX AWG graft) |
| Related | [[SPECS/TASKS/003-AWG2_CLIENT_ENDPOINT]] · [[SPECS/TASKS/005-AWG2_RANGED_MAGIC_HEADERS]] · [[SPECS/TASKS/008-AWG_JUNK_PARAM_VALIDATION]] · [[SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES]] · [[SPECS/TASKS/021-MASQUE_CONNECT_IP_OUTBOUND]] · [[SPECS/TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN]] · [[SPECS/TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR]] |

> **The folder was renamed** from `031-AWG2_TIMED_JUNK_J_ITIME` (the number `031` is the
> former anchor). The original content — the "timed junk J1–J3/Itime" feature — was **withdrawn**: such
> parameters do not exist in AmneziaWG, see §3 and [HISTORY.md](HISTORY.md).

> ⚠️ **§3 (the paragraph about the "advanced keys of the master branch") and §3.1 have been stale since 2026-08.**
> At the time of the audit (2026-07) these keys were unreleased development; later
> Amnezia released them as **AmneziaWG 3.0** (amneziawg-go v3.0.0, tools v3.0.20260730)
> and **3.1** (`random_trailers`, `disable_cookies`; amneziawg-go v3.1.20260812+,
> tools v3.1.20260812), with netlink attributes for the kernel module and an export in the
> `amnezia-awg2` container (`protocol_version: "3.1"`). A real AWG 3.x server
> **requires** them (`header_protection_key` is a server-side key). Implemented in
> [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md); the conclusion about AWG2 parity
> (§2, §4–§5) and about `AdvancedSecurity` stands.

## 1. The question

"Have we implemented all the AWG features or not?" — the answer had to be verifiable against
the primary source, not from memory.

## 2. The answer: obfuscation parity is complete — 16 of 16

AmneziaWG has **no normative specification** (no RFC, no whitepaper — unlike
WireGuard). The protocol is defined by implementations, so "the truth" = the intersection
of the official implementations. Checked against three independent sources:

| Source | Role | Set of obfuscation parameters |
|---|---|---|
| `amneziawg-tools` `src/config.c` | what the user writes in `.conf` (closest to a config spec) | `Jc Jmin Jmax` · `S1–S4` · `H1–H4` · `I1–I5` · `AdvancedSecurity` |
| `amneziawg-linux-kernel-module` `src/uapi/wireguard.h` | the netlink contract | `WGDEVICE_A_{JC,JMIN,JMAX,S1..S4,H1..H4,I1..I5}` · `WGPEER_A_ADVANCED_SECURITY` |
| **our fork** (3 layers: `option/` → `device_awg.go` → `device/uapi.go`) | — | `jc jmin jmax` · `s1–s4` · `h1–h4` · `i1–i5` |

**Conclusion: all 16 AWG obfuscation parameters are implemented in our tree**, end to end:
config → UAPI → device. The `I1–I5` CPS mini-language matches 1:1 — the same 8 tags
(`b, d, ds, dz, r, rc, rd, t`), checked against upstream's `obfBuilders`.

Formally the set also has `AdvancedSecurity`, but that is a **server-side** field,
not applicable to a client (§5) — on the client side parity is **complete**.

**Introspection is complete too.** The get path of `device/uapi.go` returns all 16 parameters,
including `i1..i5` — they are emitted by the loop `sendf("i%d=%s", …)` (`uapi.go:144-148`), not by
separate `sendf("i1=…")` calls, so an audit by grepping for literals can easily
miss them. Checked by a live `IpcSet` → `IpcGet` run, not by grep:
`device/lx_ipcget_awg_test.go` (`TestIpcGetReportsAWGParams`) — pins all 16 keys
in the output and the absence of unset slots (`i2`/`i4`).

## 3. What AWG does NOT have (withdrawn hypotheses)

Recorded so it is not rediscovered.

**`J1`, `J2`, `J3`, `Itime` — do not exist.** Not in `amneziawg-go`, not in
`amneziawg-tools`, not in the kernel module. The original version of this spec described them
as "a late layer of advanced security" — that was a memory error, not confirmed
by code.

**The "advanced" keys from the `master` branch of `amneziawg-go`** —
`header_protection_key`, `content_padding_addition`, `rekey_after_time`,
`rekey_timeout`, `reject_after_time`, `keepalive_timeout`,
`max_handshake_attempts` — are **not part of AWG**:

- `amneziawg-tools` does not send them (checked in `config.c`/`set.c`/`setconf.c` —
  not a single mention) ⇒ the user cannot set them, they are not in `.conf`;
- the kernel module does not know them (no netlink attributes).

This is unreleased development of the Go branch. A real AWG server will not require them — otherwise it
would be incompatible with the official client and with the kernel module. **The methodical
conclusion: the `master` of one implementation ≠ the protocol.** Check against `amneziawg-tools`
(the user-facing set) with a cross-check against the kernel module.

Some of these keys (`rekey_after_time`, `keepalive_timeout`,
`max_handshake_attempts`) are simply local WireGuard timings turned into
settings: they are not negotiated with the peer and do not affect compatibility.

### 3.1 `content_padding_addition` and `header_protection_key` — a review on the merits

Two keys from the list above keep coming up as "AWG 3.0 features we do not
have", so they are reviewed separately and on the merits — beyond the formal argument
"they are not in `amneziawg-tools` and not in the kernel module".

**Both are symmetric, both require a server with the same setting.** `content_padding_addition`
changes the payload length before `Seal`, `header_protection_key` XORs (ChaCha20)
`header[0:16]` of the transport packet, covering type + receiver index + counter. A receiver
that does not know them cannot parse the packet. Consequences:

- **On WARP they are not applicable in principle** — the server there is Cloudflare, plain
  WireGuard ([[SPECS/TASKS/021-MASQUE_CONNECT_IP_OUTBOUND]]);
- **on the official AWG servers neither** — the released implementations do not know these keys
  (see above). They would work only in the pair "our client + our server on the `master` branch",
  and the server side is out of the fork's scope (§5.3).

**Separately about `content_padding_addition`: it does not close the multiple-of-16 grid on
bulk traffic** — and this is true already for our base alignment, regardless of the
addition. `calculatePaddingSize` (`device/send.go:607`) is clamped by MTU:

```go
paddedSize := ((lastUnit + PaddingMultiple - 1) & ^(PaddingMultiple - 1))
if paddedSize > mtu { paddedSize = mtu }
return paddedSize - lastUnit
```

On a full-MTU packet `lastUnit == mtu`, `paddedSize` is clamped to `mtu`, the addition = 0.
That is, on bulk traffic, where packets hit the MTU anyway, there is nothing to pad with:
the parameter degenerates to zero and would close the grid only on small packets.
**Even if ported, it is not a complete solution** — which removes the last
practical argument "for".

**Conclusion: there is nothing to port and nothing to hook up to.** If our own
server on the `master` branch ever appears, it will be a paired "server+client under
our control" feature under §3.1 of the constitution, not the closing of a parity gap with AWG.

## 4. The practical answer about compatibility

Our client connects to **any server on official AmneziaWG** (the Go implementation or the kernel
module, released versions): the full obfuscation set is in place.

A caveat unrelated to the set: all of this works under the `with_awg` build tag;
without it the submodule's UAPI rejects `jc/i1/…` as unknown keys
(`transport/wireguard/device_awg.go:34`).

## 5. `AdvancedSecurity` — a server-side field, out of the client's scope

The only parameter of the official implementations that we do not have. **There is
nothing to implement:** despite the name, it is not an obfuscation switch but a server-side entity.

### 5.1 Device level — not set by the user at all

`wg->advanced_security` is derived automatically: setting **any**
junk parameter over netlink sets it to `true` (`netlink.c:780+`, 10+ identical places):

```c
if (info->attrs[WGDEVICE_A_JC]) {
	wg->advanced_security = true;
	wg->jc = nla_get_u16(info->attrs[WGDEVICE_A_JC]);
}
```

It is set to `false` **nowhere**; there is no separate device attribute for it.
It has exactly one meaning: "AWG parameters are set on this device". For us this fact is
known anyway from the presence of the parameters in the config, and
[[SPECS/TASKS/008-AWG_JUNK_PARAM_VALIDATION]] rests on it (our validation is unconditional — stricter
than the `device.c:562` gate, which in the module skips the checks when the flag is off).

### 5.2 Peer level — about INCOMING connections, the server role

It is computed when parsing an **incoming** handshake initiation (`noise.c:601`):

```c
bool advanced_security = wg->advanced_security &&
	mh_validate(SKB_TYPE_LE32(skb), &wg->headers[MSGIDX_HANDSHAKE_INIT]);
...
peer->advanced_security = advanced_security;          // noise.c:633
```

`mh_validate` checks the magic header of the **incoming** packet. That is, it records the fact
"this peer sent us an obfuscated handshake" — this is how a server tells AWG clients from
plain WG clients on one interface; the value goes to
`wg_genl_mcast_peer_unknown(...)` (the unknown-peer notification).

In `.conf` (`[Peer] AdvancedSecurity = true`) the field is needed by the **server**, to mark a
specific client as AWG in advance. The placement of the sections is also telling:
all 16 obfuscation parameters are in `[Interface]`, while `AdvancedSecurity` is
the only one in `[Peer]` (`config.c:587`, the `ctx->is_peer_section` branch).

### 5.3 Why the client does not need it

- On the **send path it is absent** — it does not occur in `send.c`/`receive.c` at all.
  Our sending does not depend on it in any variant.
- In a client config `[Peer]` describes the **server**; the client does not parse incoming
  initiations in this role and does not send unknown-peer notifications.
- The fork is client-focused ([[fork-is-client-focused]]) — the server side is out of scope.

**Conclusion:** this is not a parity gap. The client side of AWG is complete in our tree.

## 6. Acceptance criteria

The task is research — there is one criterion: the answer is obtained and substantiated with references to
the code of three implementations (§2–§5). Done, no code change is required.

A side result pinned by a test: `device/lx_ipcget_awg_test.go`
(`TestIpcGetReportsAWGParams`) — an `IpcSet` → `IpcGet` round trip over all 16 keys.

## 7. Open questions

None. Both earlier questions were closed by code, a live stand was not needed:

- ~~Is `AdvancedSecurity` needed in practice?~~ — no: a server-side field, §5.
- ~~Is there an analogue of the flag in the released `amneziawg-go`?~~ — the question was dropped together with
  the previous one; it is not in the UAPI of the `master` branch, and the client does not need it in principle.
- ~~A get-path divergence (`i1..i5` are not returned by our UAPI)~~ — **closed, there was no
  divergence**: the parameters are returned by the loop `i%d=`, confirmed by a live round-trip test
  (see §2). A false finding from grepping for the literals `sendf("i1=`.
- ~~"Everything the official AWG server can do, can we do?"~~ — **yes, on the client side**:
  16/16 obfuscation (§2), the 17th `AdvancedSecurity` is server-side and does not affect the send path
  (§5). What we cannot do is *be* an AWG server (tell incoming AWG clients apart,
  send unknown-peer notifications) — that is out of the fork's scope.
- ~~`content_padding_addition` / `header_protection_key` from v3.0.0 — port them?~~ —
  **no**, §3.1: both are symmetric (dead both on WARP and on released AWG servers), and
  the padding also degenerates to zero on bulk traffic because of the MTU clamp.

## 8. Sources

All checked by downloading the sources (not from documentation and not from memory):

- `amnezia-vpn/amneziawg-tools` — `src/config.c` (`key_match` — the `.conf` set),
  `src/set.c`, `src/setconf.c`
- `amnezia-vpn/amneziawg-linux-kernel-module` — `src/uapi/wireguard.h`,
  `src/netlink.c`, `src/device.c:562`, `src/noise.c:601-633`, `src/send.c`, `src/receive.c`
- `amnezia-vpn/amneziawg-go` — `device/uapi.go` (the `master` branch; see the caveat in §3)
- our fork — `option/wireguard_awg.go`, `transport/wireguard/device_awg.go`,
  `submodules/wireguard-go/device/{uapi.go,obf.go,obf_*.go,device.go,send.go}`
