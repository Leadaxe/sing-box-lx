# SPEC: 090 — REALITY_SHORT_ID_OVERFLOW_PANIC

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [REALITY](../../FEATURES/017-REALITY/FEATURE.md) · [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) (removal condition)

| Field | Value |
|------|----------|
| Type | B (bug) — an upstream defect as old as REALITY (2023), alive in upstream `stable` at the time of the fix |
| Status | C (complete) — reproduced with a bare `hex.Decode`, closed with red/green units; released in `v1.14.1-lx.5`, `sing-box check` on the binary from the release gives `invalid short_id` |

Before the fix a REALITY `short_id` longer than 16 hex characters killed the whole process with the panic
`index out of range [8] with length 8` instead of a configuration error. The same
line is in the client and the server constructor. The fix is to check the string length before
decoding; everything else stays unchanged.

Build tag: none (both files are already under `with_utls`). Scope: client and server
(the REALITY inbound is the fork's second priority by the constitution, the change is the same line).

---

## 1. Problem

The REALITY constructor checked the length of `short_id` after decoding, while
the process crashed earlier, in the decoding itself. The defect was found by the
DRIFT inventory of the LxBox/launcher contract at the pin `v1.14.1-lx.4`
(TASKS_LXBOX §24.4 g), passed on by the LxBox session 2026-09-18.

`common/tls/reality_client.go`, `NewRealityClient`:

```go
var shortID [8]byte
decodedLen, err := hex.Decode(shortID[:], []byte(options.Reality.ShortID))
if err != nil { return nil, E.Cause(err, "decode short_id") }
if decodedLen > 8 { return nil, E.New("invalid short_id") }
```

`encoding/hex.Decode` writes `len(src)/2` bytes into `dst` without checking its capacity.
With `len(src) > 16` the write goes out of bounds of `[8]byte` — an index panic inside
`hex.Decode`, before control returns to the `decodedLen > 8` check. The check is
dead: `decodedLen` cannot be greater than 8, because at the 9th byte the process has already
crashed.

The same pattern is in `common/tls/reality_server.go`, `NewRealityServer`, in the loop over
`tls.reality.short_id[]`.

An odd length (`"abc"`) is caught by `hex.Decode` itself (`ErrLength`) — as an error, not a panic.
Non-hex characters also give an error (`InvalidByteError`). Only a length > 16 is vulnerable.

### 1.1 Origin

Both lines are upstream (blame `70cf681ff2`, `fbc94b9e3e`, 2023-02/03, author
世界), there are no changes of ours in this place. In the current
`upstream/stable` the code is the same word for word. Upstream contributions are
closed for the fork, so the fix lives here under the rule of the
[HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md) register.

### 1.2 Blast radius

| Point | Path | Result before the fix |
|---|---|---|
| `sing-box check -c …` | `NewRealityClient` when building the outbound | panic, exit ≠ 0 without a clear error |
| `sing-box run` / libbox `Start` / `lxd apply` | same | panic of the whole process (the VPN crashes instead of "a node with an error") |
| inbound `vless` + `tls.reality` on a server / router | `NewRealityServer` | panic at start |

The clients (LxBox §343, the launcher) discard such a value on their side, so
the defect does not affect app users. It affects the bare core with a
hand-written config, subscriptions with a garbage `sid=` when the client guard
is off, and server configs.

## 2. Evidence

- Bare Go (go1.26.8): `hex.Decode` into `[8]byte` from 18 hex characters →
  `runtime error: index out of range [8] with length 8`.
- Red/green units (`common/tls/reality_client_lx_test.go`, `with_utls`): before the fix
  the test with an 18-character `short_id` kills the test process with a panic, after — it gets
  an error with the text `invalid short_id`. The server side — the same test on
  `NewRealityServer`.

## 3. Requirements

1. Client: `len(options.Reality.ShortID) > 16` → `E.New("invalid short_id")`
   before `hex.Decode`. The `decodedLen > 8` check after decoding is removed as
   dead (or stays — but the test must prove that execution never reaches it).
2. Server: the same check on every element of `short_id[]`, with the same error text
   as next to it (`invalid short_id[<i>]: <value>`).
3. The marker `// lx: SPEC 090` on both changes — the files are upstream, and on a merge
   a counter rewrite of the block would silently remove the patch.
4. Legal values do not change: an empty string (= a zero short_id), 1…16 hex,
   an even length. An odd length and non-hex are the error `decode short_id`, as before.
5. Do not change the error text: `invalid short_id` — client guards may rely on it
   (LxBox §343).

## 4. Acceptance criteria

- `with_utls` units: 18 hex → error `invalid short_id` (client and server);
  16 hex → ok; empty string → ok; `"abc"` → decode error (not a panic);
  `"zz"` → decode error.
- `sing-box check` on a config with `short_id: "0123456789abcdef01"` ends with
  a configuration error with this text, exit ≠ 0, no panic stack.
- The `lx-test/` stand is not needed: the defect is local, with no network.

## 5. Boundaries

- The REALITY wire does not change: `short_id` is still copied into `SessionId[8:]`.
- The options validator (`option.OutboundRealityOptions`) is not touched — the error stays
  at the TLS constructor level, like the other REALITY errors (`invalid public_key`,
  `unknown reality key_share`).
- The `utls` submodule is not affected.

## 6. Removal condition

Upstream adds a `short_id` length check before `hex.Decode` (or moves to
`hex.DecodeString` + a `len` check) in `reality_client.go` and `reality_server.go`.
Watch on every `upstream/stable` merge: the marker `// lx: SPEC 090` in both files,
the guard tests in `reality_client_lx_test.go`.
