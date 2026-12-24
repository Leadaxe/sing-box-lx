# SPEC: 003 — AWG2_CLIENT_ENDPOINT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) |
| Status | C (complete) — functional, verified against a live AWG2 server |
| Build tag | `with_awg` (obfuscation); the stack needs no tag of its own (on the 1.15 line it is `tun.Go` from sing-tun; on the 1.14 line `with_gvisor`) |

> **The 1.15 line since 2026-12-24** (WireGuard is `sing-wireguard`, Tailscale is `sing-tailscale`: [SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)). AmneziaWG is a layer around the module: [`awg_layer.go`](../../../transport/wireguard/awg_layer.go), the templates `i1`–`i5` in `awg_template.go`. The behaviour on the wire is that of the `wireguard-go` fork, which stays in the tree as the peer of the tests only (`awg_reference_test.go`). `H1`–`H4`, `i1`–`i5` and the sizes are parsed when the config is loaded, so `sing-box check` finds an error that used to show at start.

A client AmneziaWG 2.0 endpoint: a regular sing-box WireGuard endpoint plus DPI obfuscation (junk packets, magic headers, size padding, CPS packets `I1–I5`). Without the `with_awg` tag it is plain upstream WireGuard; AWG fields in the config produce an explicit "not built" error.

---

## What it is

AmneziaWG bypasses DPI by masking WireGuard traffic:
- **Junk** (`Jc`/`Jmin`/`Jmax`) — `Jc` random packets of size `rand(Jmin..Jmax)` before the handshake initiation.
- **Magic headers** (`H1–H4`) — replace the 4-byte message type (init/response/cookie/transport); in AWG 2.0 they are ranges `"N-M"`, from which the value is generated on the fly.
- **Size padding** (`S1/S2` — on the handshake, `S3` — on the cookie reply, `S4` — on every transport packet).
- **CPS packets** (`I1–I5`) — snapshots of a real protocol (e.g. QUIC Initial, STUN) that are sent interleaved with the handshake, imitating foreign traffic. `I1` is the central one (see [SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) — the declarative masquerade profiles `ip=quic/sip/dns` that generate `I1`).

