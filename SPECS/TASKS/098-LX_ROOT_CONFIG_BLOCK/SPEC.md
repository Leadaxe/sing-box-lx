# SPEC: 098 — LX_ROOT_CONFIG_BLOCK

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [ENERGY](../../FEATURES/008-ENERGY/FEATURE.md) (keys `wg`, `naive`); `masque` — [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | R (refactor) — the root `lx` block of the config: all global knobs of the fork in one place, grouped by subsystem |
| Status | D (done) — released in v1.14.1-lx.13 (2026-09-24); the `route.lx_idle_*` aliases were removed on 2026-11-02 (owner's decision), the old keys are a load error as unknown keys (LxBox — when it re-pins to lx.13); the order was 098 → [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) → release; [096](../096-NAIVE_ENGINE_POOL/SPEC.md) will add `naive` after measurement. PLAN.md / TASKS.md / IMPLEMENTATION_REPORT.md; closed by the owner 2026-11-14. The `lx.wg` layout was reworked on 2026-11-23 (§2.1, §3): the idle suspend keys moved to `lx.wg.idle`, released in `v1.14.4-lx.36`; the previous layout is in [HISTORY.md](HISTORY.md). Still outside the core: the LxBox generator and the variable registry (§4) |
| Branch | `lx` |
| Build tag | none for the block itself; the `wg.idle` sub-block works under `with_lx_idle_suspend`, the rest of `wg` — in any build |
| Related | [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (semantics of the sleep keys), [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md), [096](../096-NAIVE_ENGINE_POOL/SPEC.md), [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) (`idle_timeout` of the `masque` outbound, the 1.14 line), [062](../062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062) (migration-with-aliases template), [037](../037-RUNNING_CONFIG_RPC/SPEC.md) (running-config returns the block as is), [158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) §9 (`wg.buffers`), [160](../160-WG_DIRECT_SEND_COST/SPEC.md) (`wg.connected_socket`) |

## 1. Why

The global options of the fork had no place of their own in the config: before this task they lived in `route` (`lx_idle_suspend`, `lx_idle_suspend_reachable`, `lx_idle_teardown`), because the idle-suspend tick lives in the router. The `lx` block groups them by subsystem and takes in new families: lazy build and a cap on WG devices ([097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md)), a global MASQUE idle default, naive engines ([096](../096-NAIVE_ENGINE_POOL/SPEC.md)). In `route` they would have become a list of resource options with a prefix in the name. The clients (LxBox, the launcher) are ours, so the move cost a period of aliases.

What does not go into the block: everything that describes a specific node stays in its object, as upstream does — AWG fields in the endpoint, `xhttp`/`xmux` in the transport, the `chain`/dns-`group` types, `tls.reality.key_share`.

## 2. Schema

```json
"lx": {
  "wg": {
    "idle": {
      "suspend": "30s",
      "suspend_reachable": "5m",
      "teardown": "10m",
      "lazy_build": true,
      "build_max": 4,
      "build_overflow": "wait"
    },
    "connected_socket": true
  },
  "masque": {
    "idle_timeout": "5m",
    "receive_queue": 512
  },
  "naive": {
    "single_engine": true,
    "lazy_start": true
  }
}
```

All sub-blocks and keys are optional; an empty `lx` and a missing `lx` are equivalent.

### 2.1 `lx.wg` — WG/AWG endpoints

There is one layout rule: the `idle` sub-block requires a mobile build (`with_lx_idle_suspend`),
everything else in `lx.wg` does not depend on the build.

| What | Build | Whose task |
|---|---|---|
| `lx.wg.idle.*` — idle suspend, lazy build, device cap | only with `with_lx_idle_suspend` | [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) and [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md); the layout — this one |
| `lx.wg.buffers.*` — receive and send buffers | on the 1.15 line none: the keys are accepted and checked, do nothing and give one deprecation warning; on 1.14 any | [158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) §9 |
| `lx.wg.connected_socket` — the tunnel's connected socket | any | [160](../160-WG_DIRECT_SEND_COST/SPEC.md) |

The meaning of the `buffers` and `connected_socket` keys is described in their tasks; here is only their place in the block.

#### `lx.wg.idle`

| Key | Type | Default | Meaning | Was |
|---|---|---|---|---|
| `suspend` | duration | off | Idle threshold of an endpoint that is not in the active routing tree: after it the endpoint sleeps (the sockets are closed, their receive buffers are freed, the timers stand), the next dial wakes it. `0`/absence turns the mechanism off, the tick does not start | `lx.wg.idle_suspend` |
| `suspend_reachable` | duration | off | A second, longer threshold for endpoints in the tree (a member of a urltest pool, the selected node, final); by default they do not sleep. Must be ≥ `suspend`, requires it | `lx.wg.idle_suspend_reachable` |
| `teardown` | duration, explicit `"0"` allowed | inherits `suspend_reachable` | The third level: how long an already sleeping endpoint sleeps before the WireGuard device and the network stack are fully torn down; counted from falling asleep. An explicit `"0"` forbids teardown. Requires `suspend` | `lx.wg.idle_teardown` |
| `lazy_build` | bool | `false` | Core start does not build the device: the endpoint starts in the third-level state, the device is built at the first dial ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) §2.1). Requires `suspend` | `lx.wg.lazy_build` |
| `build_max` | integer ≥ 0 | `0` = no cap | No more than N built devices at a time; the (N+1)-th build first tears down a node without live connections: fewer references, then longer without access ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) §2.2, §5) | `lx.wg.build_max` |
| `build_overflow` | `wait` \| `build` | `wait` | When all N hold live connections: wait for one to free up within the dial deadline, or build above the cap with a warning. The key stays: the owner's decision, [SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) §5 | `lx.wg.build_overflow` |

