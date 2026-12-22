# SPEC: 053 — REALITY_MIN_CLIENT_VER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [REALITY](../../FEATURES/017-REALITY/FEATURE.md) · a hotfix in [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a stale upstream constant, still alive in upstream; plus the optional field `tls.reality.client_version` for servers with other version bounds |
| Status | I (implemented) — the default `26.3.27` is in releases since v1.14.0-lx.22-rc.1 and was confirmed by a field run on 2026-09-13 on the stand of [SPEC 083 §2](../083-REALITY_KEY_SHARE/HISTORY.md#task-083) (Xray v26.7.11 with `minClientVer` unset — works, a control build with `1.8.1` — `hs.c.conn == conn: false`). The field `client_version` (2026-12-11, issue [#88](https://github.com/Leadaxe/sing-box-lx/issues/88)) is covered by units, a loopback REALITY server with version bounds and a loopback Xray 26.7.28 stand; released in `v1.14.9-lx.54`. History — [HISTORY.md](HISTORY.md) |

An Xray server since v26.7.11 by default requires a client of version ≥ 26.3.27.
The upstream sing-box declares in the REALITY handshake a hard-coded version
(`1.8.2` today), and the server drops it silently: there is no error, the decoy
site answers instead of the node. The fork declares the required minimum
`26.3.27`. A server whose operator set other bounds (`minClientVer`,
`maxClientVer`) is reached with the optional per-node field
`tls.reality.client_version`.

Build tag: none (inside `with_utls`; without the field the client declares
`26.3.27`). Scope: client-only.

---

## Contents

- [1. Problem](#1-problem)
- [2. Evidence](#2-evidence)
- [3. Requirements](#3-requirements)
- [4. Acceptance criteria](#4-acceptance-criteria)
- [5. Boundaries](#5-boundaries)
- [6. Removal condition](#6-removal-condition)

## 1. Problem

REALITY carries the client version in the first three bytes of the ClientHello
`SessionId`. The upstream sing-box writes a constant there:

```go
hello.SessionId[0] = 1
hello.SessionId[1] = 8
hello.SessionId[2] = 2
```

The constant was hard-coded in
[common/tls/reality_client.go](../../../common/tls/reality_client.go) by the
commit `fe053e26b` (December 2023) as `1.8.1`; on 2026-11-14 upstream raised it
to `1.8.2` (`0a03261e7`). Both values are below the Xray threshold.

### 1.1 What changed on the Xray side

The commit `af7eb68` (RPRX, 2026-07-11) in `infra/conf/transport_security.go`
added a default for an unset `minClientVer`:

```go
} else {
    config.MinClientVer = []byte{26, 3, 27} // change it at your own risk: ...
}
```

The first release with this default is **v26.7.11** (v26.6.27 does not carry it
yet). The threshold `26.3.27` is the latest Xray version that was not released
as a prerelease. The operators of updated servers get the cutoff without any
action of their own.

Before the commit, an unset `minClientVer` left `config.MinClientVer == nil`, and
the first condition of the comparison always held — there was no check.

### 1.2 The comparison mechanics

The check in `XTLS/REALITY/tls.go` (the function `Server()`) is not bytewise:
the three bytes are packed into one integer by the helper `Value()`
(`26<<16|3<<8|27` = 1704731) and compared as a whole:

```go
if (config.MinClientVer == nil || Value(hs.c.ClientVer[:]...) >= Value(config.MinClientVer...)) &&
    (config.MaxClientVer == nil || Value(hs.c.ClientVer[:]...) <= Value(config.MaxClientVer...)) &&
    (config.MaxTimeDiff == 0 || time.Since(hs.c.ClientTime).Abs() <= config.MaxTimeDiff) &&
    (config.ShortIds[hs.c.ClientShortId]) {
    hs.c.conn = conn
}
```

The comparison is not strict (`>=`): a client that declares `26.3.27` passes, and
there is no reason to declare more. Upstream's `1.8.2` = 67586 against the
threshold 1704731 does not pass.

### 1.3 Why the symptom does not look like a refusal

The version is one of four AND conditions, and their only effect is the
assignment `hs.c.conn = conn`. When any condition fails, the server does not
close the connection but transparently proxies it to `config.Dest` — the decoy
site with its own certificate. REALITY is designed this way so that a prober
cannot tell a REALITY server by the shape of a refusal.

So the complaint looks like this: the handshake "succeeds", there is no error,
but the traffic goes to somebody else's site. On the client this is visible only
as `uConn.Verified == false` (in upstream's terms — "received real certificate
(potential MITM or redirection)"), and is indistinguishable from a wrong
shortId, a drifted clock or a foreign public key.

### 1.4 Blast radius

All REALITY clients of the fork: `SessionId[0..2]` is written
in one place (`common/tls/reality_client.go`), shared by all protocols over
REALITY (VLESS, trojan, vmess, XHTTP-over-REALITY). The external condition is an
Xray server ≥ v26.7.11 with `minClientVer` unset. All clients of the ecosystem
are affected equally: mihomo closed this with the same edit
(`wiktorbgu/mihomo-mikrotik@d8231b3`, a sed over the same three lines).

### 1.5 Servers with other bounds

`minClientVer` and `maxClientVer` are server settings, and the operator may set
them to anything. A server with `maxClientVer` below `26.3.27`, or with both
bounds pinned to one value, rejects the default just as silently as §1.3
describes. No single version passes every server, so the default stays
`26.3.27` and a node may declare its own version:

| Key | Default | Format |
|-----|---------|--------|
| `tls.reality.client_version` | unset = `26.3.27` | three decimal numbers from 0 to 255 separated by dots, digits only, no leading zeros (`0` itself is allowed) |

```json
"reality": { "enabled": true, "public_key": "…", "short_id": "0123abcd", "client_version": "0.0.1" }
```

Any other value fails at load, before the first connection:

```
invalid reality client_version: "1.2" (expected three numbers from 0 to 255 separated by dots, without leading zeros, e.g. "26.3.27")
```

An explicit empty string is an error too, not the default: the field is a
pointer, so `"client_version": ""` is told apart from an absent key. Leading
zeros are refused so that each version has one spelling; Xray itself would read
`026` as `26`, and a load error with the expected form costs the user one edit.
There is no automatic retry with another version: a rejected version looks the
same as a wrong key (§1.3), so the client cannot tell which one to try.

## 2. Evidence

- A line-cited server contract: `XTLS/REALITY/tls.go` (`Value()` + the four
  conditions), `Xray-core/infra/conf/transport_security.go` (the default from
  `af7eb68`).
- The default is present in the tag `v26.7.11` and absent in the previous
  `v26.6.27`.
- Upstream's declared version — by a direct read of the file: `1.8.1` since
  `fe053e26b` (2023), `1.8.2` since `0a03261e7` (2026-11-14).
- The field run — 2026-09-13, the [SPEC 083 §2](../083-REALITY_KEY_SHARE/SPEC.md) stand (Xray v26.7.11 and v26.7.28
  on loopback): with `26.3.27` — HTTP 204 on all fingerprints; a control build
  with `1.8.1` — in the server log `hs.c.ClientVer: [1 8 1]`,
  `hs.c.conn == conn: false`, on the client `reality verification failed`.
- The field (§1.5) — issue [#88](https://github.com/Leadaxe/sing-box-lx/issues/88):
  five field nodes failed with `26.3.27` and answered HTTP 204 with `0.0.1`
  (their server settings are unknown); the reporter's A/B against Xray-core
  26.11.9 on loopback: `minClientVer: 26.3.27` passes the default and rejects
  `0.0.1`; bounds `0.0.1…0.0.1` reject the default, `0.0.0` and `0.0.2` and pass
  `0.0.1`. The same table is replayed by a unit test against the in-tree REALITY
  server (the utls fork carries the XTLS/REALITY version check) and was repeated
  on 2026-12-11 on a loopback stand with Xray 26.7.28 and the built binary: the
  same six outcomes.

## 3. Requirements

- Without `tls.reality.client_version` the REALITY client declares `26, 3, 27` —
  exactly the threshold, not higher.
- With the field it declares the given three numbers, per node; `Clone()` carries
  the value.
- The field is checked at load (§1.5): any value outside the format, an explicit
  `""` included, is an error with the field name and the expected form.
- Compatibility with old servers is kept: they either do not check the version
  at all (`minClientVer` is unset → nil), or check against a threshold lower than
  ours. Existing configs do not change behaviour.
- A minimal diff: in the upstream file only `// lx:` inserts (the field, the
  load check, the three `SessionId` bytes, `Clone()`); the parser lives in its
  own `*_lx.go` file.

## 4. Acceptance criteria

- The build `go build -tags with_utls ./common/tls/` is green.
- `grep` for `SessionId\[0\]` gives exactly one place — the edit did not spread
  across the tree.
- Units in `common/tls/reality_client_version_lx_test.go`: the version opened
  from the sealed session id equals the field or `26.3.27` when it is unset;
  malformed values are rejected at load; the bounds table of §2 passes against
  the in-tree REALITY server. Red without the inserts, green with them.
- Field: a VLESS+REALITY node on an Xray server ≥ v26.7.11 with `minClientVer`
  unset works (before the fix — a switch to the dest site). ✅ 2026-09-13, the
  [SPEC 083 §2](../083-REALITY_KEY_SHARE/SPEC.md) stand.

## 5. Boundaries

- The server side of REALITY (`common/tls/reality_server.go`) is out of scope:
  the fork is client-focused, the cutoff lives on the server and we do not
  control its settings.
- The field does not change the default: the default follows Xray's default
  threshold, the field is for a server whose operator chose other bounds.
- No automatic fallback between versions (§1.5).
- We do not substitute the real version of the fork here: the field is compared
  with somebody else's threshold as a number, and does not identify our build.
  The match with the Xray version is a property of the protocol, not a forgery of
  identity.
- There is no reverse check (client → server version) in REALITY: there are no
  `ServerVer`/`MinServerVer` fields in `XTLS/REALITY`, the declared `26.3.27`
  breaks nothing in the other direction.

## 6. Removal condition

Upstream sing-box itself raises the constant in `common/tls/reality_client.go`
to the Xray threshold or above — then the default part of the patch is removed.
The field stays while upstream has no equivalent option.

Check on every upstream merge: the file is upstream's and changes often
(`kTLS`, `ECH`, `TLS spoof` — all by 世界), so both a conflict and a silent
rollback of the edit by a counter change are likely. A second risk: the
threshold on the Xray side may rise again, and then a new bump of the three bytes
will be needed — it is not tracked automatically, the signal will be complaints
of the form "the REALITY node does not work, there is no error".
