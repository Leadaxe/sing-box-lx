# SPEC: 209 — AWG_COUNTER_TAG

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — the tag `<c>` in the templates `i1`–`i5` of AmneziaWG |
| Status | I (implemented) — in releases since `v1.14.11-lx.62` and `v1.15.0-lx.1-rc.13`; tests on loopback, no run against a live AmneziaWG server |
| Source | the owner's side, 2026-12-25: `<c>` occurs in live subscriptions, and a node with it does not load |
| Related | [207](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/207-AWG_CHECK_AT_BUILD/SPEC.md) (the check of the templates, line 1.14), [009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) |

## Problem

`<c>`, the packet counter, came with AmneziaWG 1.5. amneziawg-go dropped it in v0.2.16, and our parser follows
amneziawg-go, so a config or a subscription with `<c>` was refused with `unknown tag`. The Linux kernel module
of Amnezia still accepts it.

| Implementation | `<c>` |
|----------------|-------|
| amneziawg-go 1.0.4 | 8 bytes, big-endian, one counter for the process that also counts data packets |
| amneziawg-go from v0.2.16 | unknown tag |
| amneziawg-linux-kernel-module (`src/junk.c`, `src/send.c`) | 4 bytes, big-endian; a random value at every handshake, plus one after every packet sent from `i1`–`i5` |

## Decision

As in the kernel module:

- 4 bytes, big-endian, like `<t>`;
- a new random value at every handshake;
- plus one with every packet sent from `i1`–`i5`; an unset template sends nothing and does not count, nor do
  the junk of `jc` and the decoys of `id`/`ip`/`ib`;
- several `<c>` in one template have the same value;
- `<c 8>`, with an argument, is an error, as in both implementations that know the tag.

The packets are decoys: the server does not parse them, so the length and the value need not match it.

The counter belongs to one burst and not to the node, so handshakes that run at once share nothing.

Code: line 1.14 — `device/obf_counter.go` of the wireguard-go fork, called from `device/send.go`; line 1.15 — `transport/wireguard/awg_template.go` and `burst` in `transport/wireguard/awg_layer.go`.

## Check

- The packets of one handshake on the wire, five `<c>` in four templates mixed with the other tags: the value
  grows by one with every packet, is the same within a packet, and the bytes around stand in their places.
- Many handshakes at once under `-race`: each has a consecutive counter and its own start.
- The step over `0xffffffff` goes to 0. `<c 8>` is refused with the name of the field.
- `sing-box check` accepts `lx-test/config/awg2_basic.json` with `<c>` in `i2`.
