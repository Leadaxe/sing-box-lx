# PLAN: 143 — DNS_GROUP_HOSTS_OVERLAY

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [013-DNS_GROUP](../../FEATURES/013-DNS_GROUP/FEATURE.md) · contract — [SPEC.md](SPEC.md)

## Files

| File | What changes |
|------|--------------|
| `option/dns.go` | inside the lx block of `dns-group`: the field `Hosts badoption.Listable[string] \`json:"hosts,omitempty" reference:"dns_server"\`` after `Servers` |
| `dns/transport/group/group.go` | `Transport`: `hostsTags []string`, `hosts []*hostsMember`. `NewTransport`: validation of `hosts` (duplicates, self-inclusion, intersection with `servers`), adapter dependencies = `servers` + `hosts`. `Start`: resolving the `hosts` tags, checking the type `C.DNSTypeHosts` and the presence of `DNSTransportWithPreferredDomain`; the error text for `hosts` in `servers` — `server type hosts is not allowed in servers, put it under "hosts": <tag>` (for `fakeip` — the previous one). `Exchange`: after `PushGroup`, before `selectTarget` — `if response, ok := t.exchangeHosts(ctx, message); ok { return response, nil }` |
| `dns/transport/group/hosts.go` (new) | `hostsMember{tag, transport adapter.DNSTransport, preferred adapter.DNSTransportWithPreferredDomain}`; `exchangeHosts(ctx, message) (*mDNS.Msg, bool)`: the `Qtype` A/AAAA gate, name canonicalization, a loop over `t.hosts`: `PreferredDomain` → the [SPEC 139](../139-CONNECTION_TEST/SPEC.md) stage (`beginMemberLx`/`endMemberLx` take `*member` — give them a common minimal input: tag, type, outbound) → `Exchange` → on `err == nil && Rcode == NOERROR`: `SetEffectiveServer`, `RecordAttempt{answered, rtt}`, debug log, `return response, true`; otherwise the next one |
| `dns/transport/group/conntest_lx.go` | unchanged: `hostsMember` embeds `member`, `beginMemberLx`/`endMemberLx` get `&h.member` |
| `dns/transport/group/hosts_test.go` (new) | tests of SPEC §5: a fake `hosts` (`C.DNSTypeHosts`, `PreferredDomain` by a name→addresses map, `Exchange` = `dns.FixedResponse` / NXDOMAIN like the real one) + one test through the manager with a real `hosts.RegisterTransport` and `option.HostsDNSServerOptions{Predefined: …}`; the helper `newTestGroupWithHosts` next to `newTestGroup` |
| `dns/transport/group/group_test.go` | `TestManagerRejectsLocalSourceMember`: the new error text for `hosts`, a separate `fakeip` case |
| `dns/transport/group/conntest_lx_test.go` | the `dns_member` stage on a `hosts` hit; its absence on a miss |
| `SPECS/FEATURES/013-DNS_GROUP/FEATURE.md` | parameter table: the `hosts` row; Data flow: the stage "hosts layer" before target selection; "Rules and guarantees": composition (`hosts` only through the key), layer health; "Boundaries": the order of `hosts` matters, families without fallback; task table: the 143 row |
| `SPECS/TASKS/033-DNS_GROUP_SERVER/SPEC.md` | §2 "refusal of `fakeip`/`hosts`" → "in `servers`; `hosts` — through the `hosts` key, SPEC 143" |
| `docs-lx/lx-config.md`, `docs-lx/lx-config.ru.md` | §5: the `hosts` field in the field block, a paragraph on the layer semantics (hit/miss/empty NOERROR/no health), the example of SPEC §3; a feature table row — a mention of SPEC 143 |
| `SPECS/README.md` (Roadmap), `SPECS/FEATURES/README.md` (row 013: `033 · 035 · 143`), `docs-lx/lx-changelog.md` (`#### Unreleased` above the last tag) | indexes |
| `SPECS/TASKS/143-DNS_GROUP_HOSTS_OVERLAY/IMPLEMENTATION_REPORT.md` | what was done, runs, status I in the SPEC header and Roadmap |

## Decisions

- **A hit by `PreferredDomain`, not by rcode.** This is the upstream interface
  "a local source knows the name" (it powers the `preferred_by` rule item),
  while the rcode contract of `hosts` (NXDOMAIN = don't know) is an
  implementation detail of someone else's file. The `Rcode == NOERROR` check
  after the exchange stays as insurance against a race with a file reread.
- **The layer is before `selectTarget` and outside `access`.** `t.hosts` is
  immutable after `Start`, the exchange with `hosts` is local and does not
  block; do not drag it under the group mutex (the rule of PLAN [033](../033-DNS_GROUP_SERVER/SPEC.md): do not
  call a member's `Exchange` under the lock).
- **The adapter dependencies include `hosts`**: otherwise the manager may
  start the group before the `hosts` transport; a cycle with `hosts` is
  impossible, but the check is uniform.
- **An `answered` probe on a hit.** The [SPEC 035](../035-DNS_GROUP_OBSERVABILITY/SPEC.md) trace is a chronology of
  probes; without it the event "hosts answered" is visible only by
  `effective`. On a miss — nothing: a miss is not a probe.
- **The [SPEC 139](../139-CONNECTION_TEST/SPEC.md) stage on a hit** — otherwise the address source disappears
  in the connection test.
- **The message to the network is the same.** `hosts.Exchange` does not
  mutate the request; no copy is needed.

## Order

1. The `hosts_test.go` tests + the `group_test.go` edits — they fail before the implementation.
2. `option/dns.go`, `group.go`, `hosts.go`, `conntest_lx.go` — the package tests are green.
3. Docs and indexes.
4. IMPLEMENTATION_REPORT.md, status I.

## Verification

```
GOTOOLCHAIN=$(cat go.version) gofmt -l dns/transport/group/ option/
GOTOOLCHAIN=$(cat go.version) go vet ./dns/transport/group/ ./option/
GOTOOLCHAIN=$(cat go.version) go test -race -count=1 -ldflags=-checklinkname=0 ./dns/transport/group/ | tail -3
GOTOOLCHAIN=$(cat go.version) go build ./...
GOTOOLCHAIN=$(cat go.version) go run ./cmd/sing-box check -c <config of SPEC §3>
```

`lx-ci.yml` runs `./dns/transport/group/` in the [SPEC 139](../139-CONNECTION_TEST/SPEC.md) job (`-race`) — the
new tests get into CI without editing the workflow.

## Pitfalls

- `badoption.Listable` + badjson: `"hosts": []` arrives as nil — test "an
  empty list = no key" through `badjson` parsing, not through a struct
  literal.
- The tests' `fakeMember` has the type `C.DNSTypeUDP`; the layer needs a fake
  with the type `hosts` **and** the `PreferredDomain` interface — without it
  `Start` must reject the tag.
- `-race` is mandatory: the miss fan-out writes records from goroutines, the
  layer does not; the test "miss = a group without hosts" compares call
  counters, not timings.
- A real `hosts` without `path` reads the system file (`NewDefault`); in a
  test through the manager give `Path: [<an empty temp file>]` + `Predefined`
  so as not to depend on `/etc/hosts`.