Upstream sing-box does not accept AWG ([#4045](https://github.com/SagerNet/sing-box/issues/4045), closed not-planned) — it is implemented in the fork.

## Architecture (two layers)

The obfuscation lives in the vendored wireguard-go (a submodule), and sing-box only passes the parameters through. The `transport/wireguard` ↔ device contract stays sagernet's, the obfuscation is only added to it.

### Layer 1 — vendored wireguard-go (`submodules/wireguard-go`)

The fork `Leadaxe/wireguard-go-awg2-lx` = a 3-way graft of the AmneziaWG 2.0 obfuscation on top of `sagernet/wireguard-go`. It is attached as a git submodule + `// lx` `replace github.com/sagernet/wireguard-go => ./submodules/wireguard-go` in `go.mod`; pinned to a specific graft commit.

**What the graft adds** in `device/`:
- **New files**: `obf*.go` (the CPS chains `I1–I5`, junk bytes, timestamp/datasize codecs).
- **Upstream files with our blocks**: `noise-types.go` (`UintRange` — the range `"N"`/`"N-M"` of `H1–H4` and of the AWG 3.x knobs, [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md)), `device.go` (AWG state: `junk`, `headers`, `paddings`, `ipackets [5]*obfChain`), `send.go` (junk + CPS + padding in the handshake/transport paths), `receive.go` (magic-header detection on input), `cookie.go`/`noise-protocol.go`/`uapi.go` (message types through the generator, parsing of AWG keys in IpcSet).

**Invariant — `MessageEncapsulatingTransportSize = 8`, as in upstream** ([device/noise-protocol.go](../../../submodules/wireguard-go/device/noise-protocol.go)). This is the free headroom in front of every datagram, which `conn.Bind.Send()` receives as the `offset` parameter. All buffers that go into `Bind.Send()` start with the headroom: data and keepalive (layout `[headroom][padding s4][header][content]`), handshake, response, cookie, junk and `I1–I5`. `Bind` cuts the headroom off; it does not reach the wire. Tailscale needs the headroom: magicsock on the direct UDP path writes a Geneve header there and rejects `offset ≠ 8`; the Tailscale device is built from this same fork through a global `replace`. Before [SPEC 112](../112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md) the graft kept the constant at 0, and Tailscale did not pass traffic on the direct path (issue #33).

**What the graft does not touch:** `conn/`, `tun/` — pure sagernet (taken from upstream verbatim). The obfuscation is closed inside `device/`.

### Layer 2 — sing-box (parameter pass-through, all `// lx`)

- **`option/wireguard_awg.go`** — `AmneziaWGOptions`: `Jc/Jmin/Jmax`, `S1–S4`, `H1–H4` (type `MagicHeader` — the string `"N"` or a range `"N-M"`, JSON-compatible with the former uint32), `I1–I5` (string, case preserved). Promoted-embedded in `WireGuardEndpointOptions`.
- **`transport/wireguard/device_awg.go`** (`//go:build with_awg`) — `awgIpcLines()` renders the IpcSet keys `jc=/jmin=/jmax=/s1..s4=/h1..h4=/i1..i5=`, appended to the device's WireGuard config. `device_stub_awg.go` (`//go:build !with_awg`) gives an explicit error when AWG fields are set.
- **`transport/wireguard/endpoint_awg_mtu_lx.go`** — the MTU policy for AWG (see below).
- **`validateSizes`** — rejects before start `jmin > jmax` and sizes that crash the process; sizes the handshake cannot complete with give a warning. The numbers are in [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) §3.1.

The endpoint registration stays `C.TypeWireGuard` (AWG = WG + extra fields, we do not introduce a separate type).

## MTU policy (a consequence of S4)

`S4` puts junk in front of every transport message (`S3` only in front of a cookie reply, so it is not in the budget) → an obfuscated data packet outgrows the path MTU of the physical interface (1500, DF) → the kernel floods `sendmsg: message too long` (EMSGSIZE), the handshake passes, but traffic does not.

Budget: `mtu ≤ pathMTU − 28 (UDP/IP) − 32 (WireGuard) − S4`.

The logic is in [transport/wireguard/endpoint_awg_mtu_lx.go](../../../transport/wireguard/endpoint_awg_mtu_lx.go) (gated on `s4 > 0`, plain WG untouched):
- **auto-default**: when `mtu` is not set on an AWG endpoint — the recommended 1280 instead of the upstream default 1408.
- **warn**: when an explicit `mtu` is above the budget — a warning (`pathMTU = 1492`, conservative for PPPoE). For `s4=60` → `mtu ≤ 1372`.

Keep `Jmax` below the system MTU, otherwise a junk packet is fragmented and lost on narrow paths. Details are in [lx-config.md](../../../docs-lx/lx-config.md), the MTU section.

## Re-graft procedure (when upstream wireguard-go is bumped)

When upstream `sagernet/wireguard-go` moves its version, the graft is carried over to the new base. Not a merge, but a controlled 3-way apply of the graft diff:

1. **Base**: submodule → the new sagernet commit.
2. **Apply the graft**: `git diff <old-base> <old-graft> | git apply --3way`. In practice usually only `send.go` conflicts (a dense upstream path).
3. **Resolve the conflicts by hand**, in order of risk: `cookie`→`device`→`noise-protocol`→`uapi`→`receive`→`send.go` (highest — the junk/padding hooks in the hot path).
4. **Check the load-bearing invariants**: `MessageEncapsulatingTransportSize = 8` and the headroom in all buffers that go into `Bind.Send()` (test `device/lx_send_headroom_test.go`); the graft's `RoutineEncryption` (header at the start of the buffer, no final encapsulating re-slice); the AWG state fields in `device.go`.
5. **Checks**: build `device/conn/tun` on linux/android/windows/darwin (on darwin upstream adds a platform batch send), then the full `sing-box` with LX_TAGS, `go test ./transport/wireguard/ ./protocol/wireguard/ ./protocol/tailscale/`, a Tailscale node with a direct path to a peer (TCP to the peer opens), device-verify a live AWG tunnel (junk/handshake/traffic).

The history of specific re-grafts (which bases, what upstream changed) is in [HISTORY.md](HISTORY.md).

## Readiness criteria

- `sing-box check -c` accepts a wireguard endpoint with `jc/h1/i1…` under `with_awg`.
- A real connection to AmneziaWG 2.0 (device-verify): `sending handshake initiation` → `received handshake response` → keepalive → traffic through the server, with a non-empty `Jc` and at least one `I1`.
- A build without `with_awg`: plain WG as upstream; AWG fields → an explicit error.
- `gofmt -l` is clean on the graft files; `go vet`, the tests of `transport/wireguard` + `protocol/wireguard` are green.

## Isolation and merge zone

- **sing-box-lx**: `go.mod` (replace + pin), `option/wireguard_awg.go` + `// lx` fields in the main struct, `transport/wireguard/device_awg*.go`, the MTU policy in `transport/wireguard/endpoint_awg_mtu_lx.go` (one call in `endpoint.go`), the pass-through in `protocol/wireguard/endpoint.go` — all `// lx`.
- **submodule wireguard-go**: rebased separately (see the re-graft procedure), not part of the main repo's merge zone except the pin in `go.mod`.

## Related features

- [SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) — declarative masquerade profiles (`ip=quic/sip/dns`) that generate the decoy before the handshake.
- [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) — idle suspend of WG/AWG devices (Down/Up); relies on the stable device API of the same vendored base.
- [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) — a class of runtime crashes of the graft (transport-padding overrun + rx duplicate + config-value guards); device-verified fixes in `submodules/wireguard-go`.

## Out of scope

- AWG inbound/server — the fork is client-focused.
- Parsing `awg-quick`/`.conf` — the launcher/UI's concern.
- AmneziaWG 1.x as a separate mode (2.0 is backward compatible on the base fields).

## Links

- [AmneziaWG 2.0 — Amnezia Docs](https://docs.amnezia.org/documentation/instructions/new-amneziawg-selfhosted/)
- [amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go) · [hoaxisr/amnezia-box (integration reference)](https://github.com/hoaxisr/amnezia-box)
