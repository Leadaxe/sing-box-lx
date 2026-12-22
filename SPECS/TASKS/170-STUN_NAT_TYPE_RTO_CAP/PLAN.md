# PLAN: 170 — STUN_NAT_TYPE_RTO_CAP

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

[SPEC](SPEC.md)

## How the upstream code works

`common/stun/stun.go`, `Run`:

1. **Binding.** One request to the server, `rto = defaultRTO` (500 ms). From the response —
   the external address, the latency and `OTHER-ADDRESS`. Without `OTHER-ADDRESS` the test
   ends here (`NATTypeSupported = false`).
2. `rto = max(minRTO, 3*latency)` — one value for the whole rest of the test.
3. **Mapping** (`detectNATMapping`): a request to the alternate address and
   the main port; if the external address is different — one more request to the alternate
   address and port.
4. **Filtering** (`detectNATFiltering`): `CHANGE-REQUEST` address+port; with no
   response — `CHANGE-REQUEST` port; with no response — `address and port dependent`.

`roundTrip` sends a request and waits `rto`; on timeout it retries up to
`maxRetransmit = 2` times, doubling the wait each time: `rto + 2·rto + 4·rto`.
The latency is counted from the last send.

## The change

| Place | What |
|-------|-----|
| `common/stun/rto_lx.go` (new) | `maxRTOLx = 1 s`; `clampRTOLx(latency) = min(maxRTOLx, max(minRTO, 3*latency))` |
| `stun.go`, `Run`, step 2 | `rto = clampRTOLx(latency)` instead of `max(minRTO, 3*latency)` |
| `stun.go`, `Run`, before mapping | `warmLatency := latency`; the pointer is passed to `detectNATMapping` |
| `stun.go`, `Run`, after mapping | `rto = clampRTOLx(warmLatency)` — filtering waits by it |
| `stun.go`, `detectNATMapping` | a new parameter `warmLatency *time.Duration`; after each successful request `*warmLatency = min(*warmLatency, latencyN)` |

The mapping requests wait by the RTO of the first request (with the cap): there is no warm latency
before them yet. If a mapping request got no response, `warmLatency` stays
the latency of the first request, and only the cap works.

## Why this way

- **A cap of 1 s.** RFC 5389 §7.2.1 sets the initial RTO to 500 ms. A response
  slower than the RTO is not lost: `roundTrip` accepts it until the end of the step, that
  is within 7 s of the first send.
- **Warm latency.** The mapping requests go over the connection that the first
  request has already brought up: they have no proxy handshake. A separate measuring
  request is not needed.
- **Retries are not cut.** The absence of a response in filtering is a conclusion about the NAT
  type. One retry instead of two would turn a packet loss into a stricter
  type.
- **The latency in the result does not change.** Clients show it as is;
  changing the meaning of the field is a separate decision.

## Upstream touch zone

`common/stun/stun.go`: 9 changed lines (4 in `Run`, the signature and 4 lines in
`detectNATMapping`); 6 carry the marker `// lx: SPEC 170`, the `detectNATMapping` call and the two
`roundTrip` calls do not. There are no dependencies,
build tags, proto or config keys. A merge conflict is possible if
upstream changes the RTO calculation or the signature of `detectNATMapping`; then see
"Removal condition" in the SPEC.

## Test time with a closed NAT

| Case | Filtering RTO | Filtering (14·RTO) | Whole test |
|--------|----------------|---------------------|-----------|
| upstream, first latency 0.8 s | 2.4 s | 33.6 s | ≈ 35 s |
| the change, warm latency 0.2 s | 0.6 s | 8.4 s | ≈ 10 s |
| the change, no warm latency (the cap works) | 1 s | 14 s | ≈ 16 s |
| the change, warm latency ≤ 83 ms | 250 ms | 3.5 s | ≈ 4–5 s |
