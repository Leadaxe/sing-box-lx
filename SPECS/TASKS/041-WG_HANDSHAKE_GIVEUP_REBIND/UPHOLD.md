# UPHOLD — 041-WG_HANDSHAKE_GIVEUP_REBIND

> 🌐 Русская версия: **[UPHOLD.ru.md](UPHOLD.ru.md)**.

| Field | Value |
|---|---|
| Judge | Fable 5 (fresh judge, uphold pass), 2026-08-02 |
| Diff | file: /private/tmp/claude-501/-Users-macbook-projects-sing-box-lx/63e102f5-1808-4157-b76a-da9c411add00/scratchpad/041v2-combined.diff (commit 768398e12 + submodule f007282..1255464) |
| Touches | P5, P1 |
| Promises judged | 6, P6 |

## Betrayal candidates

1. **P5 — the nudge wakes idle-asleep nodes** (an explicitly named mutation). Scenario: the device wakes up, LxBox sends `RebindStaleEndpoints()`, a node asleep per SPEC 020 — and its session after a long sleep is stale *by definition* — passes the stale predicate, gets rebound and wakes up; the SPEC 020 energy model is destroyed.
   fate: REFUTED — evidence: two independent gates. The protocol gate: `RebindStale()` exits on `!w.started.Load()` under `resumeMu` (protocol/wireguard/endpoint_rebind_lx.go:317), and idle-suspend sets exactly `started.Store(false)` (endpoint.go:300-302, inside `SuspendIfIdle`); the device gate: `RebindIfSessionStale` exits on `!device.isUp()` (device/lx_giveup_rebind.go:658). The tests `TestRebindStale_asleepNotWoken` (protocol) and `TestNudgeDownDeviceNoop` (device) — PASS: `ok github.com/sagernet/sing-box/protocol/wireguard 27.614s`, `--- PASS: TestNudgeDownDeviceNoop (0.01s)`.
2. **P5 — the v1→shared `selfHealRebind` refactor regresses the give-up branch**. Scenario: `handleHandshakeGiveUp` was rewritten from device.go into lx_giveup_rebind.go; an error in the move (debounce, freshPort, port pin) — and the safety-net ~90 s trigger, the only one field-verified, breaks.
   fate: REFUTED — evidence: all v1 tests on the new base are green: `--- PASS: TestHandshakeGiveUpSelfHeal (0.05s)`, `--- PASS: TestGiveUpRebindDebounce (0.45s)`, `--- PASS: TestGiveUpRebindPinnedPortPreserved (0.23s)`, `--- PASS: TestGiveUpRebindFreshPort (0.12s)`, `--- PASS: TestGiveUpRebindDisabled (0.32s)`; the give-up branch of timers.go still calls `handleHandshakeGiveUp` (device/timers.go:105).
3. **P5 — the early trigger fires on a live session with transient losses**. Scenario: a mobile network loses 3 initiations in a row with a live keypair; the early rebind changes the ephemeral port under a healthy tunnel — the self-healing itself becomes a source of flapping.
   fate: REFUTED — evidence: the predicate requires "no keypair OR handshake older than RejectAfterTime (180 s)" (device/lx_giveup_rebind.go:642-647, the field `lastHandshakeNano` is updated in timers.go:199); `--- PASS: TestEarlyRebindFreshSessionNoop (0.35s)` — a fresh session past the attempt threshold is not rebound.
4. **P5/P4 — the nudge goroutine races with Close/suspend**. Scenario: `RebindStaleEndpoints` starts the walk in a goroutine; the box closes in parallel → use-after-free/panic, or holding `resumeMu` stretches the shutdown (a hit on P4).
   fate: REFUTED — evidence: `w.closing` is checked before and after taking `resumeMu`, the critical section is only flags and a nil-safe passthrough (BindUpdate goes to a separate device goroutine, gated by `isClosed`/`isUp`); I ran it myself: `go test -race ./device/ -run 'NudgeRaces' → ok github.com/sagernet/wireguard-go/device 59.844s` (TestNudgeRacesClose + TestNudgeRacesSuspend, 25 iterations each).
5. **P1 — a new patch surface (the nudge) without a removal condition**. Scenario: v2 added a third mechanism (the libbox wake API), while the register row 041 carries a condition only for give-up — the nudge becomes a debt without a deadline.
   fate: REFUTED — evidence: the register row 041 (FEATURE.md:86) carries both conditions: "The give-up/early triggers: upstream introduces its own bind recreation… (watch the give-up branch of `device/timers.go` on submodule bumps). The nudge: upstream provides its own wake API".
6. **P5 — a `peers[0]` panic in `selfHealRebind` on an empty list**. Scenario: the nudge calls the shared action without peers → index out of range in a goroutine → a core crash.
   fate: REFUTED — evidence: the nudge exits on `len(stale) == 0` before the call (lx_giveup_rebind.go:669-671), giveup/early always pass exactly one peer; all Nudge tests PASS.

## Ledger

### P1. Every held fix has a removal condition.

