# SPEC: 013 — PACKAGE_NAME_REGEX_RULE_ITEM

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | F (feature) — a backport of an upstream feature |
| Status | C (complete) |

Add the rule item **`package_name_regex`** (route / DNS / headless) — matching an Android package name by a regular expression. A targeted backport of an upstream 1.14 feature onto the stable base 1.13.13 **without** a full migration to 1.14.

Scope: **all platforms** (the feature is active wherever `ProcessInfo.AndroidPackageNames` is filled, i.e. Android). Build tag: none — it is built into the routing core.

> **Update (2026-07-02, base 1.14.0-alpha.35, audit SPEC 022 #19):** after the base migration to 1.14 the impl itself (`route/rule/rule_item_package_name_regex.go` + the field `option.RawDefaultRule.PackageNameRegex`) became **native upstream** — the backport delta in code is no longer needed and dissolved into the base. BUT the LX test `route/rule/rule_item_package_name_regex_test.go` is **kept deliberately**: upstream ships no test of its own for this item (checked on the base and on `upstream/testing`), so this is the only coverage of the feature. The test is isolated in its own `_test.go`, tests the stable public API (`NewPackageNameRegexItem`/`Match`) and carries no rebase conflicts.

---

## 1. Problem / context

Request (2026-06-23): `package_name_regex` is needed in the project. In upstream the field exists **only since sing-box 1.14.0** (commit [`941ce58b`](https://github.com/SagerNet/sing-box/commit/941ce58b) "Add `package_name_regex` route, DNS and headless rule item"), it is not in the 1.13.x branch. Our base already has `package_name` (an exact match, a map lookup) — but not the regex variant.

A full migration 1.13.13→1.14 was estimated by a separate feasibility analysis at about 1.5–2 days of work, with the main risk in rebasing the AmneziaWG submodule `wireguard-go` (base 506b763 → v0.0.3, branches diverged 52/51, manual re-insertion of the §010 android-GRO fix). The `package_name_regex` feature itself is an isolated add in `route/rule`, **does not touch** a single awg/xhttp/selector/build-tag file and is **not gated** by a new build tag. Therefore a targeted backport was chosen, and the full migration was postponed until the release of **v1.14.0 stable** (the existing `lx-rebase.yml` will pick it up as a matter of course; by design it excludes alpha/beta/rc).

The upstream commit `941ce58b` additionally contains a hunk about `C.RuleSetVersion5` in `option/rule_set.go` — it is part of the separate rule-set v5 (1.14), **does not belong** to the feature and **is not carried over** (on our base `RuleSetVersionCurrent = RuleSetVersion4`).

---

## 2. Goal

A routing rule / DNS rule / headless rule (rule-set) with the field `package_name_regex: ["^com\\.termux.*", ...]` matches a connection if at least one of the package names in `metadata.ProcessInfo.AndroidPackageNames` satisfies at least one of the expressions. The semantics and the error messages are identical to upstream 1.14.

---

## 3. Requirements

### 3.1 The new rule item
- The file `route/rule/rule_item_package_name_regex.go` — verbatim the upstream version from `941ce58b`: `PackageNameRegexItem` with `[]*regexp.Regexp`, the constructor `NewPackageNameRegexItem([]string) (*PackageNameRegexItem, error)` (compilation through `regexp.Compile`, the error `parse expression <i>`), `Match` over `AndroidPackageNames`, a human-readable `String()` (truncation to 3 expressions in the description).

### 3.2 Option fields
- `PackageNameRegex badoption.Listable[string]` with the tag `json:"package_name_regex,omitempty"` — right after `PackageName` in three structs: `option.RawDefaultRule` ([option/rule.go](../../../option/rule.go)), `option.RawDefaultDNSRule` ([option/rule_dns.go](../../../option/rule_dns.go)), `option.DefaultHeadlessRule` ([option/rule_set.go](../../../option/rule_set.go)). The alignment of struct tags follows the existing column of each file (gofmt-clean).

### 3.3 Registering the item in rules
- In `NewDefaultRule` ([route/rule/rule_default.go](../../../route/rule/rule_default.go)), `NewDefaultDNSRule` ([route/rule/rule_dns.go](../../../route/rule/rule_dns.go)), `NewDefaultHeadlessRule` ([route/rule/rule_headless.go](../../../route/rule/rule_headless.go)) — a block `if len(options.PackageNameRegex) > 0 { ... }` right after the `PackageName` block, passing the error through as `E.Cause(err, "package_name_regex")`. All three constructors already return `error` on our base — the signatures do not change.

### 3.4 Cond functions
- `isProcessRule` / `isProcessDNSRule` ([route/rule_conds.go](../../../route/rule_conds.go)) and `isProcessHeadlessRule` ([route/rule/rule_set.go](../../../route/rule/rule_set.go)) — add `|| len(rule.PackageNameRegex) > 0`, so that a rule with only `package_name_regex` is classified correctly as a process rule.

### 3.5 What we do NOT touch
- The `RuleSetVersion5` hunk of the upstream commit (see §1) — **we do not carry it over**.
- Backporting the upstream documentation (`docs/`) is not required; the reference is the official route/rule page.

---

## 4. Acceptance criteria

- `go build ./...` without tags and a build with the lx tags (`with_gvisor with_quic with_wireguard with_utls with_clash_api with_xhttp with_awg`) — ok. ✅
- `go vet ./route/... ./option/...` and `gofmt -l` on the touched files — clean. ✅
- The unit test `route/rule/rule_item_package_name_regex_test.go` is green: a prefix/`$`-anchor match, a match of one of several packages, no-match, nil `ProcessInfo` (no panic), an error on an invalid expression. ✅
- Rebase zone: the feature is a new file + targeted changes in 6 routing/option files; there are no collisions with the awg/xhttp/selector/CI clusters (confirmed by the feasibility analysis).

---

## 5. Out of scope

- A full migration to 1.14 (postponed until v1.14.0 stable; a separate feasibility report).
- Other 1.14 matchers (`source_mac_address`, `source_hostname`, `preferred_by`, DNS response matching), the DNS actions `evaluate`/`respond`, rule-set v5, `tls_spoof`.
- Filling `AndroidPackageNames` on non-Android platforms (determined by the upstream process-resolver logic).

---

## 6. References

- [Upstream commit 941ce58b](https://github.com/SagerNet/sing-box/commit/941ce58b) — the original upstream feature (route/DNS/headless + docs + the rule-set v5 hunk).
- [Documentation route/rule#package_name_regex](https://sing-box.sagernet.org/configuration/route/rule/#package_name_regex) — "Match android package name using regular expression", since 1.14.0.
- The feasibility analysis of the 1.13.13→1.14 migration (of this session) — the rationale for a targeted backport instead of a full switch.
