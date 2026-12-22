# TASKS: 133 — TRUSTTUNNEL_OUTBOUND

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [018-TRUSTTUNNEL](../../FEATURES/018-TRUSTTUNNEL/FEATURE.md) · plan — [PLAN.md](PLAN.md)

The `with_trusttunnel` tag is in `LX_TAGS` since 2026-10-16 — the type is in desktop and router binaries; in the AAR since v1.14.4-lx.31 (2026-11-05).

- [x] 1. Core, common part: `wire.go` (the `_udp2` frame codec of both sides, bounds, a truncated frame → `io.ErrUnexpectedEOF`), `auth.go`, `errors.go`, `useragent.go`
- [x] 2. H2 client: one session on an `http2.ClientConn`, ALPN `h2` check, `StrictMaxConcurrentStreams`, no PING; `DialContext` returns the conn after 200, otherwise `*StatusError`
- [x] 3. H3 client under `with_quic` (`qtls.Dial`, ALPN `h3`, congestion control, no keepalive) and the `ErrQUICNotIncluded` stub
- [x] 4. Session: lazy opening, idle teardown without open streams, a 3 s stale budget + one rebuild, event-driven health check (30 s / 7 s), 403/404/405/407 and GOAWAY `0x1F` tear the session down, waiting for a slot instead of a second session, `Reset`
- [x] 5. `PacketConn` over `_udp2`: zero source, a domain is an error, a broken frame closes the stream
- [x] 6. Core tests: codec (IPv4/IPv6, maximum, truncated, too long, the `::/96` limit), Basic with padding, `StatusError`, user-agent; end-to-end H2 and H3 against `Service`: TCP echo, UDP two streams, 407 → a new session, `_check`, deferred 502/300, 400 and 404, the stream limit without a second session, a stale session, idle teardown, health check (H2 — also a failed check)
- [x] 7. `option/trusttunnel.go`: `TrustTunnelOutboundOptions`; the global default for `idle_timeout` — per the decision Q7
- [x] 8. `protocol/trusttunnel/outbound.go`: §3 validation, TLS, dial fields, UDP resolve (R2), `Start`/`Close` (R4), `InterfaceUpdated` → `Reset` (R5), `AppName` (Q10)
- [x] 9. `include/trusttunnel{,_stub}.go`; marked lines in `include/registry.go` and `constant/proxy.go` — in one commit 966f67248 together with the implementation (the marked blocks are visible separately in the diff)
- [x] 10. Builds and `go vet`: without the tag, with the tag, with the tag without `with_quic`, the AAR — green on 2026-10-16: without the tag, `with_trusttunnel` without `with_quic`, the full `LX_TAGS` (darwin/arm64, linux/arm64, windows/amd64, `CGO_ENABLED=0`), `go vet` under three sets; the AAR `sharedTags` does not carry the tag (grep), the AAR was built by lx-release on the tag lx.21
- [x] 11. The `lx-test/trusttunnel/` stand against the official endpoint: HTTP(S) over TCP, DNS over UDP, a large UDP frame, H2 and H3, a wrong password, idle/stale (`client_listener_timeout_secs`, DROP), `detour` and `chain`, no packets while idle — taken 2026-10-15/16 (endpoint 1.1.0, client 1.1.11, loopback; the protocol is in the stand's README):
  - a large UDP frame: a 9100-byte echo there and back (the sender's ceiling is macOS `net.inet.udp.maxdgram` 9216, not the tunnel) over H2 and H3, to the endpoint and to our inbound;
  - stale: an endpoint with `client_listener_timeout_secs = 5`, a 10 s pause — the first dial 3 ms, the session rebuilt before CONNECT (the close was noticed), no errors (H2 and H3); a NAT-drop imitation by freezing the stream in `relay.py` — CONNECT runs into the 3.0 s budget, a rebuild, 200 (H2 and H3); `urltest` through the node with the session closed by the server — `available`, no false failure;
  - `detour` through `socks` to a neighboring sing-box — H2 (TCP) and H3 (UDP ASSOCIATE); `chain` of both orders: `["socks-hop", "tt-out"]` (`clone created: tt-out@1`) and `["tt-out", "socks-hop"]`;
  - 2 min of idle with a live session: the relay counter saw not a single byte in either direction, H2 and H3 × `health_check` on/off; idle teardown on the 5th minute — over H2 one TLS alert each way, over H3 silent;
  - a defect found and fixed: the QUIC `MaxIdleTimeout` was equal to `idle_timeout`, and a silent open stream over H3 died after the window (over H2 — no); now 600 s (the server's number), the window is applied only by `idleWatcher`; the `IdleTeardown` test is extended with an echo after a pause.
  - not taken: §6.7 live server.
- [x] 12. `docs-lx/protocols-transports.md` and `.ru.md`: the section, the mapping table, the DNS asymmetry, the IPv6 `::/96` limit
- [x] 13. The H2 fingerprint (R13): a preamble like Chrome's within `x/net/http2` — `newHTTP2Transport` (`http.HTTP2Config` windows 6291456 / 15663105 + `http2.ConfigureTransports`, `MaxHeaderListSize` 262144, `MaxDecoderHeaderTableSize` 65536); `TestHTTP2Preface` reads from the wire SETTINGS `2:0;4:6291456;5:16384;6:262144;1:65536` and `WINDOW_UPDATE 15663105`; the stand 2026-10-16: `check-out` over H2 to the official endpoint is green, also with `tls.utls` `chrome`
- [x] 14. The owner's decisions on Q7–Q11 — implemented per the spec's proposals, accepted together with the lx.21 release and the live check of 2026-10-29
- [x] 15. The tag in `LX_TAGS` (R9) — 2026-10-16, the owner's decision: it ships in the next release; the release note is a subsection in the draft `docs-lx/releases/v1.14.3-lx.21.md`
- [x] 16. Task status I (2026-10-29, verified by the owner on a live setup; §6 item 7 closed); the report is the SPEC status line and the lx.21 release notes, a separate IMPLEMENTATION_REPORT was not written
