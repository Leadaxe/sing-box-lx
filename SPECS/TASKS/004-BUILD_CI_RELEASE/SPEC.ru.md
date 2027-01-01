# SPEC: 004 — BUILD_CI_RELEASE

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [BUILD_CI_CD](../../FEATURES/001-BUILD_CI_CD/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) |
| Статус | C (complete) |

Собрать воспроизводимый пайплайн сборки/CI/релизов `sing-box-lx`: кросс-платформенные бинари `sing-box` и Android `libbox.aar` с клиентским feature-set (полный upstream минус серверные/AI-теги) + lx-фичами (`with_xhttp`/`with_awg`), версия `-lx.N`, и путь синка с новыми релизами upstream (§2.3).

> 📖 Процедура выпуска — [docs-lx/lx-release-runbook.ru.md](../../../docs-lx/lx-release-runbook.ru.md).
> Перед любым тегом проверяют дрейф upstream, обычно мержат его и только потом режут релиз или
> пререлиз. Upstream забирается ручным `git merge upstream/stable` (§2.3).

---

## 1. Проблема / контекст

Каждый синк с апстримом может сломать lx-фичи, и без проверяющего пайплайна первым это видит пользователь. Стоимость downstream'а складывается из N синков в год и регулярных сборок на 3 платформы. Пайплайн ловит поломку до выпуска и собирает drop-in бинарь для лаунчера.

## 2. Требования

### 2.1 Сборка
- **Desktop-бинарь `sing-box`** (drop-in для лаунчера): цель `make -f Makefile.lx lx-build`, output `sing-box`.
- **Набор `LX_TAGS`** — upstream feature-set (`release/DEFAULT_BUILD_TAGS`) на линии 1.15 вместе с серверными тегами: `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`, `with_usbip` (решение владельца 2026-11-05, [155 §5](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md)). Тега `with_gvisor` нет: апстрим убрал gVisor. Из апстримного набора не взят `with_sstp`. Апстримная часть = `quic/dhcp/wireguard/utls/clash_api/naive_outbound/openvpn/openconnect/ikev2 + badlinkname/tfogo_checklinkname0/grpcnotrace` + `with_purego` (CGO-free кросс-сборка `with_naive_outbound` через prebuilt cronet; библиотека грузится в рантайме → архив обязан её нести, см. §2.4) + lx-теги (`with_xhttp`, `with_awg`, `with_lx_command`, `with_lxd`, `with_lx_chain`, `with_trusttunnel`, `with_lx_impair`) + `with_tailscale` (с 2026-09-04, решение владельца: tailscale-endpoint/DNS-транспорт/DERP в desktop- и роутерных бинарях; чистый Go, собирается `CGO_ENABLED=0` на всех целях включая mips/mipsle softfloat; цена — только размер, ~+13 МБ darwin / ~+16 МБ mips; в AAR тоже входит с lx.38, см. пункт про `libbox.aar` ниже). `Makefile.lx` — единственный источник истины (`make -f Makefile.lx lx-print-tags`).
- **`LX_LDFLAGS` обязан содержать `-checklinkname=0`** — иначе `badlinkname`/`tfogo_checklinkname0` ломают линк (`common/badtls` использует `go:linkname` в `crypto/tls`, который Go 1.24 блокирует). Зеркалит upstream `experimental/libbox/ffi.json`.
- **Android `libbox.aar`**: `make -f Makefile.lx lx-libbox` (апстримный sing-ffi, NDK r28c + OpenJDK 17; по умолчанию `LX_FFI_PLATFORM=android`, `apple` собирает библиотеку для платформ Apple). Получаются `libbox.aar` (SDK 24) и `libbox-legacy.aar` (SDK 21, без naive). Цель делает копию апстримного `experimental/libbox/ffi.json` и накладывает на неё нашу дельту тегов; сам апстримный файл не правится. Набор тегов AAR = upstream mobile-set, включая `with_tailscale` + `ts_omit_*`, минус `LX_FFI_TAGS_REMOVE` (`with_clash_api`, `with_usbip`), плюс `LX_FFI_TAGS_ADD` (`with_xhttp`, `with_awg`, `with_lx_command`, `with_lx_chain`, `with_lx_idle_suspend`, `with_trusttunnel`, `with_lx_impair`); оба списка — в `Makefile.lx`. Сборка NDK/CGO, `with_purego` не нужен.
- Версия `vX.Y.Z-lx.N` через ldflags (из [SPEC 001](../001-FORK_BOOTSTRAP/SPEC.ru.md)); для AAR — тот же `LX_VERSION`, передаётся в sing-ffi как `VERSION`.

