# FEATURE 001 — BUILD_CI_CD — сборка, пайплайны, релиз

> 🌐 English version: **[FEATURE.md](FEATURE.md)**.

| Поле | Значение |
|------|----------|
| Тип | Процессная фича (инфраструктура форка) |
| Слой | `Makefile.lx`, `.github/workflows/lx-*.yml` |
| Состояние | ✅ Работает; релизы выходят |

## Назначение

Фича описывает, чем форк собирается и как выпускается. Инфраструктура у форка своя: набор
build-тегов, таргеты для роутеров на musl, релизный пайплайн и зеркало сборочного тулчейна.

Всё наше живёт в отдельных файлах: `Makefile.lx` рядом с `Makefile`, `lx-*.yml` рядом
с апстримными workflow. Дифф против апстримной инфраструктуры остаётся нулевым, а мержи —
дешёвыми.

## Как устроено сейчас

### Build-теги

`LX_TAGS` в `Makefile.lx` — набор тегов апстрима по умолчанию без `with_sstp`,
плюс `with_ccm`, `with_ocm`, `with_purego` и наши фичи. Текущий список печатает `make -f Makefile.lx lx-print-tags`:

```
with_quic, with_dhcp, with_wireguard, with_utls, with_clash_api,
with_naive_outbound, with_purego, badlinkname, tfogo_checklinkname0, grpcnotrace,
with_xhttp, with_awg, with_lx_command, with_lxd, with_openvpn,
with_openconnect, with_ikev2, with_lx_chain, with_tailscale,
with_netbird, with_trusttunnel, with_acme, with_ccm, with_ocm, with_cloudflared,
with_usbip, with_lx_impair
```

С апстрима 1.15 тега `with_gvisor` нет: все туннели (WireGuard и AWG, Tailscale, OpenVPN, OpenConnect,
IKEv2) работают на собственном TCP/IP-стеке sing-tun (`tun.Go`), а форк-сабмодуль `submodules/gvisor`
([SPEC 048](../../TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.ru.md)) снят. В сборку идут четыре форк-сабмодуля:
`sing-wireguard`, `sing-tailscale`, `sing-tun`, `utls`. Пятый, `wireguard-go`, нужен только тестам AmneziaWG.

У мобильной библиотеки набор свой: `LX_FFI_TAGS_REMOVE` и `LX_FFI_TAGS_ADD` в `Makefile.lx` поверх
апстримного `experimental/libbox/ffi.json`. Он расходится намеренно:
`with_clash_api` остаётся в десктопных и CLI-сборках, где внешние дашборды ходят по Clash REST,
и отсутствует в AAR (см. [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.ru.md));
`with_usbip` в AAR тоже отсутствует: это серверный USB/IP, в клиентских конфигах он не встречается;
`with_lx_idle_suspend` есть только в мобильной библиотеке (см. [ENERGY](../008-ENERGY/FEATURE.ru.md)).

`with_purego`, `badlinkname` и `tfogo_checklinkname0` требуют `-checklinkname=0` в `LX_LDFLAGS`,
без него линковка падает.

### Версия Go

Версия тулчейна — в `go.version` в корне (`go1.27.5`). Это единственный источник истины: её читают
шаги `setup-go` в `lx-*.yml` и F-Droid, когда собирает AAR из исходников
([SPEC 049](../../TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.ru.md)). Два legacy-таргета собираются своим
пропатченным Go: Windows 7 и macOS 10.13.

> ⚠️ В `go.mod` стоит `1.26.0`: это языковой минимум, а не тулчейн. AAR, собранный на Go 1.24,
> теряет все quic-go-аутбаунды на части вендорских Android-ядер
> ([SPEC 044](../../TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.ru.md)). Версию берите из
> `go.version`.

`.github/setup_go_for_windows7.sh` общему пину не следует. Это апстримный файл, версию в нём бампает
апстрим, а патчи MetaCubeX существуют только для ветки `release-branch.go1.26`; скрипт пинит
`1.26.12`. При бампе `go.version` сверяйте `VERSION=` в скрипте вручную.

### Таргеты

| Платформа | Особенность |
|-----------|-------------|
| Windows ×3 | amd64 и arm64 с `libcronet.dll` в архиве (purego; версию пинит `go.mod`); 386 для Windows 7, без `naive` |
| macOS ×3 | amd64 и arm64 на macOS-раннере с CGO и статическим `libcronet`: darwin-dylib у cronet нет, поэтому без CGO `naive` не работает. Отдельная сборка amd64 для macOS 10.13, без `naive` |
| Linux musl ×6 | amd64, arm64, armv7, mipsle-softfloat, 386 (`GO386=sse2`), riscv64. Статические сборки для роутеров (AsusWRT, OpenWrt, Keenetic) без зависимости от `libdl.so.2`, с `naive` |
| Linux mips-softfloat | Роутеры на big-endian MIPS; чистый Go, без `naive` |
| UPX-копии ×2 | `linux-arm64.upx.tar.gz` и `linux-mipsle-softfloat.upx.tar.gz` на каждом теге, включая rc, для роутеров с маленьким overlay и без USB. Шаг необязательный: UPX 5.2.1 с проверкой sha256, затем `version` под qemu-user; сбой даёт `::warning::` и релиз не блокирует. `lxd update` сохраняет сжатый вариант ([SPEC 129](../../TASKS/129-LXD_UPDATE/SPEC.ru.md)) |
| AAR ×2 | Android-библиотека для LxBox: `libbox` и `libbox-legacy` (минимальный SDK 21, без `naive`) |

