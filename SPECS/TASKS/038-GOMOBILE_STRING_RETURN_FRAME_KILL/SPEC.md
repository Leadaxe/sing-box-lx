# SPEC: 038 — GOMOBILE_STRING_RETURN_FRAME_KILL

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) |
| Status | C (complete) |
| Branch | `lx` |
| Related | [SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.md) (introduced the defect) · [SPEC 015](../015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) (the model of returns) |

> 🔀 **The 1.15 line:** libbox is built by sing-ffi, not gomobile ([155 §5a](../155-UPSTREAM_MIGRATION_1_15/SPEC.md), 2026-12-19). The shape of `GetRunningConfig` and the guard over `CommandClient` are kept; the mechanism below is about the gomobile binding of the 1.14 line.

An exported `CommandClient` method that returns a bare `string` kills the
core process on android/arm64 on every call: `fatal error: bulkBarrierPreWrite:
unaligned arguments`. This is a `throw`, not a panic: `recover` does not catch it, the tunnel goes
down with the process. The only such method was `GetRunningConfig`
([SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.md)),
so the "snapshot of the running config" feature was inoperable on Android
in `v1.14.0-lx.16-rc.3` and in the stable `v1.14.0-lx.16`.

The fix: the method returns an object `*RunningConfig` with a getter `Content()` instead of a string.
Shipped in `v1.14.0-lx.17-rc.1`, then in the stable line; the libbox API changed, the clients
(LxBox, the launcher) moved to it.

## Contents

