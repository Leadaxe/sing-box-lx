# Who uses sing-box-lx

> 🌐 Русская версия: **[consumers.ru.md](consumers.ru.md)**.

Projects that ship, embed or build on [sing-box-lx](https://github.com/Leadaxe/sing-box-lx), a client core based on sing-box with XHTTP, AmneziaWG, MASQUE / Cloudflare WARP, VLESS encryption, TrustTunnel, the `lxd` daemon and observability.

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
