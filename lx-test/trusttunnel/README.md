# TrustTunnel stand

> 🌐 Русская версия: **[README.ru.md](README.ru.md)**.

The stand checks the [`trusttunnel` outbound and inbound](../../SPECS/FEATURES/018-TRUSTTUNNEL/FEATURE.md)
on loopback against the official TrustTunnel binaries: the endpoint (Rust, `TrustTunnel/TrustTunnel`)
and the CLI client (`TrustTunnel/TrustTunnelClient`). The scenarios come from section 6 of
[SPEC 133](../../SPECS/TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.md) (outbound) and
[SPEC 134](../../SPECS/TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.md) (inbound).

Everything listens on `127.0.0.1` only. The client runs as a SOCKS5 proxy: no TUN, no routes, no kill
switch and no system DNS change. The releases are signed with AdGuard's key
`28645AC9776EC4C00BCE2AFC0FE641E7235E2EC6`, and `stand.sh install` verifies the signatures; it needs
`gh` and `gpg`.

## Contents

- [Running](#running)
- [Parameters](#parameters)
- [Roles](#roles)
- [Helper scripts](#helper-scripts)
- [Results: the official client and endpoint](#results-the-official-client-and-endpoint)
- [Results: our outbound and inbound](#results-our-outbound-and-inbound)
- [Results: long and negative scenarios](#results-long-and-negative-scenarios)

---

## Running

The official client against the official endpoint:

```bash
lx-test/trusttunnel/stand.sh install     # download and verify the binaries into bin/ (gitignored)
lx-test/trusttunnel/stand.sh gen         # tt.test certificate + configs in .stand/ (gitignored)
lx-test/trusttunnel/stand.sh up          # endpoint 127.0.0.1:24441 (TCP = h2, UDP = h3) + HTTP origin 24443
lx-test/trusttunnel/stand.sh client-up   # the official client, SOCKS5 on 127.0.0.1:24442
lx-test/trusttunnel/stand.sh check       # curl through the client: trusttunnel-stand-ok and 200 from example.com
lx-test/trusttunnel/stand.sh down        # stop the endpoint, the origin and the client
```

Our sing-box; the stand builds its own binary from the working tree with `LX_TAGS`:

```bash
lx-test/trusttunnel/stand.sh build       # LX_TAGS (with_trusttunnel included) -> bin/sing-box (nice 15, -p 4)
lx-test/trusttunnel/stand.sh sb-out      # our trusttunnel outbound, mixed on 127.0.0.1:24444
lx-test/trusttunnel/stand.sh check-out   # curl through it: the private origin and example.com
lx-test/trusttunnel/stand.sh sb-in       # our trusttunnel inbound 127.0.0.1:24445 (h2 + h3)
                                         # + the official client (client-sb.toml), SOCKS5 on 24446
lx-test/trusttunnel/stand.sh check-in    # curl through the official client into our inbound
lx-test/trusttunnel/stand.sh sb-down     # stop sb-out, sb-in and client-sb; down leaves them running
```

`stand.sh status` shows which processes are alive, `stand.sh logs [N]` prints the log tails.

## Parameters

Set through environment variables.

| Variable | Default | What it sets |
|---|---|---|
| `TT_PORT` | 24441 | port of the official endpoint |
| `TT_SOCKS_PORT` | 24442 | SOCKS5 of the official client |
| `TT_HTTP_PORT` | 24443 | HTTP origin |
| `TT_SNI` | `tt.test` | certificate name |
| `TT_USER` / `TT_PASS` | `lx` / `lx-stand-secret` | credentials |
| `TT_CLIENT_PROTO` | `http2` | `http2` or `http3` for the official client: before `gen`, for `sb-in` at start |
| `ENDPOINT_VER` / `CLIENT_VER` | `v1.1.0` / `v1.1.11` | versions of the official binaries |
| `TT_SB_OUT_PORT` | 24444 | `mixed` in front of our outbound |
| `TT_SB_IN_PORT` | 24445 | our inbound |
| `TT_SB_SOCKS_PORT` | 24446 | SOCKS5 of the official client connected to our inbound |
| `TT_OUT_TARGET` | `endpoint` | where our outbound points: `endpoint` or `inbound` |
| `TT_OUT_QUIC` | 0 | `1` switches our outbound to HTTP/3 |
| `TT_OUT_PASS` / `TT_CLIENT_PASS` | same as `TT_PASS` | a wrong password for the negative checks |

The stand writes the configs `sb-out.json`, `sb-in.json`, `client-sb.toml` and the logs `sb-out.log`,
`sb-in.log`, `client-sb.log` to `.stand/` anew at every start.

## Roles

- **Our outbound**, `sb-out`: `server: 127.0.0.1`, `server_port: 24441` (24445 with
  `TT_OUT_TARGET=inbound`), `tls.server_name: tt.test`, `tls.certificate_path: .stand/cert.pem`. A
  `mixed` inbound on 24444 stands in front of it. The route has a `resolve` action (`ipv4_only`), and the
  DNS server is UDP `1.1.1.1` with `detour` through the outbound itself, so `curl --socks5-hostname`
  exercises the UDP path (`_udp2`) too.
- **Our inbound**, `sb-in`: `trusttunnel` on 127.0.0.1:24445, both `network` values (TCP = h2,
  UDP = h3), the same certificate and the same user, the exit is `direct`. The official client for it is
  `client-sb.toml`, a copy of `client.toml` with address 24445 and SOCKS5 on 24446.
- **The official endpoint** runs with `allow_private_network_connections = true`, otherwise the loopback
  origin gets 502 and `X-Warning: 301`.
- **The official client** opens `_udp2` only on UDP ASSOCIATE (a DNS query over SOCKS5 UDP), not on
  `curl --socks5-hostname`.

> ⚠️ The official client in SOCKS5 mode does not tunnel loopback destinations: a `curl` to
> `127.0.0.1:24443` through it bypasses the tunnel, and the origin line of `check` does not prove the
> tunnel. Request `http://localhost:24443/` with `--socks5-hostname`: the domain goes into the
> `CONNECT`. `check-in` does that.

## Helper scripts

- `relay.py <port> <target port> [log]` is a counting TCP and UDP relay on 127.0.0.1. It logs every
  forwarded chunk with a timestamp: a replacement for tcpdump, which needs root on macOS. `SIGUSR1`
  freezes the existing flows: data is dropped while the sockets stay open, as with an expired NAT
  mapping; new connections and new UDP ports work. `SIGUSR2` lifts the freeze.
- `udp_assoc.py <socks> <dest> <size> [timeout]` is SOCKS5 UDP ASSOCIATE: one datagram of the given size
  and a comparison of the echo. `udp_assoc.py --udp-echo <port>` is a UDP echo server.

## Results: the official client and endpoint

Run of 2026-10-15, endpoint 1.1.0, client 1.1.11.

- Both checks pass over H2 and over H3 (`TT_CLIENT_PROTO=http3`).
- Headers of the official client on macOS: `user-agent: Mac trusttunnel_client` on
  `CONNECT host:port`, `user-agent: Mac unknown` on `CONNECT _check`. The health check goes right after
  the first `CONNECT` of a connection (the "new connection" event, requirement R6 of SPEC 133).
- The endpoint with `--logfile` and `-l debug` does not fill the file; look at `client.log`.

## Results: our outbound and inbound

Run of 2026-10-15, sing-box `1.14.3-lx.1` with `with_trusttunnel`.

- Our outbound → the official endpoint, H2 and H3: both `curl` requests pass. The DNS query for
  `example.com` goes through `_udp2` (the log has `outbound packet connection to 1.1.1.1:53` at
  `tt-out`), and so does SOCKS5 UDP ASSOCIATE through `mixed`.
- Our outbound → our inbound, H2 and H3: the same.
- The official client → our inbound, `http2` and `http3`: 200 on `CONNECT _check`, on
  `CONNECT host:port` and on `CONNECT _udp2` with SOCKS5 UDP ASSOCIATE; the client sends the source
  address in the frame.
- A wrong password at our outbound: `trusttunnel: server responded 407 Proxy Authentication Required` as
  a dial error, H2 and H3, with the endpoint and with our inbound.
- A wrong password at the official client: 407 and `proxy-authenticate`, the client exits. Our inbound
  logs `process connection from 127.0.0.1:…: authentication failed` without credentials.
- `CONNECT` to a closed port: the endpoint and our inbound give `502 Bad Gateway: 300 - Connection failed
  for some reason` from the dial.
- `curl -k https://127.0.0.1:24445/` gets `HTTP/2 404` with an empty body and no `proxy-authenticate`;
  with `--http1.1` the connection is closed.

## Results: long and negative scenarios

Run of 2026-10-16, items 4–6 of section 6 in SPEC 133 and items 3–7 of section 6 in SPEC 134.

- **A large UDP frame**: a 9100-byte echo both ways over H2 and H3, to the endpoint and to our inbound,
  from our outbound and from the official client. The ceiling is set by the sender
  (`net.inet.udp.maxdgram`, 9216 on macOS), not by the tunnel.
- **A session closed by the server**: a second endpoint with `client_listener_timeout_secs = 5`, a pause
  of 10 s. The first dial takes 3 ms, the session is rebuilt before CONNECT, there are no errors (H2 and
  H3). `urltest` through such a node reports `available`.
- **A NAT drop**, the freeze in `relay.py`: CONNECT on the frozen session hits the 3.0 s budget, then a
  rebuild and 200 (H2 and H3).
- **600 s of idling at our inbound**: an outbound with `idle_timeout: "0"`, a pause of 640 s. The inbound
  closed the session, the next dial takes 7 ms with no error (H2).
- **`detour` and `chain`**: `detour` through `socks` to a neighbouring sing-box (H2 over TCP, H3 over UDP
  ASSOCIATE); `chain` in both orders, `["socks-hop", "tt-out"]` and `["tt-out", "socks-hop"]`.
- **2 min of idling** with a live session: the relay saw no bytes in either direction, H2 and H3,
  `health_check` on and off. In the 5th minute of idling the session closes: over H2 with one TLS alert
  each way, over H3 with no packets, the socket closes without CONNECTION_CLOSE.
- **A silent stream over H3**: the stand found a defect — QUIC `MaxIdleTimeout` was equal to
  `idle_timeout`, and an open silent TCP connection died after that window, unlike over H2. Fixed:
  `MaxIdleTimeout` is 600 s, only `idleWatcher` applies the window; the core's `IdleTeardown` test gained
  an echo after the pause.
- **`sniff` on the inbound**: CONNECT to a closed port — 200 has already been sent, the dial failed, the
  stream is closed. `curl` gets an error within milliseconds (our outbound over H2 and H3, the official
  client; the client keeps working afterwards).
- **The official client with `upstream_protocol = "auto"`** against an inbound with `network: tcp`: the
  client pings only `tcp://`, picks H2 and works.
- **A route rule** `inbound: tt-in` + `ip_is_private: true` → `reject`: the private target is refused
  (our outbound sees `502` / `X-Warning: 300`), the internet through the same inbound works.

The stand does not cover: a live server (item 7 of section 6 in SPEC 133), ICMP at the client (CLI 1.1.11
has no such setting), 600 s of idling over H3.
