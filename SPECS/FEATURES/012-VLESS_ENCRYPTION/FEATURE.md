# FEATURE 012 — VLESS_ENCRYPTION — post-quantum layer inside VLESS

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Product feature |
| Build tag | — |
| State | ✅ Implemented, checked on a device (shipped in `v1.14.0-lx.18`) |

## Purpose

An encryption layer inside VLESS that resists the "store now,
decrypt later" attack: a quantum computer of the future does not open traffic recorded
today. With it a VLESS node connects to an Xray server whose configuration sets `decryption`;
upstream sing-box has no such layer.

> ⚠️ This is not the post-quantum key exchange of REALITY. The layer lives inside VLESS, the
> mechanisms of REALITY are configured separately: [FEATURE 017 — REALITY](../017-REALITY/FEATURE.md).

## Controlled parameters

One field in the block of an outbound of type `vless`.

| Key | Type | Default | Meaning |
|-----|------|---------|---------|
| `encryption` | specification string | empty = layer off | Parameters of the post-quantum layer; the value `none` also means "off" |

### String format

```
mlkem768x25519plus.<kind>.<0rtt|1rtt>[.<padding>…].<key>[.<key>…]
```

| Segment | Values | Meaning |
|---------|--------|---------|
| Scheme | `mlkem768x25519plus` | The only one supported; must match the server's |
| Kind | `native` · `xorpub` · `random` | How the layer looks on the wire: like ordinary TLS 1.3, with masked public keys, or fully random |
| Mode | `0rtt` · `1rtt` | Reuse a stored ticket or perform the full negotiation every time |
| Padding | blocks `probability-from-to`: length, pause, length… | The size of the first packet and the pauses between its pieces; none = `100-111-1111.75-0-111.50-0-3333` |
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

The `0rtt` mode skips the full negotiation while the server's ticket is
valid; `1rtt` performs it in full on every connection. Padding goes out
with the full negotiation in both modes.

## Rules and guarantees

- **An unparsable string is rejected at config check** — naming
  the segment where the error is. The layer is never disabled silently:
  otherwise the user believes the traffic is protected when it is not.
- **The scheme must match the server's** — otherwise the connection will not be established.
- **Padding applies to the full negotiation.** With `0rtt` this is the first
  connection and the first one after the ticket has expired; a connection
  by a ticket carries no padding.
- **The empty value and `none` are equivalent** — the layer is off, behavior is
  normal.

## Boundaries

- **Post-quantum mechanisms of REALITY itself are out of scope**, that is [017-REALITY](../017-REALITY/FEATURE.md).
- **Client side only.**
- **The feature adds no external dependencies** — cryptography
  from the standard library is used.
- **Only the `native.0rtt` form has been verified against a live server.** `1rtt`, padding
  and the kinds `xorpub`/`random` are parsed and built,
  but have not yet been run against a real server.

## Tasks of the feature

| Task | Role | Status |
|------|------|--------|
| [032 — VLESS_ENCRYPTION_MLKEM768](../../TASKS/032-VLESS_ENCRYPTION_MLKEM768/SPEC.md) | The whole feature: field, string parsing, negotiation | D |
| [105 — VISION_OVER_VLESS_ENCRYPTION](../../TASKS/105-VISION_OVER_VLESS_ENCRYPTION/SPEC.md) | `flow: xtls-rprx-vision` over the layer: registering `CommonConn` in the Vision TLS-conn register | D |

Cancellation of the handshake from outside, by a conn deadline, comes from
[SPEC 050](../../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md), tracked in
[HOTFIXES](../004-HOTFIXES/FEATURE.md); the wire does not change.

## Documentation

- [xray-protocols-explained §5](../../../docs-lx/xray-protocols-explained.md) — how the layer works: the threat, ML-KEM and the hybrid,
  the handshake, 0-RTT, the view on the wire, an example, misconceptions.
- [protocols-transports §5.5](../../../docs-lx/protocols-transports.md#55-the-encryption-field-on-vless) — the field reference and error texts.
- [lx-config §6](../../../docs-lx/lx-config.md#6-vless-encryption--post-quantum-layer) — how to turn it on.

## Maintenance notes

- **The only symptom of any error is "does not connect".** The layer either
  matches the server byte for byte or it does not; the crypto negotiation gives
  no intermediate diagnostics.
- **Verification is possible only against a reference server.** Synthetic
  tests confirm the string parsing but not the compatibility of the negotiation.
  Such a check took place on a live subscription: ws 0/8 → 6/8, grpc 0/5 → 4/4,
  the other transport groups did not change.
- **Verify together with the outer layers** — with REALITY and with the
  [XHTTP](../002-XHTTP/FEATURE.md) transport, because servers
  use them together.
