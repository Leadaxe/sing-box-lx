# SPEC: 185 — OPENVPN_INLINE_PEM_CR

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — upstream: inline OpenVPN material with Windows line ends does not load |
| Status | I (implemented) — tests in the package; not checked against a live server |
| Source | launcher support chat, 2026-12-13: an `openvpn` node fails to start with `load TLS configuration: tls: failed to find any PEM data in certificate input`; the user's certificate came from a file with CRLF line ends, and it worked once the file was converted to LF. The owner's go-ahead through AI PM on 2026-12-13 |

## Problem

The `openvpn` endpoint takes its certificates and keys inline, as a string or
an array of lines (`tls.certificate`, `tls.client_certificate`,
`tls.client_key`, `static_key`, `tls.control_wrap.key`, and the server's
`certificate`, `key`, `client_certificate`). The lines are joined with `\n`
and handed to `sing-openvpn`, which parses PEM with Go's `encoding/pem`.

When a file with CRLF line ends is split by `\n` (by hand, by a converter,
by a script), every array element keeps a `\r` at its end. After the join the
last line is `-----END CERTIFICATE-----\r` with no line feed after it.
`encoding/pem` drops a `\r` only in front of a `\n`, so the END line does not
match, the block is not found, and the whole box does not start:

```
load TLS configuration: tls: failed to find any PEM data in certificate input
```

Measured with a real certificate and key, Go 1.26:

| Inline value | Upstream |
|--------------|----------|
| array of lines, LF | loads |
| one string with `\r\n` inside, with or without a final `\r\n` | loads |
| array of lines, each ending in `\r` | **fails** |
| one string with bare `\r` line ends (classic Mac) | **fails** |
| CRLF between array elements in the JSON text | loads: it is JSON whitespace |

A file given by `*_path` is read whole and keeps its final `\r\n`, so it loads;
only a file with bare `\r` fails, and that is left as is.

## Fix

Inline material is joined into one text and every `\r\n` and every bare `\r`
become `\n` before it goes to `sing-openvpn`. Material files given by path are
not touched. A text without `\r` is passed byte for byte as before.

Code: `protocol/openvpn/material_lx.go` and one `// lx:` block in
`materialSource` of `protocol/openvpn/endpoint.go`. Both lines, `lx` and
`lx-1.15`.

## Acceptance

1. An array of lines that each end in `\r` loads as a certificate and key pair.
2. A bare-`\r` text loads.
3. A text without `\r` reaches `sing-openvpn` unchanged.
4. A `*_path` material is passed by path, not read by the endpoint.

## Upstream

The same join is upstream's. The fix can go upstream as is; until then it is
a separate `// lx:` block and is dropped when upstream normalises line ends.
