# TASKS: 060 — TLS_FRAGMENT_AUTO_ON_DETOUR (`lx.sniff_guard`)

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

Contracts and waves — [PLAN.md](PLAN.md). The `[x]` mark is set after the fact, after review.

## Wave 1 — foundation (parallel)

- [x] **A. `option`** — `lx.sniff_guard`: structures, strict parsing, errors that name the key
      (`outbound_type` — `true`, `[]`, unknown type; unknown value and a group in the map;
      `delay` ≤ 0; unknown key), canonicalization (no method in both sections = no block),
      resolved types from PLAN §2, schema; tests, including `[]` on raw JSON.
- [x] **B. `common/lxsniffguard`** — labels, start states, pending pair (10 min, one dial),
      probe for descent (10 min window per key), right to move the label only for a node with a
      mismatched SNI, personal refusal (symmetric, 10 min window per node), handshake mark,
      `Node.Dial` with a fast retry, `Peek`/`Report`, network change, `persist` through the
      `Cache` interface with a fingerprint, info lines for transitions; the SNI mismatch
      function by the FEATURE table; unit tests for SPEC §6 "label" and "label life".
- [x] **D. Documentation** — `docs-lx/lx-config.md` and `.ru.md` §13 for `lx.sniff_guard`; an
      entry in `docs-lx/lx-changelog.md` about the removed default under `detour`, with a ready
      replacement block.

## Wave 2 — TLS and wiring

- [x] **C1.** `box_lx.go`: collect `NodeInfo` / `CarrierInfo` from options, create the `Guard`,
      register it in the context; load-time checks (unknown type in a map, `persist` without
      `cache_file`); subscription to network change; `persist` bucket in the cache file.
- [x] **C2.** Outbound wrapper at registration: `DialContext` and `ListenPacket` through
      `Node.Dial`; a list of type checks on `adapter.Outbound` in the core and proof that the
      wrapper breaks none of them (lifecycle, groups, endpoints, `chain`).
- [x] **C3.** TLS hook in `ClientHandshake`: path, `Decide`, shape by method
      (`record_fragment`, `fragment`, `delay`), `override`, nodes without support.
- [x] **C4.** Removal of `DialedThroughDetour` and `applyDetourFragmentDefault` from
      `common/tls` and eight protocols; test "without the block the ClientHello is upstream's,
      also through `detour`".

## Wave 3 — QUIC

- [x] **E1.** `common/lxdatagram`: decoy by the `Guard` decision, decoy policy and memory
      removed; hysteria2/tuic — 30 s window through `Node.Report`.
- [x] **E2.** Seams of masque h3 (leg order `auto`), trusttunnel QUIC, XHTTP h3 — through
      `Node.Dial` / `Decide`.
- [x] **E3.** AmneziaWG: `Peek` at the moment the socket is created, does not move the label.
- [x] **E4.** Method `quic.delay`: delay of the second Initial; a single Initial — "not applied".
- [x] **E5.** `lx.quic_sniff_decoy` — a guard for the removed key; old types and tests removed.

## Wave 4 — review

- [x] Diff review against the SPEC and FEATURE (insertions into upstream files; executor reports).
- [x] `go build ./...` without tags and with `LX_TAGS`; tests of the affected packages.
- [x] The `sing-box check` path (parsing + `box.New`) — by the test
      `box_lx_sniff_guard_check_test.go`: a config with the block and each load error.
- [x] `IMPLEMENTATION_REPORT.md`; status C in the SPEC header and in `SPECS/README.md` (owner's acceptance 2026-11-14).

## After the code (network runs, with the owner's word)

- [x] Stand "relay": loopback Xray with `destOverride` without `routeOnly` — TEST_PLAN, run 2026-11-13.
- [x] Stand "direct path": Xray `dokodemo-door` in front of the client (no pf on the stand) — same place.
- [x] Scenario "hysteria2/tuic, start `clean`" repeated after the success timer fix: transition after 31 s.
- [x] AmneziaWG stand: `ip: quic` and a static `i1`, shared label with hysteria2, `persist` — TEST_PLAN.
- [ ] Not covered by a stand: masque/WARP (external traffic), personal node refusal, network
      change, a real router; the first three are covered by unit tests.
