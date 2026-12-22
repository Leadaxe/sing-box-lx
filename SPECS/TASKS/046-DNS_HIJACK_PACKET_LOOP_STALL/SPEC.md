# SPEC: 046 — DNS_HIJACK_PACKET_LOOP_STALL

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream fragility (the sing-box DNS async path + sing-tun flow dispatch), fixed on our side |
| Status | D (done) — the fix is in the tree (`1ea1eec13`), emulator verification passed, cut in `v1.14.0-lx.20-rc.2`; not run on the incident config, in the field without complaints, closed by the owner 2026-09-24. **The patch was removed 2026-12-22:** upstream `04b42a812` submits the exchange without blocking the caller; the guard `route/dns_hijack_async_lx_test.go` stays ([HISTORY.md](HISTORY.md)). "Mechanics" below describes the code before `04b42a812` |
| Branch | `lx` |
| Base | `84ce10f09` (v1.14.0-lx.19-rc.3 + the lx.20-rc.1 docs) |
| Related | The LxBox incident of 2026-08-02 (CPH2411, the Liberty subscription): "the first page loads, then everything hangs / the network changed / 0 connections in the profiler" |

**Touches:** the HOTFIXES register (a new row). Promises of other features are not affected.

## Why

**Before the fix one DNS server with a `detour` to an unresponsive outbound stopped all
tunnel forwarding**: DNS queries to other servers, ICMP and new connections of all protocols
stopped passing. The config is legal:

```json
{ "type": "udp", "tag": "yandex_udp", "server": "77.88.8.8", "detour": "vpn-2" }
```

If the node selected in `vpn-2` is silently dropped by the network (DPI silent-drop, a black
hole — a TCP SYN without a reply), the DNS transport dial hangs until the timeout, and every
unique DNS query routed by rules into this server blocks the tun stack's packet loop
for the full DNS timeout (10 s). A constant background of
ru queries from Android apps (every ~5 s) is enough for the loop to stand
almost continuously.

### Incident data

The device (OnePlus CPH2411, Android 15, LxBox 2.19.2, core v1.14.0-lx.19-rc.3,
stack=system, LTE Tele2, 2026-08-02):

- the user's config: `yandex_udp` (77.88.8.8, detour vpn-2) + dns rules
  `ru-domains/ru-services/RU apps → yandex_udp`; in `vpn-2` a node is selected
  that the network silently drops (urltest delay −1);
- after every tunnel start/reload forwarding lives 12–60 s, then stops
  entirely: the system resolver says "unknown host" on any fresh domains, ICMP to
  1.1.1.1 does not pass, the profiler shows 0 connections;
- the core is alive meanwhile and writes not a single error: in the logs the incoming
  `inbound DNS packet from …` continue, there are no response `dns: exchanged` lines;
  an intermediate mode was recorded too — `dns: exchanged A www.bbc.com … 44ms`
  is there, but the response does not reach the client (written after the loop is
  unblocked, when netd has already gone into backoff);
- after ~4–5 minutes forwarding comes alive without intervention (the dial timeouts release the loop)
  and dies again — periodic waves;
- switching the vpn-2 node to a live one instantly removes the symptom
  (confirmed by the user on the device);
- a secondary effect: after a series of timeouts netd marks the VPN's DNS server
  unresponsive and answers "unknown host" instantly for minutes after the core
  comes alive — it amplifies the visible duration of the outage.

The emulator (AVD hy2test, arm64, LxBox 2.19.2-dev.17, the same core, stack=gvisor,
2026-08-02): the defect was reproduced synthetically — `yandex_udp` with a detour to a
selector where a vless node with server `192.0.2.1:443` is selected (TEST-NET, the SYN goes
nowhere) + a rule `domain_suffix: ["ru"] → yandex_udp` + a stream of pings to different
ru domains. The forwarding degradation is observed on both stacks: the bug does not depend on the stack.

## Mechanics

Both branches of the tun stack call the DNS hijack synchronously from the packet loop:

- system: `sing-tun/flow_dispatch.go` `ActionHijackDNS → d.hijackDNSPacket(packet)`
  → `flow_dns.go:14` → `handler.NewDNSPacket(...)` — in the packet dispatch
  goroutine (`ForwardDispatcher`);
