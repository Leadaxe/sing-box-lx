# PLAN: 119 — XHTTP_PATH_QUERY

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [002-XHTTP](../../FEATURES/002-XHTTP/FEATURE.md) · contract — [SPEC.md](SPEC.md)

## Files

| File | What changes |
|------|--------------|
| `transport/v2rayxhttp/client.go` | The `Client.query` field. In `NewClient` `options.Path` is split with `strings.Cut(…, "?")`: the path is normalized as before (leading `/`), the rest goes to `query`. `baseURL()` sets `u.RawQuery = c.query` after `URLSetPath` |
| `transport/v2rayxhttp/url_query_test.go` | The §5 criteria of the SPEC; the client is built through `NewClient`, padding is off (`x_padding_bytes: "0"`), except for the padding-in-query test |
| `SPECS/FEATURES/002-XHTTP/FEATURE.md` | A `path` row in the parameter table, a rule in "Rules and guarantees", a row 119 in "Feature tasks" |
| `SPECS/TASKS/002-XHTTP_CLIENT_TRANSPORT/URL_PARSING.md` | The advice to parsers "cut off `?…`" replaced by "pass `path` whole" |
| `SPECS/README.md` | A row 119 in the Roadmap |

## What does not change

- `applyMeta` (`meta.go`) and `applyXPadding` (`xpadding.go`): the query placements go through `setQuery` (`URL.Query()` → `Set` → `Encode()`), which already keeps existing parameters. Padding in the header builds the URL from the path — as in Xray.
- The path normalization `barePathForStreamOne` / `appendPathSegment` works with a path without a query and is not touched.
- All requests (`stream-one`, `stream-up`, `packet-up` upload/download) and all HTTP versions (`http1.go`, `http3.go`, HTTP/2) take the URL from `newRequest` → `baseURL`; there is no separate URL building.

## Upstream touch zone

Zero upstream files, `go.mod` does not change.

## Verification

- `gofmt -l` on the touched files.
- `go vet` and `go test` of the package `./transport/v2rayxhttp/...` with the tags `with_xhttp,with_utls,with_quic`, `-ldflags=-checklinkname=0`, the toolchain from `go.version`.
- `make -f Makefile.lx lx-build` and `sing-box check` of a config with `path: "/?proxyip=…"`.
