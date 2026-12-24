# SPEC: 111 — TAILSCALE_CONTROL_NOISE_443

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream (tailscale) behavior breaks on networks with DPI, we fix it on our side |
| Status | C (complete) — released in `v1.14.2-lx.9`, the unit test passes; field check on the router — after rollout |
| Branch | `lx` |
| Base | `1f08c056c` (v1.14.2-lx.8) |
| Related | Field analysis 2026-09-29, RouteRich router (OpenWrt), a `tailscale` endpoint with `advertise_exit_node` |

> **This code is not on the 1.15 line since 2026-12-24.** Tailscale there is `sing-tailscale` with a control client of its own ([SPEC 155](../155-UPSTREAM_MIGRATION_1_15/SPEC.md#5a-progress)): it takes the scheme and the port from `control_url` (`https://controlplane.tailscale.com` by default), runs Noise inside that HTTPS connection and never tries port 80, so there is nothing to force. `TS_FORCE_NOISE_443` is not read. Below is the 1.14 line.

**Touches:** the HOTFIXES register (a new row). Upstream files are untouched: one new file
`protocol/tailscale/control_https_lx.go` (+ a test).

## Why

The Tailscale client opens a channel to the coordinator (`controlplane.tailscale.com`) first over plain
HTTP on port 80 and switches the connection to Noise with an `Upgrade` header. Port 443 (Noise inside
TLS) is only a fallback: it is tried if 80 did not answer quickly, or if the previous connection
was recent (`controlhttp.Dialer.forceNoise443`, a heuristic against tailscale/tailscale#13597).

On a network with DPI that freezes the flow on port 80 after the protocol switch, the channel does not recover on its own:

1. The connection on 80 is established instantly, registration and the first network map go through.
2. Then the flow freezes: outgoing data is not acknowledged, incoming data does not arrive, but the socket is
   not closed.
3. The long-poll watchdog (120 s) cancels the request, not the connection; the next request goes into the
   same dead socket. A new connection attempt, and with it the switch to 443, never happens.
4. Recovery comes only when the OS kernel closes the socket after retransmissions run out
   (`tcp_retries2`, ~15 minutes); after that tailscale opens the channel on 443.

Every core restart (config deploy, service restart) repeats the cycle: the node does not sync with the
coordinator for ~15 minutes. Traffic through the exit node goes by the old network map
via DERP, and the Tailscale console shows the node as disconnected.

### Field facts (2026-09-29)

- Endpoint log: `control: map response long-poll timed out!` exactly 120 s after the last
  map, repeated every 120 s; `PollNetMap: Post "https://controlplane.tailscale.com/machine/map": context canceled`;
  no new `creating new noise client`. Repeated after two restarts in a row.
- Socket on the router: `203.0.113.20:36090 → 192.200.0.107:80 ESTABLISHED`, `Send-Q 5186`,
  `Recv-Q 0`; in `/proc/net/tcp` the retransmit timer is active, `retr 0x0A`.
- After a while the channel recovered on its own — on `192.200.0.113:443`.
- The router's traffic toward the coordinator goes directly (the endpoint has no `detour`), bypassing
  `route.rules`: unrelated to the launcher's routing fix (issue #139).

### Why not a config

- There is no knob for the port in the endpoint options (`option/tailscale.go`).
- `control_url` with an explicit `:443` does not help: `ts2021.NewClient` sets an empty `httpPort`, but
  `controlhttp.Dialer.dialHostOpt` builds the address via `strDef(a.HTTPPort, "80")` and still
  tries 80 first. Besides, a user of official Tailscale does not know this URL — the launcher and LxBox
  forms have only the key.
- `detour` on the endpoint works, but needlessly routes the coordinator and DERP through the VPN and
  requires the user to make a diagnosis.

## What

By default the lx core talks to the Tailscale coordinator only over Noise on top of HTTPS (443) —
with tailscale's own knob `TS_FORCE_NOISE_443`.

- If the environment variable `TS_FORCE_NOISE_443` is not set, `protocol/tailscale` calls
  `envknob.Setenv("TS_FORCE_NOISE_443", "true")` on package init.
  `envknob.Setenv` also updates the already registered value that `controlhttp` reads.
- An explicitly set variable (including `false`) is not overwritten — the knob to turn it off stays with
  the user.
- It applies to the whole process, to all tailscale endpoints. Direct UDP between nodes, DERP and
  routing do not change — only the transport of the channel to the coordinator.

**Cost.** The channel to the coordinator is encrypted twice (Noise inside TLS); the tailscale authors estimate
the cost as tiny, the traffic there is service traffic. The first dial no longer waits for the 80/443 race.

**Invariant §3.2.** The default behavior changes without a build tag — this is a hotfix per §3.1
(reproduced in the field, has a test and a removal condition), like the other HOTFIXES register entries.

## Test

`protocol/tailscale/control_https_lx_test.go` — `TestForceNoise443Default`:
after the package init the registered `TS_FORCE_NOISE_443` (the same pointer `controlhttp` reads)
equals `true`; an explicit `false` is not overwritten; an unset variable gets `true`.

```
go test -tags with_gvisor,with_tailscale -ldflags=-checklinkname=0 ./protocol/tailscale -run TestForceNoise443Default -count=1
```

Field check: after rollout to the router, `netstat -tnp` shows the sing-box channel to
`controlplane.tailscale.com` on `:443` right after start, and the Tailscale console keeps "Connected"
for more than 2 minutes after a restart.

## Removal condition

Any of:

- on a long-poll timeout tailscale closes the connection and dials again (then the heuristic
  "recent dial → 443" fires in ~2 minutes, not ~15);
- tailscale switches to 443 by default, or `control_url` with an explicit `https://…:443` stops
  trying port 80;
- sing-box provides an endpoint option for the transport of the channel to the coordinator.

Check on a bump of `github.com/sagernet/tailscale` (`control/controlhttp/client.go`,
`control/controlclient/direct.go`).
