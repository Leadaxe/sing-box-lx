# HISTORY — SPEC 004 BUILD_CI_RELEASE

Хронология конвейера сборки/релизов. Актуальное состояние — в [SPEC.md](SPEC.md); здесь только «как было раньше и почему переделали».

---

## Авто-ребейз заменён ручным слиянием (2026-06-27; линия `upstream/stable` с 2026-08-12)

**Было.** Первая редакция §2.3 называлась «Авто-ребейз на upstream-тег»:

> - Workflow по расписанию/`workflow_dispatch`:
>   1. `git fetch upstream --tags`, определить новейший стабильный тег `> текущей базы`.
>   2. Попытка `git rebase <tag>` ветки `lx` в CI.
>   3. Успех + сборка/`check` зелёные → пуш ветки `lx-rebase/<tag>` и **PR**; конфликт → **issue** с диффом `// lx:` зон.
> - Никогда не пушить силой в `lx` автоматически — только через PR с ревью.

Критерий приёмки был такой: «Авто-ребейз workflow отрабатывает на `workflow_dispatch` (демо на текущем теге → «уже актуально» или PR)». Под это написан `.github/workflows/lx-rebase.yml`.

**Почему ушли.** 2026-06-27 (коммит `1e86fdd52`, ранбук релиза) ветка `lx-1.14` шла за upstream `v1.14.*-alpha`: стабильного тега не было, ребейзить было не на что, а rc-линия `vX-lx.1-rc.N` сама была форматом поставки. Синк стал ручным `git merge upstream/testing` перед каждым тегом. 2026-08-12 (`e7cf0403d`) линией дрейфа стал `upstream/stable`: апстрим переименовал ветки, а `testing` — следующий минор в альфе, который пересобирают форс-пушем. Ребейз как способ синка закрыт и конституцией (§3.4): `lx` — рабочая и релизная ветка, её не форс-пушат, upstream забирается слиянием.

**Что стало с воркфлоу.** После перехода на слияния `lx-rebase.yml` остался и шёл по понедельникам. Пока `lx` содержал новейший стабильный тег, прогон ничего не делал. Когда выходил новый тег, пробный ребейз `lx`, который живёт слияниями, упирался в конфликт: так было 2026-12-07 на `v1.14.8` (прогон 47889897966: `option/wireguard.go`, `transport/wireguard/endpoint_options.go`), а шаг, открывающий issue, упал с `Resource not accessible by integration`. Ничего, кроме красного прогона, воркфлоу не давал.

**Удалён 2026-12-10** (решение AI PM): пробный ребейз ветки, живущей слияниями, конфликтует на каждом теге, а дрейф и так меряется по ранбуку перед каждым релизом. Актуальное описание — §2.3 [SPEC.md](SPEC.md).

## Потерянный шаг «Extract libcronet.dll» (обнаружено 2026-07-14)

**Симптом:** релизный `sing-box.exe` (windows amd64/arm64) с `naive`-outbound в конфиге падал на старте: `cronet: library not found. Place libcronet.dll in the executable directory or PATH`.

**Причина:** desktop-сборка идёт с `with_purego,with_naive_outbound` — cronet не вшит в бинарь, purego-лоадер грузит `libcronet.dll` в рантайме из каталога exe. В upstream `build.yml` windows-джоба имеет отдельный шаг «Extract libcronet.dll» (`build-naive extract-lib` из cronet-go), и dll едет в zip рядом с бинарём. При переносе воркфлоу в форк (`lx-release.yml`) этот шаг потерялся: шаг Package клал в архив только `sing-box.exe` + LICENSE/README. Ни один windows-архив, выпущенный `lx-release.yml` до фикса, dll не содержал — naive на windows-релизах не работал никогда. CI это не ловило: кросс-сборка проверяет компиляцию, а не содержимое архива и не рантайм-загрузку библиотеки.

**Фикс (2026-07-14, войдёт в первый тег после v1.14.0-lx.3):** шаг «Extract libcronet.dll» в job `build` для windows-таргетов + копирование dll в stage при упаковке; та же правка для `libcronet.so` в on-demand `lx-build.yml` job `binary` (linux glibc purego). Release notes дополнены строкой «держать dll рядом с exe».

**Почему НЕ скопировали upstream-ный `build-naive extract-lib`:** он резолвит *latest* коммит ветки `go` репозитория cronet-go (`git ls-remote … refs/heads/go`) и качает lib-модуль на нём (сам инструмент env не задаёт — upstream `build.yml` выставляет `GOPROXY=direct GOSUMDB=off` в шаге перед вызовом, иначе pseudo-version свежего коммита спотыкается о sumdb) — версия dll может уехать вперёд purego-биндингов, против которых собран бинарь, плюс нужен клон cronet-go. Вместо этого dll извлекается из lib-модуля, **запиненного в go.mod** (`go mod download -json …lib/windows_<arch>@$(go list -m -f '{{.Version}}' …)`): ровно та пара «биндинги ↔ библиотека», которую резолвит сам go.mod, верифицируется go.sum, клон не нужен.

**Darwin-находка по ходу диагноза:** упаковкой darwin не чинится — dylib для purego-лоадера не существует (lib-модули `cronet-go/lib/darwin_*` содержат только статическую `libcronet.a` для CGO-пути; `extract-lib` явно отвечает «macOS … use static linking via CGO instead»). Upstream собирает darwin отдельной джобой на `macos-latest` с `CGO_ENABLED=1` и тегами без `with_purego`. Наши darwin-бинари (ubuntu-кросс, purego) шли с включённым тегом, но нефункциональным naive — в `v1.14.0-lx.4-rc.1` это было зафиксировано в release notes как ограничение.

