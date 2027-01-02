# SPEC: 198 — TOOLS_ENDPOINT_START

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — `sing-box tools fetch -o <tag>` and the other `tools` commands cannot go out through a tunnel endpoint: the answer is `endpoint is not ready yet` |
| Status | I (implemented) — in releases since `v1.14.10-lx.60` and `v1.15.0-lx.1-rc.9`. Checked: tests of the fork on both lines (acceptance 1–3; the wait of every endpoint listed in Behaviour, without a network: it ends when the tunnel is up, a tunnel that does not come up ends it at the deadline, on 1.15 `on_demand` is resumed); 1.14 binary, `tools fetch -o <wireguard>` with a dead peer: waits for the handshake and ends by timeout, no "not ready yet". On the board against a live WARP (acceptance 4–6): 1.15 `tools fetch -o <masque-client>` and 1.14 `tools fetch -o <wireguard>` return the page through the tunnel in 1–2 s, three runs of three, on 1.15 over IPv6 as well; the builds without the fix answer `endpoint is not ready yet` and `WireGuard is not ready yet`; without `-o` and with `-o direct` the request leaves directly, as before. Not checked: `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client` and `tailscale` against a live server |
| Source | [issue #102](https://github.com/Leadaxe/sing-box-lx/issues/102), found 2026-12-21 while checking a `masque-client` node with `tools fetch`. The owner's command of 2026-12-21: write the spec, the code and run it on the board |
| Lines | 1.14 (`lx`) and 1.15 (`lx-1.15`). The wait for the tunnel: `openvpn-client` and `openconnect` on both lines, `masque-client`, `ikev2-client` and `sstp-client` on 1.15 only: these endpoints exist there only |

## Contents

- [Problem](#problem)
- [Behaviour](#behaviour)
- [Code](#code)
- [Acceptance](#acceptance)
- [Not covered](#not-covered)
- [Removal condition](#removal-condition)

## Problem

What the user sees: a config has a tunnel endpoint (`wireguard`, `tailscale`,
`masque-client`, `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client`);
the command

```
sing-box -c config.json tools fetch -o <endpoint tag> https://example.com
```

fails at once:

| Endpoint | Message |
|---|---|
| `masque-client`, `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client` | `endpoint is not ready yet` |
| `wireguard` | `WireGuard is not ready yet` |
| `tailscale` | `Tailscale is not ready yet` |

The same config under `sing-box run` works. The same happens with `tools connect`,
`tools synctime`, `tools stun` and `tools networkquality`: all five take the box
from one place.

The cause: the `tools` commands do not start the box in full. They stop after the
pre-start: every component is initialized, and outbounds, DNS and the router go
through the start stage. A proxy outbound is ready after that. A tunnel endpoint
is not: it brings its device up one stage later, at post-start, which the `tools`
commands never reach.

The defect is upstream's: the `tools` files of the fork do not differ from
upstream, and the post-start placement of the endpoints is upstream's too.

## Behaviour

| Before | Now |
|---|---|
| `-o <tunnel endpoint>` fails at once with "not ready yet" | the command brings that endpoint up and goes out through it |

After the pre-start a `tools` command with `-o <tag>`:

1. Takes the node of the tag, an endpoint or an outbound. A tag with no endpoint
   behind it, or no `-o` at all, changes nothing: the command works as upstream's.
2. Collects the endpoints that node leads to through `detour`, itself included,
   directly or through other endpoints and outbounds. Outbounds in that chain are
   already started. A group ends the walk.
3. Takes each collected endpoint, dependencies first, through the stages a full
   start would run after the start stage. No other endpoint of the config is
   touched.
4. If the endpoint can tell when its tunnel is up, waits for that, not longer
   than the TCP timeout of the core (`C.TCPTimeout`, 15 seconds). These are the
   endpoints whose tunnel comes up in the background: without the wait they
   refuse the first connection at once. An `on_demand` tunnel is resumed. A
   timeout ends the command with an error that names the endpoint; an error the
   tunnel cannot recover from, such as a rejected OpenVPN login or certificate,
   ends it at once.

| Endpoint | 1.14 | 1.15 |
|---|---|---|
| `openvpn-client`, `openconnect` | waits | waits |
| `masque-client`, `ikev2-client`, `sstp-client` | no such endpoint | waits |
| `wireguard` | no wait needed: the connection itself waits for the handshake | the same |
| `openvpn-server`, `ikev2-server`, `sstp-server` | no wait needed: accept a connection right after the start (1.14 has only `openvpn-server`) | the same |
| `tailscale` | does not wait, see "Not covered" | the same |

The endpoints are closed with the box when the command ends, as everything else.

What a user notices: the command with `-o <tunnel endpoint>` works; for an
endpoint that waits it first brings the tunnel up. A tunnel that does not come up
ends the command after 15 seconds with
`wait for endpoint/openvpn-client[<tag>]: context deadline exceeded`; the reason
is in the log above it.

There is no option.

### Second client and groups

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
  endpoints of the `detour` chain, through outbounds too (dependencies first;
  `adapter.EndpointChain`, shared with the measurement of one node, [SPEC 015 §3.8](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md#38-a-measurement-of-one-node-waits-for-its-tunnel)),
  runs the post-start and started stages on each through the outbound manager,
  then waits for each endpoint that implements `adapter.EndpointReadyWaiter`,
  not longer than `C.TCPTimeout`. An error closes the box, as one of `PreStart()`.
- `adapter/outbound/endpoint_stage_lx.go`: `Manager.StartEndpointStage(endpoint,
  stage)` runs one stage of one endpoint through its own scope ([SPEC 030](../030-FAST_BOX_SHUTDOWN/SPEC.md)), the
  scope the full start uses.
- `adapter/endpoint_ready_lx.go`: the optional interface
  `adapter.EndpointReadyWaiter` with `WaitEndpointReady(ctx)`.
- 1.15 only: `protocol/masque/tools_ready_lx.go`, `ClientEndpoint.WaitEndpointReady`:
  wakes a sleeping tunnel ([SPEC 110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md)) as a dial does, resumes an `on_demand` one,
  then waits on the tunnel client. Test: `protocol/masque/tools_ready_lx_test.go`.
- `protocol/openvpn/tools_ready_lx.go`, `protocol/openconnect/tools_ready_lx.go`,
  `ClientEndpoint.WaitEndpointReady`: waits on the tunnel client, then until the
  endpoint has applied the tunnel configuration, which arrives separately. On
  1.15 an `on_demand` tunnel is resumed first.
- 1.15 only: `protocol/ikev2/tools_ready_lx.go`, `protocol/sstp/tools_ready_lx.go`:
  resume an `on_demand` tunnel and wait on the tunnel client; it configures the
  endpoint before it reports ready.
- Tests of these four: `tools_ready_lx_test.go` next to each, no network, a fake
  clock.
- Test: `lx-test/startclose/tools_endpoint_start_lx_test.go`
  (`TestToolsEndpointStart_LX`), three WireGuard endpoints with a dead peer, no
  network; `lx-ci` runs the package.

## Acceptance

1. A test: after the pre-start, a dial through a tunnel endpoint returns "not
   ready yet"; after the new step it does not.
2. In the same test: an endpoint that is not named and is not in the `detour`
   chain stays not started.
3. A tag of an outbound with no endpoint behind it and an empty tag start nothing
   and return no error. An outbound whose `detour` leads to an endpoint brings
   that endpoint up, and so does an endpoint behind such an outbound; a group
   does not (`TestToolsEndpointStartThroughOutbound_LX`).
4. On the board, 1.15: `tools fetch -o <masque-client>` against a live WARP
   returns the page; was `endpoint is not ready yet`.
5. On the board, 1.14: `tools fetch -o <wireguard>` against a live WARP returns
   the page; was `WireGuard is not ready yet`.
6. On the board: `tools fetch` without `-o` and with a proxy outbound works as
   before.

## Not covered

- Groups with tunnel members, see above.
- `tailscale`: the command brings the node up but does not wait until it is
  connected. With an address already stored in the state directory the
  connection goes out and waits by itself. Without one (the first login, an
  empty state directory) the command fails at once: `missing Tailscale IPv4
  address` or `missing Tailscale IPv6 address` on 1.14, `missing Tailscale
  address for <destination>` on 1.15.
- `openvpn-client` and `openconnect` that need an answer from the user (a
  one-time code, a login in the browser): nobody can answer inside the command,
  it ends after 15 seconds.
- `sstp-client` and `sstp-server` are not in the builds of the fork (tag
  `with_sstp`): the config is refused with `SSTP is not included in this build,
  rebuild with -tags with_sstp`.

## Removal condition

Upstream's `tools` commands bring the endpoint of `-o` up themselves, or the
endpoints become ready at the start stage. Then the insertion in
`cmd/sing-box/cmd_tools.go` and the lx files are removed. On every merge look at
`createPreStartedClient()` and at the stage where `protocol/wireguard/endpoint.go`
and `protocol/masque/client.go` start their devices.
