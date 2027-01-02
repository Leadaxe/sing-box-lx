# Кто использует sing-box-lx

> 🌐 English version: **[consumers.md](consumers.md)**.

Проекты, которые поставляют [sing-box-lx](https://github.com/Leadaxe/sing-box-lx), встраивают его или строятся на нём. sing-box-lx — клиентское ядро на базе sing-box с XHTTP, AmneziaWG, MASQUE / Cloudflare WARP, шифрованием VLESS, TrustTunnel, демоном `lxd` и наблюдаемостью.

Авторам клиентов: [переход клиента с 1.14 на 1.15](#переход-клиента-с-114-на-115), [что изменилось между пререлизами 1.15](#что-изменилось-между-пререлизами-115).

## Оглавление

- [Собственные потребители](#собственные-потребители)
- [Проекты на базе sing-box-lx](#проекты-на-базе-sing-box-lx)
  - [Клиенты и приложения](#клиенты-и-приложения)
  - [Скрипты для роутеров](#скрипты-для-роутеров)
  - [Инструменты и совместимые реализации](#инструменты-и-совместимые-реализации)
- [Переход клиента с 1.14 на 1.15](#переход-клиента-с-114-на-115)
  - [Конфиг не загружается](#конфиг-не-загружается)
  - [Конфиг загружается, но работает иначе](#конфиг-загружается-но-работает-иначе)
  - [API и AAR](#api-и-aar)
  - [Сборка ядра](#сборка-ядра)
- [Что изменилось между пререлизами 1.15](#что-изменилось-между-пререлизами-115)
  - [`v1.15.0-lx.1-rc.19` после rc.18](#v1150-lx1-rc19-после-rc18)
  - [`v1.15.0-lx.1-rc.18` после rc.17](#v1150-lx1-rc18-после-rc17)
  - [`v1.15.0-lx.1-rc.15` после rc.14](#v1150-lx1-rc15-после-rc14)
  - [`v1.15.0-lx.1-rc.14` после rc.13](#v1150-lx1-rc14-после-rc13)
  - [`v1.15.0-lx.1-rc.13` после rc.12](#v1150-lx1-rc13-после-rc12)
  - [`v1.15.0-lx.1-rc.12` после rc.11](#v1150-lx1-rc12-после-rc11)
  - [`v1.15.0-lx.1-rc.11` после rc.10](#v1150-lx1-rc11-после-rc10)
  - [`v1.15.0-lx.1-rc.10` после rc.9](#v1150-lx1-rc10-после-rc9)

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

## Переход клиента с 1.14 на 1.15

Для авторов генераторов конфига и кода, который вызывает API ядра. Линия 1.15 выходит пререлизами `v1.15.0-lx.1-rc.N`; «Latest» остаётся за линией 1.14. В таблицах только то, что клиенту, работающему с 1.14, придётся поменять или что он заметит.

Линии различает `GetVersion`: `apiVersion` равен `4` на 1.14 и `7` на 1.15 (`6` до rc.11 включительно).

### Конфиг не загружается

| 1.14 | 1.15 | Что сделать клиенту |
|---|---|---|
| узлы WARP и MASQUE в `outbounds`, `type: "masque"` | `unknown outbound type: masque`; ядро узел не переводит | писать `masque-client` в `endpoints` с явным `profile: "cloudflare"`; тег можно оставить прежним, группы, правила и `detour` находят endpoint по нему. По ключам: [таблица перехода](protocols-transports.ru.md#310-переход-с-outboundа-masque) |
| `masque` в `lx.sniff_guard.nodes.outbound_type` | `unknown outbound type "masque"` | `masque-client` |
| `lx.fast_fail: {"ip_version": …, "allowed_ips": …}` | `lx.fast_fail.ip_version is the form of the 1.14 line; here it is lx.fast_fail.auto.ip_version` | перенести ключи в `auto`: [`lx.fast_fail`](lx-block.ru.md#lxfast_fail--отказ-программе-если-выход-не-довезёт-соединение) |
| `"tailscale"` в `sniffer` действия `sniff` | `unknown sniffer: tailscale` | `tailscale-disco`: [снифферы](lx-sniff.ru.md#ядро-узнаёт-vpn-туннели-и-звонки) |
| `fragment: true` и `record_fragment: true` в одном блоке `tls` | `` `fragment` and `record_fragment` are mutually exclusive `` | оставить один метод, см. следующую таблицу |

**Опции, устаревшие в 1.14, останавливают бинарь `sing-box`.** Апстрим удаляет их в 1.16. На 1.14 они дают предупреждение, а на 1.15 `sing-box run` и `check` пишут в журнал ошибку и завершаются, если в окружении нет `ENABLE_DEPRECATED_<ИМЯ>=true`. `lxd` делал так же до rc.12 включительно, с rc.13 он только предупреждает. `check` находит только часть: остальные читаются при старте. В AAR они остаются предупреждениями в `GetDeprecatedNotes`, с пометкой `Impending`. Замены — в [руководстве апстрима по переходу](https://sing-box.sagernet.org/en/docs/migration/).

| Опция | `<ИМЯ>` |
|---|---|
| удалённый rule-set с `download_detour` | `LEGACY_RULE_SET_DOWNLOAD_DETOUR` |
| удалённый rule-set без `http_client`, если в конфиге нет `http_clients` и `route.default_http_client` | `IMPLICIT_DEFAULT_HTTP_CLIENT` |
| `dns.independent_cache` | `INDEPENDENT_DNS_CACHE` |
| `store_rdrc` в `cache_file` | `STORE_RDRC` |
| фильтры по адресу в правилах DNS без сопоставления ответа | `LEGACY_DNS_ADDRESS_FILTER` |
| `rule_set_ip_cidr_accept_empty` в правиле DNS | `DNS_RULE_RULE_SET_IP_CIDR_ACCEPT_EMPTY` |
| `strategy` в действии правила DNS | `LEGACY_DNS_RULE_STRATEGY` |
| `acme` внутри `tls` входящего | `INLINE_ACME_OPTIONS` |

### Конфиг загружается, но работает иначе

| 1.14 | 1.15 | Что сделать клиенту |
|---|---|---|
| `stack` у inbound'а `tun`: `system`, `gvisor`, `mixed` | предупреждение об устаревшем ключе; `gvisor` и `mixed` работают на собственном стеке sing-tun, как без ключа; `system` действует | не писать `stack` |
| пир туннеля открывает соединение к самому устройству: служба на устройстве видит отправителя `127.0.0.1` | без `stack: "system"` служба видит адрес пира в туннеле; решают по-прежнему `route.rules` | разрешить адреса туннеля в службах, которые пускают только `127.0.0.1`: [соединения пира к устройству](../SPECS/TASKS/188-HOST_INGRESS_RULES/SPEC.ru.md) |
| `fragment: true`, `record_fragment: true` в `tls` | загружаются с предупреждением как `segment` и `record` | `"fragment": "segment"` или `"fragment": "record"`; есть и `disorder`: [фрагментация ClientHello](protocols-transports.ru.md#53-фрагментация-clienthello) |
| `tls_fragment: true`, `tls_record_fragment: true` в действии правила | то же предупреждение | `"tls_fragment": "segment"` или `"record"` |
| число в `fallback_delay` действия правила | предупреждение об устаревшей форме | строка длительности, `"300ms"` |
| `quic_session_receive_window` у outbound'а `naive` | предупреждение об устаревшем ключе | `connection_receive_window` |
| `"protocol": "tailscale"` в правиле | загружается и никогда не совпадает | `tailscale-disco` |
| `lx.fast_fail: true` проверяет туннели по их настройкам | ещё включает пробу IPv6 через узел и судит `direct`, `tailscale`, `socks` 4 и узлы, которые не возят UDP; IPv6 через ещё не проверенный узел получает отказ | пробу выключает `"ipv6_probe": false` |
| `lx.wg.buffers` настраивает буферы пакетов WireGuard | ничего не делает, предупреждение об устаревшем ключе: пакет занимает буфер по своему размеру | убрать блок |
| `allowed_ips` у пира `wireguard` | действует, с предупреждением; апстрим уберёт ключ в 1.17.0 | убрать: без ключа первый пир несёт все адреса ([что писать взамен](protocols-transports.ru.md#ключ-allowed_ips-устарел)) |
| переменные `TS_FORCE_NOISE_443`, `TS_DEBUG_ALWAYS_USE_DERP` и другие `TS_*` официального клиента Tailscale | не читаются | не задавать |
| outbound `http` говорит по HTTP/1.1 и возит только TCP | с `tls` сначала предлагает прокси HTTP/2, если не заданы `path` или заголовок `Host`; принимает и UDP и просит у прокси CONNECT-UDP | HTTP/1.1 сохраняет `version: 1`; если прокси не возит UDP — правило `reject` для UDP перед этим узлом |

### API и AAR

| 1.14 | 1.15 | Что сделать клиенту |
|---|---|---|
| `SubscribeLog` шлёт готовую строку с цветом, отдельные значения — по запросу (`structured`, `StructuredLog`) | всегда отдельные значения, в `message` один текст; `SubscribeLogRequest` и `StructuredLog` удалены, запрос — `Empty` | собирать строку из полей: [`Log.Message`](lxd-grpc-api.ru.md#справочник-полей-сообщений) |
| соединений и DNS-запросов, отказанных правилом, в потоке соединений нет | приходят клиенту, который поставил `includeRefused` (`IncludeRefused` в libbox) | обработать новые типы событий: [отказанные соединения](lxd-grpc-api.ru.md#отказанные-соединения-и-dns-запросы) |
| состояние OpenVPN и OpenConnect — в двух потоках | `SubscribeVPNStatus` на всех, включая IKEv2 и SSTP; по gRPC два старых потока остались, в libbox есть только `SubscribeVPNStatus` | перегенерировать gRPC-клиент из нового прото: сообщения форм входа переименованы в `VPN…` |
| — | `TailscaleReauthenticate`: новый вход без выхода из сети | по желанию |
| AAR собирает gomobile: списки — итераторы, объект может быть `null` | AAR собирает sing-ffi: списки — массивы, объекты приходят по значению, у необязательного объекта есть флаг `Has…`; `StringBox` и итераторов нет | переписать вызовы и обработчики; пакет Java прежний, `io.nekohasekai.libbox` |
| `CommandClientOptions.addCommand(…)` | поле `Commands` | заполнить список |
| `TunOptions` — интерфейс с геттерами | объект с полями | читать поля в `openTun` |
| — | в `PlatformInterface` два новых метода, `usePlatformAutoRedirect` и `createAutoRedirect` | реализовать оба; приложение без своего auto-redirect возвращает `false` из первого |

### Сборка ядра

| 1.14 | 1.15 | Что сделать клиенту |
|---|---|---|
| теги `with_gvisor` и `http2legacy` | в наборе их нет; новые в бинарях: `with_ikev2`, `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`, `with_usbip`; новые в AAR: `with_ikev2`, `with_sstp` | обновить запиненный список тегов: `make -f Makefile.lx lx-print-tags` |
| `make lib_install`, `make lib_android` | `make -f Makefile.lx lx-libbox`, AAR лежат в `build/ffi/` | апстримная цель `lib_android` осталась, но собирает без тегов форка; [что нужно для сборки](lx-config.ru.md#12-проверка-и-сборка) |
| пять форк-сабмодулей и пять строк `replace` в `go.mod` | в бинарь идут четыре: `sing-wireguard`, `sing-tailscale`, `sing-tun`, `utls`. Сабмодуль `wireguard-go` нужен только тестам; `gvisor` и `sing-quic` нет | программа, которая встраивает ядро как Go-модуль, держит эти четыре строки `replace`, направляет их на сабмодули запиненного коммита и убирает остальные |

## Что изменилось между пререлизами 1.15

Для тех, кто уже собран с одним пререлизом 1.15 и переходит на следующий.

### `v1.15.0-lx.1-rc.19` после rc.18

`apiVersion` (`7`) не меняется. В `GetMasqueStatus` пять новых полей, прежние остаются.

| Было | Стало | Что сделать клиенту |
|---|---|---|
| ключи `handshake_detour` и `handshake_detour_warmup` у `masque-client` | блок `"handshake": { "detour": "<тег>", "mode": "auto", "warmup": "auto" }`: [ключи и порядок открытия](protocols-transports.ru.md#313-открытие-через-другой-узел--handshakedetour) | писать блок. Прежние ключи ядро принимает ещё два пререлиза, со строкой WARN в журнале; вместе с блоком они — ошибка загрузки. Ядра без блока конфиг с ним не загружают |
| туннель всегда открывался через временный туннель по HTTP/2, jump-сервер нёс только TCP | сначала по UDP jump-сервера, а если не вышло, через временный туннель. `mode`: `"auto"`, `"h3"` — только UDP, `"h2"` — сразу временный туннель | показать выбор из трёх значений рядом с выбором jump-сервера; для «авто» ключ `mode` не писать |
| адрес WARP, который принимает только HTTP/3, с jump-сервером не работал | работает, если jump-сервер переносит UDP | не запрещать такие адреса в форме |
| почему не открылось, видно только из текста `lastError` | поля `handshakeDetourUDP`, `handshakeDetourTunnel`, `handshakeDetourMoved`, `handshakeDetourFailure` (в libbox — с большой буквы) | показывать причину по коду из `handshakeDetourFailure`, а не разбирать английский текст: [значения и коды](lxd-grpc-api.ru.md#справочник-полей-сообщений) |
| во время открытия статус показывал только `connecting`, до 7–8 с без подробностей | поле `handshakeDetourStage`: `udp`, `tunnel`, `moving` или пусто (в libbox — `HandshakeDetourStage`). Пока `state` — `connecting`, четыре поля о последнем открытии относятся только к открытию, которое идёт | показывать шаг рядом с «подключение»: «через jump-сервер по UDP», «через временный туннель», «переход на прямую линию». Пустое поле при `connecting` — путь ещё не выбран |
| переход на прямую линию без ответа после открытия по UDP был ошибкой | узел сразу открывает туннель через временный туннель и час начинает с него; ошибка — только если ответа нет и там, её текст называет оба пути | ничего; такое открытие занимает на 5 с дольше, шаг виден в `handshakeDetourStage` |
| тексты ошибок загрузки начинались с `handshake_detour` | начинаются с `handshake.detour` | если разбираете по тексту, поменять имя |

### `v1.15.0-lx.1-rc.18` после rc.17

`apiVersion` (`7`) не меняется. В libbox одна новая функция, ключи не удаляются.

| rc.17 | rc.18 | Что сделать клиенту |
|---|---|---|
| `handshake_detour_warmup`: `true` или `false`, и `true` значило «через раз» | `"auto"` — через раз, `true` — при каждом открытии, `false` — никогда; без ключа — `"auto"` | для «авто» ключ не писать: тогда конфиг загрузят и прежние ядра. Сохранённое прежним переключателем `true` перевести в «авто» |
| на Android ядро выполняло `ssh_server` у `tailscale`, `wrapper_path` у `openconnect`, `write_to_system` у `ntp` и outbound `tor` | они выключены, пока приложение их не разрешит: `setAllowedSecurityFeatures("tailscale.ssh_server")` (в Kotlin это функция верхнего уровня, из Java — `LibboxKt.setAllowedSecurityFeatures`) до запуска и до проверки конфига ([разрешения платформы](../SPECS/TASKS/219-SECURITY_FEATURES/SPEC.ru.md)) | разрешать только по действию пользователя, не из подписки и не из импорта |

### `v1.15.0-lx.1-rc.15` после rc.14

Публичный API libbox и `apiVersion` (`7`) не меняются. Новый ключ конфига один — `profile` у endpoint'а `wireguard` ([WARP через WireGuard](lx-config.ru.md#warp-через-wireguard-profile)); ключи не удаляются.

| rc.14 | rc.15 | Что сделать клиенту |
|---|---|---|
| при включённом `handshake_detour_warmup` рукопожатие на прямой линии шло при каждом открытии; в сети, которая его не пропускает, туннель не открывался никогда | после неудачной попытки (туннель не открылся или не проработал 30 с) следующая идёт наоборот, без рукопожатия или снова с ним; с удачной начинаются следующие открытия, до перезапуска ядра | ничего. Больше не советовать выключать ключ ради такой сети: ядро само пробует без рукопожатия. `false` по-прежнему выключает его совсем |

### `v1.15.0-lx.1-rc.14` после rc.13

Исправления к rc.13 на том же апстриме. Публичный API libbox и `apiVersion` (`7`) не меняются, ключи не удаляются.

| rc.13 | rc.14 | Что сделать клиенту |
|---|---|---|
| — | новый ключ узла `masque-client`: `handshake_detour_warmup`, `true` или `false`, без ключа — `true`. Узел проводит на прямой линии рукопожатие с WARP перед тем, как перевести туда соединение ([зачем](masque-explained.ru.md#15-страна-выхода--та-откуда-открыт-туннель)) | ничего: оно включено само. Переключатель показывать рядом с `handshake_detour`, без него ключ ни на что не влияет. Ядра до rc.14 ключ не знают, и конфиг с ним не загружается |
| имени сайта на прямой линии при `handshake_detour` не было | оно видно: это `tls.server_name`, по умолчанию `www.cloudflare.com` | там, где сеть это имя не пропускает, ставить другое — то, с которым открывается обычный узел WARP |
| проверка соединения называла причиной отклонённый запрос DNS типа HTTPS, хотя адрес был получен | называет место, где оборвалось само соединение | ничего |

### `v1.15.0-lx.1-rc.13` после rc.12

Исправления к rc.12 на том же апстриме. В libbox один новый вызов, `CommandClient.MatchRoute`; остальной публичный
API и `apiVersion` (`7`) не меняются, ключи не удаляются.
Клиенту, который переходит с rc.11, нужно сделать и всё из раздела rc.12 ниже.

| rc.12 | rc.13 | Что сделать клиенту |
|---|---|---|
| адрес IPv6 в `server` у `masque-client` с `handshake_detour`: ошибка загрузки | работает; нужен адрес IPv6 в `address`, без него `handshake_detour with an IPv6 server requires an IPv6 address in address: …` | разрешить в форме. Советовать `2606:4700:103::2` с портом 443, затем `2606:4700:104::2`; `2606:4700:103::3` и `2606:4700:102::2` не годятся. Сказать человеку, что IPv6 нужен и в его сети, и у jump-сервера, и что первая попытка может сорваться: узел повторит сам |
| при молчании через `handshake_detour` статус остаётся `up` | туннель может открываться до трёх раз подряд, всё это время состояние — `connecting` | в плохой сети не принимать `connecting` в 10–15 с за отказ |
| новые отказы `handshake_detour` | `move to the direct line: the server went silent after the first answer`; `the server has no IPv4 or IPv6 address: …`; `…; the server address is IPv6, the jump server has to support IPv6` | показать текст; если разбираете по тексту, добавить их |
| WireGuard и AmneziaWG молчали 15–20 с после возврата сети | здороваются заново сразу | убрать обход, если вы перезапускали ядро при смене сети |
| — | `MatchRoute`: какое правило и какой набор сработают для сайта, ответ запущенного ядра без подключения ([поля](lxd-grpc-api.ru.md#справочник-полей-сообщений)) | ничего или добавить проверку «какое правило сработает». Для приложений за TUN ставить `appDNS`; показывать `notEvaluated`: эти правила вычислить не удалось. Старое ядро отвечает `Unimplemented` |
| NetBird был только в AAR | endpoint и DNS-сервер `netbird` есть во всех сборках (`with_netbird`) | ничего. `setup_key` не вида UUID останавливает ядро на старте: `invalid setup key` |
| `lxd` завершался на опции, устаревшей в 1.14 | предупреждает; `sing-box run` по-прежнему завершается ([таблица выше](#конфиг-не-загружается)) | для `lxd` ничего |
| компилятор Kotlin для AAR брался из образа CI | запинен в `kotlin.version` | собирать из исходников этой версией, чтобы получить те же классы |

### `v1.15.0-lx.1-rc.12` после rc.11

WireGuard, AmneziaWG и Tailscale работают на новых апстримных библиотеках, `sing-wireguard` и `sing-tailscale`.
Формат на проводе, ключи узлов и состояние узла Tailscale прежние. `apiVersion` — `7`.

Не переносится одно состояние: `tailscaled.state`, запечатанный TPM официальным клиентом. Ядро откладывает его под
именем `tailscaled.state.corrupt-<время>`, и узел просит новый вход.

**Конфиг.**

| rc.11 | rc.12 | Что сделать клиенту |
|---|---|---|
| `capsule_include_context_id` у `masque-client` | ошибка загрузки: ``unknown field "capsule_include_context_id"`` с подсказкой ``renamed in 1.15: write `disable_capsule_context_id: true` instead of `false`, and remove the key instead of `true` `` | написать по подсказке. С `profile: cloudflare` не нужен ни тот, ни другой |
| `allowed_ips` у пира `wireguard` | действует, с предупреждением `` `allowed_ips` in WireGuard peers is deprecated in sing-box 1.15.0 and will be removed in sing-box 1.17.0 `` | убрать `["0.0.0.0/0", "::/0"]`: без ключа первый пир несёт все адреса. Списки уже и несколько пиров: [что писать](protocols-transports.ru.md#ключ-allowed_ips-устарел) |
| `lx.wg.buffers` | ничего не делает, предупреждение: `lx.wg.buffers (it has no effect: packet buffers are allocated by the size of the packet) is deprecated in sing-box 1.15.0 and will be removed in a future version.` | убрать блок |
| `derp_servers` у `tailcat`: `host`, `ipv4`, `ipv6`, `derp_port`, `cert_name` | ошибка загрузки, `unknown field` | адрес строкой или объект с `server`, `server_port`, `stun_port`, `tls` |
| в `detour`, `outbound`, `outbounds`, `default`, `final`, `download_detour`, `external_ui_download_detour` стоит тег | тег, как раньше, или объект `{"tag": "…", …}`, который ещё и выбирает пира WireGuard (`"peer"`) или exit node Tailscale (`"exit_node"`) | ничего, если конфиг пишете вы сами. Если читаете чужой конфиг, ждите в этих местах и объект |
| `certificate` и `certificate_path` вместе в `tls` у inbound'а: файл не учитывался | ошибка загрузки, `certificate is conflict with certificate_path`; так же с `key`, `client_certificate` и `ech.key` | оставить одно из двух |

Новые ключи: `tag` у пира WireGuard; `derp_dialer`, `derp_region`, `derp_servers`, `disable_control_derp_servers`,
`wireguard_dialer` у `tailscale`; `allowed_routes` в `users[]` у `masque-server` — сети, которые клиенту разрешено
объявлять. `advertise_routes`, `split_dns_domains`, `ike_proposals` и `esp_proposals` принимают и одно значение без
скобок.

`detour` у endpoint'а `tailscale`, как и раньше, несёт сервер управления, запросы сертификатов и DERP. Прямой путь до
пиров — это UDP, он, как и раньше, идёт мимо: через узел его ведёт `wireguard_dialer`. С `derp_dialer` DERP идёт
по этому ключу. Узел Tailscale, который всё отправляет через `jump`:

```json
{
  "type": "tailscale", "tag": "ts",
  "detour": "jump",
  "wireguard_dialer": { "detour": "jump" }
}
```

`derp_dialer.detour` без `derp_region` или `derp_servers` — ошибка загрузки:
`` `derp_dialer.detour` requires `derp_region` or `derp_servers` ``.

**Ошибки AmneziaWG видны при загрузке.** Раньше ошибка в `h1`–`h4`, `i1`–`i5` или в размере всплывала на старте узла, а
с `lazy_build` — на первом соединении. Теперь конфиг не загружается, а `CheckConfig` и `sing-box check` называют поле:
`amneziawg: h1 and h2 must not overlap`, `amneziawg: parse i1: tag <q>: unknown tag`
([все тексты](protocols-transports.ru.md#29-ошибки-валидации-дословно)). Один такой узел останавливает весь
конфиг, поэтому проверяйте узел при импорте.

**API и AAR.**

| rc.11 | rc.12 | Что сделать клиенту |
|---|---|---|
| у `AutoRedirectHandler` четыре метода | ещё один: `RedirectPacketFileDescriptor() (int32, error)` | обработчик отдаёт само ядро. Если вы передаёте его в привилегированный процесс через свою обёртку, добавьте метод в неё |
| `SendTaildropFiles(options, handler)` возвращает `TaildropSendSession`; приложение зовёт `WriteChunk` и `FinishFile` | `SendTaildropFiles(ctx, options, handler)` работает, пока файлы не отправлены, и возвращает ошибку; `TaildropSendSession` нет | отдавать данные в `ReadChunk(ctx, fileIndex, maxBytes)` обработчика; `OnFinish` нет, конец — возврат вызова |
| `active` у пира Tailscale: мы писали ему в последние секунды | с ним есть живая сессия WireGuard моложе 180 с | точка активности горит до трёх минут после трафика |
| `path` простаивающего пира Tailscale остаётся `DIRECT` | примерно через минуту после трафика меняется на `DERP` | не показывать это как потерю прямого пути |
| `SubscribeTaildropInbox` узла с `disable_taildrop` отдаёт пустой список | `FailedPrecondition`, `Taildrop is disabled on this node` | не подписываться, пока ключ стоит |
| `lastHandshakeUnix` у пира WireGuard после пробуждения — `0` | время последнего рукопожатия, пока его сессия годна, до 180 с | ничего |
| — | `localURL`, `supportsDeviceCode`, `deviceCode` в форме входа VPN, `RequestVPNDeviceCode` в libbox | по желанию |
| — | RPC NetBird, `SubscribeNetBirdStatus` и другие | ничего или показать узел: с rc.13 NetBird есть во всех сборках форка (`with_netbird`), человек может вписать endpoint `netbird` в конфиг сам |

Номера прежних полей в прото не менялись.

**Лог WireGuard.** Если вы ищете строки по тексту:

| rc.11 | rc.12 |
|---|---|
| `Sending handshake initiation` | `initiating handshake`, на повторе `retrying handshake` |
| `Received handshake response` | `handshake complete` |
| `Handshake did not complete after …` | `handshake timed out after … attempts, queued packets dropped: …` |
| `trigger=giveup, no traffic` | такой строки нет; о конце попыток говорит `handshake timed out after … attempts`, на уровне debug, если ни один пакет не ждал |
| `UDP bind has been updated` | `listening on UDP port …` |
| `WARP refused session … handshake started` | `WARP refused the session (refusal cf…), handshake started` |
| `Ignoring 16-byte datagram …` | `16-byte datagram … is not a refusal of the current session` |

Когда ядро само лечит мёртвый путь, в логе `rebound socket for self-heal (trigger=…, fresh port=…)`. Строки
`lx idle: …` и `lx endpoint: …` прежние.

**Сборка.** В `go.mod` программы, которая встраивает ядро как Go-модуль: добавить `replace` для `sing-wireguard` и
`sing-tailscale`, убрать для `wireguard-go` и `sing-quic`, `sing-tun` и `utls` оставить; направить на сабмодули
запиненного коммита.

### `v1.15.0-lx.1-rc.11` после rc.10

Конфиг и API прежние, `apiVersion` — `6`. Изменение касается узлов `masque-client` с `profile: cloudflare`.

| rc.10 | rc.11 | Что сделать клиенту |
|---|---|---|
| WARP не принял регистрацию: в `lastError` и в отказе соединению — `remote error: tls: unknown certificate` или `…registration-stale` | один текст на все случаи: `WARP refused the registration: it is deleted, or the key is not its own: <причина>` | искать в `lastError` `WARP refused the registration` и предлагать зарегистрировать устройство заново; прежние тексты, если вы их искали, остались после двоеточия |
| при таком отказе в `http3Error` — `HTTP/3 unavailable: … registration-stale` | `http3Error` не меняется: HTTP/3 не уступал HTTP/2 | брать причину из `lastError` |
| WARP ответил по HTTP/3 ошибкой, например 403: попытка не удалась | туннель сразу поднимается по HTTP/2, причина в `http3Error`: `unexpected status: 403 Forbidden` | ничего; пока `state` — `up`, не показывать `http3Error` как сбой |

Один отказ ещё не значит, что регистрации больше нет: ядро продолжает попытки. Прежде чем менять ключи, проверьте, что
`state` — не `up` и отказ повторяется. С `handshake_detour` перед текстом стоит тег jump-сервера:
`handshake through <тег>: WARP refused the registration: …` или `handshake detour <тег>: WARP refused the registration: …`.
[Что видно в журнале](masque-explained.ru.md#34-что-видно-в-журнале).

### `v1.15.0-lx.1-rc.10` после rc.9

В конфиге один новый ключ, `handshake_detour` (ниже); прежние конфиги загружаются. `apiVersion` прежний, `6`.

| rc.9 | rc.10 | Что сделать клиенту |
|---|---|---|
| состояние узла WARP видно только в журнале | `GetMasqueStatus(tag)` в gRPC и libbox | показать в карточке узла `masque-client`, поля ниже |
| соединение через `masque-client`, `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client`, пока туннель поднимается, сразу получает `endpoint is not ready yet` | соединение ждёт туннель, до 15 с; отказ приходит, когда попытка не удалась или 15 с кончились: [кто и сколько ждёт](lx-connection-path.ru.md#пока-туннель-поднимается-соединение-ждёт) | убрать свою паузу перед первым запросом после старта, если она была; `endpoint is not ready yet` на соединении показывать как ошибку |
| замер узла-туннеля, который ещё поднимается, возвращает «не готов» | то же; но группа `urltest` проверяет такой узел ещё раз через 5, 15 и 30 секунд, и его задержка появляется в потоке групп | не считать узел мёртвым по первому «не готов»; свой замер (`URLTestOutbound`) повторить самому, ядро его не повторяет |
| выбор группы после старта и смены сети не меняется до плановой проверки | может смениться через 5, 15 или 30 секунд: [в каких режимах](lx-urltest.ru.md#5-как-группа-проверяет-узлы) | читать выбранный узел из потока групп |
| WARP ждёт HTTP/3 5 секунд, потом бросает его и идёт по HTTP/2 | через 3 секунды HTTP/2 стартует рядом, туннель поднимает первый ответивший | ничего; версию показывает `transport` |
| `GetOutboundConfig` у QUIC-узла отдаёт до двух записей изменения `mtu_align` | до трёх: добавилась `disable_chrome_parrot` | не рассчитывать на две записи |

**Поля `GetMasqueStatus`** (в gRPC — с маленькой буквы, `state`; в libbox — `State`, `HTTP3Error`):

| Поле | Что в нём |
|---|---|
| `state` | `connecting` — туннель поднимается; `up` — открыт; `down` — попытка не удалась или туннель оборвался, идёт пауза; `asleep` — спит без трафика, проснётся при обращении |
| `transport`, `connectedSinceUnix` | версия HTTP (`h3`, `h2`, `h1`) и время открытия; заполнены только при `up` |
| `lastError`, `lastErrorUnix` | последняя ошибка туннеля; после удачного подъёма остаётся, поэтому сравнивайте её время с `connectedSinceUnix` |
| `http3Error`, `http3ErrorUnix` | почему HTTP/3 уступил HTTP/2, например `HTTP/3 unavailable: no answer in 3s` |

Спрашивайте его, пока открыта карточка узла, и после неудачного замера: `connecting` значит «ещё поднимается», `down` —
причина в `lastError`. `asleep` — не ошибка. Туннель вызов не открывает и не будит. Подробно —
[справочник полей](lxd-grpc-api.ru.md#справочник-полей-сообщений).

**Строки журнала**, если клиент их разбирает или показывает:

- причина отката на HTTP/2 — `tunnel established over h2 (h3 failed: HTTP/3 unavailable: no answer in 3s)`:
  [все строки WARP](masque-explained.ru.md#34-что-видно-в-журнале);
- `urltest: <группа> <узел> is not ready, rechecks follow`, затем `… is ready: <задержка>` или `… is still not ready, it waits for the next run`;
- `mtu_align: <узел> chrome parrot turned off: …` и `… chrome parrot packet of … bytes does not fit …`:
  [размер пакета Hysteria2](lx-block.ru.md#lxdetourmtu_align--выравнивание-mtu-и-размера-пакета-по-пути).

#### Открытие WARP через другой узел: `handshake_detour`

В конфиге один новый ключ, `handshake_detour`; прежние конфиги загружаются. `apiVersion` прежний, `6`.

| rc.9 | rc.10 | Что сделать клиенту |
|---|---|---|
| узел WARP даёт страну выхода собственной сети пользователя | с `handshake_detour` на узле `masque-client` туннель открывается через другой узел, jump-сервер, и страна выхода — страна того узла: [как работает и чего стоит](protocols-transports.ru.md#313-открытие-через-другой-узел--handshakedetour) | дать выбор узла в настройках узла WARP; предупредить, что этот узел нужен при каждом открытии туннеля |
| `GetMasqueStatus` не говорит, через какой узел открыт туннель | поле `handshakeDetour` (в libbox `HandshakeDetour`): тег того узла, пока `state` — `up`; в остальное время и без ключа пусто | показать в карточке узла |
| туннель открывается около 0,3 с | с ключом около 1 с, на линии, которая не пропускает крупные пакеты, около 3 с, в худшем случае около 10 с; всё это время `state` — `connecting`, неудачная попытка даёт `down` | не принимать долгий `connecting` за отказ |

**Ключ** `handshake_detour` — строка: тег исходящего, группы или endpoint'а того же конфига. Действует только вместе с
`profile: cloudflare`. Конфиг не загружается, когда:

| Случай | Текст |
|---|---|
| нет `profile: cloudflare` | `handshake_detour requires profile: cloudflare` |
| на том же узле `detour` | `handshake_detour conflicts with detour: the traffic of the node goes directly` |
| `version` — 1 или 2 | `handshake_detour requires HTTP/3: remove version …` |
| `server` — адрес IPv6, а в `address` его нет | `handshake_detour with an IPv6 server requires an IPv6 address in address: …` |
| тег никого не называет | `handshake_detour: unknown outbound/endpoint tag: …` |
| тег — сам узел, или путь того узла идёт через него | `handshake_detour is the endpoint itself`, `handshake_detour goes through the endpoint itself: a -> b -> warp` |

Удаляя или переименовывая узел, поменяйте его тег и в `handshake_detour`. Что линия не пропускает крупные пакеты, статус не
показывает, об этом есть строка INFO в журнале. Причины неудачного открытия — в `lastError`.
