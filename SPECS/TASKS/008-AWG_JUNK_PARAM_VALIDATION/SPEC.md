# SPEC: 008 — AWG_JUNK_PARAM_VALIDATION

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) |
| Status | C (complete) |

Reject an invalid AmneziaWG junk combination (`jc`/`jmin`/`jmax`) **at the config
level** (when the endpoint is built, before the handshake), instead of failing with a runtime panic in
the timer goroutine. The main motive: with `jmin > jmax` the vendored amneziawg-go
**panics** (`rand.Int` with an argument ≤ 0) — that is a core crash, not a managed
error.

A bug in the feature [003 AWG2_CLIENT_ENDPOINT](../003-AWG2_CLIENT_ENDPOINT).
Found while analyzing [007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD) /
[issue #2](https://github.com/Leadaxe/sing-box-lx/issues/2). A bug of **our** delta
(the merged wireguard-go fork + our AWG wiring) → in scope (CONSTITUTION §3.1).

---

## 1. Problem / context

The junk semantics (from `submodules/wireguard-go/device/send.go:143-154`):

```go
jc   := peer.device.junk.count   // how many junk packets to send before the handshake
jmin := peer.device.junk.min
jmax := peer.device.junk.max
for i := 0; i < jc; i++ {
    nBig, _ := rand.Int(rand.Reader, big.NewInt(int64(jmax-jmin+1)))  // ← panic when jmax<jmin
    n := int(nBig.Int64()) + jmin
    buf := make([]byte, n); rand.Read(buf)
    sendBuffer = append(sendBuffer, buf)
}
```

- **`jmin > jmax`**: `jmax-jmin+1 <= 0` → `rand.Int` panics
  (`crypto/rand: argument to Int is <= 0`). It happens in the goroutine of the handshake
  retransmit timer → **a crash**, not caught by validation. uapi (`device/uapi.go`)
  checks only `jc/jmin/jmax > 0` separately, not the relation between them.
- **`jc > 0`, but `jmin`/`jmax` are not set**: the loop sends `jc` empty (zero-size)
  packets — junk effectively does not work, a silent degradation of obfuscation.
- **`jmin`/`jmax` are set, `jc == 0`**: the loop does not run — the sizes are set
  for nothing, no junk is sent. Probably a config error.

Real awg2 exports set the triple **always together** (test configs:
`jc=4 jmin=40 jmax=70`; `jc=5 jmin=10 jmax=50`), so a consistency rule
would not break working configs. It was considered and not adopted: only the narrow
`jmin <= jmax` check is made (§3.1).

## 2. Goal

An invalid junk triple is rejected when the endpoint is built with a **clear
error** (`./sing-box check` / start fails in a managed way), instead of a runtime panic
later. This is a **config-level fail-fast** — unlike [007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD)
(a combination of nodes, caught lazily in the dialer): here a **single** invalid field combination
of a single endpoint is visible immediately.

## 3. Requirements

### 3.1 The rule (narrow — only the crash case)
- **`jmin <= jmax`** — the only check. With `jmin > jmax` the amnezia fork
  panics (`rand.Int` arg ≤ 0) → a crash; that is what we fix.

**Deliberately NOT validated** (the author's decision, the recommendation is a minimal diff):
- `jc > 0` without jmin/jmax — sends empty junk packets: useless, but it **does not
  panic**, the tunnel comes up. Extending the guard to this means imposing an opinion on the
  config and risking rejecting someone else's working awg2 export (CONSTITUTION §2.2,
  compatibility with real servers).
- sizes without `jc` — no junk is sent, harmless.

The existing test `TestAwgIpcLinesUnsetHeadersOmitted` (`jc=4` without sizes) under
the narrow rule **stays valid** — we do not break someone else's deliberate decision.

### 3.2 The check point
- `transport/wireguard/device_awg.go` `awgIpcLines` — it already returns `error`
  and is already called from `wireguard.NewEndpoint` (→ `NewEndpoint` outbound →
  `check`/start). The error reaches the user **before** the handshake, without a panic.
- Under the tag `with_awg` (like the whole of `awgIpcLines`). Without the tag an AWG config is
  rejected earlier anyway ("awg support not built") — upstream behavior does not change.

### 3.3 Isolation
- The edit is in the existing lx file `device_awg.go` (it is entirely lx, under the tag).
  We add no new upstream seams. The test is in `device_awg_test.go` (already lx).

## 4. Acceptance criteria

- `jmin > jmax` → the endpoint is not built, an error mentioning `jmin`/`jmax`; **no
  panic** (`require.NotPanics`).
- A valid triple (`jc=4 jmin=40 jmax=70`), `jc=4` without sizes, and junk-off —
  pass. The test configs `awg2_basic`/`awg2_ranged` are valid; the existing test
  `TestAwgIpcLinesUnsetHeadersOmitted` is not broken.
- The unit test is green; the build with `with_awg` is ok; `go build ./...` without tags is ok;
  `gofmt -l` is empty.

## 5. Out of scope

- Editing `submodules/wireguard-go` itself (adding a check to uapi / removing the
  panic) — our guard in `awgIpcLines` catches earlier, at the config level. The fork
  nevertheless got a **second layer** (a defensive swap of `jmin`/`jmax` in
  `SendHandshakeInitiation`) in [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md):
  it closes the raw UAPI path bypassing `awgIpcLines`. That is a separate deliberate step on the
  submodule (CONSTITUTION §4), which does not cancel the config-level fail-fast here.
- Validation of s1–s4 / h1–h4 / i1–i5 (the h fields are already validated by `MagicHeader.Spec()`).
- MTU/size warnings — already in `wireguard.NewEndpoint`.

## 6. Links

- `submodules/wireguard-go/device/send.go:143-154` (the junk loop, the panic)
- `submodules/wireguard-go/device/uapi.go:310-341` (uapi: only `>0`, no relation)
- `transport/wireguard/device_awg.go` `awgIpcLines` (the check point)
- [007](../007-AWG_OVER_WIREGUARD_DETOUR_GUARD) / [issue #2](https://github.com/Leadaxe/sing-box-lx/issues/2) — where the bug was found