### Пайплайны

| Workflow | Что делает |
|----------|------------|
| `lx-ci.yml` | Дешёвый гейт на каждый push и pull request в `lx` и ветки `lx-*`: vet и gofmt, тесты пакетов из списка, нативная сборка с полным `LX_TAGS` и `sing-box check` примеров конфига. Коммиты, которые трогают только документацию, пропускаются (`paths-ignore` включает `SPECS/**`) |
| `lx-build.yml` | Артефакты по требованию из любой ветки: AAR, Apple xcframework, бинарь linux/amd64, linux-musl |
| `lx-release.yml` | Релиз по тегу: все таргеты таблицы выше. Сразу останавливается, если тег указывает на другой коммит |
| `lx-musl-toolchain-mirror.yml` | Заливает Chromium musl-тулчейн в release-ассет |

Авто-ребейза нет: синк — ручной merge `upstream/stable`, дрейф меряется по
[ранбуку релиза](../../../docs-lx/lx-release-runbook.ru.md).

С зеркалом тулчейна релиз не зависит от `snapshot.debian.org`, который периодически отдаёт 503,
и от `actions/cache`, который промахивается, потому что кеш привязан к тегу. Порядок источников:
`actions/cache` → наше зеркало → `snapshot.debian.org`.

> ⚠️ После бампа `CRONET_GO_VERSION` в зеркале нет тулчейна новой версии, и релиз снова зависит от
> `snapshot.debian.org`. Запустите `lx-musl-toolchain-mirror.yml` вручную.

### Релиз

Release notes берутся из `docs-lx/releases/v<версия>.md`: это текст на двух языках по шаблону
`docs-lx/releases/TEMPLATE.md`, обязательный для stable-тегов. Если файла нет, пайплайн берёт секцию
`#### v<версия>` из `docs-lx/lx-changelog.md`; пререлизам этого хватает. Заголовок должен совпадать
точно, иначе на странице релиза будет только ссылка на changelog.

- **Сверяйте заметки перед тегом.** Каркас генерируется по коммитам, и работы, которая попала
  в ветку после его сборки, в нём нет.
- **Пушьте ветку раньше тега**, иначе релизный тег окажется впереди ветки.
- **Пушьте с токеном из `gh auth token` в URL**: обычный `git push origin` останавливается на
  запросе имени пользователя.

## Задачи фичи

| Задача | Роль | Статус |
|--------|------|--------|
| [001 — FORK_BOOTSTRAP](../../TASKS/001-FORK_BOOTSTRAP/SPEC.ru.md) | Remotes, ветка, `Makefile.lx`, версия `-lx`, скелет CI | C |
| [004 — BUILD_CI_RELEASE](../../TASKS/004-BUILD_CI_RELEASE/SPEC.ru.md) | Теги, дешёвый CI, релизный пайплайн, поставка libcronet; workflow авто-ребейза, удалён 2026-12-10 | C |
| [006 — LINUX_MUSL_STATIC_ROUTER_BUILDS](../../TASKS/006-LINUX_MUSL_STATIC_ROUTER_BUILDS/SPEC.ru.md) | Статические musl-сборки под роутеры | C |
| [023 — MUSL_TOOLCHAIN_MIRROR](../../TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.ru.md) | Зеркало Chromium musl-тулчейна в release-ассете | C |
| [044 — ANDROID_AAR_GO124_QUIC_DEAD](../../TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.ru.md) | AAR на Go 1.24 ломал quic-go-аутбаунды (hysteria2, tuic, masque по h3) на части Android-ядер; Go 1.24 для AAR запрещён | D |
| [049 — GO_TOOLCHAIN_PIN_FILE](../../TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.ru.md) | `go.version` — единый источник версии Go-тулчейна для CI и F-Droid | C |
| [067 — LXD_BUILD_TAG_SPLIT](../../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.ru.md) | Демон lxd за своим тегом `with_lxd`; командные RPC остаются за `with_lx_command` (общая с [LXD_DAEMON](../014-LXD_DAEMON/FEATURE.ru.md)) | C |

## Документация

Ритуал релиза по шагам — [docs-lx/lx-release-runbook.ru.md](../../../docs-lx/lx-release-runbook.ru.md).

## Особенности сопровождения

- **Прогоняйте `gofmt -l` по lx-файлам перед коммитом.** Линтер CI это проверяет, `go vet` — нет.
- **Проверяйте дрейф апстрима до тега**, см. [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.ru.md).
- **Релиз ядра — задача этого репозитория.** LxBox потребляет его через `libbox.version`
  и собственных релизов ядра не выпускает.
