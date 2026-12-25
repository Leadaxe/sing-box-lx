# Кто использует sing-box-lx

> 🌐 English version: **[consumers.md](consumers.md)**.

Проекты, которые поставляют [sing-box-lx](https://github.com/Leadaxe/sing-box-lx), встраивают его или строятся на нём. sing-box-lx — клиентское ядро на базе sing-box с XHTTP, AmneziaWG, MASQUE / Cloudflare WARP, шифрованием VLESS, TrustTunnel, демоном `lxd` и наблюдаемостью.

## Собственные потребители

| Потребитель | Платформа | Что берёт отсюда |
|---|---|---|
| [singbox-launcher](https://github.com/Leadaxe/singbox-launcher) | десктоп | бинарь `sing-box` (кладётся как `bin/sing-box`), опционально демон `lxd` |
| [LxBox](https://github.com/Leadaxe/LxBox) | Android | `libbox.aar` и расширения `CommandClient` |
| [Скрипты установки для OpenWrt](../scripts-lx/openwrt/README.ru.md) | роутеры | статический бинарь `linux-*`, запущенный как `lxd` |

## Проекты на базе sing-box-lx

Независимые проекты, которые поставляют это ядро, встраивают его или строятся на нём. Здесь они не сопровождаются; список составлен по их публичным репозиториям на 2026-12-26.

### Клиенты и приложения

| Проект | Что это | Как использует sing-box-lx |
|---|---|---|
| [KeenProxy](https://github.com/ordo-systems/keen-proxy) | выборочная маршрутизация с веб-панелью для роутеров Keenetic / Netcraze (Entware) и OpenWrt | встраивает ядро как Go-модуль: `replace github.com/sagernet/sing-box => github.com/Leadaxe/sing-box-lx` на релизный тег, вместе с форками sing-tun, gVisor и uTLS |
| [Tunor](https://github.com/Vexorter42/Tunor) | GUI для Windows, macOS, Linux и Android с AmneziaWG 1.0–3.x | скачивает релизные бинари и Android-`libbox` из релизов этого репозитория |
| [NyameBox](https://github.com/qr243vbi/nekobox) (оригинальный NekoBox под новым именем) | кроссплатформенный десктоп-клиент на Qt | его ядро [qr243vbi/sing-box](https://github.com/qr243vbi/sing-box) — форк sing-box-lx, подготовленный для NekoBox 6; outbound TrustTunnel появился здесь по запросу этого проекта |
| [Hiddify](https://github.com/hiddify/hiddify-app) | мультиплатформенный клиент на собственном форке sing-box | [благодарности](https://github.com/hiddify/hiddify-sing-box/blob/v5/README.md?plain=1#L154-L157) его форка ядра [hiddify-sing-box](https://github.com/hiddify/hiddify-sing-box) называют sing-box-lx источником многих исправлений и спек, маскировки AmneziaWG 3.x, режимов DNS-группы, штрафов и failover в URL-тесте, sticky pool, REALITY `key_share` и MASQUE `vhttp`, а [utls-lx](https://github.com/Leadaxe/utls-lx) — источником отпечатков Firefox 148 и Safari 26.3; [README приложения](https://github.com/hiddify/hiddify-app/blob/main/README.md?plain=1#L141) называет оба, [документация ядра Hiddify](https://github.com/hiddify/hiddify.com/blob/main/docs/core/features/index.md) описывает эти фичи, а [ray2sing](https://github.com/hiddify/ray2sing) записывает значения AmneziaWG в форме sing-box-lx |
| [VPN Direct](https://github.com/TT450/vpn-direct-app) | нативный клиент для Apple (iOS / macOS / tvOS) | его ядро — тонкий форк, начатый от sing-box-lx (XHTTP, AWG, MASQUE, шифрование VLESS, idle suspend) |
| [CELERITY panel](https://github.com/ClickDevTech/CELERITY-panel) | self-hosted панель для серверов Hysteria 2 и Xray VLESS | её пробы узлов ставят и запускают sing-box-lx, собранный с `with_xhttp`; на том же ядре работают клиенты панели |
| [ZDT-D](https://github.com/GAME-OVER-op/ZDT-D) | модуль обхода ограничений для Android с root | запускает sing-box-lx отдельным компонентом со своим разделом API, включая аккаунт WARP / MASQUE |
| [justray](https://github.com/luynrs/justray) | VPN-клиент в терминале | встраивает ядро как Go-модуль через `replace`, запинен на коммит ветки `lx` |
| [JiajiaBox](https://github.com/weilai090624-code/JiajiaBox) | Android-клиент линии NekoBox | в файле лицензионных уведомлений называет sing-box-lx источником клиента VLESS Encryption |
| [MCRF](https://github.com/vnenapravo7-source/mcrf) | клиент для Windows с портами под Android | поставляет собственную сборку sing-box-lx, запиненную на релизный тег |
| [LAZEYKA / INCY](https://github.com/reb0oornalexey/LAZEYKA) | десктоп-клиент на Electron | использует ядро на Windows и macOS; на macOS ставит демон `lxd` как LaunchDaemon для режима TUN |
| [TarnVPN](https://github.com/Amesu-afk/TarnVPN) | Android-клиент (VLESS / REALITY, XHTTP) | построен на sing-box-lx из собственного форка ядра |
| [sora](https://github.com/levvs-one/sora) | клиент для Windows, Linux и Android | пинит релиз sing-box-lx вместе с checksum |
| [VPNRouter](https://github.com/PavelLizunov/VPNRouter) | split-tunnel по приложениям на Avalonia | собирает ядро из запиненного коммита sing-box-lx |
| [cloakwire](https://github.com/markwhite7881-cpu/cloakwire) | клиент для Windows, macOS и Android | поставляет sing-box-lx рядом с Xray |
| [GhostBox](https://github.com/Krakva1337/GhostBox) | клиент на Flutter | собирает Android-`libbox` из запиненного релиза sing-box-lx |
| [vladossVPN](https://github.com/valdissor1990-ui/vladossVPN) | Android-клиент (VLESS + XHTTP + REALITY) | пинит релиз sing-box-lx |
| [Brod](https://github.com/dqzaexxpess/brod) | бесплатный VPN-клиент для Linux, Windows и Android: собирает бесплатные подписки и проверяет узлы в сети пользователя | встраивает ядро как Go-модуль через `replace` на скачанное дерево исходников sing-box-lx, со своими патчами поверх |
| [sing_box (QUSAD)](https://github.com/QUSAD-prod/sing_box) | Flutter-плагин sing-box для Android и iOS | предлагает sing-box-lx вторым ядром; ссылки, которым оно нужно, на обычном ядре отклоняются с сообщением, что нужно ядро sing-box-lx |
| [ReTunl](https://github.com/QpenderFTP/ReTunl) | раздельное туннелирование для Windows, macOS и Android (Rust, Tauri) | поставляет запиненный релиз sing-box-lx рядом с обычным sing-box; в режиме «Авто» запускает его, только когда без него не обойтись, например для значений AmneziaWG, которые обычное ядро пропускает |
| [pinohub](https://github.com/3pino/pinohub) | Android-приложение с постоянными tailnet и AdGuard | собирает свой `libbox.aar` из запиненного тега sing-box-lx со своими патчами |
| [forkbox](https://github.com/will4ka/forkbox) | VPN-клиент для Linux: TUI, CLI и демон со сменными ядрами | ставит sing-box-lx как одно из ядер |
| [Veyral VPN](https://github.com/REDWINELINUX1/Dual-VPN-) | Android-клиент | использует `libbox` из sing-box-lx, запиненный на коммит |
| [Winger](https://github.com/kollabpro2-byte/winger-macos) | клиент для macOS (Kotlin / Compose) | запускает sing-box-lx отдельным процессом |
| [MaterialVPN](https://github.com/Leogimp/MaterialVPN) | клиент для Android и Windows (VLESS, Shadowsocks) | собирает Android-`libbox` из запиненного релиза sing-box-lx и кладёт в сборку для Windows бинарь того же релиза; перешёл на него ради подписок с XHTTP |
| [Aurora VPN](https://github.com/JustRin/aurora-vpn) | клиент для Windows с движками sing-box и Xray | узнаёт ядро sing-box-lx по `-lx` в версии и включает серверы AmneziaWG только на нём |
| [KVT](https://github.com/kostiashkaaa/KVT-client) | клиент для Windows с раздельной маршрутизацией | поставляет запиненный релиз sing-box-lx отдельным бинарём для серверов AmneziaWG |
| [meshbox](https://github.com/Petrenko-Daniil/meshbox) | движок MeshVPN для клиента и сервера, pre-alpha | встраивает запиненные исходники sing-box-lx со своей серией патчей поверх |
| [Chameleon](https://github.com/Rabkaps/Chameleon) | клиент для Android и десктопа (Compose Multiplatform) | сборка для Android берёт `libbox` из запиненного релиза sing-box-lx и проверяет SHA-256 |
| [NekoPro](https://github.com/MoonlitNeko/NekoProForAndroid) | Android-клиент линии NekoBox на базе OwnBox | собирает ядро из исходников запиненного тега sing-box-lx; стоит на линии 1.15 |
| [ZHub](https://github.com/othoryel/zhub) | Zapret 2, VPN и прокси для Telegram в одном приложении для Windows и Linux | sing-box-lx — его VPN-движок; приложение скачивает его из релизов этого репозитория |
| [FoxTunnel](https://github.com/Floorys/FoxTunnel) | расширение Firefox с локальным помощником для Windows | помощник скачивает запиненный релиз sing-box-lx, проверяет SHA-256 и запускает его |
| 3vpn ([Android](https://github.com/sobhan-oliaei/3vpn-android-app), [Windows](https://github.com/sobhan-oliaei/3vpn-windows-app)) | клиенты для подписок с интерфейсом на персидском | поставляют собственные облегчённые сборки sing-box-lx |
| [Arrow VPN](https://github.com/arrow-systems-org/arrow-vpn-windows) | клиент для Windows для своих и сторонних подписок | sing-box-lx — его движок |
| RedShift ([Android](https://github.com/mindwork73/Redshift), [Windows](https://github.com/mindwork73/Redshift-Desktop)) | клиенты сервиса RedPill Cloud | запускают sing-box-lx внутри процесса приложения: на Android через JNI, на Windows как Go-модуль из запиненного тега |
| [Lampa Desktop](https://github.com/VerentiX/Lampa-Desktop) | клиент Lampa VPN для Windows | поставляет собственную сборку запиненного тега sing-box-lx со своим патчем |
| [Fetu](https://github.com/0xccbox/fetu) | VPN-клиент для Android, Android TV, Windows, Linux и macOS | пинит релиз sing-box-lx и проверяет SHA-256 |
| [Native](https://github.com/obuqwe/native-tunnel) | клиент для macOS в строке меню (Swift) | собирает своё единственное ядро из ветки `lx` |
| [sing-box-win](https://github.com/cyannuk/sing-box-win) | клиент для Windows в трее | встраивает ядро как Go-модуль через `replace` на релизный тег, вместе с форками сабмодулей sing-box-lx |
| [NurVPN](https://github.com/javoxir5543/NurVPN) | Android-клиент | поставляет `libbox` из sing-box-lx в собственной пересборке |
| [Amnezia MT](https://github.com/Skeltx/Amnezia-MT) | Android-клиент AmneziaWG с несколькими туннелями одновременно | его движок маршрутизации — собственная сборка `libbox` из запиненного тега sing-box-lx |
| [Cyber6](https://github.com/6ixbidev/Cyber6-Android) | Android-клиент для V2Ray, WireGuard и MASQUE | использует `libbox`, собранный из тега sing-box-lx, как одно из ядер |
| [LxPilot](https://github.com/chaospersei/lxpilot) | нативный клиент macOS для sing-box-lx (SwiftUI) | скачивает ядро из релизов этого репозитория и сверяет с `SHA256SUMS` |
| [Waarp](https://github.com/INNVoices/waarp) | маршрутизация по приложениям для Windows и Android | его Android-`libbox` — собственная сборка запиненной версии sing-box-lx |
| [OmniVPN](https://github.com/Betalgezia/OmniVPN) | Android-клиент | использует `libbox` из запиненного релиза sing-box-lx |
| [Vector](https://github.com/dp0sk/Vector) | нативный клиент для Linux со сменными движками | поставляет запиненный релиз sing-box-lx рядом с sing-box и Xray |

### Скрипты для роутеров

| Проект | Что это | Как использует sing-box-lx |
|---|---|---|
| [zirgozar](https://github.com/dreamboxone/zirgozar) | VPN-центр для OpenWrt | ставит sing-box-lx как одно из ядер; узлы AmneziaWG и naive работают на нём |
| [sing-box4asus](https://github.com/Dr4tez/sing-box4asus) | скрипт sing-box для роутеров Asus на прошивке Merlin | принимает sing-box-lx как выбираемое ядро |
| [SKeen](https://github.com/jinndi/SKeen) | прозрачный прокси для роутеров Keenetic / Netcraze | пример с XHTTP построен на sing-box-lx как ядре |
| [mawg](https://github.com/MarkinAlexander/mawg) | менеджер WireGuard / AmneziaWG для Keenetic / Netcraze и OpenWrt | ставит sing-box-lx из своей панели как движок для прокси-узлов |
| [cheburnet](https://github.com/ph4n70m1984/cheburnet) | прозрачный прокси и демон маршрутизации | предлагает sing-box-lx как ядро в установщике и собирает пакеты из релизного тега |
| [singA](https://github.com/infinjest/singA) | прозрачный шлюз для OpenWrt с веб-интерфейсом | sing-box-lx — его ядро; установщик берёт последний релиз |
| [Forkop](https://github.com/ushan0v/forkop) | маршрутизация трафика по правилам для OpenWrt | его ядро [sing-box-forkop](https://github.com/ushan0v/sing-box-forkop) берёт из sing-box-lx [TrustTunnel](https://github.com/ushan0v/sing-box-forkop/commit/9bde9d40d), часть доработок AmneziaWG и ряд исправлений и называет источник в описаниях коммитов |
| [RouterBox](https://github.com/nekl3103/RouterBox) | клиент для OpenWrt с панелью LuCI | sing-box-lx — его ядро |
| [xkeen-ik](https://github.com/icomium/xkeen-ik) | веб-панель для Keenetic, которая ставит SKeen с sing-box-lx | скачивает релиз sing-box-lx под архитектуру роутера и проверяет SHA-256 и `with_xhttp` |
| [Ruter v2](https://github.com/GennadyVyazmin/ruter-v2) | VPN-шлюз на Debian | скачивает запиненный архив sing-box-lx и проверяет SHA-256 |
| [Observatory / truba-proxy](https://github.com/wvoviiivovw/observatory) | сетевой монитор и прокси-оркестратор для OpenWrt | предлагает sing-box-lx (полная сборка и UPX) как один из движков |
| [KVN Link](https://github.com/denash-git/KVNLink) | веб-панель для роутеров Keenetic с Entware | ставит, настраивает и обновляет sing-box-lx как своё ядро |

### Инструменты и совместимые реализации

| Проект | Что это | Связь с sing-box-lx |
|---|---|---|
| [sing-box](https://github.com/SagerNet/sing-box) | апстрим, основное ядро | его исправление срока жизни UDP-сессий из tailnet ([`810351fd0`](https://github.com/SagerNet/sing-box/commit/810351fd0367971bf7dbd90772ca860b32952d7e), 2026-12-15) повторяет приём, которым это раньше закрыл sing-box-lx ([`2631120a5`](https://github.com/Leadaxe/sing-box-lx/commit/2631120a54bfaf30148def01b18ae52ee007e174), 2026-12-10, релиз `v1.14.8-lx.53`): соединение оборачивается в самом endpoint Tailscale; разбор — [UDP-сессии из tailnet](https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/179-TAILSCALE_INBOUND_UDP_IDLE_TIMEOUT/SPEC.ru.md) |
| [tachyon-core](https://github.com/Dushnilin/tachyon-core) | прокси-ядро на Rust для роутеров OpenWrt | использует sing-box-lx как референсную реализацию: в его исходниках sing-box-lx назван эталонным клиентом, XHTTP, XMUX и настройки AmneziaWG перенесены отсюда, тесты идут на конфигах sing-box-lx, а бенчмарки меряются с запиненным релизом sing-box-lx |
| [cfwarp-converter](https://github.com/juerson/cfwarp-converter) | конвертер профилей Cloudflare WARP (WireGuard и MASQUE) для сторонних ядер | имеет отдельный вывод под sing-box-lx |
| [F-Droid](https://github.com/f-droid/fdroiddata) | каталог приложений | собирает LxBox из исходников с sing-box-lx как исходной библиотекой |
| [GUI.for.Cores Plugin-Hub](https://github.com/GUI-for-Cores/Plugin-Hub) | каталог плагинов для GUI.for.SingBox | содержит плагин, который ставит, проверяет и обновляет sing-box-lx из релизов этого репозитория |
| [ALT Linux](https://github.com/altlinux/specs) | дистрибутив Linux | его пакет `sing-box` в Sisyphus собирается с возможностями sing-box-lx `with_xhttp` и `with_awg` |
| [ScarletDevil](https://github.com/Areral/ScarletDevil) | агрегатор и валидатор списков прокси-узлов | в инструкции по клиентам ссылается на [singbox-launcher](https://github.com/Leadaxe/singbox-launcher) — десктоп-клиент на этом ядре |
| [sing-box-ut](https://github.com/10ta/sing-box-ut) | сборка sing-box с раздельными загрузкой и скачиванием в XHTTP и настройками перегрузки HTTP/3 | собирается из файлов sing-box-lx; ежедневная задача пробует свежий коммит sing-box-lx и пинит его |
| [podkop-engine](https://github.com/podkop-net/podkop-engine) | патчи совместимости sing-box и xray-core | его патч XHTTP держит имена опций sing-box-lx и ссылается на исправления sing-box-lx; тестовая матрица покрывает REALITY `key_share` из sing-box-lx |
| [actix-cfwks-subconverter-toml](https://github.com/juerson/actix-cfwks-subconverter-toml) | генератор подписок VLESS / Trojan / VMess через Cloudflare | пишет outbound'ы XHTTP в форме sing-box-lx |
| [NUR](https://github.com/nix-community/nur-combined) | пользовательский репозиторий Nix | содержит пакет sing-box-lx (`repos/ataraxiasjel`) |
| [vole-overlay](https://github.com/whistooy/vole-overlay) | оверлей Gentoo | содержит ebuild'ы, которые собирают sing-box-lx из этого репозитория |
| [aceberg/my-dockerfiles](https://github.com/aceberg/my-dockerfiles) | Docker-образы | собирает образ sing-box-lx |
| [sing-box-lx-clients](https://github.com/megapro17/sing-box-lx-clients) | workflow для GitHub Actions | собирает официальные приложения sing-box для Android, Linux и Windows на ядре sing-box-lx |
| [proxy-sub-builder](https://github.com/st0rer/proxy-sub-builder) | собирает подписки из проверенных бесплатных узлов | его проба узлов встраивает sing-box-lx как Go-модуль через `replace` |
| [Throne](https://github.com/throneproj/Throne) | десктоп-клиент на собственном форке sing-box, есть [версия для Android](https://github.com/throneproj/ThroneForAndroid) | это ядро не поставляет; с версии 1.4.7 на десктопе и 2.1.2 на Android импортирует endpoint'ы AmneziaWG в форме sing-box-lx, где ключи AmneziaWG лежат на верхнем уровне endpoint'а, и называет sing-box-lx в исходниках ([десктоп](https://github.com/throneproj/Throne/blob/1.4.7/src/configs/outbounds/wireguard.cpp#L793), [Android](https://github.com/throneproj/ThroneForAndroid/blob/v2.1.2/app/src/main/java/io/nekohasekai/sagernet/outbound/types/WireGuard.kt#L986)): `jc` / `jmin` / `jmax`, `s1`–`s4`, `h1`–`h4`, `i1`–`i5` и набор AmneziaWG 3.x; маскировку `ip` пропускает с предупреждением |

Поставляете это ядро и вас нет в списке? Откройте issue со ссылкой на место, где запинена зависимость.
