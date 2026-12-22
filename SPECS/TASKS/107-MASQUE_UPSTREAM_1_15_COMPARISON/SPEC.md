# SPEC: 107 — MASQUE_UPSTREAM_1_15_COMPARISON

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [RESEARCH](../../FEATURES/011-RESEARCH/FEATURE.md) · subject — [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | Q (question/research) |
| Status | C (complete) — 2026-09-28 |
| Question | Upstream added its own MASQUE in 1.15. Does it replace our outbound, how do the implementations differ, and what to do with ours before moving to 1.15 |
| Upstream snapshot | `upstream/testing` = `710d7c715` (`v1.15.0-alpha.9`); MASQUE arrived in commit `a23874fd8` in `alpha.7` |
| Our code snapshot | `lx` = `1b735351d` (the line numbers below are at this commit) |
| Related | [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) — three defects from this review, fixed; [074](../074-MASQUE_VHTTP_AUTO/SPEC.md); [028](../028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) |

## Contents

- [1. Answer](#1-answer)
- [2. What upstream did](#2-what-upstream-did)
- [3. Path collision](#3-path-collision)
- [4. Why the upstream client does not work with WARP](#4-why-the-upstream-client-does-not-work-with-warp)
- [5. Comparison by axis](#5-comparison-by-axis)
- [6. Findings in our implementation](#6-findings-in-our-implementation)
- [7. Findings in the upstream implementation](#7-findings-in-the-upstream-implementation)
- [8. Options for moving to 1.15](#8-options-for-moving-to-115)
- [9. How it was done](#9-how-it-was-done)

## 1. Answer

1. **The upstream client does not replace ours.** It does not work with Cloudflare WARP out of the box:
   three places in the code get in the way (§4); the rest can be expressed in config.
2. **As a transport the upstream implementation is stronger**: lifecycle, network stack,
   conformance to RFC 9484/9297 (§5).
3. **Ours is stronger at what it was written for**: WARP, bypassing an SNI block,
   detecting silence after a successful QUIC handshake.
4. **The paths coincide**, the type names in the config do not (§3). Until we move to 1.15 there
   is no collision: our base is `upstream/stable`.
5. **Defects in our implementation** found along the way are in §6. Three cause a hang with no
   error and are fixed in [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md).

The options for moving to 1.15 are in §8; the chosen path (option A without keeping our own config type)
is developed in [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) and postponed until 1.15 is released.

## 2. What upstream did

Two endpoint types, `masque-client` and `masque-server`: CONNECT-IP per RFC 9484 over
HTTP/1.1, HTTP/2 and HTTP/3 with version fallback.

| Property | Value |
|---|---|
| Client keys | `server`, `server_port`, `username`, `password`, `path`, `headers`, `version` (1/2/3, default 3), `disable_version_fallback`, `tls`, `advertise_routes`, `system`, `name`, `mtu` (default 1280), `on_demand`, UDP NAT, HTTP/2 or QUIC fields, dial |
| Stack | internal or system TUN (`system`) |
| Direction | bidirectional: incoming flows are handed to the router |
| Basis | the new shared `transport/http` (rewritten HTTP proxy, CONNECT-UDP) and the new `transport/device` |

In the same 1.15 batch (32 commits on top of `stable`, 335 files, +20k/−5.5k) these cost us more than
MASQUE itself:

| Commit | How it affects us |
|---|---|
| `305b22d7f` Remove dependency on gVisor, `7c4f940be` Add go TUN stack | `transport/wireguard/device_stack*` rewritten, wireguard-go raised to v0.0.8. Our masque outbound stands on the gVisor stack from `transport/wireguard`, AWG on the fork submodule |
| `1ca62ca8b` Rewrite HTTP proxy protocol | The basis of upstream MASQUE; affects `protocol/http` |
| `b248ad5d6` Fix outbound group resolution and interruption for nested groups | The zone of our [tasks 064](../064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) and [084](../084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) |

## 3. Path collision

| Path | Ours | Upstream's | State |
|---|---|---|---|
| `option/masque.go` | `MASQUEOutboundOptions` | `MASQUEClientEndpointOptions`, `MASQUEServerEndpointOptions` | resolved: our file is `option/masque_lx.go` (`1b735351d`) |
| `test/masque_test.go` | one option-parsing test | end-to-end tests | resolved: our file is `test/masque_lx_test.go` |
| `protocol/masque/` | `outbound.go` and tests | `client.go`, `endpoint.go`, `server.go` | one Go package, different files |
| `transport/masque/` | `masque.go`, `client_h2.go`, `profile.go`, `request.go`, `connectip/` | `capsule.go`, `client.go`, `icmp.go`, `pool.go`, `server.go`, `session.go`, `template.go` | one Go package, different files |

Type in the config: ours is the `masque` outbound, upstream's is the `masque-client` /
`masque-server` endpoint — the configs do not overlap. A rough check of identifiers in the shared
packages found no collisions; a full trial merge with 1.15 was not done.

## 4. Why the upstream client does not work with WARP

| Point | Where upstream has it | What WARP needs | Seam size |
|---|---|---|---|
| Protocol token | `transport/masque/session.go:17` — the constant `connect-ip` | `cf-connect-ip` | 6–10 lines |
| Session readiness | `transport/masque/client.go:336-397` — only after ADDRESS_ASSIGN | addresses are static, from registration | 15–25 lines |
| HTTP/2 | `transport/http/client_h2.go:82-84` — without `SETTINGS_ENABLE_CONNECT_PROTOCOL` it refuses and falls back to HTTP/1.1 | a plain CONNECT without `:protocol`/`:scheme`/`:path` | 10–20 lines |
| `SETTINGS_H3_DATAGRAM_00` (0x276) | `transport/http/client_h3.go:72` — not advertised | advertised by our code | 1–3 lines |
| Headers `cf-connect-proto`, `pq-enabled` | — | on h2 | 0, the `headers` field |
| URI and authority | path `/.well-known/masque/ip/*/*/`, authority = server address | `https://cloudflareaccess.com` | 0, `path` + `headers.Host` |
| Endpoint key pin | `tls.certificate_public_key_sha256` | pin of the ECDSA key | 0, sha256 of the DER of our `public_key` |
| Client certificate | `tls.client_certificate` / `client_key`, a ready PEM | self-signed from the registration key | 0, but the cert is prepared outside |

Upstream does not check Extended CONNECT on h3 (it goes through `OpenRequestStream`),
so no seam is needed there.

**Not checked on the wire:** whether WARP sends ADDRESS_ASSIGN and how it answers
ADDRESS_REQUEST; whether it accepts a long-lived client certificate; whether
`pq-enabled` is mandatory; whether the 0x276 setting is needed. The upstream client was never run against WARP.

What an upstream config cannot express: the default neutral SNI, automatic
ClientHello fragmentation when dialing through a detour ([task 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)), `profile`,
`idle_timeout` on an idle timer.

## 5. Comparison by axis

| Axis | Ours | Upstream | Stronger |
|---|---|---|---|
| Lifecycle | Lazy bring-up on the first dial, assembly under one mutex; no background reconnect and no backoff; a network change is not handled; tunnel death closes the stack and drops all connections | A background loop with backoff 1 s → 1 min; a network change restarts the session; the device is created once and survives a reconnect; `on_demand` sleeps by routing references, not by a timer | upstream |
| Network stack | gVisor from `transport/wireguard`; tcp and udp only; 3–4 copies per outgoing packet, on h2 three copies and two allocations per incoming one | `transport/device`; ICMP; system TUN; pooled buffers with headroom, capsules written in batches; UDP NAT settings | upstream |
| Capsules | ADDRESS_ASSIGN is parsed but not applied to the stack; ADDRESS_REQUEST and an unknown type abort the stream | Sends ADDRESS_REQUEST, answers a server request with a refusal, skips unknown types, validates routes per the RFC | upstream |
| ICMP and MTU | Only Packet Too Big with a fixed 1280; TTL ≤ 1 is dropped with no reply | no-route, hop-limit, Packet Too Big with the actual limit; fallback from datagrams to capsules | upstream |
| Fallback h3 → h2 | 3 s on a wall-clock timer from the opened UDP socket; fires on any h3 failure, including silence after CONNECT | 5 s (quic-go default); only on a failure before CONNECT is sent; h3 is marked broken for 5 s → 5 min and rechecked, reset on a network change; has h1 | mixed |
| TLS under WARP | Registration keys directly, the certificate is generated at start, neutral SNI, auto-fragmentation | A shared `tls` block | ours |
| Diagnostics | The cause of tunnel death and the fallback are in the log; the cause of a break at the capsule level is lost | The cause of each session's end is in the log; the version fallback and a missing ADDRESS_ASSIGN are not visible | mixed |
| Tests | Unit tests for fallback edge cases, teardown, pin, capsules; no end-to-end test | End-to-end self-to-self on h3/h2/h1, routes, PTB, backoff; no unit tests | upstream |

## 6. Findings in our implementation

The line numbers are at `1b735351d`. "Checked" means read in the code; the scenario in which
a defect fires is in some cases an assumption — marked as such.

| # | Finding | Where | State |
|---|---|---|---|
| N1 | An unknown capsule type and ADDRESS_REQUEST from the server abort the stream; RFC 9297 §3.2 requires unknown types to be ignored | `transport/masque/connectip/connectip.go:239-243`, `:256-257` | open |
| N2 | A stream read error is replaced with a close; the log gets "use of closed network connection" instead of the cause | `connectip.go:113-121` | open |
| N3 | `Close()` on h2 takes the write mutex before closing the socket; behind a stuck write it waits for the TCP timeout, and with it the session teardown and `Outbound.Close()`. The call order is verified, the stuck write is an assumption | `transport/masque/client_h2.go:303-311` | fixed in [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) |
| N4 | On h2 there is no accounting of the peer's stream window, no client PINGs and no read deadline: a dead path is detected only by TCP keepalive | `client_h2.go:227-294` | open |
| N5 | An h2 win in `auto` is irreversible: a remembered h2 does not try h3 on failure until the process restarts | `protocol/masque/outbound.go:575-581`, `:677-685` | fixed in [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) |
| N6 | `ReadResponse` on h3 is not bound to the context: when the server is silent after the handshake the dial holds the assembly mutex, and in `auto` a goroutine with a QUIC connection leaks | `transport/masque/masque.go:113` | fixed in [108](../108-MASQUE_UNBOUNDED_WAITS/SPEC.md) |
| N7 | An allocation and copy of up to 1280 bytes per outgoing packet for the sake of a rare Packet Too Big | `connectip.go:381-388` | open |
| N8 | On close the QUIC connection gets no `CloseWithError`: `http3.Transport.Close()` does not close a connection handed over via `NewClientConn`; the server session probably lives until its own idle timeout | `outbound.go:886-899`, `masque.go:37-47` | open |
| N9 | A comment promises an empty User-Agent, but on h3 quic-go drops it, while on h2 the empty field is sent | `transport/masque/request.go:21-22` | open |
| N10 | The assembly mutex is held for the whole tunnel setup; no backoff, with a dead server every dial pays for a full attempt | `outbound.go:425-480` | open |
| N11 | A network change is not handled: h3 survives it through the QUIC idle timeout, h2 through TCP keepalive | — | open |
| N12 | If the server assigns an address different from the config, packets are silently dropped by the stack | `outbound.go:435-440` | open |
| N13 | TTL ≤ 1 without ICMP Time Exceeded, traceroute through the tunnel is empty | `connectip.go:434-437`, `client_h2.go:478-481` | open |

The open findings are not planned to be fixed before the decision on the path to 1.15: most of them
(N1, N2, N4, N7, N11, N12, N13) go away together with the transport if the WARP profile
is moved onto the upstream one.

## 7. Findings in the upstream implementation

| # | Finding | Where |
|---|---|---|
| U1 | ADDRESS_REQUEST and routes are written before the stream's close-on-context is registered; a blocked write is interrupted by neither Suspend nor Restart | `transport/masque/client.go:185-195` |
| U2 | `DialEarly` runs under the client mutex; dropping connections on a network change waits for the handshake to finish | `transport/http/client_h3.go:76-104` |
| U3 | Silence after a successful QUIC handshake is not counted as an h3 failure: there is no fallback to h2, the loop repeats h3 with backoff. This is our field case of an SNI block | `transport/http/client_h3.go:145` |
| U4 | Without ADDRESS_ASSIGN the session is alive but not ready; no log, no timeout | `transport/masque/client.go:222-247` |
| U5 | A buffer and a copy per packet in the endpoint's write, a mutex acquired per batch with `on_demand` | `protocol/masque/client.go:278-289` |

Shared with us: the source address of incoming packets is not checked.

Contributing to upstream is impossible; U3 and U4 are what we would have to close with our own layer when
moving onto their transport.

## 8. Options for moving to 1.15

| Option | What it is | Cost | Verdict |
|---|---|---|---|
| A. WARP profile on top of the upstream transport | Transport, stack, TLS and version fallback are upstream's; ours are the seams from §4 and detection of a silent CONNECT (U3). Keeping our own `masque` type and our own keys is not required: the config mapping in the apps changes easily (owner's decision 2026-09-28) | Seams in other people's files that are actively edited in the alpha; moving `idle_timeout` onto `on_demand` or a separate layer | chosen, postponed until 1.15 is released — [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) |
| B. Live side by side | Separate the packages by path (`protocol/masque` → our own directory), both implementations in the tree | Cheaper on the first merge; ~4.5 thousand lines of our own delta remain, every change to the upstream stack (gVisor removed) requires adapting our outbound | fallback |
| C. Give up our own | Only the upstream `masque-client` | WARP stops working | rejected |

## 9. How it was done

- Upstream was read through `git show upstream/testing:<path>`, ours in the working tree;
  quic-go was read from the module cache (`v0.61.0-sing-box-mod.7`).
- Findings N1, N3, N5 were rechecked against the lines in a second pass.
- There were no live runs: neither the upstream client against WARP nor an end-to-end performance comparison.
  Conclusions about copies and allocations are from the code, without measurement.
