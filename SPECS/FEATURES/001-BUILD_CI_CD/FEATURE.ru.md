# FEATURE 001 — BUILD_CI_CD — сборка, пайплайны, релиз

> 🌐 English version: **[FEATURE.md](FEATURE.md)**.

| Поле | Значение |
|------|----------|
| Тип | Процессная фича (инфраструктура форка) |
| Слой | `Makefile.lx`, `.github/workflows/lx-*.yml` |
| Состояние | ✅ Работает; релизы выходят |

Чем форк собирается и как выпускается. Отдельная фича, потому что у форка
инфраструктура своя: свой набор build-тегов, свои таргеты (роутеры на musl),
свой релизный пайплайн и свои источники зависимостей.

## Как устроено сейчас

**Принцип: нулевой дифф против upstream-инфраструктуры.** Всё наше живёт
в отдельных файлах — `Makefile.lx` рядом с `Makefile`, `lx-*.yml` рядом
с апстрим-workflow. Это условие дешёвых мержей.

### Build-теги

`LX_TAGS` (`make -f Makefile.lx lx-print-tags` — источник правды) — набор
тегов апстрима по умолчанию плюс `with_naive_outbound` с `with_purego` и наши
фичи:

```
with_quic, with_dhcp, with_wireguard, with_utls, with_clash_api,
with_naive_outbound, with_purego, badlinkname, tfogo_checklinkname0,
with_xhttp, with_awg, with_lx_command, with_lxd, with_openvpn,
with_openconnect, with_ikev2, with_lx_chain, with_tailscale,
with_trusttunnel, with_acme, with_ccm, with_ocm, with_cloudflared,
with_usbip, with_lx_impair
```

С апстрима 1.15 тега `with_gvisor` нет: все туннели (WireGuard/AWG, Tailscale,
OpenVPN, OpenConnect, IKEv2) работают на собственном TCP/IP-стеке sing-tun (`tun.Go`),
форк-сабмодуль `submodules/gvisor` ([048](../../TASKS/048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.ru.md))
снят. Форк-сабмодулей четыре: `wireguard-go`, `sing-tun`, `utls`, `sing-quic`.

⚠️ **Два набора тегов расходятся намеренно.** `with_clash_api` остаётся
в desktop/CLI (внешние дашборды ходят по Clash REST) и убирается **только
из AAR**; так же из AAR убран `with_usbip` (серверный USB/IP, в клиентских
конфигах не встречается) — см. [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.ru.md).

⚠️ `with_purego` и `badlinkname` требуют `-checklinkname=0` в `LX_LDFLAGS`,
иначе линковка падает.

### Версия Go

⚠️ **Версия тулчейна — в `go.version` в корне** (`go1.27.5`), это единственный
источник правды: её читают все шаги `setup-go` в `lx-*.yml`
(см. [049](../../TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.ru.md)). Снаружи её же
читает F-Droid, собирая AAR из исходников.

⚠️ **Не брать версию из `go.mod`** — там `1.26.0`, языковой floor, а не тулчейн.
Сборка AAR на Go 1.24 убивает все quic-go-аутбаунды на вендорских
Android-ядрах — см. [044](../../TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.ru.md).

⚠️ **`setup_go_for_windows7.sh` живёт своей жизнью.** Это upstream-файл (версию
в нём бампает upstream), а патчи MetaCubeX существуют только для ветки
`release-branch.go1.26` — следовать общему пину он не может. Сейчас значения
совпадают; **при бампе `go.version` сверять `VERSION=` в скрипте вручную.**

ℹ️ Полный lx-набор тегов собирается на пинованном тулчейне из `go.version`. Прежнее ограничение
«`badlinkname` требует Go 1.24.x» снято: после upstream-перегейта `badtls`
на `go1.25 && badlinkname` линковка проходит (на go1.24 `badtls` теперь
заглушка, а AAR на go1.24 запрещён вовсе).

### Таргеты

| Платформа | Особенность |
|-----------|-------------|
| Desktop ×6 | Обычные кросс-сборки |
| Linux musl ×6 | amd64 / arm64 / armv7 / mipsle-softfloat / 386 (`GO386=sse2`) / riscv64 — **статика** для роутеров (AsusWRT, OpenWrt, Keenetic), без зависимости от `libdl.so.2`, NaïveProxy сохранён |
| UPX-копии ×2 | `linux-arm64.upx.tar.gz`, `linux-mipsle-softfloat.upx.tar.gz` на каждом теге, rc тоже — для роутеров с маленьким overlay без USB. Необязательный шаг musl-ноги: UPX 5.2.1 по sha256, smoke `version` под qemu-user, сбой → `::warning::`, релиз не блокируется. `lxd update` сохраняет сжатый вариант (SPEC 129) |
| AAR ×2 | Android-библиотека для LxBox |
| Windows | Несёт `libcronet.dll` (purego); извлечение запинено по `go.mod` |

