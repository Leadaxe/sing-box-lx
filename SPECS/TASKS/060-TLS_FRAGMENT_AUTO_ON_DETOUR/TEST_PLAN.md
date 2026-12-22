# TEST_PLAN 060 — run 2026-08-12: automatic ClientHello fragmentation under `detour`

> 🌐 Русская версия: **[TEST_PLAN.ru.md](TEST_PLAN.ru.md)**.

> ⚠️ This is the plan and the results of the task's earlier mechanism — the default ClientHello
> split under `detour` (described in [HISTORY.md](HISTORY.md)). The verification of
> `lx.sniff_guard` is in [SPEC.md](SPEC.md) §6. The entries use the hypothesis language of that
> time ("broken leg", "PMTU hole"): the facts are correct, the cause is SNI sniffing on the relay,
> see HISTORY §1.2. References to "§3" below lead to the earlier spec, kept in HISTORY.

## Contents

- [Stand](#stand)
- [Baseline (taken 2026-08-12, before the implementation)](#baseline-taken-2026-08-12-before-the-implementation)
- [What to check after the implementation](#what-to-check-after-the-implementation)
- [Risk of a false green](#risk-of-a-false-green)
- [RESULTS (2026-08-12)](#results-2026-08-12)
- [Run 2026-11-13 — `lx.sniff_guard`, loopback stands of SPEC §6](#run-2026-11-13--lxsniff_guard-loopback-stands-of-spec-6)
- [AmneziaWG (the same day, the same stand)](#amneziawg-the-same-day-the-same-stand)

## Stand

A local `sing-box run` with separate mixed inbounds (one per leg under test), the lower legs with
`bind_interface: en0` — otherwise the stand goes into the live TUN and gives false timeouts (this
mistake was already made in the initial diagnosis).

**A known-broken node is needed.** A PMTU hole is a property of a particular hoster, not of the
protocol: at the time of the baseline FI/SE were broken, GB/FR worked. Before a run, confirm the
breakage by measuring the threshold (see below), not from memory.

### Confirming that a leg is broken

Through a SOCKS inbound that looks at the leg under test, take a TLS handshake to the target with
a ClientHello of two sizes (varied by the length of `sni`/padding):

| ClientHello | healthy leg | broken leg |
|---|---|---|
| ~1488 B | OK | OK |
| ~1511 B | OK | hangs → EOF (12–17 s) |

## Baseline (taken 2026-08-12, before the implementation)

The target is the WARP endpoint `162.159.199.118:8443`, `network: h2`, `sni: www.google.com`.

| leg | result |
|---|---|
| VLESS by itself | ✅ `ip=66.234.150.226` |
| masque h2 directly (en0) | ✅ `warp=on` |
| masque h2 through detour (VLESS-FI, broken) | ❌ `tls handshake: EOF` in 17 s |
| masque h3 through detour | ✅ `warp=on`, 4/4 |
| `VLESS(DE-2) detour VLESS(FI)` | ❌ `EOF` in 1.9 s |

The effect of fragmentation through the same broken leg (the standard `tf.NewConn`):

| mode | result |
|---|---|
| no fragmentation | ❌ FAIL, 12 s |
| `fragment` | ✅ OK, 0.6 s |
| `record_fragment` | ✅ **OK, 0.1 s** |
| both | ✅ OK, 0.6 s |

Post-handshake through the broken leg: application records of 200 B … 64 KB pass instantly
⇒ fragmentation is needed only on the handshake.

## What to check after the implementation

1. **The main scenario (was broken)**: `masque h2 + detour(broken node)` WITHOUT manual flags —
   the tunnel comes up, `warp=on`, handshake < 1 s.
2. **A second protocol**: `VLESS detour VLESS(broken node)` without flags — comes up. This is
   what distinguishes 060 from a point fix in masque.
3. **Direct path regression**: the same outbounds WITHOUT `detour` — work as in the baseline,
   fragmentation is NOT on (verify by a fact, e.g. the size of the first record on the wire, not
   only by connect success).
4. **An explicit override beats auto**:
   - `record_fragment: false` + detour → the failure returns (auto must not be impossible to
     turn off);
   - `record_fragment: true` without detour → fragmentation is on.
5. **"Not set" versus "explicit false"** — verify with a live `box.New`/config decode, not by
   reading the structure: badjson collapses empty values (a known precedent).
6. **Chains**: a detour through several hops and `default_outbound` — the behavior matches the
   decision in §3 open question 2.
7. **QUIC not affected**: masque h3 + detour, hysteria2/tuic — unchanged from the baseline.
8. **End-to-end traffic**: 5 MB through a detour tunnel; compare with the baseline row
   (reference: `http=200`, ~1 s on a healthy leg).
9. **Regression set**: `go test -race` for `common/tls`, `protocol/vless`, `protocol/masque`;
   `gofmt -l`, `go vet`.

## Risk of a false green

If you check only on a healthy leg, all items pass regardless of the implementation. Items 1, 2
and 4 must run **on a confirmed-broken node** — otherwise the run proves nothing.

---

## RESULTS (2026-08-12)

### The target scenario — was broken, now works

WARP `162.159.199.118:8443` (h2, `sni: www.google.com`) through VLESS-FI with a confirmed PMTU
hole, **without a single flag in the config**:

| | before | after |
|---|---|---|
| h2 directly (regression) | ✅ `warp=on` | ✅ `warp=on`, 0.3 s |
| h2 + detour(FI) | ❌ FAIL, 15.2 s | ✅ **`warp=on`, 0.4 s** |
| h2 + detour + explicit `record_fragment` | ✅ 0.3 s | ✅ 0.3 s |

### Matrix: all live VLESS × both directions

19 live subscription nodes, 2 combinations per node = **38 pairings**:
`MASQUE detour VLESS` and `VLESS detour MASQUE`.

| check | result |
|---|---|
| connectivity (`cdn-cgi/trace`) | **38/38 OK**, not a single FAIL |
| large data (5 MB on each pairing) | **38/38 OK**, exactly 5 000 000 B, 0 drops |

5 MB times: 0.7–7.6 s typically (slow nodes are a property of the node, not of fragmentation);
the only outlier of 19.2 s is 🇳🇱 in the MASQUE-over-VLESS direction.

The semantics are confirmed: `MASQUE-over-VLESS` → `warp=on` (exit through Cloudflare),
`VLESS-over-MASQUE` → `warp=off` and the IP of the VLESS node (VLESS looks outward, WARP carries
its traffic). This is expected and means the chains are assembled in the right order.

The FI/SE nodes on which the pairing did not come up at all now work in both directions —
including end-to-end 5 MB.

### Unit tests

`common/tls/detour_fragment_lx_test.go`: the direct path is untouched; detour turns on
`record_fragment`; an explicit `record_fragment` is kept; an explicit `fragment` is NOT upgraded;
`fragment_fallback_delay` is not overwritten.

### Static checks and build

`make -f Makefile.lx lx-build`, a build without `with_quic` (stub path), `go vet`, `gofmt -l` —
clean. `go test -race` for `common/tls`, `protocol/masque`, `protocol/vless`, `option` — green.

---

## Run 2026-11-13 — `lx.sniff_guard`, loopback stands of SPEC §6

The stand is `lx-test/sniffguard/` (`stand.sh`, `gen.py`, README). Everything is on `127.0.0.1`,
without TUN, pf and external addresses. The sniffer is Xray `26.7.28` (built from the Go module
cache, snapshot of 2026-09-01; the spec was cross-checked against `c456141` of 2026-11-11) with
`sniffing` `destOverride: ["http","tls","quic"]`, `routeOnly: false`. sing-box is from the working
tree at `6504471ea` under the full `LX_TAGS`. The servers are sing-box on loopback: trojan + TLS,
hysteria2, tuic. The masquerade SNI is `decoy.invalid` (does not resolve: destination substitution
gives a fast refusal, nothing goes outside).

Stand A "relay": a node through `detour` → vless → Xray. Stand B "direct path": there is no pf, the
sniffer in front of the client is Xray `dokodemo-door` with a fixed destination; for sing-box this
is a core socket.

| Scenario | Expected | Observed |
|---|---|---|
| A-TLS, no block | fails | 0/3; Xray: `sniffed domain: decoy.invalid` |
| A-TLS, `record_fragment` | passes at once | 3/3, 0.03 s; Xray: route to the original address |
| A-TLS, `delay` 300 ms | passes | 3/3, 0.36 s |
| A-TLS, `fragment` | passes | 3/3, 0.56 s |
| A-TLS, start `clean` | the first attempt fails, the retry passes, a transition | 3/3; retry in the same dial, the log has `clean -> suspect` |
| A-TLS, node with SNI = `server` | works, does not move the label | on `suspect` 3/3; on `clean` 2/2 without protection, the label stays |
| A-TLS, `persist` | label from the cache after a restart | first dial 0.04 s, no failed attempt |
| A-TLS, node-level `record_fragment: false` | fails; with `override: true` passes | 0/3; 3/3 |
| Load | working configs pass `check`, three erroneous ones do not | 24 configs — 0; `quic_sniff_decoy`, `outbound_type: []`, `persist` without `cache_file` — 1, with the key name |
| A-QUIC, no block | fails | hysteria2 0/3, tuic 0/3 |
| A-QUIC, `decoy_first_byte` | passes | 3/3 and 3/3 |
| A-QUIC, `delay` | works or not applicable | works: 3/3 and 3/3, 0.36 s; the ClientHello takes two Initials |
| A-QUIC, start `clean` | the first connection fails, the label moves through the next one | see below |
| B-TLS, no block | fails | 0/3 |
| B-TLS, start `clean` + `record_fragment` | learning | 3/3; `tls path direct: clean -> suspect` |
| B-TLS, start `suspect`, `record_fragment` / `delay` | passes at once | 3/3 (0.03 s) / 3/3 (0.35 s) |
| B-TLS, `fragment` | per FEATURE at that time — does not protect | protects: 3/3, 0.57 s |
| B-QUIC, no block / `decoy_first_byte` on `suspect` | fails / passes | 0/2 and 0/2 / 2/2 and 2/2 |
| Without a sniffer, each method on `suspect` (P2) | passes | all 2/2 |

**Deviations from expectation.**

- `fragment` on the direct path protects. Upstream's `writeAndWaitAck` with an ACK faster than
  20 ms itself waits out `fragment_fallback_delay` (500 ms), which is more than the Xray budget.
  FEATURE and SPEC are corrected.
- hysteria2/tuic with start `clean`: the first connection hangs until the timeout, the second new
  connection goes with the decoy and passes, but the label stayed `clean` — a success was counted
  only at the next new connection, and a live connection did not open it. The transition appeared
  after a forced reconnect. Fixed the same day: a success is counted when the connection has
  lived 30 s. The repeated run after the fix: the first hysteria2 connection fails in 15 s, the
  second passes with the decoy, after 31 s the log has `quic path detour relay: clean -> suspect`
  without a new connection; tuic on the same relay passes from the first attempt after that.

## AmneziaWG (the same day, the same stand)

The AWG node: `jc 4/40/70`, `ip: quic`, `id: decoy.invalid`, `ib: chrome`; `detour` → vless →
Xray with sniffing. The WireGuard server is an Xray inbound on `127.0.0.1` without sniffing (the
sing-box endpoint listens on all addresses, which would break the stand rule). The target inside
the tunnel is HTTP on the `en0` address: the gVisor of the WG server drops packets to `127.0.0.1`
as martian.

| Scenario | Expected | Observed |
|---|---|---|
| Control: no relay, no masquerade / with `ip: quic` | passes | 3/3 / 3/3 |
| Through the relay without masquerade | passes | 3/3 |
| Through the relay, no block | fails | 0/3; Xray: `sniffed domain: decoy.invalid` |
| `decoy_first_byte`, default map | passes | 3/3; trace `sniff decoy datagram sent ahead of the masquerade burst` |
| Start `clean` | fails and does not learn | 0/3; no `sniff guard` lines from the node |
| Label learned by hysteria2 on the same relay | AWG passes with a new socket generation | passes after the WG self-heal rebind (`trigger=early`): the new socket read `suspect`; then 3/3 |
| The same with `persist` and a client restart | the first socket with the decoy | 3/3 without failures |
| Static `i1` + `i2` from a capture of a hysteria2 Initial (ClientHello is two Initials) | under the block, passes | with the block 3/3; without the block through the relay 0/3 |
| `quic.method: delay` | as without the block | 0/3, no decoy |

Observation: the AWG decision is taken per socket generation, and a new generation is given by the
WG self-heal, which does not fire while traffic goes to the node (every packet resets the
handshake counter). A label learned by the relay reaches an already failed AWG only after ~15 s
without traffic to it.

**Not covered:** masque and WARP (external traffic), the leg order of masque `auto` (a unit test
exists), personal refusal of a node with a matching SNI (a unit test exists), network change (a
unit test exists), the timeout branch of learning for TLS, a real router with a transparent proxy.