**Reasoning:** The witness — by the register row, at a submodule bump it is visible what to check and when to remove. The diff widened the 041 patch surface (v2: the early trigger + the nudge via libbox), so the register row must cover the new surfaces. In the copy of the brief and in the live FEATURE.md the row 041 is updated: the "Where the patch is" column lists all four layers (the submodule `device/`, the transport marker, `protocol/wireguard/`, `experimental/libbox/`), the "Removal condition" column carries separate conditions for give-up/early (stating which branch to watch on bumps) and for the nudge (an upstream wake API). The mutation "a new 'held' entry without a removal condition" did not occur. There are no `PROMISE F004-P1` markers in the code at all (a grep over the repo and the submodule is empty) — for a process feature the locus lives in the register itself, but the absence of markers is worth recording as a marking debt of the whole feature 004.

locus:    SPECS/FEATURES/004-HOTFIXES/FEATURE.md:86 (the register row 041)
killer:   widen the patch to libbox/the nudge, leaving only give-up in the removal condition — the new surface would stay a debt without a deadline; in the diff the condition is widened together with the patch
evidence: FEATURE.md:86: "The give-up/early triggers: upstream introduces its own bind recreation on a handshake cycle failure (watch the give-up branch of `device/timers.go` on submodule bumps). The nudge: upstream provides its own wake API | held"
grade:    static
link:     the register row names both what to check on a bump and a separate condition for each of the three v2 surfaces — exactly what the promise requires of a "held" entry
verdict:  HOLDS

### P2. Nested tunnels through `detour` carry traffic.

**Reasoning:** The witnesses — AWG-over-AWG downloads, an explicit `udp_fragment: false` brings DF back. The diff adds only new lx files and 11 lines of passthrough in transport/wireguard/endpoint.go; the loci of fix 028 — `protocol/masque/outbound.go` and the lower leg in `protocol/wireguard/endpoint.go` — are not touched by the diff. There is no indirect influence: the rebind reopens the bind through the existing `BindUpdate`, the dialer and its `UDPFragmentDefault` are not touched. The `PROMISE F004-P2` marker is absent (there are no markers in the whole feature); the locus is confirmed by the SPEC comments.

locus:    protocol/wireguard/endpoint.go:96,153 (`options.UDPFragmentDefault = true`, `// lx: SPEC 028`), protocol/masque/outbound.go:181
killer:   remove `UDPFragmentDefault=true` from the lower leg — DF would return by default; there is no diff in these files
evidence: `git diff f7a7d1a2d..768398e12 -- submodules/sing-tun box.go route/ protocol/masque/ protocol/wireguard/endpoint.go | wc -l` → `0`; grep confirms `endpoint.go:96: options.UDPFragmentDefault = true`, `outbound.go:181: options.UDPFragmentDefault = true`
grade:    static
link:     a zero diff on both loci plus the live presence of the fix in the code prove the promise is not affected
verdict:  NOT AFFECTED

### P3. A typo in `detour` is visible at start.

**Reasoning:** The witness — a config with a typo in the tag is rejected at start. The locus of fix 029 (early detour resolution in `Start` instead of lazy) lives in `protocol/wireguard/endpoint.go` — a file the diff does not touch (the new `endpoint_rebind_lx.go` is a separate file of the same package, it does not interfere with the start path). The mutation "a return to lazy resolution with caching of a miss" did not occur. The `PROMISE F004-P3` marker is absent; the locus is confirmed by the comment `lx: SPEC 029`.

locus:    protocol/wireguard/endpoint.go:200-206 ("lx: SPEC 029 — resolve the detour now, not lazily at first dial")
killer:   remove the early resolution from Start — a miss would again be cached forever with the symptom "the node is dead, nothing in the logs"; the diff does not touch the file
evidence: `git diff f7a7d1a2d..768398e12 -- … protocol/wireguard/endpoint.go | wc -l` → `0`; grep: `endpoint.go:200: // lx: SPEC 029 — resolve the detour now, not lazily at first dial`
grade:    static
link:     a zero diff on the locus file and the live early resolution in the code — the promise is not affected
verdict:  NOT AFFECTED

### P4. Tunnel shutdown finishes quickly.

**Reasoning:** The witness — a profile with ~20-30 nodes stops without a 10-second hang; the mutation — removing the quiesce stage or the in-flight wake gate. The loci (box.go, route/reachability_common_lx.go) are not touched by the diff (a zero diff). Indirect influence was checked separately, because the nudge introduces a new goroutine that takes `resumeMu` — the very mutex Close hung on in the original bug: the critical section of `RebindStale` is flag checks and a nil-safe passthrough, the heavy `BindUpdate` goes to the device goroutine and is gated by `isClosed`/`isUp`, so Close waits microseconds, not a device rebuild. The nudge/Close race was run under -race — green.

