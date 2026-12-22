# SPEC: 157 — DNS_MULTIPLEXER_WRITE_LOCK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) (removal condition)

| Field | Value |
|------|----------|
| Type | B (bug) — streaming DNS through a proxy is written to one connection from many goroutines without synchronization, on both sides of the tunnel: the client `queryMultiplexer` of the `tcp` DNS transport and the server `HandleStreamDNSRequest` (`hijack-dns`, the `dns` outbound, `resolved`). The VLESS and sing-mux proxy connections write their header with the first `Write` under a bare `bool`, and the DNS stream breaks |
| Status | C (complete) — released in `v1.14.4-lx.36`, the patch has been removed since `v1.14.4-lx.37`. 2026-11-17: the client half (`dns/transport/multiplexer.go`); 2026-11-18: the server half (`protocol/dns/stream_write_lock_lx.go` and three callers). Units red before the fix and green after; in the field the client half did not remove `short read` (§4), the server half was not checked on exit nodes. The patch was removed by sync [166](../051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26): upstream `3d071e6e4` serializes the write in `queryMultiplexer` and in streaming DNS responses (`NewDNSConnection`); `stream_write_lock_lx.go` is deleted, the fixes below describe the removed code. The guard tests (`multiplexer_write_lock_lx_test.go`, `handle_write_lock_lx_test.go`, `route/dns_stream_write_lock_lx_test.go`, `service/resolved/stream_write_lock_lx_test.go`) stay and pass on the upstream code |
| Branch | `lx-spec157-dns-multiplexer-write-lock` → `lx` |
| Build tag | — (core: `dns/transport`, `protocol/dns`, `route`, `service/resolved`) |
| Source | [issue #77](https://github.com/Leadaxe/sing-box-lx/issues/77): an OpenWrt router (the same as in #53), `v1.14.3-lx.23`; DNS server `tcp` 8.8.4.4 with `detour` to a `urltest` group of four nodes (vless + reality with vision, vless + reality over an HTTP transport, two shadowsocks + shadowtls with h2mux); exit nodes — sing-box 1.14.x with `hijack-dns`; in 1.5 h — 210 lines of `router: process DNS packet: dns: short read` in bursts of up to 82 per second |
| Related | [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md) (the same `ConnPool`/`ExchangeAsync`), [077](../077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md) (a DNS transport with `detour` through a proxy node) |

A `tcp` DNS server with a `detour` through a proxy loses queries in bursts: in the log — series of
`dns: short read` within one second; for the user a site opens after about five seconds,
when the OS or the browser repeats the DNS query.

## Contents

- [1. Cause](#1-cause)
- [2. Fix](#2-fix)
- [3. Removal condition](#3-removal-condition)
- [4. Verification](#4-verification)
- [5. Files](#5-files)

## 1. Cause

The same race on both sides of the tunnel. What the two halves share: proxy connections
append the protocol header to the first `Write`, and the "header already
written" flag is a plain `bool` without synchronization. Bare TCP survives
parallel `Write`s (`net.TCPConn` holds its own lock), so upstream tests on
`net.Dial` do not see the bug.

### 1.1. Client: queries

`dns/transport/multiplexer.go`, `queryMultiplexer.exchangeAsync`: a query is written to the
shared connection (`options.write` → `WriteMessage` → one `conn.Write`) without a lock.
Many goroutines write at once: `ConnPool.AcquireShared` hands a just-opened
connection to all waiters at the same time, and on top of that our `dispatch` starts
`exchangeAsync` in a separate goroutine. Reading is serialized — a single
`recvLoop` does it.

The client's "early" connections:

- `sing-vmess/vless.(*Conn).Write` — `if !c.requestWritten { WriteRequest(...) }`
  (`protocol/vless/outbound.go` dials through `DialEarlyConn`);
- `sing-mux.(*clientConn).Write` — the same with the `StreamRequest` header
  (all outbounds with `multiplex`);
- `shadowsocks` without mux dials through `method.DialEarlyConn`.

On a fresh connection the request header goes twice, the proxy server strips the
first, and the second it hands to the DNS server as data. The server closes such a stream;
the client sees `EOF`, which is not logged at error level (`E.IsClosedOrCanceled`) — this
half is not visible in the log.

### 1.2. Server: responses — the source of `short read`

`protocol/dns/handle.go`, `HandleStreamDNSRequest`: each response is written by its own
goroutine — `go writeStreamResponse(conn, response)` — without a lock. Server-side proxy
connections append their own header to the first response:

- `sing-vmess/vless.(*serverConn).Write` — `if !c.responseWritten`, the header
  `00 00` (version and addons length);
- `sing-mux.(*serverConn).Write` — the same, a status byte `00`.

Neither implements `HandshakeSuccess`, so
`N.ReportConnHandshakeSuccess` in `hijackDNSStream` does not write the header in advance.
When several responses are ready on a fresh connection at once, the header
goes twice. The client strips the first, and the extra `00 00` (for mux — `00` plus
the high byte of the length) it reads as a length prefix of 0, and `ReadMessage`
(`dns/transport/tcp.go`) returns `mDNS.ErrShortRead`. This line is
visible in the router's log.

Why in bursts. One broken connection drops all the queries waiting on it
at once (`recvLoop` → `Invalidate` → `completeConnDone`); the first-attempt queries
are quietly restarted, the log gets the connection's creator and the retries that failed
on the next fresh connection. 190 lines in one second is one or two broken
connections, not 190 breakages. The trigger is a burst of parallel queries on a fresh
connection: in the field the burst came right after a laptop woke up.

`vless` with `flow: xtls-rprx-vision` is not affected: `VisionConn.Write` holds its own
`writeAccess`, and the first `Write` of the underlying connection goes under it.

## 2. Fix

### 2.1. Client

`dns/transport/multiplexer.go`, two places with the `// lx: SPEC 157` marker:

- in `multiplexConn` — a field `writeAccess sync.Mutex`;
- in `exchangeAsync` — `options.write` under this lock.

```go
conn.writeAccess.Lock()
writeErr := m.options.write(conn, message, queryId)
conn.writeAccess.Unlock()
```

### 2.2. Server

`protocol/dns/stream_write_lock_lx.go` (a new file, `handle.go` is untouched): a wrapper
`serialWriteConn` (`NewSerialWriteConn`) with `Write` under its own lock. Callers
wrap the connection once per stream, before the
`HandleStreamDNSRequest` loop (`// lx: SPEC 157`):

- `route/dns.go`, `hijackDNSStream` — after `ReportConnHandshakeSuccess`;
- `protocol/dns/outbound.go`, `Outbound.NewConnection`;
- `service/resolved/service.go`, `Service.NewConnection`.

Reading, deadlines and closing go through the original connection, the wrapper touches only
`Write`. The signature of `HandleStreamDNSRequest` does not change.

### 2.3. What does not change, and the cost

- **Reading.** `recvLoop` is still one per connection and takes no lock; on the
  server one loop reads the queries.
- **Pipelining.** Queries and responses still go into one connection without
  waiting; only the write is serialized, and it is one `conn.Write` per message.
- **`exchangeSingle` and the reuse probe** write from one goroutine into their own connection —
  they need no lock, their code is untouched.
- **A write error** is handled as before.

The cost: a write stuck on a slow proxy delays the next writes into the same
connection. Before, they would have stood the same way inside the underlying connection's `conn.Write`,
only interleaved. No other locks are taken under this one, `Close` and `Invalidate` do not touch it —
no deadlock.

The root on the library side (`requestWritten`/`responseWritten` without synchronization
in sing-vmess and sing-mux) is not touched: they violate the `net.Conn` contract, but
we do not create fork submodules for it, and fixing it at the consumer that writes
concurrently is cheaper.

The server half works where the core answers DNS through a proxy — that is,
on exit nodes. It helps the router from #77 only once the nodes are updated;
the client half is needed by the router itself.

## 3. Removal condition

Each half separately:

- **client:** upstream sing-box serializes the write in `queryMultiplexer` itself (a lock,
  a write queue, a single writing goroutine) **or** the multiplexer stops writing into
  one connection from several goroutines;
- **server:** upstream serializes the response write in `HandleStreamDNSRequest` (or
  writes them from one goroutine) **or** sing-vmess and sing-mux make the first `Write`
  thread-safe.

On a merge: a conflict in `multiplexConn`, `exchangeAsync` or the callers' loops = check
against §2. The tests of §4 guard the lock in `exchangeAsync`, the wrapper and each of the
three call sites: a `NewSerialWriteConn` line lost on a merge fails the test of
its package.

## 4. Verification

- `dns/transport/multiplexer_write_lock_lx_test.go` (client) — a real
  VLESS client and server from `sing-vmess` and an h2mux client and server from `sing-mux` in
  process, behind them a pipelining TCP DNS server on 127.0.0.1; 20 rounds on a
  new `queryMultiplexer` with the real `WriteMessage`/`ReadMessage`, 16
  parallel queries in each:
  - `TestLxMultiplexerConcurrentWritesOnVLESSConn`: before the fix 238–267 of 320
    queries fail, the server sees 16–18 broken streams; after — 0 of 320,
    `-count=20`;
  - `TestLxMultiplexerConcurrentWritesOnMuxConn`: before the fix 300 of 320, 20
    broken streams; after — 0 of 320, `-count=20`.
- `protocol/dns/handle_write_lock_lx_test.go` (server) — the same VLESS and
  h2mux servers, behind them `HandleStreamDNSRequest` on a stub router that
  answers each query in its own goroutine; the client writes 16 queries from one
  goroutine and reads 16 responses, 50 fresh connections:
  - `TestLxStreamDNSConcurrentResponsesOnVLESSConn`: before the fix 44–45 of 50
    connections fail with `dns: short read`; after — 0, `-count=20`;
  - `TestLxStreamDNSConcurrentResponsesOnMuxConn`: before the fix 34–43 of 50 with
    `dns: short read`; after — 0, `-count=20`.
- Call sites. The server tests above go through the real
  `Outbound.NewConnection` (`protocol/dns/outbound.go`): without the wrapper in it —
  43 of 50 connections with `dns: short read`. For the other two — a test each in their
  package on `net.Pipe` with a connection that catches a `Write` begun during
  another `Write`; 16 queries in a row, responses from 16 goroutines:
  - `route/dns_stream_write_lock_lx_test.go`,
    `TestLxHijackDNSStreamSerializesResponseWrites`: without the wrapper in
    `hijackDNSStream` it fails, with it it is green under `-race`, `-count=5`;
  - `service/resolved/stream_write_lock_lx_test.go`,
    `TestLxResolvedStreamSerializesResponseWrites`: the package is Linux-only,
    compilation was checked locally (`GOOS=linux go vet`), it runs in lx-ci.
- `go vet` and `go test` on `./protocol/dns/ ./dns/... ./route/... ./service/resolved/`
  — green. `TestSurvivalSuccessRestoresService` (`dns/transport/group`)
  is flaky even without the fix (9 failures in 40 runs on `lx` without this task),
  it does not use the multiplexer.
- `go build ./...`, a `cmd/sing-box` build under `LX_TAGS`, `sing-box check` on
  `lx-test/config/*.json` — pass (checked for the client half).
- `-race`: `go test -race -count=3 -run TestLx ./dns/transport/ ./protocol/dns/`
  under `LX_TAGS` — green (darwin/arm64, 2026-11-23).
- Field, client half: the `v1.14.3-lx.23` core + §2.1 on the router from #77 for about
  14 hours (2026-11-17/18). `short read` did not disappear — 190 lines in one second
  right after a laptop woke up in the LAN and about 30 in the next hour. This is what
  led to §1.2. The load A/B with core restarts before that was uninformative:
  the failures followed tunnel degradation, `short read` did not reproduce.
- Field, server half: exit nodes with §2.2 — not checked.

## 5. Files

- `dns/transport/multiplexer.go` — `writeAccess` in `multiplexConn`, the write under it in `exchangeAsync` (`// lx: SPEC 157`)
- `dns/transport/multiplexer_write_lock_lx_test.go` — client regression tests (new)
- `protocol/dns/stream_write_lock_lx.go` — `serialWriteConn`, `NewSerialWriteConn` (new)
- `protocol/dns/outbound.go`, `route/dns.go`, `service/resolved/service.go` — the connection wrapper before the loop (`// lx: SPEC 157`)
- `protocol/dns/handle_write_lock_lx_test.go` — server regression tests (new)
- `route/dns_stream_write_lock_lx_test.go`, `service/resolved/stream_write_lock_lx_test.go` — call-site guard tests (new)
- `.github/workflows/lx-ci.yml` — `./protocol/dns/` and `./service/resolved/` in the test step: without the line the package is not run anywhere
