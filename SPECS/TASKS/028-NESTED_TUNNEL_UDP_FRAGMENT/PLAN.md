# PLAN: 028 — NESTED_TUNNEL_UDP_FRAGMENT

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Phases

### Phase 0 — Localization (COMPLETE)
- [x] The hypothesis "WG does not fragment large UDP" was traced to the code:
      `common/dialer/default.go:173-182` — without `UDPFragmentDefault` the dialer
      sets `DisableUDPFragment()` (DF) on both the dial AND the listener controls.
- [x] Confirmed that the flag reaches both bind paths of the endpoint
      (StdNetBind through `UDPListenerControl()`, ClientBind through the dialer).
- [x] Checked against the upstream pattern: direct/hysteria/hysteria2/tuic set
      `UDPFragmentDefault = true`; wireguard/masque do not.
- [x] The packet math of nested tunnels (SPEC §2): an oversize on the lower
      leg is the norm, not an anomaly.

### Phase 1 — Fix (COMPLETE)
- [x] `protocol/wireguard/endpoint.go`: `UDPFragmentDefault = true` in
      `NewEndpoint` + in the per-interface `CreateDialer`.
- [x] `protocol/masque/outbound.go`: the same before the dialer is created.

### Phase 2 — Verification (COMPLETE, except field)
- [x] A unit test of the DF flag on a real socket (darwin/linux getsockopt), both paths,
      3 cases (default/protocol default/explicit override).
- [x] An e2e stand of AWG-over-AWG through a detour (two box instances, loopback),
      the modes fits (1420/1280) and fragments (1280/1280) — TCP+UDP+large-data.
- [x] `test/go.mod`: a replace to the wireguard-go submodule (without it AWG in the
      test module resolves to upstream and fails on `jc`).
- [x] **A field test on CPH2411** (SPEC §6): MASQUE-over-AWG and AWG-over-AWG on
      the real phone→home path — was not run; in the field with `v1.14.0-lx.13` with no complaints, dropped by the owner 2026-09-24

## Risks
- Removing DF masks a crooked MTU (fragmentation instead of an explicit EMSGSIZE) —
  the accepted behavior, the MTU recommendations stay in lx-config §MTU.
- MASQUE DPLPMTUD may overestimate the MTU through a detour (SPEC §5) —
  watch in the field, fix as a separate task if confirmed.