locus:    box.go + route/reachability_common_lx.go (the quiesce stage of SPEC 030)
killer:   block Close on `resumeMu` while the nudge holds it through BindUpdate — it would bring back the summing seconds; in the diff BindUpdate is moved out from under `resumeMu` into the device goroutine
evidence: `git diff f7a7d1a2d..768398e12 -- … box.go route/ … | wc -l` → `0`; `go test -race ./device/ -run 'NudgeRaces'` → `ok github.com/sagernet/wireguard-go/device 59.844s`
grade:    synthetic
link:     a zero diff on the loci plus a race-green nudge-vs-Close race show that the new code does not lengthen the shutdown
verdict:  NOT AFFECTED

### P5. A WG/AWG node with a dead path heals itself — and fast.

**Reasoning:** The task owns the promise; the diff is its v2. I run the witnesses. (1) "a node with a dead first socket recovers after give-up by itself" — the v1 mechanism survived the refactor: `TestHandshakeGiveUpSelfHeal` PASS, the give-up branch of timers.go calls `handleHandshakeGiveUp` → the shared `selfHealRebind`. (2) "a second give-up within the window does not produce a second recreation" — `TestGiveUpRebindDebounce` PASS, plus the v2 strengthening: the window is now shared by all three triggers (`TestSharedDebounceAcrossTriggers` PASS — a give-up inside the window after a nudge is suppressed, the next series heals again). (3) "after wake-up the ping is green in the first seconds, not in the second minute" — exactly the field remainder that v2 closes: the early trigger (`TestEarlyRebindSelfHeal` PASS, red/green against the v1 base by the test's design — I did not repeat the RED run itself on f007282, but the test deliberately does not use the post-fix API) and the nudge (`TestNudgeRebindsStaleSession` PASS — traffic after the nudge flows end-to-end without demand). All three mutations were checked: a rebind without a port change — `TestGiveUpRebindFreshPort`/`TestNudgePinnedPortPreserved` PASS, `SetGiveUpRebind(true, e.options.ListenPort == 0)` (transport/wireguard/endpoint.go:329); there are no background timers/polling — triggers 1-2 live in the existing retry cycle, trigger 3 is paid for by the caller (a grep over lx_giveup_rebind.go: neither `time.Ticker` nor `time.AfterFunc`); the nudge does not wake sleeping ones — candidate 1, refuted by two gates and two tests. Zero cost in a healthy state: `TestNudgeHealthySessionNoop` PASS, `TestEarlyRebindFreshSessionNoop` PASS. `enabled` is true by default (device.go:329). A caveat: the evidence is synthetic — the feature itself states plainly "041 is closed on synthetics and is not yet in a release tag", the field run on the complaint stand is the task's declared remainder, not a defect of the diff. There are no `PROMISE F004-P5` markers; the loci are confirmed by the `lx: SPEC 041` comments.

locus:    submodules/wireguard-go/device/lx_giveup_rebind.go:1-143 (three triggers + the predicate + the shared debounce); device/timers.go:105,113 (calls); protocol/wireguard/endpoint_rebind_lx.go:311-321 (sleep gates); transport/wireguard/endpoint.go:406-412 (passthrough); experimental/libbox/command_server_rebind_lx.go:269-285 (the nudge)
killer:   weaken the stale predicate (remove the RejectAfterTime check) or remove the `!started` gate in RebindStale — the early rebind would hit live sessions, and the nudge would wake sleeping ones; both gates are in place in the diff and covered by tests
evidence: `go test ./device/ -run 'EarlyRebind|Nudge|SharedDebounce|GiveUp|StaleRebind'` → 15/15 PASS, `ok …/device 26.989s`; `go test -race ./device/ -run 'NudgeRaces'` → ok; `go test ./protocol/wireguard/ -run 'RebindStale'` → `ok github.com/sagernet/sing-box/protocol/wireguard 27.614s`
grade:    synthetic
link:     every witness of the promise and every named mutation is closed by a passing test on a real device pair of the harness, including the races under -race
verdict:  HOLDS

### P6. The death of the system stack's acceptLoop is not fatal.

**Reasoning:** The locus is the `submodules/sing-tun` fork (`stack_system.go`). The diff bumps only the `submodules/wireguard-go` gitlink (f007282→1255464); the sing-tun gitlink appears neither in the commit's file list nor in the diff — there is no counter-rollback of fix 040. There are no indirect paths from the wireguard rebind to the system stack's acceptLoop (different stacks, different submodules). The mutation "a silent exit from acceptLoop without relisten" did not occur. The `PROMISE F004-P6` marker is absent (the feature's common marking debt).

locus:    the fork submodules/sing-tun, stack_system.go (warn with errno + relisten + a counter)
killer:   a counter bump of the sing-tun gitlink to the upstream version — the fix would be silently rolled back; in the diff the sing-tun gitlink is untouched
evidence: `git show --stat 768398e12` — in the file list only `submodules/wireguard-go | 2 +-` among the submodules; `git diff f7a7d1a2d..768398e12 -- submodules/sing-tun … | wc -l` → `0`
grade:    static
link:     the diff physically does not reach the repository that carries the fix, so the device-verified behaviour of 040 could not have changed
verdict:  NOT AFFECTED

## Completion call

Promises in total: 6. Held with evidence: 2. Betrayed: 0. Not affected (with evidence): 4. Deferred: 0.
