# Stand for `lx.sniff_guard`

> 🌐 Русская версия: **[README.ru.md](README.ru.md)**.

The stand checks the [`lx.sniff_guard`](../../SPECS/FEATURES/019-SNIFF_GUARD/FEATURE.md) protection on
loopback against the real Xray sniffer (`sniffing.destOverride: ["http","tls","quic"]`,
`routeOnly: false`). The scenarios come from
[SPEC 060](../../SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) §6.

The stand listens on `127.0.0.1`; the exception is the second HTTP origin for the WireGuard scenarios,
which sits on `SG_LAN_IP`. There is no TUN, no routes, no system proxy and no DNS change. The masquerade
SNI of the nodes is `decoy.invalid`: the name does not resolve, so a sniffer that replaces the
destination breaks the connection instead of taking it to someone else's host.

```bash
export SG_SINGBOX=/path/to/sing-box   # built from the working tree with LX_TAGS; default bin/sing-box
export SG_XRAY=/path/to/xray          # default bin/xray
export SG_WORK=/path/to/workdir       # configs, keys, logs; default .stand/ (gitignored)
lx-test/sniffguard/stand.sh gen       # self-signed srv.test certificate + server.json, xray.json
lx-test/sniffguard/stand.sh up        # HTTP origin, sing-box servers, Xray; prints the process status
lx-test/sniffguard/stand.sh list      # scenario names
lx-test/sniffguard/stand.sh run a-tls-clean 3   # client, 3 curls per node, sniff guard and Xray lines
lx-test/sniffguard/stand.sh check bad-persist-no-cache   # an error naming the key
lx-test/sniffguard/stand.sh down
```

Commands for manual mode, when the client has to live between steps (the label change of
hysteria2/tuic, `persist` with a restart):

- `client NAME` starts the client of a scenario, `client-down` stops it;
- `curl PORT N [URL]` makes N requests through a `mixed` inbound of the client, the timeout of one
  request is `SG_CURL_TIMEOUT` (12 s);
- `capture NAME [N]` writes the first N datagrams of client NAME to `capture.hex` (the source of `i1`),
  the sink is `127.0.0.1:28540`;
- `status` shows which processes of the stand are alive.

## Roles and ports

| Port | What |
|---|---|
| 28580/tcp | HTTP origin (`python3 -m http.server`), the final target of `curl` |
| 28501/tcp | trojan + TLS (sing-box) |
| 28502/udp, 28503/udp | hysteria2, tuic (sing-box) |
| 28510/tcp | `vless` inbound in Xray with sniffing — stand A, "relay": the node goes through `detour` |
| 28521/tcp, 28522/udp, 28523/udp | `dokodemo-door` in Xray with a fixed destination of 28501/28502/28503 and the same sniffing — stand B, "direct path": a node without `detour`, a kernel socket |
| 28530/udp | `wireguard` inbound in Xray without sniffing — a plain WireGuard server for the AWG scenarios |
| 28540/udp | `stand.sh capture`: the sink for the client's first datagrams |
| `SG_LAN_IP`:28581/tcp | the second HTTP origin, the `curl` target through the WireGuard tunnel |
| 28600+ | `mixed` inbounds of the client, one per node |

The WireGuard server is Xray, not sing-box: a sing-box endpoint listens on `*:port`, its bind ignores
`inet4_bind_address`. The gVisor stack of the WireGuard server drops inner packets to `127.0.0.1` as
martian; the symptom is a false dial timeout. So the target behind the tunnel is a second origin on the
first non-loopback IPv4 of the host (`SG_LAN_IP`, by default `ipconfig getifaddr en0`). The outer UDP of
WireGuard and the client inbounds stay on `127.0.0.1`.

`dokodemo-door` emulates the direct path without pf: for the client it is an ordinary kernel socket to
`127.0.0.1`, and the sniffer sits on it like a transparent proxy on a router. Freedom in Xray blocks
private addresses by default, so the config carries `finalRules` that allow `127.0.0.0/8` and `::1/128`
(the key is present in the Xray 26.7.28 snapshot too).

The scenarios are the `S` dictionary in `gen.py`. The prefix of a name says what is checked:

| Prefix | What is checked |
|---|---|
| `a-` | the path through the relay |
| `b-` | the direct path |
| `p2-` | protection is on and there is no sniffer: the connection goes through |
| `bad-` | a config that `check` must reject |
| `awg-` | WireGuard control without a sniffer |
| `cap-` | a source for `capture` |

The AWG node is `jc 4/40/70` with `ip: quic`, `id: decoy.invalid`, `ib: chrome` (as in
[HISTORY 060](../../SPECS/TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/HISTORY.md) §6.2) or static `i1`/`i2`
from `capture.hex`. The client log of an AWG scenario is at trace level: the AWG decoy line is written at
that level.

## TLS and QUIC results

Run of 2026-11-13: Xray 26.7.28, core `6504471ea` with `LX_TAGS`.

