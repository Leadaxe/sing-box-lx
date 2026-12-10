# SPEC 037 — GetRunningConfig: a canonical snapshot of the running config

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — an extension of the libbox command protocol (CONSTITUTION §3.6) |
| Status | C (complete) — code + tests + builds; shipped in `v1.14.0-lx.16` |
| Branch | `lx` |
| Related | [[SPECS/TASKS/015-COMMAND_PROTOCOL_RPC_EXTENSIONS]] (the §3.6 infrastructure, the handler model) · [[SPECS/TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION]] · [[SPECS/TASKS/038-GOMOBILE_STRING_RETURN_FRAME_KILL]] (the libbox return shape) |

## 1. Problem

After a profile edit without restarting the core, the client (LxBox) lives in a window
of desync: its profile text ≠ what is actually running. `GetOutbounds()`
returns only `tag/type/urlTestTime/urlTestDelay` — enough to tell
"the node disappeared" from "the config diverged", but not enough for "View details" /
"Copy JSON" (the whole outbound is needed). Meanwhile the core **stores the
config nowhere** after start: `newInstance` parses `profileContent`, mutates the options
and throws both forms away after `box.New`.

## 2. Contract

```proto
// lx:begin lx_command
rpc GetRunningConfig(google.protobuf.Empty) returns (RunningConfig) {}

message RunningConfig {
  string content = 1; // canonical JSON of the running options
}
// lx:end lx_command
```

The semantics of `content` — **the single source of truth about what is running**:

- It is a **post-override** snapshot: the mutations of `newInstance` are included — the tun
  `AutoRedirect`/`IncludePackage`/`ExcludePackage` from `OverrideOptions` and the
  mixed-in OOM-killer service. That is, exactly the `option.Options`
  that went into `box.New`, not the text sent by the client.
- It is a **re-marshal of the parsed structure**, NOT a byte-for-byte source:
  field order, omitempty, `[] → null` normalisation. Comparison with the profile
  on the client is semantic only, not a text diff.
- **Per-node JSON is derived on the client** by extracting the tag from this
  document. There is deliberately no separate per-tag RPC: one primitive source
  instead of two that can diverge; configs are tens of KB, not a problem.

Errors (the `GetGroups` model, not Variant-B):

| State | Response |
|-----------|-------|
| The service is not STARTED | `FailedPrecondition` |
| STARTED, but the snapshot was not captured (the attached path `service/api`, or a marshal failure) | `Unavailable` |
| Without `with_lx_command` | `Unimplemented` (the stub twin) |

### The shape in libbox (the contract with the client)

```go
func (c *CommandClient) GetRunningConfig() (*RunningConfig, error)
func (c *RunningConfig) Content() string
```

The document is returned **as an object with a getter, not as a string**. This is a requirement
of the binding, not a matter of style: a gomobile method returning a bare `string`
(or `[]byte`) puts a struct with a pointer into the cgo frame and
kills the process on android/arm64 — the analysis is in
[[SPECS/TASKS/038-GOMOBILE_STRING_RETURN_FRAME_KILL]]. Returning an object
(a refnum through the bridge) is the same shape as `Rule`/`PoolSlot`/the iterators.

## 3. Mechanism

- **Captured once at start.** `daemon.Instance` carries the field
  `runningConfig string` (an lx seam in the upstream file `instance.go`);
  `newInstance` fills it with `captureRunningConfig(options)` right after the
  options mutations. The serialisation is the same encoder as in `FormatConfig`
  (`json.NewEncoder` + indent of "two spaces", badjson-aware), so the shape
  matches what the client already knows from the format output. The RPC returns
  a copy of the ready string, zero work per request.
- **The `lx` block is canonical on both sides.** Before encoding, the snapshot
  calls `option.ResolveLX` on its own copy of the options
  ([SPEC 098](../098-LX_ROOT_CONFIG_BLOCK/SPEC.md)): defaults, empty
  sub-blocks and old keys drop out of `lx`. `libbox.FormatConfig` does the same
  before encoding, so the shape of the format and of the snapshot match as a string too:
  the client compares them to understand whether the config changed. An invalid `lx` is
  a `FormatConfig` error: the core would not start such a config anyway. What drops out of `lx` is,
  for example, `sniff_guard.nodes.sni_mismatch: true`, `wg.buffers` with default
  values, empty `wg.idle`, `masque`, `trusttunnel`. Why — in
  [HISTORY.md](HISTORY.md).
- **Outside the equality.** The `oom-killer` service that the core adds at start, and
  the native edits before start (`auto_redirect`, `include_package`)
  are not seen by `FormatConfig`: these are start parameters, not config text.
  `daemon.StartedService.FormatConfig` (the `lxd` gRPC, `experimental/boxdd`)
  does not canonicalise the `lx` block; as of 2026-11-28 there are no clients comparing it with `GetRunningConfig`.
- **The capture behind a tag.** `captureRunningConfig` is a build-tag pair
  `instance_command_lx.go` / `instance_command_lx_stub.go`: without
  `with_lx_command` it returns `""` — the tagless build is equivalent to
  upstream both in behaviour and in memory (no config copy per instance).
- **Fail-soft.** A marshal error (practically impossible for parsed
  options) gives `""` instead of aborting the service start: observability has no right to
  break startup. On `""` the handler answers `Unavailable`.
- **Marshal does not need the registry** — the registry is needed only by unmarshal
  (`Outbound.UnmarshalJSONContext`); this is the same property that upstream
  `FormatConfig` stands on.

## 4. Secrets

The document holds private keys/passwords as is. There is no new leak surface:
the config originally came from the client through the same channel (`StartOrReloadService`),
the channel is local (unix socket / in-process). The client decides what to
show from it.

## 5. Acceptance criteria

- [x] Round trip: the snapshot is valid JSON, the nodes keep `tag`/`type`
  (the unit `TestCaptureRunningConfig_LX`).
- [x] The handler state machine: not STARTED → `FailedPrecondition`;
  STARTED without a snapshot → `Unavailable`; with a snapshot → the string without distortion
  (the unit `TestGetRunningConfigHandler_LX`).
- [x] Format = snapshot: `libbox.FormatConfig` and `captureRunningConfig` on
  one config with defaults and empty blocks in `lx` give one string;
  an invalid `lx` is a format error (the units
  `TestFormatConfigMatchesRunningConfig_LX`,
  `TestFormatConfigInvalidLXBlock_LX`).
- [x] Stub equivalence: without the tag the capture = `""`, the RPC = `Unimplemented`
  (the unit `TestRunningConfigStub_LX`).
- [x] Both builds compile (`daemon`+`libbox` with and without the tag); the full
  binary with the LX tags (minus `badlinkname`/naive on a go1.25 host) builds,
  `check -c lx-test/config/minimal.json` is green.
- [x] Proto regeneration with the pinned toolchain is idempotent, non-SPEC noise
  is reverted.
- [x] A field check from LxBox — not run separately: LxBox has read the config with this RPC since `v1.14.0-lx.17`; dropped by the owner 2026-09-24
