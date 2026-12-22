# PLAN: 098 — LX_ROOT_CONFIG_BLOCK

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

This plan is superseded: it describes the first design of the `lx` block (flat
`lx.wg.*` keys, the `route.lx_idle_*` aliases). The aliases were removed on
2026-11-02 and the idle keys moved into the `lx.wg.idle` sub-block; the current
design is in [SPEC.md](SPEC.md).

## Files

| File | Tag | Contents |
|------|-----|----------|
| `option/lx.go` | — | `LXOptions{WG *LXWGOptions; MASQUE *LXMASQUEOptions}`; `LXWGOptions` (`idle_suspend`, `idle_suspend_reachable`, `idle_teardown *`, `lazy_build`, `build_max`, `build_overflow`); `LXMASQUEOptions{IdleTimeout}`; `LXResolved` — resolved values (durations as `time.Duration`, `IdleTeardownSet`, `BuildOverflow` as an enumeration); `ResolveLX(options *Options) (*LXResolved, []string, error)` — aliases, validation with full key paths, canonicalisation of `options.LX` and zeroing of `route.lx_idle_*` |
| `option/lx_test.go` | — | block parsing; every validation rule; aliases: only `route`, only `lx`, both match (warning), both differ (error); canonical form after resolve; unknown `naive` key/sub-block — error |
| `option/options.go` | upstream | one line `LX *LXOptions \`json:"lx,omitempty"\`` under `// lx: SPEC 098` |
| `option/route.go` | upstream, block `lx:begin idle-suspend` | the three fields stay as aliases; comments → "deprecated, see lx.wg.*" |
| `option/masque_lx.go` | — | `IdleTimeout *badoption.Duration` — an explicit `"0"` on a node is distinguishable from absence |
| `box_lx.go` | — | `applyLXOptions(ctx, *option.Options, log) (ctx, error)`: calls `ResolveLX`, writes alias warnings to the log, registers `*option.LXResolved` in the context (`service.ContextWithPtr`) |
| `box.go` | upstream | one line calling `applyLXOptions` before `route.NewRouter` (endpoints and outbounds are created later — the context already carries the block) |
| `route/router.go` | upstream, `lx:` lines | the four idle fields are taken from `service.FromContext[*option.LXResolved](ctx)` (nil → zeros), not from `options.LXIdle*` |
| `route/reachability_lx.go`, `route/idle_suspend_stub_lx.go` | `with_lx_idle_suspend` / stub | error texts → `lx.wg.*`; the stub also rejects `lazy_build`/`build_max` |
| `protocol/masque/outbound.go` | — | `idleWindow(node *badoption.Duration, global time.Duration)`: node > global > off; an explicit node `"0"` = off |
| `daemon/instance.go` | upstream, `lx:` line | `captureRunningConfig` after `ResolveLX` (the same call as in box: resolve is idempotent) — running-config returns the canonical `lx` |
| `lx-test/config/lx_block.json` | — | config with an `lx` block (all keys) — for `sing-box check` |
| `Makefile.lx` | — | `lx-check` runs all `lx-test/config/*.json` |
| `docs-lx/lx-config.md`, `.ru.md` | — | section "The `lx` block"; deprecated note on `route.lx_idle_*`; example in §0 |
| `docs-lx/lx-energy.md`, `.ru.md` | — | `lx.wg.*` key paths |
| `SPECS/FEATURES/008-ENERGY/FEATURE.md`, `009-MASQUE_WARP/FEATURE.md` | — | parameter tables under the new paths |
| `docs-lx/lx-changelog.md` | — | next-version section |

## Main decisions

- **One resolve — three consumers.** `ResolveLX` lives in `option`, mutates `Options`
  into the canonical form (`LX` filled, `route.lx_idle_*` zeroed) and returns the
  resolved values. It is called by `box.New` (behaviour) and by the daemon before the
  running-config snapshot ([SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.md)). A repeated call over the canonical form is a no-op.
- **Through the context, not through signatures.** The router, the WG endpoint ([097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)) and MASQUE read
  `*option.LXResolved` from the context: the upstream signatures of `NewRouter`/`NewOutbound`
  do not change. A missing value in the context (tests, `box.New` without the block) = all
  knobs off.
- **Aliases = a warning per key.** For each of the three `route.lx_idle_*`: only it is set —
  `WARN route.lx_idle_suspend is deprecated, use lx.wg.idle_suspend`;
  both it and the new key are set with the same value — the same warning; with different values —
  a start error `route.lx_idle_suspend conflicts with lx.wg.idle_suspend`.
  Removing the aliases is a separate task after LxBox and the launcher switch over.
- **`idle_teardown` is a pointer**, as today: an explicit `"0"` is a value.
- **`build_overflow`** is parsed into an enumeration (`wait` by default, `build`);
  any other string is an error. The [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) keys are validated, but in 098 nobody reads them.
- **The build gate** stays in the router (stub): any non-zero `lx.wg.*` key
  without the tag → an error with the previous text and the new key path.
- **`naive`** is an unknown sub-block: `badjson` rejects it, no separate code.

## Upstream touch zone

`option/options.go` (1 line), `option/route.go` (comments in the lx block),
`box.go` (1 line), `route/router.go` (4 initialisation lines in the lx block),
`daemon/instance.go` (1 line). All under `// lx:` markers.

## Risks

- Router tests that construct `NewRouter` with `LXIdleSuspend` in `RouteOptions`
  move to a context with `LXResolved` — otherwise the tick does not start and they are silently green.
- `badoption.Duration` in a pointer: `omitempty` and `"0"` — check the running-config
  round-trip (`"0"` must stay in the snapshot).
