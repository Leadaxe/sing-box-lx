# FEATURE 011 — RESEARCH — research and working out solutions

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|-------|-------|
| Type | Process feature (permanent work of the fork) |
| State | Live; the result is a decision, not necessarily code |

Not every task ends in code. Part of the work is to find out **whether something can
and should** be done: assess feasibility, test a hypothesis
on a stand, design a mechanism and find a hole in it before implementation.

The value of such a task is in the recorded answer. A negative result
("this cannot be done, here is why") is worth as much as a positive one:
it closes a direction and keeps it from being revisited half a year later.

Difference from [AUDITS](../010-AUDITS/FEATURE.md): an audit checks **what is already written**
in an exhaustive pass; research answers a **question** before anything is written.

## How we run it

- The task type in the header is `Q (question/research)`.
- The outcome is recorded explicitly, including the **rejected** options and the reason for rejection.
- A rejected direction is not deleted: the record exists so that it
  is not proposed again.
- A mechanism that was designed but not implemented stays a **design record** —
  if the decision changes, the work does not start from zero.

## Tasks of the feature

| Task | Question | Answer | Status |
|------|----------|--------|--------|
| [107 — MASQUE_UPSTREAM_1_15_COMPARISON](../../TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) | Does the upstream 1.15 MASQUE replace our outbound | As a transport it is stronger than ours, but as it was it did not work with WARP. The answer is applied in [110](../../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md): the 1.15 line runs on the upstream `masque-client`, our outbound is removed. Register of defects on both sides, three of ours fixed in 108 | C |
| [027 — UTLS_OVER_QUIC](../../TASKS/027-UTLS_OVER_QUIC/SPEC.md) | Is a uTLS fingerprint over QUIC feasible | Research completed | C |
| [024 — RUNTIME_LOOP_GUARD](../../TASKS/024-RUNTIME_LOOP_GUARD/SPEC.md) | Protection from `detour`/`selector` loops assembled at runtime | **Not in the core** — the protection moved to the UI (LxBox) | DEFERRED |
| [012 — TCP_DOWNLINK_STALL_ZOMBIE_CONNS](../../TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.md) | Why a download gets stuck (↑517 ↓0) | An umbrella over several causes; the WG part was closed by 010, the rest does not reproduce | C |

Task 012 is also listed in [HOTFIXES](../004-HOTFIXES/FEATURE.md) — it started
as a bug and closed as an investigation without code. This is fine: the role of a task
is defined by its result, not by its original wording.

## Analysis of the decisions

**024 — why the guard is not in the core.** The core rejects a static loop at startup,
but a loop assembled at runtime through `SelectOutbound` is not checked at all —
the result is a `fatal stack overflow` and a process crash. The event model E1–E5
and the linearization of the race via `topologyMu` were worked out and checked
adversarially: the deadlock and false-positive cases **held up** under the check,
while the TOCTOU case did **not**. Even a full core guard turned out to leak without
covering the endpoint manager, `Remove` and side channels of history, and without
removing the pointer/tag mismatch after a runtime `Create`. Conclusion:
it is cheaper and more reliable not to let the user assemble a loop in the UI. The core
is not touched.

**012 — why it was closed without a fix.** The symptom was observed on different nodes,
including WG, which means more than one phenomenon stood behind it. The proven WG part
was closed by the GRO fix (010). For the rest there is no explanation, and the symptom
does not reproduce — we did not close it with a plausible but unverified
hypothesis.

## Where to look for the answer

Some questions are settled not by reasoning but by reading someone else's source:
the protocol contract is set by Xray, and next to it live clients on our own base
that have already solved the same task. A map of sources — which project is useful for what,
what lies where and how to take the configuration of someone else's client off a device —
is in [docs-lx/lx-reference-cores.md](../../../docs-lx/lx-reference-cores.md).

## Maintenance notes

- **Fact first, hypothesis second.** Capturing the wire, a configuration
  or a dump is cheaper than one build iteration. The symptom "hangs without an error" looks the same
  for a bug of ours, for a missing feature and for a dead server —
  they can be told apart only by measurement.
- **Someone else's client on the same device is a control measurement.** If it brings up
  the node and we do not → the cause is on our side; if both are silent → the cause is outside the core.
- **A stand must not distort the mechanism.** The probe from 012 muted `ReadWaiter` and thereby
  masked the bug under study; an instrument that changes what it measures gives a false
  negative result.
- **A hypothesis is checked by measurement, not by reasoning.** In 020 a logical
  hypothesis about the memory holder was refuted by a stand measurement —
  the conclusion changed to the opposite.
- **We record the rejected explicitly**, otherwise it comes back: several
  directions were closed again before the reason for the rejection
  was written down.