- [1. Mechanism](#1-mechanism)
- [2. Why exactly this method crashed](#2-why-exactly-this-method-crashed)
- [3. The fix](#3-the-fix)
- [4. Diagnostics: what in the trace cannot be trusted](#4-diagnostics-what-in-the-trace-cannot-be-trusted)
- [5. Acceptance criteria](#5-acceptance-criteria)
- [6. Touched files](#6-touched-files)

## 1. Mechanism

The analysis was verified by generating the binding (`go tool cgo`).

1. A Go string cannot be handed to Java as is. gomobile encodes it into the C struct
   `nstring{void *chars; jsize len}` (`bind/java/seq_android.h`) — the struct carries
   a pointer.
2. cgo builds a combined "arguments + results" frame for the callback and marks it
   `__attribute__((__packed__))`:

   ```c
   typedef struct {
       int32_t p0;
       char __pad0[4];
       nstring r0;
       int32_t r1;
   } __attribute__((__packed__)) _cgo_argtype;
   ```

   `packed` drops the struct's alignment requirement to 1 byte, so the C local
   `_cgo_a` stops being 8-aligned and on arm64 lands at 4.
3. The Go side of the wrapper writes the result into this frame:

   ```go
   func _cgoexp_..._GetRunningConfig(a *struct{ p0 _Ctype_int32_t; r0 _Ctype_nstring; r1 _Ctype_int32_t }) {
       a.r0, a.r1 = proxylibbox_CommandClient_GetRunningConfig(a.p0)
       _cgoCheckResult(a.r0)
   }
   ```

   Since `r0` carries a pointer, the assignment compiles to `runtime.wbMove` →
   `runtime.bulkBarrierPreWrite`, which requires 8-alignment:
   `if (dst|src|size)&(goarch.PtrSize-1) != 0 { throw(...) }`.
4. `dst = a + 8`, and `a ≡ 4 (mod 8)` → `throw`. The process dies.

## 2. Why exactly this method crashed

The return type decides whether there is a pointer in the frame:

| Go return | The result slot in the C frame | A pointer in the frame | Write barrier | Outcome |
|---|---|---|---|---|
| `(string, error)` | `nstring` (+`__pad0[4]`) | yes | `wbMove` | kill |
| `[]byte` | `nbyteslice` (+`__pad0[4]`) | yes | `wbMove` | kill |
| `(*T, error)`, an iterator | an `int32` refnum | no | no | ok |
| `(int64, error)` | `int64` (+`__pad0[4]`) | no | no | ok |
| `(int32, error)` | `int32` | no | no | ok |

`GetRunningConfig` was the only exported `CommandClient` method with a bare
`string`; the others return refnums, iterators or scalars, so they do not crash.

Strings in the fields of structs (`Rule.Type/Payload/Action`, `PoolSlot.Tag`) are safe:
gomobile hands the object over by refnum, and the string through a separate getter. Only the
return of a string from a method kills the process.

> ⚠️ Replacing `string` with `[]byte` does not help: `nbyteslice{void *ptr; jsize len}` is the
> same shape with a pointer and the same packed frame, the process crashes the same way (checked
> by generation). Return an object with a getter.

## 3. The fix

`experimental/libbox/command_client_command_lx.go`:

```go
type RunningConfig struct{ content string }

func (c *RunningConfig) Content() string { return c.content }

func (c *CommandClient) GetRunningConfig() (*RunningConfig, error)
```

The frame becomes `{int32 p0; int32 r0; int32 r1}` — no padding, no pointer;
`_cgoCheckResult` is not generated for it, there is no barrier.

`Rule`/`PoolSlot`/the iterators use the same shape.

**A breaking libbox API change.** The client reads the document as `.Content()`.
The proto and server parts (`daemon/`) did not change: the defect is only in the libbox binding.

## 4. Diagnostics: what in the trace cannot be trusted

The values of `wbMove` and `bulkBarrierPreWrite` in the crash trace are unreliable:

```
runtime.bulkBarrierPreWrite(0x0?, 0x0?, 0xb400007a8e518000?, 0x12162?)
runtime.wbMove(0xb400007a8e518000?, 0x12162?, 0x4000b7be38?)
_cgoexp_..._CommandClient_GetRunningConfig(0x7ac83f7db4)
```

- **All arguments are printed with `?`** — per `runtime/traceback.go` this means "the slot
  is marked dead, the value is unreliable". `wbMove` is a `nosplit` function,
  it does not spill registers, so the contents of other frames are printed.
  `wbMove(typ, dst, src)` cannot be read by position here.
- `0xb400007a8e518000` (the same in all crashes) is not a `*_type` but the `chars` field:
  a pointer into the scudo heap from `C.malloc` inside `encodeString`.
- `0x12162`/`0x118f4` are not `dst` but the `len` field (`nchars*2`): both even, both less than
  `4*len(s)`. They change together with the config size.
- **The `_cgoexp_` argument is reliable:** in all four crashes it is `≡ 4 (mod 8)`.
  This is a systematic shift, not memory corruption.
- **Below the `_cgoexp_` frame there is no frame of the Go method itself:** the process crashed
  before the call. In the same log `GetGroups` has the frames
  `main.proxylibbox_...` → `libbox.(*CommandClient).GetGroups` present.

The config size (27 KB) plays no role: the defect is in the frame alignment and
reproduces on a string of any length.

## 5. Acceptance criteria

- [x] No exported `CommandClient` method returns `string` or `[]byte`.
- [x] `GetRunningConfig` returns the document through an object with a getter.
- [x] A regression test covers the whole surface of `CommandClient` (reflection),
      not one method: the defect is a property of the return type, and any new method with such
      a shape will crash the same way.
- [x] The test demonstrably goes red on the old signature (checked by a rollback).
- [x] `go build ./...`, `go build -tags with_lx_command ./...`, `gofmt -l`, the tests of
      `experimental/libbox` and `daemon` — green.
- [x] Device-verify on android/arm64 after the AAR release (mandatory for observability features,
      see runbook §4) — not run separately: LxBox has worked on this API since `v1.14.0-lx.17`; dropped by the owner 2026-09-24

## 6. Touched files

| File | Change |
|---|---|
| `experimental/libbox/command_client_command_lx.go` | `RunningConfig` + `Content()`; the `GetRunningConfig` signature |
| `experimental/libbox/command_client_cgo_frame_lx_test.go` | new: a whole-surface guard + a getter test |

`daemon/*` and `.proto` are untouched.
