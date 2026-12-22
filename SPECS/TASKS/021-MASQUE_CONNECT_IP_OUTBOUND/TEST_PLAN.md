# SPEC 021 — TEST PLAN + RESULTS

> 🌐 Русская версия: **[TEST_PLAN.ru.md](TEST_PLAN.ru.md)**.

## Contents

- [Stand](#stand)
- [Commands](#commands)
- [RESULTS](#results)
- [Summary](#summary)
- [RESULTS — audit pass (idle/reconnect/optimizations), 2026-07-02](#results--audit-pass-idlereconnectoptimizations-2026-07-02)
- [Phase 4 — TLS layer of h2 on the common `common/tls` (plan + baseline)](#phase-4--tls-layer-of-h2-on-the-common-commontls-plan--baseline)

## Stand

- Binary: `go build -tags "with_quic with_gvisor with_wireguard with_utls with_clash_api"`
- Config: sing-box JSON, mixed inbound (SOCKS/HTTP) → masque outbound (final route)
- Key material: a real WARP registration (ECDSA P-256 priv/pub, ip/ipv6) from a
  ClashWARP config (Dart side). Server `162.159.198.2:443`, SNI `4pda.to` (domain fronting).
- Profile: `cloudflare`.

Example h3 outbound config:
```json
{
  "type": "masque", "tag": "warp",
  "server": "162.159.198.2", "server_port": 443,
  "profile": "cloudflare", "network": "h3", "sni": "4pda.to",
  "private_key": "<base64 DER EC>", "public_key": "<base64 DER PKIX>",
  "ip": "172.16.0.2", "ipv6": "2606:4700:110:...:c7a6", "mtu": 1280,
  "network_list": ["tcp","udp"]
}
```
A `dns` block is required in the config (for example udp 1.1.1.1) — the L3 stack does not resolve domains, the outbound
resolves them through DNSRouter before dial.

## Commands

```bash
# run
./sing-box run -c masque-h3.json

# TCP + check that we exited through WARP
curl -s -x socks5h://127.0.0.1:12345 https://www.cloudflare.com/cdn-cgi/trace
# expect warp=on, ip=<cloudflare edge>
```

---

## RESULTS

Date: 2026-07-02. Build: branch `lx-spec021-masque` @ (after the domain resolution fix).

### ✅ h3 (CONNECT-IP over QUIC) — WORKS

```
$ curl -s -x socks5h://127.0.0.1:12345 https://www.cloudflare.com/cdn-cgi/trace
warp=on
ip=104.28.159.13
colo=FRA
loc=DE
tls=TLSv1.3
http=http/2
```

- `warp=on` — Cloudflare confirms the entry through the WARP MASQUE tunnel.
- The external IP = a Cloudflare edge (not local), exit FRA/DE.
- Confirmed: QUIC dial → Extended CONNECT `cf-connect-ip` → CONNECT-IP tunnel →
  gVisor stackDevice → application traffic.
- DNS resolution through the tunnel config works; tunnel reuse on repeated
  requests works; connections close cleanly (`connection upload/download finished`,
  no goroutine leak in the log).

### ✅ h2 (CONNECT-IP over HTTP/2) — WORKS

```
$ curl -s -x socks5h://127.0.0.1:12346 https://www.cloudflare.com/cdn-cgi/trace
warp=on
ip=104.28.163.86
colo=FRA
http=http/2
```

- `warp=on` through the HTTP/2 tunnel; tunnel reuse for a second host works;
  there are no PROTOCOL_ERROR/reset errors in the session.

**Path to a working h2 (two debugging iterations on a live server):**

1. First attempt — stdlib `http.Client.Do(CONNECT)` → **400**: classic tunnel-CONNECT
   semantics, not what WARP expects.
2. Second — extended CONNECT through `x/net/http2.ClientConn.RoundTrip` (with `:protocol`) →
   **`extended connect not supported by peer`**: WARP does not send the SETTINGS
   `ENABLE_CONNECT_PROTOCOL`, and the library blocks the request preemptively (the same RFC workaround
   that WARP does on h3). Risk #1 confirmed on a live server.
3. Final — a **manual h2 framer** on the public `x/net/http2.Framer` + `hpack` (both already in the
   dependencies): own preface + SETTINGS + WINDOW_UPDATE, HEADERS, DATA frames for the capsule.
   This bypasses the peer-settings gate. And one more fix after `stream reset: PROTOCOL_ERROR`:
   WARP h2 is a **plain CONNECT** (`:method` + `:authority`) + the `cf-connect-proto` header,
   NOT an extended CONNECT with `:protocol`/`:scheme`/`:path`. With plain CONNECT — `warp=on`.

**Outcome for risk #1:** removed without an http fork and without digging into x/net/http2 — the public
Framer/hpack was enough (~250 lines in client_h2.go). No new external dependencies.

---

## Summary

**The main goal — connecting to Cloudflare WARP over MASQUE — is reached on both transports
(h3 and h2), device-verified.** All unit tests are green (including h2 capsule reassembly across
DATA frame boundaries); risk #3 (key format) is removed — real WARP keys parse without
changes; risk #1 (h2) is removed by the manual framer.

---

## RESULTS — audit pass (idle/reconnect/optimizations), 2026-07-02

A multi-agent audit (24 confirmed findings) → fixes in waves. Stand: `idle_timeout: "10s"`.

**Lifecycle device-verified on live WARP (h3 and h2):**

| Check | h3 | h2 |
|---|---|---|
| dial (warp=on) | ✅ edge IP, warp=on | ✅ warp=on, http/2 |
| idle-suspend | ✅ `idle-suspend tunnel after 12.24s` | ✅ `after 12.27s` |
| reconnect after suspend | ✅ warp=on (new edge) | ✅ warp=on |
| no-flap (repeated suspend) | ✅ 2 cycles in a row | ✅ |
| errors in the log (PROTOCOL_ERROR / masque:) | none | none |

**Correctness bugs fixed:**
- **C1 reconnect** (was HIGH): a failed/suspended tunnel was not recreated (`running` stuck).
  Rewritten on `*session` + a generation guard; `o.sess=nil` on teardown → the next dial brings it up again.
- **A1 blackhole**: a broken/empty inbound datagram (unparseable varint) tore down the whole tunnel — now drop-and-continue.
- **C2 leak**: `ipConn.Close()` in teardown unblocks the paired pump stuck in a blocking read.
- **A3 ICMP**: snapshot of the header BEFORE the TTL/checksum mutation.
- **A4/A5/B5 h2**: `maxCapsulePayload` (65535) against a peer-controlled `payloadLen` (overflow/OOM);
  fail-fast `mtu ≤ 16000` on h2; recvCh 64→8; window 1 GiB → 8 MiB (real backpressure).

**Idle/resource optimizations:**
- **B1 idle-suspend**: after `idle_timeout` (default 5m) the netstack + 4-6 goroutines + keepalive are torn down; brought up on demand.
- **B3/B2 allocations**: a reusable scratch for the outgoing datagram (h3 + h2) instead of make-per-packet
  (safe — quic-go/http2 copy the slice before returning, the writer is the only tx goroutine).
- **B4**: `idle_timeout` / `keep_alive_period` moved into the config.

**Documentation (group D):** removed the phantom `cwnd` (it broke strict-decode) and the dead `congestion_control`;
a warning about `network`=transport vs `network_list`=L4; the "Files"/"Data flow"/
"Risks" sections brought up to date; a package doc added.

**Verification:** `go build` (with_quic+with_gvisor+with_wireguard and stub), `go vet`, `gofmt -l`, `go test -race`
— all green. Lifecycle unit tests (generation guard, idempotent teardown, close guard) under -race.

---

## Phase 4 — TLS layer of h2 on the common `common/tls` (plan + baseline)

The baseline below was taken before the implementation and also serves as the reference point for
[SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) (auto-fragmentation on detour).

### Baseline (taken 2026-08-12, before the implementation)

Stand: a local `sing-box run` with separate mixed inbounds (one per leg),
the lower legs with `bind_interface: en0`, bypassing the production TUN. The endpoint is a real WARP
`162.159.199.118:8443`, `network: h2`, `sni: www.google.com` (config from the LxBox generator).

| leg | result |
|---|---|
| VLESS on its own | ✅ `ip=66.234.150.226` |
| masque h2 directly (en0) | ✅ `warp=on` |
| masque h2 **through detour (VLESS-FI)** | ❌ `tls handshake: EOF` after 17 s |
| masque h3 through detour | ✅ `warp=on`, 4/4 |

Threshold by ClientHello size through the broken leg: 1488 B — OK, 1502 B and above — hangs.
On the GB/FR nodes the same sizes pass. Reproduced with a bare `curl`/Go client without the core
⇒ the cause is outside sing-box (a PMTU black hole behind the detour server).

Fragmentation with the standard `tf.NewConn` through the same broken leg:

| mode | result |
|---|---|
| no fragmentation | ❌ FAIL, 12 s |
| `fragment` (packet-split) | ✅ OK, 0.6 s |
| `record_fragment` | ✅ **OK, 0.1 s** |
| both | ✅ OK, 0.6 s |

Post-handshake: an end-to-end 5 MB download through `masque + detour` (a healthy GB leg) —
`http=200`, 1.0 s. Tunnel records are ≈1300 B (one IP packet per `WriteData`),
they do not reach the threshold ⇒ fragmentation is needed only on the handshake.

### What to check AFTER implementing Phase 4

1. **Direct path regression**: masque h2 and h3 WITHOUT detour — `warp=on`, as in the baseline.
2. **Fragmentation is available and works**: masque h2 + `detour` to a known-broken node
   (FI/SE) with `record_fragment: true` — the tunnel comes up, `warp=on`, handshake < 1 s.
   Without the flag it still fails (expected until [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)).
3. **Pinning is not broken**: a substituted `public_key` → a clear pinning error, not a successful
   connect; `skip_cert_verify: true` still disables pinning.
4. **Inheritance of the common layer**: `sni` empty/non-empty, `skip_cert_verify`;
   the h3 path is not affected (it uses its own `quic-go` TLS).
5. **End-to-end traffic**: 5 MB through the detour tunnel, compare with the baseline row.
6. **`go test -race`** over `protocol/masque` + `transport/masque`, `gofmt -l`, `go vet`.

Measurements on live nodes can be reproduced only when a broken leg exists: a PMTU hole is
a property of a particular hosting provider. At the time of the baseline FI/SE were broken, GB/FR worked.

### RESULTS — Phase 4 (2026-08-12)

Live Cloudflare WARP `162.159.199.118:8443`, `network: h2`, `sni: www.google.com`.
The lower leg is a VLESS FI node with a confirmed PMTU hole (threshold ≈1490 B).

| scenario | was (baseline) | now |
|---|---|---|
| h2 directly (regression) | ✅ `warp=on` | ✅ `warp=on`, 0.4 s |
| h2 + detour, no flags | ❌ EOF 17 s | ❌ FAIL 15.2 s — **expected**: the default was not changed ([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)) |
| h2 + detour + `record_fragment` | — (no such field) | ✅ **`warp=on`, 0.3 s** |
| 5 MB through detour + `record_fragment` | — | ✅ `http=200`, 0.97 s (= healthy leg) |
| pinning on a substituted `public_key` | — | ✅ `masque: remote endpoint has a different public key than pinned` |

Moving to the common TLS layer did not weaken pinning — verified both by a unit test
(`h2_tls_client_lx_test.go`) and by a live connect with a valid but foreign P-256 key.

Build/static checks: `make -f Makefile.lx lx-build`, a build without `with_quic` (stub path),
`go vet`, `gofmt -l` — clean. `go test -race` over `protocol/masque`, `transport/masque`,
`transport/masque/connectip`, `option` — green.
