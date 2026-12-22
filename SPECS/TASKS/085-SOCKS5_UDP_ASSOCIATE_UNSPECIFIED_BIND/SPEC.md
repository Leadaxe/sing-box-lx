# SPEC: 085 — SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a defect of the sing library (upstream): the SOCKS5 client after UDP ASSOCIATE dials the relay at BND.ADDR from the reply as is; with `0.0.0.0`/`::` the datagrams go to the local system |
| Status | C (complete) — released in `v1.14.0-lx.39`. Red/green on a recording dialer, a guard on the upstream `socks.Client`, the contract "the relay is dialed through the passed dialer", a live round-trip through `NewOutbound`, `-race`. Checked on the reporter's nodes (§3.1): the node he has selected has BND `0.0.0.0`, and the fix applies to it; the rest of the complaint is server-side (this node's UDP relay answers no one). The TUN → socks UDP path confirmed on an AVD by STUN. Status D is not set: end-to-end success cannot be observed on a node with `0.0.0.0`, the relay is dead. Removed 2026-12-14 ([`d5b7200f0`](https://github.com/Leadaxe/sing-box-lx/commit/d5b7200f0eb148c8f95fcbd407c0fdff77c36e98)): upstream does the same itself since the sync of 2026-12-13, see §6 |
| Related | a report by Cultsonfire (Telegram, 2026-09-14, LxBox 2.23.1, core `lx.34`), passed on by the LxBox session together with a dump; sing `protocol/socks/client.go:161-167`; Xray `proxy/socks/client.go:97-100` |

Before the fix, after UDP ASSOCIATE the sing client dialed the UDP relay at exactly the address
from the server's reply. If the server replied `0.0.0.0:port`/`[::]:port` ("the
same host"), TCP through the node worked and UDP silently did not: for Go an
unspecified host means the local system, and every datagram went to `127.0.0.1`.
Xray substitutes the proxy's address in this case. The fix is the same
substitution in our layer: a dialer wrapper that sing receives in
`socks.NewClient`; no sing fork and no copy of its code.

The fix does not close the reporter's complaint entirely: the node he has
selected replies `0.0.0.0`, but its UDP relay answers no one on any address,
including the Xray rule. That is the server side (§1.3).

Build tag: none (the base socks outbound). Scope: client + core, all
platforms. The defect is in all releases before `lx.39`: `lx.34` has sing v0.9.0, `lx.38`
has v0.9.3 — the client code is identical.

---

## Contents

- [1. Problem](#1-problem)
- [2. Solution](#2-solution)
- [3. Verification](#3-verification)
- [4. Limits](#4-limits)
- [5. Removal condition](#5-removal-condition)
- [6. Closed upstream](#6-closed-upstream)

## 1. Problem

### 1.1 Symptom

LxBox 2.23.1 on the core `1.14.0-lx.34`, `socks` nodes (version 5, without
`udp_over_tcp`): TCP connections work, UDP does not, no errors in the log. The reporter
says that in v2rayNG (Xray) UDP through his proxy works. In the config from the dump
all 12 socks nodes go through a `detour` to WARP (MASQUE) and are assembled into a
`urltest` → `selector` group, which chooses the active node.

### 1.2 Root: the relay is dialed at BND.ADDR as is

`github.com/sagernet/sing` v0.9.3, `protocol/socks/client.go:151-167`
(the Version5 branch of `Client.DialContext`), the same code in v0.9.0 (core `lx.34`) and in
the upstream branch `dev` (the last commit on the file 2026-08-21, "Fix socks client
handshake timeout" — no normalization):

```go
response, err = ClientHandshake5(tcpConn, command, address, c.username, c.password)
...
udpConn, err = c.dialer.DialContext(ctx, N.NetworkUDP, response.Bind)   // ← as is
return NewAssociatePacketConn(udpConn, address, tcpConn), nil
```

`response.Bind` is BND.ADDR/BND.PORT from the server's reply. By RFC 1928 this
is the address of the relay, but many implementations (servers behind NAT, home
routers, public proxies) return `0.0.0.0` or `::` meaning "the same host as the
control connection". The datagrams are lost silently for two reasons:

- **Go sends this to the local system.** The `net.Dial` documentation: "if the
  host is empty or a literal unspecified IP address, as in ":80", "0.0.0.0:80"
  or "[::]:80" for TCP and UDP … the local system is assumed". Checked on a Mac
  (Darwin 25.3, go1.25.12): `net.Dial("udp", "0.0.0.0:9")` gives
  `remote=127.0.0.1:9`, `"[::]:9"` — `remote=[::1]:9`. The core's dialer
  (`common/dialer/default.go:276-281`) for UDP by IP calls the plain
  `net.Dialer.DialContext(ctx, "udp", address.String())` — the same; under
  `detour` the address `0.0.0.0:port` goes off to the detour leg and vanishes
  there.
- **There is no error.** The handshake succeeds, the UDP socket is "connected", `WriteTo` returns
  success, the reply never comes. From outside this looks like dead UDP with
  live TCP.

Xray (`proxy/socks/client.go`, `main` as of 2026-09-14, lines 97-100 and 117-119)
substitutes the proxy's address explicitly:

```go
if udpRequest.Address == net.AnyIP || udpRequest.Address == net.AnyIPv6 {
	udpRequest.Address = dest.Address
}
udpConn, err := dialer.Dial(ctx, udpRequest.Destination())
```

Xray has no port 0 check. In the UDP ASSOCIATE request itself Xray writes
DST `0.0.0.0:0` (`proxy/socks/protocol.go`, `ClientHandshake`) — like sing for
IPv4 targets; sing for domain targets writes `[::]:0`.

### 1.3 The reporter's nodes: two layers

All 12 socks nodes from the dump were checked with a UDP ASSOCIATE handshake and UDP requests
(DNS 1.1.1.1:53, NTP 216.239.35.0:123, STUN) from two independent exits to the
internet: a Mac through a physical interface bypassing the launcher's TUN (the external IP for TCP and
UDP is the same — the "UDP only from the TCP client's IP" filter does not distort the result) and an AVD.
The nodes' addresses are not given in the spec — they are other people's proxies from a user's
dump.

| Nodes | BND.ADDR in the reply | UDP through the relay |
|---|---|---|
| 2 × DigitalOcean | the server's public IP | works (STUN mapped = the node's IP) |
| 2 × Taiwanese | `0.0.0.0:<port>` | silent |
| 1 × Taiwanese | private `192.168.x.x:<port>` | silent |
| 2 × Taiwanese | a public IP (its own or another) | silent |
| 5 × Taiwanese | — (TCP is reset / unavailable) | — |

The silent relays were checked with three forms of DST in the request (`0.0.0.0:0`;
`0.0.0.0:<udp-port>` per RFC; `<external IP>:<udp-port>`) and three address candidates
(BND as is; the server's IP + the port from BND; the server's own IP:port) — there is no
reply in any variant. DST `[::]:0` is accepted by all live nodes.

In the dump's `debug_log` at the moment of capture the selected node has BND `0.0.0.0`. Hence two layers
of the complaint:

1. **Client (this SPEC).** Before `lx.39` the relay was dialed into the local system —
   UDP could not leave at all. The fix substitutes the server's address, like Xray.
2. **Server (outside the core).** The UDP relay of the selected node answers no one, including
   at the address that Xray substitutes. `urltest` selects a node by
   TCP latency and does not check UDP, so such a node can become active.
   On the DigitalOcean nodes UDP works even before the fix.

## 2. Solution

The Xray rule in our layer (`protocol/socks/udp_associate_lx.go`, a new file),
without a copy of sing code: sing itself does the handshake and itself dials the relay through the
dialer passed into `socks.NewClient` — `c.dialer.DialContext(ctx, "udp",
response.Bind)` (`client.go:162`). The only UDP dial through this dialer is the
association relay, so a wrapper over the dialer is enough:

- `relayDialer` (`N.Dialer`): a UDP dial goes through `relayAddress`, everything
  else (TCP to the server for CONNECT/BIND/UDP ASSOCIATE, `ListenPacket`,
  `Upstream()`) is passed to the underlying dialer as is. The handshake, cancellation by
  `ctx`, timeouts stay in sing and change together with it.
- `relayAddress(bind, serverAddr)`:
  - a concrete IP or domain in BND.ADDR — as is;
  - unspecified (`0.0.0.0`, `::`) or empty — the server's address from the config
    (IP or domain) with the port from the reply;
  - port 0 — the error `socks5: udp associate: server replied with relay port
    0`; there can be no relay on port 0, and a handshake error is visible in the
    log.
- The address is taken from the config, not from `RemoteAddr()` of the control connection:
  under `detour` the remote address is the peer of the detour leg (a
  vless/socks/http server), not the SOCKS server. The domain from the config is resolved by the same
  dialer that raised the control connection (`dialer.New(ctx, …,
  ServerIsDomain())` wraps it in a resolve dialer), and the detour leg gets a
  plain UDP dial by domain. Xray does the same (`dest.Address`).

The seam in the upstream `protocol/socks/outbound.go` is one block `// lx:begin
socks-udp-bind … // lx:end socks-udp-bind` in `NewOutbound`, +5 lines: for
`Version5` `outboundDialer` is replaced with `newRelayDialer(…)` before
`socks.NewClient` is created; not one upstream line changes. For `Version4`/`4a`
the wrapper is not installed — sing itself rejects UDP there. `udp_over_tcp`
goes over TCP through the same client, the wrapper does not change it.

A sing fork is not created: for five lines it would cost a sync on every bump of
the whole core's base. A copy of the client branch was rejected for the same
reason: upstream edits the handshake (2026-08-21: cancellation by `ctx`), and
the copy would diverge silently.

## 3. Verification

**`protocol/socks/udp_associate_lx_test.go`** (package `socks` of the core):

- `TestLxRelayAddress` — a table of the §2 rules (v4/v6 unspecified → a server IP and
  a domain server, an empty bind, a concrete IP and domain unchanged, port 0 — an
  error).
- `TestLxUpstreamSocksClientDialsUnspecifiedBind` — the removal-condition guard:
  on a recording dialer the upstream `socks.Client` dials `0.0.0.0:2000` as is
  through the passed dialer. It fails when sing starts normalizing
  BND.ADDR itself (§5).
- `TestLxRelayDialerNormalisesBind` — the contract with sing: `socks.Client`
  on top of `relayDialer` dials the relay at the server's address with the port from the reply
  (an IP server, a domain server, v4 and v6 unspecified), a concrete and a domain
  BND.ADDR are not touched, the TCP dial to the server is unchanged, the result is
  `*socks.AssociatePacketConn`. It fails if sing starts dialing the relay bypassing the
  passed dialer — then the fix has stopped working.
- `TestLxRelayDialerRejectsRelayPortZero` — port 0: an error, no UDP dial is
  made.
- `TestLxNewOutboundUDPThroughUnspecifiedBind` — the seam on a live wire: the
  core's `NewOutbound`, a fake socks5 server on `127.0.0.1` replies `[::]:port`,
  `0.0.0.0:port` and its address `127.0.0.1`; the datagram reaches the UDP relay
  and the reply returns with the target's address; for `version: 4` the wrapper
  is not installed — the previous sing error `udp unsupported`.

The red/green discriminator is a recording dialer, not a live stand: on macOS and
Linux a dial to `0.0.0.0:port` goes to loopback, and a relay on `127.0.0.1`
would have received the datagram even on the old code. The variant `[::]:port` with a server on
`127.0.0.1` is red live too (the old code dials `[::1]:port`).

`go test -race -count=1 ./protocol/socks/` — green; `go vet` and `go build`
of the package under the full `LX_TAGS`, `gofmt -l` on the lx files — clean; a build without tags
(all packages except the ignored gomobile directory `build/`) and
`make -f Makefile.lx lx-build` with the full `LX_TAGS` — clean; CI `lx-ci` and
`lx-release` for `v1.14.0-lx.39` — green.

### 3.1 Field check

- **The reporter's nodes** — §1.3: the selected node has BND `0.0.0.0`, the fix applies;
  end-to-end UDP on it is not observable, because the server's relay is dead.
- **A node with a public IP in BND (DigitalOcean), a Mac, bypassing the
  launcher's TUN:** UDP works on the raw wire, through `socks.Client` (the
  pre-fix path), through `NewOutbound` (the `lx.39` path) and through the full
  core `sing-box run` socks inbound → router → socks outbound on `lx.36` and on
  the build with the fix — the fix breaks nothing on working nodes.
- **The same node, an AVD, LxBox 2.23.2, through TUN:** UDP from the emulator's shell under VPN
  goes through the node — STUN to `stun.l.google.com` returns a mapped address equal to the
  node's IP. The path app → TUN → core → socks UDP ASSOCIATE → relay and back
  is working; the socket's loop protection through VPN is common to TCP and UDP
  (`common/dialer/default.go`, `ProtectFunc` in the common dialer's Control).
- **Not checked:** socks UDP through a `detour` to WARP (MASQUE) — the reporter has it
  on all nodes, there was no `detour` in the runs. The runs on other people's nodes from the
  dump were stopped by the owner; a check is possible on one's own socks5 server with
  the same `detour`.

### 3.2 For clients

LxBox and the launcher need to do nothing: a core fix, the config does not change.
The questions to the reporter (which node was set in v2rayNG and whether there was a WARP `detour` there;
whether UDP works in LxBox with a manual selection of a DigitalOcean node) were passed through
the LxBox session.

## 4. Limits

- Client only and only `version: 5`. The server side (inbound) replies with
  the address of its UDP listener and is not touched.
- `udp_over_tcp` is not affected: UoT goes over TCP through the same `socks.Client`.
- Loopback and private addresses in BND.ADDR (`127.0.0.1`, `10.x`, `192.168.x`)
  are not rewritten — like Xray. Extending the rule would not help: the
  reporter's node with a private BND is silent on its public IP with the port
  from the reply too.
- A dead UDP relay of the server is not cured by the client. `urltest` selects nodes by
  TCP latency and does not check UDP fitness — upstream behavior, not this
  defect.
- A domain server with several A records: TCP and UDP are resolved by the same
  dialer and in the same order, but there is no guarantee of "the same IP" — like Xray.
- A sing fork is not created; `common/dialer` is not touched.

## 5. Removal condition

**Met 2026-12-13, removed 2026-12-14** (§6): sing normalises `response.Bind` in
`Client.DialContext` itself. The seam, `udp_associate_lx.go`, the guard
`TestLxUpstreamSocksClientDialsUnspecifiedBind` and
`TestLxRelayDialerNormalisesBind` are gone;
`TestLxNewOutboundUDPThroughUnspecifiedBind` stays and now checks upstream code.
The text below is the condition as it was set.

The fix lives in a new file and in one seam `socks-udp-bind` of the upstream
`protocol/socks/outbound.go` (a file upstream rarely touches). It is removed when
sing starts normalizing `response.Bind` in `Client.DialContext` itself — then
on the sing bump the guard `TestLxUpstreamSocksClientDialsUnspecifiedBind` fails;
after that remove the seam, `udp_associate_lx.go` and its tests entirely.

**What to watch on every sing bump** — the contract that the wrapper rests on:
the relay is dialed through the dialer passed into `socks.NewClient`, with the
raw BND.ADDR (`protocol/socks/client.go:162`). If sing starts dialing the relay
differently (its own `net.Dial`, `ListenPacket` instead of `DialContext`), the
wrapper stops seeing this dial and the fix falls off silently — this is caught
by `TestLxRelayDialerNormalisesBind` ("exactly one UDP dial through the dialer,
at the server's address"). On a merge of `outbound.go` check that the seam is in
place: a counter-edit of upstream in `NewOutbound` would bring back the bare
dialer silently, and `TestLxNewOutboundUDPThroughUnspecifiedBind` (the
`[::]:port` variant) will catch it.

## 6. Closed upstream

| What | Commit | Date |
|------|--------|------|
| Our fix | [`0a8866cb4`](https://github.com/Leadaxe/sing-box-lx/commit/0a8866cb4e0e30cc36506c235ca4f29be0696422) | 2026-09-14, released in `v1.14.0-lx.39` |
| Upstream fix, in the sing library | [`d8ca16fe2`](https://github.com/SagerNet/sing/commit/d8ca16fe28c6f52beed3007e86fa6589af4419f6) SagerNet/sing, "socks: Fix UDP relaying with unspecified bind addresses" | 2026-12-13 |
| Its bump in sing-box (`go.mod` only) | [`4226bb92c`](https://github.com/SagerNet/sing-box/commit/4226bb92c3619ed7b0a877683c01a7a516dfe020) "Fix SOCKS5 UDP relay addresses and HTTP connection cleanup" | 2026-12-13 |
| Our guard skipped after the sync | [`6bc4abd9a`](https://github.com/Leadaxe/sing-box-lx/commit/6bc4abd9a25c15ee564c0c89504579c6a16ff986) | 2026-12-13 |
| Our fix removed | [`d5b7200f0`](https://github.com/Leadaxe/sing-box-lx/commit/d5b7200f0eb148c8f95fcbd407c0fdff77c36e98) | 2026-12-14 |

**Verdict: done differently, with the same effect.** Upstream added four
lines to `Client.DialContext` of sing: when `response.Bind.Addr` is
unspecified, the address and domain are taken from the server address of the
client, the place §5 named. Ours was a dialer wrapper in sing-box; no line of
it is in upstream. The rule itself (the server address with the port from the
reply) is the one of Xray (`proxy/socks/client.go:97-100`) that we followed.
The upstream commit has a one-line message, no `Co-authored-by`, no issue or
pull request; nothing shows it was taken from us.

The server address is the same as ours: sing-box hands `socks.NewClient` the
server from the config (`options.ServerOptions.Build()`). Differences:

- port 0 in the reply is no longer an error: upstream dials the relay at
  port 0;
- a reply with neither an IP nor a domain in BND.ADDR is dialed as is
  (`IsUnspecified` is false for an empty address); we put the server there.
