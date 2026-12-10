# PLAN: 115 — TAILSCALE_PEER_PATH_STATUS

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

1. **Source** — `ipnlocal.LocalBackend.Status()` (tailscale fork v1.102.1-sing-box-1.14-mod.5): `PeerStatus.CurAddr` / `PeerRelay` / `Relay` / `LastWrite` / `LastHandshake`, `Status.Health`. The fork is not touched (a go.mod dependency).
2. **Contract** agreed with the launcher session "Peer and connection paths in Tailscale" and approved by the owner: fields 18–22 in `TailscalePeer`, `health = 16`, the enum, the unary `GetTailscaleStatus(endpointTag)`; no tick in the stream.
3. **Layers**: `adapter` (constants, interface, fields in `lx:` blocks) → `protocol/tailscale` (common collector, verdict) → `daemon` (RPC + stub + enum mapping) → libbox (client, fields, `Health()`) → CLI (`api tailscale peers`).
4. **Tests**: the verdict over `ipnstate.PeerStatus`; daemon with a fake provider (the endpoint manager in the instance context, as `resolveTailscaleEndpoint` expects); libbox with a fake gRPC client.
5. **Live run** — on the owner's tailnet through the launcher after rc.2 (the core does not bring up a tailnet by itself).
6. **Docs**: SPEC, CONSUMERS, FEATURE 006, Roadmap, `lxd-grpc-api(.ru).md`, changelog.