- gvisor: `sing-tun/stack_gvisor_udp.go` `PreparePacketConnection` →
  `ActionHijackDNS → f.handler.NewDNSPacket(...)` — in the context of the gvisor UDP
  forwarder (NIC dispatch).

Further the whole chain is synchronous:

```
protocol/tun/inbound.go  NewDNSPacket
  → route/dns.go:44      Router.HijackDNSPacket   (Unpack + ExchangeAsync)
  → dns/router.go:1187   Router.ExchangeAsync
  → dns/router.go:922    exchangeWithRulesAsync    (a simple route rule → the client.ExchangeAsync branch)
  → dns/client.go:344    Client.ExchangeAsync
  → dns/client.go:677    exchangeToTransportAsync  (ctx = WithTimeout, default 10 s)
  → dns/transport/udp.go UDPTransport.ExchangeAsync → queryMultiplexer.dispatch
  → dns/transport/multiplexer.go:297 exchangeAsync
  → dns/transport/conn_pool.go:298   ConnPool.acquireShared
```

When there is no ready connection, `acquireShared` for `ConnPoolSingle` waits for
the dial to finish:

```go
select {
case <-state.done:     // the dial finished (for a dead detour — never in time)
case <-ctx.Done():     // the DNS timeout (10 s)
case <-current.ctx.Done():
}
```

`Client.ExchangeAsync`, despite its name, blocks the caller up to this
select. The result: every unique (question+transport) query to a server with
a hanging dial holds the packet loop for 10 s. Only exact duplicates are deduplicated
(singleflight by cacheKey in `beginExchange`; the `exchangeWait` branch goes
into a goroutine) — different domains/types line up a queue of loop blockings, and
forwarding stands until the stream of such queries dries up.

The diagnostic signature in a goroutine dump: the packet loop goroutine
(`ForwardDispatcher`/gvisor dispatch) in
`conn_pool.go acquireShared → select`, next to it — `queryMultiplexer.recvLoop`/
`connectSingle` with a hung dial through the detour.

The blocking stack was captured on the emulator at the moment of the outage (2026-08-02): the
loop reading packets from the tun fd is blocked:

```
gvisor fdbased.(*endpoint).dispatchLoop           ← the tun fd reading loop
  → GRO.Enqueue → networkDispatcherFilter.DeliverNetworkPacket
  → ForwardDispatcher.Dispatch → judgeAndInstall (flow_dispatch.go:323)
  → hijackDNSPacket (flow_dns.go:19)
  → tun.(*Inbound).NewDNSPacket (inbound.go:545)
  → route.(*Router).HijackDNSPacket (route/dns.go:53)
  → dns.(*Router).ExchangeAsync → exchangeWithRulesAsync → Client.ExchangeAsync
  → exchangeToTransportAsync → UDPTransport.ExchangeAsync → multiplexer
  → ConnPool.acquireShared select (conn_pool.go:333)   [BLOCKED]
```

## Requirements

1. The DNS hijack must not block the packet loop of either stack:
   a hung exchange (a detour dial, a slow server) delays only its own
   request.
2. A storm of hijack requests must not produce unbounded goroutine growth:
   the parallelism is limited; over the limit packets are dropped (the UDP client
   retries) with a debug log, without blocking the loop.
3. The fix is shared by all callers of `Router.HijackDNSPacket` (tun system,
   tun gvisor, wireguard/openvpn/openconnect/tailscale endpoints).
4. A minimal diff to upstream files, `// lx:` marking per the CONSTITUTION.

## Acceptance criteria

1. Synthetics (emulator or device): a config with a DNS server `detour` to a
   selector with the node `192.0.2.1:443` + a rule routing into it a stream of
   unique domains (≥1 request/2 s) → for ≥5 minutes: ICMP to 1.1.1.1
   goes steadily, DNS through live servers answers, new TCP connections
   are established. Requests to the dead server fail by their own timeout —
   this is expected and acceptable.
2. `go test ./...` is green; a behaviour test for a non-blocking hijack.
3. Device verification on CPH2411 with the incident config (the dead node vpn-2):
   the "everything hangs" symptom is not reproduced.
