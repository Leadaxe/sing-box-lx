# SPEC: 230 — SMALL_DEFECTS

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — six small defects: one of upstream (§4), the rest ours |
| Status | I (implemented) — in the branches of both lines, in no release yet. Every fix has a test that fails without it; not checked on live networks and devices ([HISTORY.md](HISTORY.md)) |
| Build tag | none; the sleep of nodes in §1 is a part of `with_lx_idle_suspend`, `lxd` in §5 of `with_lxd` |
| Related | [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (the sleep of WireGuard), [062](../062-MASQUE_CONFIG_SCHEMA/SPEC.md) (the `tls` block of masque), [163](../163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.md) (`tls.fragment`) |

## 1. A node selected for UDP alone fell asleep as unused

The 1.14 line, builds with the sleep of nodes (Android).

A `urltest` group in the `fastest` mode selects the node for UDP apart from the node for TCP. The sleep counted only the TCP one as used, so a WireGuard node selected for UDP alone fell asleep on the short threshold `lx.wg.idle.suspend`.

The rule: both selected nodes are in the active routing tree. On 1.15 it was so before.

## 2. `disable_sni` with a MASQUE server of one's own

The 1.14 line, a `masque` node with `profile: standard`.

With `tls.disable_sni` and without `tls.insecure` the node never connected: the TLS library takes the name to check from the SNI and refused to start without one.

The rule: the ClientHello goes out without a name, and the certificate is checked in full: the chain and the name from `tls.server_name`, or else from `server`. An IP address in `server` is compared with the addresses in the certificate.

## 3. `tls.certificate` with a MASQUE server of one's own

The 1.14 line, a `masque` node.

1. On `profile: standard` the keys `tls.certificate` and `tls.certificate_path` did nothing, and a server with its own certificate was refused. Now the server is checked against them instead of the system store, as on the other nodes.
2. A config with an unusable value loads as before: a `WARN` in the log, and the server is checked against the system store.
3. On `profile: cloudflare` the server is checked by `public_key`. These keys are ignored there, now with a `WARN`.
4. The other `tls` keys that the node does not apply are named in one `WARN` at load; the load itself does not change. `client_certificate`, `client_key` and their `_path` forms never act. `certificate_public_key_sha256`, `min_version`, `max_version`, `cipher_suites`, `curve_preferences`, `handshake_timeout` and `spoof` do not act on HTTP/3, which means on `standard` with any `vhttp`. The text of the line is in [062 §4](../062-MASQUE_CONFIG_SCHEMA/SPEC.md).

## 4. The ClientHello cut at the start of the name

Both lines, code of upstream: `tls.fragment`, `tls.record_fragment` and the methods `fragment` and `record_fragment` of the `lx.sniff_guard` block.

The place of the cut was random inside the first label of the name, its start included. A cut at the start sent the whole name in the second chunk. For `www.example.com` it was one case in three, for `a.example.com` and `x.com` every one.

The rule:

1. The cut lies inside the first label of two letters or more, and its start is not taken. The other places are equally likely, as before.
2. One-letter labels are passed over: `a.example.com` is cut inside `example`, `x.com` inside `com`.
3. A name of one-letter labels only is cut after its first letter. A name of a single letter has no place for a cut.
4. On 1.14 a name with an empty label (`.example.com`) or a trailing dot no longer brings the core down: the choice of the place panicked. A program whose traffic goes through a rule with `tls_fragment` can send such a name.

On 1.15 the `disorder` method cuts in another way and is not touched.

## 5. Refusals of `lxd` on Linux

Both lines. On Linux the refusals of `--service=copy`, `--service=status`, `--exec-dir` and `--keep-copy` called them macOS-only, although Windows has them too. Now both platforms are named. The refusals on platforms without a service installer are corrected in the same way.

## 6. The download size in the OpenWrt uninstaller

Both lines. The question about removing the binary promised a download of about 21 MB, while the arm64 archive is 28.6 MB. The size depends on the platform and the version, so the question no longer names it.

## Code

- §1: `ActiveTags` in `protocol/group/urltest_balance_lx.go`. Guard `TestURLTestUDPNodeIsReachable_LX` in `lx-test/startclose`, on both lines.
- §2, §3: `protocol/masque/server_certificate_lx.go` and its calls in `NewOutbound`. Guards `TestLxStandardServerCertificate`, `TestLxStandardDisableSNI`, `TestLxServerCertificateNotApplied`, `TestLxIgnoredTLSKeysNamed`. 1.15 has no `masque` node.
- §4: `common/tlsfragment/split_lx.go`, insertions `// lx: SPEC 230` in `conn.go`. Guards `TestLxSplitInsideServerName` and `TestLxSplitOddServerName`.
- §5: `lxd/service_linux.go`, `lxd/service_stub.go`. Guard `TestRefusalsNameBothPlatforms`.
- §6: `scripts-lx/openwrt/lxd-openwrt-uninstall.sh` and its Russian copy.

Only §4 has a removal condition: upstream itself does not cut the name at its start, and `TestLxSplitInsideServerName` passes without `splitOffsetLx`.