⚠️ **`naive` на darwin мёртв без CGO-джобы**: darwin-dylib для cronet
не существует, поэтому macOS-сборка идёт на macos-раннере со статикой CGO.

### Пайплайны

| Workflow | Что делает |
|----------|------------|
| `lx-ci.yml` | Дешёвый гейт на каждый push в `lx` и любую ветку `lx-*` (включая релизную линию и экспериментальные): lint + build-check. Doc-only коммиты пропускаются (`paths-ignore` включает `SPECS/**`) |
| `lx-build.yml` | Артефакты по требованию, в том числе Apple xcframework |
| `lx-release.yml` | Релиз по тегу: cross ×6 + musl ×6 (+2 UPX-копии) + AAR |
| `lx-musl-toolchain-mirror.yml` | Producer: заливает Chromium musl-тулчейн в release-ассет |
| `lx-rebase.yml` | Удалён 2026-12-10: авто-ребейз на стабильные теги апстрима конфликтовал на каждом теге `lx`, который живёт слияниями. Синк — ручной merge `upstream/stable`, дрейф меряется по [ранбуку релиза](../../../docs-lx/lx-release-runbook.ru.md) |

**Зеркало тулчейна** — не удобство, а необходимость: `snapshot.debian.org`
периодически отдаёт 503 и блокирует релиз, а `actions/cache` промахивается
из-за ref-scoping тегов. Порядок источников: `actions/cache` → наше зеркало →
`snapshot.debian.org`. При бампе `CRONET_GO_VERSION` producer нужно запускать
вручную, иначе релиз упадёт.

### Релиз

⚠️ **Источник release notes — `docs-lx/releases/v<версия>.md`**, если файл есть:
билингвальный текст в формате LxBox (шаблон — `docs-lx/releases/TEMPLATE.md`),
**обязателен для stable-тегов**. Фолбэк для пререлизов —
секция `#### v<tag-without-v>` из `docs-lx/lx-changelog.md`; заголовок должен
быть ровно такой, иначе notes выйдут пустыми **автоматически**.

⚠️ **Каркас нот генерируется по коммитам — сверять полноту перед тегом.**
На `v1.14.0-lx.20-rc.3` файл собрался до появления SPEC 049, и раздел про неё
пришлось дописывать руками.

⚠️ **Ветку пушить раньше тега** (иначе релиз выйдет с тегом впереди ветки).
Push через `gh auth token` во встроенном URL — обычный `git push origin`
падает на запросе имени пользователя.

## Задачи фичи

| Задача | Роль | Статус |
|--------|------|--------|
| [001 — FORK_BOOTSTRAP](../../TASKS/001-FORK_BOOTSTRAP/SPEC.ru.md) | Remotes, ветка, `Makefile.lx`, версия `-lx`, скелет CI | C |
| [004 — BUILD_CI_RELEASE](../../TASKS/004-BUILD_CI_RELEASE/SPEC.ru.md) | Теги, дешёвый CI, релизный пайплайн, поставка libcronet, авто-ребейз | C |
| [006 — LINUX_MUSL_STATIC_ROUTER_BUILDS](../../TASKS/006-LINUX_MUSL_STATIC_ROUTER_BUILDS/SPEC.ru.md) | Статические musl-сборки под роутеры (4 арки) | C |
| [023 — MUSL_TOOLCHAIN_MIRROR](../../TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.ru.md) | Durable-зеркало Chromium musl-тулчейна | C |
| [044 — ANDROID_AAR_GO124_QUIC_DEAD](../../TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.ru.md) | AAR на go1.24 убивал quic-go-аутбаунды (hysteria2, tuic, masque-h3) на части Android-ядер — явный пин Go ≥ 1.25 в AAR-джобах, go1.24 для AAR запрещён | C |
| [049 — GO_TOOLCHAIN_PIN_FILE](../../TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.ru.md) | `go.version` — единый источник версии Go-тулчейна для CI и F-Droid | C |
| [067 — LXD_BUILD_TAG_SPLIT](../../TASKS/067-LXD_BUILD_TAG_SPLIT/SPEC.ru.md) | Разделение build-тегов: демон lxd за собственным `with_lxd`, командные RPC остаются за `with_lx_command` (основная фича — [LXD_DAEMON](../014-LXD_DAEMON/FEATURE.ru.md)) | C |

Полный runbook релиза — [docs-lx/lx-release-runbook.md](../../../docs-lx/lx-release-runbook.ru.md).

## Особенности сопровождения

- **`gofmt -l` перед коммитом** по lx-файлам: линтер CI это проверяет,
  а `go vet` — нет (однажды уехало красным в релиз).
- **Проверять дрейф апстрима до тега**, а не после —
  см. [UPSTREAM_SYNC](../005-UPSTREAM_SYNC/FEATURE.ru.md).
- **Релиз ядра — задача этого репозитория.** LxBox потребляет через
  `libbox.version` и собственных релизов ядра не выпускает.
