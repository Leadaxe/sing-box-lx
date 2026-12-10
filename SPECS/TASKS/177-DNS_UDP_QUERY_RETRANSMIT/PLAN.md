# Plan

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

The logic is in [ALGORITHM.md](ALGORITHM.md); the code is written by its rules.

1. `dns/transport/udp_retransmit_lx.go`: the wrapper `exchangeAsyncLx` around
   one exchange of the multiplexer and the synchronous `exchangeLx` on top of it. The interval
   and the cap are package variables, so that tests can shorten them.
2. Two `// lx: SPEC 177` insertions in `dns/transport/udp.go`: `Exchange` and
   `ExchangeAsync` call the wrapper instead of `t.multiplexer`.
3. Tests in `dns/transport/udp_first_pair_lx_test.go` (guards for the pair and for a
   lost datagram) and tests of the rules R1–R8 and of trace T9 with the number in the name —
   `udp_retransmit_lx_test.go`; R8 in `udp_retransmit_fresh_lx_test.go` under
   the tag `with_lx_command`.
4. A run on NanoPi on the stand of [sync v1.14.8 + 5, §10](../051-UPSTREAM_MERGES/HISTORY.md#sync-177)
   with `udp 1.1.1.1` — acceptance item 5.
5. The register of FEATURE 004, the Roadmap in `SPECS/README.md`, `docs-lx/lx-changelog.md`;
   the link to this task from the consolidated sync spec is already in place
   ([SPEC 051](../051-UPSTREAM_MERGES/SPEC.md)).

`multiplexer.go`, `conn_pool.go` and `dns/client.go` are not touched.

The conflict zone on sync: two lines in `dns/transport/udp.go`.

The result and the stand run are in [IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md).