### 2.2 CI-матрица
- **Политика триггеров (дешёвый прогон на коммит).** Doc-only коммиты (`**.md`/`docs/**`/`SPECS/**`/LICENSE) не запускают CI (`paths-ignore`). На каждый push/PR — только дешёвые job'ы `lint` + `build-check`. Тяжёлые `cross` (6 таргетов и два набора тегов, которые есть только в релизе) и `android` (libbox AAR) — только вручную, на `workflow_dispatch` (`gh workflow run lx-ci.yml --ref lx` или кнопка Actions → Run workflow); на push их нет. Полную кросс-сборку + обе AAR на каждый релиз-тег и так гарантирует `lx-release.yml`. Серия быстрых пушей отменяет устаревшие прогоны (`concurrency: cancel-in-progress`).
- **`lint`** (push/PR): `go vet` по lx-пакетам, `gofmt` по всем `.go`-файлам репозитория (апстрим тоже держит дерево чистым, поэтому списка наших файлов вести не нужно) и тесты пакетов с lx-кодом. Пакеты перечислены в воркфлоу: пакет без строки там не тестируется нигде, поэтому новый пакет с тестами получает строку в том же коммите.
- **`build-check`** (push/PR): один нативный build с полным `LX_TAGS` + `sing-box check` каждого конфига из `lx-test/config` (`make -f Makefile.lx lx-check`); затем tagless baseline-бинарь → `check minimal.json` (проходит) + negative-check (XHTTP/AWG2-конфиги без тегов отвергаются).
- **`cross`** (dispatch): `{linux, darwin, windows} × {amd64, arm64}` с полным `LX_TAGS`, CGO=0, плюс `windows/386` и `linux/mips` с урезанными наборами тегов из релиза (`LX_TAGS_DROP`).
- **`android`** (dispatch): `make -f Makefile.lx lx-libbox` (NDK r28c + JDK 17, sing-ffi) — libbox AAR собирается с lx-фичами.
- Все job'ы берут форк-сабмодули неглубоким `git submodule update --init --depth 1 submodules/*`; клиентские приложения апстрима (`clients/*`) не клонируются.

