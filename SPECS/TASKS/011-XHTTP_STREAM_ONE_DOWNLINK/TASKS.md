# TASKS — 011-XHTTP_STREAM_ONE_DOWNLINK

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

## Preparation
- [x] Branch `lx-xhttp-streamone` from `lx` (the name `lx/xhttp` is impossible — the ref `lx` is already a leaf)

## stream-one fix (the main bug)
- [x] `client.go` `requestURL`: branch `len(elem)==0` → `fullPath = c.path` (bare path, no trailing slash)
- [x] `conn.go` `dialStreamOne`: `c.requestURL(sessionID)` → `c.requestURL()` (bare `<path>`, no sessionId)
- [x] Do not touch the stream-up/packet-up URL — sessionId is legitimate there (covered by `url_test.go`)

## mode=auto as in Xray
- [x] `client.go` `Client`: added the field `realityEnabled bool`
- [x] `reality_detect.go`: REALITY detection by the type name of tlsConfig (with KTLS unwrapping), without importing with_utls types → set in `NewClient`
- [x] `client.go` `DialContext`: split out `case modeAuto` — reality→`dialStreamOne`, otherwise→`dialPacketUp`; `modePacketUp` separately
- [x] Unit test for REALITY detection (`reality_detect_test.go`): reality/ktls(reality)→true; uTLS/STD/nil→false

## Isolation / build tags
- [x] A `with_xhttp` build WITHOUT `with_utls` compiles (no hard link between tags)
- [x] A build with the full LX_TAGS — ok (`lx-build`)

## Configs / checks
- [x] `lx-test/config/xhttp_reality.json` (`mode:stream-one`) — `sing-box check` green
- [x] New `lx-test/config/xhttp_auto_reality.json` (`mode:auto`) — `check` green
- [x] `go vet` (lx tags) on `transport/v2rayxhttp` — clean
- [x] `gofmt -l` on the touched files — empty
- [x] `go build ./...` without tags — ok (xhttp absent)

## Live — ⚠️ POSTPONED (no access to a node; accepted on synthetic tests, open TODO)
- [x] A real Xray reality-XHTTP node: `mode:stream-one` — handshake + DNS + HTTPS + download — covered by the live run of 002 v2 (4 real XHTTP nodes, see TASKS.md of [task 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md))
- [x] The same node `mode:auto` — identical result (resolves to stream-one) — covered by the live run of 002 v2 (4 real XHTTP nodes, see TASKS.md of [task 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md))
- [x] Regression: `mode:packet-up` on a packet-up node still works — covered by the live run of 002 v2 (4 real XHTTP nodes, see TASKS.md of [task 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md))

## Closing
- [x] TASKS reflect the facts (`[x]`)
- [x] IMPLEMENTATION_REPORT.md (root of the bug, fix, synthetic tests; live — caveat stated plainly)
- [x] Update the [002 IMPLEMENTATION_REPORT](../002-XHTTP_CLIENT_TRANSPORT/IMPLEMENTATION_REPORT.md): stream-one fixed on synthetic tests (link to 011)
- [x] Status → `C` (SPEC.md header + Roadmap; accepted on synthetic tests, live — an open TODO in the REPORT)
- [ ] (opt.) Close the GH issue for the complaint — a comment with a link to the commit (lx memory)
