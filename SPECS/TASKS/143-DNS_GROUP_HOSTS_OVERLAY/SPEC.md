# SPEC: 143 — DNS_GROUP_HOSTS_OVERLAY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [013-DNS_GROUP](../../FEATURES/013-DNS_GROUP/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — the `hosts` key of a DNS group: local names are answered before a network server is selected |
| Status | D (done) — released in `v1.14.4-lx.26`; 2026-10-30, `dns/transport/group` units with `-race` (without tags and with `with_lx_command`), `go vet`, `gofmt`, `go build ./...`, `sing-box check` of the §3 config — green; [IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md); closed by the owner 2026-11-14 |
| Branch | `lx` |
| Build tag | — (package `dns/transport/group`, the lx block of `option/dns.go`; like the group itself — always in the build) |
| Source | Issue [#60](https://github.com/Leadaxe/sing-box-lx/issues/60) (the owner); the occasion — LxBox#185: its own WireGuard server and WARP with IPv4 + IPv6 under one local name, the family chosen by `strategy` |
| Related | [033](../033-DNS_GROUP_SERVER/SPEC.md) (the group mechanism — unchanged), [035](../035-DNS_GROUP_OBSERVABILITY/SPEC.md) (trace, `GetDNSGroups`), [139](../139-CONNECTION_TEST/SPEC.md) (the `dns_member` stage) |

A group gets an optional `hosts` key: a list of servers of type `hosts` that
are queried before a target is selected. A name from their list is
answered locally, the network members are not touched. A name not from the
list goes to the network members by the group mode, unchanged. The behavior of a group
without this key does not change.

## Contents

- [1. Problem](#1-problem)
- [2. Behavior](#2-behavior)
- [3. Config](#3-config)
- [4. Compatibility](#4-compatibility)
- [5. Acceptance criteria](#5-acceptance-criteria)
- [6. Out of scope](#6-out-of-scope)

## 1. Problem

The addresses of outbound and endpoint servers are resolved through
`domain_resolver` (of the node or `route.default_domain_resolver`). This
path goes straight to the transport, bypassing the DNS rules
(`Router.Lookup`, the `options.Transport != nil` branch,
[dns/router.go](../../../dns/router.go)), so neither a `predefined` action
nor a `server: hosts` rule reaches the server address.

`hosts` itself cannot be the default resolver: for any name not in the list
it answers NXDOMAIN ([hosts.go](../../../dns/transport/hosts/hosts.go)), and
all other nodes stop resolving. Putting `hosts` on the `domain_resolver` of
one node is possible, but it does not cover subscriptions and
the common default resolver.

A group of `hosts` and a network server cannot be built: `Start`
rejects `hosts` in `servers`. The ban cannot be lifted: NXDOMAIN is a valid
answer for a group (`isFailure`), and `hosts` would win any `parallel` race,
would collect wins in `fastest`, and in `stable` would yield to no one. Any
name outside the list would break.

## 2. Behavior

### 2.1 The `hosts` layer

1. **Order.** In the group's `Exchange`, after `PushGroup` and before
   `selectTarget`, the `hosts` members are iterated in the order of the key.
   The first hit answers the request. None of them enters target selection,
   the fan-out and the survival mode.
2. **A hit** — all three conditions hold:
   - `Qtype` ∈ {A, AAAA};
   - the member knows the name:
     `adapter.DNSTransportWithPreferredDomain.PreferredDomain(name)` for
     `mDNS.CanonicalName(question.Name)` (the `preferred_by` rule item checks
     it the same way);
   - the member's `Exchange` returned a response without an error with
     `Rcode == NOERROR`.
   The response is returned as is. This includes an empty NOERROR when the
   name has addresses of the other family only (`FixedResponse` filters by
   `Qtype`): a record with IPv4 only gives an empty response to an AAAA
   query, and the query does not go to the network. Consequence:
   `strategy: ipv6_only` on a name with IPv4 only gives `empty result` and a
   dial failure — `/etc/hosts` in the OS behaves the same way; this behavior is documented
   and stays.
3. **A miss** — any hit condition is not met (the name is not known, another
   `Qtype`, the member answered non-NOERROR or with an error: a race with a
   file reread after a positive `PreferredDomain`). The next `hosts` member is
   checked; when they run out, the request goes to the network members by the
   group mode with the same message — the [SPEC 033](../033-DNS_GROUP_SERVER/SPEC.md) path does not change in any
   mode.
4. **Health.** The `hosts` members get no ERROR and WIN records, are not in
   the set of clean ones, do not take part in the fan-out and survival, do
   not become `current`, do not appear in `GroupState().Members`. `Reset`
   does not touch them (there is nothing to reset).
5. **Cache** — unchanged: the hit response is cached above the group under
   its tag with the TTL of the `hosts` response (`C.DefaultDNSTTL`), as the
   `hosts` response is cached through a rule.

### 2.2 Composition and validation

6. **`servers`** — required and non-empty: a group without network
   members does not start (the existing constructor check). `hosts` and
   `fakeip` in `servers` are rejected at start; the error text for
   `hosts` points to the `hosts` key.
7. **`hosts`** — an optional list of tags. Each tag: exists in the manager;
   the type is strictly `hosts` (any other, including `fakeip`, `udp`,
   `group` — a start error); no duplicates; not equal to the group's tag; not
   in the `servers` of the same group. An empty list (`[]`, badjson collapses
   it to nil) equals the absence of the key.
8. **Dependencies.** The `hosts` tags enter the group's `Dependencies()`
   together with `servers`: the manager starts them before the group and
   catches cycles by the same mechanism.
9. **Nesting.** An inner group with its own `hosts` key is an ordinary member
   for the outer one: its layer works inside its `Exchange`, the outer one
   does not know about it.

### 2.3 Observability (SPEC 035, SPEC 139)

10. **A hit:** the server that answered (`SetEffectiveServer`) — the tag
    and type of the `hosts` member; the trace gets one `answered` probe with
    its tag, type `hosts` and rtt; the `dns_member` stage of the connection
    test ([SPEC 139](../139-CONNECTION_TEST/SPEC.md)) is recorded by the fact of the hit — opened and closed
    right after the exchange (a stage is visible from the moment of opening,
    and a miss leaves no stages; the exchange is local and has no child
    stages), the subject — the member's tag, `type: hosts`; a debug log
    "hosts hit via <tag>".
11. **A miss:** nothing — no probe, no stage, no health record; `fanned` /
    `survival` are not touched. The trace of a miss is byte for byte equal to
    the trace of the same group without the `hosts` key.
12. **`GetDNSGroups`:** the snapshot does not change, the `hosts` members are
    not in `Members`. The proto is not touched.

## 3. Config

A field in the lx block of `option.GroupDNSServerOptions`:

```go
Hosts badoption.Listable[string] `json:"hosts,omitempty" reference:"dns_server"`
```

```jsonc
{
  "dns": {
    "servers": [
      { "type": "hosts", "tag": "local",
        "predefined": { "wg.home": ["203.0.113.10", "2001:db8::10"] } },
      { "type": "udp", "tag": "google",     "server": "8.8.8.8" },
      { "type": "udp", "tag": "cloudflare", "server": "1.1.1.1" },
      { "type": "group", "tag": "resolver",
        "hosts": ["local"],
        "servers": ["google", "cloudflare"],
        "mode": "stable" }
    ],
    "final": "resolver"
  },
  "route": { "default_domain_resolver": { "server": "resolver", "strategy": "prefer_ipv6" } }
}
```

`wg.home` in an endpoint address gets both addresses from `local`, `strategy`
chooses the family; any other name goes to `google`/`cloudflare` by the
`stable` mode.

## 4. Compatibility

- A config without the `hosts` key — the group behavior does not change in any
  mode, the trace is the same.
- A config with `hosts` in `servers` failed at start and still fails; the
  error names the `hosts` key.
- Upstream has no `group` type; upstream files are not changed
  (`option/dns.go` — inside the existing lx block).
- LxBox: the validator and the config contract get a new optional group
  field; the ban on `hosts` in `servers` stays. Outside the core scope.

## 5. Acceptance criteria

Units of `dns/transport/group` (`-race`, `-ldflags=-checklinkname=0`):

- an A hit: the response is from `hosts`, the network members were not
  called — in `stable`, `fastest`, `parallel`;
- a record with IPv4 only, an AAAA query: NOERROR without answers, the
  network not called;
- a miss: the result and the number of calls of the network members are equal
  to a group without the `hosts` key — in three modes, including the
  `parallel` fan-out and the survival mode;
- a name from the list, `Qtype` TXT → the network;
- two `hosts` members: the first by the order of the key that knows the name
  answers;
- `PreferredDomain` true, `Exchange` returned NXDOMAIN → a miss, the network
  is called;
- health: after a series of hits and misses the `hosts` members have no
  records, `GroupState().Members` does not contain them, `Current` is not
  their tag;
- trace: on a hit `effective` = the `hosts` tag and exactly one `answered`
  probe of type `hosts`; on a miss the probes are only the network ones; the
  `dns_member` stage of [SPEC 139](../139-CONNECTION_TEST/SPEC.md) is present on a hit and absent on a miss;
- at least one test against the core's `hosts` transport, not a stub (`predefined`,
  without files) through the manager — covers the NOERROR/NXDOMAIN contract and
  `PreferredDomain`;
- validation: the `hosts` tag not found; the type is not `hosts` (`fakeudp`,
  `fakeip`); a duplicate in `hosts`; a tag in both `hosts` and `servers`; a
  tag equal to the group; `hosts` without `servers` — the existing error;
  `hosts` in `servers` — an error with a hint.

DoD: `go vet` and `gofmt` on the affected packages, `go build ./...`,
`sing-box check` accepts the §3 config.

## 6. Out of scope

- LxBox: the validator, the contract, the `hosts` form in the DNS editor.
- A layer for other local types with `PreferredDomain` (`local`, `mdns`,
  `resolved`): the mechanism is applicable to them, but there is no decision —
  the key accepts only `hosts`.
- A network fallback for a family that is missing in the record (`A`-only +
  AAAA → network): contradicts the semantics of the OS hosts, not done.
- Changes to the `GetDNSGroups` proto.
