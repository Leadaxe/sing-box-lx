# SPEC: 003 — AWG2_CLIENT_ENDPOINT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) |
| Status | C (complete) — functional, verified against a live AWG2 server |
| Build tag | `with_awg` (obfuscation); the stack needs no tag of its own (on the 1.15 line it is `tun.Go` from sing-tun; on the 1.14 line `with_gvisor`) |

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

AmneziaWG is a layer around the WireGuard module. The module, `sing-wireguard`, knows nothing about the obfuscation: it hands every datagram to its `Endpoint` and takes arrived ones from the UDP transport, and our layer stands in both places. The module was moved to on 2026-12-24 ([SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)); the 1.14 line keeps the obfuscation inside a `wireguard-go` fork, see [HISTORY.md](HISTORY.md).

### Layer 1 — the fork of the module (`submodules/sing-wireguard`)

The fork `Leadaxe/sing-wireguard-lx`, branch `lx-1.15`, attached as a git submodule with `replace github.com/sagernet/sing-wireguard => ./submodules/sing-wireguard` in `go.mod`. It has only what cannot be done from outside; every zero value keeps upstream's behaviour ([lx.go](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/lx.go)). For AmneziaWG:

- `Options.HandshakeType` and `Datagram.WireType` — the type word a handshake message goes out with and the one it arrived with. The MACs of a handshake cover the word that is on the wire, so the module has to know it;
- `Options.Timings`, `Options.DisableCookies`, `PeerOptions.PersistentKeepaliveMax` — the timings and switches of AWG 3.x ([SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md));
- `Options.PrepareKeepalive` — a keepalive can be padded like a data packet;
- `ResponseSender` — the endpoint can tell a handshake response from data: with `H1–H4` the type word does not say it;
- `Device.HasIndex` — whether a receiver index belongs to a live session ([SPEC 081](../081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md)).

### Layer 2 — sing-box (`option`, `transport/wireguard`, `protocol/wireguard`)

- **`option/wireguard_awg.go`** — `AmneziaWGOptions`: `Jc/Jmin/Jmax`, `S1–S4`, `H1–H4` (type `MagicHeader` — the string `"N"` or a range `"N-M"`, JSON-compatible with the former uint32), `I1–I5` (string, case preserved). Promoted-embedded in `WireGuardEndpointOptions`.
- **[`transport/wireguard/awg_layer.go`](../../../transport/wireguard/awg_layer.go)** (`//go:build with_awg`) — `awgLayer`, the parameters of one endpoint. `newAWGLayer` parses and checks them; `encode` puts the `S1–S4` padding in front of a message, writes the type word from `H1–H4`, masks the header and adds the trailer of AWG 3.x; `decode` takes all that off and gives the module a plain WireGuard message; `burst` builds what goes out ahead of an initiation.
- **`transport/wireguard/awg_template.go`** — the templates `I1–I5`: `<b 0xHEX>`, `<r N>`, `<rc N>`, `<rd N>`, `<t>`, and `<d>`, `<ds>`, `<dz N>`, which stand for a wrapped payload and add nothing here or, as `<dz N>`, N zero bytes. A length is 0–65535.
- **[`transport/wireguard/link_lx.go`](../../../transport/wireguard/link_lx.go)** — `Link`, the module's UDP link with the layer in between. `linkPeer` sends: the burst, each datagram in a send of its own, then the encoded initiation; `linkDevice.Receive` decodes what arrives. Our code that is not AmneziaWG sits here too (peer status, self-heal, WARP's refusal, the detour socket).
- **`transport/wireguard/device_awg.go`** — `validateSizes` and the warnings: `jmin > jmax` and sizes that crash the process are rejected, sizes the handshake cannot complete with give a warning. The numbers are in [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) §3.1. `device_stub_awg.go` (`//go:build !with_awg`) gives an explicit error when AWG fields are set.
- **`transport/wireguard/endpoint_awg_mtu_lx.go`** — the MTU policy for AWG (see below).
- **`protocol/wireguard/endpoint.go`** — `NewEndpoint` calls `NewAmneziaWG`, so an error in `H1–H4`, `I1–I5` or a size is found when the config is loaded, by `sing-box check` too. A peer's datagram buffers get the room for `S4` in front (`awgLayer.apply`), and no packet is moved after it is sealed.

Without AWG fields `newAWGLayer` returns nil: the endpoint is plain WireGuard, and the datagrams pass the link untouched.

The endpoint registration stays `C.TypeWireGuard` (AWG = WG + extra fields, we do not introduce a separate type).

