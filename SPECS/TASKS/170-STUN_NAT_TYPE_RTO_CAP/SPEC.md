# SPEC: 170 — STUN_NAT_TYPE_RTO_CAP

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — upstream: the wait interval in `common/stun` has no upper bound |
| Status | I (implemented) — shipped in `v1.14.6-lx.43`; loopback test; not run through a node against a live server |
| Source | L×Box check on the emulator 2026-12-01: the NAT type through a node with the VPN off breaks off with "timeout" after ~32 s |
| Related | [SPEC 139](../139-CONNECTION_TEST/SPEC.md) §3.5 (the STUN test through the router) |

## Problem

A STUN test with NAT type detection (`StartSTUNTest`, a server with `OTHER-ADDRESS`)
is cut off by the client's timeout if the node's connection is not up yet: a temporary
core session with the VPN off, a VLESS or WG node. The first response arrives, then the test hangs
on the filtering check for about 30 s. The client breaks it off by its own timeout
(30 s for L×Box and the launcher) and loses the address and latency already received. With
the tunnel up, the same node and the same server answer in 10–12 s.

## Where the defect is

The code is upstream: `common/stun/stun.go` matches `upstream/stable`.

- The retry interval is computed once: `RTO = max(250 ms, 3 × latency)`
  of the first request, with no upper bound.
- The first request through a cold node includes the proxy handshake, and its
  latency is many times the latency of the path.
- A step with no response waits `RTO + 2·RTO + 4·RTO = 7·RTO` (two retries with
  doubling).
- The filtering check behind a NAT with a port restriction is two steps with no response:
  silence on `CHANGE-REQUEST` is the result. In total `14·RTO`: with a first
  latency of 0.8 s that is 33.6 s.

The conclusion from silence (`address and port dependent`) is drawn correctly by upstream;
only the time is wrong.

## Contract

- `RTO = min(1 s, max(250 ms, 3 × latency))`. A step with no response lasts no
  longer than 7 s.
- After the mapping check the RTO is recomputed from the smallest latency among the
  first request and the mapping requests: they go over an already established path.
  The filtering check waits by this value.
- The number of retries does not change: fewer retries would mean that a single packet loss gave
  a stricter NAT type.
- The latency in the result is the latency of the first request, as in upstream.
- The protocol, response fields, config keys, build tags and dependencies do not
  change. The change applies to both test paths: an explicit tag and through the router.

Test time with a closed NAT: a path with a latency of 0.2 s — about 10 s; the worst
case, when only the cap works, — about 16 s (it was 33 s and more).

## Implementation

- `common/stun/rto_lx.go`: `maxRTOLx`, `clampRTOLx`.
- `common/stun/stun.go`, `// lx: SPEC 170` insertions: the RTO calculation through
  `clampRTOLx`; `detectNATMapping` receives a pointer to the warm latency and
  updates it after its requests; the RTO recalculation before filtering.
  13 changed lines.

## Removal condition

Upstream bounds the RTO from above or starts computing it from a request without
the handshake (check `common/stun/stun.go` on merge). Then remove
`rto_lx.go` and the insertions; before removing, run `rto_lx_test.go` on the
upstream code.

## Acceptance

1. `TestNATTypeSlowFirstRequest_LX`: a loopback responder delays the first
   response by 400 ms and stays silent on `CHANGE-REQUEST`. The test finishes in less than
   8 s with mapping `endpoint independent` and filtering `address and port
   dependent`. On the upstream code it is red: 17.3 s.
2. `TestClampRTO_LX`: the bounds of 250 ms and 1 s.
3. A live run (L×Box on the emulator, on the pin with this change): VPN off,
   a VLESS or WG node, `stunserver2025.stunprotocol.org:3478`, an explicit node and
   the path by rules — the NAT type is determined, the test is shorter than 20 s. Not done.
