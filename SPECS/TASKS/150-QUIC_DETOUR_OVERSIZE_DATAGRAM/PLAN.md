# PLAN: 150 — QUIC_DETOUR_OVERSIZE_DATAGRAM

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

Contract — [SPEC.md](SPEC.md) (EN, primary) / [SPEC.ru.md](SPEC.ru.md).

## Stage 1. The helper

1. `common/lxdatagram/truncate.go`: `TruncateReads(conn, logger)` per SPEC §2.1 — the check
   `N.UnwrapReader(conn).(syscall.Conn)` → a kernel socket passes as is; otherwise `truncConn`
   with a 65535 buffer under a mutex, `Read` copies `min(n, len(p))`, the tail is dropped, the first
   truncation — once at debug; `Upstream()`, `ReaderReplaceable() == false`.
   `Dialer(dialer, logger)` — a wrapper of `N.Dialer`: `DialContext` for `udp` → `TruncateReads`,
   the rest passes through.
2. `common/lxdatagram/truncate_test.go` per SPEC §3: truncation and datagram boundaries, passing of a
   kernel socket, `Dialer` only for `udp`, the order with `deadline.NewConn` both ways, transparency
   of `NeedAdditionalReadDeadline`.

## Stage 2. Seams

1. `protocol/masque/outbound.go`, `connectH3WithBudget`: `rawConn` starts with
   `lxdatagram.TruncateReads(udpConn, o.logger)`, then the [SPEC 146](../146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md) check as it was (one line
   `// lx: SPEC 150`).
2. `protocol/hysteria2/outbound.go`: `Dialer: lxdatagram.Dialer(outboundDialer, logger)` in
   `hysteria2.NewClient`.
3. `protocol/tuic/outbound.go`: the same in `tuic.NewClient`.
4. `protocol/masque/oversize_datagram_lx_test.go`: red/green on `connectH3WithBudget` with a
   framing fake detour conn (SPEC §3).

## Stage 3. Build and verification

- `go test -race -ldflags "-checklinkname=0"` with the lx-ci tags: `common/lxdatagram`,
  `protocol/masque/...`, `protocol/hysteria2`, `protocol/tuic`; red check — the masque test on a tree
  without the §2.1 seam.
- `go build` with `LX_TAGS`; gofmt of new and touched files; `go vet` of the packages.
- `.github/workflows/lx-ci.yml`: three packages into the list.
- A live run on a Mac: the final build, MASQUE h3 through the §1.1 relays with UDP (the stand in the scratchpad `bl/`).

## Stage 4. Docs

FEATURE 009 (the task row, an item in "Maintenance specifics"), FEATURE 004 (a register row for
hysteria2/tuic with a removal condition), the feature index, the Roadmap in `SPECS/README.md`; the changelog section — at
release.
