# ALGORITHM: 197 — MASQUE_PATH_PROBE

> 🌐 Русская версия: **[ALGORITHM.ru.md](ALGORITHM.ru.md)**.

**Feature:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

Status: section 2.1 is approved by the AI PM 2026-12-22, by the owner's delegation
([HISTORY](HISTORY.md)); the rest is approved by the owner 2026-12-22 together with the values of section 2.

## 1. Model

- **M1.** An endpoint `masque-client` has a tunnel over HTTP/3 or over HTTP/2.
  The upstream endpoint chooses the version: `version` 3 with fallback allowed
  starts with HTTP/3 and goes to HTTP/2 when HTTP/3 cannot be set up.
- **M2.** The probe adds one more reason to go to HTTP/2: the tunnel is set up,
  but the path loses full-size packets.
- **M3.** The state of the probe per endpoint: `unknown` → `fine` | `tight` |
  `silent`. It lives from one network change (or the start of the core) to the
  next one.
- **M4.** A ping is an ICMP echo request sent from the tunnel's own address
  through the tunnel. An answer is the echo reply with the same identifier and
  sequence number.

## 2. Values

| Value | | Source |
|---|---|---|
| Attempts of each ping | 3 | owner |
| Second repeat without a verdict | 15 s after the first repeat | owner |
| Full-size ping | an IP packet exactly as large as the MTU of the tunnel over HTTP/3 (after [196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md): `min(mtu, 1408)`); for WARP with IPv6 not smaller than 1310, [2.1](#21-the-ping-and-the-quic-packet-for-warp) | owner ("the whole mtu"); the lower bound for WARP: AI PM, 2026-12-22 |
| Small ping | an IP packet of 64 bytes for IPv4, 84 for IPv6 | approved by the owner 2026-12-22 |
| Wait for one attempt | 1 s | approved by the owner 2026-12-22 |
| Targets in one list | at most 8 | approved by the owner 2026-12-22 |
| `enabled` when the key is absent | `true` | approved by the owner 2026-12-22 |

### 2.1 The ping and the QUIC packet for WARP

WARP measures the path towards the client itself and does not put a TCP segment
into the tunnel when the segment and 53 bytes do not fit the UDP payload it found.
To keep the segments that small it lowers their size on the server's side. IPv6 has
a floor there: a path of IPv6 carries at least 1280 bytes, so the servers go on
sending 1280, and WARP drops them.

| Inner packet towards the client | Outer packet, IPv4 server | The path it needs |
|---|---|---|
| TCP segment over IPv6, 1280 | 1280 + 23 (or 24) + 28, but WARP asks for 53 instead of 23 | 1280 + 53 + 28 = **1361** |
| echo reply of 1280 | 1280 + 23 (or 24) + 28 | 1331 (1332) |
| echo reply of 1310 | 1310 + 23 (or 24) + 28 | **1361** (1362) |

The second number of an echo reply is for a packet number of two bytes instead of
one. For an IPv6 server every path is 20 bytes larger.

- **Z1.** The path TCP over IPv6 needs is 1361 with any `mtu` from 1280: with a
  larger one WARP lowers the segments down to 1280. So the ping is counted from
  1280, not from `mtu`: `mtu` + 30 would call a path of 1361–1380 tight with `mtu`
  1300, where downloads pass.
- **Z2.** Full-size ping = max(`mtu`, min(`mtu`, 1280) + 30), with `mtu` taken after the
  limit of 1408. It applies when `protocol` is `cf-connect-ip` and the endpoint has an
  IPv6 address. Any other endpoint keeps a ping of exactly `mtu`: another server
  need not have this rule and may not take a packet larger than its own MTU.
- **Z3.** When the ping is larger than `mtu`, the QUIC connection starts with a
  packet of max(`mtu` + 51, ping + 42). 42 bytes are the headers on a fresh connection:
  1 + 20 + 2 + 16 + 1 + 1 + 1 ([196](../196-MASQUE_H3_MTU_LIMIT/SPEC.md)). Without that
  QUIC refuses the ping until it has measured the path.
- **Z4.** An `initial_packet_size` from the config is not changed. When it is smaller
  than ping + 42, the ping stays at `mtu`.

| `mtu` | Ping, was | Ping, is | First QUIC packet, was | First QUIC packet, is |
|---|---|---|---|---|
| 1280 | 1280 | 1310 | 1331 | 1352 |
| 1300, the default of WARP | 1300 | 1310 | 1351 | 1352 |
| 1360 | 1360 | 1360 | 1411 | 1411 |
| 1408 | 1408 | 1408 | 1452 | 1452 |
| 1440 | 1408 | 1408 | 1452 | 1452 |

The ping larger than the MTU of the tunnel does not pass through the endpoint's
device: the probe writes it into the session and takes the answer before the
device.

## 3. When the probe runs

- **W1.** The list of the endpoint: its own `path_probe.targets` if the endpoint
  has a `path_probe` block, else `lx.masque.path_probe.targets`.
- **W2.** No probe when any of these holds: the list is empty; the endpoint has
  `"path_probe": false`; the endpoint uses the shared list and
  `lx.masque.path_probe.enabled` is `false`; `version` is 2;
  `disable_version_fallback` is set.
- **W3.** The probe starts when a tunnel comes up over HTTP/3 and the state is
  `unknown`.
- **W4.** A target of a family the tunnel has no address of is left out. If
  nothing is left, the state becomes `silent` with no repeats.
- **W5.** The tunnel carries traffic while the probe runs; the probe holds
  nothing back.

## 4. One probe

- **P1.** For every target at once: send the small ping, wait, up to 3 attempts,
  stop at the first answer.
- **P2.** For every target at once, without waiting for P1: send the full-size
  ping the same way. An ICMP "packet too big" produced for it, by the core or
  by the path, ends the attempts for that target as "did not come back".
- **P3.** The judge is the first target in list order whose small ping came
  back. The probe does not wait for targets later in the list once the judge has
  both results.
- **P4.** The judge's full-size ping came back → `fine`. It did not → `tight`.
- **P5.** No small ping came back from any target → no verdict.
- **P6.** If the tunnel goes down during the probe, the probe is dropped and the
  state stays as it was.

## 5. After the probe

- **A1.** `fine`: nothing changes. No more probes until the state is reset.
- **A2.** `tight`: the endpoint closes the tunnel and opens it over HTTP/2, the
  same way as after a failed HTTP/3 setup. While the state is `tight`, every
  reconnect goes over HTTP/2 at once. One WARN line per move.
- **A3.** No verdict, first time: the endpoint waits for any inbound packet from
  the tunnel and then runs the probe again (repeat 1).
- **A4.** No verdict after repeat 1: repeat 2 starts 15 seconds after repeat 1
  started.
- **A5.** No verdict after repeat 2: the state becomes `silent`, no more probes.
- **A6.** A reconnect over HTTP/3 while the state is `unknown` with repeats
  left starts the probe anew and keeps the count of repeats.

## 6. Reset

- **R1.** A network change reported by the core's network monitor, and a restart
  of the core, set the state to `unknown` and the count of repeats to zero.
- **R2.** After a reset from `tight` the endpoint goes back to its configured
  order: HTTP/3 first.
- **R3.** A config reload that creates the endpoint anew is a restart for it.

## 7. Invariants

- **I1.** The probe never moves an endpoint that was told to stay on HTTP/3.
- **I2.** Without an answer to a small ping the probe never changes the version.
- **I3.** At most three probes between two resets.
- **I4.** No ping is sent to an address that is not in the list.
- **I5.** A verdict of one endpoint does not touch another.

## 8. Scenarios

| # | Situation | Result |
|---|---|---|
| 1 | An ordinary path, the first target answers both pings | `fine`, HTTP/3 |
| 2 | A tight path, the first target answers the small ping only | `tight`, HTTP/2, WARN |
| 3 | The first target is silent, the second answers both | `fine` by the second |
| 4 | The first target answers the small ping late, on attempt 3; the second answered at once | the first is the judge: list order, not speed |
| 5 | A tunnel without internet, the list has only public addresses | no verdict three times, `silent`, HTTP/3 |
| 6 | Everything is silent at start, traffic appears a minute later | repeat 1 on the first inbound packet |
| 7 | `tight`, then Wi-Fi changes to a mobile network | reset, HTTP/3, a new probe |
| 8 | `tight`, the HTTP/2 connection drops and comes back on the same network | HTTP/2 at once, no probe |
| 9 | A tunnel with an IPv4 address only, the list has one IPv6 target | `silent`, no ping |
| 10 | `disable_version_fallback: true` on a tight path | no probe, HTTP/3 |

## 9. Insertions and tests

- New lx files next to `protocol/masque/client_lx.go` and
  `option/masque_client_lx.go`; the key `path_probe` in `option/lx.go`
  (`LXMASQUEOptions`). Insertions in upstream files are `// lx:` blocks: the
  place where the endpoint learns that the tunnel is up and over which version,
  and the place where it chooses the version for a reconnect.
- Tests: the rules of sections 3–6 on a tunnel replaced by a stub that answers
  or drops pings by size; scenarios 1–10 by number; the config checks.
- A stand: a path with MTU 1280 under the tunnel (acceptance 1–2 of the SPEC).
