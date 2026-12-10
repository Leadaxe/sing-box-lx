# PLAN: 007 — AWG_OVER_WIREGUARD_DETOUR_GUARD

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

> ⛔️ **HISTORICAL DOCUMENT.** This plan describes the guard that was **removed from
> the core on 2026-07-18** (see [SPEC.md](SPEC.md) §2–§3). Kept as a chronicle.

## Solution architecture

The guard lives in the **lazy detour resolution** (`common/dialer/detour.go`
`DetourDialer.init()`), next to the upstream `empty direct outbound` check. This
gives **variant B** by the same mechanism as empty-direct: the error is cached in
`initErr` (via `sync.Once`), and `DialContext`/`ListenPacket` return it instead of
a connection. The core starts without errors, other nodes work, the AWG node fails
every dial. Not fatal at startup.

### Where the "AWG source" comes from
`DetourDialer` by itself does not know the owner's type. We pass a flag through:
`dialer.Options.IsAmneziaWG` → `NewDetour(..., ownerIsAmneziaWG)`.
`protocol/wireguard.NewEndpoint` sets it from `options.AmneziaWGOptions.IsSet()`.

### How "the target is WireGuard" is determined
The resolved detour target is cast to `adapter.Outbound`; the trigger is
`Type() == C.TypeWireGuard` (covers both plain WG and AWG — the type is the same). Groups
(`adapter.OutboundGroup`) are expanded recursively through `All()` +
`OutboundManager.Outbound(tag)`, with a visited set against cycles.

## Changed files

| File | Zone | What |
|------|------|------|
| `common/dialer/detour.go` | `// lx:` upstream | field `ownerIsAmneziaWG`, guard in `init()`, recursive `detourTargetIsWireGuard`, new `NewDetour` parameter |
| `common/dialer/dialer.go` | `// lx:` upstream | field `Options.IsAmneziaWG`, passing it to `NewDetour` |
| `protocol/wireguard/endpoint.go` | `// lx:` upstream (AWG seam) | `IsAmneziaWG: options.AmneziaWGOptions.IsSet()` in `dialer.Options` |
| `common/dialer/awg_detour_guard_test.go` | **new lx file** | unit test of the matrix + init paths |

## Guard logic (as implemented)

```go
// detour.go init(), after empty-direct:
if d.ownerIsAmneziaWG && detourTargetIsWireGuard(mgr, dialer, map[string]bool{}) {
    d.initErr = E.New("amneziawg endpoint cannot detour through a wireguard-based "+
        "endpoint (detour: ", d.detour, "): AmneziaWG inside a WireGuard tunnel "+
        "hangs the kernel on Android; use a non-wireguard detour (e.g. vless)")
    return
}

func detourTargetIsWireGuard(mgr, ob, visited) bool {
    if o, ok := ob.(adapter.Outbound); ok && o.Type() == C.TypeWireGuard { return true }
    if g, ok := ob.(adapter.OutboundGroup); ok {
        for _, tag := range g.All() {
            if visited[tag] { continue }
            visited[tag] = true
            if m, loaded := mgr.Outbound(tag); loaded && detourTargetIsWireGuard(mgr, m, visited) { return true }
        }
    }
    return false
}
```

## DoD (IMPLEMENTATION_PROMPT §2) — actual

- [x] `go build ./...` without tags — ok.
- [x] `go build -tags "...,with_awg" ./cmd/sing-box` — ok.
- [x] `go test ./common/dialer/...` — green (8 subtests).
- [x] `gofmt -l` of the changed files — empty.
- [x] `go vet ./common/dialer/... ./protocol/wireguard/...` — clean.

## Upstream touch zone (for the rebase)

- `common/dialer/detour.go`, `common/dialer/dialer.go`,
  `protocol/wireguard/endpoint.go` — upstream files, edits only in `// lx:`
  blocks. A conflict on rebase only if upstream rewrites `DetourDialer.init`
  / the `NewDetour` signature / `dialer.Options` / the endpoint constructor.
- `awg_detour_guard_test.go` — lx-own, causes no conflicts.
- The `NewDetour` signature is extended with a 4th parameter — the only external call in
  `dialer.go` is updated; there are no other calls in the tree.
