# PLAN: 003 — AWG2_CLIENT_ENDPOINT

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## 1. Architecture

AmneziaWG is a WireGuard device with an extended config. In sing-box the device is created in `transport/wireguard` on top of `github.com/sagernet/wireguard-go`. Strategy: **replace the module with `amneziawg-go`** (API-compatible with wireguard-go) and **under `with_awg`** pass the AWG fields into the device configuration string; the endpoint stays the `wireguard` type.

## 2. Dependency

- Submodule: `submodules/amneziawg-go` → `amnezia-vpn/amneziawg-go` (pin the commit).
- `patches/` — for local fixes on top of amneziawg-go (applied by the build script; empty if not needed).
- `go.mod` `// lx:` replace `github.com/sagernet/wireguard-go => ./submodules/amneziawg-go`.

> Check: does the public API of amneziawg-go (packages `device`, `conn`, `tun`) match what `transport/wireguard` imports. If it differs — minimal `patches/` or an adapter layer in a new file.

## 3. Changed / new files

| File | Type | Changes |
|------|-----|-----------|
| `.gitmodules`, `submodules/amneziawg-go` | **new** | Submodule, pinned commit |
| `patches/*.patch` | **new** | (optional) patches on top of amneziawg-go |
| `go.mod` / `go.sum` | `// lx:` | `replace` wireguard-go → submodule |
| `option/wireguard_awg.go` | **new** | Sub-struct/fields `Jc,Jmin,Jmax,S1,S2,H1..H4,I1..I5` + parsing/validation |
| `option/…wireguard endpoint options` | `// lx:` | embed the AWG fields in `WireGuardEndpointOptions` (as few lines as possible) |
| `transport/wireguard/device_awg.go` | **new** (`//go:build with_awg`) | Building the AWG device config string |
| `transport/wireguard/device_stub_awg.go` | **new** (`//go:build !with_awg`) | Error "awg not built" if AWG fields are set |
| `protocol/wireguard/endpoint.go` | `// lx:` | Pass the AWG options into device creation (1 branch under the flag) |
| `include/awg.go` / edit of `include/wireguard.go` | new/`// lx:` | Wiring under the tag (if needed) |
| `lx-test/config/awg2_*.json` | **new** | Configs for `sing-box check` |

## 4. Upstream touch zone (for rebase)

`go.mod`/`go.sum`, the wireguard-endpoint options file, `protocol/wireguard/endpoint.go`, `transport/wireguard/*` (minimally). The AWG device logic and options are in **new** files under the tag → the only main conflicts are in `go.mod` and one endpoint branch.

## 5. Order of work

1. Submodule + `go.mod` replace; build plain WG (without `with_awg`) — upstream behavior.
2. Compare the amneziawg-go API with `transport/wireguard`; add `patches/` if needed.
3. AWG options (`wireguard_awg.go` + `// lx:` fields).
4. `device_awg.go` (the `jc=/h1=/i1=…` format) under `with_awg`; a stub without the tag.
5. Pass-through into the endpoint; configs; `check`; a manual connection to an AWG2 server.

## 6. Risks

- **API drift** of amneziawg-go relative to the wireguard-go version upstream depends on (`v0.0.2-beta.1.0.20260224…`). A lag is possible — pin a compatible submodule commit, not "latest".
- **Case of I1–I5** (uppercase) — silently ignored on error; validate.
- Interaction of junk/CPS with `persistent_keepalive` and MTU — check on a real server.
- A domain `server` + FakeIP: a resolve override may be needed (reference: hoaxisr) — add only when the need is confirmed.
