# SPEC: 045 — TLS_DISABLED_NIL_DIALER_CRASH

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — an upstream regression, alive in upstream `testing` at the time of the fix |
| Status | C (complete) — the root proven by a crash dump from the device + red/green units; shipped in `v1.14.0-lx.19-rc.3`. **The patch was removed by sync [166](../051-UPSTREAM_MERGES/HISTORY.md#sync-166) (2026-11-26):** upstream `ef408a1e1` brings the same nil gate, `trojan/outbound.go` and the gate in `vless/outbound.go` are upstream's |

A Trojan or VLESS node with `"tls": {"enabled": false}` brings down the **whole core process**
with a nil-pointer panic on the very first dial (including a URL test). The fix is not to create the
TLS dialer when TLS is off: the plain-TCP path exists right next to it anyway.

Build tag: none (the fix is unconditional, the behaviour = what upstream intended). Scope: **client-only**.

---

## 1. Problem

The complaint (4PDA, 2026-08-02): a crash on a URL test. The crash bundle from the device
(core `1.14.0-lx.18`):

```
panic: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation code=0x1 addr=0x28 ...]

sing/common/tls.ClientHandshake(..., {0x0, 0x0})        ← config = nil
sing-box/common/tls.(*defaultDialer).dialContext(...)
sing-box/protocol/trojan.(*trojanDialer).DialContext(...)
sing-box/common/urltest.urlTest(...)
```

The destination port in the dialContext frame (`0xa1b1` = 41393) pointed to the only
node of the config with a non-empty tls block and `enabled: false` — a plain trojan from a public
subscription. Such a node is a legal config: the core accepts trojan without TLS
(`check` is green), the node looks alive until the first dial.

### 1.1 Root: an upstream regression in the ECH commit

The upstream commit `1f0308054` "Add support for ech retry configs" rebuilt the
dial with TLS:

- **was:** a plain dial, then `if h.tlsConfig != nil { ClientHandshake(...) }` —
  a nil config legally meant "no TLS";
- **became:** in the constructor, under the gate `options.TLS != nil`, a
  `tlsDialer = tls.NewDialer(dialer, tlsConfig)` is created, and the dial chooses the branch by
  `h.tlsDialer != nil`.

At the same time `tls.NewClientWithOptions` for `enabled: false` returns `(nil, nil)` —
a contract that other callers rely on. The result: a live dialer with a nil config
inside → `aTLS.ClientHandshake(ctx, conn, nil)` → SIGSEGV. The panic is born in a
core goroutine (the gRPC handler of the URL test) — the whole process dies, the VPN goes down.

### 1.2 The affected area

| Protocol | The gate when creating the dialer | Vulnerable |
|---|---|---|
| trojan | `options.TLS != nil` — without checking the config | **yes** |
| vless | `options.TLS != nil` — without checking the config | **yes** |
| vmess | `if outbound.tlsConfig != nil` | no |
| anytls | `tls.enabled` is required (`ErrTLSRequired`) | no |

The firing condition: the TCP connect to the server **succeeded** (the panic is at the
handshake stage). Hence the complaint's field pattern: a mine node lies in a subscription for months
unnoticed, while the TSPU drops its TCP, and goes off when the path suddenly becomes passable —
for the complaint's author LxBox worked bypassing the tunnel of another VPN client, and the connect
to the node got through.

## 2. Evidence

- The crash dump from the device: a nil config as the third argument of `ClientHandshake`,
  the frame's port = the port of the only `enabled:false` node of the config.
- Red/green units: on the code before the fix `TestNewOutboundTLSDisabledNoDialer`
  fails in both packages (trojan, vless), after the fix — green.

## 3. Requirements

- `"tls": {"enabled": false}` (and the absence of a tls block) for trojan/vless give
  a plain-TCP dial — as before the upstream ECH commit, without a panic.
- `"tls": {"enabled": true}` keeps giving a TLS dialer (we do not touch upstream's
  ECH retry path).
- A minimal diff: the same gate that upstream itself keeps in vmess.

## 4. Acceptance criteria

- Units: `tlsDialer == nil` with TLS off, `!= nil` with TLS on — both packages.
- `sing-box check` accepts a config with plain-trojan/plain-vless nodes.
- A URL test of the node `65.109.219.124:41393` from the complaint does not bring down the process (field, after the AAR).

## 5. Boundaries

- The server side (inbound) is outside the fork's scope — not touched.
- We do not change the contract `NewClientWithOptions → (nil, nil)`: other callers rely on it.
- The transport path (`v2ray.NewClientTransport` with a nil tlsConfig) is correct and was not changed.
