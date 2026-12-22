# FEATURE 020 — IMPAIR — a test outbound that degrades the line

> 🌐 Русская версия: **[FEATURE.ru.md](FEATURE.ru.md)**.

| Field | Value |
|------|----------|
| Type | Product feature, testing tool |
| Build tag | `with_lx_impair`; part of `LX_TAGS` and of the AAR (owner's decision 2026-11-25) |
| State | ✅ In releases since `v1.14.4-lx.37` and `v1.15.0-lx.1-rc.2`. Unit tests of the model and integration tests on loopback pass; no field runs |

> 📖 Every key with its range and examples — [docs-lx/lx-impair.md](../../../docs-lx/lx-impair.md).

## Purpose

The `impair` outbound degrades every connection opened through it, in both directions, from one end
and without privileges. It connects like `direct` or through its own `detour`. Placed under a proxy
node, it degrades the road to the proxy server; placed over an outbound, it degrades what goes through
that outbound.

Load balancing, failover, `urltest`, chains and transports have to be tested on a bad line: narrow,
uneven, with losses and outages. A real network to the servers is usually better than that. Testing
through netem needs root and a kernel module, which a phone does not give and a consumer router gives
not always.

## Controlled parameters

One object, `link_params`, sets how the line is degraded. It is the same in five places: on the outbound
(its line), in a sublink, in a schedule entry, in the `impair set` command and in a
`lx.impair_profiles` profile. 

| `link_params` key | What it sets | Default |
|---|---|---|
| `profile` | a template: the line returns to defaults and takes it, the other keys tune it | none |
| `rate` | bottleneck speed, `bit`/`kbit`/`mbit`/`gbit` or `unlimited` | no limit |
| `queue` | queue depth: time at the current speed or size in bytes | 50 ms |
| `delay`, `jitter` | extra one-way delay and its uniform spread | 0 |
| `reorder` | datagrams may overtake each other because of the spread | no |
| `loss`, `loss_burst` | loss share and average length of a loss run | 0, 1 |
| `stream_stall` | how long a stream stops on a loss | max(200 ms, 2·delay + 4·jitter) |
| `vary` | speed jumps from [min, max] with period `every`; `false` — turn off | none |
| `outage` | an outage | none |
| `up`, `down` | the same line keys for one direction | — |
| `stall` | random stops of the whole line; `false` — turn off | none |
| `reset` | break the connections when an outage begins (only in an entry, `set`, a sublink) | none |

| Outbound key | What it sets | Default |
|---|---|---|
| `direct` connection keys (`detour`, `bind_interface`, `routing_mark`, `connect_timeout`, …) | what to connect through and how | as in `direct` |
| `link_params` | the outbound's line | no degradation |
| `sublinks` | sublinks `{match, link_params}` for a part of the connections | none |
| `schedule` | entries `{at, link_params}` and/or `{at, sublinks}` | none |
| `schedule_repeat` | the length of the cycle after which the schedule starts over | one pass |
| `start` | what the schedule is counted from: process start or first traffic | process start |
| `seed` | random seed for reproducible runs | random |
| `lx.impair_profiles` (config root) | custom line templates shared by all `impair` | none |
| build tag `with_lx_impair` | whether the `impair` type is in the build | present in `LX_TAGS` and the AAR |

## Inputs

- The outbound config.
- Connections and UDP sockets that routing, groups or other outbounds open through it.
- Time: speed jumps, stalls and the schedule run on the process clock.
- The commands `SetImpair`, `ScheduleImpair`, `GetImpairStatus` through `StartedService`.

## Outputs

- Connections to the destination through its own `detour` or directly, with degraded delivery in both directions.
- A warning in the log at start: that the line is degraded on purpose and with which parameters.
- Line events in the log at the moment they happen: schedule entries (an outage, `reset`, a change of
  parameters) — INFO, the start and end of a `stall` — DEBUG; `vary` jumps are not written.
- Per-direction counters in the log on close: portions, bytes, drops by queue, by loss, by
  outage, stream stalls.
- Config validation errors naming the key and the allowed range.
- Live control through `StartedService`: `SetImpair` (change the line or sublinks now),
  `ScheduleImpair` (a new schedule starting from the config state, with `now` or `first_use` and a repeat),
  `GetImpairStatus` (template, state and counters of the line and of each sublink, schedule position);
  CLI `sing-box api impair set|schedule|status`, available through the `api` service, `lxd` and libbox.

## Data flow

1. When the outbound is created, the keys are validated, profiles are expanded into the parameters of the outbound's line and
   of the sublinks; custom profiles are all validated, even unused ones.
2. When a connection is opened, a sublink is chosen: the first one whose `match` fits and whose `every`/`share`
   selected it. The domain is taken from the destination or from the route metadata.
3. The dial waits while sending is cut on the line of the outbound or of the sublink, but not longer than
   `connect_timeout`, and fails on timeout; an outage with `reset` rejects immediately; an outage on
   receive only does not hinder opening.
4. Each portion of data (a datagram or a stream chunk up to 4 KB) passes the bottleneck of the outbound's line
   for its direction, then, if there is one, the sublink's bottleneck: transmission time at the current
   speed, then delay with spread, at each stage.
5. Datagrams are dropped when the queue is full, on loss and in an outage; streams on the same
   events are delayed: a loss turns into a stream stall, as with TCP retransmission.
6. The event loop applies schedule entries and stall boundaries on time, without waiting for traffic;
   commands are applied immediately.

## Rules and guarantees

- Without the `with_lx_impair` tag the `impair` type is rejected when the config is read, with a clear error;
  the rest of the core behaves as upstream.
- There is one bottleneck per line and per direction: connections through one `impair` share it, as
  they share a real line; sublink connections also share the sublink's bottleneck.
- A sublink is a second stage after the outbound's line, not a replacement: an outage of the outbound's line
  stops the sublink's connections too, a sublink `reset` rejects only its own connections.
- Changing the profile resets everything the previous one set, including stalls and outages.
- `[]` and `{}` are forbidden: turning off is written as the value `false`, because the config decoder drops
  empty values.
- A stream does not lose data or change its order, including on close: `Close` returns
  immediately, and what was written before it passes the queue and delay in the background and goes into the carrier, for no more than 5 s;
  what did not make it is lost. Connections are broken immediately by a scheduled outage with `reset` and by closing the outbound itself.
- The keys `loss` and `reorder` are the only source of random loss and reordering of datagrams;
  they are also dropped by a full queue and in an outage.
- The same `seed` with the same config and the same order of events gives the same losses,
  jumps, stalls and `share` choices; `ScheduleImpair` restarts the generators.
- A wrong key, a wrong unit, an out-of-range value, an out-of-order schedule and an entry
  that changes nothing are config validation errors.
- The hot path does not allocate memory per portion of data and does not create a timer per packet.

## Boundaries

- This is a testing tool. It is in release binaries and in the AAR (150 KB), so that the line can be
  degraded on any installed core. It does nothing until the config has `type: impair`.
- Receive is degraded after the real network: the real line carried this traffic anyway, its load
  and queue do not change. The sender at the other end sees the RTT of the real network.
- There is no inbound side: only what this end sends and receives through the outbound is degraded.
- Speed is counted by the payload of the carrier connection, without IP, UDP and TCP headers.
- `loss_burst` and `reorder` do not act on streams.

## Tasks of the feature

| Task | What it did | Status |
|---|---|---|
| [164 — IMPAIR_OUTBOUND](../../TASKS/164-IMPAIR_OUTBOUND/SPEC.md) | The whole outbound: line model, datagrams, streams, schedule, profiles, tag wiring | I |

## Documentation

[docs-lx/lx-impair.md](../../../docs-lx/lx-impair.md) — the keys with their ranges, schedules, profiles,
control at run time and test recipes.

## Maintenance notes

- The touch on upstream is one registration insert in the shared outbound list behind a marker. On a merge it
  is carried over by hand next to the neighboring `chain` insert.
- The integration tests bring up a full sing-box instance through the shared registry, so they build
  only with the tag and live in an external test package: otherwise the registry and the outbound package would import
  each other.
- The speed tests run on real clocks and loopback sockets; on a heavily loaded machine they
  can miss the tolerance.
