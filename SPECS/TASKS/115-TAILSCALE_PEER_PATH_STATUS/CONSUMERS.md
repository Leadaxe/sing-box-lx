# Tailscale peer path: guide for consumers

> 🌐 Русская версия: **[CONSUMERS.ru.md](CONSUMERS.ru.md)**.

**Task:** [SPEC 115](SPEC.md) · **Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

## 1. Where to get it

| Channel | Call | What to read |
|---|---|---|
| gRPC | `GetTailscaleStatus(TailscaleStatusRequest{endpointTag})` → `TailscaleEndpointStatus` | on each `TailscalePeer` (in `userGroups[].peers[]`, `exitNode`): `path`, `endpoint`, `peerRelay`, `derpRegionCode`, `lastHandshake`; on the status — `health[]` |
| libbox | `CommandClient.GetTailscaleStatus(endpointTag)` → `*TailscaleEndpointStatus` | `TailscalePeer.Path` (string), `Endpoint`, `PeerRelay`, `DERPRegionCode`, `LastHandshake`; `Health()` |
| CLI | `sing-box api tailscale peers [--endpoint tag]` | the table `PEER IP ONLINE PATH VIA HANDSHAKE RX TX` plus a `Health` line |

The device list for the Network tab still comes from the `SubscribeTailscaleStatus` stream: the same fields are there, but it is a snapshot as of the last event, and the path may have changed since. The node diagnostics tab polls `GetTailscaleStatus` while it is open; as a guide, once every 2–5 s, no background polling.

## 2. What to show

| `path` | Line | Where the details come from |
|---|---|---|
| `DIRECT` | `direct 1.2.3.4:41641` | `endpoint`; the region in `derpRegionCode` is for reference ("home fra") |
| `PEER_RELAY` | `peer relay` | `peerRelay` |
| `DERP` | `relay fra` | `derpRegionCode` |
| `NONE` | empty | the node has never sent to the peer |

`path` is where the next packet would go. About a minute after the traffic to a peer has stopped, `DIRECT` turns into `DERP`: the direct path is not confirmed any more and is looked for again with the next packet. It is not a fault; while there is traffic, `DERP` means that there is no direct path. Draw the activity dot by `active`, as before. Show `lastHandshake` as an age (`now − lastHandshake`); the age of the snapshot does not affect it; `0` means "no handshake yet".

**Exit node state.** `exitNode.online` — what the control plane sees; `exitNode.path != NONE` and a fresh `lastHandshake` — there is a tunnel to it; `health` — what is in the way: `exit node unavailable: …`, the messages of the control server, a failed Tailnet Lock check. A rejected auth key is not in `health`: the node is in `NeedsLogin`, the cause is in the log.

## 3. Errors

`NotFound` — no such tag; `InvalidArgument` — not Tailscale; `FailedPrecondition` — the service or the endpoint is not running; `Unimplemented` — a core without `with_lx_command` or older than lx.12-rc.2 (show what the stream gives, without a path).

## 4. What is not there

- A tick in the stream; a path change produces no event.
- Binding a connection to a peer — the next spec (`Connection.tailscalePeerID`).
- Verdicts "fast/slow", a history of switches, per-path counters.
