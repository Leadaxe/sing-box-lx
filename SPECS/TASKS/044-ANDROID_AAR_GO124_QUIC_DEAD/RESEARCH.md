# 044 — RESEARCH: the defect's boundaries and upstream practice

> 🌐 Русская версия: **[RESEARCH.ru.md](RESEARCH.ru.md)**.

A supplement to [SPEC.md](SPEC.md): what could be established about the mechanism and why nobody
but us stepped on this mine. The chronology of the cut — the session of 2026-08-02.

## 1. The threshold is exactly Go 1.25.0 GA

A bisect of toolchains on one source/machine/NDK/device (CPH2411, the complaint's
personal hy2 server):

| AAR toolchain | Result |
|---|---|
| go1.24.7 | ❌ −1 (context deadline) ×3 |
| **go1.25.0** | ✅ 138/178 ms |
| go1.25.5 | ✅ 124/208/159 ms |
| go1.26.5 | ✅ 140/155/180 ms |

That is, the defect is already closed in **1.25.0 GA** (not in a line patch) — the search should be among
the changes of the 1.24→1.25 minor.

## 2. What is known about the mechanism

The manifestation requires all of the following at once: (a) a vendor android kernel (MTK Dimensity
900 / Android 15; the emulator's generic kernel does NOT reproduce it with the same AAR),
(b) the socket is protected by `VpnService.protect` (a bare process without a VPN on the same
device works), (c) the quic-go UDP path (TCP protocols and wireguard-go UDP
with the same protect are alive). The quic-go offload mechanisms are ruled out by a direct
experiment: `QUIC_GO_DISABLE_GSO/ECN` (each alone and both) on a go1.24 build do not
heal it. The trail is worth looking for in the changes of `internal/poll`/`net`/runtime around
sendmsg/recvmsg and socket options between 1.24 and 1.25 — the Go 1.25 release notes
([go.dev/doc/go1.25](https://go.dev/doc/go1.25)) name no explicit candidate.

We did not go down to the stdlib commit: the binary verdict "1.25 heals" was given by the fix, and
a golang bisect (~8–10 AAR builds of ~15 min each on a warmed-up
emulator+CPH2411 stand) did not pay off on the night of the fix. If it is needed — the procedure
is trivial: `golang.org/dl/goX` → `build_libbox -platform android/arm64` →
`install -r` → Debug API `/action/urltest`.

## 3. Upstream practice: go1.24 builds of the modern core did not exist

The `upstream/testing` `.github/workflows/build.yml` hard-pins the toolchain
(`go-version: 1.25.12`, separate jobs `^1.25.3`/`^1.25.4`) and routinely tracks
patches ("Update Go to 1.25.8/9/10/12"); their `go.mod` `go 1.24.7` is only the language
minimum, NOT the toolchain choice. So the official SFA/AAR and all derived clients
(v2raytun etc.) have always been on go1.25+ — the defect was not met in the field.
Our lx jobs, written with `go-version-file: go.mod`, unintentionally diverged from this
practice — go-version-file quietly rolled the toolchain back to 1.24.7. The conclusion is in SPEC §3:
the AAR jobs pin the minor explicitly, like upstream.

## 4. Consequence for the emulator stand

The stand rule: for bugs of the class "syscall × vendor kernel" the emulator gives
a falsely green result. A device run of the AAR is mandatory also when raising the minor
of the pin (see SPEC §3).
