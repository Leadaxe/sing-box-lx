# FEATURE 012 — VLESS_ENCRYPTION — post-quantum layer inside VLESS

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | — |
| State | ✅ **Implemented; device-verified** (shipped in `v1.14.0-lx.18`) |

## Purpose

An encryption layer **inside VLESS** that resists the "store now,
decrypt later" attack: traffic recorded today must not be opened by a
quantum computer in the future.

Before the implementation such configurations did not work in **any client based on
sing-box** — the gap was common to the whole ecosystem (Xray servers and mihomo clients
supported the layer earlier); the client half closed it here.

⚠️ This is **not** the post-quantum key exchange of REALITY. The layer lives above VLESS
and is not related to the mechanisms of REALITY itself — those are described in
[FEATURE 017 — REALITY](../017-REALITY/FEATURE.md).

## Controlled parameters

One field in the block of an outbound of type `vless`.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `encryption` | specification string | empty = layer off | Parameters of the post-quantum layer; the value `none` also means "off" |

### String format

```
mlkem768x25519plus.<kind>.<0rtt|1rtt>[.<padding>][.<delay>].<key>[.<key>…]
```

| Segment | Values | Meaning |
|---------|--------|---------|
| Scheme | `mlkem768x25519plus` | The only one supported; must match the server's |
| Kind | `native` · `xorpub` · `random` | How the layer looks on the wire: like ordinary TLS 1.3, with masked public keys, or fully random |
| Mode | `0rtt` · `1rtt` | Reuse a stored ticket or perform the full negotiation every time |
| Padding, delay | blocks `probability-from-to` | Traffic shape of the full negotiation |
| Keys | base64 | Public parameters of the server |

## Inputs

- **Config** — the specification string and ordinary VLESS parameters.
- **Data stream** of the proxy protocol.
- **Public keys of the server** from the specification string.

## Outputs

- **Negotiation and an encrypted stream** to the server.
- **An error at config load** that names the wrong segment of the string.

## Data flow

```
specification string → parsing by segments → layer parameters
                                │
      key agreement (post-quantum + classical)
                                │
   the chosen kind determines how the negotiation looks on the wire
                                │
VLESS stream → encryption by the layer → outer transport (TLS/REALITY/XHTTP…)
```

The `0rtt` mode allows skipping the full negotiation on reconnect;
`1rtt` always performs it in full. Padding and delay shape the full
negotiation.

## Rules and guarantees

- **An unparsable string is rejected at config check** — naming
  the segment where the error is. Silent disabling of the layer must not happen:
  otherwise the user believes the traffic is protected when it is not.
- **The scheme must match the server's** — otherwise the connection will not be established.
- **Padding and delay act on the full negotiation only.** The blocks are
  accepted in both modes; in `0rtt` a reconnect by ticket sends no padding.
- **The empty value and `none` are equivalent** — the layer is off, behavior is
  normal.

## Boundaries

- **Post-quantum mechanisms of REALITY itself are out of scope**, that is [017-REALITY](../017-REALITY/FEATURE.md).
- **Client side only.**
- **The feature adds no external dependencies** — cryptography
  from the standard library is used.
- **Only the `native.0rtt` form has been verified against a live server.** `1rtt` with
  padding/delay and the kinds `xorpub`/`random` are parsed and built,
  but have not yet been run against a real server.

## Tasks of the feature

| Task | Role | Status |
|------|------|--------|
| [032 — VLESS_ENCRYPTION_MLKEM768](../../TASKS/032-VLESS_ENCRYPTION_MLKEM768/SPEC.md) | The whole feature: field, string parsing, negotiation | C |
| [050 — URLTEST_ZOMBIE_RUN_SURVIVES_RESTART](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) | Cancellability of the handshake from outside: a conn deadline around `Handshake` (tracked in [HOTFIXES](../004-HOTFIXES/FEATURE.md); the wire does not change) | D |
| [105 — VISION_OVER_VLESS_ENCRYPTION](../../TASKS/105-VISION_OVER_VLESS_ENCRYPTION/SPEC.md) | `flow: xtls-rprx-vision` over the layer: registering `CommonConn` in the Vision TLS-conn register | D |

## Documentation

A primer on the mechanics and the implementation in the fork — `docs-lx/xray-protocols-explained.md` / `.ru.md`: §5 VLESS encryption (the threat, ML-KEM and the hybrid, the handshake, 0-RTT, the view on the wire, an example, common misconceptions).

## Maintenance notes

- **The only symptom of any error is "does not connect".** The layer either
  matches the server byte for byte or it does not; the crypto negotiation gives
  no intermediate diagnostics.
- **Verification is possible only against a reference server.** Synthetic
  tests confirm the string parsing but not the compatibility of the negotiation.
  Such a check took place on a live subscription: ws 0/8 → 6/8, grpc 0/5 → 4/4,
  the other transport groups did not move — the effect is purely from the layer.
- **Verify together with the outer layers** — with REALITY and with the
  [XHTTP](../002-XHTTP/FEATURE.md) transport, because real configurations
  use them together.
