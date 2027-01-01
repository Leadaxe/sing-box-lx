# SPEC: 139 — CONNECTION_TEST

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Features:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md) · [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — `StartConnectionTest`: active connection test with a stage trace. The RPC is a §3.6 bridge; the trace (`common/lxtrace` and its insertions) is lx logic isolated under CONSTITUTION §3.2–3.3, with its merge cost fixed in §10 |
| Status | D (done) — released in `v1.14.4-lx.24`; release 1 on `lx` 2026-10-27, release 2 on `lx` 2026-10-28; see [IMPLEMENTATION_REPORT.md](IMPLEMENTATION_REPORT.md); closed by the owner 2026-11-14. Addition 2026-11-29: response headers in the result (§3.3), owner's decision; on `lx`, checked live through WARP, shipped in `v1.14.4-lx.39`. Addition 2026-12-01: STUN test through the router (§3.5), owner's decision — on `lx`, checked by the owner on a router through the launcher (the request to `stun.rtc.yandex.net` went direct by the rule, stages shown), shipped in `v1.14.6-lx.42`. Addition 2026-12-01: network quality test through the router (§3.6), approved by the owner, shipped in `v1.14.7-lx.44`; the same release unfolds a manual group on the `outboundTag` path (§4, criterion 22). Addition 2026-12-26: MatchRoute (§3.7), owner's decision — on the 1.15 line, for `v1.15.0-lx.1-rc.13`; see [HISTORY.md](HISTORY.md) |
| Branch | `lx` |
| Related | [#59](https://github.com/Leadaxe/sing-box-lx/issues/59) (request: DNS through the router and rule match — closed by this task) · [Leadaxe/LxBox#176](https://github.com/Leadaxe/LxBox/issues/176) ("Connection Check" screen) · [058](../058-GET_URL_VIA_OUTBOUND/SPEC.md) (HTTP probe through a node — the model for errors and body limits) · [018](../018-DNS_QUERY_STREAM/SPEC.md) · [035](../035-DNS_GROUP_OBSERVABILITY/SPEC.md) (DNS attribution and group probes) · [017](../017-CONNECTION_DETOUR_CHAIN/SPEC.md) · [038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md) (libbox return shape) |

## Contents

- [1. Problem](#1-problem)
- [2. Summary](#2-summary)
- [3. Contract](#3-contract)
- [4. Stages](#4-stages)
- [5. Rules and guarantees](#5-rules-and-guarantees)
- [6. Findings](#6-findings)
- [7. Boundaries](#7-boundaries)
- [8. Acceptance criteria](#8-acceptance-criteria)
- [9. Delivery in two releases](#9-delivery-in-two-releases)
- [10. Merge cost (CONSTITUTION §3.1 a3)](#10-merge-cost-constitution-31-a3)
- [Appendix A. Example trace](#appendix-a-example-trace)

## 1. Problem

When a user reports "it does not open", the core has no single answer: none
of its calls says which path the request takes and where it breaks:

- `URLTestOutbound` and `GetURLViaOutbound` check a single node and bypass
  rules, sniffing and group selection.
- The DNS stream shows queries that already happened, but does not tie them
  to the connection they were made for.
- A connection error arrives as one string. The cause often lies
  outside the route: the node address is resolved by a DNS server that
  itself goes through another node, and that node does not answer. The user sees
  "node A does not work" and fixes the wrong node.
- Connections rejected by a rule or failed before tracking never appear in
  the connection list.

Request #59 asked for two calls: a DNS lookup through the router and a rule
match without dialing. A match on synthetic input is inaccurate: without
sniffing, the app, `network` and port, the rules give a different answer
than for an application's connection. This task replaces both calls with one test
that has a selectable depth: `DEPTH_DNS` answers the first call of #59
(addresses, latency, the answering server and the matched DNS rule, per
query type); `DEPTH_ROUTE` answers the second (rule, action, outbound, and
the chain with groups and detours unfolded — the `group`, `chain` and
`detour` stages).

## 2. Summary

`StartConnectionTest` is an active test: the core makes a request
through its whole pipeline (DNS → rule → group → node → its detours →
tunnel → HTTP) on behalf of a given source, and records every stage: what
was done, inside which stage, how long it took and how it ended. Stages are
streamed as they run. The last message of the stream is the result: the
HTTP outcome, the root cause and the findings.

Retrospection (analysis of past connections) is not part of this task.

## 3. Contract

### 3.1 Protocol

```proto
// lx:begin lx_command
rpc StartConnectionTest(ConnectionTestRequest) returns (stream ConnectionTestProgress) {}

// On whose behalf the test runs. All fields are optional; fill those the
// rules use to tell sources apart on the given platform.
message ConnectionTestSource {
  string inbound = 1;      // inbound tag; empty — no inbound
  string packageName = 2;  // Android
  int32 uid = 3;           // 0 — not set; on Android derived from packageName when the platform provides a package manager (§7)
  string processPath = 4;  // desktop
  string sourceIP = 5;     // router: address of a LAN device
  string sourceMAC = 6;
  string authUser = 7;
}

message ConnectionTestRequest {
  string link = 1;                      // http/https URL
  string outboundTag = 2;               // empty — through the router; a tag — directly through that node or endpoint
  ConnectionTestSource source = 3;
  bool appDNS = 4;                      // first issue the DNS queries the app would issue
  string connectIP = 5;                 // connect to this address instead of the DNS answer
  bool fresh = 6;                       // false — as in operation (cache, live connections); true — everything from scratch
  ConnectionTestDepth depth = 7;
  string network = 8;                   // "tcp" (default) or "udp"
  uint32 timeout = 9;                   // ms; 0 — default 15000; ceiling 60000
  uint32 maxBytes = 10;                 // as in GetURLViaOutbound: default 256 KiB, ceiling 1 MiB
  repeated HttpHeaderPair headers = 11;
}

enum ConnectionTestDepth {
  DEPTH_HTTP = 0;      // the full path up to the HTTP response
  DEPTH_DNS = 1;       // only the app's DNS queries (implies appDNS)
  DEPTH_ROUTE = 2;     // DNS (if appDNS) + rule, group and node selection; nothing is dialed
  DEPTH_CONNECT = 3;   // up to an established tunnel, no request to the target
}

message ConnectionTestAttr {
  string key = 1;
  string value = 2;
}

enum ConnectionTestStageResult {
  STAGE_RUNNING = 0;
  STAGE_OK = 1;
  STAGE_FAILED = 2;
  STAGE_SKIPPED = 3;        // not run: an earlier stage failed or the depth does not reach it
  STAGE_REUSED = 4;         // not run: something ready was used (cache, live connection, tunnel already up)
  STAGE_NO_ACK = 5;         // run, but the protocol does not confirm its success
  STAGE_NOT_EVALUATED = 6;  // not computed: data was missing (e.g. the address is unknown)
}

message ConnectionTestStage {
  uint32 id = 1;            // unique within the test, increasing
  uint32 parent = 2;        // 0 — top-level stage
  string kind = 3;          // vocabulary — §4
  string subject = 4;       // what the stage is about: tag, domain, address
  uint32 startMs = 5;       // since the start of the test
  uint32 durationMs = 6;
  ConnectionTestStageResult result = 7;
  string error = 8;         // the cause as is; empty unless FAILED
  repeated ConnectionTestAttr attrs = 9;
}

enum ConnectionTestFindingLevel {
  FINDING_INFO = 0;
  FINDING_WARNING = 1;
  FINDING_PROBLEM = 2;
}

message ConnectionTestFinding {
  string code = 1;                      // vocabulary — §6
  ConnectionTestFindingLevel level = 2;
  repeated uint32 stages = 3;           // stages it refers to
  repeated ConnectionTestAttr attrs = 4;
}

message ConnectionTestResult {
  string error = 1;         // error of the test itself (invalid request); empty — the test ran
  uint32 rootCause = 2;     // stage id; 0 — the path was completed
  repeated ConnectionTestFinding findings = 3;
  uint32 httpStatus = 4;
  bytes body = 5;
  bool truncated = 6;
  string contentType = 7;
  uint32 elapsedMs = 8;
  bool stagesTruncated = 9; // the stage cap (§5.15) was hit; the tree is incomplete
  repeated HttpHeaderPair responseHeaders = 10; // headers of the same response; rules — SPEC 058 §2.4
  bool headersTruncated = 11;                   // some headers dropped by the 16 KiB limit
}

message ConnectionTestProgress {
  oneof event {
    ConnectionTestStage stage = 1;    // a new stage (RUNNING) or its completion — same id
    ConnectionTestResult result = 2;  // the last message of the stream
  }
}
// lx:end lx_command
```

### 3.2 Error model

| Outcome | Response |
|---------|----------|
| The path was completed and the target server answered with any status | `result.error == ""`, `rootCause == 0`, HTTP fields filled. Non-2xx is data, not an error (as in `GetURLViaOutbound`). A redirect is not followed: the test answers whether this URL opens, so a 3xx is the answer, with its `Location` on the `http` stage |
| The path broke (DNS, `reject` rule, dial, TLS, timeout…) | `result.error == ""`, `rootCause` points to the stage, HTTP fields empty. A connection failure is a test result, not a call error |
| Invalid request: malformed URL, unknown node or inbound tag, `network = "udp"` deeper than `DEPTH_ROUTE` | A stream of one `result` with `error`; no stages |
| The limit of concurrent tests is reached | `result.error = "busy"` |
| The service is not STARTED | transport error (`os.ErrInvalid`), as in `URLTestOutbound` |
| Build without `with_lx_command` | `Unimplemented` (stub twin) |

Cancellation — the client closes the stream. All connections of the test
are closed, no result is sent.

### 3.3 libbox shape

```go
func NewConnectionTestRequest() *ConnectionTestRequest
func (r *ConnectionTestRequest) SetLink(link string)
func (r *ConnectionTestRequest) SetOutboundTag(tag string)
func (r *ConnectionTestRequest) SetInbound(tag string)
func (r *ConnectionTestRequest) SetPackageName(name string)
func (r *ConnectionTestRequest) SetUID(uid int32)
func (r *ConnectionTestRequest) SetProcessPath(path string)
func (r *ConnectionTestRequest) SetSourceIP(ip string)
func (r *ConnectionTestRequest) SetSourceMAC(mac string)
func (r *ConnectionTestRequest) SetAuthUser(user string)
func (r *ConnectionTestRequest) SetAppDNS(enabled bool)
func (r *ConnectionTestRequest) SetConnectIP(ip string)
func (r *ConnectionTestRequest) SetFresh(fresh bool)
func (r *ConnectionTestRequest) SetDepth(depth int32)
func (r *ConnectionTestRequest) SetNetwork(network string)
func (r *ConnectionTestRequest) SetTimeout(ms int32)
func (r *ConnectionTestRequest) SetMaxBytes(n int32)
func (r *ConnectionTestRequest) SetHeaders(headers *HTTPHeaders)

type ConnectionTestHandler interface {
	OnStage(stage *ConnectionTestStage)
	OnResult(result *ConnectionTestResult)
	OnError(message string)
}

func (c *CommandClient) StartConnectionTest(request *ConnectionTestRequest, handler ConnectionTestHandler) (*ConnectionTestSession, error)
func (s *ConnectionTestSession) Cancel()
```

- The request is an object with setters: there are many parameters,
  most of them optional.
  `HTTPHeaders` is the builder from `GetURLViaOutbound`.
- Stage, result and finding are structures with fields; attributes and lists
  are slices (on the 1.14 line, where gomobile builds libbox, — getters and iterators). No
  `CommandClient` method returns a bare string ([038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md)).
- The handler and session shape follows upstream `StartNetworkQualityTest`
  and `StartSTUNTest`.
- `OnError` fires only on a transport failure of the stream. An error of
  the test itself (`result.error`: invalid request, `busy`) arrives in
  `OnResult`, so a client must not wait for `OnError` on it.
- The server response lives in the result, not in a stage: a test has one
  `http` stage, and the stage tree stays uniform. `ConnectionTestResult`
  carries the same fields as `GetURLResult` — status, body, Content-Type,
  truncation, and headers through `Headers()` / `HeadersTruncated()`
  under the rules of [SPEC 058](../058-GET_URL_VIA_OUTBOUND/SPEC.md) §2.4
  (owner's decision 2026-11-29), the 64 KiB bound on accepted headers
  included: a response above it is an error of the `http` stage. Headers are not written to stage attrs,
  the trace or the core log. The body limit stays `maxBytes`; a test
  without a body is `DEPTH_CONNECT`, not a separate field.
- The certificate of the target is verified with the roots and the NTP
  clock of the core, as in [SPEC 058](../058-GET_URL_VIA_OUTBOUND/SPEC.md):
  a root from the `certificate` section is trusted, and `target_tls` does
  not fail because the system clock is wrong while `ntp` is configured.
- A redirect is not followed and the redirect chain is not collected: the
  next hop is a new connection to another host with its own DNS, rule and
  node, which this test did not trace. To follow it, the client starts a
  new test on `Location` (owner's decision 2026-11-29).

### 3.4 CLI

`sing-box api connection-test <url>` with flags for the request fields.
It prints the stage tree as it arrives and then the result. Needed for lxd
machines, desktop and test stands.

### 3.5 STUN test through the router

Upstream `StartSTUNTest` with an empty `outboundTag` opens its UDP socket
on the default outbound (`route.final`) and bypasses the rules. In a build
with `with_lx_command` an empty tag means the same as in
`StartConnectionTest`: the test goes through the router.

```proto
message STUNTestRequest {
  string server = 1;
  string outboundTag = 2;  // empty — through the router; a tag — directly through that outbound, as upstream
}

message STUNTestProgress {
  // upstream fields 1–8
  // lx:begin lx_command
  ConnectionTestStage stage = 100;  // a stage of the routed test (new or completed — same id)
  bool routed = 101;                // the test went through the router
  uint32 rootCause = 102;           // final message: stage id; 0 — the path was completed
  bool stagesTruncated = 103;       // final message: the stage cap (§5.15) was hit
  // lx:end lx_command
}
```

- **Entry.** The STUN client writes into a packet pipe that enters the
  router as an ordinary UDP connection: destination — the STUN server as
  given (a domain stays a domain, so domain rules see it), `network = udp`,
  inbound type `lx-stun-test`, a loopback source with an ephemeral port.
  Sniffing, rule actions, group selection and detours are the production
  ones (§5.1). One routed connection carries the whole test: the packets
  to the alternate address of the NAT type detection go through the node
  the first packet selected, as they do for an application's socket.
- **No source.** The request has no `ConnectionTestSource`: rules by
  inbound, process, package, user and source address do not match. The
  test answers where the core sends UDP to this server by destination.
- **Stages.** The trace runs with the full depth as a probe (§5.7, §5.12,
  §5.14 hold; rule counters of [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md)
  do not count it). Stages are those of §4 up to the open socket: `route`,
  `group`, `chain`, `dial`, `detour`, `lookup`, `dns`, `wake`, `udp`,
  `quic`… The STUN exchange itself is not a stage: its outcome is the
  upstream phases and result.
- **Stream.** A message with `stage` set repeats the last progress fields
  (phase, external address, latency, NAT types), so a client that does not
  know the field sees a duplicate of the previous progress. `routed` is
  set on every message of a routed test. The final message carries the
  upstream result and `rootCause`.
- **Errors.** A STUN failure stays in `error` of the final message, as
  upstream. When the router refused the connection (a `reject` rule, a
  missing outbound, a failed dial of the first hop), `error` is that
  cause, not the STUN timeout, the `route` or `dial` stage is `FAILED`,
  and `rootCause` points at it (§5.2).
- **Limits.** A routed test takes one of the 4 test slots (§5.10); with
  none free the final message is `error = "busy"`. No router in the
  service — `Unavailable`; the test never falls back to `route.final`.
- **Connection list.** The test connection is visible there under its
  inbound type (§5.8).
- **With a tag** nothing changes: the socket opens directly on that
  outbound, no stages, `routed` is false. To get the upstream behaviour of
  the empty tag, pass the tag of `route.final` explicitly (`GetRules`
  lists the final).
- **Without `with_lx_command`** the call is upstream's: an empty tag is
  `route.final`, the lx fields are never set.

libbox keeps upstream `StartSTUNTest` and its handler untouched; over a
routed test they deliver phases and the result without stages. Stages come
through the lx method:

```go
type STUNTestStagesResult struct { /* STUNTestResult fields + Error string, Routed bool, RootCause int32, StagesTruncated bool */ }

type STUNTestStagesHandler interface {
	OnProgress(progress *STUNTestProgress)
	OnStage(stage *ConnectionTestStage)
	OnResult(result *STUNTestStagesResult)
	OnError(message string)
}

func (c *CommandClient) StartSTUNTestWithStages(server string, outboundTag string, handler STUNTestStagesHandler) (*STUNTestSession, error)
```

`OnProgress` does not fire for a message that only repeats the progress
next to a stage. A failed test arrives in `OnResult` with `Error` and
`RootCause`, as in the connection test (§3.3); `OnError` fires only on a
transport failure of the stream. The routed test has no timeout of its
own, as upstream: the NAT type detection reads a missing reply as an
answer, so cutting it short would report a stricter NAT type. A safety
cap of 2 minutes ends a test that hangs. CLI: `sing-box api stun` prints the stages as they arrive
when the test is routed.

### 3.6 Network quality test through the router

Approved by the owner 2026-12-01; shipped in `v1.14.7-lx.44`.

Upstream `StartNetworkQualityTest` with an empty `outboundTag` opens every
connection on the default outbound (`route.final`) and bypasses the rules.
In a build with `with_lx_command` an empty tag means what it means in
`StartConnectionTest` and `StartSTUNTest`: the test goes through the
router. The protocol does not change: neither the request nor the
progress messages get new fields, and this test has no stages.

- **Entry.** The test receives a dialer that brings each of its TCP
  connections into the router as an ordinary one: `network = tcp`,
  inbound type `lx-nq-test`, source — loopback with an ephemeral port,
  destination as the test dials it (a domain stays a domain). Sniffing,
  rule actions, group selection and detours are the production ones
  (§5.1).
- **What the router sees.** The test description is downloaded from the
  host of `configURL`. Load and responsiveness connections dial the
  `test_endpoint` of that description when it is set, not the host of the
  URL; rules by domain see `test_endpoint`, TLS sniffing sees the host of
  the URL.
- **Each connection is routed on its own.** The test opens up to 16
  connections per direction plus short responsiveness connections. Rules
  and groups decide for each one separately, as for application traffic;
  the description host and the load host may leave through different
  nodes.
- **Names.** With a tag the test resolves the host itself through that
  outbound. Through the router the domain enters the router, and the DNS
  of the core resolves it by its own rules.
- **No source.** Rules by inbound, process, package, user and source
  address do not match.
- **No stages.** The test returns only the upstream progress and result.
  The path to the test host is shown by `StartConnectionTest` with the
  same address. Every connection of the test is a probe: the rule
  counters of [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) do not count
  them.
- **Errors.** A failed test stays in `error` of the final message, as
  upstream. When the router refused a connection (a `reject` rule, no
  outbound, the first hop did not open), `error` carries that reason,
  not the broken connection the HTTP client saw.
- **HTTP/3.** `http3` with an empty tag is an error in the final
  message: "http3 through the router is not supported, pass an outbound
  tag". The packet pipe of §3.5 drops packets when its queue is full;
  under QUIC load that would understate the speed. The test does not
  fall back to `route.final`.
- **Limits.** One network quality test through the router runs at a
  time: two tests share the channel and understate each other's speed.
  The test also takes one of the 4 test slots (§5.10) for its run. When
  another quality test through the router is running or no slot is free,
  the final message is `error = "busy"`. With a tag there are no limits,
  as upstream. No router in the service — `Unavailable`. The run
  time is bounded by upstream `maxRuntimeSeconds` (20 s by default).
- **Connection list and statistics.** The connections of the test are
  visible in the connection list under their inbound type (§5.8), and
  their traffic is counted for the nodes it passed through. With a tag
  the connections are not tracked.
- **Accuracy.** Speed and idle latency match a test with a tag, RPM
  through the router is lower. The entry into the router is an in-memory
  pipe, handed to the test at once. The test computes responsiveness as
  the mean of the TCP connect, TLS and first response times; through the
  router the measurement has no TCP connect time, and the connection
  setup lands in the TLS time, so the mean is higher and RPM lower.
  Measured on the NanoPi (criterion 21): download and upload speed
  within 3.4 % with a run-to-run spread of 15–40 %, RPM lower by
  21–38 %, daemon CPU time under load about 1.5× of a test with a tag.
  RPM of the two paths is not comparable.
- **With a tag** nothing changes. To get the upstream behaviour of the empty
  tag, pass the tag of `route.final` explicitly.
- **Without `with_lx_command`** the call is upstream. `sing-box tools
  networkquality` and the standalone `NewNetworkQualityTest()` of libbox
  do not go to the core and do not change.

libbox and the CLI do not change: upstream `StartNetworkQualityTest` and
`sing-box api networkquality` with an empty tag go through the router.

### 3.7 MatchRoute: which rule applies

Owner's decision 2026-12-26: a person types a site, the running core answers
which rule of the current config applies, by which rule set, and to which
node the connection goes. The site is not connected to.

`rpc MatchRoute(MatchRouteRequest) returns (MatchRouteResponse)`, unary, in
builds with `with_lx_command`; without the tag — `Unimplemented`. In libbox —
`CommandClient.MatchRoute`; `apiVersion` does not change.

**How it works.** The rules are matched by the router's own loop
(`matchRule`), the one every connection goes through. The connection is
described by the request and handed over with a trace, so it is not counted
in the rule counters, is not recorded as refused and moves nothing in the
groups. A recorder in the context sees the connection at every match, before
the rule changes it.

**Request.** Only `target` is required: a domain, an address, `host:port` or
a URL. Case, spaces around and a dot at the end do not matter; national
letters are converted to `xn--`. What is not set the core determines as for
a real connection.

| Condition of a rule | From where |
|---|---|
| `domain`, `domain_suffix`, `domain_keyword`, `domain_regex` | `target`; `domain` when the target is an address |
| `ip_cidr`, `ip_is_private`, `ip_version` | the address in `target`, or the one found by `appDNS` or a `resolve` rule |
| `port`, `port_range` | `port`, else the port of `target`, else 443 |
| `network` | `network` |
| `protocol`, `client` | `protocol`, `client`; without them the sniffer, when a `sniff` rule runs |
| `inbound`, `auth_user` | `source.inbound`, `source.authUser` |
| `source_ip_cidr`, `source_ip_is_private` | `source.sourceIP`, else 127.0.0.1 |
| `source_port`, `source_port_range` | `sourcePort`, else a random one |
| `source_mac_address`, `source_hostname` | `source.sourceMAC`, `sourceHostname`, else the neighbor table by the source address |
| `process_name`, `process_path`, `process_path_regex` | `source.processPath` |
| `package_name`, `package_name_regex` | `source.packageName` |
| `user_id`, `user` | `source.uid` (or by the package on Android), `user`; `user` = `root` is also `user_id` 0 |
| `rule_set` | the same values, by the conditions inside the set |
| `clash_mode`, `network_type`, `network_is_expensive`, `network_is_constrained`, `wifi_ssid`, `wifi_bssid`, `gateway_mac_address`, `interface_address`, `network_interface_address`, `default_interface_address`, `dns_server_address`, `dns_search_domain`, `preferred_by` | the state of the core and the device at this moment; cannot be given |

- **`appDNS`.** The mechanism of the connection test (A, AAAA, HTTPS through
  the DNS rules): the rules are matched for the first address of the answer.
  A program behind TUN without fakeip connects to an address, so for it set
  `appDNS`. Without it the answer is right for a connection that comes with a
  domain: from a proxy inbound or with a fakeip address. An address in
  `target` makes no query.
- **Sniffing.** A `sniff` rule reads what a browser would send: a TLS
  ClientHello for port 443 and `https`, an HTTP request for port 80 and
  `http`. For another port and for UDP the first bytes are unknown: the
  sniffer gets nothing and returns at once, without waiting for its timeout.
  A given `protocol` switches the sniffer off; for `tls`, `http` and `quic`
  the domain of `target` then counts as sniffed at the `sniff` rule.
  To check a site over QUIC, set `network` = `udp` and `protocol` = `quic`.
- **Given values are known from the first rule.** A real connection learns
  its protocol, client and, behind TUN, its name only at a `sniff` rule. With
  `protocol`, `client` or `domain` given, a rule on them that stands before
  `sniff` matches here and does not match for a real connection.

**Response.**

- `error` — an invalid request or a refusal before the first rule, such as a
  fakeip address without a record (then `ruleIndex` is -1 and `rule` is empty),
  or why the router would refuse the connection at the named rule: a failed
  `resolve`, a node without UDP. `reject` and `hijack-dns` are answers, not
  errors.
- `ruleIndex` — the place in `route.rules` from zero, as `Rule.Index` of
  `GetRules`; -1 — no rule matched, `rule` is `final`.
- `rule`, `action`, `outbound`; `chain` — the outbound and, through its
  groups, the node they point at now. A `balancer` group picks per
  connection, its last pick is shown.
- `ruleSet` — the set by which the rule matched, the first one in the order
  of the rule. Empty when the rule matched by a condition of its own, also
  when a set repeats it, and for an inverted rule. In a logical rule: `or` —
  of the first branch that matched, `and` — of the first branch that has one.
  `rule_set_ip_cidr_match_source` is taken into account.
- `ruleSets` — every set of the config that holds the target, in config
  order, the sets of the DNS rules included. The core unloads a set no rule
  uses, so such a set is never listed. A set that matched the source is in
  `ruleSet` only.
- `addresses`, `dnsServer`, `dnsRule`, `dnsError` — the `appDNS` query; the
  addresses also come from a `resolve` rule. `dnsServer` is empty when the
  DNS rule answered itself. With `dnsError` there is no address, and the
  rules are matched for the domain; a real program would not connect.
- `notEvaluated` — the rules up to the matched one, itself included, whose
  outcome depends on something unknown, with the reason: the address of a
  domain (without `appDNS` and `resolve`), and after a `sniff` rule the
  domain, the protocol or the client. Set the missing field to settle them.

The answer to `video.test`; `ruleIndex` is 0 and is not printed:

```json
{
  "rule": "rule_set=[ads video]",
  "action": "route",
  "outbound": "proxy",
  "chain": ["proxy", "inner", "node"],
  "ruleSet": "video",
  "ruleSets": ["video", "wide", "dns-only"]
}
```

**DNS.** `appDNS` and a `resolve` rule ask DNS and fill its cache as a real
query does. The call is bounded by 15 s.

**What is not there.** A CLI command: the owner's decision of 2026-12-26, the
call is for the clients of the daemon and for Android. Substituting the state
of the device (the last row of the table). `user_id` 0 through `source.uid`,
where 0 means "not set": use `user` = `root`.

## 4. Stages

Each stage is one step of the pipeline. A stage started inside another one
is its descendant at any depth: resolving the node address is a descendant
of dialing the node, the DNS server of that lookup is a descendant of the
lookup, the detour of the DNS server is a descendant of the DNS server, and
so on.

**The vocabulary is open.** The core may add stage kinds and attributes
without changing the protocol. A client renders an unknown kind as `kind` +
`subject` + attributes.

| `kind` | What | Main attributes |
|--------|------|-----------------|
| `app_dns` | DNS query of the app (with `appDNS`), one per type: A, AAAA, HTTPS | type, rule (`dns[i]` or `final`), server, rcode; one `answer` per answer record in answer-section order, presentation format without the class; the owner name leads only when it differs from the queried name (`A 300 192.0.2.1`, `CNAME 300 a.example.`, then `a.example. A 300 192.0.2.1`; `HTTPS 300 1 . alpn="h2,h3" ech="…"`, SvcParam values quoted as `dig` prints them); on NXDOMAIN / NODATA one `authority` per authority record in the same format (`example. SOA 30 …`, TTL as cached: min(SOA TTL, minimum)); `source` = `network` / `cache` with `cache_age` in seconds (and `stale` for an optimistic answer) / `local` (fakeip, hosts: the core answered without a query); absent when no DNS server was asked: a rule answered (`predefined`, `reject`), or the domain strategy dropped the type (`ipv4_only` answers AAAA, `ipv6_only` answers A with an empty NOERROR before any `dns` stage) |
| `route` | Route rule selection | destination, where the domain came from (`request` / `fakeip` / `reverse_mapping` / `sniff` / `none`), sniff result, non-final actions applied in order (`applied`, one per action: `route[0] => sniff`), rule (`rule`: `route[i]` + description or `final`; on a refusal — the rule at which the router refused), action, outbound, rules that could not be evaluated and why |
| `group` | Selection in a group | group type and mode, selected node; for per-connection selection — a marker and the slot |
| `chain` | Unfolding of a `chain` | positions, resolved nodes |
| `dial` | Connection through a node | tag, type, server address; `via_group` — the groups the node was selected through. A manual group (selector) is unfolded to the selected node on both paths, through the router and through `outboundTag`: a `group` for each group of the chain, `dial` names the node |
| `detour` | Handing the connection to a detour | detour tag, what was passed: domain or address |
| `lookup` | Resolving the server address of a node or DNS server | domain, who resolves (`domain_resolver` / `default_domain_resolver` / `dns_rules` with the rule), server, answer |
| `dns` | Query to a DNS server | tag, type, group path, group probes (as in [035](../035-DNS_GROUP_OBSERVABILITY/SPEC.md)), rcode; `connection=new` / `reused` (a pooled server connection); a reused one adds a child `connection` stage, `REUSED`, subject = server address, `reuse=pooled` (idle in the pool) / `joined` (dialed by a parallel query, e.g. A and AAAA of one lookup), `age` in seconds; under `fresh` `connection=new`, `pool=detached`; a cache hit is `REUSED` with `source=cache`, `ttl` (remaining) and `cache_age` in seconds |
| `dns_member` | A DNS group member asked by the group, one per attempt (single, rescue fan, fastest election, parallel); the member's own dial stages are its children | subject = member tag; type, outbound; `rcode` when it answered SERVFAIL; a fan participant that ended after the winner answered is `SKIPPED` with `lost_race=<winner's dns_member id>` |
| `wake` | Waking an idle-suspended WG/AWG endpoint, recorded by the dial that wakes it | subject = endpoint tag; `slept` in seconds, `mode=resume` (device up) / `rebuild` (torn-down device rebuilt); `FAILED` when the endpoint stays down |
| `tcp_connect` | TCP connection | address, local address; `tfo=deferred` when TCP Fast Open connects on the first write; `inside` = the WG/AWG endpoint tag for a connection opened inside its tunnel |
| `udp` | UDP socket (a packet connection or a connected UDP socket) | address, local address; `inside` as for `tcp_connect` |
| `quic` | QUIC connection | address, obfuscation; MASQUE h3 and TrustTunnel h3: server, `sni` / `protocol`; a reused TrustTunnel session is `REUSED` with `session=existing` and `age` |
| `tls` | TLS handshake | SNI, fingerprint, ALPN, version, key share |
| `reality` | REALITY verdict, a child of `tls` | `accepted` / `dest_cert` (the handshake completed without verification: the server did not recognize the client and served the dest certificate) / `invalid_cert` (the certificate failed verification). No verdict when the handshake broke otherwise (reset, EOF) |
| `transport` | Transport over TLS (XHTTP, gRPC, WS, HTTPUpgrade, H2) | type, mode, method, path, HTTP status |
| `auth` | Authentication where the protocol confirms it (Hysteria2, TUIC, naive, TrustTunnel, MASQUE, SOCKS, HTTP CONNECT) | response status. MASQUE: `vhttp=h3` / `h2` / `h1`, `status` (`2xx` on success: the transport does not return the exact code), `refused=access_denied` for a Cloudflare Access TLS alert; a dial over the live tunnel is `REUSED` with `tunnel=existing` and `age`. TrustTunnel: one stage per CONNECT, subject = authority (incl. `_udp2`, `_check`), `status`, `refused=authentication_required` when the server closes the session instead of answering 407; the session itself is `tls` (h2) or `quic` (h3) |
| `wg_handshake` | WG/AWG handshake, recorded before each TCP connect inside the tunnel | subject = endpoint tag; `detour` = the endpoint's detour tag, when it has one; `handshake=new` with `peer`, the stage ending at the handshake time; `handshake=existing`, `REUSED` with `age`; `FAILED` "no handshake with the peer" when there is no session and the dial failed; `NOT_EVALUATED` with `handshake=unknown` when the peer status cannot be read |
| `proxy_header` | Protocol header with no confirmation (VLESS, VMess, Trojan, Shadowsocks) | target; result is always `NO_ACK` |
| `target_tls` | The test's TLS with the target through the tunnel | SNI, ALPN |
| `first_byte` | First bytes of the target's response | — |
| `http` | HTTP response | status, Content-Type, bytes; `location` on a redirect |

The stages of a test are the ones the pipeline ran. If a node sent
the connection somewhere other than the user expected, the trace shows the
actual path, not the expected one.

## 5. Rules and guarantees

1. **Production path.** Through the router, the test enters as an ordinary
   inbound connection with the source metadata: rules, sniffing, group
   selection and detours are the production ones. Through a node
   (`outboundTag`) — the same path as `GetURLViaOutbound`, plus the trace.
2. **Root cause.** Among `FAILED` stages, excluding lost-race siblings
   (§5.13) and failures inside a stage that ended OK after them (the step
   recovered: a transport retried on its own, another server answered;
   a stage its parent does not wait for, such as the XHTTP download
   response, is never recovered — [#89](https://github.com/Leadaxe/sing-box-lx/issues/89)),
   and failures of `app_dns` queries the connection did without (below),
   take the one that finished first and has no failed
   descendants: the deepest failure that stopped the pipeline. Stages
   that did not run because of it are `SKIPPED`. PLAN §4 implements this
   rule.

   An app connects as soon as one of its queries gives an address. So when
   any `app_dns` query gave one, the failures of the others, with everything
   inside them, are not the cause: NXDOMAIN or a reject for HTTPS or AAAA
   next to an answered A. With no address from any of them the cause is in
   DNS. With `connectIP` the address does not come from DNS, so no `app_dns`
   failure is the cause, except at `DEPTH_DNS`, which tests only the queries.
   A query in which the overall timeout expired stays a cause: the test
   ended there. The stages stay `FAILED`, and the finding
   `https_query_rejected` (§6) does not depend on the cause.
3. **Skips are not hidden.** A stage not run because of a cache, a live
   connection or a tunnel already up is `REUSED` with an age, not `OK`
   with zero milliseconds.
4. **No confirmation is not success.** A step whose success the protocol
   does not confirm is `NO_ACK`. Only a later stage (`first_byte`)
   confirms it.
5. **A resolve cycle** is caught at once, not by timeout: re-entering the
   same "resolver, domain" pair among the ancestors gives `FAILED` with an
   attribute pointing to the ancestor stage.
6. **`fresh = true`:**
   - the DNS cache is bypassed at every level, and the test's answers are
     not written to the cache;
   - DNS servers open new connections;
   - node transports open new connections where the protocol allows it.

   The test does not tear down or restart WG/AWG endpoints, MASQUE tunnels,
   TrustTunnel sessions and the connections of external modules: their
   stages are `REUSED` with the age of the connection or of the last
   handshake. Where reuse cannot be controlled at all (Hysteria, Hysteria2,
   TUIC, naive, AnyTLS, `multiplex.enabled`, the gRPC transport, MASQUE,
   TrustTunnel), the
   stage carries `reuse=uncontrolled` under `fresh`.
7. **The test does not change group state:** selector choice, urltest
   history, failover penalties and degradation, `balancer` stickiness.
8. **Through the router the test connection is visible** in the connection
   list and is told apart from production ones by its inbound type.
   Through a node (`outboundTag`) it is not tracked, as with
   `GetURLViaOutbound`.
9. **Depth is respected:** `DEPTH_DNS` and `DEPTH_ROUTE` open no outward
   connections except the DNS queries the depth itself requires.
10. **Only on an explicit action.** The test spends traffic: on metered
    nodes it uses up the quota, and idle WG/AWG endpoints wake up. At most 4 tests
    run at once. A client that keeps the stream open but does not read it
    for 30 s loses the test: the call ends with `DeadlineExceeded` and the
    slot is free again. The same holds for the routed STUN test (§3.5)
    and the routed network quality test (§3.6).
11. **One overall timeout.** When it expires, unfinished stages become
    `FAILED` with cause `timeout`; the root is the deepest of them.
12. **Without a test the production path pays nothing** except checking
    for a trace in the context.
13. **Parallel dials.** When the dialer races several addresses or
    interfaces, the siblings that lost the race are `SKIPPED` with the
    attribute `lost_race=<winner stage id>`, not `FAILED`, and are never
    the root cause. The same holds for the participants of a DNS group's
    fan (rescue fan, fastest election, parallel mode): a participant that
    ends after the winner answered is `SKIPPED` with
    `lost_race=<winner's dns_member id>`. Inside its subtree, a `tls`
    handshake or a `dns` lookup that ends on the request's cancelled
    context is `SKIPPED` with `lost_race=0` (the winner is not known at
    that level). A member that failed on its own before the winner
    answered stays `FAILED`, and so does a stage that ran out of time
    (item 11).
14. **The test owns its connections.** Every connection the test opened,
    including those forced by `fresh`, is closed when the test ends and
    never enters a production pool (XHTTP transport pool, DNS connection
    pool).
15. **Stage cap.** A test records at most 512 stages. Beyond the cap new
    stages are counted but not recorded, and the result carries
    `stagesTruncated`.

## 6. Findings

The core computes findings from the trace and the core state and returns
them as codes with stage references and attributes. The client writes the
text. The vocabulary is open, like the stage vocabulary.

Levels: `info` — a fact about the path; `warning` — the path works, but
may break for another source, after a restart or later; `problem` — a
cause of the failure.

| Code | Level | When |
|------|-------|------|
| `excluded_from_vpn` | warning | The source does not enter the tunnel (`include_package` / `exclude_package` of TUN). The path in the trace is hypothetical |
| `resolve_via_rules_in_source_context` | info | The node's server address is resolved by DNS rules in the source context (the node has a detour and no `domain_resolver`). For another source the resolve path may differ |
| `dependency_outside_route` | info; `problem` when the root cause is inside that node's subtree | The path depends on a node that is not on the route (e.g. a DNS server's detour). Attributes: the node and what depends on it |
| `resolve_cycle` | problem | A resolve cycle was found (§5.5) |
| `ip_rules_not_evaluated` | warning | Address rules were not evaluated: the address is unknown (fakeip, a domain without `resolve`) |
| `fakeip_not_persisted` | warning | fakeip is not persisted across restarts: after a restart, apps with cached addresses get a refusal |
| `fakeip_pool_wrapped` | warning | The fakeip pool wrapped faster than the answer TTL: an old address may have gone to a new domain. Attributes: range size, wrap time, TTL |
| `fakeip_unknown_address` | problem | `connectIP` is in the fakeip range and has no record |
| `fakeip_address_reassigned` | problem | `connectIP` belongs to another domain |
| `fakeip_ipv6_without_tun_ipv6` | warning | AAAA returns IPv6 fakeip, but TUN has no IPv6 address |
| `https_query_rejected` | info | The HTTPS DNS query is rejected by a rule: the client gets no ECH and no ALPN hints |
| `quic_rejected` | info | `udp/443` is rejected by a rule: the browser falls back to TCP |
| `reality_not_recognized` | problem | Verdict `dest_cert`. Possible causes (indistinguishable): `public_key`, `short_id`, SNI outside `server_names`, client version |
| `failed_after_no_ack` | problem | The connection broke after a `NO_ACK` stage. Possible causes: wrong UUID/password, the server could not reach the target, large packets lost (MTU) |
| `partially_reused` | info | The path was completed, but some stages are `REUSED`: the result does not prove the path comes up from scratch |

## 7. Boundaries

- **Only GET over http/https.** No arbitrary methods or bodies (as in
  `GetURLViaOutbound`). `network = "udp"` goes only as far as node
  selection: the test makes no HTTP/3 request.
- **App behavior is not reproduced.** The app's own DNS, ECH, its own
  ClientHello and connections opened before the VPN are not repeated: the
  test reproduces the rules for the source, not its network behavior.
- **Not a retrospective.** Past failures, including connections rejected
  before tracking, are a separate task.
- **The config is not changed,** and the test does not propose changes.
  Findings describe the state; the decision is the user's.
- **Beyond the node's server** the test sees only the end-to-end HTTP
  response.
- **Channel quality is not measured:** speed and NAT type are upstream
  `StartNetworkQualityTest` and `StartSTUNTest`. The connection test does
  not run them; §3.5 and §3.6 only put the STUN test and the quality test
  on the router path.
- **The indistinguishable is not distinguished.** Causes within one class
  (`reality_not_recognized`, silence after `NO_ACK`) are listed, not chosen.
- **Stage granularity depends on the protocol.** Where a protocol
  implementation in an external module does not report intermediate steps
  (for example, QUIC and Hysteria2 authentication happen in one call),
  stages are merged and the outcome is classified by the error.
- **UID from a package** needs the platform package manager, which exists
  only with a `tun` inbound on a platform build (Android). Without it
  `uid` stays 0 and `user_id` rules do not match.
- **`source_port` rules are not covered:** the test's source port is
  ephemeral.
- **Inside a WG/AWG endpoint.** Its outer UDP is dialed by the link of
  `sing-wireguard` on the endpoint's own context, and the domains of its peers
  are resolved there too, at the start of a handshake, so
  the endpoint's own detour and peer lookup never show in a trace: `wake`
  is a leaf, `wg_handshake` its sibling. `wg_handshake` names the detour
  (`detour`), so a handshake that times out points at the detour to test
  next. `wg_handshake` is recorded only
  for TCP: a UDP socket sends nothing to trigger a handshake. Inner TCP
  connects inside MASQUE's userspace stack are not traced.
- **Hysteria2 and TUIC** (sing-quic) open the QUIC connection on the
  client's own long-lived context, so the hop's socket, its detour and its
  `domain_resolver` lookup never show: the hop is one opaque `dial` stage,
  classified by the error on failure (`class=auth` / `quic`; Hysteria2
  answers a wrong password with 404 to look like a web server). Not planned:
  the client keeps that connection alive, so a test usually runs through an
  existing one with nothing to trace; the error classification answers
  the two common questions (wrong password, QUIC blocked); and seeing
  inside would mean forking sing-quic for the trace alone. To be revisited
  if field cases show the classification naming the wrong cause.
- **Approximate findings.** `quic_rejected` for a TCP test matches the
  rules against `udp/443` without sniffing or resolving; `fakeip_pool_wrapped`
  compares with the default answer TTL (600 s), not `rewrite_ttl`.
- **Early-handshake protocols at `DEPTH_CONNECT`.** VLESS, Trojan and
  Shadowsocks send their header together with the first payload. With no
  request there is no payload, so the trace has no `proxy_header` stage at
  this depth; the tunnel is established up to the node's transport.

## 8. Acceptance criteria

1. Through the router: the rule, sniffing, group selection and chain of the
   test match a production connection with the same source metadata.
   Measured on the stand by comparing the `route` and `group` stages with
   the connection-list entry (`rule`, `outbound`, `chain`, sniffed
   `protocol` and `domain`) of an application connection from the same source to
   the same URL.
2. A node with two detours of different protocols, whose address is
   resolved through a DNS server that goes through a node outside the
   route: a tree with correct nesting; with the DNS detour node down, the
   root is its `tcp_connect`, the route nodes' stages are `SKIPPED`, and
   `dependency_outside_route` is reported.
3. A resolve cycle yields `resolve_cycle` before the timeout.
4. A warm path with `fresh = false` gives `REUSED` stages with ages; the same
   path with `fresh = true` runs them, and the DNS cache is unchanged after
   the test.
5. REALITY: a wrong `public_key` gives `dest_cert` and
   `reality_not_recognized` when the dest certificate is publicly trusted
   (with an untrusted one — e.g. a self-signed stand — the verdict is
   `invalid_cert`); a correct one gives `accepted`.
6. A package excluded in TUN gives `excluded_from_vpn`.
7. `connectIP` from the fakeip range without a record gives `route`
   `FAILED` and `fakeip_unknown_address`; with another domain's record —
   `fakeip_address_reassigned`.
8. `DEPTH_ROUTE` opens no outward connections.
9. After a test through a group, the selector choice, urltest history,
   penalties and stickiness are unchanged.
10. Cancellation closes all connections of the test; no goroutine leaks
    (`-race`).
11. Without `with_lx_command` — `Unimplemented`; the [038](../038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md) guard over the
    `CommandClient` surface passes.
12. Response headers (addition 2026-11-29): a test to
    `https://www.cloudflare.com/cdn-cgi/trace` through a WARP node returns
    200, headers with `Server` and `Cf-Ray`, and a body with `warp=on`; a
    redirect returns the 3xx with `Location` among the headers.
13. STUN through the router (§3.5), loopback stand: `route.final` leads
    to an outbound that cannot reach the STUN responder, a domain rule
    sends the server to `direct`. With an empty tag the test returns the
    external address, `routed`, a `route` stage naming that rule and a
    `dial` stage naming `direct`; with the tag of `route.final` it fails
    as before, with no stages.
14. STUN, a `reject` rule for the server: the final message carries the
    rule's refusal in `error`, a `FAILED` `route` stage and its id in
    `rootCause`, without waiting for the STUN timeout.
15. STUN through a urltest group whose UDP node differs from the TCP one
    ([SPEC 168](../019-URLTEST/HISTORY.md#task-168)): the `group` stage
    names the UDP node.
16. STUN without `with_lx_command`: an empty tag opens the socket on
    `route.final`, no lx field is set.
17. Network quality test through the router (§3.6), loopback stand:
    `route.final` leads to an outbound that cannot reach the test server,
    a domain rule sends the description host and the load host to
    `direct`. With an empty tag the test returns a result, and its
    connections in the list go through `direct` under the inbound type
    `lx-nq-test`; with the tag of `route.final` the test fails as before.
18. Network quality test, a `reject` rule for the description host: the
    final message carries the rule refusal in `error`.
19. Network quality test: the rule counters of [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.md) do not change
    from the test; a second simultaneous quality test through the router
    gets `busy`, a connection test next to a running quality test starts.
20. Network quality test, `http3` with an empty tag: the final message is
    the error about unsupported HTTP/3 through the router, no connections
    leave; with a tag HTTP/3 works as upstream. Without `with_lx_command`
    an empty tag goes to `route.final`.
21. Accuracy: on the NanoPi, one node, a test with the tag and a test
    through the router by a rule that leads to this node. The difference
    in download and upload speed and in RPM is recorded in the report and in the
    release notes.
22. Connection test with the `outboundTag` of a manual group (selector),
    including one nested in another manual group: a `group` stage for
    each group with the selected node, `dial` names the final node, its
    type and `via_group`; the connection is opened through the group
    itself.
23. MatchRoute (§3.7), a real box: a rule with two sets names the second
    one when it matched, `ruleSets` also lists the set of the next rule;
    `final`, `reject`, `hijack-dns`, `and` / `or`, an inverted branch, a
    set for the source, a national domain; a selector is unfolded to the
    node of its current choice; the rule counters do not grow.
24. MatchRoute: a domain whose address lies in a set of addresses matches
    different rules with and without `appDNS`; without it the rule of the set
    is in `notEvaluated`. A DNS failure is in `dnsError`.
25. MatchRoute: every field of the request changes the rule that matches; a
    UDP request does not wait for the timeout of a `sniff` rule.
26. Root cause with `appDNS`: A gave an address, HTTPS got NXDOMAIN or a
    reject, the server refused the connection — the root is in `dial`; at
    `DEPTH_DNS` and `DEPTH_ROUTE` there is no root. No query gave an address —
    the root is in `app_dns`. The timeout expired in AAAA — the root is there.

## 9. Delivery in two releases

The task ships in two releases, so that the first result reaches
the user without waiting for the whole stage vocabulary.

| Release | Content | Acceptance criteria |
|-------|---------|---------------------|
| 1 | Protocol, trace holder, both paths (router and node), all depths, `appDNS`, `connectIP` without fakeip findings; stages `app_dns`, `route`, `group`, `chain`, `dial`, `detour`, `lookup`, `dns`, `tcp_connect`, `udp`, `tls`, `transport` (XHTTP), `proxy_header`, `target_tls`, `first_byte`, `http`; root cause, resolve-cycle detection, libbox, CLI. No findings | 1, 3, 8, 9, 10, 11; criterion 2 without the finding |
| 2 | `fresh` at nested levels with `REUSED` ages, `reality` verdict, `wake`, `wg_handshake`, `auth` and `quic` stages, fakeip state, all findings of §6 | 2 (the finding), 4, 5, 6, 7 |

Release 1 closes #59 and gives the LxBox screen its data. Release 2 is scoped
from the field experience of release 1 and may be re-scoped. The protocol
of §3.1 is complete in release 1, including the stage kinds and finding
codes that only release 2 produces: release 2 changes no `.proto`, so
LxBox can build against the release 1 protocol.

## 10. Merge cost (CONSTITUTION §3.1 a3)

The RPC itself is a §3.6 bridge: a seam in `daemon/started_service.proto`,
regeneration, handler and stub in `daemon/*_lx.go`, client in
`experimental/libbox/*_lx.go`. The trace is lx logic in the new package
`common/lxtrace` plus one-line `// lx:` insertions in upstream files, each
a nil-safe call that costs one `ctx.Value` check without a trace:

| File | Release | Insertions |
|------|-------|------------|
| `route/route.go` | 1 | 2 blocks of 4 lines (`lxtrace.Routed` before the trackers in the TCP and UDP paths: the `route` stage and the `DEPTH_ROUTE` stop) + import |
| `route/conn.go` | 1 | 5 lines (`dial` of the first hop around `DialContext` / `DialSerialNetwork`: begin + end in TCP, begin + 2 ends in UDP) |
| `common/dialer/default.go`, `detour.go`, `resolve.go` | 1 | 8 / 4 / 4 lines (`tcp_connect`/`udp` incl. interface-strategy paths; `detour` in `DialContext` and `ListenPacket`; `lookup` in four resolve paths) |
| `common/tls/client.go` | 1 | 2 lines (`tls` begin/end in `ClientHandshake`) |
| `dns/router.go` | 1 | 3 lines (matched DNS rule: rule walk, legacy loop, `final`) |
| `protocol/wireguard/endpoint.go` | 1, 2 | 6 lines (`lookup` by rules in `DialContext` and `ListenPacketWithDestination`; `tcp_connect`/`udp` inside the tunnel via `netstackLx` on four dial calls); the `wake` line of `resumeOnDial` is in our `endpoint_idle_lx.go` |
| `protocol/group/urltest.go` | 1 | 6 changed lines on already lx-marked calls (probe-aware pick, history and penalty reset; `group` stage) |
| `dns/client.go` | 5 | 1 line (`dns` stage begin in `beginExchange`), 2 lines (cache age at the cache hits of `beginExchange` and `questionCache`), 2 lines (`fresh`: `DisableCache` in `beginExchange` and `Lookup`) |
| `common/tls/reality_client.go` | 2 | 1 line after `HandshakeContext` (the file already carries lx edits) |
| `dns/transport/conn_pool.go` | 1, 2 | 1 field + 15 lines: probe-owned connections are not parked on release (§5.14, criterion 10); `fresh` takes a connection of its own (2 blocks of 3 lines in `acquireShared` / `acquireOrdered`); reuse marks at the pooled and joined paths (3 lines) |
| `protocol/group/urltest.go` (hotfix) | 1 | `selectedOutbound*` behind `selectedAccess`: a data race exposed by [SPEC 136](../136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md), registered in [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md); removed by the sync [166](../051-UPSTREAM_MERGES/HISTORY.md#sync-166) — upstream 37fffa325 made both fields atomic |
| `dns/transport/fakeip/store.go` | 2 | 1 line in `Create` (pool-wrap counter; per new address one weak pointer and one map read, no trace needed) |
| `daemon/started_service.go` | §3.5 | 1 block in `StartSTUNTest`: an empty tag hands the call to the lx handler (a stub without the tag returns "not handled") |
| `daemon/started_service.go` | §3.6 | 2 blocks in `StartNetworkQualityTest`: with an empty tag the test runs on a guarded stream (§5.10), and the dialer and the test slot come from the lx file (a stub without the tag returns "not handled"). Proto, libbox, the CLI and `common/networkquality` do not change |
| `dns/transport/https.go`, `dns/transport/quic/http3.go` | 2 | 2 lines each where the exchange takes its client: under `fresh` a one-off DoH / DoH3 client, closed after the exchange (their connections live in the HTTP client, not in the pool); 1 changed line in `https.go`: a fresh query's timeout does not reset the production client |

MatchRoute (§3.7) adds nothing to upstream files besides the proto: the
router method and the recorder are in `route/match_route_lx.go`, called from
the existing match hook in `route/refusal_lx.go`. To check on a merge:
`route/rule/rule_match_route_lx.go` repeats with a third answer how a rule
combines its conditions with a set; `TestUnknownRuleAgreesLx` compares it with
`Match`.

A consumer-side alternative does not exist: the route decision, sniffing,
group selection and nested resolves are visible only inside the core, and
upstream offers neither a connection trace nor a rule-match call (#59).
The most conflict-prone spots are `exchangeWithRules` in `dns/router.go`
and `NewConnection` in `route/conn.go`; their insertions go in a separate
commit, so a merge conflict can drop and restore them without the rest.

## Appendix A. Example trace

Config: `proxy` (selector) → `vless-nl` (VLESS + XHTTP + REALITY,
`nl.example.net`, detour `awg-de`, no `domain_resolver`) → `awg-de`
(AWG, `de.example.net`, detour `hy2-fi`, `domain_resolver: dns-remote`)
→ `hy2-fi` (Hysteria2, salamander, `domain_resolver: dns-boot`).
`dns-remote` is DoH through `ss-pl` (Shadowsocks 2022, not on the route).
DNS rule `dns[2] domain_suffix example.net → dns-remote`.

Request: `https://www.youtube.com/generate_204`, through the router, source
`com.android.chrome` on `tun-in`, `appDNS`, `fresh`. A client could render
the trace like this (left column — `startMs`, right — `durationMs`):

```
   0  ✓ app_dns   A     www.youtube.com → 198.18.0.42      dns[3] → dns-fake
   0  ✗ app_dns   HTTPS www.youtube.com → reject           dns[0]
   1  ✓ route     198.18.0.42:443 tcp · fakeip ↦ www.youtube.com
                  sniff tls www.youtube.com · route[5] domain_suffix=youtube.com → proxy
   1  ✓ group     proxy (selector) → vless-nl
   2  ✓ dial      vless-nl
   2    ✓ detour  awg-de ← nl.example.net:443 (domain)
   2      ✓ lookup  nl.example.net → 198.51.100.20   dns_rules: dns[2] → dns-remote
   2        ✓ dns   dns-remote (DoH), new connection
   2          ✓ lookup       dns.example.org → 198.51.100.9   domain_resolver dns-boot     22
  24          ✓ dial         ss-pl
  24            ✓ tcp_connect  203.0.113.50:8388                                         37
  61            · proxy_header (NO_ACK)
  61          ✓ tls          dns.example.org · h2                                        79
 140          ✓ transport    POST /dns-query → 200                                       38
 178      ✓ wake          awg-de · slept 720 s · resume                                2
 180      ✓ wg_handshake  awg-de · new                                                81
 261      ✓ tcp_connect  198.51.100.20:443 inside awg-de                                66
 327    ✓ tls          uTLS chrome · SNI www.microsoft.com · X25519MLKEM768             74
 401      ✓ reality    accepted
 401    ✓ transport    XHTTP stream-one · POST /xh/ → 200                               67
 468    · proxy_header VLESS → www.youtube.com:443 (NO_ACK)
 468  ✓ target_tls    www.youtube.com                                                  147
 615  ✓ first_byte                                                                      67
 682  ✓ http          204

findings: resolve_via_rules_in_source_context (stage lookup nl.example.net),
          https_query_rejected, dependency_outside_route (ss-pl → address of vless-nl)
```

The detour `hy2-fi` of `awg-de` and the lookup of `de.example.net` are not
in the trace: the endpoint dials and resolves its peer on its own context
(§7).
