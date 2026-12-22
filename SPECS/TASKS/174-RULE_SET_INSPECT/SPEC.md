# SPEC: 174 — RULE_SET_INSPECT

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [006-OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — a libbox export: a summary and a trimmed tree of a rule set for viewing in the client |
| Status | I (implemented) — the scope and contract were approved by the AI PM on the owner's instruction, 2026-12-03; in `lx`, shipped in v1.14.7-lx.47. The tests of `common/srs` and `experimental/libbox` are green; the comparison with `Dump()` and the heap measurement on five real sets were done locally on macOS arm64. Not called on Android or from L×Box |
| Branch | `lx` |
| Build tag | none: new lx files in `common/srs` and `experimental/libbox`, upstream files do not change |
| Source | L×Box: a button to view a set in the rule editor; request of 2026-12-03 |

## Contents

- [1. Purpose](#1-purpose)
- [2. The call](#2-the-call)
- [3. Output](#3-output)
- [4. The verdict](#4-the-verdict)
- [5. Memory](#5-memory)
- [6. Where the code is](#6-where-the-code-is)
- [7. Criteria](#7-criteria)
- [8. Known limitation](#8-known-limitation)
- [9. What is not included](#9-what-is-not-included)

## 1. Purpose

L×Box shows the contents of a rule set (`.srs` or source `.json`) in a window: a summary on top, below it JSON with trimmed lists. The core parses the set; the app receives ready JSON of a few kilobytes.

`rule-set decompile` is not suitable for this: it restores all domains into memory at once. On `geosite-ru-blocked-all` (1.67 million suffixes) that is hundreds of megabytes of heap in the process that holds the tunnel.

## 2. The call

```go
// experimental/libbox
func InspectRuleSet(path string, listLimit int32) (*StringBox, error)
```

- `path` — the set file. The format is determined by the content: a file with the magic bytes `SRS` is binary, otherwise source JSON. The extension is not taken into account.
- `listLimit` — how many elements to keep in each list. `0` and less — 100.
- The return is a `*StringBox` with JSON (§3), as with `FormatConfig`: a bare string in the return of an exported function kills the process on android/arm64 ([SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.md)).
- The error is text: the file cannot be read, is not a rule set, the version is newer than supported, it is corrupt. A corrupt file gives an error, not a process crash.
- The call writes nothing and does not touch the running core.

## 3. Output

```json
{
  "format": "binary",
  "version": 3,
  "limit": 100,
  "rules_total": 1,
  "counts": { "domain": 99, "domain_suffix": 840, "domain_regex": 2 },
  "verdict": "flat",
  "tree": {
    "version": 3,
    "rules": [
      {
        "domain": ["accounts.google.com", "…"],
        "domain_suffix": [".android", "…"],
        "domain_suffix_total": 840,
        "domain_regex": ["^a", "^b"]
      }
    ]
  }
}
```

| Field | Value |
|---|---|
| `format` | `binary` (`.srs`) or `source` (JSON) |
| `version` | the version of the set from the file |
| `limit` | the applied list length limit |
| `rules_total` | the number of top-level rules |
| `counts` | the exact number of values by condition kind across the whole set, including nested rules. For a binary set this is what `rule-set decompile` would give: the set stores domains without repeats and subnets after range merging, so the count may be smaller than in the source JSON the set was built from. For source JSON — as written in the file; the keys are the set's field names (`domain`, `domain_suffix`, `ip_cidr`, `port`, …), for an AdGuard set — `adguard_domain`. The flags `network_is_expensive` and `network_is_constrained` are counted by the number of rules where they are set. Kinds with zero are absent |
| `verdict` | `flat` or `compound`, §4 |
| `compound_rules` | only with `compound`: up to the first five compound top-level rules, §4 |
| `compound_total` | only with `compound`: how many top-level rules are compound |
| `tree` | the set in the form of source JSON (`version`, `rules`) with trimmed lists |

### Trimming in `tree`

- Every list is trimmed at every level: condition values, the list of top-level rules, `rules` inside a logical rule.
- Next to a trimmed list `<key>` there is `<key>_total` with the full length. An untrimmed list has no `_total`. For the list of rules this is `rules_total` in the same object.
- The core does not insert an "… N more" marker: the app puts it from `_total`.
- The names and shape of the fields are as `rule-set decompile` writes them: a list of one value is written as a scalar (`"domain": "example.com"`), ports as numbers.
- Which elements stay:
  - `domain` and `domain_suffix` of a binary set — the first alphabetically, that is the start of the list that `decompile` would give;
  - `ip_cidr`, `source_ip_cidr` of a binary set — the first by address order;
  - `adguard_domain` — the first in the order of storage in the file; strings in AdGuard syntax (`||example.org^`);
  - the other lists and all lists of source JSON — the first in file order.
- `network_interface_address` and `default_interface_address` are not trimmed: these are short lists of interface addresses.

## 4. The verdict

The verdict shows whether any rule of the set contains an "and"; the rules themselves are joined by "or".

The conditions of a rule are divided into groups the same way as in matching (`route/rule/rule_abstract.go`, `evaluateGroups`): within a group one match is enough, between groups all are needed.

| Group | Conditions |
|---|---|
| `destination_address` | `domain`, `domain_suffix`, `domain_keyword`, `domain_regex`, `adguard_domain`, `ip_cidr` |
| `source_address` | `source_ip_cidr` |
| `destination_port` | `port`, `port_range` |
| `source_port` | `source_port`, `source_port_range` |
| a group of its own for each | `query_type`, `network`, `process_name`, `process_path`, `process_path_regex`, `package_name`, `package_name_regex`, `network_type`, `network_is_expensive`, `network_is_constrained`, `wifi_ssid`, `wifi_bssid`, `network_interface_address`, `default_interface_address` |

- A rule is flat if it has no more than one group and no `invert`. A logical rule is flat if its mode is `or`, it has no `invert` and all nested rules are flat.
- `flat` — all rules are flat: a match with any entry of the set means a match with the set.
- `compound` — at least one rule is compound. In `compound_rules`, for each of the first five:

```json
{ "rule": 3, "reason": "groups", "groups": ["destination_address", "destination_port"] }
```

`rule` is the number of the top-level rule from zero. `reason`: `groups` (the rule has several groups, they are listed in `groups`), `invert`, `logical_and`, `nested` (a compound rule inside a logical `or`). With several reasons the first in this order is named.

The verdict is computed for ordinary application and does not cover one case: when a set is applied with `rule_set_ip_cidr_match_source`, `ip_cidr` is matched against the source address and moves to the `source_address` group.

## 5. Memory

- A binary set is read by upstream's `srs.Read` without restoring the lists: in memory it is the same as in an ordinary load of the set by the core.
- Domains are walked as a stream over the compressed set, without `domain.Matcher.Dump()`: all are counted, only the first `limit` alphabetically are held in memory. The set in sing is not exported, so it is read through a mirror of the structure (`unsafe`), the way upstream in the same package reads `netipx.IPSet`. A test checks the layout of the mirror against the sing type through `reflect` and fails if sing changes it.
- Subnets are counted by ranges, without the full list of prefixes.
- Criterion: the export's heap peak is not higher than the peak of an ordinary load of the same set (`srs.Read` without restoring), measured on one stand. The reference sets: `geosite-category-ads-all` (189 thousand suffixes) and `geosite-ru-blocked-all` (1.67 million).
- Source JSON is read whole by the upstream parser; its memory is proportional to the file size. Large sets are distributed as `.srs`.

## 6. Where the code is

| What | Where |
|---|---|
| parsing, counters, trimming, verdict | new `common/srs/inspect_lx.go`, `inspect_domain_lx.go` |
| export | new `experimental/libbox/ruleset_inspect_lx.go` |
| tests | `common/srs/inspect_lx_test.go`, `experimental/libbox/ruleset_inspect_lx_test.go`; the step `go test (rule-set inspection, race)` in `lx-ci` |

## 7. Criteria

1. The counters and the kept elements match `srs.Read` with restoring (`Dump()`): synthetic sets in the repository — version 1 with a "domain and suffix" pair, the current version, AdGuard, a nested logical, IDN; real sets — by a local run through an environment variable.
2. The verdict: a flat set, a set with two groups in a rule, a set with logical `and`; separately `invert` and "a domain together with `ip_cidr`" (one group).
3. The layout of the mirror matches the sing types.
4. A corrupt file gives an error, not a panic.
5. The heap peak per §5 on the two reference sets.
6. Source JSON and the binary file of the same set give the same `verdict`; `counts` match when the source set has no repeats or overlapping subnets.

### Measurement (2026-12-03, macOS arm64, Go 1.26.11)

The heap peak on top of the file itself, limit 100. "Was" is full decompilation (`srs.Read` with restoring, as `rule-set decompile`); "load" is `srs.Read` without restoring, as the core loads a set; "export" is `Inspect`.

| Set | Entries | Was | Load | Export | Export time | Output |
|---|---|---|---|---|---|---|
| `geosite-category-ads-all` | 189,244 suffixes | 45–46 MB | 6.5 MB | 6.5 MB | 0.22 s | 2.0 KB |
| `geosite-ru-blocked-all` | 1,665,305 suffixes | 356–358 MB | 47.1–47.4 MB | 47.1 MB | 1.4 s | 1.7 KB |
| `geoip-ru` | 25,421 subnets | 4.4–5.0 MB | 3.0 MB | 3.0–4.3 MB | — | 1.7 KB |
| `geoip-ru-blocked` | 88,585 subnets | 10.2 MB | 9.3–9.4 MB | 9.4–9.5 MB | 0.014 s | 1.9 KB |
| `geosite-google` | 99 + 840 + 2 | 0.5 MB | 0.1 MB | 0.3 MB | 0.001 s | 4.4 KB |

- On all five the counters and kept elements matched `srs.Read` with restoring.
- The measurement is `TestLXInspectRealFiles` with the paths in `LX_INSPECT_FILES`, two runs in a row; a dash is the spread between them. The peak is taken by polling `runtime.MemStats` at `GOGC=5`, so that uncollected garbage does not inflate the figure. At the usual `GOGC` the same runs give up to 54–63 MB on `geosite-ru-blocked-all` both for load and for export: this is file-reading garbage waiting for collection.
- The time is on Apple M1; it was not measured on a phone. The call is synchronous.
- For subnet sets the export is sometimes 0.1–1.3 MB above the load: temporary prefix lists of one range.

## 8. Known limitation

A large source `.json` is read into memory whole: there is no streaming parse for it, and the memory criterion of §5 does not apply to it. Accepted (AI PM, 2026-12-03): presets and downloadable sets are binary, a large source is rare.

## 9. What is not included

- Search in a set and paged output: only the start of each list.
- A CLI command and a gRPC call: there is one consumer — the app through libbox.
- Changes to `rule-set decompile` and to the loading of sets by the core.
