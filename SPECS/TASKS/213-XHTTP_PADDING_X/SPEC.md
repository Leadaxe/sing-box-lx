# SPEC: 213 — XHTTP_PADDING_X

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md) · register [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — our own: the default XHTTP padding differed from Xray in its bytes, and some servers answer `400` to it |
| Status | I (implemented) — on branches of `lx` and `lx-1.15`, not released ([HISTORY.md](HISTORY.md)) |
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

## Rule

1. With `x_padding_obfs_mode` off the padding is a run of `X`. The length comes from `x_padding_bytes`, the place is `x_padding` inside `Referer`, both as before.
2. `x_padding_method`, `x_padding_placement`, `x_padding_key` and `x_padding_header` have no effect without `x_padding_obfs_mode`, as before and as in Xray.
3. With `x_padding_obfs_mode` on nothing changes.

There is no option for the old filler: no server is known that needs zeros.

## Known differences from Xray

They were found by the comparison with Xray `cfae0322` and are not changed here.

| What | Xray | Our client |
|---|---|---|
| The path of the URL in `Referer`, and in the header of `queryInHeader` | the base path: Xray adds the padding before the session id and the packet number | the path of the request, with the session id and the packet number when they are placed in the path |
| `x_padding_bytes: "0"` | the default 100–1000 | no padding, no `Referer` |

`stream-one` has no session id, so its `Referer` equals Xray's as a whole. The server above accepts the path with the session id.

## Code

`applyXPadding` and `generatePadding` in `transport/v2rayxhttp/xpadding.go`: both modes go through one generator and one placement.

## Acceptance

1. The bytes of an HTTP/1.1 request and an HTTP/2 HEADERS frame: `x_padding=` and a run of `X` of the configured length, the padding nowhere else, the obfs keys without effect; for `stream-one` the whole `Referer` as in Xray (`TestDefaultPaddingWireForm`).
2. A server that answers `400` to any filler other than `X`: data goes both ways in `auto`, `packet-up`, `stream-up` and `stream-one` over HTTP/1.1, HTTP/2 and HTTP/3 (`TestStrictPaddingServer*`).
3. By hand, not done: the server from the subscription with a build that has the fix and the default settings.
