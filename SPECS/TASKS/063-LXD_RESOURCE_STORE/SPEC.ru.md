# SPEC: 063 — LXD_RESOURCE_STORE

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — второй payload admin-плоскости: REST-CRUD над файловыми ресурсами (`.srs` rule-set, geo-базы), на которые ссылается конфиг |
| Статус | C (complete) — в дереве, юниты зелёные (`go test -tags with_lxd ./lxd/`), бинарник `make -f Makefile.lx lx-build` собран, сквозное демо на macOS проведено живьём (скомпилированный `.srs` → PUT → apply `type:local` → 409-гуард → освобождение → delete → санитизация) |
| Ветка | `lx` |
| Base | `25f82921a` |
| Связанные | [SPEC 056](../056-LXD_APPLY_ROLLBACK/SPEC.ru.md) (apply/rollback/store), [SPEC 057](../057-LXD_MTLS_SERVICE/SPEC.ru.md) (mTLS-пин, операторские routes), [FEATURE 014](../../FEATURES/014-LXD_DAEMON/FEATURE.ru.md) |

**Touches:** пакет `lxd/` — новый файл `resources.go` (стор ресурсов) +
маршруты в [lxd/admin.go](../../../lxd/admin.go); переиспользует `store.writeAtomic`
из [lxd/store.go](../../../lxd/store.go) и `contentSHA` из
[lxd/apply.go](../../../lxd/apply.go). Гуард ссылок читает `activeContent` и
last-good через `controller`. Апстримные файлы — не трогаются.

## Оглавление

