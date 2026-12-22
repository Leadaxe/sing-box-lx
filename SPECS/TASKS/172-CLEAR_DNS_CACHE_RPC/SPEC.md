# SPEC: 172 — CLEAR_DNS_CACHE_RPC

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [006-OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — clearing the core's DNS cache with a gRPC call, without the Clash API |
| Status | I (implemented) — approved 2026-12-02 (owner, the scope through the AI PM); in `lx`, shipped in v1.14.7-lx.45. The tests of the `daemon` and `libbox` packages are green with the tag and without it (the stub test without the tag is not run by lx-ci, it was run locally); the CLI was checked against a local daemon. Not run in the launcher and L×Box |
| Branch | `lx` |
| Build tag | `with_lx_command`; without the tag the call answers `Unimplemented` |
| Source | [singbox-launcher#158](https://github.com/Leadaxe/singbox-launcher/issues/158), request of 2026-12-02 |
| Related | [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) (the launcher's daemon mode), [013-DNS_GROUP](../../FEATURES/013-DNS_GROUP/FEATURE.md) |

## 1. Purpose

The launcher's "Clear DNS cache" button does not work in daemon mode: the launcher removes `clash_api` from the config, and the only cache-clearing knob is `POST /cache/dns/flush` of the Clash API. `ClearDNSCache` gives the same effect through gRPC, with which the launcher and L×Box already control the core.

## 2. The call

`rpc ClearDNSCache(google.protobuf.Empty) returns (google.protobuf.Empty)` in the `lx_command` block of the file `daemon/started_service.proto`.

- It does the same as the Clash API handler: it calls `ClearCache()` of the DNS router of the running instance. This clears:
  - the core's in-memory response cache and the persistent response cache in the cache file, if enabled. The DNS group keeps no cache of its own: its responses are in this same cache;
  - the platform cache (Android, Apple) and the OS system DNS cache — the latter is flushed by the tun inbounds; without tun the system cache is not touched, as with the Clash API;
  - the reverse mapping address → domain and the ECH-name cache.
- It does not touch FakeIP: in the Clash API that is a separate knob `/cache/fakeip/flush`, it is not in this request.
- Service not running — `FailedPrecondition`, as with `SetEndpointEnabled`. No DNS router in the instance context — `Unavailable`.
- Attached mode (`Instance` without `*box.Box`): the router is taken from the instance context, as in the other lx calls.
- The call is synchronous, with no parameters and no response fields. There are no new messages in the proto.

## 3. Clients

- libbox: `CommandClient.ClearDNSCache() error`.
- CLI: `sing-box api dns clear-cache`.
- The launcher syncs `daemonpb` and raises `SYNC_REV`; until the sync an old launcher does not see the new call and works as before.

## 4. Where the code is

| What | Where |
|---|---|
| line in proto | `daemon/started_service.proto`, the `lx:begin lx_command` block; regeneration of `started_service.pb.go`, `started_service_grpc.pb.go` |
| handler | new `daemon/started_service_dnscache_lx.go` (`with_lx_command`) and the twin stub `started_service_dnscache_lx_stub.go` |
| libbox | new `experimental/libbox/command_client_dnscache_lx.go` |
| CLI | new `cmd/sing-box/cmd_api_dns_lx.go` (`with_lx_command`) |

Upstream files: one line in the proto and generated code.

## 5. Criteria

1. The call reaches `ClearCache()` of the instance's DNS router once: a test with a fake router. The clearing itself is upstream code and is not tested separately.
2. Without a running service — `FailedPrecondition`.
3. A build without `with_lx_command`: the call answers `Unimplemented`, a stub test.
4. The libbox method passes on the call and the error; the method is visible in the binding (the signature `() error`, in the AAR — `clearDNSCache` on `CommandClient`).
5. `sing-box api dns clear-cache` against a live daemon finishes with code 0.

## 6. What is not included

- Clearing FakeIP.
- Clearing the cache of one transport or one domain.
- Changes to the Clash API: its knob works as before.
