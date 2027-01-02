# SPEC: 220 — OPTION_LIMITS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md) · [CHAIN](../../FEATURES/015-CHAIN/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — limits for the numeric fields of XHTTP and for what the `rewrite` of a chain changes |
| Status | I (implemented) — in releases since `v1.14.12-lx.65` and `v1.15.0-lx.1-rc.18` ([HISTORY.md](HISTORY.md)) |
| Build tag | `with_xhttp`, `with_lx_chain` |
| Related | [002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) and [059](../059-XHTTP_XMUX/SPEC.md) (the fields), [073](../073-CHAIN/SPEC.md) (the chain) |

## XHTTP: values that are too large

A value above the limit is reduced to it when the node is created. The config loads, and the log has one warning for the node with every reduced field.

| Field | Limit |
|---|---|
| `x_padding_bytes` | 65535 |
| `session_length` | 1024 |
| `sc_max_each_post_bytes` | 16777216 (16 MiB) |
| `sc_min_posts_interval_ms` | 60000 (a minute) |
| `xmux.max_connections` | 1024 |
| `xmux.max_concurrency`, `xmux.c_max_reuse_times`, `xmux.h_max_request_times`, `xmux.h_max_reusable_secs`, `xmux.h_keep_alive_period` | 2147483647 |

1. Up to the limit a value goes through as written, and the requests on the wire do not change.
2. In a range both ends are reduced. A number too long for the machine is a value above the limit too, not a load error.
3. `uplink_chunk_size` has no limit of its own: a chunk is a part of a POST and is never longer than it.
4. A negative number in the second half of a range counts as `0`. A negative `h_keep_alive_period` turns the pings off, as before.
5. The other checks stay load errors: text instead of a number, `session_table` without `session_length`, too few session ids. The ids of all lengths of `session_length` count together, as in Xray: at least 2³¹.

The warning: `xhttp: outbound <tag>: values above the limit are reduced to it: x_padding_bytes 100000 -> 65535`.

## `rewrite` of a chain: what it does not change

`rewrite` tunes a node for its position. Where the node connects, what it logs in with and how it checks the server stay as they are written in the node.

| What | Fields |
|---|---|
| Where | `server`, `server_port`, `server_ports`, `servers`, `peers` as a whole, `path`, `service_name`, `uri`, `host` (in `headers` too), `domain_resolver`, `handshake_detour`, `realm`, `http_client`, the addresses of the control and relay servers of Tailscale and NetBird, `exit_node`, `plugin` and `plugin_opts`, the settings of the Tor process |
| What with | `uuid`, `username`, `user`, `password`, `psk`, `method`, the private and shared keys, `auth*`, tokens, `cookie`, client certificates, `encryption`, `obfs.type` and the `obfs` password, `state_directory` |
| How the server is checked | in `tls`: `enabled`, `insecure`, `server_name`, `disable_sni`, `certificate*`, `reality`, `ech`; the public keys, `host_key*`, `peer_fingerprint` and the like of the other protocols; `profile` of MASQUE |

The full list is `protocol/chain/rewrite_fields.go`. Everything else is open: `mtu`, keepalive, timeouts, `multiplex`, `flow`, the AmneziaWG parameters, the XHTTP padding, `alpn`, `utls`, the TLS versions and fragmentation.

1. Such a field is skipped, the rest of the patch is applied, the config loads.
2. The rule covers nested fields, and `null` as well: deleting a key is a change.
3. A value that replaces or deletes a whole object is skipped when the object holds such a field: `"tls": null`, `"transport": null`. `"multiplex": null` works.
4. The case of the letters in a key does not matter, as in the config.
5. The log has one warning per chain and node type, with the names of the fields and without the values: `chain <tag>: rewrite[vless] does not change where a node connects, its credentials and the check of the server, skipped: server, tls.insecure`.
6. `detour` in `rewrite` is a load error, as before.

## Code

- `transport/v2rayxhttp/limits_lx.go` — the limits; `client.go` applies them after the fields are parsed.
- `protocol/chain/rewrite_fields.go` — the list and the filter of the patch; `rewriteNode` calls it.

## Tests

All of them run in `lx-ci`.

- `transport/v2rayxhttp/limits_lx_test.go` — every field at the limit, above it and with a number too long for the machine; one warning per node; the length of a real padding and session id.
- `protocol/chain/rewrite_fields_test.go` — nested fields, `null`, whole objects, the case of the keys, the warning. `TestRewriteFieldsClassified` goes over the options of every node type: a new field that looks like an address, a credential or a check fails it until it is put in one of the lists.
