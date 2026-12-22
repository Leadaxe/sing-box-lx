# Reference cores: where to look for a wire-protocol answer

> 🌐 Русская версия: **[lx-reference-cores.ru.md](lx-reference-cores.ru.md)**.

When a node works in another app and not in ours, look for the answer in the
source of Xray and of the neighbouring clients: Xray defines the protocols, and
the clients have already solved the same problem. This page lists which project
answers which question, where each one keeps the code we need, and how to check
its current version.

> ⚠️ A clone kept next to the tree goes stale silently, and a conclusion drawn
> from it rests on code the project no longer contains. Clone for the
> investigation and delete the clone afterwards.

## Xray defines the protocols

### Xray-core — the normative source

<https://github.com/XTLS/Xray-core>

Xray-core defines the contract for XHTTP, VLESS and REALITY. When our behaviour
disagrees with it, the fix goes into our code.

| What | Where |
|------|-------|
| XHTTP (`splithttp`) — modes, padding, path normalization | `transport/internet/splithttp/` |
| Client side: mode selection, request shaping | `.../dialer.go`, `.../client.go` |
| Server-side routing — what explains the rejections we get | `.../hub.go` |
| Shared fields and their normalization | `.../config.go` |
| VLESS encryption (`encryption`) | `proxy/vless/encryption/` |

Check against a release tag, not `main`: the format has changed after merges
(padding moved to `probability-from-to` in `v25.8.31`).

### Project X — field documentation

<https://xtls.github.io/config/> · [VLESS outbound](https://xtls.github.io/en/config/outbounds/vless.html)

The documentation says which values are allowed and what each segment of a spec
string means.

## Neighbouring clients serve as cross-checks

Clients written on sing-box share our interfaces, so their code ports with few
changes. Their licence is the same, GPL-3.0 from the shared upstream, so
borrowing needs no relicensing.

### starifly/sing-box — the NekoBox+ core

<https://github.com/starifly/sing-box>

The core implements the Xray features on the sing-box code base. The
`mlkem768x25519plus` layer of our VLESS `encryption` came from here.

The commit to read is pinned by the app, not by the core itself:

```bash
git clone --depth 1 https://github.com/starifly/NekoBoxForAndroid
cat NekoBoxForAndroid/buildScript/lib/core/get_source_env.sh
# COMMIT_SING_BOX="…"  ← clone the core at this commit
```

| What | Where |
|------|-------|
| VLESS `encryption` (client and server) | `protocol/vless/encryption/` |
| Spec-string parsing, the seam into dialing | `protocol/vless/outbound.go` |
| XHTTP with XMUX — a second reference for ours | `transport/v2rayxhttp/` |

### shtorm-7/sing-box-extended

<https://github.com/shtorm-7/sing-box-extended>

A second independent implementation of the same transports; our XMUX pool is
ported from it. When shtorm-7 and NekoBox do the same thing and we do another,
look for the error on our side first.

### mihomo — format cross-check

<https://wiki.metacubex.one/en/config/proxies/vless/>

A different codebase, so no code ports across, but its documentation confirms
the format independently of Xray.

## Another client's configuration answers faster than code

When a node works in a different app and stays silent in ours, look at its
configuration there before comparing core behaviour. In the
[VLESS Encryption](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/032-VLESS_ENCRYPTION_MLKEM768/SPEC.md)
investigation that is where the cause was found.

NekoBox+ keeps its nodes in SQLite, readable under root:

```bash
adb shell "ps -A -o NAME | grep nb4a"        # package: com.nb4a.plus
adb shell "su -c 'cat /data/data/com.nb4a.plus/databases/sager_net.db'" > sager.db
```

Table `proxy_entities`: the `*Bean` fields carry the node configuration, `ping`
and `status` hold the last check, and `error` holds the reason for failure in
that client's own words. Start with `error`: it can name a cause that our log
does not show.

> ⚠️ The dump contains real keys, passwords and server addresses. Delete it right
> after the investigation.

## Comparisons rest on facts and release tags

1. **Capture the fact first, reason second.** The wire, the configuration, a
   dump — each is cheaper than one build iteration. The "hangs with no error"
   symptom looks identical for a bug of ours, a missing feature, and a dead
   server.
2. **Another client on the same device is the control measurement.** It brings
   the node up and we don't → the problem is ours. Both stay silent → the
   problem is outside the core. Measure only where the symptom reproduces: a
   laptop behind an unrelated VPN takes another path.
3. **Compare against a release tag**, not a development branch.
4. **When borrowing code, check the licence and record the origin** in the file
   header (see `protocol/vless/encryption/`).

Two investigations done this way: [XHTTP `stream-one` path prefix](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/043-XHTTP_STREAM_ONE_PATH_PREFIX/SPEC.md)
(path normalization found by comparing against both neighbours),
[VLESS Encryption client](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/032-VLESS_ENCRYPTION_MLKEM768/SPEC.md)
(the cause found in another client's database dump, the fix ported from the same
place).
