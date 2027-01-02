# Who uses sing-box-lx

> 🌐 Русская версия: **[consumers.ru.md](consumers.ru.md)**.

Projects that ship, embed or build on [sing-box-lx](https://github.com/Leadaxe/sing-box-lx), a client core based on sing-box with XHTTP, AmneziaWG, MASQUE / Cloudflare WARP, VLESS encryption, TrustTunnel, the `lxd` daemon and observability.

Authors of clients: [moving a client from 1.14 to 1.15](#moving-a-client-from-114-to-115), [what changed between the 1.15 pre-releases](#what-changed-between-the-115-pre-releases).

## Contents

- [First-party consumers](#first-party-consumers)
- [Projects built on sing-box-lx](#projects-built-on-sing-box-lx)
  - [Clients and apps](#clients-and-apps)
  - [Router scripts](#router-scripts)
  - [Tools and compatible implementations](#tools-and-compatible-implementations)
- [Moving a client from 1.14 to 1.15](#moving-a-client-from-114-to-115)
  - [The config does not load](#the-config-does-not-load)
  - [The config loads and works differently](#the-config-loads-and-works-differently)
  - [The API and the AAR](#the-api-and-the-aar)
  - [Building the core](#building-the-core)
- [What changed between the 1.15 pre-releases](#what-changed-between-the-115-pre-releases)
  - [`v1.15.0-lx.1-rc.19` after rc.18](#v1150-lx1-rc19-after-rc18)
  - [`v1.15.0-lx.1-rc.18` after rc.17](#v1150-lx1-rc18-after-rc17)
  - [`v1.15.0-lx.1-rc.15` after rc.14](#v1150-lx1-rc15-after-rc14)
  - [`v1.15.0-lx.1-rc.14` after rc.13](#v1150-lx1-rc14-after-rc13)
  - [`v1.15.0-lx.1-rc.13` after rc.12](#v1150-lx1-rc13-after-rc12)
  - [`v1.15.0-lx.1-rc.12` after rc.11](#v1150-lx1-rc12-after-rc11)
  - [`v1.15.0-lx.1-rc.11` after rc.10](#v1150-lx1-rc11-after-rc10)
  - [`v1.15.0-lx.1-rc.10` after rc.9](#v1150-lx1-rc10-after-rc9)

## First-party consumers

| Consumer | Platform | What it takes from here |
|---|---|---|
| [singbox-launcher](https://github.com/Leadaxe/singbox-launcher) | desktop | the `sing-box` binary (bundled as `bin/sing-box`), optionally the `lxd` daemon |
| [LxBox](https://github.com/Leadaxe/LxBox) | Android | `libbox.aar` and the `CommandClient` extensions |
| [OpenWrt installer scripts](../scripts-lx/openwrt/README.md) | routers | the static `linux-*` binary, run as `lxd` |

## Projects built on sing-box-lx

Independent projects that ship, embed or build on this core. They are not maintained here; the list reflects their public repositories as of 2026-12-26.

### Clients and apps

| Project | What it is | How it uses sing-box-lx |
|---|---|---|
| [KeenProxy](https://github.com/ordo-systems/keen-proxy) | selective routing with a web panel for Keenetic / Netcraze (Entware) and OpenWrt routers | embeds the core as a Go module: `replace github.com/sagernet/sing-box => github.com/Leadaxe/sing-box-lx` pinned to a release tag, with the sing-tun, gVisor and uTLS forks |
| [Tunor](https://github.com/Vexorter42/Tunor) | GUI for Windows, macOS, Linux and Android with AmneziaWG 1.0–3.x | downloads the release binaries and the Android `libbox` from this repository's releases |
| [NyameBox](https://github.com/qr243vbi/nekobox) (the original NekoBox, rebranded) | cross-platform Qt desktop client | its core, [qr243vbi/sing-box](https://github.com/qr243vbi/sing-box), is a fork of sing-box-lx prepared for NekoBox 6; the TrustTunnel outbound here started from that project's request |
| [Hiddify](https://github.com/hiddify/hiddify-app) | multi-platform client with its own sing-box fork | the [credits](https://github.com/hiddify/hiddify-sing-box/blob/v5/README.md?plain=1#L154-L157) of its core fork [hiddify-sing-box](https://github.com/hiddify/hiddify-sing-box) name sing-box-lx as the source of many fixes and specs, the AmneziaWG 3.x masquerade, the DNS group modes, URL test penalties and failover, the sticky pool, REALITY `key_share` and MASQUE `vhttp`, and [utls-lx](https://github.com/Leadaxe/utls-lx) as the source of the Firefox 148 and Safari 26.3 fingerprints; the [app README](https://github.com/hiddify/hiddify-app/blob/main/README.md?plain=1#L141) credits both, the [Hiddify core documentation](https://github.com/hiddify/hiddify.com/blob/main/docs/core/features/index.md) describes these features, and [ray2sing](https://github.com/hiddify/ray2sing) writes AmneziaWG values in the sing-box-lx form |
| [VPN Direct](https://github.com/TT450/vpn-direct-app) | native Apple client (iOS / macOS / tvOS) | its core is a thin fork that starts from sing-box-lx (XHTTP, AWG, MASQUE, VLESS encryption, idle suspend) |
| [CELERITY panel](https://github.com/ClickDevTech/CELERITY-panel) | self-hosted panel for Hysteria 2 and Xray VLESS servers | its node probes install and run sing-box-lx built with `with_xhttp`, the same core its clients run |
| [ZDT-D](https://github.com/GAME-OVER-op/ZDT-D) | censorship-bypass module for rooted Android | runs sing-box-lx as a separate component with its own API section, including the WARP / MASQUE account |
| [justray](https://github.com/luynrs/justray) | VPN client that lives in the terminal | embeds the core as a Go module through `replace`, pinned to a commit of the `lx` branch |
| [JiajiaBox](https://github.com/weilai090624-code/JiajiaBox) | Android client in the NekoBox line | its notices name sing-box-lx as the source of the VLESS Encryption client |
| [MCRF](https://github.com/vnenapravo7-source/mcrf) | Windows client with Android ports | ships its own build of sing-box-lx pinned to a release tag |
| [LAZEYKA / INCY](https://github.com/reb0oornalexey/LAZEYKA) | Electron desktop client | uses the core on Windows and macOS; on macOS installs the `lxd` daemon as a LaunchDaemon for TUN mode |
| [TarnVPN](https://github.com/Amesu-afk/TarnVPN) | Android client (VLESS / REALITY, XHTTP) | built on sing-box-lx from its own fork of the core |
| [sora](https://github.com/levvs-one/sora) | client for Windows, Linux and Android | pins a sing-box-lx release with its checksum |
| [VPNRouter](https://github.com/PavelLizunov/VPNRouter) | per-application split-tunnel router built with Avalonia | builds the core from a pinned sing-box-lx commit |
| [cloakwire](https://github.com/markwhite7881-cpu/cloakwire) | client for Windows, macOS and Android | bundles sing-box-lx next to Xray |
| [GhostBox](https://github.com/Krakva1337/GhostBox) | Flutter client | builds the Android `libbox` from a pinned sing-box-lx release |
| [vladossVPN](https://github.com/valdissor1990-ui/vladossVPN) | Android client (VLESS + XHTTP + REALITY) | pins a sing-box-lx release |
| [Brod](https://github.com/dqzaexxpess/brod) | free VPN client for Linux, Windows and Android that gathers free subscriptions and checks the nodes on the user's own network | embeds the core as a Go module through `replace` onto a fetched sing-box-lx source tree, with its own patches on top |
| [sing_box (QUSAD)](https://github.com/QUSAD-prod/sing_box) | Flutter plugin for sing-box on Android and iOS | offers sing-box-lx as a second core; links that need it fail on the standard core with a message that they require the sing-box-lx core |
| [ReTunl](https://github.com/QpenderFTP/ReTunl) | split tunnelling for Windows, macOS and Android (Rust, Tauri) | ships a pinned sing-box-lx release next to stock sing-box; in Auto mode starts it only when a server needs it, such as AmneziaWG values the stock core skips |
| [pinohub](https://github.com/3pino/pinohub) | Android app with a resident tailnet and AdGuard | builds its `libbox.aar` from a pinned sing-box-lx tag with its own patches |
| [forkbox](https://github.com/will4ka/forkbox) | VPN client for Linux: TUI, CLI and daemon with pluggable cores | installs sing-box-lx as one of its cores |
| [Veyral VPN](https://github.com/REDWINELINUX1/Dual-VPN-) | Android client | uses the sing-box-lx `libbox` binding pinned to a commit |
| [Winger](https://github.com/kollabpro2-byte/winger-macos) | macOS client (Kotlin / Compose) | runs sing-box-lx as a separate process |
| [MaterialVPN](https://github.com/Leogimp/MaterialVPN) | Android and Windows client (VLESS, Shadowsocks) | builds the Android `libbox` from a pinned sing-box-lx release and bundles the matching Windows binary; moved to it for XHTTP subscriptions |
| [Aurora VPN](https://github.com/JustRin/aurora-vpn) | Windows client with sing-box and Xray engines | recognises the sing-box-lx core by its `-lx` version and enables AmneziaWG servers only on it |
| [KVT](https://github.com/kostiashkaaa/KVT-client) | Windows client with split routing | bundles a pinned sing-box-lx release as a separate binary for AmneziaWG servers |
| [meshbox](https://github.com/Petrenko-Daniil/meshbox) | client and server engine of MeshVPN, pre-alpha | embeds pinned sing-box-lx sources with its own patch series on top |
| [Chameleon](https://github.com/Rabkaps/Chameleon) | client for Android and desktop (Compose Multiplatform) | its Android build takes `libbox` from a pinned sing-box-lx release and checks the SHA-256 |
| [NekoPro](https://github.com/MoonlitNeko/NekoProForAndroid) | Android client of the NekoBox line, based on OwnBox | builds its core from the sources of a pinned sing-box-lx tag; on the 1.15 line |
| [ZHub](https://github.com/othoryel/zhub) | Zapret 2, VPN and a Telegram proxy in one app for Windows and Linux | sing-box-lx is its VPN engine; the app downloads it from the releases of this repository |
| [FoxTunnel](https://github.com/Floorys/FoxTunnel) | Firefox extension with a local helper for Windows | the helper downloads a pinned sing-box-lx release, checks the SHA-256 and runs it |
| 3vpn ([Android](https://github.com/sobhan-oliaei/3vpn-android-app), [Windows](https://github.com/sobhan-oliaei/3vpn-windows-app)) | subscription clients with a Persian interface | ship their own reduced builds of sing-box-lx |
| [Arrow VPN](https://github.com/arrow-systems-org/arrow-vpn-windows) | Windows client for its own and third-party subscriptions | sing-box-lx is its engine |
| RedShift ([Android](https://github.com/mindwork73/Redshift), [Windows](https://github.com/mindwork73/Redshift-Desktop)) | clients of the RedPill Cloud service | run sing-box-lx inside the app process: through JNI on Android, as a Go module from a pinned tag on Windows |
| [Lampa Desktop](https://github.com/VerentiX/Lampa-Desktop) | Windows client of Lampa VPN | ships its own build of a pinned sing-box-lx tag with a patch on top |
| [Fetu](https://github.com/0xccbox/fetu) | VPN client for Android, Android TV, Windows, Linux and macOS | pins a sing-box-lx release and checks the SHA-256 |
| [Native](https://github.com/obuqwe/native-tunnel) | menu bar client for macOS (Swift) | builds its only core from the `lx` branch |
| [sing-box-win](https://github.com/cyannuk/sing-box-win) | tray client for Windows | embeds the core as a Go module through `replace` on a release tag, together with the sing-box-lx submodule forks |
| [NurVPN](https://github.com/javoxir5543/NurVPN) | Android client | ships its own rebuild of the sing-box-lx `libbox` |
| [Amnezia MT](https://github.com/Skeltx/Amnezia-MT) | Android client for AmneziaWG with several tunnels at once | its routing engine is its own `libbox` build from a pinned sing-box-lx tag |
| [Cyber6](https://github.com/6ixbidev/Cyber6-Android) | Android client for V2Ray, WireGuard and MASQUE | uses `libbox` built from a sing-box-lx tag as one of its cores |
| [LxPilot](https://github.com/chaospersei/lxpilot) | native macOS client made for sing-box-lx (SwiftUI) | downloads the core from the releases of this repository and checks it against `SHA256SUMS` |
| [Waarp](https://github.com/INNVoices/waarp) | per-app routing for Windows and Android | its Android `libbox` is its own build of a pinned sing-box-lx version |
| [OmniVPN](https://github.com/Betalgezia/OmniVPN) | Android client | uses `libbox` from a pinned sing-box-lx release |
| [Vector](https://github.com/dp0sk/Vector) | native Linux client with interchangeable engines | ships a pinned sing-box-lx release next to sing-box and Xray |

### Router scripts

| Project | What it is | How it uses sing-box-lx |
|---|---|---|
| [zirgozar](https://github.com/dreamboxone/zirgozar) | VPN center for OpenWrt | installs sing-box-lx as one of its cores; AmneziaWG and naive nodes run on it |
| [sing-box4asus](https://github.com/Dr4tez/sing-box4asus) | sing-box script for Asus routers on Merlin firmware | accepts sing-box-lx as a selectable core |
| [SKeen](https://github.com/jinndi/SKeen) | transparent proxy for Keenetic / Netcraze routers | its XHTTP example is built on sing-box-lx as the core |
| [mawg](https://github.com/MarkinAlexander/mawg) | WireGuard / AmneziaWG manager for Keenetic / Netcraze and OpenWrt | installs sing-box-lx from its panel as the engine for proxy nodes |
| [cheburnet](https://github.com/ph4n70m1984/cheburnet) | transparent proxy and routing daemon | offers sing-box-lx as a core in its installer and builds packages from a release tag |
| [singA](https://github.com/infinjest/singA) | transparent proxy gateway for OpenWrt with a web GUI | sing-box-lx is its core; the installer takes the latest release |
| [Forkop](https://github.com/ushan0v/forkop) | rule-based traffic routing for OpenWrt | its core, [sing-box-forkop](https://github.com/ushan0v/sing-box-forkop), takes [TrustTunnel](https://github.com/ushan0v/sing-box-forkop/commit/9bde9d40d), a part of the AmneziaWG work and a number of fixes from sing-box-lx and names it as the origin in its commit messages |
| [RouterBox](https://github.com/nekl3103/RouterBox) | OpenWrt client with a LuCI panel | sing-box-lx is its core |
| [xkeen-ik](https://github.com/icomium/xkeen-ik) | web panel for Keenetic that installs SKeen with sing-box-lx | downloads the sing-box-lx release for the router's architecture and checks its SHA-256 and `with_xhttp` |
| [Ruter v2](https://github.com/GennadyVyazmin/ruter-v2) | VPN gateway on Debian | downloads a pinned sing-box-lx archive and checks its SHA-256 |
| [Observatory / truba-proxy](https://github.com/wvoviiivovw/observatory) | network monitor and proxy orchestrator for OpenWrt | offers sing-box-lx (full and UPX builds) as one of its engines |
| [KVN Link](https://github.com/denash-git/KVNLink) | web panel for Keenetic routers with Entware | installs, configures and updates sing-box-lx as its core |

### Tools and compatible implementations

| Project | What it is | Relation to sing-box-lx |
|---|---|---|
| [sing-box](https://github.com/SagerNet/sing-box) | upstream, the main core | its fix for the lifetime of UDP sessions from the tailnet ([`810351fd0`](https://github.com/SagerNet/sing-box/commit/810351fd0367971bf7dbd90772ca860b32952d7e), 2026-12-15) repeats the technique sing-box-lx closed this with earlier ([`2631120a5`](https://github.com/Leadaxe/sing-box-lx/commit/2631120a54bfaf30148def01b18ae52ee007e174), 2026-12-10, release `v1.14.8-lx.53`): the connection is wrapped in the Tailscale endpoint itself; details — [UDP sessions from the tailnet](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.md) |
| [tachyon-core](https://github.com/Dushnilin/tachyon-core) | proxy core in Rust for OpenWrt routers | uses sing-box-lx as its reference implementation: its source names sing-box-lx as the reference client and ports XHTTP, XMUX and the AmneziaWG options from it, its tests run on sing-box-lx configs, and its benchmarks measure against a pinned sing-box-lx release |
| [cfwarp-converter](https://github.com/juerson/cfwarp-converter) | converts Cloudflare WARP WireGuard and MASQUE profiles for third-party cores | has a dedicated sing-box-lx output |
| [F-Droid](https://github.com/f-droid/fdroiddata) | app catalogue | builds LxBox from source with sing-box-lx as a source library |
| [GUI.for.Cores Plugin-Hub](https://github.com/GUI-for-Cores/Plugin-Hub) | plugin catalogue for GUI.for.SingBox | carries a plugin that installs, verifies and updates sing-box-lx from this repository's releases |
| [ALT Linux](https://github.com/altlinux/specs) | Linux distribution | its `sing-box` package in Sisyphus is built with the sing-box-lx features `with_xhttp` and `with_awg` |
| [ScarletDevil](https://github.com/Areral/ScarletDevil) | aggregator and validator of proxy node lists | its client guide points to [singbox-launcher](https://github.com/Leadaxe/singbox-launcher), the desktop client built on this core |
| [sing-box-ut](https://github.com/10ta/sing-box-ut) | sing-box build that adds split XHTTP upload and download and HTTP/3 congestion settings | builds from sing-box-lx files; a daily job tries the newest sing-box-lx commit and pins it |
| [podkop-engine](https://github.com/podkop-net/podkop-engine) | patches for compatibility between sing-box and xray-core | its XHTTP patch keeps the sing-box-lx option names and cites sing-box-lx fixes; its test matrix covers the sing-box-lx REALITY `key_share` |
| [actix-cfwks-subconverter-toml](https://github.com/juerson/actix-cfwks-subconverter-toml) | subscription generator for Cloudflare-fronted VLESS / Trojan / VMess | writes XHTTP outbounds in the sing-box-lx form |
| [NUR](https://github.com/nix-community/nur-combined) | Nix user repository | carries a sing-box-lx package (`repos/ataraxiasjel`) |
| [vole-overlay](https://github.com/whistooy/vole-overlay) | Gentoo overlay | carries ebuilds that build sing-box-lx from this repository |
| [aceberg/my-dockerfiles](https://github.com/aceberg/my-dockerfiles) | Docker images | builds a sing-box-lx image |
| [sing-box-lx-clients](https://github.com/megapro17/sing-box-lx-clients) | GitHub Actions workflow | builds the official sing-box apps for Android, Linux and Windows on top of sing-box-lx |
| [proxy-sub-builder](https://github.com/st0rer/proxy-sub-builder) | builds subscriptions from verified free proxy nodes | its node probe embeds sing-box-lx as a Go module through `replace` |
| [Throne](https://github.com/throneproj/Throne) | desktop client on its own sing-box fork, with an [Android version](https://github.com/throneproj/ThroneForAndroid) | does not ship this core; since 1.4.7 on desktop and 2.1.2 on Android it imports AmneziaWG endpoints in the sing-box-lx form, with the AmneziaWG keys at the top level of the endpoint, and names sing-box-lx in its source ([desktop](https://github.com/throneproj/Throne/blob/1.4.7/src/configs/outbounds/wireguard.cpp#L793), [Android](https://github.com/throneproj/ThroneForAndroid/blob/v2.1.2/app/src/main/java/io/nekohasekai/sagernet/outbound/types/WireGuard.kt#L986)): `jc` / `jmin` / `jmax`, `s1`–`s4`, `h1`–`h4`, `i1`–`i5` and the AmneziaWG 3.x set; the `ip` masquerade is skipped with a warning |

Shipping this core and not listed? Open an issue with a link to the place where the dependency is pinned.

## Moving a client from 1.14 to 1.15

For authors of config generators and of code that calls the core's API. The 1.15 line ships as the pre-releases `v1.15.0-lx.1-rc.N`; the 1.14 line stays "Latest". The tables list only what a client that works with 1.14 has to change or will notice.

`GetVersion` tells the lines apart: `apiVersion` is `4` on 1.14 and `7` on 1.15 (`6` up to rc.11).

### The config does not load

| 1.14 | 1.15 | What the client does |
|---|---|---|
| WARP and MASQUE nodes in `outbounds`, `type: "masque"` | `unknown outbound type: masque`; the core does not convert the node | write a `masque-client` in `endpoints` with an explicit `profile: "cloudflare"`; the tag may stay the same, groups, rules and `detour` find an endpoint by it. Key by key: [migration table](protocols-transports.md#310-migrating-from-the-masque-outbound) |
| `masque` in `lx.sniff_guard.nodes.outbound_type` | `unknown outbound type "masque"` | `masque-client` |
| `lx.fast_fail: {"ip_version": …, "allowed_ips": …}` | `lx.fast_fail.ip_version is the form of the 1.14 line; here it is lx.fast_fail.auto.ip_version` | move the keys into `auto`: [`lx.fast_fail`](lx-block.md#lxfast_fail--a-refusal-to-the-app-when-an-outbound-cannot-deliver-the-connection) |
| `"tailscale"` in `sniffer` of a `sniff` action | `unknown sniffer: tailscale` | `tailscale-disco`: [sniffers](lx-sniff.md#the-core-recognises-vpn-tunnels-and-calls) |
| `fragment: true` and `record_fragment: true` in one `tls` block | `` `fragment` and `record_fragment` are mutually exclusive `` | keep one method, see the next table |

**Options deprecated in 1.14 stop the `sing-box` binary.** Upstream removes them in 1.16. On 1.14 they give a warning; on 1.15 `sing-box run` and `check` log an error and exit unless the environment has `ENABLE_DEPRECATED_<NAME>=true`. `lxd` did the same up to rc.12; since rc.13 it only warns. `check` finds only a part of them: the rest is read at start. In the AAR they stay warnings in `GetDeprecatedNotes`, with `Impending` set. Replacements are in the [upstream migration guide](https://sing-box.sagernet.org/en/docs/migration/).

| Option | `<NAME>` |
|---|---|
| a remote rule-set with `download_detour` | `LEGACY_RULE_SET_DOWNLOAD_DETOUR` |
| a remote rule-set without `http_client`, in a config without `http_clients` and `route.default_http_client` | `IMPLICIT_DEFAULT_HTTP_CLIENT` |
| `dns.independent_cache` | `INDEPENDENT_DNS_CACHE` |
| `store_rdrc` in `cache_file` | `STORE_RDRC` |
| address filters in DNS rules without response matching | `LEGACY_DNS_ADDRESS_FILTER` |
| `rule_set_ip_cidr_accept_empty` in a DNS rule | `DNS_RULE_RULE_SET_IP_CIDR_ACCEPT_EMPTY` |
| `strategy` in a DNS rule action | `LEGACY_DNS_RULE_STRATEGY` |
| `acme` inside an inbound's `tls` | `INLINE_ACME_OPTIONS` |

### The config loads and works differently

| 1.14 | 1.15 | What the client does |
|---|---|---|
| `stack` of a `tun` inbound: `system`, `gvisor`, `mixed` | a deprecation warning; `gvisor` and `mixed` run on sing-tun's own stack, as without the key; `system` still works | do not write `stack` |
| a tunnel peer opens a connection to the device itself: the service on the device sees the sender `127.0.0.1` | without `stack: "system"` the service sees the peer's tunnel address; `route.rules` decide as before | allow the tunnel's addresses in services that let in only `127.0.0.1`: [connections of a peer to the device](../SPECS/TASKS/188-HOST_INGRESS_RULES/SPEC.md) |
| `fragment: true`, `record_fragment: true` in `tls` | load with a warning as `segment` and `record` | `"fragment": "segment"` or `"fragment": "record"`; there is also `disorder`: [ClientHello fragmentation](protocols-transports.md#53-clienthello-fragmentation) |
| `tls_fragment: true`, `tls_record_fragment: true` in a rule action | the same warning | `"tls_fragment": "segment"` or `"record"` |
| a number in `fallback_delay` of a rule action | a deprecation warning | a duration string, `"300ms"` |
| `quic_session_receive_window` of a `naive` outbound | a deprecation warning | `connection_receive_window` |
| `"protocol": "tailscale"` in a rule | loads and never matches | `tailscale-disco` |
| `lx.fast_fail: true` checks tunnels by their settings | also turns on the IPv6 probe through the node and judges `direct`, `tailscale`, `socks` 4 and nodes that carry no UDP; IPv6 through a node not probed yet is refused | the probe is turned off by `"ipv6_probe": false` |
| `lx.wg.buffers` sets the packet buffers of WireGuard | does nothing, a deprecation warning: a packet takes a buffer of its own size | remove the block |
| `allowed_ips` of a `wireguard` peer | works, with a deprecation warning; upstream removes the key in 1.17.0 | remove it: without the key the first peer carries every address ([what to write instead](protocols-transports.md#the-key-allowed_ips-is-deprecated)) |
| the variables `TS_FORCE_NOISE_443`, `TS_DEBUG_ALWAYS_USE_DERP` and other `TS_*` of the official Tailscale client | are not read | do not set them |
| an `http` outbound speaks HTTP/1.1 and carries TCP only | with `tls` it offers HTTP/2 to the proxy first unless `path` or a `Host` header is set; it also takes UDP and asks the proxy for CONNECT-UDP | `version: 1` keeps HTTP/1.1; if the proxy cannot carry UDP, a `reject` rule for UDP before this node |

### The API and the AAR

| 1.14 | 1.15 | What the client does |
|---|---|---|
| `SubscribeLog` sends a ready colored line, separate values on request (`structured`, `StructuredLog`) | separate values always, `message` is the text alone; `SubscribeLogRequest` and `StructuredLog` are gone, the request is `Empty` | build the line from the fields: [`Log.Message`](lxd-grpc-api.md#message-field-reference) |
| connections and DNS queries refused by a rule are not in the connection stream | come to a client that sets `includeRefused` (`IncludeRefused` in libbox) | handle the new event types: [refused connections](lxd-grpc-api.md#refused-connections-and-dns-queries) |
| OpenVPN and OpenConnect state in two streams | `SubscribeVPNStatus` for all, IKEv2 and SSTP included; over gRPC the two old streams remain, in libbox only `SubscribeVPNStatus` is left | regenerate the gRPC client from the new proto: the messages of the login forms are renamed to `VPN…` |
| — | `TailscaleReauthenticate`: a new login without logging out | optional |
| the AAR is built by gomobile: lists are iterators, objects may be `null` | the AAR is built by sing-ffi: lists are arrays, objects come by value, an optional object has a `Has…` flag; `StringBox` and the iterators are gone | rewrite the calls and the handlers; the Java package is the same, `io.nekohasekai.libbox` |
| `CommandClientOptions.addCommand(…)` | the `Commands` field | fill the list |
| `TunOptions` is an interface with getters | an object with fields | read the fields in `openTun` |
| — | `PlatformInterface` has two more methods, `usePlatformAutoRedirect` and `createAutoRedirect` | implement both; an app without its own auto-redirect returns `false` from the first |

### Building the core

| 1.14 | 1.15 | What the client does |
|---|---|---|
| the tags `with_gvisor` and `http2legacy` | gone from the tag set; new in the binaries: `with_ikev2`, `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`, `with_usbip`; new in the AAR: `with_ikev2`, `with_sstp` | update the pinned list of tags: `make -f Makefile.lx lx-print-tags` |
| `make lib_install`, `make lib_android` | `make -f Makefile.lx lx-libbox`, the AARs are in `build/ffi/` | the upstream target `lib_android` still exists but builds without the fork's tags; [what the build needs](lx-config.md#12-validate--build) |
| five fork submodules and five `replace` lines in `go.mod` | the binary uses four: `sing-wireguard`, `sing-tailscale`, `sing-tun`, `utls`. The submodule `wireguard-go` goes only into the tests; `gvisor` and `sing-quic` are gone | a program that embeds the core as a Go module keeps these four `replace` lines, points them at the submodules of the pinned commit and drops the rest |

## What changed between the 1.15 pre-releases

For those already built with one 1.15 pre-release and moving to the next.

### `v1.15.0-lx.1-rc.19` after rc.18

`apiVersion` (`7`) does not change. `GetMasqueStatus` has five new fields, the former ones stay.

| Before | After | What the client does |
|---|---|---|
| the keys `handshake_detour` and `handshake_detour_warmup` of `masque-client` | the block `"handshake": { "detour": "<tag>", "mode": "auto", "warmup": "auto" }`: [the keys and the order of the opening](protocols-transports.md#313-opening-through-another-node--handshakedetour) | write the block. The core takes the former keys for two more pre-releases, with a WARN line in the log; together with the block they are a load error. Cores without the block do not load a config that has it |
| the tunnel was always opened through a temporary tunnel over HTTP/2, the jump server carried TCP alone | over the UDP of the jump server first, through the temporary tunnel if that did not work. `mode`: `"auto"`, `"h3"` is UDP only, `"h2"` is the temporary tunnel at once | show a choice of the three values next to the choice of the jump server; for "auto" do not write `mode` |
| an address of WARP that accepts HTTP/3 alone did not work with a jump server | it works if the jump server carries UDP | do not forbid such addresses in the form |
| why it did not open was seen only from the text of `lastError` | the fields `handshakeDetourUDP`, `handshakeDetourTunnel`, `handshakeDetourMoved`, `handshakeDetourFailure` (capitalized in libbox) | show the cause by the code in `handshakeDetourFailure` instead of parsing the English text: [values and codes](lxd-grpc-api.md#message-field-reference) |
| during an opening the status showed `connecting` alone, up to 7–8 s without details | the field `handshakeDetourStage`: `udp`, `tunnel`, `moving` or empty (`HandshakeDetourStage` in libbox). While `state` is `connecting` the four fields about the last opening belong to the opening that runs alone | show the step next to "connecting": "through the jump server over UDP", "through a temporary tunnel", "moving to the direct line". An empty field with `connecting` means the way is not chosen yet |
| a move to the direct line without an answer after an opening over UDP was an error | the node opens the tunnel through the temporary tunnel at once and begins with it for an hour; it is an error only when there is no answer there either, and its text names both ways | nothing; such an opening takes 5 s longer, the step is seen in `handshakeDetourStage` |
| the texts of the load errors began with `handshake_detour` | they begin with `handshake.detour` | if you parse the text, change the name |

### `v1.15.0-lx.1-rc.18` after rc.17

`apiVersion` (`7`) does not change. libbox has one new function, no key is removed.

| rc.17 | rc.18 | What the client does |
|---|---|---|
| `handshake_detour_warmup`: `true` or `false`, and `true` meant by turns | `"auto"` is by turns, `true` at every opening, `false` never; without the key it is `"auto"` | for "auto" do not write the key: older cores then load the config too. Turn a `true` saved by the old switch into "auto" |
| on Android the core carried out `ssh_server` of `tailscale`, `wrapper_path` of `openconnect`, `write_to_system` of `ntp` and the `tor` outbound | they are off until the app allows them: `setAllowedSecurityFeatures("tailscale.ssh_server")` (a top-level function in Kotlin, `LibboxKt.setAllowedSecurityFeatures` from Java) before the start and before the check of a config ([permissions of the platform](../SPECS/TASKS/219-SECURITY_FEATURES/SPEC.md)) | allow them on an action of the user only, not from a subscription or an import |

### `v1.15.0-lx.1-rc.15` after rc.14

The public API of libbox and `apiVersion` (`7`) do not change. There is one new config key, `profile` of the endpoint `wireguard` ([WARP over WireGuard](lx-config.md#warp-over-wireguard-profile)); no key is removed.

| rc.14 | rc.15 | What the client does |
|---|---|---|
| with `handshake_detour_warmup` on, the handshake on the direct line was made at every opening; a network that does not let it through never opened the tunnel | after an attempt that has not held for 30 s the next one goes the other way, without the handshake or with it again; the way that has held is what the next openings begin with, until the core restarts | nothing. Do not advise turning the switch off for such a network any more: the core tries without the handshake by itself. `false` still turns it off for good |

### `v1.15.0-lx.1-rc.14` after rc.13

Fixes to rc.13 on the same upstream. The public API of libbox and `apiVersion` (`7`) do not change, no key is removed.

| rc.13 | rc.14 | What the client does |
|---|---|---|
| — | a new key of the `masque-client` node: `handshake_detour_warmup`, `true` or `false`, `true` without the key. The node makes a handshake with WARP on the direct line before it moves the connection there ([why](masque-explained.md#15-the-exit-country-is-the-one-the-tunnel-was-opened-from)) | nothing: it is on by itself. Show a switch next to `handshake_detour`; without that key it has no effect. Cores before rc.14 do not know the key, and a config with it does not load |
| with `handshake_detour` there was no site name on the direct line | the name is visible: it is `tls.server_name`, `www.cloudflare.com` by default | where the network does not let that name through, set another one, the one an ordinary WARP node opens with |
| the connection test named a rejected DNS query of type HTTPS as the cause, although the address had been received | it names the place where the connection itself broke | nothing |

### `v1.15.0-lx.1-rc.13` after rc.12

Fixes to rc.12 on the same upstream. libbox gets one call, `CommandClient.MatchRoute`; the rest of its public API
and `apiVersion` (`7`) do not change, no key is removed. The steps of rc.12 below still have to be made by a client that comes from rc.11.

| rc.12 | rc.13 | What the client does |
|---|---|---|
| an IPv6 address in `server` of a `masque-client` with `handshake_detour`: a load error | works; an IPv6 address in `address` is required, without it `handshake_detour with an IPv6 server requires an IPv6 address in address: …` | allow it in the form. Suggest `2606:4700:103::2` with port 443, then `2606:4700:104::2`; `2606:4700:103::3` and `2606:4700:102::2` do not fit. Tell the user that IPv6 is needed on their network and on the jump server, and that the first try can fail: the node repeats by itself |
| after silence over `handshake_detour` the status stays `up` | the tunnel may be opened up to three times in a row, all this time the state is `connecting` | do not take a `connecting` of 10–15 s for a failure on a bad network |
| new failures of `handshake_detour` | `move to the direct line: the server went silent after the first answer`; `the server has no IPv4 or IPv6 address: …`; `…; the server address is IPv6, the jump server has to support IPv6` | show the text; if you match on text, add them |
| WireGuard and AmneziaWG were silent for 15–20 s after the network returned | they shake hands again at once | remove a workaround, if you restarted the core after a change of the network |
| — | `MatchRoute`: which route rule and rule set apply to a site, answered by the running core without connecting ([fields](lxd-grpc-api.md#message-field-reference)) | nothing, or add a check "which rule applies". For apps behind TUN set `appDNS`; show `notEvaluated`: those rules could not be decided. An older core answers `Unimplemented` |
| NetBird was in the AAR only | the `netbird` endpoint and DNS server are in every build (`with_netbird`) | nothing. A `setup_key` that is not a UUID stops the core at the start: `invalid setup key` |
| `lxd` exited on an option deprecated in 1.14 | it warns; `sing-box run` still exits ([the table above](#the-config-does-not-load)) | nothing for `lxd` |
| the Kotlin compiler of the AAR was the one of the CI image | it is pinned in `kotlin.version` | build from source with that version to get the same classes |

### `v1.15.0-lx.1-rc.12` after rc.11

WireGuard, AmneziaWG and Tailscale work on new upstream libraries, `sing-wireguard` and `sing-tailscale`.
Traffic on the wire, the keys of the nodes and the state of a Tailscale node stay the same. `apiVersion` is `7`.

One state does not carry over: a `tailscaled.state` sealed with a TPM by the official client. The core sets it aside as
`tailscaled.state.corrupt-<time>`, and the node asks for a new login.

**The config.**

| rc.11 | rc.12 | What the client does |
|---|---|---|
| `capsule_include_context_id` of `masque-client` | a load error: ``unknown field "capsule_include_context_id"`` with the hint ``renamed in 1.15: write `disable_capsule_context_id: true` instead of `false`, and remove the key instead of `true` `` | write as the hint says. With `profile: cloudflare` neither key is needed |
| `allowed_ips` of a `wireguard` peer | works, with the warning `` `allowed_ips` in WireGuard peers is deprecated in sing-box 1.15.0 and will be removed in sing-box 1.17.0 `` | remove `["0.0.0.0/0", "::/0"]`: without the key the first peer carries every address. Narrower lists and several peers: [what to write](protocols-transports.md#the-key-allowed_ips-is-deprecated) |
| `lx.wg.buffers` | does nothing, a warning: `lx.wg.buffers (it has no effect: packet buffers are allocated by the size of the packet) is deprecated in sing-box 1.15.0 and will be removed in a future version.` | remove the block |
| `derp_servers` of `tailcat`: `host`, `ipv4`, `ipv6`, `derp_port`, `cert_name` | a load error, `unknown field` | an address as a string, or an object with `server`, `server_port`, `stun_port`, `tls` |
| `detour`, `outbound`, `outbounds`, `default`, `final`, `download_detour`, `external_ui_download_detour` hold a tag | a tag as before, or an object `{"tag": "…", …}` that also selects a WireGuard peer (`"peer"`) or a Tailscale exit node (`"exit_node"`) | nothing, if you write the config yourself. If you read a config made by someone else, expect an object in these places |
| `certificate` and `certificate_path` together in the `tls` of an inbound: the file was ignored | a load error, `certificate is conflict with certificate_path`; the same for `key`, `client_certificate` and `ech.key` | keep one of the two |

New keys: `tag` of a WireGuard peer; `derp_dialer`, `derp_region`, `derp_servers`, `disable_control_derp_servers`,
`wireguard_dialer` of `tailscale`; `allowed_routes` in `users[]` of `masque-server`, the networks a client may
announce. `advertise_routes`, `split_dns_domains`, `ike_proposals` and `esp_proposals` take a single value
without brackets too.

`detour` of a `tailscale` endpoint carries the control server, the requests for certificates and DERP, as before.
The direct path to the peers is UDP and goes past it, as before too: `wireguard_dialer` sends it through a node. With
`derp_dialer` DERP goes by that key instead. A Tailscale node that sends everything through `jump`:

```json
{
  "type": "tailscale", "tag": "ts",
  "detour": "jump",
  "wireguard_dialer": { "detour": "jump" }
}
```

`derp_dialer.detour` without `derp_region` or `derp_servers` is a load error:
`` `derp_dialer.detour` requires `derp_region` or `derp_servers` ``.

**Errors of AmneziaWG come at load.** A mistake in `h1`–`h4`, `i1`–`i5` or a size used to show when the node started,
and with `lazy_build` at the first connection. Now the config does not load, and `CheckConfig` and `sing-box check` name
the field: `amneziawg: h1 and h2 must not overlap`, `amneziawg: parse i1: tag <q>: unknown tag`
([all texts](protocols-transports.md#29-validation-errors-verbatim)). One node with such a mistake stops the whole
config, so check the node when it is imported.

**The API and the AAR.**

| rc.11 | rc.12 | What the client does |
|---|---|---|
| `AutoRedirectHandler` has four methods | one more: `RedirectPacketFileDescriptor() (int32, error)` | the core gives the handler itself. If you pass it to a privileged process through a wrapper of your own, add the method to the wrapper |
| `SendTaildropFiles(options, handler)` returns a `TaildropSendSession`; the app calls `WriteChunk` and `FinishFile` | `SendTaildropFiles(ctx, options, handler)` works until the files are sent and returns the error; `TaildropSendSession` is gone | give the data in `ReadChunk(ctx, fileIndex, maxBytes)` of the handler; there is no `OnFinish`, the end is the return of the call |
| `active` of a Tailscale peer: we have sent to it in the last seconds | there is a live WireGuard session with it, younger than 180 s | expect the dot to stay lit for up to three minutes after the traffic |
| `path` of an idle Tailscale peer stays `DIRECT` | about a minute after the traffic it turns into `DERP` | do not show it as a loss of the direct path |
| `SubscribeTaildropInbox` of a node with `disable_taildrop` gives an empty list | `FailedPrecondition`, `Taildrop is disabled on this node` | do not subscribe while the key is set |
| `lastHandshakeUnix` of a WireGuard peer is `0` after a wake | the time of the last handshake while its session is valid, up to 180 s | nothing |
| — | `localURL`, `supportsDeviceCode`, `deviceCode` in the VPN login form, `RequestVPNDeviceCode` in libbox | optional |
| — | the RPCs of NetBird, `SubscribeNetBirdStatus` and others | nothing, or show the node: since rc.13 every build of the fork has NetBird (`with_netbird`), a user can add the `netbird` endpoint in the config by hand |

The numbers of the existing fields of the proto have not changed.

**The log of WireGuard.** If you look for lines by their text:

| rc.11 | rc.12 |
|---|---|
| `Sending handshake initiation` | `initiating handshake`, on a repeat `retrying handshake` |
| `Received handshake response` | `handshake complete` |
| `Handshake did not complete after …` | `handshake timed out after … attempts, queued packets dropped: …` |
| `trigger=giveup, no traffic` | no such line; the end of the attempts is `handshake timed out after … attempts`, at the debug level when no packet was waiting |
| `UDP bind has been updated` | `listening on UDP port …` |
| `WARP refused session … handshake started` | `WARP refused the session (refusal cf…), handshake started` |
| `Ignoring 16-byte datagram …` | `16-byte datagram … is not a refusal of the current session` |

A dead path that the core heals gives `rebound socket for self-heal (trigger=…, fresh port=…)`. The lines
`lx idle: …` and `lx endpoint: …` are the same.

**Building.** In `go.mod` of a program that embeds the core as a Go module: add `replace` for `sing-wireguard` and
`sing-tailscale`, drop the ones for `wireguard-go` and `sing-quic`, leave `sing-tun` and `utls`; point them at the
submodules of the pinned commit.

### `v1.15.0-lx.1-rc.11` after rc.10

The config and the API are the same; `apiVersion` is still `6`. The change is for `masque-client` nodes with `profile: cloudflare`.

| rc.10 | rc.11 | What the client does |
|---|---|---|
| WARP did not accept the registration: `lastError` and the refusal of a connection hold `remote error: tls: unknown certificate` or `…registration-stale` | one text for every case: `WARP refused the registration: it is deleted, or the key is not its own: <cause>` | look for `WARP refused the registration` in `lastError` and offer to register the device again; if you looked for the old texts, they are still there, after the colon |
| on such a refusal `http3Error` holds `HTTP/3 unavailable: … registration-stale` | `http3Error` stays as it was: HTTP/3 has not given way to HTTP/2 | take the reason from `lastError` |
| WARP answered over HTTP/3 with an error, for example 403: the attempt failed | the tunnel comes up over HTTP/2 at once, the reason is in `http3Error`: `unexpected status: 403 Forbidden` | nothing; do not show `http3Error` as a failure while `state` is `up` |

One refusal does not mean that the registration is gone for good: the core goes on trying. Before you replace the keys, check that
`state` is not `up` and the refusal repeats. With `handshake_detour` the tag of the jump server stands before the text:
`handshake through <tag>: WARP refused the registration: …` or `handshake detour <tag>: WARP refused the registration: …`.
[What the log shows](masque-explained.md#34-what-the-log-shows).

### `v1.15.0-lx.1-rc.10` after rc.9

There is one new config key, `handshake_detour` (below); existing configs load. `apiVersion` is still `6`.

| rc.9 | rc.10 | What the client does |
|---|---|---|
| the state of a WARP node is only in the log | `GetMasqueStatus(tag)` in gRPC and libbox | show it in the card of a `masque-client` node, the fields are below |
| a connection through `masque-client`, `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client` gets `endpoint is not ready yet` at once while the tunnel is coming up | the connection waits for the tunnel, up to 15 s; the refusal comes when an attempt has failed or the 15 s are over: [who waits and for how long](lx-connection-path.md#while-a-tunnel-is-coming-up-a-connection-waits) | drop your own pause before the first request after the start, if there was one; show `endpoint is not ready yet` on a connection as an error |
| a delay test of a tunnel node that is still coming up returns "not ready" | the same; but a `urltest` group checks such a node again 5, 15 and 30 seconds later, and its delay appears in the group stream | do not take a node for dead by the first "not ready"; repeat your own test (`URLTestOutbound`) yourself, the core does not |
| the selection of a group after a start or a network change stays until the scheduled check | it may change 5, 15 or 30 seconds later: [in which modes](lx-urltest.md#5-how-a-group-checks-its-nodes) | read the selected node from the group stream |
| WARP waits 5 seconds for HTTP/3, then drops it and goes over HTTP/2 | after 3 seconds HTTP/2 starts next to it, the first answer opens the tunnel | nothing; `transport` shows the version |
| `GetOutboundConfig` of a QUIC node returns up to two `mtu_align` change records | up to three: `disable_chrome_parrot` is new | do not rely on two records |

**The fields of `GetMasqueStatus`** (lower case in gRPC, `state`; in libbox `State`, `HTTP3Error`):

| Field | What it holds |
|---|---|
| `state` | `connecting` — the tunnel is coming up; `up` — it is open; `down` — an attempt failed or the tunnel dropped, the pause is running; `asleep` — it sleeps without traffic and wakes on use |
| `transport`, `connectedSinceUnix` | the HTTP version (`h3`, `h2`, `h1`) and the time of opening; filled only with `up` |
| `lastError`, `lastErrorUnix` | the last error of the tunnel; it stays after the tunnel is up again, so compare its time with `connectedSinceUnix` |
| `http3Error`, `http3ErrorUnix` | why HTTP/3 gave way to HTTP/2, for example `HTTP/3 unavailable: no answer in 3s` |

Ask it while the card of the node is open and after a failed delay test: `connecting` means "still coming up", with `down`
the reason is in `lastError`. `asleep` is not an error. The call neither opens nor wakes the tunnel. In detail:
[field reference](lxd-grpc-api.md#message-field-reference).

**Log lines**, if the client parses or shows them:

- the reason of a fallback to HTTP/2 is `tunnel established over h2 (h3 failed: HTTP/3 unavailable: no answer in 3s)`:
  [all the lines of WARP](masque-explained.md#34-what-the-log-shows);
- `urltest: <group> <node> is not ready, rechecks follow`, then `… is ready: <delay>` or `… is still not ready, it waits for the next run`;
- `mtu_align: <node> chrome parrot turned off: …` and `… chrome parrot packet of … bytes does not fit …`:
  [the packet size of Hysteria2](lx-block.md#lxdetourmtu_align--path-mtu--packet-size-alignment).

#### Opening WARP through another node: `handshake_detour`

There is one new config key, `handshake_detour`; existing configs load. `apiVersion` is still `6`.

| rc.9 | rc.10 | What the client does |
|---|---|---|
| a WARP node gives the exit country of the user's own network | with `handshake_detour` on a `masque-client` node the tunnel is opened through another node, the jump server, and the exit country is that node's: [how it works and what it costs](protocols-transports.md#313-opening-through-another-node--handshakedetour) | offer a choice of a node in the settings of a WARP node; warn that this node is needed on every opening of the tunnel |
| `GetMasqueStatus` does not tell which node opened the tunnel | the field `handshakeDetour` (in libbox `HandshakeDetour`): the tag of that node while `state` is `up`, empty otherwise and without the key | show it in the card of the node |
| the tunnel opens in about 0.3 s | with the key about 1 s, on a line that does not pass large packets about 3 s, about 10 s at worst; `state` is `connecting` all that time, a failed attempt gives `down` | do not take a long `connecting` for a failure |

**The key** `handshake_detour` is a string: the tag of an outbound, a group or an endpoint of the same config. It works only
together with `profile: cloudflare`. The config does not load when:

| Case | Text |
|---|---|
| no `profile: cloudflare` | `handshake_detour requires profile: cloudflare` |
| `detour` on the same node | `handshake_detour conflicts with detour: the traffic of the node goes directly` |
| `version` is 1 or 2 | `handshake_detour requires HTTP/3: remove version …` |
| `server` is an IPv6 address and `address` has none | `handshake_detour with an IPv6 server requires an IPv6 address in address: …` |
| the tag names nothing | `handshake_detour: unknown outbound/endpoint tag: …` |
| the tag is the node itself, or the path of that node goes through it | `handshake_detour is the endpoint itself`, `handshake_detour goes through the endpoint itself: a -> b -> warp` |

Whoever deletes or renames a node has to change its tag in `handshake_detour` too. The status does not show that the line
passes no large packets; the log has an INFO line about it. The reasons of a failed opening are in `lastError`.
