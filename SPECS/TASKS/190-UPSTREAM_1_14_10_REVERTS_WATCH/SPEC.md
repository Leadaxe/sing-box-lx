# SPEC: 190 — UPSTREAM_1_14_10_REVERTS_WATCH

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | W (watch) — no code; two upstream fixes that came with the 2026-12-13 sync were reverted by upstream in v1.14.10 |
| Status | O (open) — until the move to the 1.15 line |
| Source | the [2026-12-19 sync](../051-UPSTREAM_MERGES/HISTORY.md#sync-2026-12-19); the owner's command 2026-12-19: «напиши задачу в хотфиксах отслеживать эти проблемы. до перехода в 1.15» |
| Related | [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) (the HTTP case, fixed on 1.15), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (WireGuard idle sleep), [071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md) (pause handling) |

## 1. What upstream reverted

**WireGuard: a failed bring-up after a network change.**

- Introduced: [4a332308a](https://github.com/SagerNet/sing-box/commit/4a332308a5f5623822bb304579902429f3262fd0) "Fix WireGuard recovery after a failed resume or rebind" and [bd40865db](https://github.com/SagerNet/sing-box/commit/bd40865dbb3b92e7f19f19fe7d7ebd0e61e9aadc) "Retry failed WireGuard resumes on network changes" (2026-12-13, in `lx` with the 2026-12-13 sync, released in `v1.14.9-lx.56`). The endpoint kept the error of a failed `device.Up()` in `resumeErr`; `DialContext`, `ListenPacket` and `WritePackets` returned it at once; the next `BindUpdate` retried the bring-up.
- Removed: [1d29ca925](https://github.com/SagerNet/sing-box/commit/1d29ca92555ae057a3a05a3b53a0bee62e5172f7) "Remove WireGuard resume failure tracking" (2026-12-15, v1.14.10). The listen port fix of the same batch ([3ed7de139](https://github.com/SagerNet/sing-box/commit/3ed7de1398c6792c73604995e26a49b3a7db2d63), `requestedPort` in `wireguard-go`) stays.
- User: in lx.56 a tunnel that failed to come up after a network change answered every connection with an error at once and came up on the next network change. After v1.14.10 connections through it wait for their timeout, packets are lost silently, and nothing retries until the next network pause and wake or the next wake from idle sleep.

**HTTP proxy: a client that leaves while the site is silent.**

- Introduced: `sagernet/sing` [1e6af4a416e8](https://github.com/SagerNet/sing/commit/1e6af4a416e8475e072f218e59797a3e03487551) "http: Close upstream connections on client read errors", taken by [4226bb92c](https://github.com/SagerNet/sing-box/commit/4226bb92c3619ed7b0a877683c01a7a516dfe020) (2026-12-13, lx.56). A `ReadErrorWatcher` read the client socket while the proxy waited for the response and closed the request to the site on a read error. A clean EOF from the client was not caught.
- Removed: `sagernet/sing` [46dcc7828494](https://github.com/SagerNet/sing/commit/46dcc78284949d86fe056f6657c338bf786ccb62) "Revert \"http: Close upstream connections on client read errors\"" (2026-12-15), taken by the `sing` bump in [810351fd0](https://github.com/SagerNet/sing-box/commit/810351fd0367971bf7dbd90772ca860b32952d7e) (v1.14.10).
- User: in lx.56 a plain `http://` request through the `http` or `mixed` inbound was closed when reading from the client failed (a reset). After v1.14.10 the connection through the node stays open until the site answers or the network drops it, as before lx.56 — the defect of [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md).

## 2. State of the lines

- **HTTP, 1.14:** no fix (the owner's decision 2026-11-25: [162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) is fixed only on the 1.15 line).
- **HTTP, 1.15:** our `transport/http/forward_watch_lx.go` with a test ([162](../162-HTTP_FORWARD_CLIENT_GONE/SPEC.md)) catches EOF and a reset.
- **WireGuard, wake from idle sleep:** our `Resume` returns the error of the bring-up on both lines (`device.Up()` on 1.14, `Link.Start` in `protocol/wireguard/tunnel_lx.go` on 1.15); the endpoint stays asleep, and the next dial tries again.
- **WireGuard, network pause, 1.14:** after the revert the wake calls `device.Up()` and ignores its error; no stored error, no retry on a dial or on `BindUpdate`.
- **WireGuard, network pause, 1.15:** the wake (`updateNetworkPause` in `protocol/wireguard/endpoint.go`) writes the error to the log, `start WireGuard: <error>` at the `error` level, and does not store it. Nothing retries: a dial wakes only an endpoint that is asleep, and `Rebind` on a network change does nothing while the socket is not open (`Link.Rebind` in `submodules/sing-wireguard/udp/link.go`). The next attempt is the next network pause and wake or the next wake from idle sleep. No error goes to the dial.

## 3. Decision

On 1.14 we do not keep our own version on top of code upstream threw away (AI PM 2026-12-19; the owner was told and asked to watch). The task closes with the move to 1.15.

## 4. What to watch

**Signs in the field.**

- WireGuard: after a network change the debug log of 1.14 has `Unable to update bind: <error>` from `wireguard-go` and `Interface state was Down, requested Up, now Down`, the log of 1.15 has `start WireGuard: <error>`; after that connections through the node end by timeout with no handshake, until the next network change or wake from sleep. A user sees "the tunnel died after switching Wi-Fi/LTE and came back by itself later" or "only a restart helps".
- HTTP: in proxy mode, connections through the node to plain `http://` sites stay in the connection list after the application gave up; their count grows while a node or a site is silent.

**On every `upstream/stable` sync** check whether upstream brought the behavior back:

- The files of the 1.14 line: `transport/wireguard/endpoint.go`: `DialContext`, `ListenPacket`, `BindUpdate`, `updateNetworkPause`, a stored resume error; `transport/wireguard/port.go`: `WritePackets`; in `wireguard-go`: `Device.Up`, `changeState`.
- `sagernet/sing` at the version from `go.mod`: `protocol/http/handshake.go` (`handleHTTPConnection`), `common/bufio` (a read error watcher).

If upstream returns it — note it in the sync entry and close the part.

**Fixing on 1.14 after all:** only on a field report of one of these cases; then the owner decides.

## 5. Not checked

A live run of "network change with a failed bring-up" on both lines: the failure needs a bind error at the moment of the wake, which the stands do not make.
