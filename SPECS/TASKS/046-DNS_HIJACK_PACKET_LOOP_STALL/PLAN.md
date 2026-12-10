# PLAN: 046 — DNS_HIJACK_PACKET_LOOP_STALL

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Decision

One point — `route/dns.go` `Router.HijackDNSPacket` (shared by the tun
system/gvisor stacks and the wireguard/openvpn/openconnect/tailscale endpoints):
after `message.Unpack`, move the exchange into a goroutine under a limiter.

```go
func (r *Router) HijackDNSPacket(ctx context.Context, payload []byte, writer N.PacketWriter, metadata adapter.InboundContext) {
	var message mDNS.Msg
	err := message.Unpack(payload)          // copies data from payload into the struct
	if err != nil { ... }                   // as now
	// lx: 046 — do not block the stack's packet loop: queueing a request
	// (the DNS transport dial under the pool's capacity lock) can hang until
	// the DNS timeout if the server's detour is dead. Over the limit — drop (UDP,
	// the client retries).
	if !r.dnsHijackSem.TryAcquire(1) {
		r.logger.DebugContext(ctx, "dns hijack overloaded, dropping query")
		return
	}
	go func() {
		defer r.dnsHijackSem.Release(1)
		... the existing body (ExchangeAsync + writeDNSPacketResponse) ...
	}()
}
```

Rationale:

- **We do not copy the payload**: `mDNS.Msg.Unpack` fully unpacks the packet into
  its own allocations; the raw buffer is not used after Unpack — so
  Unpack stays before `go`, and only `message` goes into the goroutine.
- **The writer is safe from a foreign goroutine**: the `ExchangeAsync` callback already
  arrives today from transport goroutines (`queryMultiplexer.recvLoop` /
  the singleflight branch `exchangeWait`), i.e. `writer.WritePacket` from a non-loop
  goroutine is an existing contract, not a new one (the gvisor `UDPBackWriter` holds a
  mutex; the system `dnsResponseWriter` assembles the packet locally and writes via
  writeback).
- **The limiter** — `semaphore.Weighted` (already in the dependencies, used by
  `ConnPool`), capacity 256. `TryAcquire` without blocking: an overflow = a dropped
  request, the loop does not wait. The semaphore is released at the end of the queueing goroutine —
  it limits both the goroutines and the number of queueings simultaneously hanging in
  `acquireShared`.
- `Release` in the goroutine's defer, not in the exchange callback: the callback may not
  arrive at all only on a queueing panic — the defer covers it.

Capacity 256: the incident's constant background is a few requests per second with a
10-second timeout ⇒ working occupancy ≈ tens; 256 leaves headroom for a
storm and costs < 1 MB of goroutine stacks at the peak.

## What we do NOT do (alternatives rejected)

- **A fix in sing-tun (both stack branches)** — two places instead of one, in the system
  branch the payload would have to be copied (the buffer belongs to the loop until Unpack),
  and it does not cover the endpoint callers (`wireguard/endpoint.go:485` etc.).
- **A non-blocking refactor of `ConnPool.acquireShared` / `Client.ExchangeAsync`
  down the whole chain** — an invasive rework of upstream code, expensive on every
  sync; the queueing blocking itself is harmless for the other callers (per-connection
  goroutines).
- **We do not touch `hijackDNSStream` (TCP DNS)** — it is called from
  `NewConnectionEx`, which is already a per-connection ConnectionManager goroutine,
  the packet loop is not blocked.

## Files

| File | Change |
|------|-----------|
| `route/dns.go` | `HijackDNSPacket`: go-wrap + `TryAcquire`/`Release`, `// lx: 046` |
| `route/router.go` | the field `dnsHijackSem *semaphore.Weighted`, initialisation in `NewRouter` |
| `route/dns_hijack_test.go` (new) | a behaviour test: a hung exchange does not block the next hijack call |
| `SPECS/FEATURES/004-HOTFIXES/FEATURE.md` | a register row |

## Upstream touch area

`route/dns.go` (+~12 lines, one `// lx:` block), `route/router.go` (+2 lines).
A merge conflict with upstream is likely only if upstream rewrites HijackDNSPacket —
a rarely touched area.
