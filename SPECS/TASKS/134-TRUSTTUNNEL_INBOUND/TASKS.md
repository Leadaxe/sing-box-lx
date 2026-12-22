# TASKS: 134 — TRUSTTUNNEL_INBOUND

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [018-TRUSTTUNNEL](../../FEATURES/018-TRUSTTUNNEL/FEATURE.md) · plan — [PLAN.md](PLAN.md)

The `with_trusttunnel` tag is in `LX_TAGS` since 2026-10-16 — the inbound is in desktop and router binaries; in the AAR since v1.14.4-lx.31 (2026-11-05).

- [x] 1. `Service`: the H2 accept loop (TLS → ALPN `h2` → `http2.Server.ServeConn`, 1000 streams, idle 600 s), HTTP/1.1 is not served, `UpdateUsers`, `Close`
- [x] 2. `ServeHTTP`: 404 on a non-CONNECT without `proxy-authenticate`; 407 + `proxy-authenticate`; `_check` → 200; `_icmp` → 404; an authority without a port → 400
- [x] 3. `ServerConn`: a deferred 200 on the first `Read`/`Write`; `Fail` → 502 + `X-Warning` 300/301/302; `Close` before the response → 502/300; no write after the handler returns
- [x] 4. `service_udp.go`: flows by the 4-tuple, a zero source → the session's address, reply frames under a mutex, the end of the stream closes the flows, a broken frame closes the stream
- [x] 5. `ServeQUIC` under `with_quic` (`qtls.ListenEarly`, 4096 streams, no 0-RTT, idle 600 s, congestion control) and the stub
- [x] 6. Core tests (shared with 133, H2 and H3): TCP, UDP two flows on one stream, 407 as a dial error, `_check`, a deferred 502, 400/404, 404 without `proxy-authenticate` on GET, no HTTP/1.1, 1000 (H2) / 4096 (H3) simultaneous streams
- [x] 7. `option/trusttunnel.go`: `TrustTunnelInboundOptions`
- [x] 8. `protocol/trusttunnel/inbound.go`: §3 validation, listeners by `network`, `RouteConnectionEx` with `onClose` → `Fail`, `RoutePacketConnectionEx`, metadata; `inbound_quic.go` — if needed
- [x] 9. Builds and `go vet`: without the tag, with the tag without `with_quic`, with both, the AAR — green on 2026-10-16: without the tag, `with_trusttunnel` without `with_quic`, the full `LX_TAGS` (darwin/arm64, linux/arm64, windows/amd64, `CGO_ENABLED=0`), `go vet` under three sets; the AAR `sharedTags` does not carry the tag (grep), the AAR was built by lx-release on the tag lx.21
- [x] 10. The stand: the official client and our outbound through the inbound (H2, H3, `auto` against H2-only, the client's ICMP), R4 with `sniff`, R7 `curl`, idle 600 s, route rules — taken 2026-10-15/16 (client 1.1.11, loopback):
  - `auto` against `network: tcp`: the client pings only `tcp://`, picks H2, both `curl`s pass; a large 9100-byte UDP frame from the client and from our outbound (H3);
  - R4 with `{"action": "sniff"}`: CONNECT to a closed port — the 200 has already gone out, the dial failed, the stream is closed, `curl` gets an error in milliseconds (our outbound H2/H3 and the official client), nothing hangs, the client keeps working;
  - idle 600 s (H2): an outbound with `idle_timeout: "0"`, a 640 s pause — the inbound closed the session, the next dial 7 ms with a transparent rebuild, no errors; H3 was not taken;
  - route: `inbound: tt-in` + `ip_is_private: true` → `reject` — a private target is rejected (`502` / `X-Warning: 300` at our outbound), the internet through the same inbound is alive;
  - not taken: the client's ICMP — the CLI client 1.1.11 has no ICMP knob.
- [x] 11. `docs-lx/protocols-transports.md` and `.ru.md`: the inbound section
- [x] 12. The owner's decisions on §7 — Q1–Q5 implemented per the proposals, accepted together with the lx.21 release; status I (2026-10-29, verified by the owner on a live setup); a separate IMPLEMENTATION_REPORT was not written
- [x] 13. The tag in `LX_TAGS` together with 133 — 2026-10-16 (the owner's decision)
