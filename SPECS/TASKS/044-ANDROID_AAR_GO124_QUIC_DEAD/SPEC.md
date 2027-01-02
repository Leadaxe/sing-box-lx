# SPEC: 044 — ANDROID_AAR_GO124_QUIC_DEAD

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [BUILD_CI_CD](../../FEATURES/001-BUILD_CI_CD/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — the AAR build environment, not the fork's code |
| Status | D (done) — the root isolated on hardware, the fix device-verified; released in `v1.14.0-lx.19`+ |
| Complaint | 4pda, 2026-08-01: "hysteria2 does not work in LxBox v2.19.0", the personal server is alive in v2raytun/v2rayng on the same phone/provider |

All quic-go outbounds (hysteria2, tuic, masque-h3) do not work on some vendor Android kernels if the AAR is built with a Go 1.24.x toolchain (as CI did via `go-version-file: go.mod`): every dial inside the VPN process hangs until `context deadline exceeded`. The same source built with Go 1.25.x works on the same device. The fix is an explicit pin `go-version: '1.25.x'` in all three AAR jobs (`lx-release.yml` `build_android`, `lx-build.yml` `android-aar`, `lx-ci.yml` `android`); since [SPEC 049](../049-GO_TOOLCHAIN_PIN_FILE/SPEC.md) the version is read from `go.version`.

---

## 1. The symptom and the reproduction matrix

The symptom on the device (OnePlus Nord CE 2 / CPH2411, MTK Dimensity 900, Android 15, ColorOS): in LxBox all Hysteria nodes and MASQUE h3 are `-1` in the ping test, the connections do not come up; TCP protocols (VLESS/Trojan/gRPC/XHTTP), WARP AWG (wireguard-go UDP) and MASQUE h2 are alive. In the core logs only `open connection … context deadline exceeded`, not a single network error.

The matrix (the reporter's personal hy2 server, 2026-08-02):

| Stand | Build | hy2 |
|---|---|---|
| macOS desktop core (HEAD and v1.14.0-lx.17-rc.5), go1.25.5 | CLI | ✅ |
| Emulator API 34 (generic kernel), a bare android binary go1.25.5 | CLI | ✅ |
| Emulator, LxBox v2.19.0 release (AAR lx.17-rc.5 from CI) | AAR go1.24 | ✅ (!) |
| Emulator, LxBox 2.19.1-dev.9 (AAR lx.19-rc.1 from CI) | AAR go1.24 | ✅ (!) |
| CPH2411, LxBox dev.9 (AAR lx.19-rc.1 from CI) | AAR go1.24 | ❌ −1 ×3 |
| CPH2411, a bare android core binary, VPN off | go1.25.5 | ✅ 0.37s |
| CPH2411, LxBox + AAR built locally | go1.25.5 | ✅ 124–208ms ×7 |
| CPH2411, LxBox + AAR built locally, the same source/NDK/machine | go1.24.7 | ❌ −1 ×3 |

The last two rows show the cause: they differ only in the Go toolchain version. The emulator with a generic kernel shows the defect on no build — a vendor kernel is needed.

## 2. What was ruled out

- **Config/client**: the LxBox pipeline emits the hy2 outbound byte for byte like the working manual config; a minimal config (tun + one hy2, no rules) is dead the same way; a socks inbound in the same VPN process is dead the same way (tun/gvisor are out of the path).
- **Network/operator**: a second channel is alive in parallel (cellular off — no change), a bare binary from the same phone on the same Wi-Fi works.
- **UDP GSO / ECN** (the main initial suspects by analogy with [SPEC 010](../010-WG_ENDPOINT_GRO_SPLIT_BRAIN/SPEC.md)): on the reproducing go1.24 build the diagnostic knobs (see §4) `QUIC_GO_DISABLE_GSO` / `QUIC_GO_DISABLE_ECN` — each alone and both at once — do not help. The quic-go offload paths are ruled out.
- **badtls/badlinkname**: the constraint `go1.25 && badlinkname` — on go1.24 badtls is a stub anyway; the active badtls (go1.25) matches the *working* build.
- **The source**: between the release tag and HEAD there are only docs/CI commits; the local AARs were built from an identical tree.

## 3. The root and the fix

The root is the interaction of the Go 1.24 stdlib/runtime with the vendor kernel in the VPN process (a protected UDP socket). The specific stdlib change was not found: the comparison of the toolchains is unambiguous, Go 1.25 removes the defect. It can be found by a bisect over go1.24.x→1.25.0 on the stand from §5.

The fix: in all build jobs an explicit `go-version: '1.25.x'` instead of `go-version-file: go.mod` (go.mod then had `go 1.24.x` for parity with upstream — because of that go-version-file silently rolled the toolchain back). The defect's threshold is ">= 1.25"; device-verified are go1.25.5 (124/208/159 ms) and go1.26.5 (140/155/180 ms). Initially the AAR was pinned to `1.26.x` (the latest stable); on 2026-08-02 by the owner's decision the whole CI was unified on `1.25.x` — the line that upstream ships in all its release jobs (at the time of writing 1.25.12; their build_darwin/build_windows — `^1.25.3`/`^1.25.4`), i.e. the only massively field-tested toolchain: 1.24 is below the defect's threshold (and makes badtls a stub), 1.26 was not field-tested at that time. At the same time the desktop/CLI/lint jobs were moved to the pin too (`lx-release.yml` ×3, `lx-build.yml` ×3, `lx-ci.yml` ×4); the Win7 job is untouched — it has its own patched MetaCubeX toolchain based on `release-branch.go1.25`. Since [SPEC 049](../049-GO_TOOLCHAIN_PIN_FILE/SPEC.md) our workflows carry no literal: the version is set by `go.version` (currently `go1.27.5`). A rule for the future: raise the minor in the pin only after an AAR run on a real device (the emulator does not show a defect of this class).

## 4. Diagnostic knobs (stay in the core)

`experimental/libbox/quic_env_knobs_lx.go` — static exports `SetQuicGSODisabled(bool)` / `SetQuicECNDisabled(bool)` (a Go-side `os.Setenv` of quic-go's native knobs; read on every new socket → applied on the next reconnect, no process restart needed). The consumer is the LxBox Debug API `POST /action/quic-knobs?gso=on|off&ecn=on|off` (LxBox task §341). With them the GSO/ECN branch was checked in two HTTP calls without rebuilds; they are kept for future field diagnoses of the offload class.

## 5. Verification

The final build (AAR go1.25.5 + knobs, LxBox dev.10) on CPH2411: the reporter's hy2 node 124/208/159 ms in three runs in a row, Chrome goes through the tunnel. No regressions on the other nodes (TCP/AWG/MASQUE h2 are alive). The repro stand: the LxBox Debug API (`/action/urltest` + `/state`) + `adb forward`; the full scenario is in the LxBox task diary §341.

## NB

- The dead hy2 nodes of the subscription (11 of them) and MASQUE h3 do not come alive with this fix: they have their own causes. The check after the fix confirmed it — the personal server is alive, the subscription's hy2 are not.
- `badlinkname` links on go1.25 (the badtls constraint is `go1.25 && badlinkname`).
