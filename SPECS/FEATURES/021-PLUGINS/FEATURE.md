# FEATURE 021 — PLUGINS — protocols as a separate program next to the core

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature, an idea |
| Build tag | `with_lx_plugin` (working name) |
| State | 💡 Idea (2026-11-26): no tasks, no code, no such tag or keys in any build. The test in [§3.1 of the CONSTITUTION](../../CONSTITUTION.md) is not passed |

This is an idea, not a feature of the current core: none of the keys below work. The document describes
how the core could run a protocol as a separate program next to it, and what is still open.

## Contents

- [Purpose](#purpose)
- [Terms](#terms)
- [Overview](#overview)
- [Controlled parameters](#controlled-parameters)
  - [Where plugins are started from](#where-plugins-are-started-from)
  - [Instance object](#instance-object)
- [Inputs](#inputs)
- [Outputs](#outputs)
- [Data flow](#data-flow)
  - [Start](#start)
  - [Outbound: a connection to a destination](#outbound-a-connection-to-a-destination)
  - [Endpoint (L3 tunnel)](#endpoint-l3-tunnel)
  - [Inbound (server)](#inbound-server)
- [Channels and data transfer](#channels-and-data-transfer)
- [Plugin protocol messages](#plugin-protocol-messages)
- [Rules and guarantees](#rules-and-guarantees)
  - [Plugin states](#plugin-states)
  - [Integration with the rest of the core](#integration-with-the-rest-of-the-core)
- [Android](#android)
- [Test plugin `plugtest`](#test-plugin-plugtest)
- [Cost in the fork](#cost-in-the-fork)
- [Boundaries](#boundaries)
- [Draft decisions](#draft-decisions)
- [Tasks of the feature](#tasks-of-the-feature)

## Purpose

Users ask for protocols that exist neither in upstream nor in our fork. An example is mieru: people
ask about it in the support chat, and the LxBox requests
([#204](https://github.com/Leadaxe/LxBox/issues/204), [#216](https://github.com/Leadaxe/LxBox/issues/216))
were closed as not planned. Pulling each such protocol into the core is expensive: each has its own
merge zone, its own dependencies, its own support.

The feature would give one mechanism instead of N protocols: a protocol lives in a separate program, a
plugin, which the core starts by itself. The user puts the plugin file into the plugin directory, lists it in `lx.plugins.list` with the
file's checksum and writes `"type": "mieru"` in the config the same way as `"type": "vless"`, and everything works as if the type were built into the core:
groups, `urltest`, the pool, chains, `detour`, rules, status, logs.

The plugin knows nothing about the internals of sing-box. It talks to the core over a narrow public protocol
and receives already opened connections from the core. The core holds the sockets to the network. A plugin is written in any
language and is built and updated separately from the core.

## Terms

- **Core** — sing-box-lx, the host process.
- **Plugin** — an executable file, a separate process.
- **Plugin type** — the name the plugin declares (`mieru`), and its kind: `outbound`, `endpoint`
  or `inbound`. One plugin may provide several types.
- **Instance** — one config object with such a type (`"tag": "mieru-nl"`).
- **Control channel** — the "core ↔ plugin" socket pair that the core creates when it starts the plugin.
- **Packet channel** — a separate socket pair per instance of kind `endpoint` or of a packet `inbound`.

## Overview

```
                   core process                                     plugin process
 ┌───────────────────────────────────────────────────┐          ┌─────────────────────────────┐
 │                                                   │ control  │                             │
 │  config ─► plugin manager ────────────────────────┼─channel──┼─► plugin protocol           │
 │              │ registers the types                │          │   (handshake, instances,    │
 │              ▼                                    │          │    status, logs)            │
 │   router ─► `mieru` instance ─────────────────────┼── fd ────┼─► mieru protocol logic      │
 │   groups     (an ordinary outbound to the core)   │          │   (handshake, encryption,   │
 │   urltest                                         │          │    frames)                  │
 │              ┌────────────────────────────────────┼◄─DIAL────┤                             │
 │              ▼ core services for the plugin       │          │                             │
 │   outbound / detour ─► network                    │── fd ───►│  stream to the mieru server │
 └───────────────────────────────────────────────────┘          └─────────────────────────────┘
```

The core holds everything related to the network and routing. The plugin only transforms data.

## Controlled parameters

### Where plugins are started from

Plugins live in the plugin directory. The core starts only files from it. The directory is set in two
ways:

| Key | What it sets | Default |
|---|---|---|
| environment variable `LX_PLUGINS_DIR` | the plugin directory set by the side that starts the core | none |
| `lx.plugins.dir` (config root) | the plugin directory from the config | none |
| `lx.plugins.list[]` | plugin entries: one per file | none |
| `lx.plugins.list[].file` | **required.** The file name in the plugin directory, matching the pattern `lx-plugin-*` | — |
| `lx.plugins.list[].sha256` | **required.** The SHA-256 checksum of the file; the core checks it before every start, a mismatch is a start error | — |
| `lx.plugins.list[].args`, `env` | start arguments and environment | none |
| `lx.plugins.list[].restart` | `always` / `never` | `always` |
| environment variable `LX_PLUGINS=off` | turn plugins off, whatever is in the config | on |
| build tag `with_lx_plugin` | whether the mechanism is in the build | under discussion: in `LX_TAGS` and in the AAR |

Directory rules:

1. If `LX_PLUGINS_DIR` is set, it is the directory. Then `lx.plugins.dir` from the config may point only
   inside it; a path outside is a start error. This way the starting side (the launcher, LxBox, `lxd`,
   an init script) pins the directory, and a foreign config cannot start a program from another place.
2. If `LX_PLUGINS_DIR` is not set, `lx.plugins.dir` applies. This is the mode for someone who writes their own
   config and starts the core from the CLI.
3. If neither is set, there are no plugins; a plugin type in the config is an "unknown type" error with
   a hint about the directory.
4. **The file name always matches the pattern** `lx-plugin-*` (`.exe` on Windows), including in
   `list[].file`; a name with `/` or `..` is a start error. Without this rule, a config
   with `dir: "/bin"`, `file: "sh"` and `args` would run anything, including on `sing-box check`.
5. **Every plugin is listed explicitly.** The core starts only files from `lx.plugins.list`, and only if the
   checksum matched. The directory is not scanned; files without an entry are not started. An entry without `file` or without
   `sha256` is a start error.

A config can be foreign (a remote profile, a JSON sent by someone), and `sing-box check` also starts a plugin.
With rule 4 a foreign config can start only a file that someone has already put on disk under
the name `lx-plugin-*`. The side that loads foreign configs additionally pins the directory
through `LX_PLUGINS_DIR`.

**How the core learns the types.** The core starts each plugin from the list, and the plugin names its own types
in `MANIFEST`. One file may provide several types; there is still one process. Two plugins with the same type
are a start error. A plugin from the list whose types did not appear in the config is still started and
goes through the handshake: this way an error in the list is visible at once, not at first use.

```json
"lx": { "plugins": {
  "dir": "/opt/sing-box/plugins",
  "list": [ { "file": "lx-plugin-mieru",
              "sha256": "9f2c…e41a" } ]
} }
```

Type lookup order: built-in types → plugins. A plugin does not override a built-in type:
a name collision is a start error.

### Instance object

A plugin type is written in the same place as built-in ones:

```json
{
  "type": "mieru", "tag": "mieru-nl",
  "detour": "o-ru",                          ← core key
  "bind_interface": "wwan0",                 ← core key
  "server": "nl.example.com",                ← plugin keys
  "port_range": "2012-2022",
  "transport": "TCP",
  "username": "u", "password": "p"
}
```

- **Core keys** — `type`, `tag` and the connection keys, as in `direct` (`detour`, `bind_interface`,
  `routing_mark`, `connect_timeout`, `domain_resolver`, …). The core parses them, the plugin does not see them.
  Chains (the `detour` rewrite, [FEATURE 015](../015-CHAIN/FEATURE.md)) and everything
  else the core does with connections work through them.
- **Plugin keys** — everything else. The core passes them to the plugin as they are; the plugin validates them and
  answers with errors that carry the key path. The set of mieru keys above is an illustration; it belongs to the plugin.
- A plugin may refer to another core outbound by tag. Which keys are references, the plugin declares
  in the manifest; the core checks that the tag exists and takes the reference into account in the start order.

Two assumptions are not checked against the code (the PLAN of the first task checks them): that the core's option parser
allows a type of "connection keys + the rest as raw JSON" (today types are parsed strictly by
structure); that the `detour` rewrite by chains ([073 — CHAIN](../../TASKS/073-CHAIN/SPEC.md))
takes `detour` through the common connection-keys interface and therefore will pick up the plugin type.

## Inputs

- Config: `lx.plugins`, instance objects.
- `LX_PLUGINS_DIR`, `LX_PLUGINS`; the plugin directory and the files in it.
- Traffic from the router: connections and packets that routing sent to the instance.
- From the plugin: requests for connections, streams and packets to the router, status, logs.
- Core events: a network change, pause and wake-up ([FEATURE 008](../008-ENERGY/FEATURE.md)),
  a config reload.

## Outputs

- An ordinary outbound / endpoint / inbound for the whole core.
- Instance status by tag — a unary `GetPluginStatus(tag)`, like the WG and MASQUE statuses.
- The plugin's logs in the core log with the tag as a prefix.
- Counters sent by the plugin (bytes and errors on its connections to the server) — in the status.
- Clear start errors: no file, a directory outside `LX_PLUGINS_DIR`, a wrong checksum, a wrong plugin protocol
  version, the plugin rejected the options.

## Data flow

### Start

```
core                                              plugin
  │ reads the config: which types are unknown
  │ for each `lx.plugins.list` entry: checks the file's sha256
  │ creates a socket pair, starts the file ─────────►  (fd 3 = control channel)
  │ ◄──────────────────────────────────────────────── HELLO: protocol version, name, plugin version
  │ ◄──────────────────────────────────────────────── MANIFEST: types, kinds, networks, reference keys
  │ checks the version, registers the types
  │ parses the whole config
  │ CHECK(type, plugin keys) ──────────────────────►
  │ ◄──────────────────────────────────────────────── OK | errors with key paths
  │ CREATE(instance, tag, keys) ───────────────────►
  │ START ─────────────────────────────────────────►
  │ ◄──────────────────────────────────────────────── READY
  ▼ the core continues to start
```

The plugin starts before the config is parsed: the parser needs to know the type. So the config is read in two
passes: first only `lx.plugins` and the type names, then the full parse. `sing-box check` and the config check
in LxBox also start the plugin, but only up to `CHECK`.

### Outbound: a connection to a destination

```
 application ─► router ─► `mieru` instance (core)
                              │ NEW_CONN(destination, network, metadata) + client-side fd
                              ▼
                          plugin: "I need a stream to the mieru server"
                              │ DIAL(via its own detour | outbound by tag, server address)
                              ▼
               the core opens a connection via outbound / detour ─► network
                              │ DIAL_RESULT: stream fd to the server | error class
                              ▼
                          the plugin pumps data between the two fds by its own protocol
```

The plugin sees both sides as ordinary sockets. The core copies data between the real connection and
its end of the socket pair. For UDP the client-side fd is a datagram one, and each datagram has a short
header with the destination address: one UDP session goes to different addresses.

### Endpoint (L3 tunnel)

An endpoint receives traffic in two ways, as the WG endpoint does now: packets directly from the TUN and connections
from the router, when the traffic did not come from the TUN (for example, from `mixed`). Connections have to be turned into
L3 packets by a TCP/IP stack. Where that stack lives is a fork:

| | Stack in the plugin | Stack in the core |
|---|---|---|
| Across the boundary | TUN packets + connections (`NEW_CONN` with an fd) | packets only |
| Core | nothing of its own | its own stack in an adapter, more code behind the tag |
| Plugin | carries its own stack (for example gVisor — Apache-2.0) | simpler |
| Upstream 1.15 line | not affected | gVisor is gone; the core's stack is `tun.Go` of sing-tun, the adapter would stand on it |

The draft assumes "stack in the plugin": the core stays thinner and does not depend on which stack upstream uses.
A plugin without its own stack declares "packets only" in `MANIFEST`: then the core answers connections from the router to
this endpoint with an error, and traffic to it comes only from the TUN.

```
 TUN   ─► router ─► instance (core) ══ packet channel (batches) ══► plugin
 mixed ─► router ─► instance (core) ── NEW_CONN + fd ─────────────► plugin stack ─► packets
                                                                    │ encryption, frames
                           ┌── DIAL(via outbound / detour) ◄───────┤
                           ▼                                        │
         the core holds the connection to the server ─► network     │
                           frames ◄═══════ connection fd ══════════╯
```

### Inbound (server)

```
 network ─► core listener (address, port, TLS) ─► ACCEPT: connection fd ─► plugin
                                                                         │ handshake, decryption
            ┌────────────────────────────────────────────────────────────┤
            ▼ stream variant (proxy protocol)                             ▼ packet variant (VPN)
   ROUTE_CONN(destination, user) + fd                          plugin stack ─► ROUTE_CONN per
   ─► core router ─► rules ─► outbound                         stream ─► router ─► rules ─► outbound
```

The core listens. The core keys of an inbound type are the standard listener keys (`listen`, `listen_port`,
`tcp_fast_open`, `tcp_multi_path`, `udp_timeout`, …) and an optional standard `tls` block
for incoming TLS. The `tls` block is allowed only if the plugin declared it in `MANIFEST`: protocols with their own
TLS-like handshake do not take it. Multiplexing is the plugin's concern. The plugin receives connections
already accepted (and, with a `tls` block, already decrypted).
For the packet variant the same fork about the stack applies: in the plugin, each stream to the router goes through
`ROUTE_CONN` with its own fd; in the core, the plugin hands over packets and the core parses them itself. The choice is made by measurement.

## Channels and data transfer

| What | How | Why |
|---|---|---|
| Control | a socket pair, inherited at start (fd 3) | no path in the file system, a foreign process cannot connect |
| Stream (TCP-like) | a separate fd per stream | the OS does flow control, a slow stream does not slow the others |
| Datagrams of one connection to the server | a separate fd, datagram boundaries preserved | — |
| L3 packets | a packet channel per instance, batches | one write for many packets |

**Batches without a timer.** A write takes everything that is in the queue right now. If there is one packet in the queue,
it goes out at once, with no delay. Under load a batch builds up by itself from packets that were waiting anyway.
Batch-assembly timers are forbidden: they raise the ping.

**Handing over the real socket.** If the connection to the server goes through a plain `direct` with no wrappers,
the core hands the plugin the socket itself — already with `bind_interface`, `routing_mark` and `protect()` on Android.
One boundary remains instead of two, and OS offload works. If there is something on the path that touches the bytes
(`impair`, a proxy protocol, the core's TLS, a chain hop), the socket is not handed over: the plugin would bypass
the wrapper, and it would silently stop working.

**fd budget.** A separate fd per stream is +2 fds in the core and +1 in the plugin per connection. On routers
the open-files limit is raised at start (`lxd`, an init script) and checked under load.
If it runs out, the fallback is multiplexing streams in one channel with windows; it is
more complex.

**Shared memory** is a possible replacement for the packet channel if measurement shows that batches are too few: both
processes map one piece of memory with a ring of cells and wake each other only when the ring was
empty. The plugin protocol does not change because of this.

**Windows.** An fd is passed by duplicating the handle into the plugin process; the control channel is AF_UNIX or
a pair of anonymous pipes. Details are in the PLAN.

## Plugin protocol messages

The table gives the meaning of the messages; the format is described below it.

| Direction | Message | Meaning |
|---|---|---|
| P → C | `HELLO` | protocol version, plugin name and version |
| P → C | `MANIFEST` | types, kinds, TCP/UDP support, which keys are references to an outbound |
| C → P | `CHECK` / `CREATE` / `START` / `CLOSE` | instance lifecycle |
| C → P | `NEW_CONN` | a new connection into the instance, with an fd and metadata (destination, network, inbound, user) |
| P → C | `DIAL` → `DIAL_RESULT` | open a connection via its own `detour` or an outbound by tag; an fd or an error class |
| C → P | `ACCEPT` | an accepted connection of the inbound listener |
| P → C | `ROUTE_CONN` / `ROUTE_PACKET_CONN` | hand a stream or a UDP session to the core router |
| P → C | `RESOLVE` → reply | DNS through the core's DNS |
| P → C | `STATUS` | instance state and counters |
| P → C | `LOG` | level, text |
| C → P | `NETWORK_CHANGED`, `PAUSE`, `RESUME` | network and power-saving events |
| both | `PING` / `PONG` | a check that the other side is alive |

Error classes are a closed list that the pool and `urltest` understand: timeout, refused, unreachable,
authorization refused, protocol error, plugin unavailable.

The format of control-channel messages is protobuf with a length prefix: the project already has its own protobuf
pipeline, and plugin authors have protobuf in any language. Data channels have no protobuf, as in the table
of channels.

**Protocol version** — `major.minor` in `HELLO`. The core accepts a plugin with the same `major`; `minor`
grows when messages and capabilities are added, and the plugin and the core use the intersection of capabilities
from `HELLO`/`MANIFEST`. A `major` change is an incompatible change; the core names both versions in the error. The SDK for plugin authors is a separate repository
under a permissive license, with no sing-box or sing code: a plugin does not need to import anything from the core.

## Rules and guarantees

### Plugin states

```
           start                HELLO + MANIFEST         all START ok
  none ───────────► starting ─────────────────► ready ────────────────► running
                     │ no HELLO in 5 s /        ▲                      │ process died /
                     │ wrong version /          │ CREATE of all         │ no PONG for 10 s /
                     │ options rejected         │ instances again       │ bad message
                     ▼                          │                      ▼
              core start error          restart ◄──────────────── crashed
              (fail-fast)              after 1, 2, 4 … 30 s
```

1. **The first start is fail-fast.** No file, a directory outside `LX_PLUGINS_DIR`, a wrong checksum, no `HELLO`
   in 5 s, a wrong protocol version, options rejected — the core does not start, and the error names the tag and
   the reason.
2. **A crash after start does not bring down the core.** The plugin's instances immediately answer new connections
   with an error of the "plugin unavailable" class, and open connections are closed. Groups, `urltest` and the pool
   move to other nodes by their usual rules.
3. **Restart** with delays of 1, 2, 4 … 30 s; the counter resets after 60 s without crashes. After a
   restart the core creates all instances again with the same options. Session state inside the
   plugin is lost. With `restart: never`, the instances stay in the "plugin unavailable" state.
4. **Stop:** `CLOSE` to all instances, 2 s to exit, then a forced kill.
5. **A plugin does not outlive the core.** If the control channel is closed, the plugin must exit. If the core is killed
   and had no time to say anything, the OS closes the channel.
6. **Config reload:** instances are recreated; the process is reused if the file and its
   checksum did not change.
7. **The core validates every message** (lengths, bounds, known ids). A violation is a disconnect from the
   plugin, as on a crash.
8. **Connection counters** for the user (the launcher, LxBox, Clash API) are counted by the core itself, on the
   router side; the plugin cannot fake or lose them. Counters of connections to the server, when the
   real socket is handed over, come from the plugin's `STATUS`.
9. **Trust:** the plugin runs with the core's rights. It is code that the user put into the plugin
   directory; the core does not isolate it. `sha256` protects against file substitution.

Rules 2, 3 and 6 are stateful logic: ALGORITHM.md is written before the code ([SPECS/README §3a](../../README.md)).

### Integration with the rest of the core

| Mechanism | What happens |
|---|---|
| Groups, `urltest`, the pool, pool self-healing | the instance is an ordinary outbound; dial errors arrive as classes |
| Chains ([FEATURE 015](../015-CHAIN/FEATURE.md)) | `detour` is a core key; the chain rewrite acts on it as on any node (an assumption, see above) |
| `impair` ([FEATURE 020](../020-IMPAIR/FEATURE.md)) | the plugin goes through `impair` by tag; the real socket is not handed over in this case |
| Power saving ([FEATURE 008](../008-ENERGY/FEATURE.md)) | `PAUSE` / `RESUME` to the plugin |
| Observability ([FEATURE 006](../006-OBSERVABILITY/FEATURE.md)) | `GetPluginStatus(tag)`, logs with the tag as a prefix |
| Android (LxBox) | see [Android](#android) |
| Routers | static plugin binaries in the plugin directory; `lxd` or an init script sets `LX_PLUGINS_DIR` and raises the fd limit |

## Android

On Android, plugins are compiled into the app's APK. The set of plugins is fixed when the APK is built:
the user does not put files anywhere, and does not need a directory or environment variables. `LX_PLUGINS_DIR` and `lx.plugins.dir` do not apply on Android: the directory is the one where the APK put
the plugins. The `lx.plugins.list` entries with `file` and `sha256` are required here too; the app writes them when
building the APK, not the user.

The plugin protocol is the same as on desktop and routers: a plugin is built as a separate
program and packed into the APK. The app knows its plugins and tells the core where they are and
which types they provide. The core holds the sockets, and `protect()` is already done.

To check with a spike before the first task: starting a program from the APK on the target Android versions and the survival
of the child process (the Android 12+ limits on child processes). If it does not pass, on Android there is
a second loader inside the core process with the same messages (see [Boundaries](#boundaries)).

## Test plugin `plugtest`

To test the mechanism, a protocol without complexity of its own is needed. The repository will have a stub plugin
`plugtest` — a separate program, with stands in `lx-test/`. It provides three types:

| Type | Kind | What it does |
|---|---|---|
| `plugtest` | `outbound` | opens through the core a stream to its server, sends the destination as the first frame, then pumps bytes |
| `plugtest` | `inbound` | accepts a stream, reads the destination, hands the stream to the router through `ROUTE_CONN` |
| `plugtest-l3` | `endpoint` | wraps L3 packets from the TUN into frames over one connection to the `plugtest` server; in `MANIFEST` — "packets only", no stack of its own. The server side for it and the check of the stack in the plugin — the second task |

The `plugtest` wire format has no encryption and no handshake:

```
stream:     [2 bytes length][destination: "tcp|udp host:port"]  then bytes as they are
datagram:   [2 bytes length][destination]  [2 bytes length][data]   — for each datagram
L3 frame:   [2 bytes length][IP packet]
```

The stub's knobs exist to test the lifecycle rules, not the protocol:

| Key | What it does |
|---|---|
| `crash_after` | the plugin process crashes after N connections or N seconds |
| `hang_after` | the plugin stops answering `PING` |
| `reject_options` | `CHECK` answers with an error on the given key |
| `dial_error` | `DIAL` to the server answers with the given error class |
| `bad_message` | the plugin sends a broken message |
| `delay` | a delay in answering `HELLO` / `READY` |

The stand is a loopback in one config: `mixed` → `plugtest` (outbound) → `plugtest` (inbound) →
`direct` → a local echo server. The same stand with `impair` in `detour` checks that the real socket
is not handed over, and with a chain it checks that the `detour` rewrite picks up the plugin type.

## Cost in the fork

An estimate for the test in [§3.1 of the CONSTITUTION](../../CONSTITUTION.md) (a3):

- Insertions into upstream files: registering plugin types in `include/registry.go` (one per
  registry behind a `// lx:` marker) and an early plugin start before the config is parsed, in the places where the config is
  read (CLI, libbox, `lxd`). The exact list is in the PLAN of the first task.
- `GetPluginStatus` — per §3.6 (a few lines in the `.proto` and regeneration).
- The rest is new packages behind the `with_lx_plugin` tag.
- An alternative for comparison: each requested protocol (mieru and the next ones) as a separate feature in
  the core with its own merge zone and dependencies.

## Boundaries

- A plugin gets no access to the core's internals (router, cache, memory) — only the messages from the table.
- Built-in types are not overridden.
- A plugin does not open network sockets itself. Technically nothing prevents it, but then the loop through the TUN,
  chains, `protect()` and the mark are its own concern; the core does not support that.
- Loading a plugin into the core process (Go `plugin`, a dll) is out of scope. If it is needed, it is a second
  loader with the same messages.
- Plugin isolation (a sandbox, a separate user) is out of scope.
- iOS is out of scope.

## Draft decisions

Accepted in the draft without a separate discussion (2026-11-26); to be reviewed at the feature review.

1. **The TCP/IP stack for the endpoint and the packet inbound is in the plugin.** The core stays thinner and does not depend
   on which stack upstream uses (on 1.15 it is `tun.Go` of sing-tun instead of gVisor). A stack in the core is a future option if a measurement on a server shows
   that stream-per-fd through `ROUTE_CONN` is expensive.
2. **Every plugin is listed in `lx.plugins.list` with required `file` and `sha256`** (the owner's
   decision 2026-11-26). The directory is not scanned; the plugin names its types itself in `MANIFEST`.
3. **Control is by environment variables and the config** (`LX_PLUGINS_DIR`, `LX_PLUGINS`, `lx.plugins`).
   The feature needs no separate settings in the launcher and LxBox; it is enough for them to set a variable when
   starting the core.
4. **The control channel format is protobuf with a length prefix.**
5. **Android — plugins are compiled into the APK**, the set is fixed at build time, the user does not put files
   anywhere. A separate APK plugin is out of
   the first version.
6. **The protocol version is `major.minor`**, compatibility by `major`, capabilities by intersection.
7. **The inbound listener keys are the core's standard listener keys** + a `tls` block when the
   plugin allows it.
8. **The language is English, with a Russian copy**, like the rest of `SPECS/` (owner decision 2026-12-10).

## Tasks of the feature

There are no tasks. The first one is opened after the owner's decision on the test of
[§3.1 of the CONSTITUTION](../../CONSTITUTION.md#31-scope).