### 2.3 Синхронизация с upstream
- `lx` забирает upstream ручным `git merge upstream/stable`, не ребейзом; `lx` никогда не форс-пушится. Синк делается перед каждым релизным тегом по ритуалу [docs-lx/lx-release-runbook.ru.md](../../../docs-lx/lx-release-runbook.ru.md): сначала форк-сабмодули, потом ядро. Дрейф меряется по merge-base и только против `upstream/stable` ([CONSTITUTION §3.4](../../CONSTITUTION.ru.md#34-синхронизация-с-апстримом)). Каждый синк записан в [051-UPSTREAM_MERGES](../051-UPSTREAM_MERGES/SPEC.ru.md).
- Автоматического синка нет. Воркфлоу авто-ребейза из первого дизайна, `.github/workflows/lx-rebase.yml`, удалён 2026-12-10 (см. [HISTORY.md](HISTORY.md)); дрейф меряется по ранбуку (§2, «Проверь, не ушёл ли upstream вперёд») перед каждым релизным тегом.

### 2.4 Релизы
- Тег `vX.Y.Z-lx.N` → артефакты: windows amd64/arm64, Windows 7 (386), linux mips softfloat, darwin amd64/arm64, darwin amd64 для macOS 10.13, linux musl ×6, две UPX-копии + `libbox-<ver>.aar` и `libbox-legacy-<ver>.aar`, общий `SHA256SUMS`.
- Первой идёт джоба `preflight`: если тег уже есть на origin и указывает не на собираемый коммит, релиз останавливается. Без неё ручной запуск с ветки, ушедшей вперёд, опубликовал бы архивы вершины ветки под старым тегом (`gh release create` не применяет `--target` к существующему тегу). Dry run сверку пропускает.
- Право записи в репозиторий есть только у джобы `release`.
- Таргет, который не может нести тег, называет его в `LX_TAGS_DROP` у `lx-print-tags`; сам воркфлоу строку тегов не режет.
- Release notes собираются в `lx-release.yml` из шапки (версия + upstream-база через `git describe`), контентного блока и служебного хвоста:
  - контент: `docs-lx/releases/v<version>.md` — рукописные билингвальные ноты в формате LxBox (TL;DR EN+RU, `<details>`-блоки 🇬🇧/🇷🇺 с секциями 🆕/🔧/🐛/🧰; шаблон `docs-lx/releases/TEMPLATE.md`), обязателен для stable-тега (иначе `::warning::`); фолбэк для пререлизов — `#### v<version>`-секция `docs-lx/lx-changelog.md`. Оба источника сплайсятся `sed r` (не через heredoc — инъекция из текста доков);
  - хвост: свёрнутые `<details>` — «📦 Binaries» (платформенные заметки), «🤖 Android AAR», «🏷️ Standing features & build tags» (полный `LX_TAGS` через `lx-print-tags`) — и футер «Previous release» (ближайший `v*-lx*`-тег среди предков выпускаемого).

**Поставка libcronet (NaïveProxy / `with_purego`).** Purego-бинарь не содержит cronet: лоадер cronet-go ищет `libcronet.dll`/`.so`/`.dylib` в каталоге исполняемого файла (затем PATH / `LD_LIBRARY_PATH` / системные пути), а `cronet.NaiveClient` дёргает `checkLibrary()` при создании outbound'а — без библиотеки конфиг с `naive` падает на старте («cronet: library not found»). Отсюда контракт упаковки по таргетам:

| Таргет | naive | Библиотека в архиве |
|--------|-------|---------------------|
| windows amd64/arm64 | ✅ purego | **`libcronet.dll` рядом с `sing-box.exe`** (шаг «Extract libcronet.dll») |
| darwin amd64/arm64 | ✅ статика (CGO) | не нужна — job `build_darwin` на `macos-latest`, `CGO_ENABLED=1`, теги без `with_purego` → `libcronet.a` вшита (upstream `build_darwin` parity; amd64 кросс-собирается CGO на том же arm64-раннере). Purego-вариант для darwin невозможен: dylib нет — lib-модули `cronet-go/lib/darwin_*` несут только статическую `libcronet.a`, upstream-ный `extract-lib` явно отказывает darwin |
| windows-386 win7 / linux-mips | ❌ тег снят | не нужна |
| linux musl ×6 ([SPEC 006](../006-LINUX_MUSL_STATIC_ROUTER_BUILDS/SPEC.ru.md)) | ✅ статика | не нужна — `with_musl`, `libcronet.a` вшита |

- **Механизм извлечения — из lib-модуля, запиненного в go.mod**, а не upstream-ный `build-naive extract-lib`: `go mod download -json github.com/sagernet/cronet-go/lib/windows_<arch>@$(go list -m -f '{{.Version}}' …)` → `cp libcronet.dll`. Даёт ровно ту пару «purego-биндинги ↔ библиотека», которую резолвит go.mod, с верификацией go.sum, без клона cronet-go. (`extract-lib` резолвит *latest* коммит ветки `go` cronet-go — version-skew против биндингов — и требует клон + `GOSUMDB=off`; от `.github/CRONET_GO_VERSION` наш механизм не зависит, дрейф этого файла безвреден.)
- Тот же контракт в on-demand `lx-build.yml` job `binary` (linux/amd64 glibc purego): артефакт несёт `libcronet.so` рядом с бинарём.
- **Минимальная версия macOS — 13.0.** Нога `build_darwin` задаёт `MACOSX_DEPLOYMENT_TARGET=13.0`. Без переменной clang брал таргет из SDK раннера, и бинарь получал `minos` по версии SDK (26.0 в lx.44). 13.0 — порог статической `libcronet.a`: все её объектные файлы собраны под 13.0, ниже таргет ставить нельзя. Порог двигается вместе с бампом `cronet-go`: проверять `otool -l libcronet.a`. Verify-шаг сверяет `minos` бинаря через `otool`.
- Verify-шаг `build_darwin` гоняет `sing-box check` с naive-конфигом на раннере (arm64 нативно, amd64 через Rosetta) — это ровно та точка (`box.New` → конструктор naive-outbound), где purego-сборка без библиотеки падала.
- **Legacy-сборка для Intel-маков на macOS 10.13–12** — ассет `sing-box-<ver>-darwin-amd64-legacy-macos-10.13.tar.gz`, как нога `legacy_osx` апстрима. Патченый Go апстрима (`.github/setup_go_for_macos1013.sh`: стоковый Go версии из строки `VERSION` скрипта, сейчас `1.27.5`, плюс три реверта из SagerNet/go; тулчейн не пересобирается), `CGO_ENABLED=1`, `MACOSX_DEPLOYMENT_TARGET=10.13`. Теги — `LX_TAGS` минус `with_naive_outbound` и `with_purego`; остальное собирается. Собирается дополнительными шагами в ноге `build_darwin` amd64, а не третьей ногой: раннер macOS в дефиците, а `release` ждёт все ноги. Таргет продублирован в `CGO_CFLAGS`/`CGO_LDFLAGS`, потому что `MACOSX_DEPLOYMENT_TARGET` не входит в ключ кэша сборки Go, и без этого шаг взял бы cgo-объекты основной сборки под 13.0. Verify: `minos 10.13`, в тегах нет naive, `version` и `check` на конфиге с vless+uTLS (на раннере, через Rosetta). Имя ассета вшивается в бинарь при линковке (`-X …/lxd.releasePlatformOverride=darwin-amd64-legacy-macos-10.13`): по `goos/goarch` паспорт платформы назвал бы `darwin-amd64`, и клиент, обновляя ядро по паспорту, скачал бы обычный архив под macOS 13. Verify ищет эту строку в выводе `version`. arm64 legacy не делаем. `go.version` (сейчас `go1.27.5`) эта сборка не читает ([SPEC 049](../049-GO_TOOLCHAIN_PIN_FILE/SPEC.ru.md) §2.4): шаг сверяет, что в работе Go из `VERSION` скрипта. Патчи привязаны к ветке Go; скрипт меняется вместе с апстримом.

## 3. Критерии приёмки

- CI зелёный: на push/PR — дешёвые `lint` + `build-check`; полная матрица (`cross` ×8 + `android` AAR + `linux_musl` ×4) — вручную на `workflow_dispatch`. Doc-only коммиты CI не триггерят; релиз-тег собирает всё через `lx-release.yml`.
- Артефакты собираются, бинарь называется `sing-box`, `version` → `-lx.N`.
- **Windows-архивы (amd64/arm64) содержат `libcronet.dll` рядом с `sing-box.exe`**; конфиг с `naive`-outbound на распакованном архиве стартует без «cronet: library not found». Darwin-бинари несут naive статикой (CGO, ничего рядом класть не нужно) — verify-шаг джобы гоняет naive-`check` на раннере. On-demand артефакт `lx-build.yml`/`binary` несёт `libcronet.so`.
- **libbox AAR собирается в CI (job `android`) и публикуется в Release**; `Libbox.version()` → `-lx.N`; конфиг с AWG/XHTTP не падает с «support not built».
- После синка с upstream дрейф нулевой: merge-base `lx` и `upstream/stable` совпадает с вершиной `upstream/stable`, а `go list -m` резолвит четыре форк-сабмодуля в `./submodules/*` (ранбук §2 и §3). База линии 1.15 (`lx-1.15`) — `upstream/testing`: там merge-base берётся с `upstream/testing` ([155](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md)).

## 4. Вне скоупа

- Подпись кода/нотаризация; публикация AAR в Maven/jitpack (отдаём только GitHub Release asset).
- Интеграция AAR в приложение-потребитель (LxBox) — задача на стороне приложения.
- Автоматический синк с upstream: каждое слияние делается и проверяется руками.

## 5. Ссылки

- [Build from source — sing-box](https://sing-box.sagernet.org/installation/build-from-source/)