## Darwin переведён на macos-CGO джобу (2026-07-14, после rc.1)

Владелец решил «взять всё из upstream»: darwin выведен из ubuntu-джобы `build` в отдельную `build_darwin` (upstream `build_darwin` parity) — `macos-latest`, `CGO_ENABLED=1`, теги без `with_purego`, `libcronet.a` статикой; amd64 кросс-собирается CGO на том же arm64-раннере. NaïveProxy на darwin заработал впервые за историю форка. Verify-шаг гоняет `sing-box check` с naive-конфигом прямо на раннере (та самая точка падения purego-сборок). Upstream-ный legacy-вариант macos-10.13 НЕ взят: форк его никогда не поставлял, и у upstream он всё равно без naive (`DEFAULT_BUILD_TAGS_OTHERS`).

## `with_tailscale` включён для desktop и роутеров (2026-09-04, v1.14.0-lx.31)

Владелец решил включить `with_tailscale` в desktop- и роутерные бинари (AAR — нет). До этого тег был снят как «нет tailscale-endpoint'ов у VPN-клиента». Проверка перед решением: сборка `CGO_ENABLED=0` поверх `LX_TAGS` на darwin/arm64, windows/amd64, linux/arm64, linux/armv7, linux/mipsle softfloat, linux/mips softfloat — все зелёные против наших сабмодулей wireguard-go/sing-tun/gvisor (sagernet/tailscale тянет sagernet/wireguard-go, `replace` на форк с AWG-графтом конфликта не дал); живой старт endpoint'а на darwin — tsnet поднимает state-каталог, резолвит `controlplane.tailscale.com`, уходит в login. Musl+CGO вариант (linux с naive) локально не гонялся — его подтверждает первый прогон `lx-release.yml`. Цена — размер: darwin/arm64 49.8 → 63.2 МБ, mips softfloat 56.2 → 72.2 МБ. `ts_omit_*`-теги (как в upstream `build_libbox` для мобилок) НЕ применены: upstream desktop-набор их не использует, комбинация не проверена. Правки: `Makefile.lx` (LX_TAGS + комментарий), `lx-ci.yml` BASE_TAGS, блок фич в нотах `lx-release.yml`, README EN/RU, SPEC.md §LX_TAGS.

## Таргет macOS у darwin-бинарей — 13.0 (2026-12-02)

**Было.** Нога `build_darwin` не задавала `MACOSX_DEPLOYMENT_TARGET`, апстрим для обычной сборки тоже. Clang брал таргет из SDK раннера: `otool -l` у lx.15, lx.39, lx.41 и lx.44 показывает `minos 26.0`, `sdk 26.5`. Запускается ли такой бинарь на macOS 13–15, не проверялось.

**Решение (2026-12-02, состав утвердил AI PM по поручению владельца).** `MACOSX_DEPLOYMENT_TARGET=13.0` и проверка `minos` в Verify-шаге.

**Отвергнуто.** Таргет 11.0, как просили сначала: `libcronet.a` (Chromium 154) собрана под `minos 13.0`, все 2784 объектных файла; бинарь обещал бы macOS 11, которого naive-часть не выдержит. Путь к 11.0 — darwin-сборка без naive, это отдельное решение.

## Legacy-сборка darwin/amd64 под macOS 10.13 (2026-12-02)

**Запрос.** Владелец: ядро должно работать на старых маках — MacBook 2016, Intel, максимум macOS 12. Обычные darwin-архивы требуют macOS 13 из-за `libcronet.a`.

**Решение (владелец, через AI PM: «минимум macOS 10.13 — как апстрим»).** Только amd64, патченый Go апстрима, таргет 10.13, без naive. Имя ассета по образцу апстрима: `darwin-amd64-legacy-macos-10.13`.

**Отвергнуто.** Первый вариант — стоковый Go 1.26 с таргетом 12.0 для amd64 и arm64 (Go 1.26 — последний релиз с поддержкой macOS 12). Локально собирался, но покрывал только macOS 12; владелец выбрал порог апстрима. Отдельная нога матрицы, как у апстрима: третий захват раннера macOS, а на lx.45 нога arm64 получила раннер с шестой попытки.

**Что видно при локальной сборке (2026-12-02).** Полный набор тегов минус naive и purego собирается патченым Go, ни один модуль снимать не пришлось. `otool`: `LC_VERSION_MIN_MACOSX 10.13`. Бинарь запускается на macOS 26 через Rosetta, `check` проходит. Clang предупреждает о вызовах API новее 10.13 без проверки доступности — все в апстримном коде и зависимостях: `isLowPowerModeEnabled` (macOS 12, `service/powerreport`), `SecTrustCopyCertificateChain` (12) и `SecTrustEvaluateWithError` (10.14) в `tailscale/certstore` и в Apple-TLS-транспорте, `nw_connection_*` (10.14) и `setTLSMinimumSupportedProtocolVersion` (10.15) там же. Символы слабые, `Network.framework` подключён как weak: запуску они не мешают, упадёт только вызов. На настоящей macOS 10.13–12 бинарь не запускался: такой машины нет.

**Паспорт платформы.** `releasePlatform` в `lxd` выводил имя ассета из `goos/goarch`, и legacy-бинарь назвал бы себя `darwin-amd64`: лаунчер по паспорту скачал бы обычный архив, которому нужна macOS 13. Имя вшивается при линковке (`releasePlatformOverride`). Проверено локально: `/admin/info` legacy-бинаря отдаёт `platform: darwin-amd64-legacy-macos-10.13`.
