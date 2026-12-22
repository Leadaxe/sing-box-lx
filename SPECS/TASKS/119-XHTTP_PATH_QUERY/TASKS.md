# TASKS: 119 — XHTTP_PATH_QUERY

> 🌐 Русская версия: **[TASKS.ru.md](TASKS.ru.md)**.

**Feature:** [002-XHTTP](../../FEATURES/002-XHTTP/FEATURE.md) · plan — [PLAN.md](PLAN.md)

## 1. Spec and docs

- [x] 1.1 SPEC.md, PLAN.md, TASKS.md; cross-check with Xray `splithttp` (`GetNormalizedPath`/`GetNormalizedQuery`, `ApplyPaddingToQuery`)
- [x] 1.2 FEATURE 002: `path` with `?query`, the rule, a row 119 in "Feature tasks"
- [x] 1.3 `URL_PARSING.md` of [task 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.md): `path` is passed whole
- [x] 1.4 A row 119 in the Roadmap of `SPECS/README.md`

## 2. Implementation

- [x] 2.1 `client.go`: splitting `path` at the first `?`, `Client.query`, `u.RawQuery` in `baseURL()`
- [x] 2.2 Checked: `setQuery` (session/seq/padding in query) adds to the query, does not replace it; all requests go through `newRequest` → `baseURL`

## 3. Tests and build

- [x] 3.1 `url_query_test.go`: the §5 criteria of the SPEC; without change 2.1 the tests are red (`RequestURI() = "/%3Fproxyip=149.56.109.62/"`)
- [x] 3.2 `go vet` + `go test` of the package with the tags `with_xhttp,with_utls,with_quic`
- [x] 3.3 `make -f Makefile.lx lx-build`, `sing-box check` of a config with `path: "/?proxyip=…"`
- [x] 3.4 IMPLEMENTATION_REPORT.md; status I
- [x] 3.5 Check by the reporter of #36 through a Cloudflare relay (2026-10-09, the `/proxyip=IP` workaround on lx.12)
