# Ранбук релиза lx

> 🌐 English version: **[lx-release-runbook.md](lx-release-runbook.md)**.

Процедура выпуска lx-релиза и пререлиза. Перед любым тегом проверь, не ушёл ли апстрим вперёд; по
умолчанию его изменения вливают до релиза. Порядок работы —
в [разделе 0](#0-гейт-перед-релизом-до-тега-все-пункты-зелёные), сводка одной строкой —
в [конце](#одной-строкой).

Контекст репозитория:

- **Апстрим** — `https://github.com/SagerNet/sing-box.git`, remote `upstream`, ветка `upstream/stable`.
  Дрейф меряют только против неё: ноль значит, что тег резать можно.
- **`upstream/testing` — не линия отсчёта.** Это линия разработки апстрима, следующая минорная версия в
  alpha. Она всегда впереди на десятки или сотни коммитов и перестраивается поверх stable force-push'ем,
  поэтому дрейф по ней никогда не покажет ноль.
- **Наша ветка** — `lx`, она же default на GitHub. Апстрим вливается ручным `git merge upstream/stable`,
  не rebase; см. [BUILD_CI_CD](../SPECS/FEATURES/001-BUILD_CI_CD/FEATURE.ru.md). Автоматического синка
  нет, дрейф меряют по [разделу 2](#2-проверь-не-ушёл-ли-апстрим-вперёд).
- **`lx-1.15`** — линия поверх `upstream/testing`, публикует пререлизы. Чем там отличается порядок — в
  [разделе 6](#6-линия-115-чем-отличается-порядок). `lx-1.14` — ветка завершённой миграции на
  1.14, оставлена в origin как якорь: новой работы там нет.
- **Prerelease определяет суффикс тега**, а не ветка: `lx-release.yml` вешает `--prerelease` на `-rc.N` /
  `-alpha.N` / `-beta.N`. Тег без суффикса публикуется как «Latest». Список тегов —
  `git tag -l 'v*lx*' --sort=-creatordate | head`.
- **Заметки к релизу** собирает `lx-release.yml` из двух источников, по приоритету:
  1. `docs-lx/releases/v<тег-без-v>.md` — рукописные двуязычные заметки, правила и скелет —
     [TEMPLATE.md](releases/TEMPLATE.md). Для stable-тега файл обязателен: без него CI выдаст warning и в
     релиз уйдёт сырой changelog.
  2. Секция `#### v<тег-без-v>` в [lx-changelog.md](lx-changelog.md) — фолбэк для rc/alpha/beta.

  Апстримную базу, свёрнутые `<details>` про бинарники, AAR и теги сборки и ссылку на предыдущий релиз
  добавляет CI, в файлах их не пишут. Changelog ведётся на каждый тег как инженерный лог и должен быть
  верным до тега.

> ⚠️ Кнопка **Sync fork** на странице форка на GitHub вмерживает `upstream/testing` в `lx`, а при
> конфликтах предлагает «Discard commits» — сброс `lx` к апстриму. Не нажимай её. Плашка рядом,
> «N commits behind SagerNet/sing-box:testing», считает от testing, это не дрейф.

## Оглавление

- [0. Гейт перед релизом: до тега все пункты зелёные](#0-гейт-перед-релизом-до-тега-все-пункты-зелёные)
- [1. Сначала форк-сабмодули, потом ядро](#1-сначала-форк-сабмодули-потом-ядро)
  - [1.1 Машинная проверка: вершина форка против `go.mod`](#11-машинная-проверка-вершина-форка-против-gomod)
  - [1.2 Апстримную ленту берут целиком, а не выборочными коммитами](#12-апстримную-ленту-берут-целиком-а-не-выборочными-коммитами)
  - [1.3 Второй класс дрейфа: API, которого нет в базе форка](#13-второй-класс-дрейфа-api-которого-нет-в-базе-форка)
  - [1.4 После закрытия дрейфа обязателен прогон на устройстве](#14-после-закрытия-дрейфа-обязателен-прогон-на-устройстве)
  - [1.5 Третий класс: новый формат сообщений, который отбрасывает классификатор AWG](#15-третий-класс-новый-формат-сообщений-который-отбрасывает-классификатор-awg)
- [2. Проверь, не ушёл ли апстрим вперёд](#2-проверь-не-ушёл-ли-апстрим-вперёд)
- [2a. Сверь версии зависимостей, а не только коммиты](#2a-сверь-версии-зависимостей-а-не-только-коммиты)
- [2b. Полная релизная сборка без публикации (dry run)](#2b-полная-релизная-сборка-без-публикации-dry-run)
- [3. Возьми изменения апстрима: мерж, затем сборка](#3-возьми-изменения-апстрима-мерж-затем-сборка)
- [4. Обнови changelog и заметки к релизу, затем режь тег](#4-обнови-changelog-и-заметки-к-релизу-затем-режь-тег)
- [5. Проверки после релиза](#5-проверки-после-релиза)
- [Одной строкой](#одной-строкой)
- [6. Линия 1.15: чем отличается порядок](#6-линия-115-чем-отличается-порядок)
  - [6.1 Ветка, база, теги и сабмодули](#61-ветка-база-теги-и-сабмодули)
  - [6.2 Синк с `upstream/testing`](#62-синк-с-upstreamtesting)
  - [6.3 Правки между линиями](#63-правки-между-линиями)
  - [6.4 CI, dry run и релиз](#64-ci-dry-run-и-релиз)

---

## 0. Гейт перед релизом: до тега все пункты зелёные

- [ ] **1.** Дрейф в форк-сабмодулях проверен и закрыт до мержа ядра
  ([раздел 1](#1-сначала-форк-сабмодули-потом-ядро)).
- [ ] **2.** Дрейф от апстрима проверен ([раздел 2](#2-проверь-не-ушёл-ли-апстрим-вперёд)).
- [ ] **2a.** `go.version` — самый свежий выпуск Go; остальные зависимости сверены с `upstream/stable`: `go.mod`,
  `CRONET_GO_VERSION`,
  NDK и JDK, плагины protoc, `upstream.version`, GitHub Actions. Каждое расхождение устранено либо
  помечено `lx:` с причиной и записано в changelog
  ([раздел 2a](#2a-сверь-версии-зависимостей-а-не-только-коммиты)).
- [ ] **3.** Если апстрим впереди, он влит и собран
  ([раздел 3](#3-возьми-изменения-апстрима-мерж-затем-сборка)) либо отложен с записанной причиной.
- [ ] **4.** `go build ./...` и `go build -tags with_lx_command ./...` зелёные; полный набор —
  `make -f Makefile.lx lx-build`.
- [ ] **4a.** Если с прошлого релиза менялся тулчейн или зависимость из раздела 2a, полная релизная сборка
  без публикации зелёная ([раздел 2b](#2b-полная-релизная-сборка-без-публикации-dry-run)).
- [ ] **5.** `gofmt -l` по lx-файлам ничего не печатает.
- [ ] **6.** В `docs-lx/lx-changelog.md` есть секция `#### v<этот-тег>` с верным содержимым, проверенная тем
  же awk, что в CI ([раздел 4](#4-обнови-changelog-и-заметки-к-релизу-затем-режь-тег)). Для stable-тега
  `docs-lx/releases/v<этот-тег>.md` написан по `TEMPLATE.md`, вычитан в рендере и очищен от
  draft-комментария.
- [ ] **7.** Ветка `lx` уходит в origin до тега или тем же пушем, первой в списке.

> ⚠️ Тулчейн Go запинен в одном файле, `go.version` в корне; его читает каждый шаг `setup-go` в
> `lx-*.yml`. `go-version-file: go.mod` дал бы вместо пина языковой floor: при floor 1.24.x сборка
> [выпустила AAR на go1.24](../SPECS/TASKS/044-ANDROID_AAR_GO124_QUIC_DEAD/SPEC.ru.md), который убивает
> quic-go-аутбаунды на вендорских ядрах Android. Ноги macOS 10.13 и Win7 `go.version` не читают: их
> собирает патченый тулчейн апстрима из его скриптов
> ([файл-пин тулчейна Go](../SPECS/TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.ru.md)).

---

## 1. Сначала форк-сабмодули, потом ядро

Дрейф в дочерних форк-репозиториях разбирается до мержа ядра, а не после.
Наши `replace` в `go.mod` подменяют апстримные модули на форк-сабмодули
(`sing-wireguard`, `sing-tailscale`, `sing-tun`, `utls`). Пятый сабмодуль, `wireguard-go`, — собеседник тестов
AmneziaWG: в бинарь он не входит и не обновляется. У линии 1.14 набор форков другой
([раздел 6.1](#61-ветка-база-теги-и-сабмодули)). Мерж ядра поднимает версии в `require`,
но `replace` продолжает подставлять нашу ветку. Сборка без единой ошибки идёт на коде, которого
апстрим уже не ожидает.

### 1.1 Машинная проверка: вершина форка против `go.mod`

Вопрос не в том, есть ли у апстрима новые коммиты, а в том, содержит ли наша ветка
коммит, который требует `go.mod`. Глазами это не проверить: `go build` пройдёт, тесты
пройдут, а в рантайме будет гонка. Цикл ждёт в каждом сабмодуле remote `sagernet`
(`https://github.com/sagernet/<имя>`).

> ⚠️ В каталоге сабмодуля, который не выкачан, `git -C` работает с суперпроектом, и цикл показывает
> дрейф, которого нет. Сначала запусти `git submodule update --init`.

```bash
for m in sing-wireguard sing-tailscale sing-tun; do
  req=$(grep -E "sagernet/$m v" go.mod | grep -oE "[0-9a-f]{12}$")
  echo "=== $m (go.mod требует: ${req:-снапшот без хеша}) ==="
  [ -z "$req" ] && continue
  git -C submodules/$m fetch sagernet 2>/dev/null
  if ! git -C submodules/$m cat-file -e "$req" 2>/dev/null; then
    echo "  ❌ коммита нет в форке — ДРЕЙФ"; continue
  fi
  if git -C submodules/$m merge-base --is-ancestor "$req" HEAD 2>/dev/null; then
    echo "  ✅ содержится в нашей ветке"
  else
    echo "  ❌ ДРЕЙФ: недостаёт $(git -C submodules/$m rev-list --count HEAD..$req) коммитов"
    git -C submodules/$m log --oneline HEAD..$req | head -10
  fi
done
```

Для `utls` пин — тег `metacubex/utls vX.Y.Z` (сейчас `v1.9.0-alpha.1`), тоже без хеша.
Ветка `lx` форка должна содержать этот тег и отличаться от него пятью коммитами:

- cherry-pick refraction 6ebdceb — пресет Chrome 155;
- три наших вокруг него. Перед ним — только кодпоинты подписей ML-DSA. После — убранный
  тест рукопожатия ML-DSA и `HelloChrome_Auto`, оставленный на Chrome 133; Chrome 155
  включается явно именем `chrome_155`;
- наш поверх всех — новый файл `u_conn_release_lx.go` с `UConn.ReleaseHandshakeState`
  ([освобождение состояния рукопожатия](../SPECS/TASKS/086-UTLS_FORK/HISTORY.md#task-122)).

Firefox 148 с reuse key share и Safari 26.3 с `v1.9.0-alpha.1` приходят из самого metacubex.

```bash
req=$(grep -oE 'metacubex/utls v[0-9a-z.-]+' go.mod | head -1 | awk '{print $2}')
git -C submodules/utls fetch metacubex --tags 2>/dev/null
git -C submodules/utls merge-base --is-ancestor "$req" HEAD && echo "✅ lx содержит $req" || echo "❌ ДРЕЙФ: go.mod требует $req"
git -C submodules/utls diff --stat "$req" HEAD   # только файлы Chrome 155 / кодпоинтов ML-DSA / trust_anchors и u_conn_release_lx*.go
```

metacubex пересобирает историю между тегами: `v1.9.0-alpha.1` не потомок `v1.8.7`. Поэтому
`git log "$req..HEAD"` показывает и старую линию форка и для проверки не годится —
сравниваются деревья. Апстримный бамп `metacubex/utls` означает перенос:

1. боковая ветка от нового тега;
2. те же коммиты cherry-pick'ом поверх, без тех, что тег уже несёт;
3. один коммит на `lx` форка с деревом боковой ветки и двумя родителями — старым `lx` и
   боковой веткой.

Ветка `lx` форка не форс-пушится, старые гитлинки остаются достижимыми. metacubex внешние PR
не принимает, синк только своими силами. Условие снятия форка —
в [форке uTLS](../SPECS/TASKS/086-UTLS_FORK/SPEC.ru.md).

`sing-wireguard` и `sing-tailscale` — запиненный коммит апстрима плюс несколько наших на ветке `lx-1.15`; сверку
делает цикл выше:

- `sing-wireguard`: то, чего AmneziaWG и WARP не сделать снаружи модуля: тайминги AWG 3.x, MAC по слову типа на
  проводе, рукопожатие с сохранением сессии, туннель на одном семействе адресов. Швы собраны в `lx.go`; нулевое
  значение каждого оставляет поведение апстрима.
- `sing-tailscale`: путь до пира и последнее рукопожатие, предупреждения Health, вход с новым ключом, хук на
  принятый файл Taildrop.

Апстримный бамп = мерж нового пина в `lx-1.15` форка. Если апстрим перестроил историю — новая ветка от пина с
cherry-pick тех же коммитов. После этого запусти тесты форка и `transport/wireguard`: `awg_reference_test.go` сверяет
слой AmneziaWG с `submodules/wireguard-go`.

### 1.2 Апстримную ленту берут целиком, а не выборочными коммитами

> ⚠️ Cherry-pick «тех коммитов, на которые ругается компилятор» пропускает исправления гонок и рефакторинг
> блокировок: ошибок компиляции они не дают, а плавающие падения в рантайме дают. Апстримная лента
> рассчитана на работу целиком, поэтому бери её целиком.

Так сломался `v1.14.0-lx.20-rc.5`, когда WireGuard ещё был форком `wireguard-go`: из 14 недостающих коммитов `wireguard-go` взяли 3, по
признаку `undefined: device.PeerLookupFunc`. Пропущенными остались
`15b912c device: fix TOCTOU race during session state update` и
`2ad9837 device: refactor container locking for lock-order clarity`.
Получилось состояние, которого у апстрима никогда не было: сборка зелёная, юнит-тесты
зелёные, а на устройстве при каждом втором старте WireGuard-endpoint'а — nil-паника в
`udpNat.Start()`.

> ⚠️ Fast-forward форка на апстримную ветку снесёт наши коммиты: в апстриме нет ни одного. Переноси их
> поверх полной апстримной ленты, а не апстримные куски на нашу старую базу.

На линии 1.14 WireGuard — по-прежнему форк `wireguard-go`, ветка `lx`, и AmneziaWG лежит внутри него. Re-graft там
даёт историю, не связанную с `lx`, поэтому он вливается слиянием `-s ours --allow-unrelated-histories` со стороны
новой ленты: дерево — новая лента, старые коммиты остаются в истории. Старые
`lx-awg2-v003`/`v005`/`v007` — архив, туда не коммитить.

> ⚠️ После синка бампни `upstream.version` (в корне, рядом с `go.version`). Это база для
> `LX_VERSION` при локальной сборке `make -f Makefile.lx lx-build`. Релизный CI берёт версию из имени тега
> и этот файл не читает, поэтому забытый бамп заметят только пользователи, которые собирают по README.

Эта проверка ручная: в CI пин не с чем сверять. Версия апстрима в дереве не записана:
`constant/version.go` = `"unknown"`, версию ставит ldflags. Апстримные теги в форке неполные: на
`origin` из чистых апстримных лежат только старые (≤ `v1.13.11`), а `v1.13.13` и `v1.14.0-beta.*` есть лишь
в тех локальных клонах, где делали `git fetch upstream --tags`. Гейт на тегах пробовали
(коммит `5c621c089`, откачен `d7fa017a8`): локально зелёный, в CI красный. CI доложил
`1.13.11` — ту версию, которую видит пользователь с чистым клоном. Поэтому после синка
этот пункт сверяют глазами.

### 1.3 Второй класс дрейфа: API, которого нет в базе форка

Мерж может притащить внешнюю зависимость, которой нужен API из свежего сабмодуля.
Ядро при этом собирается, а AAR — нет, и узнаёшь об этом только от CI.

Случай с линии 1.14: апстрим поднял `tailscale` 1.92 → 1.102, а тот потребовал
`device.PeerLookupFunc`/`NewPeerConfig`/`SetPeerLookupFunc` из свежего `wireguard-go`.
Цепочка: `libbox/native_shell_session.go` → `protocol/tailscale/tailssh` →
`wgengine/wgcfg` → `wireguard-go/device`. На 1.15 то же возможно
между `sing-tailscale`, `sing-wireguard` и `sing-tun`: апстрим двигает их пины вместе, поэтому и наши форки
двигай вместе.

### 1.4 После закрытия дрейфа обязателен прогон на устройстве

Сборка и юнит-тесты не ловят этот класс багов, это показал `v1.14.0-lx.20-rc.5`. Если трогали
сабмодуль, до тега нужен живой прогон: туннель поднимается, DNS ходит, URL-тест меряет,
WG/AWG-узлы живы, узел Tailscale входит со старым `tailscaled.state`. Прогон повторяют несколько раз подряд: гонка проявляется не каждый раз.

### 1.5 Третий класс: новый формат сообщений, который отбрасывает классификатор AWG

Когда апстрим меняет размер или слово типа сообщений WireGuard, сборка и тесты чистого WireGuard остаются
зелёными. Слой AmneziaWG (`decode` в `transport/wireguard/awg_layer.go`) знает только те размеры, под которые
написан, — 148, 92 и 64 байта и данные, — а остальное отбрасывает. Сессия между пирами не создаётся, и в логе
причины нет.

Такое изменение уже было: постквантовое гибридное рукопожатие, где инициация растёт со 148 до 1348 байт, а ответ — с
92 до 1196. `sing-wireguard` его умеет, Tailscale включает его между двумя пирами, которые оба его поддерживают. На
линии 1.15 AmneziaWG это не касается: Tailscale через его слой не идёт. На линии 1.14 форк `wireguard-go` у них общий.
Когда `lx` возьмёт базу с `MessageHybridInitiationSize` или tailscale с capability version ≥ 152, перенеси коммит
форка `cadd7a2` вместе с тестом: без него между двумя узлами на таком ядре не ходило ничего, хотя
disco-ping проходил.

Поэтому после бампа `sing-wireguard` посмотри в диффе размеры сообщений. В прогон по §1.4 входят два узла
Tailscale на новом ядре, которые говорят друг с другом: один узел против старого пира гибридного рукопожатия не
включает.

## 2. Проверь, не ушёл ли апстрим вперёд

Проверка идёт перед каждым релизом. Линия отсчёта — `upstream/stable`, и только она. `upstream/testing`
всегда впереди: 2026-08-14 stable показывал ahead=0, а testing — ahead=233 от своей merge-base;
2026-09-14, после перестройки testing поверх stable, — 21. Гейт по testing всегда красный и блокирует
релиз без причины.

```bash
git fetch upstream --tags
# если merge-base == tip upstream/stable, дрейфа нет
git merge-base lx upstream/stable
git rev-parse upstream/stable
# что именно приехало (пусто = ничего):
git --no-pager log --oneline $(git merge-base lx upstream/stable)..upstream/stable
# апстримные теги на stable, которых ещё нет в нашей базе (пусто = нет):
git tag --list --no-merged lx --merged upstream/stable 'v*'
```

> ⚠️ Не меряй дрейф от `<наш-merge-коммит>^2`. Апстримные ветки регулярно force-push'атся, поэтому второй
> родитель нашего merge-коммита указывает на переписанную историю, и
> `git log/diff <merge>^2..upstream/stable` показывает нашу же дельту в обратную сторону («upstream удалил
> `option/platform.go`»). Надёжный сигнал — merge-base.

На релизе `v1.14.0-lx.16` (2026-07-26) такой замер показал «8 новых коммитов upstream», хотя все 8 уже были
влиты и merge-base совпадал с tip.

Если merge-base уехала, потому что force-push прошёл уже после твоего мержа, сверяй коммиты по темам:
после force-push хеши другие. Так было 2026-07-30: сразу после мержа 235 коммитов дрейф показал
«210 впереди».

```bash
comm -23 <(git log --format=%s $(git merge-base lx upstream/stable)..upstream/stable | sort) \
         <(git log --format=%s -260 lx | sort)
```

Что осталось в выводе — то и новое. Тогда из 210 «новых» в выводе осталось 5.
Такой хвост берётся `cherry-pick`, а не вторым мержем: второй мерж заново поднимет уже
разрешённые конфликты (в том случае — 49) против устаревшей базы.

- **merge-base == tip / 0 коммитов впереди** → апстрим синхронен, переходи к сборке и тегу (раздел 4).
- **>0 коммитов** → по умолчанию взять и смержить (раздел 3). Откладывать слияние можно только
  сознательно и с записанной причиной: например, апстримный коммит ломает наш слой и нужен отдельный
  разбор. Тогда запиши это в changelog-секцию релиза, чтобы дрейф был виден как известный.

Чем дольше копится дрейф, тем дороже и рискованнее слияние: конфликты в `.pb.go`, в
форк-сабмодулях, изменения интерфейсов adapter/*. Поэтому по умолчанию изменения берут: маленькие
частые мержи дешевле одного большого перед релизом.

## 2a. Сверь версии зависимостей, а не только коммиты

Проверка идёт перед каждым релизом. Нулевой дрейф по merge-base ещё не значит, что зависимости совпадают
с апстримными. Мерж приносит апстримные файлы (`build.yml`, `go.mod`, `.github/CRONET_GO_VERSION`,
скрипты тулчейна). Наши пины остаются как были: `go.version`, NDK и JDK в `lx-*.yml`, плагины protoc в `Makefile.lx`.
Ошибки расхождение не даёт: после мержа stable 2026-09-05 апстрим собирался на Go 1.26.7, а мы
до 2026-09-14 — на 1.26.6.

Ориентир — `upstream/stable`, кроме тулчейна Go: в `go.version` стоит самый свежий выпуск Go (решение
владельца 2026-12-12), он может быть новее, чем у stable. Любое другое расхождение либо устраняется до тега,
либо остаётся осознанно. Тогда причина пишется `lx:`-комментарием рядом с пином (как у `ndk-version: r28c` в
`lx-release.yml`) и строкой в changelog-секции релиза.

| Зависимость | Наш пин | С чем сверять |
|---|---|---|
| Язык: тулчейн Go | `go.version` | самый свежий выпуск на `go.dev/dl`; не старше `go-version:` в `upstream/stable:.github/workflows/build.yml` |
| Go ног macOS 10.13 и Win7 | `VERSION=` в `.github/setup_go_for_macos1013.sh` и `setup_go_for_windows7.sh` | ни с чем: это файлы апстрима, они приезжают мержем; с `go.version` могут расходиться ([файл-пин тулчейна Go](../SPECS/TASKS/049-GO_TOOLCHAIN_PIN_FILE/SPEC.ru.md#24-текущее-значение-и-сборки-для-старых-систем)) |
| Язык: `go.mod` | директивы `go` / `toolchain` | `upstream/stable:go.mod` — совпадают |
| Go-модули | блок `require` в `go.mod` | `upstream/stable:go.mod` — набор совпадает; `replace` на форк-сабмодули — раздел 1.1 |
| Форк-сабмодули | `submodules/{sing-wireguard,sing-tailscale,sing-tun,utls}` | раздел 1.1 |
| naive / cronet-go | `.github/CRONET_GO_VERSION` | тот же файл в `upstream/stable`; после бампа — вручную `lx-musl-toolchain-mirror.yml` ([зеркало musl-тулчейна](../SPECS/TASKS/023-MUSL_TOOLCHAIN_MIRROR/SPEC.ru.md)) |
| Android | `ndk-version`, OpenJDK в `lx-*.yml` | `ndk-version` / `java-version` в апстримном `build.yml` |
| Кодогенерация | `LX_PROTOC_GEN_GO_VERSION`, `LX_PROTOC_GEN_GO_GRPC_VERSION` в `Makefile.lx` | `google.golang.org/protobuf` / `grpc` в `go.mod` и стиль сгенерированного кода апстрима |
| База версии | `upstream.version` | `git describe --tags --abbrev=0 upstream/stable` |
| GitHub Actions | мажоры `uses:` в `lx-*.yml` | те же actions в апстримных воркфлоу — наши не старше |

```bash
git fetch upstream --tags
S=upstream/stable
modlist() { awk '/^require \($/{r=1;next} r&&/^\)$/{r=0;next} r&&NF>=2&&$1!~/^\/\//{print $1, $2} /^require [^(]/{print $2, $3}'; }
acts() { grep -hoE 'uses: [A-Za-z0-9_.-]+/[A-Za-z0-9_./-]+@[^ ]+( # v[0-9.]+)?' \
  | sed -E 's/@[0-9a-f]{40} # /@/; s/^uses: //; s/@/ /' | sort -u \
  | awk '{v[$1]=(v[$1]?v[$1]",":"")$2} END{for(k in v)print k, v[k]}' | sort; }
echo "Go:     lx=$(cat go.version)  stable=$(git show $S:.github/workflows/build.yml | grep -oE 'go-version: *[0-9.]+' | awk '{print $2}' | sort -u | xargs)  scripts: $(grep -hoE 'VERSION="[0-9.]+"' .github/setup_go_for_*.sh | sort -u | xargs)"
echo "go.mod: lx=$(grep -E '^(go|toolchain) ' go.mod | xargs)  stable=$(git show $S:go.mod | grep -E '^(go|toolchain) ' | xargs)"
diff <(git show $S:go.mod | modlist | sort) <(modlist < go.mod | sort) && echo "require: == stable"
echo "cronet: lx=$(cat .github/CRONET_GO_VERSION)  stable=$(git show $S:.github/CRONET_GO_VERSION)"
echo "NDK:    lx=$(grep -hoE 'ndk-version: *[a-z0-9]+' .github/workflows/lx-*.yml | awk '{print $2}' | sort -u | xargs)  stable=$(git show $S:.github/workflows/build.yml | grep -oE 'ndk-version: *[a-z0-9]+' | awk '{print $2}' | sort -u | xargs)"
echo "JDK:    lx=$(grep -hoE 'openjdk-[0-9]+' .github/workflows/lx-*.yml | sort -u | xargs)  stable=$(git show $S:.github/workflows/build.yml | grep -oE 'java-version: *[0-9]+' | awk '{print $2}' | sort -u | xargs)"
echo "protoc: $(grep -E '^LX_PROTOC' Makefile.lx | tr -s ' ' | xargs)  go.mod: $(grep -E 'google.golang.org/(protobuf|grpc) ' go.mod | xargs)"
echo "base:   upstream.version=$(cat upstream.version)  stable=$(git describe --tags --abbrev=0 $S)"
join -a2 -e '—' -o 0,1.2,2.2 <(git show $S:.github/workflows/build.yml | acts) <(cat .github/workflows/lx-*.yml | acts) | column -t
# актуальные выпуски Go — go.version идёт за самым свежим:
curl -s 'https://go.dev/dl/?mode=json' | grep -oE '"version": *"go[0-9.]+"' | grep -oE 'go[0-9.]+' | sort -u
```

- Всё совпадает или расхождение уже помечено `lx:` с причиной → дальше.
- Апстрим поднял версию → поднять следом до тега; смена тулчейна или версии зависимости требует
  полной релизной сборки (раздел 2b).
- У Go вышел выпуск → поднять `go.version`, не дожидаясь stable, и прогнать полную релизную сборку
  (раздел 2b).
- `require` отличается от stable → это либо невлитый апстрим (раздел 3), либо наша новая
  зависимость — её назвать в changelog.

## 2b. Полная релизная сборка без публикации (dry run)

Всю релизную матрицу собирает только `lx-release.yml`: windows вместе с Win7 на патченом тулчейне, linux
mips, darwin вместе с ногой macOS 10.13, linux-musl с UPX-копиями, `libbox` + `libbox-legacy`. `lx-ci` на
пуше собирает нативный linux и тестирует `lxd` на Windows; ручной запуск `lx-ci` добавляет cross, AAR и
четыре цели musl. Флаг `dry_run` запускает релизную матрицу без публикации:

```bash
gh workflow run lx-release.yml --ref lx -f tag=v<следующая-версия>-dryrun -f dry_run=true
gh run list --workflow lx-release.yml --limit 1      # id прогона
gh run watch <id> --exit-status
```

- Джоба `publish release` пропускается: GitHub Release не создаётся, тег в origin не появляется.
  AAR-джоба ставит тег только локально в раннере, для `git describe`. Артефакты остаются в прогоне.
- `tag` в dry run только прошивает версию в бинарники. Суффикс `-dryrun` нужен, чтобы артефакт
  нельзя было спутать с релизом.
- Dry run обязателен, если с прошлого релиза менялся тулчейн или версия любой зависимости из
  раздела 2a. Иначе первой полной сборкой на новом тулчейне станет сам релиз.
- Проверь, каким тулчейном собрана каждая джоба. Сводный `gh run view <id> --log` отдаёт логи
  не всех джоб, поэтому проверяй по одной:

  ```bash
  gh run view <id> --json jobs --jq '.jobs[] | select(.conclusion=="success") | "\(.databaseId) \(.name)"' |
    while read -r jid name; do
      echo "$name: $(gh api repos/Leadaxe/sing-box-lx/actions/jobs/$jid/logs | grep -oE 'Successfully set up Go version [0-9.]+|Environment: go[0-9.]+' | sort -u | xargs)"
    done
  ```

  У `build windows/386` строка пустая: это Win7 на патченом тулчейне апстрима из кеша. Его версия —
  `VERSION=` в `.github/setup_go_for_windows7.sh` (раздел 2a).
- Убедись, что ничего не опубликовано: `gh release view v<версия>-dryrun` → `release not found`,
  а `gh api repos/Leadaxe/sing-box-lx/releases/latest -q .tag_name` возвращает прежний тег.

## 3. Возьми изменения апстрима: мерж, затем сборка

```bash
git checkout lx
git merge upstream/stable             # merge, не rebase
```

Правило для любого конфликта: сохранить lx-семантику, принять логику апстрима. Зоны, которые
конфликтуют чаще всего:

- `daemon/*.pb.go` / `*.proto` — наши поля аддитивны (`Connection.detourList = 23`, всё сообщение
  `DnsQueryEvent`). Если апстрим перегенерировал дескрипторы, слей `.proto`, сохрани lx-поля и
  перегенерируй через `make -f Makefile.lx lx-proto`: он ставит плагины protoc, запиненные в
  `Makefile.lx`. `.pb.go` руками не правят.
- **Четыре форк-сабмодуля** — `submodules/sing-wireguard`, `submodules/sing-tailscale`,
  `submodules/sing-tun`, `submodules/utls`. Апстримный бамп не принимай вслепую, в том числе коммит вида
  «Update sing-tun» и бамп `metacubex/utls` в `go.mod`. Такой бамп уводит `replace` с
  форка и откатывает наши патчи:

  | Сабмодуль | Что теряется |
  |---|---|
  | `sing-wireguard` | тайминги и рукопожатия AmneziaWG, [рукопожатие после отказа WARP](../SPECS/TASKS/195-WG_WARP_SESSION_REFUSAL/SPEC.ru.md), [туннель на одном семействе адресов](../SPECS/TASKS/069-WG_V6_BIND_FAIL_KILLS_V4/SPEC.ru.md) |
  | `sing-tailscale` | [путь до пира](../SPECS/TASKS/115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md), [вход с новым ключом](../SPECS/TASKS/149-TAILSCALE_LOGIN_TOGGLE/SPEC.ru.md), [владелец файла Taildrop](../SPECS/TASKS/181-LXD_TAILDROP_FILE_OWNER/SPEC.ru.md) |
  | `sing-tun` | [самолечение acceptLoop](../SPECS/TASKS/040-SINGTUN_ACCEPTLOOP_SELFHEAL/SPEC.ru.md), [возврат `rp_filter` при закрытии auto-redirect](../SPECS/TASKS/173-AUTO_REDIRECT_RP_FILTER_RESTORE/SPEC.ru.md), [предел простоя полузакрытого splice](../SPECS/TASKS/186-TCP_HALF_CLOSE_IDLE_TIMEOUT/SPEC.ru.md), [конец проб закрытого окна](../SPECS/TASKS/205-GO_STACK_ZERO_WINDOW_PROBES/SPEC.ru.md) |
  | `utls` | [пресет Chrome 155, освобождение состояния рукопожатия](../SPECS/TASKS/086-UTLS_FORK/SPEC.ru.md) |

  `sing-wireguard` и `sing-tailscale` без наших коммитов не соберутся: ядро зовёт функции, которые есть только в
  форках. Об откате `sing-tun` ничто не сообщает: всё собирается, тесты пакета зелёные, а баг возвращается в поле. Поэтому
  после мержа, тронувшего `go.mod`, сверь `go list -m` по всем четырём:

  ```bash
  go list -m github.com/sagernet/sing-wireguard github.com/sagernet/sing-tailscale github.com/sagernet/sing-tun github.com/metacubex/utls
  # каждый должен резолвиться в => ./submodules/<name>
  ```

  Для `utls` страж есть и в сборке: если `replace` съехал на голый metacubex, `./common/tls/` с тегом
  `with_utls` не компилируется, потому что `HelloChrome_155` там не определён. Сами пресеты держит
  `go test -tags with_utls ./common/tls/` (`TestLxFirefox…`, `TestLxRealityFingerprints…`): он падает,
  если `HelloFirefox_Auto` перестал быть Firefox 148 или гибридный key share ушёл из
  `chrome`/`firefox`/`safari`.
- `experimental/libbox/ffi.json` — апстримный, без наших правок. Теги AAR — `LX_FFI_TAGS_ADD` и
  `LX_FFI_TAGS_REMOVE` в `Makefile.lx`, они накладываются на копию файла: если апстрим поменял свои
  списки тегов, сверь их с этими двумя.
- `common/dialer/dialer.go` / `default.go` — если апстрим поменял, какие поля dial `NewWithOptions`
  применяет под `detour`, обнови списки `ignoredUnderDetour` и `readByProtocol` в `box_lx_detour.go`
  ([цепочка как перезапись `detour`](../SPECS/TASKS/073-CHAIN/HISTORY.md#task-165)). Устаревший список ошибается только в показе `GetOutboundConfig`, поведение
  остаётся за апстримом.
- `box.go`, `dns/client*.go`, `route/route.go`, `common/trafficcontrol/tracker.go` — несут lx-наблюдаемость
  поверх логики апстрима. При конфликте сохрани апстримное поведение резолва и роутинга; наши
  emit/Detour аддитивны (аудит чистоты — в коммите 3505beb6).

После мержа собери и прогони оба пути до тега:

```bash
go build ./...
go build -tags with_lx_command ./...
gofmt -l box.go common/dnstrack/manager.go dns/client.go dns/client_log.go \
        dns/transport_adapter.go route/route.go common/trafficcontrol/tracker.go \
        daemon/started_service_command_lx.go experimental/libbox/command_client_command_lx.go
make -f Makefile.lx lx-check     # собрать lx-бинарь + check всех конфигов в lx-test/config
```

Если мерж принёс заметные изменения апстрима, добавь строку про апстримную базу в changelog-секцию
релиза, как в `b8ff5c78`: «rc.6 также несёт upstream alpha.35 merge».

Каждый мерж записывается в [мержи апстрима](../SPECS/TASKS/051-UPSTREAM_MERGES/SPEC.ru.md), в той же ветке,
что и мерж. Новый номер задачи под синк не заводится. Запись — сверху в её `HISTORY.md`,
с якорем `<a id="sync-YYYY-MM-DD"></a>` (дата коммита мержа), плюс строка в оглавлении; разделы — как
у прошлых записей (что принёс апстрим, сабмодули, конфликты ядра, аудит автослияния, принятые
изменения поведения, зависимости, [хотфиксы](../SPECS/FEATURES/004-HOTFIXES/FEATURE.ru.md), проверки, прогон
по §1.4, что осталось). Тем же коммитом её `SPEC.md` переписывается под новое состояние: база, хвост синка, действующие
изменения поведения, хотфиксы, зона конфликтов. Changelog и заметки к релизу ссылаются на запись:
`https://github.com/Leadaxe/sing-box-lx/blob/lx/SPECS/TASKS/051-UPSTREAM_MERGES/HISTORY.md#sync-YYYY-MM-DD`.

## 4. Обнови changelog и заметки к релизу, затем режь тег

1. Допиши секцию в [docs-lx/lx-changelog.md](lx-changelog.md). Заголовок строго `#### v<тег-без-v>`,
   например `#### v1.14.0-lx.16`. Для rc/alpha/beta `lx-release.yml` извлекает эту секцию в
   заметки к релизу через `awk`, если нет файла из шага 1b. Неверный или отсутствующий заголовок
   даёт заглушку или чужие заметки, без ошибки.
   Промоут rc-линии в stable — отдельная секция, а не переиспользование секции последней rc:
   для тега `v1.14.0-lx.16` нужна секция `#### v1.14.0-lx.16`, сводящая содержимое rc.1–rc.N.

   1b. Для stable-тега напиши `docs-lx/releases/v<тег-без-v>.md` по правилам и скелету из
   [TEMPLATE.md](releases/TEMPLATE.md): двуязычный TL;DR + блоки 🇬🇧/🇷🇺 с секциями
   🆕/🔧/🐛/🧰. Заголовки пунктов — польза или симптом глазами пользователя; rc.1–rc.N сводятся
   в один пункт на тему. Веди файл черновиком по ходу rc-линии; перед тегом вычитай его в рендере и
   убери draft-комментарий. Если файл существует, он полностью замещает
   changelog-секцию в теле релиза, для rc-тегов тоже.

   Проверь извлечение фолбэка до тега тем же кодом, что в CI:

   ```bash
   VERSION=1.14.0-lx.16   # тег без ведущей v
   awk -v v="#### v${VERSION}" '$0==v {f=1; next} /^#### / {f=0} f' docs-lx/lx-changelog.md
   ```

   Пустой вывод → в релиз уйдёт заглушка. Захват соседних `####` → в заметки попадут чужие секции.
2. Закоммить ветку, создай тег и запушь их одной командой, ветку первой. Если тег уйдёт один, он укажет на
   коммит, которого нет в origin, — так было на rc.1. Если git по HTTPS не может прочитать имя
   пользователя, подставь токен `gh`:

   ```bash
   git tag v<тег>
   git push "https://x-access-token:$(gh auth token)@github.com/Leadaxe/sing-box-lx.git" lx v<тег>
   ```

3. CI `lx-release.yml` соберёт desktop-архивы и AAR (`libbox` + `libbox-legacy`) и опубликует релиз со
   сгенерированными заметками. Prerelease или stable решает суффикс тега: `-rc./-alpha./-beta.` →
   prerelease, без суффикса → stable «Latest». Если после пуша прогон не появился, запусти его руками на
   том же теге: `gh workflow run lx-release.yml --ref v<тег> -f tag=v<тег>`.
4. Проверь прогон: `gh run list --workflow lx-release.yml`, дождись `completed success`. Затем
   убедись, что в релизе есть AAR, заметки совпадают с источником (release-файл или changelog-секция
   для rc), `<details>`-блоки отрендерились, а футер «Previous release» указывает на верный тег.

## 5. Проверки после релиза

- `gh release view v<tag>`: assets на месте, флаг prerelease соответствует суффиксу тега, заметки верные.
  Для stable дополнительно: `gh api repos/Leadaxe/sing-box-lx/releases/latest -q .tag_name` должен вернуть этот тег.
- Отметка «Latest» принадлежит новейшей линии. `lxd update` ставит тот релиз, который GitHub
  помечает как latest. После первого стабильного 1.15 стабильный релиз линии 1.14 не должен
  забирать отметку: хост на 1.15 получит отказ «installed … is newer than …». Для такого релиза
  команда выше должна по-прежнему возвращать тег 1.15; если нет, верните отметку:
  `gh release edit v<тег 1.15> --latest`.
- Ссылки в заметках ведут на ветку `lx`: `/blob/lx/...` захардкожено в `lx-release.yml`. Если `lx`
  отстала от релизного коммита, ссылки на новые файлы отдают 404. На `v1.14.0-lx.16` ветка
  отставала на 28 коммитов, и ссылки на `SPECS/FEATURES/013-DNS_GROUP` были бы битыми. Проверка:

  ```bash
  grep -ohE 'https://github.com/Leadaxe/sing-box-lx/blob/[^)"]+' <(gh release view v<tag> --json body -q .body) \
    | sort -u | while read -r u; do echo "$(curl -s -o /dev/null -w '%{http_code}' -L "$u")  $u"; done
  ```

  Работа идёт прямо на `lx`, поэтому расхождение возможно, только если тег срезан с другой ветки.
- Скачай один архив, сверь checksum с `SHA256SUMS` и запусти бинарь. `sing-box version` должен
  показать версию тега, тот же revision и полный набор тегов сборки. В desktop-архивах
  `with_clash_api` обязан присутствовать: внешние дашборды управляют бинарём через Clash API. Его дропает
  только AAR.
- Для фич наблюдаемости и атрибуции (DNS-стрим, Detour) проверка на устройстве обязательна.
  Сборка и proto round-trip не ловят баги registry-key, fast-path-hijack и ctx-timing; случаи —
  в [истории DNS-стрима](../SPECS/TASKS/018-DNS_QUERY_STREAM/HISTORY.md).

---

## Одной строкой

`fetch upstream → merge-base сверить с tip → версии зависимостей сверить со stable → если впереди,
merge себе → запись в мержи апстрима → build+gofmt+lx-check → сменился тулчейн или зависимость — dry run
lx-release → changelog (+проверить awk; для stable ещё docs-lx/releases/v<тег>.md) → push ветки lx и тега →
сверить заметки/ассеты/checksum`.

Дрейф и версии зависимостей проверяются каждый раз, дрейф — только по merge-base. Слияние
и подъём версий вслед за stable — порядок по умолчанию; пропуск — осознанное исключение с
записанной причиной.

## 6. Линия 1.15: чем отличается порядок

Рядом выпускаются две линии: 1.14 из `lx` и 1.15 из `lx-1.15`. Разделы 0–5 написаны для `lx`. На
`lx-1.15` порядок тот же (сабмодули, ядро, сборка, changelog, ветка, тег); здесь перечислено, что в нём
заменить.

### 6.1 Ветка, база, теги и сабмодули

| | Линия 1.14 | Линия 1.15 |
|---|---|---|
| Ветка | `lx` | `lx-1.15` |
| База апстрима, по ней меряется дрейф | `upstream/stable` | `upstream/testing` |
| Релизные теги | `v1.14.<патч>-lx.<N>`, стабильные | `v1.15.0-lx.1-rc.<N>`, только пререлизы; нумерация `lx.<N>` своя |
| Где записан синк | [мержи апстрима](../SPECS/TASKS/051-UPSTREAM_MERGES/SPEC.ru.md) | [перевод базы на 1.15](../SPECS/TASKS/155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md), §5a |
| Форк-сабмодули | пять: `wireguard-go`, `sing-tun`, `gvisor`, `utls`, `sing-quic` | четыре: `sing-wireguard`, `sing-tailscale`, `sing-tun`, `utls`; плюс `wireguard-go` для тестов |
| Ветки форков, на которые указывают гитлинки | `lx` в каждом | `lx-1.15` в каждом, кроме `utls`; `lx` в `utls`, один коммит на обе линии |
| `LX_TAGS` | с `with_gvisor` и `http2legacy` | без них, с `with_ikev2`, `with_acme`, `with_ccm`, `with_ocm`, `with_cloudflared`, `with_usbip` |
| Android AAR | `make lib_android`, gomobile | `make -f Makefile.lx lx-libbox`, sing-ffi |

`lx-1.15` в `lx` не вливается: `lx` остаётся на стабильной линии, а 1.15 выходит только пререлизами из
своей ветки, пока апстрим не переведёт 1.15 в `stable`.

### 6.2 Синк с `upstream/testing`

Порядок — как в разделах 1 и 3: сначала форк-сабмодули, потом мерж `lx` (§6.3), потом `upstream/testing`.

- **Дрейф.** Проверка раздела 2, где вместо `lx` и `upstream/stable` стоят `lx-1.15` и
  `upstream/testing`: merge-base равен вершине — дрейфа нет.
- **Апстрим перестраивает `testing` force-push'ем**, и среза, влитого в прошлый раз, в новой истории
  обычно нет. Простой `git merge` тогда сводит коммиты апстрима с их же прежними версиями. Поэтому
  мерж трёхсторонний с явной базой — прошлым срезом; его хеш стоит в строке «Срез апстрима» задачи:

  ```bash
  git fetch upstream
  git merge-tree --merge-base=<прошлый срез> lx-1.15 upstream/testing
  ```

  Результат записывается мерж-коммитом со вторым родителем `upstream/testing`. После этого
  merge-base снова равен вершине, и следующий синк считается от неё.
- **Автослияние ничего не потеряло.** У каждого файла апстрима, который трогает форк, разница с
  апстримом до синка и после него должна совпасть, либо изменение должно быть объяснено.
- **Сабмодули.** Цикл из §1.1 работает как есть: нужные коммиты он берёт из `go.mod` этой ветки.
  Форки сливаются со своим апстримом так же, с прошлым пином в роли базы, если и та ветка перестроена.
- **Версии зависимостей** (раздел 2a): в скрипте `S=upstream/testing`.

### 6.3 Правки между линиями

- **Из `lx` в `lx-1.15` — мержем ветки.** Правка, нужная обеим линиям, делается в `lx` и приходит с
  `git merge lx`. Синк `upstream/stable`, который есть в `lx`, этим мержем не переносится: файлы
  апстрима, `go.mod`, `upstream.version` и гитлинки `clients/*` остаются как на
  `lx-1.15`, а правки апстрима приходят с `upstream/testing`. Гитлинки форков остаются на ветках
  `lx-1.15`.
- **После мержа `lx` ветка может не собираться** до следующего синка с `upstream/testing`: бэкпорты в
  `stable` написаны под API 1.14.
- **Из `lx-1.15` в `lx` ничего не вливается.** Если код линий различается, правка коммитится в каждую
  отдельно. То, что есть только на 1.15 (`masque-client`, поток отказанных соединений), остаётся в
  `lx-1.15`.
- **Правка в форк-сабмодуле**, общем для обеих линий (`sing-tun`, `utls`), коммитится в ветку каждой линии, и каждая
  линия двигает свой гитлинк. Правку в WireGuard или AmneziaWG пишут дважды: для `wireguard-go` на 1.14 и для
  `transport/wireguard` или `sing-wireguard` на 1.15.

### 6.4 CI, dry run и релиз

- `lx-ci` запускается на push в `lx` и в любую ветку `lx-*`, в том числе в `lx-1.15`.
- Сборке AAR линии 1.15 для устройства ветка нужна дважды: `--ref` выбирает воркфлоу с шагами этой
  линии, `branch` — исходники. Без `--ref` пойдут шаги `lx`, а они к 1.15 не подходят:

  ```bash
  gh workflow run lx-build.yml --ref lx-1.15 -f target=android-aar -f branch=lx-1.15
  ```

- Dry run из раздела 2b:

  ```bash
  gh workflow run lx-release.yml --ref lx-1.15 -f tag=v1.15.0-lx.1-rc.<N>-dryrun -f dry_run=true
  ```

- Секция changelog — `#### v1.15.0-lx.1-rc.<N>` в файле ветки `lx-1.15`; из неё берутся ноты пререлиза.
- `lx-release.yml` этой ветки пишет в служебный каркас нот `lx-1.15` и ссылки на `/blob/lx-1.15/`. В
  самой секции на документы, которые есть только на этой линии или отличаются на ней, ссылаться
  через `/blob/lx-1.15/`.
- Пушить `lx-1.15`, потом тег. Суффикс `-rc.<N>` публикует пререлиз, поэтому «Latest» остаётся за линией
  1.14.
- Ноги macOS 10.13 и Windows 7 собираются патченым Go апстрима, и его версия на линиях разная:
  `VERSION=` в `.github/setup_go_for_macos1013.sh` и `setup_go_for_windows7.sh`.
- `lx-arch-map.yml` есть только на этой линии: push с правками в `docs-lx/arch-map/` публикует карту
  архитектуры на GitHub Pages.