The semantics of the three sleep keys are in [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md), of the three build keys in [SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md); the move into the sub-block changes
only the names. The core default stays "off", applications turn it on. The "Was" column is the previous
flat name.

The key names inside `idle` were proposed during implementation on 2026-11-23; the owner set the name of the block and did not separately approve the names inside it.

### 2.2 `lx.masque` — `masque-client` endpoints

| Key | Type | Default | Meaning |
|---|---|---|---|
| `idle_timeout` | duration | off | The idle window of every `masque-client` endpoint: after it the tunnel is paused, the next dial or packet wakes it ([110, ALGORITHM](../110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.md)). A node has no key of its own |
| `receive_queue` | integer 0–1024 | `0` — no queue, as upstream | How many datagrams received over HTTP/3 each `masque-client` tunnel keeps for the device; `512` is recommended ([110 §14](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md#14-the-http3-receive-queue-lxmasquereceive_queue)). A node has no key of its own |

On the 1.14 line the block belongs to the `masque` outbound: `idle_timeout` is the default for nodes without a key of their own.

### 2.3 `lx.naive` — reserved (096)

`single_engine` (one Cronet engine per node under `insecure_concurrency`, the iOS technique) and `lazy_start` (the engine at the first dial). The 098 parser does not add the sub-block: the keys will appear together with the [096](../096-NAIVE_ENGINE_POOL/SPEC.md) implementation, until then an unknown sub-block is rejected like any unknown key. The names are set here in advance so as not to rename the keys a second time.

## 3. Rules

- **Validation on load**, error texts name the full key path (`lx.wg.idle.suspend_reachable must be >= lx.wg.idle.suspend`). A typo in a key name is an error, not a silent default (the principle of [SPEC 089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089)/[091](../091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md)).
- **The build gate** applies only to the `idle` sub-block: an effective key in `lx.wg.idle` in a build without `with_lx_idle_suspend` is ignored with one `WARN` at start: `lx.wg.idle.* is ignored: this build lacks idle-suspend support (mobile-only feature), WireGuard endpoints stay up`. The endpoints are built at start and never suspended: `lazy_build` and `build_max` do not act either, there is no lazy build and no build budget (`protocol/wireguard/lazy_build_stub_lx.go`). `build_overflow: "wait"` (the default value) does not count. `lx.wg.buffers` and `lx.wg.connected_socket` do not take part in the gate. Until 2026-12-13 the gate was a start error (`lx.wg.idle.* is set but this build lacks idle-suspend support; …`): a phone config, where L×Box writes `lx.wg.idle` by default, did not start on a desktop core; owner's decision 2026-12-13 — a warning instead.
- **The previous flat names** (`lx.wg.idle_suspend`, `idle_suspend_reachable`, `idle_teardown`, `lazy_build`, `build_max`, `build_overflow`) are not accepted: a config with any of them does not load, the error names the new name (`lx.wg.idle_suspend is moved to lx.wg.idle.suspend`). There is no period when both spellings work.
- **Priority** for masque: `lx.masque.idle_timeout` and `lx.masque.receive_queue` have no node keys.
- **The `route.lx_idle_*` aliases are removed** (owner 2026-11-02). They were accepted since v1.14.1-lx.13 with a warning per key; the fields are removed from `option/route.go` (the file is back to its upstream form), a config with them does not load, with an unknown-field error, and `ResolveLX` no longer returns warnings.
- **Running-config** ([SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.md)) returns the `lx` block in canonical form (empty sub-blocks dropped, including an empty `wg.idle`); `FormatConfig` gives the same form (since 2026-11-28).
- **The wire, defaults and behaviour** of no node change: 098 only moves and groups keys. The parsed values used by the router and the endpoints are not renamed when moving into `idle`.

## 4. Implementation (boundaries for PLAN)

- A new lx file `option/lx.go`: `LXOptions{WG *LXWGOptions; MASQUE *LXMASQUEOptions}` with validation; in the upstream `option/options.go` one line `LX *LXOptions json:"lx,omitempty"` under a marker; the aliases lived in `option/route.go` until they were removed on 2026-11-02; the file is back to its upstream form.
- Read points: `route/router.go` (the idle-suspend fields) moves to the resolved values of `lx.wg`; the `masque-client` endpoint (`protocol/masque/idle_lx.go`) gets the global value from the context, not through the signature. The context holds `*option.LXResolved` (`service.ContextWithPtr` in `box.New`, read via `service.PtrFromContext[option.LXResolved]`; the `FromContext[*T]` pair is keyed by `**T` and silently returns nil).
- Tests: block parsing, validation of every rule, aliases (both places, conflict, match), masque priority, build gate; `sing-box check` on all `lx-test/config/*.json` plus the new `lx_block.json`; running-config returns the canonical block.
- Docs: `docs-lx/lx-config.md`/`.ru.md` (section "The `lx` block" + a table of removed names), `docs-lx/lx-energy.md`/`.ru.md` (key paths), changelog; the LxBox/launcher contract — per their rules, in sync.

**The move into `lx.wg.idle` (done in the core; the "outside the core" item — not):**

- `LXWGOptions` gets a nested `Idle` with the six previous fields; next to it — `Buffers` ([SPEC 158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) §9) and `ConnectedSocket` ([160](../160-WG_DIRECT_SEND_COST/SPEC.md)). The six previous flat names stay in the structure only as a guard with a load error — by the same technique as the removed `lx.awg_masquerade`.
- The stub without the tag (`route/idle_suspend_stub_lx.go`) looks only at the values of the `idle` sub-block; the warning text names it.
- No insertions into upstream files.
- Tests: each key in `idle` gives the same parsed value as the flat one did before; mutual conditions with the new names; each of the six old ones — an error with the new name; an empty `idle` is dropped, `teardown: "0"` is kept; a build without the tag — a start with one warning on `idle` (a refusal before 2026-12-13, §3), a start without a warning on `buffers`/`connected_socket`; a build with the tag — router and endpoint tests for sleep, lazy build and the cap on the new layout; the schema (`DescribeSchema`).
- Docs: `docs-lx/lx-config.md` (example, key table, builds section, error texts, table of removed names), `docs-lx/lx-energy.md`, the parameter table of the ENERGY feature, key names in [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) and [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md); a changelog with ⚠️ and a "was → now" table.
- Outside the core: the sleep keys are written only by LxBox (in the shared variable registry they are marked `mobile`). The LxBox template and generator move to the new names in one step with the core pin; in the variable registry (shared with the launcher) the notes on `wg_idle_suspend`, `wg_idle_suspend_reachable`, `wg_lazy_build`, `wg_build_max` name the new paths, and the phrase about desktop builds refusing — the `lx.wg.idle` block. The names of registry variables and app settings do not change.

## 5. Acceptance criteria

1. A config with an `lx` block gives the router the tick windows from `lx.wg` (a unit test on resolve + `check`); the old `route.lx_idle_*` — a load error (after the aliases were removed on 2026-11-02).
2. `lx.masque.idle_timeout` applies to every `masque-client` endpoint; `0` or an absent key leaves the sleep off.
3. The new keys `wg.idle.lazy_build`/`build_max`/`build_overflow` (flat in `wg` until 2026-11-23) are accepted and validated; until [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) they are inert and the doc says so.
4. `option/` is changed only by this task and per its list; `go build` without tags and with the full `LX_TAGS`; `lx-test` stands.
5. LxBox and the launcher write `lx.*` before the release that removes the aliases.

The move into `lx.wg.idle` (6 and 7 done — `option` and `route` tests in both builds, check of the finished build on the NanoPi; 8 — not, waits for LxBox):

6. A config with the `idle` sub-block gives the router and the endpoints the same values as the previous flat one; each of the six old keys — a load error with the new name.
7. A build without `with_lx_idle_suspend` starts with `lx.wg.buffers` and `lx.wg.connected_socket`; with an effective key in `lx.wg.idle` it starts too and logs the warning of §3 once.
8. A config generated by LxBox starts on the new core; sleep works on the device.