**The reference.** The wire format and the order in which arrived datagrams are told apart are those of amneziawg-go v3, ported from our `wireguard-go` fork. The fork, `submodules/wireguard-go`, stays in the tree as the peer of the tests only: `awg_reference_test.go` holds the layer against it over real UDP on the loopback — 11 profiles, either side starting the handshake, cookies under load. No package of the build imports it.

## MTU policy (a consequence of S4)

`S4` puts junk in front of every transport message (`S3` only in front of a cookie reply, so it is not in the budget) → an obfuscated data packet outgrows the path MTU of the physical interface (1500, DF) → the kernel floods `sendmsg: message too long` (EMSGSIZE), the handshake passes, but traffic does not.

Budget: `mtu ≤ pathMTU − 28 (UDP/IP) − 32 (WireGuard) − S4`.

The logic is in [transport/wireguard/endpoint_awg_mtu_lx.go](../../../transport/wireguard/endpoint_awg_mtu_lx.go) (gated on `s4 > 0`, plain WG untouched):
- **auto-default**: when `mtu` is not set on an AWG endpoint — the recommended 1280 instead of the upstream default 1408.
- **warn**: when an explicit `mtu` is above the budget — a warning (`pathMTU = 1492`, conservative for PPPoE). For `s4=60` → `mtu ≤ 1372`.

Keep `Jmax` below the system MTU, otherwise a junk packet is fragmented and lost on narrow paths. Details are in [lx-config.md](../../../docs-lx/lx-config.md), the MTU section.

## Syncing the module (when upstream bumps sing-wireguard)

The obfuscation is in our own files and is not carried over at a sync. What moves:

1. **The fork**: merge the commit `go.mod` requires into `lx-1.15` of `submodules/sing-wireguard`. Our seams are in `lx.go` and in the places marked `lx:` in `handshake.go`, `timers.go`, `wireguard.go`, `udp/link.go`, `udp/endpoint.go`, `udp/transport.go`.
2. **What the layer relies on**: `Endpoint` (`Send`, `SendInitiation`, `Authenticated`), `Source` (`Identity`, `Reply`), `udp.Device`, and that the room of `FrontHeadroom` and `RearHeadroom` is in the buffers handed to `Send`.
3. **Checks**: `go test ./...` in the submodule; `go test ./transport/wireguard/ ./protocol/wireguard/` with `with_awg` — `TestAWGAgainstReference`, `TestAWGHandshakeOnTheWire`, `TestAWGCookies`; a live AWG tunnel (junk, handshake, traffic).

`submodules/wireguard-go` is not updated: it stays at the last commit of its `lx-1.15` branch. The re-graft procedure for it applies to the 1.14 line; the bases it went through are in [HISTORY.md](HISTORY.md).

## Readiness criteria

- `sing-box check -c` accepts a wireguard endpoint with `jc/h1/i1…` under `with_awg`.
- A real connection to AmneziaWG 2.0 (device-verify): handshake → keepalive → traffic through the server, with a non-empty `Jc` and at least one `I1`. Done on the 1.14 line and its `wireguard-go` fork; the layer on `sing-wireguard` is checked against that fork (`awg_reference_test.go`) and in two cores over the loopback, a live AWG server is still ahead ([SPEC 155, progress](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)).
- A build without `with_awg`: plain WG as upstream; AWG fields → an explicit error.
- `gofmt -l` is clean on our files; `go vet`, the tests of `transport/wireguard` + `protocol/wireguard` are green.

## Isolation and merge zone

- **sing-box-lx**: `transport/wireguard` is all ours, upstream has no such package on 1.15. In upstream's files: `go.mod` (replace), the fields in `option/wireguard.go`, the blocks `lx: awg` in `protocol/wireguard/endpoint.go`.
- **submodule sing-wireguard**: synced separately (see above), before the core.

## Related features

- [SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) — declarative masquerade profiles (`ip=quic/sip/dns`) that generate the decoy before the handshake.
- [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) — idle suspend of WG/AWG endpoints.
- [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) — a class of runtime crashes of the first implementation (the write of `s4` past the buffer, the double rx count, values of the config) and how the layer rules them out.

## Out of scope

- AWG inbound/server — the fork is client-focused.
- Parsing `awg-quick`/`.conf` — the launcher/UI's concern.
- AmneziaWG 1.x as a separate mode (2.0 is backward compatible on the base fields).

## Links

- [AmneziaWG 2.0 — Amnezia Docs](https://docs.amnezia.org/documentation/instructions/new-amneziawg-selfhosted/)
- [amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go) · [hoaxisr/amnezia-box (integration reference)](https://github.com/hoaxisr/amnezia-box)
