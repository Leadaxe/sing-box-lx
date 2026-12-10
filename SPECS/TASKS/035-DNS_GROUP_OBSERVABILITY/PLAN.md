# PLAN 035 — DNS group observability

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Files

### lx-owned

| File | Edit |
|------|--------|
| `common/dnstrack/query_trace.go` | The `QueryTrace` holder: write-once effective, `groupPath` (prepend), `attempts`, `racer`; `WithQueryTraceIfTracking` (gated by HasSubscribers); a snapshot under the mutex |
| `common/dnstrack/manager.go` | `QueryEvent` += `GroupPath`, `Attempts`, `Racer` |
| `dns/client_log.go` | The emits read the trace snapshot and substitute effective |
| `dns/transport/group/group.go` | `memberState{lastFail, consecFails, lastRTT}`; `probeMember`/`finishProbe` — rtt + outcome classification + RecordAttempt; `PushGroup` at the entry of Exchange; `GroupState()`; a warn on exhaustion |
| `dns/transport/group/race.go` | The collector writes attempts; `MarkRacer`; a log of the race outcome / winner change |
| `daemon/started_service_command_lx.go` | The `GetDNSGroups` handler (the model of GetPool; a type assertion `dnsGroupStateProvider`), mapping the trace into `dnsQueryEventToProto` |
| `daemon/started_service_command_lx_stub.go` | `GetDNSGroups` → `Unimplemented` |
| `experimental/libbox/command_client_command_lx.go` | `DnsGroup`/`DnsGroupMember` + iterators; `DnsQuery.GroupPath()/Attempts()/Racer` |
| Tests | `dns/transport/group/observability_test.go`, `dns/client_log_effective_lx_test.go`, `daemon/started_service_dnsgroup_stub_lx_test.go` (`!with_lx_command`), `test/dns_group_trace_lx_test.go` (live, PlatformLogWriter turns on the observable mode) |

### Upstream seam (the existing marked zones)

| File | Edit |
|------|--------|
| `daemon/started_service.proto` | Inside `lx:begin lx_command`: fields 13–15 of `DnsQueryEvent`, `DnsGroupAttempt`, the RPC `GetDNSGroups` + 3 messages |
| `daemon/started_service*.pb.go` | Regeneration `make -f Makefile.lx lx-proto` (an artefact) |
| `dns/client.go` | The same 3-line zone: `WithQueryTraceIfTracking` |

⚠️ After `lx-proto`: `git checkout -- .` inside `submodules/wireguard-go`
(gofumpt dirties the submodule) and a rollback of the non-ours regeneration noise.

## Decisions

- The probe outcome: `DeadlineExceeded` → `timeout`; SERVFAIL (as an answer or
  `RcodeError`) → `servfail`; other err → `network_error`; success
  (incl. NXDOMAIN/empty) → `answered`.
- A probe of a group participant is not written into `attempts` (the leaves will tell).
- `PushGroup` is a prepend: the final order "inside out" without a reversal.
- The race: the collector holds the racer's ctx (the values live after cancellation), writes
  attempts as they arrive; late ones fall behind the emit snapshot and are lost as designed.
- `downRemainingMs` is computed at the moment of the RPC snapshot.
- The snapshot copies the slices — the background collector does not mutate the event already handed out.

## Pitfalls

- gomobile: only iterators and scalars in exported types.
- There is one outcome vocabulary, in dnstrack; the daemon passes the strings verbatim.
- `observable.Observer.UnSubscribe` closes the done channel, not the subscription
  channel — the consumer must select on both (see the memory
  `observable-unsubscribe-range-hang`).
