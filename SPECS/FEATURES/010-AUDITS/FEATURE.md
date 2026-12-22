# FEATURE 010 — AUDITS — systematic review of our own delta

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Process feature (permanent work of the fork) |
| State | First cycle completed and closed |

The fork accumulates a delta on top of someone else's base, and this delta has no external
reviewer: upstream does not look at it, and users see only the symptoms.
An audit is a way to find defects in it before a device finds them.

Difference from [RESEARCH](../011-RESEARCH/FEATURE.md): research answers
a **question** ("can we do X"); an audit is an exhaustive review of **what is already
written** along several axes, with a register of findings and mandatory remediation.

## Method

Three mandatory elements; without them an audit degrades into a list of suspicions:

1. **Multi-axis coverage.** The delta is walked along a fixed set of axes
   (correctness, concurrency, resources, security, compatibility…),
   not "let's see what turns up".
2. **Adversarial verification of every finding.** A finding is not accepted
   on the strength of the claim alone — someone tries to refute it. In the first cycle this
   filtered out 5 of 32.
3. **Remediation and explicit skips.** Every confirmed finding is either
   fixed or marked as a deliberate trade-off with a justification.

The value comes precisely from the second point: without it the register fills up with
plausible but false findings, and trust in it is lost.

## Result of the first cycle (022)

| Metric | Value |
|--------|-------|
| Axes | 10 |
| Findings claimed | 32 |
| Confirmed | **27** (0 critical, 1 high, 1 medium, 6 low, 19 nit) |
| Refuted | 5 |
| Fixed | **24 / 27** |
| Skipped deliberately | 3 (sanctioned trade-offs / cost of a rebase) |

The two most expensive findings:

- **P0** — in h2-CONNECT of the `masque` outbound (removed on the 1.15 line) the context was ignored, and the connection hung
  forever (see [MASQUE_WARP](../009-MASQUE_WARP/FEATURE.md)).
- **P1** — idle-suspend resurrected a guard-suspended AWG, which hung the core
  on Android (see [ENERGY](../008-ENERGY/FEATURE.md)).

Both are at the junction of features, that is, exactly where an ordinary review of a single task
does not see them. This is the main argument for an exhaustive audit.

Remediation went in a separate branch `lx-spec022-audit-fixes`.

## Tasks of the feature

| Task | Role | Status |
|------|------|--------|
| [022 — LX_DEEP_AUDIT](../../TASKS/022-LX_DEEP_AUDIT/SPEC.md) | First cycle: 10 axes, register of 27 findings, remediation | C |

The register of findings with analysis is in the task's `SPEC.md`.

## Maintenance notes

- **An audit goes stale.** The 022 register describes the delta at the time of the pass;
  tasks 028–032 were not part of it. A repeat cycle makes sense after
  large additions or a change of base.
- **Nit findings are recorded too.** 19 of the 27 were minor, but it is
  cheaper to fix them in a batch than one by one on the next touch of a file.
- **A related activity is the delta inventory** for
  [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.md): a full pass over 314 files
  against `upstream/testing` (at the time of collection)
  has not been done and is comparable in size to an audit.
