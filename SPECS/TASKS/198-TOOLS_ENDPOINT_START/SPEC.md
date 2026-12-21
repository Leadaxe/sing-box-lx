# SPEC: 198 — TOOLS_ENDPOINT_START

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — `sing-box tools fetch -o <tag>` and the other `tools` commands cannot go out through a tunnel endpoint: the answer is `endpoint is not ready yet` |
| Status | I (implemented) — in `lx` and `lx-1.15`, not released. Checked: tests of the fork on both lines (acceptance 1–3; on 1.15 also the wait of `masque-client` against a server in memory: the wait ends when the tunnel is up, `on_demand` is resumed, a tunnel that does not come up ends the wait at the deadline); 1.14 binary, `tools fetch -o <wireguard>` with a dead peer: waits for the handshake and ends by timeout, no "not ready yet". Not checked: the board (acceptance 4–6) |
| Source | [issue #102](https://github.com/Leadaxe/sing-box-lx/issues/102), found 2026-12-21 while checking a `masque-client` node with `tools fetch`. The owner's command of 2026-12-21: write the spec, the code and run it on the board |
| Lines | 1.14 (`lx`) and 1.15 (`lx-1.15`). The wait for a `masque-client` tunnel is on 1.15 only: the endpoint exists there only |

## Problem

What the user sees: a config has a tunnel endpoint (`wireguard`, `tailscale`,
`masque-client`, `openvpn`, `openconnect`, `ikev2`, `sstp`); the command

```
sing-box -c config.json tools fetch -o <endpoint tag> https://example.com
```

fails at once:

| Endpoint | Message |
|---|---|
| `masque-client` | `endpoint is not ready yet` |
| `wireguard` | `WireGuard is not ready yet` |
| `tailscale` | `Tailscale is not ready yet` |

The same config under `sing-box run` works. The same happens with `tools connect`,
`tools synctime`, `tools stun` and `tools networkquality`: all five take the box
from one place.

Why. The `tools` commands do not start the box in full. They stop after the
pre-start: every component is initialized, and outbounds, DNS and the router go
through the start stage. A proxy outbound is ready after that. A tunnel endpoint
is not: it brings its device up one stage later, at post-start, which the `tools`
commands never reach.

The cause is upstream's: the `tools` files of the fork do not differ from
upstream, and the post-start placement of the endpoints is upstream's too.

## Behaviour

| Before | Now |
|---|---|
| `-o <tunnel endpoint>` fails at once with "not ready yet" | the command brings that endpoint up and goes out through it |

After the pre-start a `tools` command with `-o <tag>`:

1. Looks the tag up among the endpoints. A tag that names an outbound, or no `-o`
   at all, changes nothing: the command works as upstream's.
2. Collects the endpoints the named one depends on through `detour`, directly or
   through other endpoints. Outbounds in that chain are already started.
3. Takes each collected endpoint, dependencies first, through the stages a full
   start would run after the start stage. No other endpoint of the config is
   touched.
4. If the endpoint can tell when its tunnel is up, waits for that, not longer
   than the TCP timeout of the core (`C.TCPTimeout`). On 1.15 `masque-client`
   can; without the wait it refuses the first connection at once, because its
   tunnel comes up in the background. A timeout ends the command with an error
   that names the endpoint.

The endpoints are closed with the box when the command ends, as everything else.

What a user notices: the command with `-o <tunnel endpoint>` works; for a
`masque-client` node it first waits for the tunnel, usually under a second.

There is no option.

### What the user should know

- The command brings up a real tunnel of that node. Next to a running core with
  the same config this is a second client with the same keys: a WARP or
  WireGuard server sees the session move to the command and back; Tailscale
  uses the same state directory. This is why only the named endpoint and its
  `detour` chain are started, never all of them.
- `-o` with a group (`selector`, `urltest`) whose members are tunnel endpoints
  stays as it was: the members are not started.

## Code

- `cmd/sing-box/cmd_tools.go`: one `// lx: SPEC 198` insertion in
  `createPreStartedClient()`, after `PreStart()`: `instance.StartToolsEndpoint(<-o>)`.
- `box_lx_tools_endpoint.go`: `Box.StartToolsEndpoint(tag)`. It collects the
  endpoint and its endpoint dependencies through `detour` (dependencies first),
  runs the post-start and started stages on each through the endpoint manager,
  then waits for each endpoint that implements `adapter.EndpointReadyWaiter`,
  not longer than `C.TCPTimeout`. An error closes the box, as one of `PreStart()`.
- `adapter/endpoint/manager_stage_lx.go`: `Manager.StartEndpointStage(endpoint,
  stage)` runs one stage of one endpoint through its own scope (SPEC 030), the
  scope the full start uses.
- `adapter/endpoint_ready_lx.go`: the optional interface
  `adapter.EndpointReadyWaiter` with `WaitEndpointReady(ctx)`.
- 1.15 only: `protocol/masque/tools_ready_lx.go`, `ClientEndpoint.WaitEndpointReady`:
  wakes a sleeping tunnel (SPEC 110) as a dial does, resumes an `on_demand` one,
  then waits on the tunnel client. Test: `protocol/masque/tools_ready_lx_test.go`.
- Test: `lx-test/startclose/tools_endpoint_start_lx_test.go`
  (`TestToolsEndpointStart_LX`), three WireGuard endpoints with a dead peer, no
  network; `lx-ci` runs the package.

## Acceptance

1. A test: after the pre-start, a dial through a tunnel endpoint returns "not
   ready yet"; after the new step it does not.
2. In the same test: an endpoint that is not named and is not in the `detour`
   chain stays not started.
3. A tag of an outbound and an empty tag start nothing and return no error.
4. On the board, 1.15: `tools fetch -o <masque-client>` against a live WARP
   returns the page; was `endpoint is not ready yet`.
5. On the board, 1.14: `tools fetch -o <wireguard>` against a live WARP returns
   the page; was `WireGuard is not ready yet`.
6. On the board: `tools fetch` without `-o` and with a proxy outbound works as
   before.

## Not covered

- Groups with tunnel members, see above.
- `tailscale`, `openvpn`, `openconnect`, `ikev2`, `sstp`: they go through the
  same step, but no live server was used for them.

## Removal condition

Upstream's `tools` commands bring the endpoint of `-o` up themselves, or the
endpoints become ready at the start stage. Then the insertion in
`cmd/sing-box/cmd_tools.go` and the lx files are removed. On every merge look at
`createPreStartedClient()` and at the stage where `protocol/wireguard/endpoint.go`
and `protocol/masque/client.go` start their devices.