| Scenario | Result |
|---|---|
| A-TLS without the block | 0 of 3; Xray `sniffed domain: decoy.invalid`, `failed to open connection to tcp:decoy.invalid:28501`, the client gets `EOF` after ~1 s |
| A-TLS `record_fragment` / `delay` / `fragment` | 3 of 3 each; 0.03 / 0.36 / 0.56 s; Xray routes to `127.0.0.1:28501` |
| A-TLS `{"vless":"clean"}` | 3 of 3; first curl 1.07 s: `failed without protection (EOF), retrying with protection` and Info `clean -> suspect` in the same dial |
| A-TLS control node `localhost` | on `suspect` 3 of 3; on `clean` 2 of 2 without protection (`sniffed domain: localhost`), it does not move the label — the masqueraded node after it fails first and teaches `clean -> suspect` |
| A-TLS `persist` | run 1 teaches `clean -> suspect`; after a restart the first curl takes 0.04 s, with no failed attempt |
| A-TLS `record_fragment: false` | 0 of 3 (sniffed); with `override: true` 3 of 3 |
| A-QUIC without the block | hysteria2 0 of 3, tuic 0 of 3 |
| A-QUIC `decoy_first_byte` | 3 of 3 and 3 of 3 |
| A-QUIC `{"vless":"clean"}` | only the third curl goes through, see below the table |
| A-QUIC `delay` | 3 of 3 and 3 of 3; the ClientHello takes two Initials (1250 B for hysteria2, 1280 B for tuic), the second is delayed by 300 ms |
| B-TLS without the block | 0 of 3 |
| B-TLS default map + `record_fragment` | 3 of 3; first curl 1.08 s, `tls path direct: clean -> suspect` |
| B-TLS `{"direct":"suspect"}` + `record_fragment` / `delay` / `fragment` | 3 of 3 each; 0.03 / 0.35 / 0.57 s |
| B-QUIC without the block | 0 of 2 and 0 of 2 |
| B-QUIC `decoy_first_byte` + `{"direct":"suspect"}` | 2 of 2 and 2 of 2 |
| P2 without a sniffer, every method under `suspect` | trojan `record_fragment`/`fragment`/`delay`, hysteria2 and tuic `decoy_first_byte`/`delay` — all 2 of 2 |
| `check` | all working configs pass; `lx.quic_sniff_decoy`, `outbound_type: []`, `persist` without `cache_file` give an error naming the key |

A-QUIC with the `clean` label learns on the second connection:

1. curl 1 times out after 12 s.
2. curl 2 joins the same hanging dial and fails 15 s after its start.
3. curl 3 opens a new connection: `failed without protection, next dial goes with protection`. It goes
   out with the decoy and gets through.

The label stays `clean` until the node opens its next new connection; a live connection survived 45 s of
idling. After a server restart the reconnect gave Info `clean -> suspect`, and tuic on the same relay got
through on the first attempt.

`fragment` protects the direct path through a pause. An ACK on loopback arrives in under 20 ms, and
upstream's `writeAndWaitAck` (`common/tlsfragment/wait_darwin.go`, same in `wait_linux.go`) then sleeps
for `fragment_fallback_delay` (500 ms) — "under transparent proxy". The pause exceeds Xray's 200 ms
budget, hence 0.57 s per handshake.

## AmneziaWG results

Run of 2026-11-13, the same Xray and core.

| Scenario | Result |
|---|---|
| `awg-plain-none` / `awg-plain-quic` / `awg-relay-none` (control) | 3 of 3 each: no relay and no masquerade, no relay with `ip: quic`, through the relay without masquerade |
| `a-awg-noguard` without the block | 0 of 3; Xray `sniffed domain: decoy.invalid`, `failed to open connection to udp:decoy.invalid:28530` |
| `a-awg-decoy` default map | 3 of 3; trace `amneziawg: sniff decoy datagram sent ahead of the masquerade burst`, Xray `default route for udp:127.0.0.1:28530` |
| `a-awg-clean` `{"vless":"clean"}` | 0 of 3, no `sniff guard` lines: AWG does not move the label |
| `a-awg-hy2-clean` (shared label, `persist`) | AWG gets through after hysteria2 has moved the label, see below the table |
| `a-awg-delay` `quic.method: delay` | 0 of 3, as without the block: there is no decoy, Xray replaces the destination |
| `awg-plain-i1` / `a-awg-i1-noguard` / `a-awg-i1-decoy` | `i1`+`i2` are two hysteria2 Initials (1250 B each, one DCID) from `capture cap-hy2`: without the relay 3 of 3, through the relay without the block 0 of 3 (`udp:decoy.invalid`), with `decoy_first_byte` 3 of 3 |

`a-awg-hy2-clean` step by step:

1. AWG: 0 of 2.
2. hysteria2 teaches `clean -> suspect`; AWG on the old socket: 0 of 1.
3. WireGuard self-heal (`rebound socket for self-heal (trigger=early)`) opens a new socket. It reads
   `suspect` and goes with the decoy: 3 of 3.
4. After a client restart the label comes from the cache: the first AWG socket has the decoy, 3 of 3.

A new AWG socket appears only on a rebind. The `early` self-heal fires after three unanswered
initiations once traffic to the node has stopped, at most once in 90 s: every new packet resets the
attempt counter. Under continuous curls every 12 s there was no rebind.
