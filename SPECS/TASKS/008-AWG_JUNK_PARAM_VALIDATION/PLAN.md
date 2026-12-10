# PLAN: 008 — AWG_JUNK_PARAM_VALIDATION

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

## Architecture

A single validator function `validateJunk(o)` in `transport/wireguard/device_awg.go`,
called at the start of `awgIpcLines` (right after the `IsSet()` check). `awgIpcLines`
already returns `error` and is already on the path `wireguard.NewEndpoint` → endpoint build →
`check`/start, so the fail-fast error reaches the user without a panic.

Under the tag `with_awg` (the whole file is under it). Without the tag the stub `device_stub_awg.go`
already gives "awg support not built", and upstream behavior does not change.

## Changed files

| File | Zone | What |
|------|------|------|
| `transport/wireguard/device_awg.go` | lx (under `with_awg`) | `validateJunk` + the call in `awgIpcLines` |
| `transport/wireguard/device_awg_test.go` | lx (under `with_awg`) | tests of the rules + "does not panic on jmin>jmax" |

## Logic (a narrow rule — only the crash case)

```go
func validateJunk(o option.AmneziaWGOptions) error {
    if o.Jmin > o.Jmax {
        return E.New("amneziawg: jmin (", F.ToString(o.Jmin), ") must be <= jmax (", F.ToString(o.Jmax), ")")
    }
    return nil
}
```

One check — exactly the case that panics in `send.go`. A jc inconsistency
is deliberately **not** caught (see SPEC §3.1): it is harmless, and a strict rule would break
the existing test `jc=4`-without-sizes and risk rejecting a working awg2 config.
`jmin=0,jmax=0` (junk off) → `0>0` false → ok. `jmin>0,jmax=0` → caught (this is either a
crash risk with jc>0, or an obvious typo).

## DoD

- [x] `go build ./...` without tags — ok
- [x] `go build -tags "...,with_awg" ./cmd/sing-box` — ok
- [x] `go test -tags with_awg ./transport/wireguard/...` — green (incl. no-panic)
- [x] `gofmt -l` — empty
- [x] the existing `lx-test/config/awg2_*.json` stay valid

## Upstream touch zone (for the rebase)

- `device_awg.go` / `device_awg_test.go` — lx-own files under `with_awg`,
  they do not exist in upstream → they cause no conflicts on rebase.
- `submodules/wireguard-go` — **we do not touch it** (the guard catches earlier).
