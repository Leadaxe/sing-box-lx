# FEATURES — features of sing-box-lx

> 🌐 Русская версия: **[README.ru.md](README.ru.md)**.

The fork's large blocks of work. A feature describes the current state of a whole area,
on top of all the tasks that built it; the tasks live in [../TASKS/](../TASKS/).

The fork extends a SagerNet product, so the features here come in two kinds: product
features (what the user sees in the config) and process features (permanent work the fork
cannot live without: fixing upstream bugs, syncing with upstream, building, checking itself,
researching, keeping root safe).

Under each feature: what it is, its build tag, and every task that built it, one line each.
A task links to its `SPEC.md`. A task merged into a consolidated task links to its record in
that task's `HISTORY.md` and sits under it. A task with two roles is listed under both features.

## Contents

- [Product features](#product-features)
  - [002 XHTTP](#002-xhttp)
  - [003 AWG](#003-awg)
  - [006 OBSERVABILITY](#006-observability)
  - [007 URLTEST_BALANCE](#007-urltest_balance)
  - [008 ENERGY](#008-energy)
  - [009 MASQUE_WARP](#009-masque_warp)
  - [012 VLESS_ENCRYPTION](#012-vless_encryption)
  - [013 DNS_GROUP](#013-dns_group)
  - [014 LXD_DAEMON](#014-lxd_daemon)
  - [015 CHAIN](#015-chain)
  - [016 SNIFF](#016-sniff)
  - [017 REALITY](#017-reality)
  - [018 TRUSTTUNNEL](#018-trusttunnel)
  - [019 SNIFF_GUARD](#019-sniff_guard)
  - [020 IMPAIR](#020-impair)
  - [021 PLUGINS](#021-plugins)
  - [023 FAST_FAIL](#023-fast_fail)
- [Process features](#process-features)
  - [001 BUILD_CI_CD](#001-build_ci_cd)
  - [004 HOTFIXES](#004-hotfixes)
  - [005 UPSTREAM_SYNC](#005-upstream_sync)
  - [010 AUDITS](#010-audits)
  - [011 RESEARCH](#011-research)
  - [022 SECURITY](#022-security)
- [Template of a product feature](#template-of-a-product-feature)
- [Conventions](#conventions)

## Product features

### [002 XHTTP](002-XHTTP/FEATURE.md)

The XHTTP transport of Xray for VLESS and VMess: the tunnel travels inside ordinary HTTP
requests, in the `packet-up`, `stream-one` and `auto` modes, with obfuscation and connection
reuse through `xmux`. Build tag: `with_xhttp`.

- [002 XHTTP client transport](../TASKS/002-XHTTP_CLIENT_TRANSPORT/SPEC.md) — the client half of XHTTP against Xray with uplink data placement, checked on live 3x-ui nodes and on real subscription nodes.
- [011 stream-one downlink](../TASKS/011-XHTTP_STREAM_ONE_DOWNLINK/SPEC.md) — `vless + reality + xhttp` with `mode: auto` did not work because `stream-one` sent a session ID, and Xray routes `stream-one` only without one.
- [042 gRPC content type on stream requests](../TASKS/042-XHTTP_STREAM_GRPC_CONTENT_TYPE/SPEC.md) — streaming requests carry `Content-Type: application/grpc` as Xray's do, and `no_grpc_header` now takes effect.
- [043 stream-one path prefix](../TASKS/043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md) — the root of "subscription XHTTP nodes are dead": the server answers 404 to any path without the trailing slash, which `stream-one` had stripped.
- [059 XMUX connection reuse](../TASKS/059-XHTTP_XMUX/SPEC.md) — reuse of HTTP connections by the `xmux` section, compatible with Xray: a pool with four eviction criteria and delayed close while streams are alive.
- [061 dial and download deadlock](../TASKS/061-XHTTP_DIAL_DOWNLOAD_DEADLOCK/SPEC.md) — the `packet-up` and `stream-up` dial waited for the download response while the server waited for the first uplink packet; the connection is now handed to the caller at once.
- [076 XMUX circuit breaker](../TASKS/076-XHTTP_XMUX_BREAKER/SPEC.md) — a fuse against reconnect storms in the `xmux` pool: three failures in a row evict a connection, and opening the transport backs off up to 3 s.
- [077 dial context contract](../TASKS/077-XHTTP_DIAL_CTX_CONTRACT/SPEC.md) — DNS servers with a `detour` through XHTTP failed with `context canceled`, because the dial context was still watched after `DialContext` returned.
- [082 `http2.StreamError` type leak](../TASKS/082-H2_STREAM_ERROR_TYPE_LEAK/SPEC.md) — transport connections passed `http2.StreamError` upward, and the HTTP/2 client took it for its own stream error and spun its read loop at 100 % CPU until restart.
- [094 local close is not a failure](../TASKS/094-XHTTP_LOCAL_CLOSE_NOT_FAILURE/SPEC.md) — the `xmux` breaker counted our own `Close()` as a failure and evicted healthy connections, and the log filled with errors.
- [104 HTTP version parity](../TASKS/104-XHTTP_HTTP_VERSION_PARITY/SPEC.md) — the HTTP version follows Xray's rule by `tls.alpn`: HTTP/3 over QUIC for `["h3"]`, HTTP/1.1 for `["http/1.1"]` and without TLS, HTTP/2 under REALITY.
- [119 query string in `path`](../TASKS/119-XHTTP_PATH_QUERY/SPEC.md) — a `?query` in `path` is split off as Xray does, so Cloudflare Worker relays receive their parameters instead of a 502.
- [141 packet-up pipeline](../TASKS/141-XHTTP_PACKET_UP_PIPELINE/SPEC.md) — `packet-up` no longer waits for the answer to each upload POST before the next write and batches small writes, as Xray does.
- [142 client audit](../TASKS/142-XHTTP_CLIENT_AUDIT/SPEC.md) — an inspection of the client against Xray that found and fixed six discrepancies.
- [213 XHTTP padding of X](../TASKS/213-XHTTP_PADDING_X/SPEC.md) — servers that check the character of the padding answered `400` to our zeros; the padding and the `Referer` that carries it are now as in Xray. Checked by tests; not on the live server.
- [216 an answer in the middle of an upload](../TASKS/216-XHTTP_UPLOAD_409/SPEC.md) — a site that refused a large upload and closed lost its answer; now it comes whole. Checked on a stand with an Xray server and a server that answers `409`.
- [220 limits of the fields](../TASKS/220-OPTION_LIMITS/SPEC.md) — a numeric field with a value that is too large takes the limit, and the config loads; `rewrite` of a chain does not change the address, the credentials and the check of the server.

### [003 AWG](003-AWG/FEATURE.md)

AmneziaWG 2.0 and 3.x: a WireGuard endpoint whose packets do not look like WireGuard, with full
client parity with amneziawg-go v3.1 (16 of 16 AWG2 parameters and 9 AWG3 keys) and the `id`,
`ip` and `ib` masquerade profiles. Build tag: `with_awg`.

- [003 AmneziaWG 2.0 client endpoint](../TASKS/003-AWG2_CLIENT_ENDPOINT/SPEC.md) — the AWG 2.0 endpoint (`Jc`/`Jmin`/`Jmax`, `S1`–`S4`, `H1`–`H4`, `I1`–`I5`) as a layer around the WireGuard module, checked against a live AWG2 server.
- [005 ranged magic headers](../TASKS/005-AWG2_RANGED_MAGIC_HEADERS/SPEC.md) — `H1`–`H4` accept the `"N-M"` ranges found in awg2 exports.
- [007 AWG over WireGuard detour guard](../TASKS/007-AWG_OVER_WIREGUARD_DETOUR_GUARD/SPEC.md) — the guard against AWG-over-WireGuard hangs, removed in lx.11 once the re-graft with the fixes of [025](../TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) and [026](../TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) made the pair carry traffic.
- [008 junk parameter validation](../TASKS/008-AWG_JUNK_PARAM_VALIDATION/SPEC.md) — `jmin > jmax` panicked in a timer goroutine; such values are now rejected by `check` and at start.
- [009 WireSock-style masquerade profiles](../TASKS/009-WIRESOCK_MASQUERADE_PROFILES/SPEC.md) — the `id`, `ip` and `ib` profiles on top of `I1`, including a fresh QUIC Initial decoy before every handshake and Chrome and Firefox presets.
- [025 transport padding overrun](../TASKS/025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.md) — `s4 > 0` wrote past the outgoing buffer and crashed on the first data packet; four defects of the same kind were fixed next to it.
- [026 magic header vs reserved bytes](../TASKS/026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.md) — clearing the WARP reserved bytes on every received packet wiped the AWG magic when `s1`, `s2` or `s4` was below 4, and the node did not come up.
- [031 parity audit and AdvancedSecurity](../TASKS/031-AWG_PARITY_AUDIT_ADVANCED_SECURITY/SPEC.md) — a check against `amneziawg-tools` that confirmed full parity; `AdvancedSecurity` turned out to be a server-only field.
- [080 AWG 3 header protection and timings](../TASKS/080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.md) — AmneziaWG 3.0 and 3.1: header encryption, content padding, random trailers, disabled cookies, ranged timings and keepalive.
- [081 receive index first](../TASKS/081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.md) — a data packet with our live receiver index is classified as transport before the handshake candidates, so packets of colliding sizes are no longer lost.
- [101 GSO retry log noise](../TASKS/101-WG_HANDSHAKE_GSO_RETRY_LOG_NOISE/SPEC.md) — the handshake paths no longer log a frightening ERROR when the bind has already resent the packet without GSO.
- [112 Tailscale direct-path send headroom](../TASKS/112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.md) — the AWG graft removed the 8-byte headroom that Tailscale needs on the direct UDP path, so peers were visible but unreachable; the headroom is back.
- [153 AWG masquerade over detour](../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md) — an AWG endpoint with `ip=quic` through a `detour` to VLESS on Xray did not come up, because Xray's QUIC sniffer sent the whole association to the decoy's SNI.
- [209 the counter `<c>`](../TASKS/209-AWG_COUNTER_TAG/SPEC.md) — the tag of AmneziaWG 1.5 that amneziawg-go dropped and live subscriptions still have; a node with it loads now.

### [006 OBSERVABILITY](006-OBSERVABILITY/FEATURE.md)

A control and observation channel for the UI over the native libbox gRPC instead of the Clash
REST API: extra RPCs, the `detourList` of a connection, a DNS query stream, an HTTP probe of a
node, endpoint status and rule match counters. Build tag: `with_lx_command`.

- [014 Clash API to CommandClient migration](../TASKS/014-CLASH_API_TO_COMMANDCLIENT_MIGRATION/SPEC.md) — LxBox on Android moved from the Clash REST API to the native libbox gRPC channel, and the AAR build dropped `with_clash_api`.
- [015 command protocol RPC extensions](../TASKS/015-COMMAND_PROTOCOL_RPC_EXTENSIONS/SPEC.md) — the single home of the additions that brought the native CommandClient up to what the LxBox UI needs.
- [016 connections map mutex](../TASKS/016-CONNECTIONS_MAP_MUTEX/SPEC.md) — a mutex for the connections map, which raced in `ApplyEvents`, `Filter` and `Iterator`.
- [017 `detourList` of a connection](../TASKS/017-CONNECTION_DETOUR_CHAIN/SPEC.md) — a connection reports the `detour` tail of its outbound in a separate `detourList` field, because `chain` shows only the routing path.
- [018 DNS query stream](../TASKS/018-DNS_QUERY_STREAM/SPEC.md) — a structured live stream of DNS queries over the command multiplex.
- [035 DNS group observability](../TASKS/035-DNS_GROUP_OBSERVABILITY/SPEC.md) — the trace and state of a DNS group in observability: `fanned`, `survival` and a state RPC.
- [037 GetRunningConfig](../TASKS/037-RUNNING_CONFIG_RPC/SPEC.md) — the canonical JSON the box was actually built from, after overrides, so the app can see whether its profile matches the core.
- [038 gomobile string return kills the core](../TASKS/038-GOMOBILE_STRING_RETURN_FRAME_KILL/SPEC.md) — a libbox method returning a bare `string` crashed the core on android/arm64; such returns are now objects, and a reflection test guards the whole `CommandClient`.
- [058 GetURLViaOutbound](../TASKS/058-GET_URL_VIA_OUTBOUND/SPEC.md) — an HTTP GET through an outbound or endpoint chosen by tag that returns the response body, for exit IP, geo and WARP checks.
- [099 GetURL nil remote address panic on naive](../TASKS/099-GETURL_NAIVE_NIL_REMOTEADDR_PANIC/SPEC.md) — the probe crashed the app on a naive node, whose connection returns a nil remote address; the field is now left empty.
- [114 WireGuard peer status](../TASKS/114-WG_PEER_STATUS/SPEC.md) — consolidated task: `GetWireGuardStatus(tag)` with the state of WG and AWG peers and their sessions.
  - [145 peer session status](../TASKS/114-WG_PEER_STATUS/HISTORY.md#task-145) — after a toggle, a wake-up or a network pause the peer card showed the handshake of a destroyed session.
- [115 Tailscale peer path status](../TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.md) — `GetTailscaleStatus(tag)` shows the path Tailscale chose for each peer: direct, peer relay, DERP or none.
- [139 StartConnectionTest](../TASKS/139-CONNECTION_TEST/SPEC.md) — an active connection test: a real request through the whole core pipeline on behalf of a source, with a trace of stages and the root cause of a failure.
- [148 OOM killer on runtime memory](../TASKS/148-OOM_KILLER_RUNTIME_MEMORY/SPEC.md) — in LxBox the core shares one process with the app, and the memory limit compared against the RSS of the whole process; a flag now makes it measure the core's own memory.
- [149 Tailscale login](../TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.md) — `TailscaleLogin(tag, authKey)` repeats the login on the live node, so a dropped node gets a new key without restarting the service.
- [167 rule match counters](../TASKS/167-RULE_MATCH_COUNTERS/SPEC.md) — the core counts matches of every `route.rules` and `dns.rules` entry, and the traffic of routing rules, for the Rules tab of LxBox.
- [172 ClearDNSCache RPC](../TASKS/172-CLEAR_DNS_CACHE_RPC/SPEC.md) — an RPC that clears the DNS cache in daemon mode, where the launcher has no `clash_api` to do it.
- [174 rule set inspection](../TASKS/174-RULE_SET_INSPECT/SPEC.md) — libbox `InspectRuleSet` returns counters by condition kind and a trimmed tree of a rule set for a viewer window, without loading it into memory twice.
- [189 refused connections](../TASKS/189-REFUSED_CONNECTIONS/SPEC.md) — the core remembers what a `reject` rule refused and hands it to clients in the connection stream.
- [192 log line as an object](../TASKS/192-PLATFORM_LOG_ENTRY/SPEC.md) — a program that embeds the core and every `SubscribeLog` client get a log line as separate values: time, level, tag, connection number and text.
- [203 MASQUE tunnel status](../TASKS/203-MASQUE_STATUS/SPEC.md) — `GetMasqueStatus(tag)` says whether the tunnel of a WARP node is up, over which HTTP version, and why the last attempt failed.

### [007 URLTEST_BALANCE](007-URLTEST_BALANCE/FEATURE.md)

Three modes of the `urltest` group instead of "everything to the fastest node": `fastest` with a
reaction to failures of real connections, `balancer` spreading load over a pool of nodes with
sticky slots, and `failover` by list order. No build tag; the pool state for the UI needs
`with_lx_command`.

- [019 URLTEST](../TASKS/019-URLTEST/SPEC.md) — consolidated task of the area: the `urltest` modes, the shared probe layer, and the formal [ALGORITHM.md](../TASKS/019-URLTEST/ALGORITHM.md) and [ALGORITHM_BALANCER.md](../TASKS/019-URLTEST/ALGORITHM_BALANCER.md).
  - [054 penalty and second attempt in `fastest`](../TASKS/019-URLTEST/HISTORY.md#task-054) — `fastest` reacts to failures to open real connections: one more attempt through another node and a penalty for the first one.
  - [116 failover mode](../TASKS/019-URLTEST/HISTORY.md#task-116) — `passive_check` mixed a power knob with a selection policy; it was removed, and holding a working node became an explicit mode.
  - [125 skipped probe tick](../TASKS/019-URLTEST/HISTORY.md#task-125) — `urltest` probed nodes every two intervals instead of every one; fixed in all modes.
  - [126 failover degradation](../TASKS/019-URLTEST/HISTORY.md#task-126) — `failover` left a held node that was more than twice as slow as its best neighbour; [168](../TASKS/019-URLTEST/HISTORY.md#task-168) removed the rule: a node that answers is considered alive.
  - [138 balancer skips a dead slot](../TASKS/019-URLTEST/HISTORY.md#task-138) — `round_robin` (now `balancer`) no longer sends new connections to a slot whose node failed its last probe.
  - [168 mode policies](../TASKS/019-URLTEST/HISTORY.md#task-168) — the modes became `fastest`, `balancer` and `failover` by list order: main servers in order, the backup only when all of them are down.

### [008 ENERGY](008-ENERGY/FEATURE.md)

Idle WireGuard and AmneziaWG endpoints go to sleep: their sockets close and their timers
stop, so the battery drains less and the phone stays cooler. Build tag: `with_lx_idle_suspend` (mobile builds only).

- [020 idle suspend](../TASKS/020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) — a WG or AWG endpoint that is unreachable from the active routing tree and idle beyond a threshold is brought down, and it wakes on the next dial through it.
- [041 rebind after a WG handshake give-up](../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) — a WG or AWG node that lost its path during sleep reopens the socket and restarts the handshake.
- [096 naive engine pool](../TASKS/096-NAIVE_ENGINE_POOL/SPEC.md) — a draft on hold: every naive outbound starts its own Cronet engine, and the task weighs sharing, lazy start and sleeping.
- [097 lazy WG device build](../TASKS/097-LAZY_WG_DEVICE_BUILD/SPEC.md) — WG and AWG endpoints start torn down and build the device on the first dial, with a cap on devices built at once.
- [098 `lx` root config block](../TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md) — a root `lx` block holds all global fork knobs by subsystem: `lx.wg`, `lx.masque`, `lx.trusttunnel`, `lx.detour`, `lx.sniff_guard`, `lx.fast_fail`, `lx.impair_profiles`.
- [106 WG endpoint toggle](../TASKS/106-WG_ENDPOINT_TOGGLE/SPEC.md) — turning a WG or AWG endpoint off and on by hand over gRPC `SetEndpointEnabled`; off puts it to sleep and rejects dials.
- [158 WG queued packet buffers](../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) — on the 1.14 line `lx.wg.buffers` sets how many 64 KB receive buffers a tunnel holds; on 1.15 packets take buffers of their own size, and the block does nothing.
- [210 the lower node of a WG chain](../TASKS/210-WG_CHAIN_LOWER_NODE_SLEEP/SPEC.md) — a WG or AWG node does not fall asleep while another WG or AWG node is awake over it: the first site after a silence hung for about 15 s.

### [009 MASQUE_WARP](009-MASQUE_WARP/FEATURE.md)

A CONNECT-IP tunnel ([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)) carrying IP packets
inside HTTP/3 or HTTP/2, mainly for Cloudflare WARP. The tunnel is upstream's `masque-client`
endpoint; the feature adds a short config form for WARP and sleep on idle. The fork's own
`masque` outbound is removed, and the tasks about it below stay as history. No build tag of its
own; HTTP/3 needs `with_quic`.

- [021 MASQUE CONNECT-IP outbound](../TASKS/021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) — the outbound itself over HTTP/3 and HTTP/2 with a Cloudflare WARP profile.
- [062 MASQUE config schema](../TASKS/062-MASQUE_CONFIG_SCHEMA/SPEC.md) — consolidated task: the config schema of `masque` (`vhttp`, the `tls` block, aliases).
  - [131 drop the legacy `network`](../TASKS/062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-131) — `network` is no longer read as the HTTP version, and a config with it is rejected.
- [074 `vhttp: auto`](../TASKS/074-MASQUE_VHTTP_AUTO/SPEC.md) — HTTP/3 with a fallback to HTTP/2 after 3 s without an answer, because QUIC to WARP died behind some intermediate nodes; the winning mode is remembered.
- [091 config validation for tuic and masque](../TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md) — a typo in `tuic.udp_relay_mode` is now an error, and `masque` reports a missing `uri` first.
- [098 `lx` root config block](../TASKS/098-LX_ROOT_CONFIG_BLOCK/SPEC.md) — `lx.masque.idle_timeout`, one idle window for all `masque-client` endpoints, and `lx.masque.receive_queue`, the size of their HTTP/3 receive queue.
- [107 comparison with upstream 1.15](../TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) — research: upstream 1.15 added `masque-client` and `masque-server` on the same paths; its client does not work with WARP without three seams.
- [108 unbounded waits](../TASKS/108-MASQUE_UNBOUNDED_WAITS/SPEC.md) — three silent hangs fixed: a remembered h2 never returned to h3, closing a stuck h2 tunnel waited for a TCP timeout, and the h3 CONNECT-IP answer was awaited without the dial context.
- [110 MASQUE on the upstream transport](../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) — on the 1.15 line MASQUE runs on the upstream `masque-client` endpoint with the fork keys `profile`, `private_key` and `public_key`.
- [120 MTU alignment](../TASKS/120-MTU_ALIGN/SPEC.md) — a QUIC proxy over `masque-client` gets a packet size fitted to the tunnel MTU, so WARP does not lose inner IPv6 fragments; see CHAIN.
- [121 h2 memory window in `auto`](../TASKS/121-MASQUE_AUTO_MEMORY_TTL/SPEC.md) — one random h3 failure no longer pins a node to h2 until restart; the memory of h2 is a time window that grows step by step.
- [137 drainH3 leak](../TASKS/137-MASQUE_DRAINH3_LEAK/SPEC.md) — every apply in `lxd` left the old box alive, so after days the daemon on a router ate both CPU cores with no traffic.
- [146 close wedge on a detour deadline](../TASKS/146-MASQUE_CLOSE_WEDGE_DETOUR_DEADLINE/SPEC.md) — `Box.Close` hung behind an h3 dial through a `detour` whose connection rejected read deadlines.
- [150 oversize QUIC datagram through a detour](../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) — WARP's path MTU probes bigger than a relay path killed h3 through `[BL]` relays within seconds; oversize datagrams are now cut as the kernel does.
- [152 internal underlay for tunnel sessions](../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md) — `masque`, `trusttunnel`, `hysteria2` and `tuic` sessions no longer belong to the first user connection, so changing the node in their `detour` no longer needs a manual restart.
- [153 AWG masquerade over detour](../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md) — the same Xray QUIC sniffing that broke AWG `ip=quic` through a VLESS `detour`; see AWG.
- [196 MTU limit over HTTP/3](../TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.md) — the 1.15 line only: a `masque-client` over HTTP/3 with a large `mtu` silently lost bigger packets; over HTTP/3 its MTU is now at most 1408.
- [197 IPv6 downloads through WARP on a narrow path](../TASKS/197-MASQUE_PATH_PROBE/SPEC.md) — over HTTP/3 the node asks the servers for smaller TCP segments until the path is known to be wide.
- [199 HTTP/3 after a network change](../TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.md) — a network change clears the remembered HTTP/3 failure before the reconnect; see HOTFIXES.
- [204 opening a WARP tunnel through another node](../TASKS/204-MASQUE_HANDSHAKE_DETOUR/SPEC.md) — with `handshake.detour` the exit country is the one of the other node, while the traffic goes directly; the 1.15 line only, released since `v1.15.0-lx.1-rc.10`.
- [221 a MASQUE node after the sleep of a phone](../TASKS/221-MASQUE_PAUSE_CUT/SPEC.md) — after failed attempts the node refused connections for up to a minute; now a connection begins the next attempt at once. A tunnel that died in the sleep is reopened after 3 s without an answer. In releases since `v1.15.0-lx.1-rc.18`, the check after a sleep since `v1.15.0-lx.1-rc.19`. Checked by tests; the 1.15 line only.
- [211 the format of the official WARP client](../TASKS/211-WARP_PROFILE/SPEC.md) — `profile: cloudflare` of the endpoint `wireguard`: open connections through WARP survive a change of the network inside one data centre; the 1.15 line only, in releases since `v1.15.0-lx.1-rc.15`.

### [012 VLESS_ENCRYPTION](012-VLESS_ENCRYPTION/FEATURE.md)

A post-quantum encryption layer `mlkem768x25519plus` inside VLESS, so traffic recorded today
cannot be decrypted by a quantum computer later. Shipped in `v1.14.0-lx.18`, verified on
devices. No build tag.

- [032 VLESS Encryption client](../TASKS/032-VLESS_ENCRYPTION_MLKEM768/SPEC.md) — the client side of `encryption: mlkem768x25519plus…`, ported from `starifly/sing-box`; the server side was not taken.
- [105 Vision over VLESS encryption](../TASKS/105-VISION_OVER_VLESS_ENCRYPTION/SPEC.md) — `flow: xtls-rprx-vision` together with VLESS encryption failed; the encryption connection is now known to Vision, as in Xray.

### [013 DNS_GROUP](013-DNS_GROUP/FEATURE.md)

A group of DNS servers in `stable`, `fastest` or `parallel` mode on a TTL model, so one failed
server no longer breaks resolution; trace and state in observability, and the `hosts` key
answers local names before the network servers. No build tag; the group state for the UI needs
`with_lx_command`.

- [033 DNS group server](../TASKS/033-DNS_GROUP_SERVER/SPEC.md) — the `group` DNS server type: TTL records of errors and wins, a fan-out over clean servers, storm protection and single-flight selection.
- [035 DNS group observability](../TASKS/035-DNS_GROUP_OBSERVABILITY/SPEC.md) — the trace and state of the group: `fanned`, `survival` and a state RPC.
- [143 hosts overlay](../TASKS/143-DNS_GROUP_HOSTS_OVERLAY/SPEC.md) — local names from `hosts` now also reach server addresses of outbounds and endpoints, which resolve through `domain_resolver` past the DNS rules.

### [014 LXD_DAEMON](014-LXD_DAEMON/FEATURE.md)

The headless daemon `sing-box lxd`: the core runs in-process behind a channel that survives
reloads (gRPC and an admin REST API on one port), with apply and automatic rollback to the last
good config, mTLS with client enrollment, a system service, a file resource store, diagnostics
and host telemetry. Build tag: `with_lxd`.

- [055 daemon skeleton](../TASKS/055-LXD_DAEMON_SKELETON/SPEC.md) — the core in-process behind the `StartedService` gRPC channel; SIGHUP swaps the box, and a broken config leaves the daemon in FATAL with the channel alive.
- [056 apply and rollback](../TASKS/056-LXD_APPLY_ROLLBACK/SPEC.md) — an admin plane on the same port: `POST /admin/apply` validates the config, swaps the instance and rolls back to the last good one if Start fails.
- [057 mTLS and system service](../TASKS/057-LXD_MTLS_SERVICE/SPEC.md) — the daemon is its own CA, a client enrolls with a one-time code from an invitation, and the daemon installs as a system service.
- [063 resource store](../TASKS/063-LXD_RESOURCE_STORE/SPEC.md) — REST create, read, update and delete over the config's file resources (`.srs`, geo databases) by name, with sha256.
- [065 daemon observability](../TASKS/065-LXD_OBSERVABILITY_PLANE/SPEC.md) — diagnostics of the daemon itself behind the same mTLS: memory, stats, logs and pprof.
- [066 client identity](../TASKS/066-LXD_CLIENT_IDENTITY/SPEC.md) — an "IP → device" directory for the inspector (name, MAC, SSID, interface) with operator labels.
- [067 build tag split](../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.md) — `with_lx_command` now gates only the RPCs and `with_lxd` the daemon, so the Windows 7 build ships the RPCs without the daemon.
- [068 host telemetry](../TASKS/068-LXD_HOST_TELEMETRY/SPEC.md) — `GET /admin/host` with CPU, memory, thermal zones, disks, descriptors and interface counters.
- [100 root-owned binary](../TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md) — the macOS service ran the binary from a user-writable path as root; it now runs a root-owned copy.
- [103 Windows service](../TASKS/103-LXD_WINDOWS_SERVICE/SPEC.md) — `lxd` as a Windows service that runs a protected copy under Program Files.
- [124 create the default exec directory](../TASKS/124-LXD_DEFAULT_EXEC_DIR_CREATE/SPEC.md) — a clean macOS has no `/Library/PrivilegedHelperTools`, so installing the service failed; install and copy now create it.
- [127 platform in `/admin/info`](../TASKS/127-LXD_INFO_PLATFORM/SPEC.md) — the daemon reports its OS, architecture, release asset and init system, so the launcher no longer asks the user.
- [128 named commands](../TASKS/128-LXD_COMMANDS/SPEC.md) — the admin lists named commands in `daemon.json`, and the client runs them by name without arguments, so the machine can be serviced without SSH.
- [129 `lxd update`](../TASKS/129-LXD_UPDATE/SPEC.md) — `sing-box lxd update` updates the core on Linux from the latest release, with checksum, a check of the new binary and rollback.
- [132 self-check only where the core installs the service](../TASKS/132-LXD_SELFCHECK_SERVICE_PLATFORMS_ONLY/SPEC.md) — the start-up self-check runs only on macOS and Windows; on Linux it gave a false warning.
- [135 hooks](../TASKS/135-LXD_HOOKS/SPEC.md) — admin scripts at the points of the core's life (`pre_start`, `post_start`, `post_reload`, `post_stop`) with facts about the core in the environment.
- [159 replacing a rule set the config uses](../TASKS/159-LXD_RESOURCE_REPLACE/SPEC.md) — the daemon refused to replace a rule set the running config refers to; `PUT` now replaces it, with a load check and the old copy kept until the core accepts the new one.
- [176 Tailscale state cleanup](../TASKS/176-LXD_TAILSCALE_STATE_GC/SPEC.md) — the daemon owns the Tailscale state directories under `<state_dir>/tailscale` and removes unused ones after 7 days.
- [180 daemon.json sections](../TASKS/180-LXD_DAEMON_JSON_SECTIONS/SPEC.md) — `daemon.json` by sections with automatic conversion, the core's own working directory, configurable resources and Tailscale directories, the core's log file bounded.
- [181 owner of Taildrop files](../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md) — files received over Taildrop belong to `tailscale.taildrop_owner` (`nobody` by default), not to root.
- [182 core close deadline](../TASKS/182-LXD_CORE_CLOSE_DEADLINE/SPEC.md) — a close of the core that does not return ends the daemon after the watchdog's report, at the latest 31 s; the init system restarts it with the last good config.
- [183 foreign folders](../TASKS/183-LXD_FOREIGN_DIRS/SPEC.md) — a function whose folder another user can write is skipped with a `WARN` and an entry in `/admin/info.path_problems`.
- [208 owner of the data on Windows](../TASKS/208-LXD_WINDOWS_DATA_OWNER/SPEC.md) — the first service command started from Git Bash left `logs\` to the account itself, and the launcher did not start the core; the folders belong to Administrators from the first run.
- [218 checks on the host](../TASKS/218-LXD_LOCAL_AUTH/SPEC.md) — the host's own commands recognise the daemon by its certificate, a daemon with mTLS always has an operator secret, and without a secret and mTLS the channel answers programs only.

### [015 CHAIN](015-CHAIN/FEATURE.md)

The `chain` outbound: an ordered list of positions, each a group or a node, through which the
connection goes hop by hop; the chain rewrites the `detour` of the nodes on its positions, so
groups are not copied. The `lx.detour` block adds `strip` filters and MTU alignment for any node
with a `detour`. Build tag: `with_lx_chain`.

- [073 CHAIN](../TASKS/073-CHAIN/SPEC.md) — consolidated task of the area: `chain` as a `detour` rewrite, the `lx.detour` block, turning positions off, knobs for the final config, and the formal [ALGORITHM.md](../TASKS/073-CHAIN/ALGORITHM.md).
  - [075 position toggle](../TASKS/073-CHAIN/HISTORY.md#task-075) — positions of a chain are switched off and on at runtime with `SetChainPositionEnabled`.
  - [165 detour rewrite](../TASKS/073-CHAIN/HISTORY.md#task-165) — a copy of a WireGuard node inside the chain failed the handshake under the same key, so the chain now takes over the `detour` of the original nodes instead of copying them.
- [120 MTU alignment](../TASKS/120-MTU_ALIGN/SPEC.md) — consolidated task: aligning the tunnel MTU along the `detour` path (now `lx.detour.mtu_align`).
  - [144 stream boundary](../TASKS/120-MTU_ALIGN/HISTORY.md#task-144) — alignment clamped a tunnel below 1280 through a limit that is not on the path, and IPv6 vanished inside the tunnel.

### [016 SNIFF](016-SNIFF/FEATURE.md)

Sniffers for other tunnels and for calls (`wireguard`, `openvpn`, `ike`, `tailscale-disco`, `sip`) by
the shape of the first packet, so routing rules can match them; upstream files are not edited.
No build tag.

- [078 WireGuard packet sniffer](../TASKS/078-WIREGUARD_PACKET_SNIFFER/SPEC.md) — the `wireguard` packets that the upstream sniffer leaves (Cloudflare WARP with non-zero reserved bytes, transport data), named before the upstream uTP sniffer takes them for `bittorrent`.
- [079 VPN and VoIP sniffers](../TASKS/079-VPN_VOIP_PACKET_SNIFFERS/SPEC.md) — the `openvpn`, `ike` and `sip` sniffers; `tailscale-disco` is upstream's; RTP, L2TP, PPTP, KCP and VNC were rejected.
- [222 DHT sniffer](../TASKS/222-DHT_SNIFFER/SPEC.md) — Mainline DHT (KRPC, BEP 5), the peer search of torrent clients, gets the upstream name `bittorrent`; there is no separate name `dht`.

### [017 REALITY](017-REALITY/FEATURE.md)

The REALITY client kept compatible with current Xray: the client version, the hybrid
`X25519MLKEM768` key share on `chrome`, `firefox` and `safari` (our uTLS fork submodule), the
per-node `tls.reality.key_share` knob and ClientHello fragmentation. Checked on
stands against a live Xray. No build tag of its own (inside `with_utls`).

- [053 REALITY minimum client version](../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md) — REALITY on Xray v26.7.11 and newer fell back to the decoy site, because the server requires a client of at least 26.3.27; we now announce that version.
- [083 REALITY key share](../TASKS/083-REALITY_KEY_SHARE/SPEC.md) — consolidated task: the hybrid REALITY key share and the `tls.reality.key_share` knob.
  - [089 key share option](../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) — `tls.reality.key_share` chooses `hybrid` or `classical` per node, for networks that lose the two-segment hybrid ClientHello; there is no automatic fallback.
- [086 uTLS fork](../TASKS/086-UTLS_FORK/SPEC.md) — consolidated task: the uTLS fork `submodules/utls` and the fingerprint presets; every bump of the fork goes here.
  - [087 Safari 26.3](../TASKS/086-UTLS_FORK/HISTORY.md#task-087) — `fp=safari` gets the hybrid key share from a Safari 26.3 preset taken into the fork.
  - [118 Chrome 155](../TASKS/086-UTLS_FORK/HISTORY.md#task-118) — the Chrome 155 fingerprint by the explicit name `fp=chrome_155`; plain `chrome` stays Chrome 133.
  - [122 release handshake state](../TASKS/086-UTLS_FORK/HISTORY.md#task-122) — after a TLS 1.3 handshake the connection no longer keeps the ClientHello and the key share keys (7.8 KiB for ML-KEM-768) until it closes.
  - [123 consistent `randomized`](../TASKS/086-UTLS_FORK/HISTORY.md#task-123) — `randomized` and `random` decided the hybrid parts by independent coin flips, which left some processes with a fingerprint new Xray rejects; the choice is now consistent.
- [088 REALITY fragment bypass](../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md) — REALITY ignored `fragment` and `record_fragment`; uTLS and REALITY now share one connection wrapper.
- [090 `short_id` overflow panic](../TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.md) — a `short_id` longer than 16 hex digits crashed the process; the length is checked before decoding.

### [018 TRUSTTUNNEL](018-TRUSTTUNNEL/FEATURE.md)

The TrustTunnel protocol of AdGuard: a `trusttunnel` outbound and inbound, TCP and UDP over
HTTP/2 and HTTP/3, in a standalone package of upstream form. In the release binaries since
`v1.14.3-lx.21`; compatibility with the official endpoint 1.1.0 and client 1.1.11 is checked on a
stand; the discussion is open in [#46](https://github.com/Leadaxe/sing-box-lx/issues/46). Build
tag: `with_trusttunnel`.

- [133 `trusttunnel` outbound](../TASKS/133-TRUSTTUNNEL_OUTBOUND/SPEC.md) — TCP as `CONNECT host:port` and UDP as `CONNECT _udp2`, over HTTP/2 with TLS or HTTP/3 over QUIC.
- [134 `trusttunnel` inbound](../TASKS/134-TRUSTTUNNEL_INBOUND/SPEC.md) — the server half: accepts sessions from the official clients and from our outbound, with Basic auth against `users[]`.
- [152 internal underlay for tunnel sessions](../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md) — a `trusttunnel` session no longer belongs to the first user connection, so changing the node in its `detour` takes effect without a restart.

### [019 SNIFF_GUARD](019-SNIFF_GUARD/FEATURE.md)

Protection of TLS and QUIC from a relay or local network that reads the SNI and sends the
connection by that name instead of its real destination (Xray `sniffing`): a split ClientHello,
a delay, a decoy byte before the QUIC Initial. Enabled explicitly with `lx.sniff_guard`; it
learns which paths need protection from a pair of outcomes on one node. Released in
`v1.14.4-lx.34` and `v1.15.0-lx.1-rc.2`. No build tag.

- [060 `lx.sniff_guard`](../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) — the guard block: off by default, a path mark by relay tag and protocol, transitions by a pair of outcomes; the earlier default ClientHello split under `detour` is in its HISTORY.
- [088 REALITY fragment bypass](../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md) — REALITY took no part in the ClientHello split until uTLS and REALITY shared one connection wrapper.
- [150 oversize QUIC datagram through a detour](../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) — the stand of this task separated Xray QUIC sniffing on relays from our own defect.
- [153 AWG masquerade over detour](../TASKS/153-AWG_MASQUERADE_OVER_DETOUR/SPEC.md) — the QUIC decoy of AWG `ip=quic` sent the whole association to its SNI behind an Xray sniffer.
- [156 explicit `record_fragment: false`](../TASKS/156-RECORD_FRAGMENT_EXPLICIT_FALSE/SPEC.md) — an explicit `"record_fragment": false` could not be told from an absent key, so a node could not refuse the ClientHello split; now `lx.sniff_guard` respects the refusal.

### [020 IMPAIR](020-IMPAIR/FEATURE.md)

A test `impair` outbound that makes the line worse inside the binary, without root or netem: a
bottleneck with a queue, delay and jitter, bursty loss, speed jumps, stalls and scheduled outages.
It is in the release builds and the AAR and does nothing without `type: impair` in the config.
Build tag: `with_lx_impair`.

- [164 `impair` outbound](../TASKS/164-IMPAIR_OUTBOUND/SPEC.md) — connects like `direct` or through a `detour` and degrades its connections both ways, with profiles and a `seed` for repeatable runs.

### [021 PLUGINS](021-PLUGINS/FEATURE.md)

An idea without code: protocols as a separate program next to the core. The
core starts a plugin from the plugin directory by an explicit entry with the file's checksum,
talks to it over a pair of sockets and keeps the network sockets itself; a plugin type in the
config works like a built-in one (groups, `urltest`, chains, status). Build tag:
`with_lx_plugin` (working name).

- No tasks yet.

### [023 FAST_FAIL](023-FAST_FAIL/FEATURE.md)

A refusal instead of "connected, then dropped": a node that cannot carry a connection by its settings
(no address of the IP version, the destination outside `allowed_ips`, no such network) or by a probe
of IPv6 through it refuses it in the early pass, so the application moves to the next address itself.
`lx.fast_fail` and the `tcp_lookahead` key of `sniff`; off by default. No build tag.

- [187 `lx.fast_fail`](../TASKS/187-FAST_FAIL/SPEC.md) — the block, the `tcp_lookahead` key and the formal [ALGORITHM.md](../TASKS/187-FAST_FAIL/ALGORITHM.md), released in `v1.14.10-lx.57` and `v1.15.0-lx.1-rc.6`; on the 1.15 line the block is split into `auto` (by the settings) and `ipv6_probe` (by a probe of the node), this edition is in releases since `v1.15.0-lx.1-rc.9`.

## Process features

### [001 BUILD_CI_CD](001-BUILD_CI_CD/FEATURE.md)

Builds, tags, musl targets, pipelines, releases, the toolchain mirror and the Go pin in
`go.version`.

- [001 fork bootstrap](../TASKS/001-FORK_BOOTSTRAP/SPEC.md) — remotes, the `lx` branch, `Makefile.lx`, the `-lx` version in ldflags, the CI skeleton and `lx-test/config`.
- [004 build, CI and release](../TASKS/004-BUILD_CI_RELEASE/SPEC.md) — libbox tags, CI on push and dispatch, `lx-release.yml` with desktop archives and AARs, and delivery of libcronet.
- [006 static musl builds for routers](../TASKS/006-LINUX_MUSL_STATIC_ROUTER_BUILDS/SPEC.md) — static musl builds for amd64, arm64, armv7 and mipsle-softfloat routers, after `libdl.so.2` was missing on AsusWRT.
- [023 musl toolchain mirror](../TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.md) — a durable mirror of the Chromium musl toolchain in a release asset, because `snapshot.debian.org` answered 503 and blocked releases.
- [044 Android AAR on Go 1.24 kills QUIC](../TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.md) — an AAR built with Go 1.24.x killed every quic-go outbound on vendor Android kernels; the AAR jobs pin the toolchain.
- [049 Go toolchain pin file](../TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.md) — one Go version pin in `go.version`, read by every `setup-go` step of the `lx-*` workflows.
- [067 build tag split](../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.md) — `with_lx_command` for the RPCs and `with_lxd` for the daemon, changed only in build constraints, `LX_TAGS` and CI.

### [004 HOTFIXES](004-HOTFIXES/FEATURE.md)

The register of what we fix in upstream code; every patch carries the condition for removing it.

- [010 WG endpoint GRO split-brain](../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) — a WG endpoint without `detour` cut download on Android to 0.44 Mbit/s; the patch was dropped on 1.14 after upstream fixed it.
- [012 TCP download stalls](../TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.md) — "↑517 ↓0" stalls with WhatsApp and Telegram hanging; the WireGuard part was closed by [010](../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md), the rest as not reproducible.
- [028 UDP fragmentation for nested tunnels](../TASKS/028-NESTED_TUNNEL_UDP_FRAGMENT/SPEC.md) — nested tunnels through `detour` failed because the lower UDP socket set DF; WireGuard and `masque-client` endpoints now allow fragmentation by default.
- [029 endpoint detour start order](../TASKS/029-ENDPOINT_DETOUR_START_ORDER/SPEC.md) — a WG or AWG endpoint with `detour` was dead when its provider was declared later in the config; resolving the detour moved into `Start`.
- [030 fast box shutdown](../TASKS/030-FAST_BOX_SHUTDOWN/SPEC.md) — `box.Close()` took 10 s or more on Android with about 30 WG and AWG nodes; it now takes a fraction of a second.
- [039 report archive rotation](../TASKS/039-REPORT_ARCHIVE_ROTATION/SPEC.md) — `oom_reports` and `crash_reports` grew without limit; they are now capped at 32 folders and 64 MB.
- [040 sing-tun acceptLoop self-heal](../TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.md) — the system TCP stack died after the first `Accept` error until the VPN restarted; our sing-tun fork reopens the listener.
- [041 rebind after a WG handshake give-up](../TASKS/041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.md) — WG and AWG nodes stayed in error after sleep until a reconnect; giving up now reopens the socket and restarts the handshake.
- [045 nil dialer crash with TLS disabled](../TASKS/045-TLS_DISABLED_NIL_DIALER_CRASH/SPEC.md) — Trojan and VLESS with `tls.enabled: false` crashed the process on the first dial; the patch was removed after upstream added the same check.
- [046 DNS hijack stalls the packet loop](../TASKS/046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md) — one DNS server with a `detour` to a dead outbound froze all forwarding of the tunnel; the exchange moved out of the packet loop.
- [047 early RPC nil router crash](../TASKS/047-EARLY_RPC_NIL_ROUTER_CRASH/SPEC.md) — a network change during `Box.Start()` crashed the process in `ResetNetwork`.
- [048 gVisor handshake nil crash](../TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md) — an unreachable node with live SYN retransmits crashed gVisor; fixed in a third fork submodule on the 1.14 line. On 1.15 gVisor is gone, and the submodule with it.
- [050 urltest run survives restart](../TASKS/050-URLTEST_ZOMBIE_RUN_SURVIVES_RESTART/SPEC.md) — a URL test on a half-dead node hung forever and survived Stop and Start; three defects that only together caused it were fixed.
- [052 netstack connect deadline](../TASKS/052-NETSTACK_CONNECT_DEADLINE/SPEC.md) — TCP dials through an endpoint's own userspace stack were the only path without a timeout and waited for the SYN schedule (about 63 s on `tun.Go`, 127 s of gVisor backoff on the 1.14 line); they now time out like the rest.
- [053 REALITY minimum client version](../TASKS/053-REALITY_MIN_CLIENT_VER/SPEC.md) — REALITY nodes on Xray v26.7.11 and newer silently fell back to the decoy site; the client version is set in an upstream file.
- [054 penalty and second attempt in `fastest`](../TASKS/019-URLTEST/HISTORY.md#task-054) — a change of upstream behaviour without an option: `fastest` reacts to failures to open real TCP and UDP connections.
- [060 `lx.sniff_guard`](../TASKS/060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) — TLS outbounds through `detour` silently failed on some relays, which read the SNI and sent the connection by that name; the cause is the relay's setup, the protection is ours.
- [064 selector interrupt dead for inbound traffic](../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md) — `interrupt_exist_connections` of a `selector` did not work for user traffic, an upstream defect since 2023; removed after upstream made the router unfold groups.
- [069 failed IPv6 bind kills IPv4](../TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.md) — on Windows a failed IPv6 bind brought down the IPv4 socket and with it every WG and AWG endpoint.
- [070 WG Start and Close race](../TASKS/070-WG_START_CLOSE_RACE_CRASH/SPEC.md) — absorbed by [072](../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md); the mechanism lives on.
- [071 WG bind dial and pause deadlock](../TASKS/071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md) — absorbed by [072](../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md); the mechanisms live on.
- [072 WG detour lifecycle freeze](../TASKS/072-WG_DETOUR_LIFECYCLE_FREEZE/SPEC.md) — a family of field failures of WG endpoints with `detour`, fixed by four mechanisms.
- [083 REALITY key share](../TASKS/083-REALITY_KEY_SHARE/SPEC.md) — REALITY nodes on Xray v26.9.8 and newer silently fell back to the decoy site, because upstream cut the hybrid key share out of the ClientHello.
- [084 interrupt group ABBA deadlock](../TASKS/084-INTERRUPT_GROUP_ABBA_DEADLOCK/SPEC.md) — switching a nested selector froze traffic until restart, a deadlock introduced by our [064](../TASKS/064-SELECTOR_INTERRUPT_DEAD_ON_INBOUND/SPEC.md); removed after upstream took the same fix.
- [085 SOCKS5 UDP ASSOCIATE with an unspecified bind address](../TASKS/085-SOCKS5_UDP_ASSOCIATE_UNSPECIFIED_BIND/SPEC.md) — UDP through a socks5 outbound went to localhost when the server answered `0.0.0.0`; the server address from the config is used instead; removed after upstream did the same.
- [086 uTLS fork](../TASKS/086-UTLS_FORK/SPEC.md) — nodes with `fp=firefox` still fell back to the decoy site after [083](../TASKS/083-REALITY_KEY_SHARE/SPEC.md), because the uTLS library had no Firefox preset with the hybrid key share.
  - [087 Safari 26.3](../TASKS/086-UTLS_FORK/HISTORY.md#task-087) — the same for `fp=safari`.
- [088 REALITY fragment bypass](../TASKS/088-REALITY_FRAGMENT_BYPASS/SPEC.md) — REALITY nodes silently ignored `fragment` and `record_fragment`, because upstream built the REALITY handshake on the bare connection.
- [089 key share option](../TASKS/083-REALITY_KEY_SHARE/HISTORY.md#task-089) — after [083](../TASKS/083-REALITY_KEY_SHARE/SPEC.md) there was no way to get the classic REALITY ClientHello back on one node; `classical` brings back the upstream filter for that node.
- [090 `short_id` overflow panic](../TASKS/090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.md) — an upstream check of the length came after the decode it was meant to protect.
- [091 config validation for tuic and masque](../TASKS/091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.md) — `tuic` accepted typos in `udp_relay_mode` as `native`.
- [092 initialization errors name the tag](../TASKS/092-INIT_ERROR_NAMES_TAG/SPEC.md) — an initialization error names the element by type and tag, such as `initialize outbound[0] vless[proxy-de-1]`.
- [093 custom gRPC path in `service_name`](../TASKS/093-GRPC_SERVICE_NAME_CUSTOM_PATH/SPEC.md) — a `service_name` starting with `/` is read as a custom path, as Xray does.
- [111 Tailscale control over port 443](../TASKS/111-TAILSCALE_CONTROL_NOISE_443/SPEC.md) — behind DPI a Tailscale node lost the coordinator for about 15 minutes after each start; the core now defaults to Noise over HTTPS.
- [113 Tailscale always-DERP rebind leak](../TASKS/113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK/SPEC.md) — not planned: with `TS_DEBUG_ALWAYS_USE_DERP=true` any rebind hangs `device.Close()`; on 1.15 the variable is not read.
- [125 skipped probe tick](../TASKS/019-URLTEST/HISTORY.md#task-125) — a change of upstream behaviour without an option: upstream probed nodes every two intervals, ours every one.
- [130 Windows 7 registry notification](../TASKS/130-WIN7_REGISTRY_NOTIFY_THREAD_AGNOSTIC/SPEC.md) — the `windows-7` build did not start, because upstream sing-tun used a registry flag that appeared in Windows 8; the patch was removed after upstream deleted the watcher.
- [136 ReferenceManager start lock](../TASKS/136-REFERENCE_MANAGER_START_MUX_LOCK/SPEC.md) — `Box.Start` stood 10–16 s at the Started stage waiting for a lock that a URL test held.
- [139 StartConnectionTest](../TASKS/139-CONNECTION_TEST/SPEC.md) — a data race on the selected outbound of an upstream `urltest` group, found by the stand of this task under `-race`.
- [147 cache file release and takeover](../TASKS/147-CACHEFILE_RELEASE_TAKEOVER/SPEC.md) — after a hung stop the next start failed with `initialize cache-file: timeout`, because the old box still held `cache.db`.
- [150 oversize QUIC datagram through a detour](../TASKS/150-QUIC_DETOUR_OVERSIZE_DATAGRAM/SPEC.md) — oversize datagrams of QUIC through a `detour` broke the connection instead of being cut.
- [152 internal underlay for tunnel sessions](../TASKS/152-TUNNEL_SESSION_INTERNAL_UNDERLAY/SPEC.md) — upstream `hysteria2` and `tuic` sessions also belonged to the first user connection.
- [157 DNS multiplexer write lock](../TASKS/157-DNS_MULTIPLEXER_WRITE_LOCK/SPEC.md) — a `tcp` DNS server with a `detour` lost queries in batches, because many goroutines wrote into one connection without a lock; removed after upstream serialized the write.
- [158 WG queued packet buffers](../TASKS/158-WG_QUEUED_PACKET_BUFFERS/SPEC.md) — the `wireguard-go` of the 1.14 line carried a 64 KB buffer with every queued packet, so a queue of a thousand packets cost 64 MB in each direction; on 1.15 `sing-wireguard` replaced it.
- [160 WG direct send cost](../TASKS/160-WG_DIRECT_SEND_COST/SPEC.md) — a WireGuard tunnel without `detour` was about 22 % slower and 29 % more expensive in CPU per byte than through `detour` to `direct`.
- [161 HTTP CONNECT outage leak](../TASKS/161-HTTP_CONNECT_OUTAGE_LEAK/SPEC.md) — the HTTP outbound held goroutines and sockets without limit when a proxy accepted CONNECT and went silent.
- [162 HTTP forwarding after the client has gone](../TASKS/162-HTTP_FORWARD_CLIENT_GONE/SPEC.md) — in proxy mode a plain `http://` request to a silent site keeps its connection after the client has left; fixed on the 1.15 line only.
- [163 TLS fragment ACK wait hang](../TASKS/163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md) — with `tls.fragment`, a node that accepted TCP and then did not acknowledge data hung until the box closed.
- [168 mode policies](../TASKS/019-URLTEST/HISTORY.md#task-168) — a change of upstream behaviour without an option: probes of a config without lx keys follow the shared probe layer.
- [170 STUN retransmission cap](../TASKS/170-STUN_NAT_TYPE_RTO_CAP/SPEC.md) — NAT type detection through a node waited longer than the client's timeout, because the retry interval had no cap.
- [173 rp_filter restore after auto_redirect](../TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.md) — `auto_redirect` turned `rp_filter` off on every interface and never restored it; the values are now saved and restored.
- [175 Tailscale state recovery](../TASKS/175-TAILSCALE_STATE_RECOVERY/SPEC.md) — a broken `tailscaled.state` no longer brings down the box, and any other start error takes down only that endpoint.
- [177 DNS UDP query retransmit](../TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.md) — a `udp` DNS server sent a query once and waited for the deadline; it now repeats an unanswered query after 1, 2 and 4 s, so one lost datagram no longer costs 10 s.
- [178 Tailscale close behind a full netstack queue](../TASKS/178-TAILSCALE_CLOSE_NETSTACK_QUEUE_HANG/SPEC.md) — closing a `tailscale` endpoint hung when the RSTs of the close did not fit the netstack queue, and a config apply never returned; removed after tailscale started closing the queue itself.
- [179 Tailscale inbound UDP idle timeout](../TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md) — UDP sessions from the tailnet never closed and piled up for days, because `udp_timeout` of the endpoint was not applied; removed after upstream applied the timeout itself, on both lines.
- [184 core restart keeps the previous instance](../TASKS/184-CORE_RESTART_RETAINS_INSTANCE/SPEC.md) — every core start in the same app process kept the previous instance, 9–10 MB each with ~1000 nodes; a stopped instance is now freed; the part about the std logger was removed after upstream fixed it.
- [185 OpenVPN inline material with CR line ends](../TASKS/185-OPENVPN_INLINE_PEM_CR/SPEC.md) — a certificate or key pasted as lines from a Windows file no longer stops the node with "failed to find any PEM data".
- [186 idle limit for a half-closed TCP connection](../TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.md) — a connection one side of which had finished was held without a limit and piled up goroutines and memory; now 2 minutes without a byte close it.
- [188 rules for connections from a tunnel peer to the device](../TASKS/188-HOST_INGRESS_RULES/SPEC.md) — on the 1.15 line they reached the device without asking `route.rules`, so a closed tunnel was open; the rules are now asked first.
- [190 watch of the v1.14.10 reverts](../TASKS/190-UPSTREAM_1_14_10_REVERTS_WATCH/SPEC.md) — a watch without code: upstream v1.14.10 reverted two fixes, and on the 1.14 line we do not keep our own versions.
- [191 memory of a refused QUIC connection](../TASKS/191-QUIC_REFUSAL_MEMORY/SPEC.md) — a site banned by domain opened over QUIC when the browser repeated the refused attempt; now the repeats are refused until 30 seconds pass without one.
- [193 order of incoming UDP packets in QUIC clients](../TASKS/193-QUIC_CLIENT_DATAGRAM_ORDER/SPEC.md) — Hysteria 2, TUIC and Hysteria handed the packets of a UDP burst to the application out of order; fixed in the fork submodule `sing-quic`; on 1.15 upstream keeps the order itself.
- [194 Clash API delay test and the `certificate` section](../TASKS/194-CLASH_API_DELAY_CORE_CONTEXT/SPEC.md) — a panel's delay test no longer shows a node as dead when its test address uses a root from the config's `certificate` section.
- [195 WARP's refusal of a roamed WireGuard session](../TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.md) — a WARP node was silent for 15–20 seconds after a return to Wi-Fi; the core reads WARP's 16-byte refusal and starts a new handshake at once. Checked against a live WARP; not on the emulator.
- [198 `tools` commands through a tunnel endpoint](../TASKS/198-TOOLS_ENDPOINT_START/SPEC.md) — `tools fetch -o <tunnel endpoint>` failed with "not ready yet"; the command now brings that endpoint and its `detour` chain up and waits for the tunnel. Checked by tests and on the board against a live WARP.
- [199 HTTP/3 after a network change in `masque-client`](../TASKS/199-MASQUE_RESTART_VERSION_MARKS/SPEC.md) — an endpoint that had fallen back to HTTP/2 often stayed on it after a network change although HTTP/3 worked there; now the remembered HTTP/3 failure is cleared before the reconnect. Checked by a test.
- [200 SOCKS4 outbound and UDP](../TASKS/200-SOCKS4_UDP_NETWORK/SPEC.md) — a `socks` node of version 4 or 4a said it carried UDP, so UDP sent to it failed at every dial; now a version 4 node is TCP only, and a 4a one is TCP only unless `udp_over_tcp` is on. Checked on a stand with a live SOCKS4 server.
- [201 cache-file without a database](../TASKS/201-CACHEFILE_LOST_DATABASE_FLUSH_LOOP/SPEC.md) — on the 1.15 line, if a corrupted `cache.db` could not be created anew, the queue of DNS cache writes grew without limit and flooded the log; now it is dropped. Checked by a test.
- [202 speed after a restart of the core](../TASKS/202-STATUS_TRAFFIC_AFTER_RESTART/SPEC.md) — after a restart or a config reload an app could show a negative speed for a moment; now the speed is counted from zero of the new core.
- [212 IPv4 first in a WG chain](../TASKS/212-WG_CHAIN_IPV4_FIRST/SPEC.md) — a WireGuard or AmneziaWG node over another one could reach its server over IPv6, and HTTPS through the chain did not open; its handshakes now start with IPv4. Checked by tests; not on a live WARP.
- [215 VMess cipher under TLS](../TASKS/215-VMESS_AUTO_CIPHER/SPEC.md) — `auto` turned into `zero` under TLS, and Xray servers since v26.7.11 do not accept it; now `auto` stays a real cipher. Checked against live servers.
- [223 stale initiations in a WG chain](../TASKS/223-WG_CHAIN_STALE_INITIATION/SPEC.md) — a WireGuard node over another one could wait five more seconds after the lower one had come up; its repeated handshake now waits for the session below. Checked on loopback; the 1.15 line only, not on a live WARP.
- [224 Windows Firewall rule](../TASKS/224-WINDOWS_FIREWALL_REAL_PATH/SPEC.md) — on Windows, a core started by a short path, a link or a bare name carried no TCP with the `system` and `mixed` stacks; its firewall rule now names the real file, and a failure is written to the log. Checked on Windows with the firewall on.
- [228 stale Windows Firewall rules](../TASKS/228-WINDOWS_FIREWALL_STALE_RULES/SPEC.md) — on Windows, every folder the core was started from left a rule in the firewall; now a start removes the rules of files that no longer exist. Checked on Windows with the firewall on.
- [226 a WireGuard node without a default route](../TASKS/226-WG_START_WITHOUT_ROUTE/SPEC.md) — a server or a client of a local network without the internet did not come up; now it does. Checked on a Linux stand; not on a router.
- [230 six small defects](../TASKS/230-SMALL_DEFECTS/SPEC.md) — a ClientHello cut at the start of the server name, `tls.certificate` and `disable_sni` of a MASQUE server of one's own, the sleep of a node selected for UDP alone, and two wrong texts. Checked by tests; not on live networks.
- [205 a vanished client with a closed window](../TASKS/205-GO_STACK_ZERO_WINDOW_PROBES/SPEC.md) — on the 1.15 line the downloads of a WireGuard client that disappeared stayed open on the server until the core stopped; now they are closed after 9–16 minutes without an answer.

### [005 UPSTREAM_SYNC](005-UPSTREAM_SYNC/FEATURE.md)

The watchlist of our delta against upstream (DROP / REWORK / HOLD / CONSTRAINT) and the
ritual of merging upstream.

- [051 upstream merges](../TASKS/051-UPSTREAM_MERGES/SPEC.md) — the permanent task for every merge of `upstream/stable` into `lx`: the current base, live changes of upstream behaviour and conflict zones, with a record per merge in HISTORY.
  - [095 sync to v1.14.1 + 34](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-095) — merge `1bcec4bc5`.
  - [102 sync to v1.14.2](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-102) — merge `bfb3a73c9`.
  - [109 sync to v1.14.2 + 15](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-109) — merge `741d5ffa1`.
  - [117 sync to v1.14.2 + 26](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-117) — the move of the lifecycle onto `adapter.Scope`, merges `eb4c507c2` and `299223f81`.
  - [140 sync to v1.14.4](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-140) — merge `3ff086951`.
  - [154 sync to v1.14.4 + 9](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-154) — merge `eb1c58d1d`.
  - [166 sync to v1.14.4 + 146](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-166) — merge `eee84c384`, in `lx` as `1831b0e29`.
  - [169 sync to v1.14.6 + 6](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-169) — merge `169c60e4a`.
  - [171 sync to v1.14.7](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-171) — merge `7be691602`.
  - [Sync to v1.14.8 + 5](../TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-177) — merge `474f5c2f3`; its former number [177](../TASKS/177-DNS_UDP_QUERY_RETRANSMIT/SPEC.md) now belongs to the DNS retransmit hotfix.
- [010 WG endpoint GRO split-brain](../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) — a watchlist entry: our patch was dropped once upstream fixed the bug.
- [013 `package_name_regex` rule item](../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md) — a backport of an upstream 1.14 rule item to the 1.13.13 base; after the move to 1.14 only its test remains, as a watchlist entry.
- [110 MASQUE on the upstream transport](../TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.md) — on the 1.15 line our MASQUE moves onto the upstream endpoint, so its seams are tracked here.
- [155 migration to upstream 1.15](../TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.md) — the base moves to the 1.15 line on a separate `lx-1.15` branch, prereleases only.

### [010 AUDITS](010-AUDITS/FEATURE.md)

A full check of our own delta with adversarial verification of the findings.

- [022 deep audit of the lx delta](../TASKS/022-LX_DEEP_AUDIT/SPEC.md) — a multi-agent audit of the whole delta along 10 axes: 27 findings confirmed, 24 of them fixed.

### [011 RESEARCH](011-RESEARCH/FEATURE.md)

Research and design work; a negative result is a result too.

- [012 TCP download stalls](../TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.md) — an investigation of stalls whose non-WireGuard part was never reproduced; the probe it left is described in its PROBE.md.
- [024 runtime loop guard](../TASKS/024-RUNTIME_LOOP_GUARD/SPEC.md) — deferred: a detour and selector ring assembled at runtime crashes the process, and a guard in the core is not airtight, so the protection moved to the app.
- [027 uTLS over QUIC](../TASKS/027-UTLS_OVER_QUIC/SPEC.md) — `tls.utls` over hysteria2 and tuic is blocked in three dependencies; postponed until they support it.
- [107 MASQUE against upstream 1.15](../TASKS/107-MASQUE_UPSTREAM_1_15_COMPARISON/SPEC.md) — a comparison of our `masque` with the upstream one, with a register of defects of both and the ways to move to 1.15.
- [214 Xray's HTTP header](../TASKS/214-TCP_HTTP_HEADER/SPEC.md) — links with `headerType=http` work without TLS as they are, with TLS and REALITY they are not supported; the form of a field for them is recorded.

### [022 SECURITY](022-SECURITY/FEATURE.md)

The rules for everything the daemon does as root: whom we defend against, what root may run,
where it may write and delete, and what comes from outside.

- [100 root-owned binary](../TASKS/100-LXD_ROOT_OWNED_BINARY/SPEC.md) — root runs only a file that is root's along the whole path; the service runs a root-owned copy.
- [181 owner of Taildrop files](../TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.md) — a file from a tailnet peer is not root's; the folders stay root's, and a folder that cannot be used turns Taildrop off.
- [183 foreign folders](../TASKS/183-LXD_FOREIGN_DIRS/SPEC.md) — root writes and deletes only in a trusted folder; without one the function is skipped with a `WARN`.
- [219 permissions of the platform](../TASKS/219-SECURITY_FEATURES/SPEC.md) — the options that need a permission of the host: the administrator allows them in `daemon.json`, an Android app allows none; a refusal costs one feature or one node, not the config.

## Template of a product feature

A feature is written before the tasks and before the code and holds the full scope.
The order of work and the rule "what, not how" are in [../README.md](../README.md).

A product feature describes the system as a black box. The sections have these names and this order:

| Section | Contents |
|---------|----------|
| **Purpose** | What it gives the user and why it exists |
| **Controlled parameters** | Every knob: config keys with type, values and default; build tags; environment variables |
| **Inputs** | What the box takes: config, traffic, external events |
| **Outputs** | What it gives: the wire, RPC and UI, observable behaviour, errors |
| **Data flow** | The path of the data from input to output, in stages, not files |
| **Rules and guarantees** | Invariants, mutual exclusions, what is validated and when |
| **Boundaries** | What the feature deliberately does not do; platform limits |
| **Tasks of the feature** | A table: the task with a link to `../TASKS/NNN-*`, what it did, its status |
| **Documentation** | Links to the reader's documents in `docs-lx/` |
| **Maintenance notes** | Pitfalls that cost a lot; what to check on a merge |

The header table (type, build tag, state) goes first; a document longer than 150 lines has a
`Contents` section after it. A section with nothing to say is left out; a feature adds sections of
its own between the common ones.

> ⚠️ A feature names no files, functions or packages: with them it goes out of date at the first
> refactoring. The implementation belongs in the task's `PLAN.md`.

The test: if the implementation were rewritten from scratch, `FEATURE.md` must
not change until the behaviour changes.

Process features do not follow this template: their form is registers and watchlists. The sections
they share with product features have the same names.

## Conventions

- **A feature folder is `NNN-NAME`**, like a task folder. `NNN` is a running number and a
  stable anchor: it is assigned in the order the feature appeared in the fork (by its first
  task) and never changes after that, even if the feature moves between product and process.
  A new feature takes the next free number and is not inserted in the middle.
- **One feature, one `FEATURE.md`**, with the current state at the top, by the same rule as
  `SPEC.md` (see [../README.md](../README.md)). The chronology lives in the tasks, not here.
- **A task can be listed under two features** if it has two roles: [010](../TASKS/010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md) is both a hotfix and a
  watchlist entry; [012](../TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/SPEC.md) is both a hotfix and an investigation.
- **Link to the feature rather than to the task.** A feature survives refactoring and the
  reshuffling of tasks under it; a link to a task fits when a specific analysis inside the
  feature is needed.
- **Not every task belongs to a product feature.** [013](../TASKS/013-PACKAGE_NAME_REGEX_RULE_ITEM/SPEC.md) is upstream functionality of which only
  a test remains; it is listed in `UPSTREAM_SYNC` as a watchlist entry, not as a product
  feature.
- **This index lists every task of every feature.** A new task adds a line under its feature
  (or under each of its two features) in the same commit as its `SPEC.md`.
