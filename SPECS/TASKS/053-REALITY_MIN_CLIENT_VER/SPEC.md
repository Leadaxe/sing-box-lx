# SPEC: 053 — REALITY_MIN_CLIENT_VER

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [REALITY](../../FEATURES/017-REALITY/FEATURE.md) · a hotfix in [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a stale upstream constant, still alive in upstream at the time of the fix |
| Status | D (done) — the fix is in releases since v1.14.0-lx.22-rc.1; a field run of 2026-09-13 on the stand of [SPEC 083 §2](../083-REALITY_KEY_SHARE/HISTORY.md#task-083): Xray v26.7.11 with `minClientVer` unset — works, a control build with `1.8.1` — `hs.c.conn == conn: false` |

An Xray server since v26.7.11 by default requires a client of version ≥ 26.3.27.
The upstream sing-box declares in the REALITY handshake the version `1.8.1`
hard-coded since 2023 and therefore is **silently** dropped — without an error,
by a switch to the decoy site. The fix is to declare exactly the required
minimum `26.3.27`.

Build tag: none (the change is unconditional, inside `with_utls`). Scope:
**client-only**.

---

## 1. Problem

REALITY carries the client version in the first three bytes of the ClientHello
`SessionId`. The upstream sing-box writes a constant there:

```go
hello.SessionId[0] = 1
hello.SessionId[1] = 8
hello.SessionId[2] = 1
```

This is the version of sing-box 1.8.1, hard-coded in
[common/tls/reality_client.go](../../../common/tls/reality_client.go) by the
commit `fe053e26b` (December 2023) and not updated since: the file is entirely
upstream, there is not one lx edit in its history.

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
as a prerelease, so the operators of updated servers get the cutoff **without
any action of their own**.

Before the commit, an unset `minClientVer` left `config.MinClientVer == nil`, and
the very first clause of the comparison made the check vacuously true — that is,
there was no check at all.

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

Two consequences that matter to us:

- the comparison is **`>=`**, not a strict `>`: a client that declares exactly
  `26.3.27` passes. There is no reason to declare more than required;
- our `1.8.1` = 67585 against the threshold 1704731 — a miss with a huge margin.

### 1.3 Why the symptom does not look like a refusal

The version is one of four AND conditions, and their only effect is the
assignment `hs.c.conn = conn`. When any condition fails, the server does not
close the connection but transparently proxies it to `config.Dest` — the real
decoy site with its real certificate. This is done on purpose, so that a prober
cannot tell a REALITY server by the shape of a refusal.

Hence the shape of the complaint: the handshake "succeeds", there is no error,
but the traffic goes to somebody else's site. On the client this is visible only
as `uConn.Verified == false` (in upstream's terms — "received real certificate
(potential MITM or redirection)"), and is indistinguishable from a wrong
shortId, a drifted clock or a foreign public key.

### 1.4 Blast radius

All REALITY clients of the fork without exception: `SessionId[0..2]` is written
in one place (`common/tls/reality_client.go`), shared by all protocols over
REALITY (VLESS, trojan, vmess, XHTTP-over-REALITY). The external condition is an
Xray server ≥ v26.7.11 with `minClientVer` unset. All clients of the ecosystem
are affected equally: mihomo closed this with the same edit
(`wiktorbgu/mihomo-mikrotik@d8231b3`, a sed over the same three lines).

## 2. Evidence

- A line-cited server contract: `XTLS/REALITY/tls.go` (`Value()` + the four
  conditions), `Xray-core/infra/conf/transport_security.go` (the default from
  `af7eb68`).
- The default is present in the tag `v26.7.11` and absent in the previous
  `v26.6.27`.
- Our declared `1.8.1` — by a direct read of the file; the file history confirms
  that the constant is upstream's and has not been updated since 2023.
- The field run — 2026-09-13, the SPEC 083 §2 stand (Xray v26.7.11 and v26.7.28
  on loopback): with `26.3.27` — HTTP 204 on all fingerprints; a control build
  with `1.8.1` — in the server log `hs.c.ClientVer: [1 8 1]`,
  `hs.c.conn == conn: false`, on the client `reality verification failed`.

## 3. Requirements

- The REALITY client declares the version `26, 3, 27` — exactly the threshold,
  not higher.
- The change is unconditional: we do not introduce a separate knob into the
  config (see Boundaries).
- Compatibility with old servers is kept: they either do not check the version
  at all (`minClientVer` is unset → nil), or check against a threshold lower than
  ours.
- A minimal diff: three constants + a `// lx:` marker with the reason and a link
  to the upstream commit, so the edit is not lost on a merge.

## 4. Acceptance criteria

- The build `go build -tags with_utls ./common/tls/` is green.
- `grep` for `SessionId\[0\]` gives exactly one place — the edit did not spread
  across the tree.
- Field: a VLESS+REALITY node on an Xray server ≥ v26.7.11 with `minClientVer`
  unset works (before the fix — a switch to the dest site). ✅ 2026-09-13, the
  SPEC 083 §2 stand.

## 5. Boundaries

- The server side of REALITY (`common/tls/reality_server.go`) is out of scope:
  the fork is client-focused, the cutoff lives on the server and we do not
  control its settings.
- We do not introduce a knob into the config (the declared version): the value is
  dictated by somebody else's threshold, not by a user's choice, and has no
  meaningful alternatives.
- We do not substitute the real version of the fork here: the field is compared
  with somebody else's threshold as a number, and does not identify our build.
  The match with the Xray version is a property of the protocol, not a forgery of
  identity.
- There is no reverse check (client → server version) in REALITY: there are no
  `ServerVer`/`MinServerVer` fields in `XTLS/REALITY`, the declared `26.3.27`
  breaks nothing in the other direction.

## 6. Removal condition

Upstream sing-box itself raises the constant in `common/tls/reality_client.go`
(or starts taking it from the build version) — then our patch is removed.

**Check on every upstream merge**: the file is upstream's and is actively touched
(`kTLS`, `ECH`, `TLS spoof` — all by 世界), so a conflict is likely, and a silent
rollback of the edit by a counter change is even more so. An additional risk: the
threshold on the Xray side may rise again, and then a new bump of the three bytes
will be needed — it is not tracked automatically, the signal will be complaints
of the form "the REALITY node does not work, there is no error".