- [Why](#why)
- [Design](#design)
- [Out of scope](#out-of-scope)
- [Acceptance](#acceptance)

## Why

Конфиг ссылается на внешние файлы — скомпилированные rule-set `.srs`
(`type: local`, `format: binary`), geo-базы, — а admin-плоскость принимала только
тело конфига (`POST /admin/apply`, одна JSON-строка). Файлы приходилось класть
мимо демона (scp/rsync прямо в `state_dir`), хотя настройка должна управляться
снаружи через один канал.

`type: remote` (ядро само тянет по URL) не подходит: источник правды по
ресурсам — оператор снаружи, а не публичный HTTP-хост. Ради своих `.srs` ему
пришлось бы держать промежуточный веб-сервер.

Нужен второй канал доставки: залить ресурс по имени, спросить «что лежит и с
каким хешом», получить путь для конфига. Хеш обязателен — по нему клиент делает
diff перед заливкой и не заливает то, что уже лежит на демоне.

## Design

**Адресация по имени, хеш — метадата версии.** Ресурс кладётся под стабильным
именем: путь = `<resources_dir>/<name>`, всегда один. В конфиге оператор
раз прописывает `path`, дальше только перезаливает содержимое под тем же именем.
`sha256` возвращается в каждом ответе — клиент сравнивает локально и льёт только
изменённое. (Модель B по обсуждению владельца: named снаружи, не
content-addressed.)

**`path` в ответе — абсолютный.** Каждый ответ, где есть `path`, отдаёт абсолютный путь, равный `<resources_dir>/<name>`, где
`resources_dir` — абсолютная папка, которую отдаёт `GET /admin/info`: `resources.dir` из `daemon.json`, по
умолчанию `<state_dir>/resources` ([SPEC 180](../180-LXD_DAEMON_JSON_SECTIONS/SPEC.ru.md) §3). Клиент копирует его в конфиг как есть и не собирает путь сам —
тот же принцип «clients use it instead of hard-coding the daemon's paths», что
уже заложен в `handleInfo`. Абсолютность обязательна: `type: local, path:`
резолвит относительный путь от cwd процесса ядра, и относительный `path` сломал
бы конфиг при другом cwd. Решение владельца: только абсолютный.

**Эндпоинты** (та же аутентификация, что у остальных admin-routes: mTLS-пин, либо
Bearer в dev/loopback — регистрируются на основном `mux`, не на операторском
loopback-only; лаунчер обязан доставать до них по сети):

| Эндпоинт | Семантика |
|---|---|
| `GET /admin/resources` | список: `[{name, sha256, size, path}]` — клиент забирает разом, дифает хеши |
| `PUT /admin/resources/{name}` | залить/перезаписать; тело = сырые байты; ответ `{name, sha256, size, path}`; занятое имя (на него ссылается активный или last-good конфиг): набор правил `.srs`/`.json` заменяется после проверки, с прежней копией до подтверждения ядром; негодный — **422**, прочие файлы — **409** (гуард B2, [SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.ru.md)) |
| `GET /admin/resources/{name}` | метадата одного имени `{name, sha256, size, path}`; 404 если нет |
| `GET /admin/resources/{name}/content` | скачать сырые байты (проверка/бэкап); `Content-Type: application/octet-stream`; 404 если нет |
| `DELETE /admin/resources/{name}` | удалить; **409** если на `name` ссылается активный или last-good конфиг; 404 если нет |

**Клиентский цикл:**

```
GET /admin/resources          → список с хешами
  ▼ (клиент сравнивает локально)
PUT /admin/resources/{name}   → только для новых/изменённых
  ▼
POST /admin/apply             → конфиг, где path ссылается на <resources_dir>/<name>
```

**Гуард ссылок (B2) — целостность вместо атомарности.** Named-стор мутабелен:
перезапись имени затирает прежнюю версию. Если бы `PUT`/`DELETE` разрешались для
имени, на которое ссылается активный или last-good конфиг, rollback ядра вернул бы не ту
версию: текст конфига откатился бы, а `.srs` под именем уже другой. Поэтому
`PUT` и `DELETE` для «занятого» имени отбиваются **409**. Обычный порядок операций при этом сохраняется: ресурс сначала льют, потом на него
ссылаются;
чтобы заменить занятый ресурс — сперва `apply` конфига без этой ссылки, затем
трогать файл.

Исключение — набор правил ([SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.ru.md)):
`PUT` занятого `.srs`/`.json` разрешён, если ядро способно его загрузить; иначе
**422**, файл не тронут. Прежние байты хранятся, пока ядро не подтвердило новые
(перечитало на ходу или стартовало с ними), и возвращаются при неудавшемся старте.

- «Занятость» = подстрочное вхождение `/<последний компонент resources_dir>/<name>` или
  `/resources/<name>` в `controller.activeContent` **или** в last-good из
  `store.LoadLastGood()`; набор правил `type: local`, в пути которого стоит `{tag}`, раскрывается
  по тегам. На macOS и Windows регистр букв не учитывается: файлы там его не различают.
  Разделители перед сравнением приводятся к `/`: Windows-путь в тексте конфига
  записан как `\\resources\\<name>` ([SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.ru.md)).
  Дешёвая текстовая проверка; она консервативна: ложное
  «занято» даёт лишний 409, а ложное «свободно» сломало бы rollback.
- Проверка сериализуется тем же `applyAccess`-мьютексом, что и apply: гонка
  «apply ссылается ↔ DELETE удаляет» исключена.

**Стор.** `resourceStore` в `resources_dir`, `0o700`. Запись —
через существующий `store.writeAtomic` (tmp + fsync + rename): перезапись
атомарна, крэш не оставляет рваной версии. `sha256` — через `contentSHA`.

**Имена — санитизация.** `{name}` обязан быть безопасным базовым именем: без
разделителей пути, без `..`, без ведущей точки, непустой, разумный предел длины.
Любой обход (`../`, абсолютный путь) — **400**, файл наружу папки не
пишется никогда.

**Лимит тела** — как у apply (`applyBodyLimit`, 32 MiB) или отдельная константа;
`.srs`/geo-базы бывают крупнее конфига — прикинуть по реальным geoip/geosite.

## Out of scope

- Версионирование ресурсов / теневые хеши / rollback самих `.srs`
  (вариант B3) — отклонено владельцем в пользу B2. Rollback ресурсов — забота
  оператора (перезалить прежний `.srs`).
- Автоматический GC осиротевших ресурсов — удаление только явным `DELETE`.
- Загрузка ресурсов внутри самого `apply` одним bundle-запросом — раздельные
  каналы (`PUT` ресурсов, затем `apply` конфига).
- `type: remote` менеджмент — ортогонально, ядро тянет само.

## Acceptance

- [x] `PUT` нового имени → 200 `{name, sha256, size, path}`; файл лежит в
  `<resources_dir>/<name>`, sha256 совпадает с телом.
  (`TestResourcePutThenStatThenContent`, `TestResourceStorePutStatReadDelete`)
- [x] `path` во всех ответах абсолютный и равен `<resources_dir>/<name>`
  (совпадает с `GET /admin/info` → `resources_dir`).
  (`TestResourcePutThenStatThenContent`, `TestResourceListEndpoint`)
- [x] `GET /admin/resources` перечисляет залитое с верными хешами/размерами.
  (`TestResourceListEndpoint`, `TestResourceStoreListSortedSkipsTempAndMissing`)
- [x] `GET /admin/resources/{name}` отдаёт метадату; `.../content` отдаёт байты
  идентичные залитым; отсутствие → 404.
  (`TestResourcePutThenStatThenContent`, `TestResourceStatNotFound`)
- [x] `apply` конфига с `type: local, path: <resources_dir>/<name>` →
  ядро видит файл, валидация проходит. (Живьём на macOS: `.srs` из
  `rule-set compile`, apply → `applied:true`, `status:started`; освобождение,
  delete и traversal-400 проверены на живом демоне)
- [x] `DELETE` любого и `PUT` не-набора для имени, на которое ссылается активный
  ИЛИ last-good конфиг → 409; файл не тронут. `PUT` набора правил — [SPEC 159](../159-LXD_RESOURCE_REPLACE/SPEC.ru.md).
  (`TestResourcePutConflictWhenReferenced`, `TestResourceDeleteConflictWhenReferenced`,
  `TestResourceReferencedByActiveConfig`, `TestResourceReferencedByLastGood`,
  `TestResourceReferencedInConfiguredDir`, `TestResourceReferencedIgnoresCaseWhereFilesDo`)
- [x] `PUT`/`DELETE` для свободного имени → успех.
  (`TestResourceDeleteFreeNameSucceeds`, `TestResourcePutThenStatThenContent`)
- [x] Санитизация: `PUT /admin/resources/../evil`, абсолютный путь, пустое имя →
  400; ничего не пишется вне `resources/`.
  (`TestResourcePutRejectsBadName`, `TestResourceNameSanitization`; проверено, что
  Go 1.25 ServeMux декодирует `%2F`→`/`, санитизация ловит слэш в имени)
- [x] Перезапись существующего свободного имени атомарна (writeAtomic); хеш
  обновляется. (`TestResourceStoreOverwriteUpdatesHash`)
- [x] Юниты `resources_test.go` зелёные. Сквозное демо на macOS живьём (залить
  `.srs`, сослаться из конфига, apply, дифнуть хеш) проведено.
