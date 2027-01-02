[English](README.md) · **Русский**

# sing-box-lx — sing-box с дополнительными протоколами и возможностями

[![Последний релиз](https://img.shields.io/github/v/release/Leadaxe/sing-box-lx?label=release)](https://github.com/Leadaxe/sing-box-lx/releases/latest)
[![Загрузки](https://img.shields.io/github/downloads/Leadaxe/sing-box-lx/total)](https://github.com/Leadaxe/sing-box-lx/releases)
[![Go-тулчейн](https://img.shields.io/badge/Go-1.27.5-00ADD8?logo=go&logoColor=white)](go.version)
[![Лицензия: GPL-3.0](https://img.shields.io/github/license/Leadaxe/sing-box-lx)](LICENSE)

Ядро для VPN-клиентов и роутеров. Подключается к серверам Xray, AmneziaWG, Cloudflare WARP и AdGuard TrustTunnel. Полностью совместимо с обычным sing-box: тот же формат конфига, то же имя программы. Его используют [десятки клиентов, панелей и скриптов для роутеров](docs-lx/consumers.ru.md).

Релизы апстрима вливаются в форк по мере выхода. Дополнительные возможности включаются build-тегами и полями конфига: пока их нет, эти возможности выключены. Исправления ошибок sing-box действуют всегда.

**[Интерактивная карта архитектуры →](https://leadaxe.github.io/sing-box-lx/?lang=ru)** показывает путь трафика через ядро: входы, стек TUN, маршрутизацию, DNS, внутренний NAT, выходы и связь с Android-приложением. На карте семь сценариев по шагам, у каждого шага есть ссылка на код. Карта описывает линию 1.15.

Проект бесплатный и развивается в свободное время. Если он вам полезен, **[поддержите его](docs-lx/donate.ru.md)**.

## Что добавляет форк

- [REALITY](#reality-работает-с-актуальными-серверами-xray-включая-постквантовый-x25519mlkem768) работает с актуальными серверами Xray. С v26.7.11 они по умолчанию отвергают клиента с версией ниже `26.3.27`, с v26.9.8 — ещё и клиента без постквантового ключа `X25519MLKEM768`.
- [AmneziaWG](#amneziawg-20-и-3x-работают-на-обычном-wireguard-endpoint) работает в сетях, где обычный WireGuard распознают и отбрасывают. Он меняет вид пакетов и может отправить перед рукопожатием пакет QUIC, как у браузера.
- [MASQUE](#cloudflare-warp-подключается-через-masque-по-http3-или-http2) подключает Cloudflare WARP по HTTP/3, а в сетях, где фильтруется UDP 443, сам переходит на HTTP/2.
- [Сон туннелей](#простаивающие-wireguard-туннели-на-android-засыпают): на Android неиспользуемые узлы WireGuard засыпают. Их сокеты закрываются, а таймеры не будят радио и не тратят батарею.
- [Демон `lxd`](#демон-lxd-управляет-ядром-удалённо) управляет ядром на роутере или сервере. Если ядро не запускается с новым конфигом, демон возвращает последний рабочий и остаётся на связи.
- [gRPC-API](#состояние-ядра-доступно-по-grpc) передаёт приложению состояние ядра: группы, цепочки, правила, DNS-запросы и путь каждого соединения. Разбирать логи не нужно.
- [`urltest`](#urltest-балансирует-по-пулу-или-держит-один-узел-до-отказа) распределяет соединения по нескольким серверам. Если один сервер отказал, соединение откроется через другой.
- [Имитация плохой сети](#имитация-плохой-сети-без-root): ядро само создаёт потери, задержки и обрывы, чтобы проверить, как приложение ведёт себя на плохой связи. Root не нужен.

## Оглавление

- [Скачать и установить](#скачать-и-установить)
- [Фичи](#фичи)
- [Кто использует](#кто-использует)
- [Для приложений и прошивок](#для-приложений-и-прошивок)
- [Как форк синхронизируется с апстримом](#как-форк-синхронизируется-с-апстримом)
- [Известные проблемы и частые вопросы](#известные-проблемы-и-частые-вопросы)
- [Документация](#документация)
- [Карта репозитория](#карта-репозитория)
- [Поддержать проект](#поддержать-проект)
- [Лицензия](#лицензия)

## Скачать и установить

Бинари лежат в **[GitHub Releases](https://github.com/Leadaxe/sing-box-lx/releases/latest)**; в каждом релизе есть `SHA256SUMS`. Архивы называются `sing-box-<версия>-<цель>`, расширение — `.zip` у Windows и `.tar.gz` у остальных.

| Где работает | Цель | Примечания |
|---|---|---|
| Windows x64 / ARM64 | `windows-amd64`, `windows-arm64` | `libcronet.dll` из архива держите рядом с `sing-box.exe` — его загружает outbound `naive` |
| Windows 7, 32 бита | `windows-386-legacy-windows-7` | без `naive` и `lxd` |
| macOS 13 и новее, Intel / Apple silicon | `darwin-amd64`, `darwin-arm64` | `naive` вкомпонован, рядом с бинарём ничего не нужно |
| macOS 10.13–12, Intel | `darwin-amd64-legacy-macos-10.13` | без `naive` |
| Linux и роутеры: OpenWrt, Keenetic, AsusWRT Merlin | `linux-amd64`, `linux-arm64`, `linux-armv7`, `linux-mipsle-softfloat`, `linux-386`, `linux-riscv64` | статические musl-сборки, glibc не нужен |
| Роутеры на big-endian MIPS (OpenWrt `mips_24kc`) | `linux-mips-softfloat` | без `naive` |
| Роутеры с маленьким flash-оверлеем | `linux-arm64.upx`, `linux-mipsle-softfloat.upx` | 17 МБ на flash вместо 75–90 МБ; бинарь распаковывается в память при каждом старте |
| Android-приложения | `libbox-<версия>.aar` (SDK 24), `libbox-legacy-<версия>.aar` (SDK 21) | библиотека `libbox` для приложения, не само приложение; в legacy нет `naive` |

Если нужно готовое приложение, а не ядро, возьмите [singbox-launcher](https://github.com/Leadaxe/singbox-launcher) для десктопа или [LxBox](https://github.com/Leadaxe/LxBox) для Android: оба поставляются с этим ядром. На OpenWrt [скрипт установки](scripts-lx/openwrt/README.ru.md) скачивает бинарь, проверяет checksum и настраивает демон.

В готовые бинари не входит SSTP из обычного sing-box, в Android-библиотеку — USB/IP и Clash API.

SFA (sing-box for Android) с этим ядром собирает участник сообщества в [megapro17/sing-box-lx-clients](https://github.com/megapro17/sing-box-lx-clients/releases); здесь эти сборки не делаются и не проверяются.

### Сборка из исходников

```bash
git clone --recurse-submodules https://github.com/Leadaxe/sing-box-lx
cd sing-box-lx
make -f Makefile.lx lx-build        # → ./sing-box, версия вида X.Y.Z-lx.N
make -f Makefile.lx lx-check        # сборка и проверка примеров конфигов в lx-test/config/
```

- **`--recurse-submodules` обязателен.** `go.mod` заменяет четыре зависимости форк-сабмодулями: `sing-wireguard`, `sing-tailscale`, `sing-tun` и `utls`. Пятый сабмодуль, `wireguard-go`, нужен только тестам. Клон без сабмодулей не компилируется.
- **Теги.** `make -f Makefile.lx lx-print-tags` печатает набор. В него входят теги апстрима, среди них `with_tailscale`, `with_netbird` и VPN-клиенты `with_openvpn`, `with_openconnect` и `with_ikev2`, и теги форка `with_xhttp`, `with_awg`, `with_lx_command`, `with_lxd`, `with_lx_chain`, `with_trusttunnel`, `with_lx_impair`. `with_sstp` есть только в AAR. Тега `with_gvisor` в 1.15 нет: все туннели работают на TCP/IP-стеке sing-tun. Апстримный `Makefile` не тронут.
- **Тулчейн.** Версия Go запинена в [`go.version`](go.version), её читают CI и релиз; патченый Go апстрима берут только сборки для Windows 7 и macOS 10.13–12. Версия апстрима, на которой стоит форк, — в [`upstream.version`](upstream.version).
- **Android.** `make -f Makefile.lx lx-libbox` собирает оба AAR апстримным `sing-ffi` (нужны `jq`, JDK и Android NDK). В AAR нет `clash_api`, `usbip` и `lxd`: Android-приложение управляет ядром через нативный `CommandClient`.

## Фичи

Все поля и значения по умолчанию описаны в [docs-lx/lx-config.ru.md](docs-lx/lx-config.ru.md), устройство протоколов — в [docs-lx/protocols-transports.ru.md](docs-lx/protocols-transports.ru.md), спеки фич — в [SPECS/FEATURES](SPECS/FEATURES/README.ru.md).

### REALITY работает с актуальными серверами Xray, включая постквантовый X25519MLKEM768

Серверы с Xray v26.9.8 и новее принимают только ClientHello с гибридным key share `X25519MLKEM768` перед `X25519`. Без него подключение заканчивается ошибкой `reality verification failed`. Ядро отправляет гибридный ключ на отпечатках `chrome`, `firefox` и `safari` (пресеты Firefox 148 и Safari 26.3). То же делает `chrome_155` из форка [utls-lx](https://github.com/Leadaxe/utls-lx), но его нужно указать явно.

Обычный sing-box отправляет гибридный ключ с v1.14.5, но объявляет версию клиента `1.8.2`. Xray v26.7.11 и новее её отвергает, если на сервере не задан `minClientVer`. Форк объявляет `26.3.27`, даёт задать `key_share` и `client_version` для каждого узла и умеет разрезать ClientHello под REALITY ([подробнее об отличиях](docs-lx/xray-protocols-explained.ru.md#29-от-ванильного-reality-форк-отличают-версия-клиента-и-две-настройки)).

```jsonc
"tls": {
  "enabled": true, "server_name": "www.apple.com",
  "utls": { "enabled": true, "fingerprint": "chrome" },
  "reality": { "enabled": true, "public_key": "<base64url>", "short_id": "0123abcd",
               "key_share": "" }   // "" = как несёт отпечаток · "classical" · "hybrid"
}
```

Ограничения:

- Гибридный ClientHello весит 1,7 КБ и уходит двумя TCP-сегментами. Если сеть теряет второй, задайте `"fragment": "record"` в блоке `tls` или используйте `detour`.
- Для сервера старше v26.9.8 в такой сети можно поставить `key_share: classical`.
- Отпечатки `edge`, `ios`, `android`, `360` и `qq` не содержат гибридного ключа, актуальный Xray их отвергает. Используйте `chrome`, `firefox` или `safari`.
- Постквантовые подписи REALITY из Xray (`pqv` / ML-DSA-65) и `spiderX` не поддерживаются.

Без build-тега (внутри `with_utls`) · проверено на стенде с Xray v26.9.9 и старше, `firefox` и `safari` — в реальной работе · [фича](SPECS/FEATURES/017-REALITY/FEATURE.ru.md) · [конфиг](docs-lx/lx-config.ru.md#7-reality-key_share--гибридный-или-классический-clienthello)

### XHTTP подключается к серверам Xray поверх TLS, REALITY или без TLS

XHTTP («splithttp») — транспорт Xray, который передаёт трафик VLESS обычными HTTP-запросами. Поддерживаются режимы `auto`, `packet-up`, `stream-up` и `stream-one`, а `xmux` переиспользует соединения. Версия HTTP зависит от узла: с REALITY всегда HTTP/2, без TLS — HTTP/1.1, с TLS по умолчанию HTTP/2. Для TLS её меняет `tls.alpn` со значением `["h3"]` или `["http/1.1"]`.

```jsonc
"transport": { "type": "xhttp", "host": "example.com", "path": "/xhttp", "mode": "auto" }
```

Ограничения: реализован только клиент, `downloadSettings` из Xray не поддерживается. Если настройки не совпадают с сервером, узел не отвечает и не сообщает об ошибке. Что проверить в этом случае, описано в [protocols-transports.ru.md §1.11](docs-lx/protocols-transports.ru.md#111-диагностика).

`with_xhttp` · проверено на живых серверах Xray; `stream-one` под REALITY — на устройстве · [фича](SPECS/FEATURES/002-XHTTP/FEATURE.ru.md)

### VLESS `encryption` добавляет постквантовый слой внутри VLESS

Если на сервере Xray задан `decryption`, узел отвечает только клиенту с полем `encryption`. Это поле включает слой шифрования `mlkem768x25519plus` между VLESS и транспортом. Он не зависит от TLS и REALITY.

```jsonc
{ "type": "vless", "uuid": "…", "encryption": "mlkem768x25519plus.native.0rtt.<ключ ML-KEM-768>" }   // нет поля или "none" = выключено
```

Ограничения: реализован только клиент, на сервере нужен Xray.

Без build-тега · проверено на устройстве: узлы подписки, которые не отвечали, подключились · [фича](SPECS/FEATURES/012-VLESS_ENCRYPTION/FEATURE.ru.md) · [конфиг](docs-lx/lx-config.ru.md#6-vless-encryption--постквантовый-слой)

### AmneziaWG 2.0 и 3.x работают на обычном WireGuard-endpoint

AmneziaWG меняет размеры пакетов и заголовки, по которым сеть узнаёт WireGuard. Endpoint `wireguard` принимает все параметры amneziawg-go v3.1: мусорные пакеты, паддинг, изменённые типы заголовков, пакеты-приманки `i1`–`i5` и защиту заголовка AWG 3.x. Поля `awg.conf` переносятся в него один к одному. Приманку можно не писать вручную: её собирают ключи `id`, `ip` и `ib`. С `ip: quic` ядро перед каждым рукопожатием отправляет QUIC Initial с целым ClientHello браузера.

```jsonc
{
  "type": "wireguard",                              // … обычные поля wireguard …
  "jc": 10, "jmin": 50, "jmax": 100,
  "s1": 20, "s2": 20, "s3": 60, "s4": 60,
  "h1": 1, "h2": 2, "h3": "1000-2000", "h4": 4,     // значение или диапазон "N-M"
  "id": "www.google.com", "ip": "quic", "ib": "chrome"   // или написанный вручную "i1"; одно исключает другое
}
```

Ограничения: `s1`–`s4`, `h1`–`h4` и `header_protection_key` из AWG 3.x должны точно совпадать с сервером, иначе он не ответит на рукопожатие. Мусорные пакеты и приманки задаются только на отправляющей стороне. Без AWG-полей это обычный WireGuard-endpoint.

`with_awg` · проверено на живых серверах AWG 2.0 и 3.1; с `ip: quic` Cloudflare WARP подключился в LTE-сети, где обычный WireGuard не подключался · [фича](SPECS/FEATURES/003-AWG/FEATURE.ru.md) · [справочник](docs-lx/protocols-transports.ru.md#2-amneziawg-203x-awg2-awg3) · [примеры маскировки](SPECS/TASKS/009-WIRESOCK_MASQUERADE_PROFILES/EXAMPLES.ru.md) · [как устроен AmneziaWG](docs-lx/amneziawg-explained.ru.md)

### Cloudflare WARP подключается через MASQUE по HTTP/3 или HTTP/2

MASQUE подключает WARP там, где не отвечает его WireGuard-endpoint. Endpoint `masque-client` передаёт IP-пакеты по CONNECT-IP ([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)). Сначала он пробует HTTP/3. Если тот отказал или молчит 3 секунды, запускается HTTP/2 по TCP 443, и туннель поднимает первый ответивший. После смены сети HTTP/3 пробуется снова.

Сам endpoint апстримный, форк добавляет к нему:

- Короткую форму для WARP. С `profile: cloudflare` достаточно указать два ключа регистрации, остальное ядро подставит само.
- Выбор страны выхода (`handshake.detour`). WARP выпускает трафик в стране, откуда к нему подключились. С этим ключом туннель открывается через ваш узел в другой стране, а трафик потом идёт напрямую, мимо этого узла. Страна выхода остаётся страной узла. [Как это работает и что для этого нужно](docs-lx/masque-explained.ru.md#15-страна-выхода--та-откуда-открыт-туннель).
- Сон в простое (`lx.masque.idle_timeout`). Туннель закрывается и поднимается на следующем пакете.
- Работу в сетях с меньшим размером пакета. По HTTP/3 ядро просит у серверов меньшие пакеты TCP по IPv6, пока не узнает, что путь пропускает полные. Иначе WARP их выбрасывает и страницы зависают.
- Очередь приёма. С `"lx": { "masque": { "receive_queue": 512 } }` закачки через `tun` по HTTP/3 быстрее примерно на 15 %, а память растёт на величину до 0,7 МБ на загруженный туннель. Эту настройку мы рекомендуем; без неё приём работает как в апстриме.

```jsonc
{
  "type": "masque-client", "tag": "warp",   // в endpoints[]
  "server": "162.159.198.2", "server_port": 443,
  "profile": "cloudflare",
  "private_key": "<base64 DER EC>", "public_key": "<base64 DER PKIX>",
  "address": ["172.16.0.2/32", "2606:4700:110:...::/128"]
  // "version": 2                           — сразу HTTP/2 (TCP 443), без попытки HTTP/3
}
```

Ограничения:

- Ядро не регистрирует устройство в WARP, ключи и адреса нужно получить в клиентском приложении или конвертере.
- Узел с `"type": "masque"` не загружается (`unknown outbound type: masque`). Перепишите его по [таблице перехода](docs-lx/protocols-transports.ru.md#310-переход-с-outboundа-masque).
- HTTP-прокси в `detour` передаёт только TCP, поэтому туннель через него поднимается по HTTP/2.
- Сон рвёт открытые соединения: после пробуждения WARP их сбрасывает.
- MASQUE не связан с ключами *маскировки* AmneziaWG (`id`, `ip`, `ib`).

Для HTTP/3 нужен `with_quic` · проверено на живом WARP по HTTP/3 и HTTP/2 на роутере (OpenWrt arm64) · [фича](SPECS/FEATURES/009-MASQUE_WARP/FEATURE.ru.md) · [конфиг](docs-lx/lx-config.ru.md#4-masque--cloudflare-warp) · [справочник](docs-lx/protocols-transports.ru.md#3-masque-connect-ip--warp) · [как устроен MASQUE](docs-lx/masque-explained.ru.md)

### TrustTunnel работает клиентом и сервером

Ядро подключается к серверу AdGuard TrustTunnel и само может быть таким сервером; в обоих случаях в конфиге стоит `type: trusttunnel`. Протокол передаёт соединения через `CONNECT` с Basic-авторизацией поверх HTTP/2 (TLS, uTLS) или HTTP/3 (QUIC). Каждое TCP-соединение занимает отдельный стрим, UDP идёт кадрами `_udp2`. На узел открывается одна сессия, в простое она ничего не отправляет. Inbound соблюдает лимиты официального сервера и отвечает на пробы кодом 404.

Ограничения: с `quic: true` uTLS недоступен. Для остальных протоколов серверной части в форке нет, на сервере нужен Xray или AmneziaWG.

`with_trusttunnel` · проверено на стенде с официальными сервером 1.1.0 и клиентом 1.1.11 и на реальном подключении · [фича](SPECS/FEATURES/018-TRUSTTUNNEL/FEATURE.ru.md) · [справочник](docs-lx/protocols-transports.ru.md#6-trusttunnel-outbound-и-inbound) · [как устроен TrustTunnel](docs-lx/trusttunnel-protocols-explained.ru.md)

### `sniff_guard` защищает узлы с маскировочным SNI от перенаправления

Некоторые роутеры и промежуточные серверы читают имя сайта из первого пакета и отправляют соединение на этот сайт, а не на ваш сервер. Так работает Xray с `sniffing.destOverride`. Узлы REALITY и WARP с маскировочным SNI за таким роутером или релеем не подключаются. `lx.sniff_guard` не даёт прочитать имя: разрезает ClientHello, выдерживает паузу или отправляет байт-приманку перед QUIC Initial. Сервер получает то же рукопожатие. По результатам соединений ядро запоминает, на каких путях защита нужна.

Ограничения: защита выключена, пока в блоке не задан `method`.

Без build-тега · проверено на loopback-стендах против сниффера Xray · [фича](SPECS/FEATURES/019-SNIFF_GUARD/FEATURE.ru.md) · [конфиг](docs-lx/lx-block.ru.md#lxsniff_guard--защита-от-перенаправления-по-sni)

### `lx.fast_fail` сразу отказывает, если узел не может передать соединение

Получив отказ, программа сразу переходит к следующему адресу сайта. Без этого ключа TCP-соединение за правилом `sniff` принимается раньше, чем ядро узнаёт, что узел его не передаст, и тут же рвётся. `lx.fast_fail` отвечает отказом на первый пакет в четырёх случаях:

- у узла нет адреса этой версии IP;
- адрес назначения не входит в `allowed_ips` узла;
- узел не передаёт TCP или UDP;
- проба показала, что у сервера прокси-узла нет IPv6.

```jsonc
"lx": { "fast_fail": true },
"route": { "rules": [ { "action": "sniff", "tcp_lookahead": { "ip_version": [6] } } ] }   // TCP по IPv6 проверяется до сниффинга
```

Ограничения: по умолчанию выключено. Проба IPv6 открывает через узел TLS-соединения к адресам публичных DNS, её отключает `"ipv6_probe": false`.

Без build-тега · [фича](SPECS/FEATURES/023-FAST_FAIL/FEATURE.ru.md) · [конфиг](docs-lx/lx-block.ru.md#lxfast_fail--отказ-программе-если-выход-не-довезёт-соединение) · [как отказ доходит до приложения](docs-lx/lx-connection-path.ru.md)

### `chain` ведёт трафик через несколько серверов подряд

На каждом месте цепочки может стоять узел, selector или `urltest`. Когда группа выбирает другой узел, путь меняется вместе с ней. При загрузке конфига ядро задаёт каждому узлу после входного `detour` на предыдущий хоп, в том числе узлам внутри групп. Копии узлов не создаются, поэтому группа проверяет задержку на том же пути, по которому идёт трафик. К этим узлам применяются выравнивание MTU и фильтры strip из `lx.detour`.

```jsonc
{
  "type": "chain", "tag": "via-three",
  "outbounds": ["selector-in", "selector-mid", "selector-exit"],   // вход → выход
  "rewrite": { "wireguard": { "mtu": 1200 } }                      // merge-patch по типу узла, только позиции ≥ 1
}
```

Путь соединения показывают `detourList` и `GetChainStatus`, изменённый конфиг узла — `GetOutboundConfig`. Задержку каждого хопа измеряет URLTest по тегам `<tag>#0`, `<tag>#1` и далее.

Ограничения: узел или группа на позиции ≥ 1 может входить только в одну цепочку. Для второй цепочки нужна копия под другим тегом, а копии WireGuard-узла — ещё и свой ключ. Узел с фиксированным локальным портом (`listen_port`) работает только входом.

`with_lx_chain` · проверено на живых стендах, в том числе с WireGuard внутри цепочки · [фича](SPECS/FEATURES/015-CHAIN/FEATURE.ru.md) · [конфиг](docs-lx/lx-chain.ru.md)

### `urltest` балансирует по пулу или держит один узел до отказа

В sing-box `urltest` всегда выбирает узел с наименьшей задержкой. В форке у группы три режима:

- `mode: fastest` (по умолчанию) берёт самый быстрый узел. Если соединение через него не открылось, ядро один раз пробует другой узел. Когда вторая попытка удалась, первый узел получает штраф; после трёх штрафов группа предпочитает ему узлы без проблем.
- `mode: balancer` распределяет соединения по пулу живых узлов. Каждый сайт остаётся на своём узле.
- `mode: failover` берёт первый живой узел из списка `outbounds`. Когда он отказывает, группа переходит к следующему, а когда снова отвечает — возвращается к нему.

Если в `fastest` задать `tolerance: false`, группа держит один узел, пока он не откажет, и проверяет только его.

Имена режимов `least_test` (`fastest`) и `round_robin` (`balancer`) тоже принимаются, но ядро пишет предупреждение при старте.

В режиме `balancer` отказ одного сервера не прерывает работу:

- Если узел отказывает в подключении, соединение открывается через соседний, а сам узел уходит из пула меньше чем за секунду.
- Если узел принимает соединения и молчит, новые соединения обходят его с 5-й секунды. Из пула он уходит примерно через 41 с после начала молчания.
- Место выбывшего сразу занимает запасной узел. Плановая проверка держит в запасе `max(⌈pool/2⌉, 1)` живых узлов.
- Если сайт закрыт для одного узла, он открывается через другой узел пула. Остальной трафик остаётся на своих узлах.

Сон телефона, смена Wi-Fi и обрыв у провайдера пул не меняют: узел выбывает, только если не ответил на свою пробу, а контрольный узел ответил. Пока не отвечает ни один узел, пауза между проверками растёт: 15, 30, 60, 120 с.

```jsonc
{ "type": "urltest", "tag": "auto", "outbounds": ["node-a", "node-b", "node-c", "node-d"],
  "mode": "balancer", "balancer": { "pool": 3 } }   // по умолчанию один сайт — один узел
```

Ограничения:

- Восстановление по отказам соединений работает только в `balancer`.
- Соединения, которые попали на замолчавший узел в первые 5 с, теряются.
- Отказы UDP не переносят сайт на другой узел.
- Если платформа не сообщила о смене сети (так бывает с Modern Standby на Windows), живой узел может один раз выбыть из пула. Он возвращается сам.
- Состояние пула для интерфейса (`GetPool`) есть только в сборке с `with_lx_command`.

Сколько балансировка стоит на одно соединение, показывают [замеры](SPECS/TASKS/019-URLTEST/HISTORY.md#task-138-implementation-report).

Без build-тега · проверено на устройстве на пуле из нескольких узлов · [фича](SPECS/FEATURES/007-URLTEST_BALANCE/FEATURE.ru.md) · [руководство](docs-lx/lx-urltest.ru.md#самовосстановление-пула) · [`failover`](docs-lx/lx-urltest.ru.md#4-failover--первый-живой-узел-по-порядку-списка)

### Группа DNS-серверов работает, если один из них недоступен

Запись `dns.servers[]` с `type: group` объединяет несколько DNS-серверов в один. Режимы `stable`, `fastest` и `parallel` задают, кого из них опрашивать. Сервер, который ответил ошибкой, группа на время обходит. Локальные имена можно задать в `hosts`, для них запрос в сеть не отправляется.

```jsonc
{ "type": "group", "tag": "dns-public", "mode": "stable", "servers": ["dns-cf", "dns-google", "dns-quad9"] }
```

Без build-тега · [фича](SPECS/FEATURES/013-DNS_GROUP/FEATURE.ru.md) · [руководство](docs-lx/lx-dns-group.ru.md)

### Снифферы узнают WireGuard, OpenVPN, IKE, Tailscale и SIP за роутером

Роутер может отправлять VPN-туннели и SIP-звонки устройств своей сети по разным правилам: туннели — через один outbound, звонки — напрямую. Для этого в действии `sniff` и в правилах `protocol` есть имена `wireguard`, `openvpn`, `ike`, `tailscale-disco` и `sip`. Протокол определяется по первому пакету потока. Эти снифферы стоят перед сниффером bittorrent, поэтому WireGuard не получает лейбл `bittorrent`.

Снифферы `openvpn`, `ike` и `sip` добавил форк, `wireguard` и `tailscale-disco` есть в апстриме. Форк узнаёт ещё и пакеты WireGuard с ненулевым `reserved`, какие отправляет WARP, а под именем `bittorrent` — Mainline DHT, поиск пиров торрент-клиентов.

Ограничения: обфусцированные туннели (AmneziaWG с изменёнными заголовками) и RTP не распознаются. Направляйте их по `ip_cidr` сервера.

Без build-тега · [фича](SPECS/FEATURES/016-SNIFF/FEATURE.ru.md) · [руководство](docs-lx/lx-sniff.ru.md)

### Простаивающие WireGuard-туннели на Android засыпают

sing-box держит узлы WireGuard и AmneziaWG поднятыми вместе с сокетом и таймерами, даже если ими не пользуются. Форк усыпляет простаивающие. Три уровня сна задают ключи `suspend`, `suspend_reachable` и `teardown` в `lx.wg.idle`. С первых двух уровней узел просыпается без задержки, если после последнего рукопожатия прошло меньше трёх минут, и за один RTT, если больше. После `teardown` его приходится собирать заново. Что освобождает каждый уровень, описано в [lx-energy.ru.md](docs-lx/lx-energy.ru.md).

Ограничения: усыпление есть только в AAR. Десктопный бинарь игнорирует ключи `lx.wg.idle`, пишет одно предупреждение и держит все endpoint'ы поднятыми. Активная группа `fastest` проверяет всех участников и будит спящих; с `tolerance: false` она проверяет только рабочий узел.

`with_lx_idle_suspend` · проверено на устройстве · [фича](SPECS/FEATURES/008-ENERGY/FEATURE.ru.md)

### Демон `lxd` управляет ядром удалённо

`sing-box lxd` запускает ядро внутри демона. Порт управления принадлежит демону, поэтому он доступен до старта ядра и остаётся доступен, если новый конфиг не работает.

```bash
sing-box lxd --state-dir ./lxd-state -c config.json
```

- **Конфиг применяется с откатом.** `POST /admin/apply` проверяет новый конфиг. Если ядро с ним не стартует, демон возвращается к последнему рабочему.
- **Для всего нужен один порт.** По gRPC читают состояние и логи, через REST `/admin/*` управляют.
- **Клиенты подключаются по mTLS.** Демон сам выпускает сертификаты. Для регистрации он печатает одноразовое приглашение, дальше узнаёт клиента по сертификату.
- **Демон показывает состояние машины.** Доступны загрузка CPU по ядрам, память, температура, диски, интерфейсы и справочник «IP → устройство».
- **Наборы правил и гео-базы загружаются по имени.** `PUT /admin/resources/{name}` отвергает набор, который ядро не сможет прочитать. Прежняя копия хранится, пока ядро не стартует с новой.
- **Ядро обновляется командой на Linux-роутерах и macOS.** `sing-box lxd update` скачивает релизный архив, сверяет его с `SHA256SUMS`, атомарно подменяет бинарь и перезапускает службу. Если новый бинарь не запустился, возвращается прежний. На роутере с маленькой флешкой включается режим малого места.
- **Демон ставится службой.** На macOS и Windows это происходит автоматически. На Linux (systemd, OpenWrt / procd) демон печатает готовые команды и сам на диск ничего не пишет; для OpenWrt есть [скрипт установки](scripts-lx/openwrt/README.ru.md).

Ограничения: демона нет в сборке для Windows 7 и в AAR.

`with_lxd` · проверено на macOS, скрипты для OpenWrt — на роутерах · [фича](SPECS/FEATURES/014-LXD_DAEMON/FEATURE.ru.md) · [руководство оператора](docs-lx/lxd-daemon.ru.md) · [VPN на отдельном SSID на OpenWrt](docs-lx/openwrt-vpn-ssid.ru.md)

## Кто использует

Во всех продуктах работает одно ядро с одним форматом конфига. Ссылки подписок в поля конфига каждый продукт переводит сам.

- **Десктоп** — [singbox-launcher](https://github.com/Leadaxe/singbox-launcher) поставляется с этим бинарём и может запускать его как `lxd`.
- **Android** — [LxBox](https://github.com/Leadaxe/LxBox) встраивает `libbox.aar`; F-Droid собирает LxBox из исходников с sing-box-lx как библиотекой.
- **Роутеры** — панели и скрипты для Keenetic / Netcraze, OpenWrt и Asus Merlin ставят ядро или встраивают его как Go-модуль.
- **Другие клиенты** — независимые клиенты для десктопа, Android и платформ Apple пинят релиз или форкают ядро; документация ядра Hiddify называет sing-box-lx и utls-lx источником своих REALITY `key_share`, режимов DNS-группы и браузерных TLS-отпечатков.
- **Дистрибутивы** — пакет `sing-box` в ALT Linux собирается с `with_xhttp` и `with_awg`.

Полный список со ссылками — **[docs-lx/consumers.ru.md](docs-lx/consumers.ru.md)**, состояние на 2026-12-20.

## Для приложений и прошивок

В sing-box-lx есть то, что нужно авторам клиентов и прошивок:

- Приложение получает [по gRPC](#состояние-ядра-доступно-по-grpc) список соединений, DNS-запросы и состояние узлов.
- Ядро [имитирует потери, задержки и обрывы сети](#имитация-плохой-сети-без-root), чтобы проверить приложение без root и отдельного стенда.
- У демона `lxd` есть [HTTP API для веб-панели роутера](#api-демона-для-веб-панели-роутера-и-хуки-прошивки). При старте и остановке ядра он запускает скрипты прошивки.
- [Любую ветку](#сборка-любой-ветки-и-проверка-конфигов) можно собрать на GitHub и поставить на устройство до релиза.

### Состояние ядра доступно по gRPC

Приложение получает состояние ядра напрямую, без разбора логов и без порта Clash API. На десктопе, сервере и роутере его отдаёт демон `lxd` по gRPC, в библиотеке для Android и iOS — `CommandClient` из libbox. Поля в обоих случаях одинаковы, поэтому один код интерфейса подходит и для телефона, и для удалённого роутера.

- **Соединения.** Таблица соединений обновляется потоком. Для каждого видны путь через группы и цепочки (`detourList`) и сработавшее правило (`GetRules`). Соединения и DNS-запросы, которые отвергло правило, приходят в том же потоке, если клиент их запросил. Соединение можно закрыть.
- **DNS.** Каждый запрос с ответами и цепочкой CNAME (`SubscribeDNSQueries`).
- **Группы и узлы.** `GetGroups`, слоты балансировщика с `live` / `dead` / `quarantined` и переведёнными сайтами (`GetPool`), цепочки (`GetChainStatus`), DNS-группы, состояние endpoint'ов WireGuard / AmneziaWG и Tailscale по тегу.
- **Пробы по запросу.** `URLTestOutbound` измеряет задержку одного узла и не меняет записи групп. `GetURLViaOutbound` показывает внешний адрес узла. `MatchRoute` говорит, какое правило маршрутизации и какой набор сработают для сайта, не подключаясь к нему.
- **Ядро целиком.** Конфиг в исходном и собранном виде (`GetRunningConfig`, `GetEffectiveConfig`, `GetOutboundConfig`), лог ядра, память, горутины, трафик.

```text
SubscribeConnections{interval: 1s}       → таблица соединений с путём каждого
SubscribeDNSQueries{includeAnswers: true} → DNS-запросы с цепочками CNAME
GetPool{tag}                             → слоты балансировщика и их состояние
```

Те же вызовы, кроме `MatchRoute`, доступны из терминала. Форк добавляет к апстримной команде `sing-box api` подкоманды `group pool`, `connection-test`, `connection refused`, `peers`, `tailscale peers`, `dns clear-cache` и `impair` ([справочник команд](docs-lx/lx-cli.ru.md)).

Ограничения: без тега `with_lx_command` вызовы форка отвечают `Unimplemented`.

`with_lx_command` · этим пользуется LxBox · [фича](SPECS/FEATURES/006-OBSERVABILITY/FEATURE.ru.md) · [API](docs-lx/lxd-grpc-api.ru.md)

### Имитация плохой сети без root

Outbound `impair` ухудшает канал внутри ядра на десктопе, роутере или телефоне. С ним балансировщик, failover или новый транспорт проверяют на живых серверах, а netem, root и отдельный стенд не нужны. Виды помех и расписание задаёт конфиг, а с одинаковым `seed` помехи повторяются от прогона к прогону. `impair` ставят под прокси-узел, и он портит путь до сервера в обе стороны:

- ограничение скорости с очередью, задержка, джиттер и скачки скорости;
- потери датаграмм пачками (модель Гилберта); в TCP потеря останавливает поток, как повторная передача;
- случайные остановки всей линии и обрывы по расписанию: один раз или по кругу, без ответа или со сбросом соединений;
- отдельные помехи для части трафика: одного сайта, порта, каждого N-го соединения или доли UDP-потоков. Чтобы различать сайты, `impair` ставят над узлом;
- готовые профили `dsl`, `lte-walk`, `wifi-lossy` и свои в `lx.impair_profiles`; смена `profile` меняет всю линию.

```jsonc
{ "type": "impair", "tag": "line-a", "seed": 1, "start": "first_use", "schedule_repeat": "2m",
  "link_params": { "profile": "lte-walk" },
  "sublinks": [ { "match": { "domain_suffix": "example.org" }, "link_params": { "loss": "30%" } } ],
  "schedule": [ { "at": "60s", "link_params": { "outage": true, "reset": true } },
                { "at": "70s", "link_params": { "outage": false } } ] }
```

Помехи можно менять во время прогона, не перезапуская ядро и не сбрасывая состояние групп. Линию меняют `sing-box api impair set` или вызов `SetImpair` по gRPC, расписание — `ScheduleImpair`. Как реагируют пул и соединения, видно через тот же API:

```bash
sing-box api impair set line-a '{"link_params": {"outage": true, "reset": true}}'   # оборвать линию сейчас
sing-box api group pool auto                                                        # что сделал балансировщик
sing-box api impair set line-a '{"link_params": {"profile": "dsl"}}'                 # дальше ровная линия
```

`with_lx_impair` есть в релизных бинарях и в AAR, размер сборки с ним больше на 150 КБ. Без `"type": "impair"` в конфиге он ничего не делает, а с ним ядро при старте предупреждает в логе, что канал ухудшен намеренно.

Ограничения: входящий трафик ухудшается уже после реальной сети, поэтому сервер видит время туда-обратно без ухудшения.

[руководство с рецептами для `balancer` и `failover`](docs-lx/lx-impair.ru.md#рецепты-для-испытаний-балансировки) · [фича](SPECS/FEATURES/020-IMPAIR/FEATURE.ru.md)

### API демона для веб-панели роутера и хуки прошивки

Панель роутера может работать через API демона `lxd`, своего агента на устройство ставить не нужно. Порт и mTLS те же, что у gRPC:

- **Устройства в сети.** `GET /admin/clients-info` по адресу в LAN находит имя, MAC, SSID и интерфейс устройства. `PUT /admin/clients-info/labels/{key}` сохраняет имя, которое задал оператор.
- **Состояние машины.** `GET /admin/host` — CPU по ядрам, память, датчики температуры, диски, дескрипторы; `GET /admin/host/interfaces` — счётчики и скорости каждого интерфейса; `GET /admin/stats` — трафик и соединения ядра.
- **Команды обслуживания.** В `daemon.json` задают именованные команды (`"update": "/usr/bin/sing-box lxd update"`), `POST /admin/commands/{name}` запускает их по имени. Передать команде параметры клиент не может. Вывод и код выхода читают через тот же API.
- **Профилирование.** `/admin/pprof` отдаёт heap, goroutine, CPU и trace с удалённой машины.

Через хуки прошивка добавляет свои правила файрвола и маршруты, когда поднимается TUN. Демон запускает скрипты из `<state-dir>/hooks/` на событиях `pre_start`, `post_start`, `post_reload` и `post_stop`. В переменных окружения он передаёт событие и причину (`LXD_EVENT`, `LXD_REASON`), а также интерфейс, адрес и MTU TUN (`LXD_TUN_INTERFACE`, `LXD_TUN_ADDRESS`, `LXD_TUN_MTU`). Если `pre_start` завершился с ошибкой, ядро не стартует. Результат последнего запуска каждого хука виден в `/admin/status`.

```sh
#!/bin/sh
# <state-dir>/hooks/post_start
nft add rule inet fw4 forward iifname "$LXD_TUN_INTERFACE" accept
```

Ограничения: демона нет в AAR и в сборке для Windows 7. На Windows он не запускает хуки и предупреждает о ключе `hooks`.

[руководство оператора](docs-lx/lxd-daemon.ru.md) · [хуки](docs-lx/lxd-daemon.ru.md#6a-хуки-демон-вызывает-скрипты-админа-при-смене-состояния-ядра) · [фича](SPECS/FEATURES/014-LXD_DAEMON/FEATURE.ru.md)

### Сборка любой ветки и проверка конфигов

Workflow `lx-build.yml` собирает любую ветку или тег этого репозитория: бинарь, Linux musl, Android AAR или Apple xcframework. Так правку можно поставить на устройство до релиза:

```bash
gh workflow run lx-build.yml -f target=android-aar -f branch=<ветка>
make -f Makefile.lx lx-check      # сборка и sing-box check каждого конфига из lx-test/config/
```

## Как форк синхронизируется с апстримом

```
upstream/stable  ──merge──►  lx  =  upstream  +  правки // lx  +  lx-файлы  +  4 форк-сабмодуля
                                     │
                                     └─►  тег vX.Y.Z-lx.N  ──►  lx-release.yml  ──►  GitHub Release
```

- **Каждый релиз `upstream/stable` вливается вручную, без ребейза.** Ветку `lx` не перезаписывают через force-push. Отставание считают только от `upstream/stable`. Линия 1.15 находится в ветке `lx-1.15` поверх `upstream/testing`, пока апстрим не переведёт 1.15 в `stable`.
- **Код форка отделён от кода апстрима.** Новый код лежит в своих файлах за build-тегами. Правки в апстримных файлах помечены `// lx:`, их список выдаёт `grep -rn "// lx:"`. Путь Go-модуля остаётся `github.com/sagernet/sing-box`.
- **Четыре зависимости форкнуты, в каждой апстрим и несколько коммитов:** [sing-wireguard-lx](https://github.com/Leadaxe/sing-wireguard-lx) (изменения в WireGuard для AmneziaWG и WARP), [sing-tailscale-lx](https://github.com/Leadaxe/sing-tailscale-lx) (путь до пира, вход с новым ключом), [sing-tun-lx](https://github.com/Leadaxe/sing-tun-lx) (восстановление accept-loop, возврат `rp_filter` при закрытии auto-redirect, предел простоя полузакрытого соединения в splice), [utls-lx](https://github.com/Leadaxe/utls-lx) (пресет `chrome_155`, освобождение состояния рукопожатия после него). Сам AmneziaWG реализован в ядре, тесты сверяют его с портом референса [wireguard-go-awg2-lx](https://github.com/Leadaxe/wireguard-go-awg2-lx).
- **Исправления апстрима временные.** Каждое покрыто тестом и записано в [реестр HOTFIXES](SPECS/FEATURES/004-HOTFIXES/FEATURE.ru.md) вместе с условием, при котором его снимают.
- **Релизы.** Теги `vX.Y.Z-lx.N` — стабильные, `-rc.N` / `-alpha.N` / `-beta.N` — пререлизы. Процедура — [раннбук релиза](docs-lx/lx-release-runbook.ru.md); заметки — [`docs-lx/releases/`](docs-lx/releases/); инженерный лог — [lx-changelog.md](docs-lx/lx-changelog.md).
- **Правила и спеки открыты.** Общие правила — в [CONSTITUTION](SPECS/CONSTITUTION.ru.md), состояние фич — в [`SPECS/FEATURES`](SPECS/FEATURES/README.ru.md), задачи — в [`SPECS/TASKS`](SPECS/README.ru.md). Как предложить фичу и оформить PR, описано в [CONTRIBUTING.ru.md](CONTRIBUTING.ru.md).

Форк развивает клиентскую часть: outbound'ы и endpoint'ы. Единственный добавленный inbound — `trusttunnel`.

## Известные проблемы и частые вопросы

### Xray Mux.Cool — не `multiplex` из sing-box

`mux` в Xray (Mux.Cool) и блок `multiplex` в sing-box — разные протоколы. `multiplex` использует sing-mux (`smux` / `yamux` / `h2mux`) и работает, только если на сервере стоит sing-box с включённым multiplex. Xray-сервер его не понимает, и узел перестаёт пропускать трафик. Поэтому `mux` из Xray-ссылки или подписки не переводите в `multiplex`, а отбрасывайте. На UDP это не влияет: `vless`-outbound по умолчанию упаковывает его в XUDP, см. `packet_encoding` в справочнике [VLESS outbound](https://sing-box.sagernet.org/en/docs/configuration/outbound/vless/).

### REALITY: `reality verification failed` после обновления Xray на сервере

Поставьте отпечаток `chrome`, `firefox` или `safari` и оставьте `key_share` пустым, подробнее — в разделе [REALITY](#reality-работает-с-актуальными-серверами-xray-включая-постквантовый-x25519mlkem768). Если рукопожатие висит без ошибки, сеть теряет второй сегмент ClientHello: добавьте `"fragment": "record"` в блок `tls` или `detour`. Таблица симптомов — [xray-protocols-explained.ru.md §2.7](docs-lx/xray-protocols-explained.ru.md#27-типичные-отказы).

## Документация

| Тема | Документ |
|---|---|
| Указатель документации | [docs-lx/README.ru.md](docs-lx/README.ru.md) — все документы раздела и вопрос, на который отвечает каждый |
| Карта архитектуры | [leadaxe.github.io/sing-box-lx](https://leadaxe.github.io/sing-box-lx/?lang=ru) — интерактивная: слои ядра, путь пакета, сценарии по шагам со ссылками на код; линия 1.15 |
| Обзор конфигурации | [docs-lx/lx-config.ru.md](docs-lx/lx-config.ru.md) — все фичи, их ключи и значения по умолчанию, с примерами |
| Все поля в одном конфиге | [docs-lx/lx-config-example.ru.md](docs-lx/lx-config-example.ru.md) — справочник с комментариями для генераторов конфига |
| Корневой блок `lx` | [docs-lx/lx-block.ru.md](docs-lx/lx-block.ru.md) — глобальные ключи форка: `wg`, `masque`, `trusttunnel`, `detour`, `sniff_guard`, `fast_fail`, `impair_profiles` |
| Группы и цепочки | [lx-urltest.ru.md](docs-lx/lx-urltest.ru.md) · [lx-chain.ru.md](docs-lx/lx-chain.ru.md) · [lx-dns-group.ru.md](docs-lx/lx-dns-group.ru.md) |
| Протоколы и транспорты | [docs-lx/protocols-transports.ru.md](docs-lx/protocols-transports.ru.md) — XHTTP, AmneziaWG, MASQUE, REALITY, VLESS `encryption`, TrustTunnel в деталях |
| Как устроены протоколы Xray | [docs-lx/xray-protocols-explained.ru.md](docs-lx/xray-protocols-explained.ru.md) — REALITY, Vision, XHTTP, VLESS `encryption`: механика, примеры Xray ↔ sing-box-lx |
| Как устроен AmneziaWG | [docs-lx/amneziawg-explained.ru.md](docs-lx/amneziawg-explained.ru.md) — три слоя обфускации, бюджет MTU, `awg.conf` ↔ endpoint |
| Размер пакета в туннеле | [docs-lx/mtu-ipv6-quic.ru.md](docs-lx/mtu-ipv6-quic.ru.md) — MTU, IPv6 и QUIC: одно правило для всех типов узлов, что ядро подстраивает само, указатель по симптомам |
| Как устроен MASQUE | [docs-lx/masque-explained.ru.md](docs-lx/masque-explained.ru.md) — путь пакета, HTTP/3 и HTTP/2, профиль WARP, размер пакета, простой и пробуждение, типовые сбои |
| Какие серверы WARP отвечают | [docs-lx/warp-servers-2027-01.ru.md](docs-lx/warp-servers-2027-01.ru.md) — адреса и порты для WireGuard, HTTP/3 и HTTP/2, замер из трёх сетей |
| Как устроен TrustTunnel | [docs-lx/trusttunnel-protocols-explained.ru.md](docs-lx/trusttunnel-protocols-explained.ru.md) — формат на проводе, модель сессии, outbound и inbound |
| Руководство по энергии | [docs-lx/lx-energy.ru.md](docs-lx/lx-energy.ru.md) — уровни сна, `tolerance: false`, конфиг для мобильного клиента |
| Снифферы | [docs-lx/lx-sniff.ru.md](docs-lx/lx-sniff.ru.md) |
| Путь соединения через ядро | [docs-lx/lx-connection-path.ru.md](docs-lx/lx-connection-path.ru.md) — два прохода правил, сниффинг, отказ и обрыв, `lx.fast_fail` |
| Руководство оператора `lxd` | [docs-lx/lxd-daemon.ru.md](docs-lx/lxd-daemon.ru.md) |
| API состояния ядра | [docs-lx/lxd-grpc-api.ru.md](docs-lx/lxd-grpc-api.ru.md) — вызовы и поля для демона и Android-AAR; [lx-observability.ru.md](docs-lx/lx-observability.ru.md) — методы `CommandClient`, которые добавляет форк |
| Командная строка | [docs-lx/lx-cli.ru.md](docs-lx/lx-cli.ru.md) — `sing-box api` для работающего ядра и `sing-box tools` |
| Эмуляция плохой сети | [docs-lx/lx-impair.ru.md](docs-lx/lx-impair.ru.md) — ключи `impair`, профили, расписания, рецепты |
| Разбор OpenWrt | [docs-lx/openwrt-vpn-ssid.ru.md](docs-lx/openwrt-vpn-ssid.ru.md) · [скрипты установки](scripts-lx/openwrt/README.ru.md) |
| Кто использует ядро | [docs-lx/consumers.ru.md](docs-lx/consumers.ru.md) |
| Релизы | [заметки к релизам](docs-lx/releases/) · [lx-changelog.md](docs-lx/lx-changelog.md) · [раннбук релиза](docs-lx/lx-release-runbook.ru.md) |
| Референсные ядра | [docs-lx/lx-reference-cores.ru.md](docs-lx/lx-reference-cores.ru.md) — где искать ответы по wire-протоколу |
| Spec Kit | [SPECS/FEATURES](SPECS/FEATURES/README.ru.md) · [SPECS/TASKS](SPECS/README.ru.md) · [CONSTITUTION](SPECS/CONSTITUTION.ru.md) · [CONTRIBUTING](CONTRIBUTING.ru.md) |
| sing-box | [SagerNet/sing-box](https://github.com/SagerNet/sing-box) · [документация](https://sing-box.sagernet.org/) — платформа, на которой построено ядро: протоколы, маршрутизация, TUN-стек, `libbox` |
| Происхождение протоколов | [XTLS/Xray-core](https://github.com/XTLS/Xray-core) (XHTTP, REALITY, VLESS encryption) · [amnezia-vpn/amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go) · [Cloudflare WARP / MASQUE](https://developers.cloudflare.com/warp-client/) |

## Карта репозитория

| Путь | Назначение |
|------|------------|
| `Makefile.lx` | сборка с lx-набором тегов и версией `-lx`: `lx-build`, `lx-check`, `lx-print-tags`, `lx-libbox`, `lx-proto`, `lx-docs-check` |
| `.github/workflows/lx-ci.yml`, `lx-release.yml`, `lx-build.yml` | CI, релиз по тегам `v*-lx.*`, сборщик по запросу для каждой ветки |
| `SPECS/`, `docs-lx/` | Spec Kit и документация форка (EN + RU) |
| `lx-test/`, `scripts-lx/openwrt/` | примеры конфигов и живые стенды; роутерный установщик `lxd` |
| `transport/v2rayxhttp/`, `option/v2ray_xhttp.go` | XHTTP |
| `transport/wireguard/`, `option/wireguard_awg.go`, `submodules/sing-wireguard` | AmneziaWG, самолечение и статус пиров WireGuard |
| `protocol/wireguard/*_lx.go` | сон, ленивая сборка и ручной выключатель WireGuard-endpoint'ов |
| `protocol/tailscale/*_lx.go`, `submodules/sing-tailscale` | статус, вход и Taildrop у Tailscale |
| `protocol/masque/` (`*_lx.go`), `transport/masque/` (`*_lx.go`), `option/masque_client_lx.go`, `common/lxmss/` | MASQUE / CONNECT-IP: профиль WARP, сон и меньшие сегменты TCP по IPv6 у `masque-client` |
| `route/fast_fail*_lx.go` | `lx.fast_fail` |
| `transport/trusttunnel/`, `protocol/trusttunnel/`, `option/trusttunnel.go` | TrustTunnel |
| `protocol/chain/`, `option/chain_lx.go` | `chain` |
| `protocol/impair/`, `option/impair_lx.go` | `impair` |
| `common/tls/` (`*_lx*`), `submodules/utls` | key share REALITY, фрагментация, пресеты отпечатков |
| `common/sniff/*_lx.go` | снифферы |
| `dns/transport/group/`, `common/dnstrack/` | группа DNS и трасса запросов за `SubscribeDNSQueries` |
| `experimental/libbox/`, `daemon/` (правки `lx:`), `lxd/` | расширения `CommandClient` и демон |
| `submodules/sing-tun` | форк-сабмодуль для TUN-стека |

## Поддержать проект

sing-box-lx бесплатный, платных функций в нём нет. Как помочь проекту деньгами или без них — **[docs-lx/donate.ru.md](docs-lx/donate.ru.md)**.

## Лицензия

**GPL-3.0**, унаследована от sing-box. Правки форка помечены `// lx` и распространяются под той же лицензией. Это неофициальный форк, не аффилированный с SagerNet.
