# SPEC: 213 — XHTTP_PADDING_X

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md) · register [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — our own: the default XHTTP padding differed from Xray in its bytes, and some servers answer `400` to it; the URL that carries it held the session id |
| Status | I (implemented) — in releases since `v1.14.12-lx.64` and `v1.15.0-lx.1-rc.17` ([HISTORY.md](HISTORY.md)) |
| Build tag | `with_xhttp` |
| Related | [002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md) (the transport), [142](../142-XHTTP_CLIENT_AUDIT/SPEC.md) (the audit against Xray) |

## Problem

Every XHTTP request carries padding of a random length. With `x_padding_obfs_mode` off, the default, it is the parameter `x_padding` in the URL inside the `Referer` header. The core filled it with the character `0`, Xray fills it with `X`.

An Xray server checks the length of the padding only, so the difference stayed unnoticed. A server from a live subscription looks at the character too:

| Padding in `Referer` | Answer |
|---|---|
| 250 of `X` | `200` |
| 250 of `0`, `1` or `a` | `400` |
| 100, 500 or 1000 of `X` | `200` |

With the default settings the core got `400` there in every mode: `packet-up`, `stream-up`, `stream-one` and `auto`. What software the server runs is not known.

The second consequence is the length on the wire. HTTP/2 and HTTP/3 compress headers with one Huffman table, where `0` takes 5 bits and `X` takes 8. So the padding of zeros was shorter than `x_padding_bytes` asks for: 250 characters took 157 bytes.

The third difference is the path of that URL. Xray adds the padding first and the session id and the packet number after it, so its `Referer` holds the base path, the same in every request. Our client did it the other way round, and `Referer` repeated the session id and the packet number: `https://host/xhttp/<session>/<number>?x_padding=…`. No server is known to refuse that, but it told our client from Xray.

## Rule

1. With `x_padding_obfs_mode` off the padding is a run of `X`. The length comes from `x_padding_bytes`, the place is `x_padding` inside `Referer`, both as before.
2. The URL in `Referer`, and in the header of the placement `queryInHeader`, holds the base path without the session id and the packet number. The base path is the one from `path`, with the slash at the end by the rule of [142](../142-XHTTP_CLIENT_AUDIT/SPEC.md); the query from `path` is not in that URL, as in Xray. The path and the query of the request itself do not change.
3. `x_padding_method`, `x_padding_placement`, `x_padding_key` and `x_padding_header` have no effect without `x_padding_obfs_mode`, as before and as in Xray.
4. With `x_padding_obfs_mode` on only the URL of `queryInHeader` changes.

There is no option for the old filler: no server is known that needs zeros.

## Known differences from Xray

They were found by the comparison with Xray `cfae0322` and are not changed here.

| What | Xray | Our client |
|---|---|---|
| `x_padding_bytes: "0"` | the default 100–1000 | no padding, no `Referer` |
| Neither `host` nor TLS is set | `Host` and the URL in `Referer` hold the address of the server without the port | with the port |

## Code

`applyXPadding` and `generatePadding` in `transport/v2rayxhttp/xpadding.go`: both modes go through one generator and one placement. `newRequest` in `client.go` adds the padding before the session id and the packet number.

## Acceptance

1. The bytes of an HTTP/1.1 request and an HTTP/2 HEADERS frame: the whole `Referer` as in Xray in every mode, and the header of `queryInHeader` too; the padding nowhere else, the obfs keys without effect (`TestDefaultPaddingWireForm`). The session id and the packet number are in the path of the request and not in `Referer` (`TestPaddingURLWithoutSession`). The padding, the session and the query from `path` stay together in the query and in cookies (`TestPaddingBesideSessionPlacement`).
2. A server that answers `400` to any filler other than `X`: data goes both ways in `auto`, `packet-up`, `stream-up` and `stream-one` over HTTP/1.1, HTTP/2 and HTTP/3 (`TestStrictPaddingServer*`).
3. By hand, not done: the server from the subscription with a build that has the fix and the default settings.
