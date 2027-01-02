# sing-box-lx — the `sing-box api` and `sing-box tools` commands

> 🌐 Русская версия: **[lx-cli.ru.md](lx-cli.ru.md)** · Feature: [OBSERVABILITY](../SPECS/FEATURES/006-OBSERVABILITY/FEATURE.md)

`sing-box api` talks to a running core: it shows connections, groups and nodes, runs tests and changes
some of the state. `sing-box tools` needs no running core: it reads the config, raises the nodes itself, does
one thing and exits. The commands added by the fork are described in full here, upstream's commands in
summary tables. The configuration of the platform itself is in the [sing-box
documentation](https://sing-box.sagernet.org/).

## Contents

- [How `sing-box api` finds the core](#how-sing-box-api-finds-the-core)
- [Output](#output)
- [`api` commands of the fork](#api-commands-of-the-fork)
  - [`api connection-test`](#api-connection-test)
  - [`api connection refused`](#api-connection-refused)
  - [`api group pool`](#api-group-pool)
  - [`api peers`](#api-peers)
  - [`api masque`](#api-masque)
  - [`api tailscale peers`](#api-tailscale-peers)
  - [`api dns clear-cache`](#api-dns-clear-cache)
  - [`api impair`](#api-impair)
- [Upstream `api` commands that work differently here](#upstream-api-commands-that-work-differently-here)
- [Upstream `api` commands](#upstream-api-commands)
- [`sing-box tools`](#sing-box-tools)
  - [Commands](#commands)
  - [Going out through a tunnel endpoint](#going-out-through-a-tunnel-endpoint)

## How `sing-box api` finds the core

The commands speak gRPC to the `api` service of the core
([the contract](lxd-grpc-api.md)). The service is turned on in the config:

```json
"services": [{"type": "api", "listen": "127.0.0.1", "listen_port": 9090, "secret": "change-me"}]
```

| Flag | Variable | What it sets |
|---|---|---|
| `--url` | `BOX_API_URL` | the address of the service |
| `--secret` | `BOX_API_SECRET` | the `secret` of the service |

```sh
export BOX_API_URL=127.0.0.1:9090
export BOX_API_SECRET=change-me
sing-box api status
```

- A flag wins over the variable. There is no default address: without both the command ends with
  `missing API service URL, set --url or BOX_API_URL`. The config file is not read.
- The schemes are `http` and `https`; an address without a scheme is `http`. Without a port it is 80 or 443.
- With `https` the certificate is checked against the system roots and the host name in the address.
- Without `secret` the service lets in everyone who reaches the port; then listen on `127.0.0.1` only.

The daemon `lxd` serves the same contract. With `api.tls: false` its address goes into `BOX_API_URL` and
`api.secret` into `BOX_API_SECRET`. With `api.tls: true` the daemon lets in only clients with an enrolled
certificate ([lxd-daemon.md §5](lxd-daemon.md#5-clients-authenticate-by-certificate-the-operator-by-secret)),
and `sing-box api` presents none: on such a machine add the `api` service to the config of the core.

## Output

- In a terminal a list is a table with a header. Into a pipe or a file the same rows go without the
  header, with tabs between the columns, so `cut -f` and `awk -F'\t'` work.
- An empty value is `-`. Notices such as `no connections` are printed only when stderr is a terminal.
- An error goes to stderr and the exit code is 1. `Unimplemented` means a core without this call: an older
  one, or one built without `with_lx_command`. The message names the API version of the command.

## `api` commands of the fork

They are in a build with `with_lx_command`, and the core must be built with it too. All release builds
have the tag.

### `api connection-test`

```
sing-box api connection-test <url> [flags]
```

Opens the URL through the core and prints the path of the connection stage by stage: DNS, rule, group,
node, tunnel, HTTP. It answers why a site does not open and where the path broke. The call is
`StartConnectionTest`.

| Flag | Default | What it sets |
|---|---|---|
| `-o`, `--outbound` | — | test directly through this node or endpoint; without it the test goes by the routing rules |
| `--inbound` | — | the inbound tag the connection enters through |
| `--package`, `--uid`, `--process` | — | the application on whose behalf the test runs: Android package, user id, process path |
| `--source-ip`, `--source-mac` | — | the LAN device on whose behalf the test runs |
| `--user` | — | the user of the inbound |
| `--app-dns` | off | first send the DNS queries the application would send |
| `--connect-ip` | — | connect to this address instead of the DNS answer |
| `--fresh` | off | do not use caches and live connections |
| `--depth` | `http` | how far to go: `dns` — only the queries, `route` — up to the choice of the node, nothing is dialed, `connect` — up to an open tunnel, `http` — up to the response |
| `--network` | `tcp` | `tcp` or `udp`; `udp` works with `--depth route` and `dns` |
| `--timeout` | `0` = 15 s | the limit of the whole test in milliseconds, at most 60000 |
| `--max-bytes` | `0` = 256 KiB | the limit of the response body, at most 1 MiB |
| `-H`, `--header` | — | a request header `"Key: Value"`, may be repeated |

```sh
sing-box api connection-test https://example.com
sing-box api connection-test https://example.com --source-ip 192.168.1.20 --app-dns
sing-box api connection-test https://example.com -o vless-nl --depth connect
```

A stage is one line: the milliseconds since the start of the test, the mark, the kind of the stage, what
it is about, the details, the duration. A nested stage is indented under its parent; a long one is printed
twice, at the start and at the end.

```
    0  … dial vless-nl
    2    ✓ lookup nl.example.net  server=dns-remote  22 ms
   24      · proxy_header (no_ack)  0 ms
    0  ✗ dial vless-nl  error: refused  61 ms
```

| Mark | Meaning |
|---|---|
| `…` | the stage has started |
| `✓` | done |
| `✗` | failed, `error:` gives the cause |
| `·` | not a success and not a failure, the reason is in brackets: `skipped`, `reused` (a cache or a live connection), `no_ack` (the protocol does not confirm success), `not_evaluated` |

After the stages come the summary lines: `root cause:` — the stage that broke the path, or
`none, path completed`; `http:` — the status, the type and the size of the response with its headers;
`elapsed:`; `findings:` — what the core noticed, each with the level `info`, `warning` or `problem`.

```
root cause: stage 1 dial vless-nl: refused
```

- A broken path is a result of the test, and the exit code is 0. Code 1 is an error of the test itself: a
  wrong URL, an unknown node, `busy` when too many tests run at once.
- A redirect is not followed: the `3xx` status and its `Location` are the answer.
- The connection is real traffic and wakes a sleeping endpoint.

The stages, their details and the codes of findings: [connection test](../SPECS/TASKS/139-CONNECTION_TEST/SPEC.md).

### `api connection refused`

Lists the connections and DNS queries that a `reject` rule ended. They are not in `api connection list`.
The call is `SubscribeConnections` with `includeRefused`. No flags.

| Column | What it holds |
|---|---|
| `LAST` | the time of the last attempt |
| `COUNT` | how many identical attempts the row holds |
| `NETWORK` | `tcp`, `udp`, `icmp` or `dns` |
| `SOURCE` | the sender |
| `DESTINATION` | the name or the address with the port; for `dns` the record type is added |
| `PROCESS` | the process path or the Android package, when the core knows it |
| `METHOD` | `reject` — a refusal was sent, `drop` — silence |
| `RULE` | the position of the rule in brackets and the rule: for `dns` in `dns.rules`, otherwise in `route.rules` |

```sh
sing-box api connection refused
```

The core keeps the last 1000 different refusals. A core that does not report them gives the error
`the core does not report refused connections`. What counts as a refusal:
[lxd-grpc-api.md](lxd-grpc-api.md#refused-connections-and-dns-queries).

### `api group pool`

```
sing-box api group pool <group>
```

Shows the rotation pool of a `urltest` group in the `balancer` mode. The call is `GetPool`. Three lines come
first: `Shifted keys` — sites moved off their node, `Address problems` — sites that opened through no node
of the pool, `Frozen` — whether the group draws no conclusions now and for how many seconds more. Then a table:

| Column | What it holds |
|---|---|
| `SLOT` | the number of the slot |
| `TAG` | the node in it |
| `DELAY` | the delay of the last check |
| `STATE` | `live`; `dead` — no delay; `quarantined` — new connections skip the node; `empty` — the node was struck out and there is no replacement yet |
| `CONNECTIONS` | open connections |
| `FAILURES` | confirmed failures |

```sh
sing-box api group pool auto
```

For an unknown tag and for a group of another mode the command prints a notice to the terminal and exits
with code 0. What the states mean: [lx-urltest.md](lx-urltest.md#pool-self-heal).

### `api peers`

```
sing-box api peers [endpoint tag]
```

Shows the peers of WireGuard and AmneziaWG endpoints. It wakes and builds nothing. The call is
`GetWireGuardStatus`, one per endpoint; without a tag the list of WireGuard and AmneziaWG endpoints comes from `GetOutbounds`.

| Column | What it holds |
|---|---|
| `ENDPOINT`, `STATE` | the tag and the state of the endpoint: `up`, `asleep`, `never_built`, `torn_down`, `disabled` and others ([list](lx-observability.md)) |
| `PEER` | the public key shortened as in the core's log, `fIrJ…Gmz4` |
| `ADDRESS` | the address of the peer |
| `HANDSHAKE` | the age of the last handshake, `never` without one |
| `RX (TOTAL)`, `TX (TOTAL)` | bytes of the current session, in brackets since the device was built |

An endpoint without a device takes one row with `-` for the peer.

### `api masque`

```
sing-box api masque [endpoint tag]
```

Shows the tunnels of `masque-client` endpoints, WARP included. It opens and wakes nothing. The call is
`GetMasqueStatus`, one per endpoint; without a tag the list of endpoints comes from `GetOutbounds`.

| Column | What it holds |
|---|---|
| `ENDPOINT`, `STATE` | the tag and the state of the tunnel: `connecting`, `up`, `down`, `asleep` |
| `TRANSPORT` | the HTTP version carrying the tunnel: `h3`, `h2`, `h1` |
| `CONNECTED` | how long ago the tunnel was opened |
| `OPENED THROUGH` | the node the tunnel was opened through, with `handshake.detour` on the endpoint |
| `OVER UDP` | the last opening over the UDP of that node: `ok`, `failed`, or empty if it was not tried |
| `OVER HTTP/2` | the last opening through a temporary tunnel: `ok`, `open` when it opened and the main tunnel did not, `failed`, or empty if there was none |
| `MOVED` | `yes` when the connection has moved to the direct line |
| `FAILURE` | the code of the cause why the last opening through that node failed ([codes](lxd-grpc-api.md#message-field-reference)) |
| `STAGE` | the step of the opening that runs now: `udp` is the handshake over the UDP of that node, `tunnel` the temporary tunnel, `moving` the move to the direct line; empty when no opening runs |
| `LAST ERROR` | the last failed attempt or break of the tunnel and its age; it stays after the tunnel is up again |
| `HTTP/3 ERROR` | why HTTP/3 last gave way to HTTP/2, and the age |

What the fields mean: [lxd-grpc-api.md](lxd-grpc-api.md#message-field-reference).

### `api tailscale peers`

Shows how each node of the tailnet is reached. The call is `GetTailscaleStatus`. With several
`tailscale` endpoints in the config, `--endpoint` picks one.

| Column | What it holds |
|---|---|
| `PEER`, `IP`, `ONLINE` | the name, the first address, `yes` or `no`; the exit node in use is marked `(exit node)` |
| `PATH` | `direct`, `peer relay`, `derp`, or `-` when nothing was sent to the node yet |
| `VIA` | the address of the direct path with the home region, the relay, or the DERP region |
| `HANDSHAKE` | the age of the last handshake |
| `RX`, `TX` | bytes |

Warnings of the Tailscale backend follow in the line `Health:`.

### `api dns clear-cache`

Clears the DNS cache of the core; FakeIP is not touched. The same as `/cache/dns/flush` of the Clash API,
for a core without `clash_api`. The call is `ClearDNSCache`. On success it prints nothing.

```sh
sing-box api dns clear-cache
```

### `api impair`

Controls an [`impair`](lx-impair.md) test outbound: `set` changes the line now, `schedule` replaces the
schedule, `status` shows the state. The calls are `SetImpair`, `ScheduleImpair` and `GetImpairStatus`; each
command answers with the state as JSON. Arguments, flags and examples:
[lx-impair.md](lx-impair.md#runtime-control).

## Upstream `api` commands that work differently here

| Command | What the fork changes |
|---|---|
| `api stun`, `api networkquality` without `-o` | the test goes by the routing rules, as an ordinary connection, not straight to the default outbound; `api stun` also prints the stages, as `api connection-test` does. With `-o` as upstream |
| `api networkquality --http3` without `-o` | an error that asks for a node tag |
| `api group show` | reads the group in full with `GetGroup`: the group list carries at most 10 nodes of a group |
| `api logs` | the core sends the log as separate values, the command puts the line together as the core's console prints it |

The first three need `with_lx_command` in the core. The conditions of a test by the rules:
[lx-observability.md](lx-observability.md).

## Upstream `api` commands

| Command | What it does |
|---|---|
| `api status` | state, uptime, memory, goroutines, connections, traffic |
| `api version` | the version of the core; a warning when its API version differs from that of the command |
| `api logs` | the log of the core; `-f` keeps printing, `--level` and `--search` filter |
| `api outbounds` | the list of outbounds and endpoints with the delay |
| `api group list` | the list of groups |
| `api group show <group>` | one group: type, choice, nodes with delays |
| `api group select <group> <outbound>` | choose a node in a `selector` |
| `api group urltest <group>` | check the delay of the group's nodes |
| `api connection list` | open connections; `--columns` picks the columns, among them `rule`, `process`, `chain`, `rate` |
| `api connection show <id>` | one connection in detail |
| `api connection close <id>` | close a connection; `--all` closes all |
| `api mode`, `mode list`, `mode set <mode>` | the Clash mode: current, list, change |
| `api stun` | external address and NAT type; `--server`, `-o` |
| `api networkquality` | speed, latency and responsiveness; `-o`, `--config-url`, `--serial`, `--max-runtime`, `--http3` |
| `api vpn`, `api openvpn`, `api openconnect` | `status`, `auth` (answer a login challenge), `cancel`; `-e` picks the endpoint; `vpn` covers every type, IKEv2 included |
| `api tailscale` | `status`, `peer`, `ping`, `ssh`, `exit-node`, `taildrop`, `certificate`, `reauthenticate`, `logout`; `--endpoint` picks the endpoint |
| `api usbip` | USB devices given to the network: `device list`, `device show`, `share`, `status` |

`sing-box api <command> --help` prints the flags.

## `sing-box tools`

```
sing-box -c config.json tools <command> [-o <tag>] [flags]
```

The command reads the config itself, so a running core is not needed. Inbounds do not listen. Without `-c`
it takes `config.json` from the current directory; if there is none, it goes out directly.

`-o`, `--outbound` names the outbound or the endpoint to go out through. Without it the default outbound of
the config is used. The routing rules do not apply.

### Commands

All five are upstream's.

| Command | What it does |
|---|---|
| `tools fetch <url>…` | sends a GET and prints the body; the schemes are `http`, `https` and `http3` |
| `tools connect <address>` | connects stdin and stdout to an address; `-n udp` for UDP |
| `tools synctime` | asks an NTP server for the time; `-s` the server, `-f` the format, `-w` sets the system clock |
| `tools stun` | external address and NAT type; `-s` the server |
| `tools networkquality` | speed, latency and responsiveness; `--config-url`, `--serial`, `--max-runtime`, `--http3` |

### Going out through a tunnel endpoint

```sh
sing-box -c config.json tools fetch -o warp https://example.com
```

When `-o` names a tunnel endpoint, the fork's command brings the tunnel up first
([`tools` through a tunnel endpoint](../SPECS/TASKS/198-TOOLS_ENDPOINT_START/SPEC.md)). It starts this
endpoint and those it goes through by `detour`; the others in the config stay down.

| Endpoint | What the command does |
|---|---|
| `masque-client`, `openvpn-client`, `openconnect`, `ikev2-client` | waits for the tunnel, at most 15 s for each endpoint |
| `wireguard` | does not wait beforehand: the connection itself waits for the handshake |
| `tailscale` | starts the node and does not wait for it to connect |

If the tunnel does not come up, the command ends with
`wait for endpoint/<type>[<tag>]: context deadline exceeded`; the cause is in the log above.

- The command raises a real tunnel with the keys of the config. Next to a running core with the same config
  it is a second client with the same keys: the WARP or WireGuard server moves the session to the command
  and back.
- `-o` with a `selector` or `urltest` group does not start its tunnel members: such a node answers
  `not ready yet`.
- `tailscale` without a saved login fails at once: `missing Tailscale address for <destination>`.
- `openvpn-client` and `openconnect` that ask for a one-time code or a login in the browser end after 15 s:
  the command has nowhere to take the answer from.
