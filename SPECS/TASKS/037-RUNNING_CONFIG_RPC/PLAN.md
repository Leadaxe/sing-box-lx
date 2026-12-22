# PLAN 037 — GetRunningConfig

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

Class §3.6 "bridge" on the model of [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md): a seam in the `.proto` under a `// lx:` marker,
a handler behind `with_lx_command`, a stub twin, a wrapper in CommandClient.

## Files

| File | Change | Zone |
|------|-----------|------|
| `daemon/started_service.proto` | `rpc GetRunningConfig` + `message RunningConfig` inside `lx:begin/end lx_command` | an lx seam in an upstream file |
| `daemon/started_service.pb.go`, `daemon/started_service_grpc.pb.go` | regeneration (`go run ./cmd/internal/protogen` + `gofumpt`) | machine output |
| `daemon/instance.go` | the field `Instance.runningConfig` + a call `captureRunningConfig(options)` in `newInstance` (two lines with `// lx: SPEC 037`) | an lx seam in an upstream file |
| `daemon/instance_command_lx.go` | **new** — `captureRunningConfig`: a canonical marshal of the post-override options (the `FormatConfig` encoder) | lx-only |
| `daemon/instance_command_lx_stub.go` | **new** — `captureRunningConfig` → `""` without the tag | lx-only |
| `daemon/started_service_command_lx.go` | the `GetRunningConfig` handler (RLock, FailedPrecondition/Unavailable) | lx-only |
| `daemon/started_service_command_lx_stub.go` | the `Unimplemented` stub | lx-only |
| `experimental/libbox/command_client_command_lx.go` | `CommandClient.GetRunningConfig() (string, error)` — a string through gomobile without an iterator | lx-only |
| `daemon/instance_command_lx_test.go`, `daemon/instance_command_lx_stub_test.go` | **new** — units of both build variants | lx-only |

## Decisions

- Capture at start, not on request: zero work and zero concurrency questions
  in the handler; memory is one string of config size per instance, only under the tag.
- The capture point is after the mutations of options (`OverrideOptions`, the OOM killer),
  before `box.New`: the snapshot = exactly what is running.
- The attached path (`service/api` → `NewAttachedService`) has no options —
  the snapshot is empty, the RPC answers `Unavailable`. Passing options through the
  box context for this path is an edit of upstream `box.go`, the diff is not
  justified (the consumer is the LxBox daemon path).
- A per-tag RPC (`GetOutboundConfig(tag)`) was rejected: it is derived on the client from the
  full document; we will add it only if the full config turns out to be inconvenient.
- A `json` field in `GroupItem` was rejected: the message is shared with the streams
  `SubscribeGroups`/`SubscribeOutbounds` — either an empty field with muddy
  semantics, or bloating every push.
