# SPEC: 049 — GO_TOOLCHAIN_PIN_FILE

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [BUILD_CI_CD](../../FEATURES/001-BUILD_CI_CD/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | T (task) — инфраструктура сборки, кода форка не касается |
| Статус | C (complete) — в `v1.14.0-lx.20-rc.3`, см. [IMPLEMENTATION_REPORT](IMPLEMENTATION_REPORT.md) |
| Повод | Публикация LxBox в F-Droid ([fdroiddata!44731](https://gitlab.com/fdroid/fdroiddata/-/merge_requests/44731)): их сборщик компилирует ядро из исходников и должен откуда-то узнать версию тулчейна |

Версия Go-тулчейна записана одним значением в `go.version` в корне
репозитория; его читают все шаги `setup-go` в наших `lx-*.yml` и внешние
сборщики (F-Droid). `go.mod` для этого не годится — там языковой floor
(сейчас `1.26.0`), а не тулчейн; когда floor был `1.24.7`, сборка на нём воспроизводила
[SPEC 044](../044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.ru.md) (мёртвые
quic-go-аутбаунды на вендорских Android-ядрах).

До этой задачи единого значения не было: версия была записана в наших
workflow пятью спеллингами, а два файла брали её из `go.mod`. Подробности —
в [IMPLEMENTATION_REPORT](IMPLEMENTATION_REPORT.md).

---

## 1. Зачем

**Внешний потребитель.** F-Droid собирает `libbox.aar` сам, из исходников,
в своей песочнице. Мейнтейнер ([licaon-kter](https://gitlab.com/fdroid/fdroiddata/-/merge_requests/44731))
требует, чтобы версии тулчейнов не дублировались в их метаданных, а
вычитывались из исходного репозитория:

> we pin these to `@stable` here, then in `prebuild:` we do grep/sed/whatever
> to extract exact version from your sourcode… because you should pin these
> libs versions in YOUR source code anyway

До этой задачи вычитывать было нечего: `go.mod` давал `1.24.7` — версию, на
которой [SPEC 044](../044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.ru.md) доказал отказ hysteria2/tuic/masque-h3 на CPH2411.

**Внутренняя причина.** Пин в семи местах с четырьмя разными спеллингами
переживёт не всякую правку CI. `1.25.x` и `^1.25.4` вдобавок плавающие:
воспроизвести вчерашнюю сборку по коммиту нельзя.

## 2. Что сделать

### 2.1. Файл

`go.version` в корне репозитория, одна строка:

```
go1.27.5
```

Формат — как у тегов `golang/go` (`go1.27.5`, с префиксом `go`), чтобы
значение годилось и для `git checkout` в клоне тулчейна, и для
`actions/setup-go` после отрезания префикса.

Откуда берётся значение — §2.4. Первым было `go1.25.12`: старший патч ветки 1.25
на момент задачи, он же стоял в апстримных `build.yml`, `linux.yml`, `docker.yml`.

### 2.2. CI читает файл

Джобы наших `lx-*.yml` читают версию из файла, литерала `go-version:` в них нет.
Шаблон:

```yaml
- name: Go version pin
  id: go_pin
  run: echo "version=$(tr -d '[:space:]' < go.version | sed 's/^go//')" >> "$GITHUB_OUTPUT"

- uses: actions/setup-go@v5
  with:
    go-version: ${{ steps.go_pin.outputs.version }}
```

Затронутые файлы: `lx-build.yml`, `lx-ci.yml`, `lx-release.yml`,
`lx-musl-toolchain-mirror.yml`. Апстримные workflow (`build.yml`, `linux.yml`,
`docker.yml`, `lint.yml`) держат свой литерал: их не трогаем ради дешёвых мержей.

> ⚠️ `go-version-file: go.mod` ставит языковой floor из `go.mod` (сейчас `1.26.0`), а не пин.
> При floor `1.24.7` это дало регрессию
> [SPEC 044](../044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.ru.md). Версию читать только из
> `go.version`.

### 2.3. Что не трогать

- Строка `go` в `go.mod` — языковой floor, а не тулчейн; эта задача её не меняла
  (тогда `1.24.7`, сейчас `1.26.0`). Поднимать его — отдельное решение с оглядкой на upstream-parity.
- Матричные джобы с `${{ matrix.go }}` — там версия задаётся осознанно.
- `badlinkname` и его требование Go 1.24.x
  ([FEATURE 001](../../FEATURES/001-BUILD_CI_CD/FEATURE.ru.md)) — ограничение
  desktop-сборки, к Android-AAR не относится: в AAR этот тег идёт с
  `-checklinkname=0`, и [SPEC 044](../044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.ru.md) device-verified на 1.25.

### 2.4. Текущее значение и сборки для старых систем

Решение владельца 2026-12-12: основная сборка ядра всегда на самом свежем
выпуске Go. На линии 1.14 (`lx`) `go.version` — `go1.27.5`, на линии 1.15
(`lx-1.15`) тоже. Им собираются все десктопные и роутерные ассеты и оба AAR.

Бинари для старых систем собираются, как у апстрима: нога macOS 10.13–12
(`darwin-amd64-legacy-macos-10.13`) и нога Windows 7 работают на патченом Go
апстрима, который ставят его же `.github/setup_go_for_macos1013.sh` и
`.github/setup_go_for_windows7.sh` (на `upstream/stable` оба пинят `1.26.12`).
Эти ноги `go.version` не читают; шаг macOS 10.13 проверяет, что в работе Go
из `VERSION` апстримного скрипта.

На Go 1.27 коду линии 1.14 нужен build-тег `http2legacy` (апстрим
`5e867275e`, `release/DEFAULT_BUILD_TAGS`): без него `x/net/http2`
оборачивает `net/http`, и ломаются переиспользование и сброс
HTTP/2-соединений. Тег есть в `LX_TAGS`, в `BASE_TAGS` lx-ci и в тегах AAR;
на Go до 1.27 он ничего не меняет.

### 2.5. Компилятор Kotlin: `kotlin.version`

С 1.15 в AAR лежат классы, собранные `kotlinc`, а его `sing-ffi` берёт из окружения.
В образе раннера GitHub компилятор свой и меняется без предупреждения; другой
компилятор даёт другой `classes.jar`, а F-Droid сверяет APK с нашим байт в байт.
Поэтому версия запинена так же: `kotlin.version` в корне репозитория, одна строка,
`2.5.0` (тег `JetBrains/kotlin` без `v`).

`make -f Makefile.lx lx-kotlinc` скачивает этот компилятор из релиза JetBrains в
`build/kotlin/kotlinc` и сверяет с `LX_KOTLIN_SHA256`. Джобы AAR в `lx-release.yml` и
`lx-build.yml` запускают эту цель, ставят компилятор первым в `PATH` и `KOTLIN_HOME` и
падают, если `kotlinc -version` другой. Бамп меняет `kotlin.version` и сумму одним коммитом.

## 3. Как проверить

1. `cat go.version` → значение из §2.4.
2. В логе любого джоба `lx-*.yml`, ставящего Go по `go.version`, — эта версия, а не `1.24.x`.
3. `grep -n "go-version:" .github/workflows/lx-*.yml` — литеральных пинов нет.
4. Смена значения в `go.version` меняет версию во всех этих джобах разом.

## 4. Кто это потребляет снаружи

После среза тега метаданные F-Droid будут делать примерно так:

```yaml
- export GO_VERSION=$(tr -d '[:space:]' < go.version)
- '[[ $GO_VERSION ]]'
- git -C $$go$$ checkout -q $GO_VERSION
```

Значение обязано совпадать с именем тега в `golang/go`, поэтому в формате есть
префикс `go`.

## 5. Definition of Done

- [x] `go.version` в корне (на момент задачи — `go1.25.12`)
- [x] Все не-матричные `go-version:` в `lx-*.yml` читают этот файл
- [x] `go.mod` не изменён
- [x] CI зелёный, в логе setup-go видна версия из файла (на момент задачи — 1.25.12)
- [x] Значение попадает в следующий релизный тег (нужно LxBox для F-Droid)
