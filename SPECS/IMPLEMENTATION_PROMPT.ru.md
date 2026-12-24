# IMPLEMENTATION_PROMPT — sing-box-lx

> 🌐 English version: **[IMPLEMENTATION_PROMPT.md](IMPLEMENTATION_PROMPT.md)**.

Правила реализации задач. Применять вместе с [CONSTITUTION.md](CONSTITUTION.ru.md) и SPEC/PLAN/TASKS конкретной задачи.

---

## 1. Философия

Ты строишь не «ещё один sing-box», а дельту над upstream. Хорошая дельта — та, которую через месяц можно за 10 минут переставить на новый тег. Поэтому: меньше тронутых upstream-строк > красивая абстракция; новый файл > правка существующего; build-tag > безусловный код.

---

## 2. Definition of Done

Задача закрыта, когда:

1. **Сборка без тегов** = поведение upstream:
   `go build ./...` — ок, фичи отсутствуют.
2. **Сборка с тегами** включает фичи:
   `make -f Makefile.lx lx-build` — единственный источник истины по набору тегов
   (`make -f Makefile.lx lx-print-tags`) и обязательному `-checklinkname=0` в ldflags.

   > ⚠️ Полный набор (с `badlinkname`) линкуется на тулчейне из `go.version`, но только с
   > `-checklinkname=0`. Голый `go build -tags ...` без него не слинкуется: собирай через `lx-build`,
   > он передаёт флаг.

3. `go vet ./...` и `go test ./...` зелёные (для затронутых пакетов как минимум).
4. `./sing-box check -c <тест-конфиг>` принимает конфиг с новой фичей (xhttp-транспорт / awg-endpoint).
5. Все правки upstream-файлов обёрнуты `// lx:begin <feat>` / `// lx:end <feat>` и лежат в отдельных коммитах.
6. **TASKS.md** отражает факт (`[x]`), заполнен **IMPLEMENTATION_REPORT.md**.
7. Статус задачи (шапка SPEC.md + Roadmap в SPECS/README.md) выставлен в **C** при приёмке.

---

## 3. Git-дисциплина

### 3.1 Ветки
- `lx` — рабочая и релизная ветка (default). Синхронизация с upstream — ручной merge `upstream/stable` (см. §3.3); `lx` никогда не форс-пушится.
- Фичевые ветки от `lx`: `lx-specNNN-<кратко>` (примеры из истории: `lx-spec020-idle-suspend`, `lx-spec022-audit-fixes`, `lx-xhttp-streamone`) — вливаются в `lx` обычным способом.

### 3.2 Коммиты
- Формат: `<префикс>: <что> (SPEC NNN)`, по-английски. Префикс:
  - имя пакета, как в апстриме, для правки внутри него — `route: early pass tests of lx.fast_fail (SPEC 187)`;
  - `lx(<фича>):` для кода фичи форка — `lx(xhttp): match configured header names without regard to case`;
  - `fix(lx):` для исправления, `docs(lx):` для документации и спек, `ci(lx):` для CI.
- **Атомарность по зонам:** правки upstream-файлов (диспетчер, опции, константы, go.mod) — отдельными коммитами от нового кода. Так при merge-конфликте видно ровно, что и где.
- Порядок коммитов в дельте (от «нулевого конфликта» к «точкам касания»):
  1. новые пакеты/файлы;
  2. `// lx:` правки upstream-файлов;
  3. `go.mod`/`go.sum`/submodule;
  4. build-tag проводка (`include/*`), CI.

### 3.3 Ритуал синка с upstream и релиза
Полный актуальный ритуал — **[docs-lx/lx-release-runbook.md](../docs-lx/lx-release-runbook.ru.md)**. Скелет:
```sh
git fetch upstream
git merge-base lx upstream/stable    # дрейфа нет, если == tip upstream/stable
git checkout lx
git merge upstream/stable            # ручной merge; НЕ rebase, НЕ force-push
# конфликты ожидаемы ТОЛЬКО в // lx: зонах upstream-файлов, go.mod и гитлинках сабмодулей
# пересобрать (make -f Makefile.lx lx-build), gofmt lx-файлов, lx-check; прогнать DoD
# записать синк: запись в HISTORY.md и новое состояние в SPEC.md задачи 051 (номер под синк не заводить)
git push origin lx                   # ветку ДО тега
git tag v<X.Y.Z>-lx.<N> && git push origin v<X.Y.Z>-lx.<N>   # тег из СУПЕРПРОЕКТА, не из каталога сабмодуля
```
Каждый синк — запись в [SPEC 051 UPSTREAM_MERGES](TASKS/051-UPSTREAM_MERGES/SPEC.ru.md), не новая задача; как оформлять — §1 этой спеки и runbook §3. Если merge дал конфликт вне `// lx:` зоны, изоляция нарушена: это дефект дельты, а не upstream. Секция `#### v<X.Y.Z>-lx.<N>` в `docs-lx/lx-changelog.md` должна существовать до пуша тега, а стабильному тегу нужен ещё файл `docs-lx/releases/v<X.Y.Z>-lx.<N>.md`: `lx-release.yml` берёт релиз-ноты из этого файла, а если его нет — из секции changelog.

---

## 4. Консоль и осторожность

- Не запускать интерактивные git-флаги (`-i`).
- Ветку `lx` не форс-пушить; `--force-with-lease` — только на фичевых ветках.
- Все форк-сабмодули (`submodules/sing-wireguard` = Leadaxe/sing-wireguard-lx, `submodules/sing-tailscale` = Leadaxe/sing-tailscale-lx, `submodules/sing-tun` = Leadaxe/sing-tun-lx, `submodules/utls` = Leadaxe/utls-lx, `submodules/wireguard-go`, только для тестов) обновлять осознанно: пинить конкретный коммит, встречные upstream-бампы гитлинков на мерже не принимать вслепую. Коммит сабмодуля пушить до суперпроекта (иначе CI падает «not our ref»).

---

## 5. Контракт выхода (что вернуть после реализации)

1. Список изменённых/новых файлов с разбивкой **new pkg / `// lx:` upstream / deps / wiring**.
2. Команды сборки (с тегами) и результат DoD-чеклиста.
3. Точная зона возможных конфликтов при следующем merge (какие upstream-файлы тронуты).
4. Что осталось вне скоупа (например, server-сторона).
