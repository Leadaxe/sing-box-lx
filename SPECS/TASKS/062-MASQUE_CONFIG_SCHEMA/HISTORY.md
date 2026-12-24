# HISTORY — SPEC 062 MASQUE_CONFIG_SCHEMA

Текущее состояние — [SPEC.md](SPEC.md). Здесь — полные тексты задач, из которых она собрана, новые сверху.

До 2026-12-08 каждая правка области шла своей задачей; владелец решил собрать их в одну под номером первой (062). Тексты задач 131 и прежний текст самой 062 перенесены сюда записями с якорем `task-NNN`; разделы «§N» сохранили нумерацию задачи, поэтому ссылки вида «131 §3» находят место внутри записи. Шапки записей (тип, статус) — как были на 2026-12-08. Каталогов 131 больше нет, их номера заняты строками Roadmap в [SPECS/README.md](../../README.md).

| Запись | Прежнее имя | Статус | Заголовок |
|---|---|---|---|
| [2026-12-22](#flat-keys-stay-2026-12-22) | — | D | Плоские TLS-ключи остаются до конца линии 1.14 |
| [2026-12-08](#ignored-keys-2026-12-08) | — | D | Неприменимые ключи `tls` не роняют h2 и `auto` |
| [131](#task-131) | `MASQUE_DROP_LEGACY_NETWORK` | C | MASQUE_DROP_LEGACY_NETWORK |
| [062](#task-062) | `MASQUE_CONFIG_SCHEMA_MIGRATION` | C | конфиг masque к стандарту sing-box (вложенный `tls`, `vhttp`), с алиасами |

---

<a id="flat-keys-stay-2026-12-22"></a>

## 2026-12-22 — плоские TLS-ключи остаются до конца линии 1.14

**Было.** Комментарии в `option/masque_lx.go` и `experimental/deprecated/constants.go` обещали снять `sni`, `skip_cert_verify`, `fragment`, `fragment_fallback_delay` и `record_fragment` в `v1.14.0-lx.30`. Линия дошла до lx.59, ключи работают.

**Решение (AI PM).** Рабочие ключи у существующих пользователей в 1.14 не ломаем: они остаются до конца линии 1.14. В 1.15 outbound'а `masque` нет вовсе. Поведение не изменилось, поправлены комментарии и SPEC.

---

<a id="ignored-keys-2026-12-08"></a>

## 2026-12-08 — неприменимые ключи `tls` не роняют h2 и `auto`, `v1.14.8-lx.51`

**Что было.** `warnUnsupportedTLSOptions` писал, что `tls.ech`, `tls.reality` и `tls.kernel_tx`/`kernel_rx` для masque игнорируются, но `buildH2TLSClient` отдавал блок в общий `tls.NewClientWithOptions` целиком. На `vhttp: h2` и в `auto` (умолчание, h2-клиент там собирается заранее) это давало ошибку создания outbound, то есть конфиг не загружался:

| Ключ | Что происходило |
|---|---|
| `tls.utls.enabled` | `masque: h2 requires a standard TLS engine: unsupported usage for uTLS`; предупреждения на этот ключ не было вовсе |
| `tls.reality.enabled` | без `utls` — `uTLS is required by reality client` (воспроизведено тестом); с `utls` клиент REALITY на `STDConfig()` отвечает `unsupported usage for reality` (по коду, тестом не снималось) |
| `tls.ech.enabled` | с неразбираемым `config` — `invalid ECH configs pem`; с правильным ECH включался в h2-рукопожатие вопреки предупреждению |
| `tls.engine: apple`, `windows` | на своей платформе — `STDConfig is unsupported for the system TLS engine`, на чужой — `… TLS engine is not available on non-… platforms`; предупреждения на этот ключ не было |
| `tls.kernel_tx`, `tls.kernel_rx` | вне Linux — `kTLS is only supported on Linux`; на Linux общий слой оборачивал клиента в kTLS вопреки предупреждению (по коду `std_client.go`, не прогонялось) |

На фиксированном h3 ничего из этого не случалось: h3 читает из блока три поля (SPEC §3), остальное до TLS не доходит. `tls.utls` там пропускался молча.

Нашла сверка кода при сборке задач области в одну, 2026-12-08; ошибки воспроизведены тестом `TestH2TLSClientIgnoresUnsupportedTLSKeys` на коде до правки. `tls.engine` нашёлся вторым проходом: сверкой веток `tls.NewClientWithOptions`, которые возвращают не стандартного клиента. Владелец 2026-12-08: «Чини до тега».

**Что стало.**

- `buildH2TLSClient` убирает из копии блока `engine`, `utls`, `reality`, `ech`, `kernel_tx`, `kernel_rx` до вызова общего слоя. Узел с таким ключом поднимается на h2 и в `auto` так же, как без него.
- `warnUnsupportedTLSOptions` называет и `tls.utls` (при `enabled`), и `tls.engine` (любое значение, кроме `go`), на любой версии HTTP.
- Предупреждение стало одной строкой на узел вместо строки на каждый ключ (владелец 2026-12-08: «собери в одно сообщение а не пачку»). Формат — SPEC §4; прежние тексты ``masque: `tls.alpn` is ignored — …`` и подобные больше не пишутся.

Между «предупреждение с игнором» и «ошибка конфига» выбрано первое, так вопрос и был поставлен владельцу перед «Чини до тега»: этим правилом уже описаны `ech` и `reality` (062 §1.3), и один узел masque с лишним ключом не останавливает загрузку всего конфига.

**Код.** `protocol/masque/outbound.go` (`buildH2TLSClient`), `protocol/masque/legacy_options_lx.go` (`warnUnsupportedTLSOptions`). Файлы наши, вставок в апстримные нет.

**Проверено.** `TestH2TLSClientIgnoresUnsupportedTLSKeys` (шесть случаев: клиент собран, `STDConfig()` работает, пиннинг на месте, ECH в конфиге нет), `TestWarnUnsupportedTLSOptions` (тринадцать случаев, сверка точного текста), весь пакет `./protocol/masque/` локально на macOS и в lx-ci.

**Стенд NanoPi, 2026-12-08.** Ядро пробной сборки `1.14.8-lx.51-dryrun` (коммит `71d7ca2eb`) против `v1.14.7-lx.50`, свежая регистрация WARP для платы, `mixed` на loopback, проба `https://www.cloudflare.com/cdn-cgi/trace`:

| Конфиг | lx.50 | lx.51 |
|---|---|---|
| без лишних ключей, `h2` и `h3` | `warp=on` | `warp=on` |
| `tls.utls`, `vhttp: h2` | `FATAL … masque: h2 requires a standard TLS engine: unsupported usage for uTLS` | старт, одна строка ``ignored in `tls`: `utls` (not supported for masque)``, `warp=on` |
| `tls.utls`, `vhttp` по умолчанию | тот же `FATAL` | старт, та же строка, туннель встал по h3, `warp=on` |
| `tls.utls`, `vhttp: h3` | — | старт, та же строка, `warp=on` |
| `alpn` + `engine: apple` + `ech` + `utls`, `vhttp: h2` | — | старт, одна строка ``ignored in `tls`: `alpn` (ALPN follows `vhttp`); `engine`, `ech`, `utls` (not supported for masque)``, `warp=on` |

С одноразовыми ключами (старт и лог, без трафика) там же пройдены `engine: apple`, `ech`, `reality` + `utls` на h2 и `alpn` + `utls` + `kernel_tx` + `fragment` на h3: lx.51 стартует и пишет по одной строке; lx.50 на `engine` отвечал `Apple TLS engine is not available on non-Apple platforms`, на `reality` — `unsupported usage for reality`, с `ech` стартовал, на h3 писал три отдельные строки.

Наблюдение не по правке: запрос к `www.gstatic.com` через h2-туннель изредка уходит в таймаут 15 с при живом туннеле — на lx.50 в 2 прогонах из 4, на lx.51 в 1 из 12, от лишних ключей не зависит. Причина не разбиралась.

Эмулятор Android с AAR той же пробной сборки: узел masque стенда (без блока `tls`) поднимается по h3, `warp=on`.

---

<a id="task-131"></a>

## 131 — MASQUE_DROP_LEGACY_NETWORK

Бывшая задача `SPECS/TASKS/131-MASQUE_DROP_LEGACY_NETWORK`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (refactor) — снятие legacy-чтения, обещанного SPEC 062 «Removed in v1.14.0-lx.30» |
| Статус | C (complete) — поставлена 2026-10-13 из сессии лаунчера по решению владельца; реализована 2026-10-13, целевой релиз `v1.14.3-lx.18` |

### §1. Решение владельца (13.10.2026)

Контекст: аудит LxBox §591 п.6 предлагал «старые ссылки с `network=` у masque читать для
совместимости, при h2→h3 предупреждать». Владелец отказал дословно: **«отказываемся от
старых ссылок вовсе, никакой обратной совместимости; старый параметр `network` полностью
освобождаем под `udp|tcp` как в sing-box; новое не делаем, но старую логику снимаем
полностью»**. На уточнение «касается ли это ядра» — **«да, снимаем и в ядре»**.

Клиенты уже сделали свою часть (контракт LX Shared Contract 1.1.118, D-129, лаунчер
`6dc299d4`, LxBox §642): `network` у masque не читается, не мигрируется, не эмитится;
в теле — обычный неизвестный ключ, который общий санитайзер снимает до ядра. Ядро —
последнее место, где `network` ещё означает версию HTTP.

### §2. Что есть сейчас

- `option/masque_lx.go`: поле `Network string json:"network"` с пометкой
  «Deprecated: use `vhttp`. Removed in v1.14.0-lx.30» и комментарием «`network` is expected
  to take its usual meaning later». Срок lx.30 давно прошёл (сейчас 1.14.3-lx.17), поле живо.
- `protocol/masque/legacy_options_lx.go:resolveLegacyOptions`: `network` сворачивается
  в `VHTTP`; расхождение `network` ≠ `vhttp` — hard error всего конфига; использование
  репортится `deprecated.OptionMASQUELegacyFields` (`experimental/deprecated/constants.go`).
- `docs-lx/lx-config.md` ~572 и `lx-config.ru.md` ~578: врезка «old shape still works and
  reports a deprecation» + таблица миграции.
- Тесты: `protocol/masque/legacy_options_lx_test.go`.

### §3. Требования

1. **Снять чтение `network` как версии HTTP.** Поле `Network` из `MASQUEOutboundOptions`
   убрать; ветку `network` в `resolveLegacyOptions` убрать; тесты на неё — снять или
   перевернуть («`network` в теле masque не влияет на `vhttp`»).
2. **Семантику tcp/udp для `network` НЕ вводить** (решение владельца: «новое не делаем»).
   Ключ после снятия должен вести себя как любой неизвестный ключ тела masque — как
   ядро сегодня обрабатывает неизвестное поле outbound (ошибка строгого JSON-декодера
   `json: unknown field "network"` либо игнор — оставить ровно то поведение, что у
   прочих неизвестных ключей, не делать исключений). Переименование `network_list` →
   `network` — отдельная будущая задача, здесь не делается.
3. **Остальные legacy-поля блока** (`sni`, `skip_cert_verify`, `fragment`,
   `fragment_fallback_delay`, `record_fragment`) — тот же срок lx.30 истёк. Решение
   владельца этой задачи касается `network`; снимать ли вместе с ним остальной блок
   (и `OptionMASQUELegacyFields` целиком) — спросить владельца одной строкой перед
   реализацией. Если «да» — снять всё одной волной и удалить `legacy_options_lx.go`
   вместе с константой deprecated; если «нет» — константу и `Description` переписать
   без слова `network`.
4. **Доки:** `docs-lx/lx-config.md`/`.ru.md` — врезку переписать: `network` у masque не
   читается, старые конфиги с `network` не поддерживаются (вместо «still works and reports
   a deprecation»); из таблицы миграции строку `network → vhttp` снять или пометить
   «removed». `docs-lx/lx-changelog.md` — пункт в раздел следующего релиза;
   `FEATURES/009-MASQUE_WARP/FEATURE.md` — абзац про `network` (строка ~53) обновить.
5. **Совместимость клиентов:** лаунчер и LxBox до ядра `network` не пропускают
   (общий `unknown_key`), поэтому поведение ядра на теле с `network` клиентами не
   наблюдается; ломать нечего. Ручной `config.json` пользователя с `network:` у masque
   после релиза перестанет читаться как версия HTTP — это и есть решение владельца.

### §4. Критерии приёмки

- `grep -rn 'Network' option/masque_lx.go protocol/masque/` не находит поля версии HTTP
  (`NetworkList`, `autoNetwork`, `effectiveNetwork` — не в счёт).
- Конфиг masque с `vhttp: h2` без `network` работает как прежде; конфиг с `network: h2`
  и без `vhttp` получает дефолт профиля, а не h2.
- `make -f Makefile.lx lx-build`, `go test ./protocol/masque/... ./option/...` зелёные;
  `lx-ci.yml` зелёный.
- Релиз-нота и changelog называют снятие явно.

### §5. Связанное

- Контракт клиентов: `singbox-launcher/contract/README.md` 1.1.118, `SPECS/103-F-O-LX_SHARED_CONTRACT/DECISIONS.md` D-129, `contract/registry/protocols/masque.json` (`body.skipped.network`).
- SPEC 062 (миграция схемы masque), SPEC 060 (fragment на h3).

### §6. Результат (2026-10-13)

Сделано по §3, без исключений для `network`:

| файл | что |
|---|---|
| `option/masque_lx.go` | поле `Network` удалено; комментарий у `VHTTP` объясняет, почему `network` намеренно отсутствует |
| `protocol/masque/legacy_options_lx.go` | ветка `network` → `VHTTP` снята; файл остаётся ради плоских TLS-алиасов |
| `protocol/masque/legacy_options_lx_test.go` | `TestResolveLegacyVHTTP` снят (конфликт/перенос больше не существуют) |
| `experimental/deprecated/constants.go` | `Description` у `OptionMASQUELegacyFields` без слова `network` и без «planned for removal in lx.30» (§3 п.3, ветка «нет» — остальной блок не трогался) |
| `test/masque_lx_test.go` | стенд декодирования переведён на `vhttp` |
| `docs-lx/lx-config.md`/`.ru.md`, `protocols-transports.md`/`.ru.md` | врезка и таблица миграции: `network` — removed; `FEATURES/009` абзац; SPEC 062 §0/§1.2 — текущее состояние; `lx-changelog.md` Unreleased |

**Поведение ядра на теле с `network`** (§3 п.2): ровно как у любого неизвестного ключа
outbound — строгий декодер `badjson.UnmarshallExcludedContext` отвергает конфиг целиком:

```
FATAL decode config at …: outbounds[0].network: json: unknown field "network"
```

Это уточняет §4: «конфиг с `network: h2` без `vhttp` получает дефолт профиля» — нет,
он не стартует; лечение — переименовать ключ в `vhttp`. Путь `outbounds[0].network` в
ошибке есть, отдельного сообщения не делалось (исключений для ключа не вводим).

Проверено: `grep` §4 — остались только `rememberNetwork`/`forgetNetwork`/
`TestEffectiveNetwork*` (память h3/h2 режима `auto`, SPEC 108), поля версии HTTP нет;
`go build` под `LX_TAGS`, `go vet` и `go test -race` по `protocol/masque`, `option`,
`experimental/deprecated` — зелёные; `gofmt -l` чист; живой `sing-box check` на двух
конфигах — legacy отвергнут с текстом выше, `vhttp` проходит декодирование.

**Открыто (§3 п.3):** плоские TLS-алиасы (`sni`, `skip_cert_verify`, `fragment*`) и
константа `OptionMASQUELegacyFields` остаются — срок lx.30 у них тоже истёк, решение
владельца по ним не принималось.

---

<a id="task-062"></a>

## 062 — конфиг masque к стандарту sing-box (вложенный `tls`, `vhttp`), с алиасами

Бывшая задача `SPECS/TASKS/062-MASQUE_CONFIG_SCHEMA_MIGRATION`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | F (feature) — схема конфига + миграция |
| Статус | C (complete) — сделано 2026-08-12; обе схемы проверены на живом WARP. **2026-10-13: алиас `network` снят** (`v1.14.3-lx.18`), плоские TLS-алиасы пока остаются с предупреждением |
| Зона | схема `option/masque_lx.go` и её разрешение; поведение туннеля не трогаем |
| Build-tag | — (в ядре) |
| Смежные | [SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) — сам outbound; [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) — авто-фрагментация |

### §0. TL;DR

Masque — единственный outbound со своим диалектом конфига: плоские `sni` /
`skip_cert_verify` / `fragment*` вместо общего блока `tls: {…}`, и `network` в
значении «версия HTTP h3/h2» вместо стандартного «список tcp/udp».

Приводим к общей конвенции **аддитивно**: новые имена работают, старые продолжают
работать через алиасы с deprecation-предупреждением. Ничего не ломается сразу;
снятие алиасов планировалось на `v1.14.0-lx.30`.

**Текущее состояние (2026-10-13).** Алиас `network` **снят** в `v1.14.3-lx.18`
([SPEC 131](#task-131)): поля
в `option.MASQUEOutboundOptions` нет, строгий декодер отвергает конфиг с ним
(`unknown field "network"`). LxBox и лаунчер пишут `vhttp` с lx.27 (лаунчер мигрирует
сохранённые URI `?network=` → `?vhttp=`). Плоские TLS-алиасы (`sni`,
`skip_cert_verify`, `fragment*`) **пока на месте** — с предупреждением
`masque-legacy-fields`, срок их снятия не назначен.

Почему это не косметика: чужой диалект стоит пользователю каждый раз, когда он
переносит настройки между протоколами, и нам — каждый раз, когда общий TLS-слой
получает новую возможность, а masque её не видит (так уже вышло с
`record_fragment`, см. SPEC 060).

---

### §1. Что меняется

#### §1.1. Вложенный TLS-блок

Добавляется `OutboundTLSOptionsContainer` — тот же контейнер, что у vless/trojan/vmess
(`option/tls.go:138`, поле `TLS *OutboundTLSOptions \`json:"tls,omitempty"\``).

| было (плоское) | стало | старое |
|---|---|---|
| `sni` | `tls.server_name` | алиас, deprecated |
| `skip_cert_verify` | `tls.insecure` | алиас, deprecated |
| `fragment` | `tls.fragment` | алиас, deprecated |
| `fragment_fallback_delay` | `tls.fragment_fallback_delay` | алиас, deprecated |
| `record_fragment` | `tls.record_fragment` | алиас, deprecated |

Обработчик уже готов: h2-путь ходит через `tls.NewClientWithOptions`
([SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md) Ф4), то есть весь
`OutboundTLSOptions` уже разбирается штатно — сейчас мы лишь конструируем его
вручную из трёх полей вместо того, чтобы принять от пользователя.

#### §1.2. Версия HTTP (h3/h2)

| поле | сейчас | делаем |
|---|---|---|
| `network` (`"h3"`/`"h2"`, `string`) | версия HTTP | deprecated в пользу `vhttp`; **снят в `v1.14.3-lx.18`** |
| `vhttp` (`"h3"`/`"h2"`) | — | **новое**, предпочтительное |
| `network_list` (`["tcp","udp"]`) | L4-список | **не трогаем** |

**Тип `network` НЕ меняется** (решение владельца 2026-08-12), поле просто уходит.
Переезд L4-списка из `network_list` в `network` и смена его типа на `NetworkList` —
**возможный следующий шаг**, теперь, когда ключ свободен; отдельного решения по нему
нет. Так конфиги не падали на парсинге в переходный период и не понадобился хрупкий
декод двух форм одного поля.

⚠️ Формулировка предупреждения должна показывать, что `network` не исчезает, а меняет
владельца — иначе читается как «функциональность убрали»:

```
masque: `network` is deprecated, use `vhttp` instead
(`network` will later mean the tcp/udp list, as in other outbounds)
```

#### §1.3. Предупреждения на неприменимое

- **`tls.alpn`** — warning + игнор. ALPN выводится из версии HTTP (`h3` → `["h3"]`,
  `h2` → `["h2"]`); заданный вручную ломает согласование с endpoint'ом.
- **`tls.ech`, `tls.kernel_tx`, `tls.kernel_rx`, `tls.reality`** — warning + игнор,
  для masque неприменимы.
- **`fragment` / `record_fragment` на h3** — warning: там нет TLS-over-TCP, резать
  нечего (см. [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md)).

### §2. Правила разрешения старое/новое

1. задано новое → берём новое;
2. задано только старое → берём старое + `deprecated.Report`;
3. заданы оба и **противоречат** → fail-fast с внятной ошибкой (молча выбирать одно
   из двух нельзя — пользователь не узнает, какое поле проигнорировано);
4. заданы оба и совпадают → берём новое, молча.

### §3. Депрекация

Штатный механизм upstream — `deprecated.Note` + `deprecated.Report(ctx, …)`
(`experimental/deprecated/constants.go`).

```go
var OptionMASQUELegacyFields = Note{
    Name:              "masque-legacy-fields",
    Description:       "legacy masque options (…), replaced by `vhttp` and the standard `tls` block (planned for removal in v1.14.0-lx.30)",
    DeprecatedVersion: "1.14.0-lx.26",
    // ScheduledVersion намеренно пуст — см. ниже.
    EnvName:           "MASQUE_LEGACY_FIELDS",
}
```

#### ⚠️ `ScheduledVersion` не заполняем: он ломает lx-нумерацию

Обнаружено при реализации, **на живом конфиге** — юнит-тесты этого не ловят (в них
`C.Version = "unknown"`, и проверка выключается).

`Note.Impending()` считает срочность по **минорной** версии:
`Parse(ScheduledVersion).Minor - Parse(C.Version).Minor <= 1`. Для пары
`1.14.0-lx.26` → `1.14.0-lx.30` разница минорных версий равна **0**, то есть «снятие
вот-вот». В этом режиме `stderrManager` превращает предупреждение в **фатальную ошибку**
с требованием выставить `ENABLE_DEPRECATED_MASQUE_LEGACY_FIELDS` — то есть ломает ровно те
конфиги, ради совместимости которых депрекация и затевалась.

Апстримовая схема исходит из того, что снятие приходится на следующий minor; lx-линия
нумерует релизы **внутри** одного minor, поэтому механизм неприменим как есть. Любая
lx-цель (`1.14.0-lx.NN`, да и `1.15.0`) даёт тот же эффект — «безопасны» только `1.16.0+`,
что уже неправда по смыслу.

Решение: `ScheduledVersion` оставить пустым, целевую версию назвать в `Description`.
Дополнительно поправлен `MessageWithLink()` — при пустом поле он выдавал оборванное
«will be removed in sing-box .», теперь говорит «in a future version» (одна ветка,
поведение остальных Note не меняется).

Момент, когда `network` можно переназначить на L4-список (§1.2), определяется этой спекой,
а не полем в коде.

⚠️ **Окно короткое.** Темп релизов форка — 8 стабильных тегов за две недели
(`lx.16`…`lx.24`, 2026-07-27…08-11), то есть lx.26 → lx.30 это порядка недели-полутора.
Для сравнения, upstream на такую же депрекацию даёт две минорные версии. Владелец
подтвердил срок: LxBox — наш продукт, генератор конфигов и миграция подписок делаются
синхронно. **Условие выполнимости: LxBox переключается на новые имена до `lx.30`.**

### §4. Решения (owner, 2026-08-12)

1. **Имя нового поля — `vhttp`** (значения `"h3"`/`"h2"`). Освобождает `network` под
   стандартный смысл. `transport` **отвергнут**: у vless/trojan/vmess это ключ
   V2Ray-транспорта и он **объект** (`{"type":"ws"}`), а не строка — переиспользовать
   его для h3/h2 значило бы воспроизвести ровно ту путаницу, которую снимает эта задача.
   `mode`/`version` заняты в форке в другом смысле (группы urltest; `HTTPClientOptions`).
2. **Срок снятия — `v1.14.0-lx.30`** (в коде поле `ScheduledVersion` пустое, см. §3).
3. **`tls.utls` для masque пока НЕ даём.** Это единственная реальная маскировка
   ClientHello (в отличие от `cipher_suites`, который на TLS 1.3 почти ничего не решает),
   но на h3 uTLS работает иначе, чем на h2, и требует отдельной проверки. Отдельная
   задача, если понадобится.

### §5. Что НЕ в scope

- поведение туннеля, pinning, регистрация/enroll в WARP (вне ядра — SPEC 021 §4);
- переезд L4-списка `network_list` → `network` и смена типа (после `lx.30`);
- `tls.utls` (§4.3);
- изменение дефолтного SNI — уже сделано в SPEC 021.

### §6. Тронутые файлы

| файл | что |
|---|---|
| `option/masque_lx.go` | +`OutboundTLSOptionsContainer`, +`VHTTP`, пометки Deprecated на legacy |
| `protocol/masque/legacy_options_lx.go` | **новый** — `resolveLegacyOptions`, `warnUnsupportedTLSOptions` |
| `protocol/masque/outbound.go` | вызов разрешения, `disable_sni`, чтение `options.TLS`, проброс блока в `buildH2TLSClient` |
| `experimental/deprecated/constants.go` | +`Note` (+ в реестр `Options`) и правка `MessageWithLink()` при пустом `ScheduledVersion` |

Тесты (lx-owned): `protocol/masque/legacy_options_lx_test.go`.

Из upstream-файлов затронут только `experimental/deprecated/constants.go` — одна ветка в
`MessageWithLink()`; остальное по содержимому наше (masque целиком lx-owned).
`transport/masque/*` не трогали.

### §10. Результаты (2026-08-12)

Живой WARP, обе схемы на одном конфиге:

| узел | схема | результат |
|---|---|---|
| h3 | `network` + `sni` (legacy) | ✅ `warp=on` |
| h3 | `vhttp` + `tls.server_name` | ✅ `warp=on` |

- deprecation-строк на конфиг с legacy-полями — **ровно одна** (не по одной на поле);
- конфликт `network: h3` + `vhttp: h2` → fail-fast с именами обоих полей;
- `tls.alpn` → warning «ignored — ALPN follows `vhttp`», узел работает;
- `sing-box check` принимает обе схемы.

h2 в этом прогоне падал (`x509: algorithm unimplemented`) — **не регрессия**: собрана
контрольная сборка из `v1.14.0-lx.25-rc.3`, она падает идентично. Причина внешняя: на
подставленный SNI Cloudflare отдаёт настоящий RSA-сертификат этого сайта, а профиль
пиннит ECDSA-ключ эндпоинта (то же наблюдалось в SPEC 021).

Статика: `make -f Makefile.lx lx-build`, `go vet`, `gofmt -l` — чисто;
`go test -race` по `protocol/masque`, `transport/masque/...`, `option`, `common/tls` — зелено.

### §7. Риски

1. **Короткое окно депрекации** (§3) — главный. Смягчение: LxBox обновляется синхронно.
2. **Шум в логах у всех пользователей** до обновления LxBox: каждый masque-узел даст
   deprecation-warning. Приемлемо (warning, не ошибка), но заметно — стоит согласовать
   момент включения с релизом LxBox.
3. **Подписки со старыми именами** — работают до `lx.30`, дальше требуют перегенерации
   на стороне LxBox.
4. **badjson и вложенный блок** — «поле отсутствует» vs «пустой объект» проверять живым
   `box.New`, а не чтением структуры (прецедент: badjson схлопывает пустые значения).

### §8. План реализации

Порядок шагов важен: схема → разрешение → предупреждения → проводка. После каждого шага
дерево должно собираться и проходить тесты.

#### Шаг 1. Схема (`option/masque_lx.go`)

```go
type MASQUEOutboundOptions struct {
    DialerOptions
    ServerOptions
    OutboundTLSOptionsContainer   // ← новое: даёт `tls: {…}`

    Profile   string `json:"profile,omitempty"`
    VHTTP string `json:"vhttp,omitempty"` // ← новое: "h3" | "h2"

    // Deprecated: use `vhttp`. Removed in v1.14.0-lx.30.
    Network string `json:"network,omitempty"`
    // Deprecated: use `tls.server_name`. Removed in v1.14.0-lx.30.
    SNI string `json:"sni,omitempty"`
    // Deprecated: use `tls.insecure`. Removed in v1.14.0-lx.30.
    SkipCertVerify bool `json:"skip_cert_verify,omitempty"`
    // Deprecated: use `tls.fragment`. Removed in v1.14.0-lx.30.
    Fragment bool `json:"fragment,omitempty"`
    // …то же для FragmentFallbackDelay, RecordFragment
    …
}
```

Комментарий `// Deprecated:` — не косметика: его показывают IDE и `staticcheck`, поэтому
формулировка обязана называть замену и версию снятия.

Конфликта имён нет: плоские `fragment`/`record_fragment` и одноимённые поля внутри `tls`
живут на разных уровнях JSON (проверено по составу `OutboundTLSOptions`).

#### Шаг 2. Разрешение (`protocol/masque/outbound.go`, начало `NewOutbound`)

Отдельная функция, не размазывать по телу:

```go
// resolveLegacyOptions folds the deprecated flat fields into the standard
// shapes, reporting each one it had to use. lx: SPEC 062.
func resolveLegacyOptions(ctx context.Context, options *option.MASQUEOutboundOptions) error
```

Для каждой пары действует §2. Конкретно:

| новое | старое | конфликт = fail-fast, если |
|---|---|---|
| `Transport` | `Network` | оба заданы и различаются |
| `TLS.ServerName` | `SNI` | оба заданы и различаются |
| `TLS.Insecure` | `SkipCertVerify` | оба заданы и различаются |
| `TLS.Fragment` | `Fragment` | оба заданы и различаются |
| `TLS.FragmentFallbackDelay` | `FragmentFallbackDelay` | оба заданы и различаются |
| `TLS.RecordFragment` | `RecordFragment` | оба заданы и различаются |

⚠️ **Ловушка с `bool`.** У `SkipCertVerify`/`Fragment`/`RecordFragment` «не задано» и
«задано `false`» неразличимы (прецедент: [SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) §3.3).
Поэтому для них:
- конфликтом считается только `старое == true && новое == false`;
- `старое == true` → включаем и репортим;
- `старое == false` → молчим, даже если поле явно написано в конфиге (отличить нельзя).

Так «явный `false`» не будет ошибочно объявлен конфликтом, а `true` не потеряется.

#### Шаг 3. Предупреждения (§1.3)

Проверять **после** разрешения, по итоговому `options.TLS`:

- `TLS.ALPN != nil` → warning, поле игнорируется (ALPN задаёт транспорт);
- `TLS.ECH`/`TLS.Reality`/`TLS.KernelTx`/`TLS.KernelRx` заданы → warning, игнор;
- транспорт `h3` и (`TLS.Fragment` или `TLS.RecordFragment`) → warning: на QUIC резать
  нечего.

Это `logger.Warn`, не ошибки: конфиг остаётся валидным, поведение предсказуемым.

#### Шаг 4. Проводка

- `sni := …` в `NewOutbound` читает `options.TLS.ServerName` (после разрешения);
- `PrepareTLSConfig(..., insecure)` получает `options.TLS.Insecure`;
- `buildH2TLSClient` перестаёт конструировать `OutboundTLSOptions` вручную и принимает
  пользовательский `*options.TLS`, доклеивая поверх только masque-специфику (pinning,
  клиентский сертификат, ALPN по транспорту) — как сейчас, но поверх пользовательских
  значений, а не поверх пустышки;
- `network` в теле кода переименовать в `vhttp` для читаемости (внутренняя
  переменная, на конфиг не влияет).

#### Шаг 5. `deprecated.Note`

`experimental/deprecated/constants.go` — по образцу §3. Вызов —
`deprecated.Report(ctx, deprecated.OptionMASQUELegacyFields)` из `resolveLegacyOptions`;
менеджер берётся из контекста и при его отсутствии это тихий no-op
(`experimental/deprecated/manager.go:13`), так что в тестах вызов безопасен.

Репортить **один раз на outbound**, а не на каждое legacy-поле: иначе узел с четырьмя
старыми полями даст четыре одинаковых строки.

#### Шаг 6. Побочная возможность (бесплатно)

Вложенный блок приносит `tls.disable_sni` — штатный способ сказать «слать ClientHello
без SNI». Сейчас такого способа нет вовсе: пустой `sni` подменяется дефолтом профиля.
Отдельно реализовывать не надо, но **проверить в тест-плане** (см. TEST_PLAN §новая схема),
поскольку на части путей endpoint отвечает только без SNI (SPEC 021 §Молчащий endpoint).

### §9. Тест-план

См. [TEST_PLAN.md](#task-062-test-plan).

<a id="task-062-test-plan"></a>

### План проверки (бывший TEST_PLAN.md задачи)

Задача меняет **только разбор конфига**, поэтому основной вес — на юнит-тестах декода.
Живые прогоны нужны лишь чтобы подтвердить: то, что работало вчера, работает и сегодня.

#### Правило, без которого прогон бессмысленен

Схему проверять **живым декодом через registry** (`box.New` / `include`-путь), а не
чтением структуры и не `json.Unmarshal` в изолированный тип. Прецедент известен: badjson
схлопывает пустые значения, и «поле есть» на глаз ≠ «поле дошло до кода»
([SPEC 060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.md) §3.3,
[SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.md)).

---

#### A. Совместимость: старые конфиги (главное)

Эталон — реальный конфиг из LxBox-генератора, целиком на старых именах.

| # | конфиг | ожидание |
|---|---|---|
| A1 | `network: h3` + `sni` + `mtu` (боевой) | поднимается, `warp=on`; в логе ровно **одна** deprecation-строка |
| A2 | `network: h2` + `sni` + `skip_cert_verify: true` | поднимается, pinning отключён |
| A3 | `record_fragment: true` (плоский) | фрагментация включена — проверять фактом, не только успехом дайла |
| A4 | `fragment_fallback_delay: "20ms"` (плоский) | значение доехало до `tf.NewConn` |
| A5 | старый конфиг под `detour` | авто-`record_fragment` из SPEC 060 по-прежнему срабатывает |

A1 — обязательный: это ровно то, что сейчас у пользователей в подписках.

#### B. Новая схема

| # | конфиг | ожидание |
|---|---|---|
| B1 | `transport: h3` + `tls.server_name` | поднимается, `warp=on` |
| B2 | `tls.insecure: true` | pinning отключён (эквивалент A2) |
| B3 | `tls.record_fragment: true` | эквивалент A3 |
| B4 | `tls: {}` (пустой блок) | валиден; ведёт себя как «tls не задан» — проверять живым декодом |
| B5 | `tls` отсутствует вовсе | дефолты профиля, как сегодня |
| B6 | **`tls.disable_sni: true`** | ClientHello **без** SNI (§8 шаг 6); проверять на проводе, а не по успеху |

B6 — новая возможность, которой сегодня нет; на части путей endpoint отвечает только без
SNI, поэтому проверять отдельно.

#### C. Разрешение старое/новое (§2)

| # | вход | ожидание |
|---|---|---|
| C1 | только новое | новое, **без** deprecation-строки |
| C2 | только старое | старое + ровно одна deprecation-строка |
| C3 | оба, значения совпадают | принято, молча |
| C4 | оба, значения различаются (`sni` vs `tls.server_name`) | **fail-fast**, в тексте оба имени |
| C5 | `network: h3` + `transport: h2` | fail-fast |
| C6 | `skip_cert_verify: true` + `tls.insecure: false` | fail-fast (старое `true` против нового `false`) |
| C7 | `skip_cert_verify: false` + `tls.insecure: true` | принято, `insecure` = true, **без** ошибки |

C6/C7 — ловушка `bool` из §8 шага 2: «не задано» и «`false`» неразличимы, поэтому
конфликтом считается только `старое == true && новое == false`. C7 обязателен — он
проверяет, что мы не объявили конфликтом обычный случай.

#### D. Предупреждения (§1.3)

| # | вход | ожидание |
|---|---|---|
| D1 | `tls.alpn: ["h3"]` | warning, поле проигнорировано, узел работает |
| D2 | `tls.ech.enabled: true` | warning, игнор |
| D3 | `tls.reality.enabled: true` | warning, игнор |
| D4 | `transport: h3` + `tls.record_fragment: true` | warning «на QUIC резать нечего», узел работает |
| D5 | `transport: h2` + `tls.record_fragment: true` | **без** warning |

Во всех случаях — именно `logger.Warn`, а не ошибка: конфиг остаётся валидным.

#### E. Регресс (не сломали ли то, что чинили сегодня)

| # | проверка | эталон |
|---|---|---|
| E1 | дефолтный SNI = `www.cloudflare.com` | SPEC 021: без `sni` узел поднимается |
| E2 | `masque: CONNECT-IP timed out` при молчащем endpoint | SPEC 021 §Молчащий endpoint |
| E3 | авто-`record_fragment` под detour | SPEC 060: 38/38 матрица |
| E4 | h2 напрямую и под detour | `warp=on` |

E3 достаточно прогнать точечно (2–3 узла): полная матрица 38/38 уже снята в SPEC 060,
эта задача её не касается.

#### F. Статика и сборка

- `make -f Makefile.lx lx-build` — полный набор тегов;
- сборка **без** `with_quic` (stub-путь) — masque не должен ломать её;
- `go vet`, `gofmt -l` по lx-owned файлам;
- `go test -race ./protocol/masque/ ./transport/masque/... ./option/`;
- `staticcheck` (если доступен) — увидит `// Deprecated:` и не должен ругаться на наши
  же внутренние обращения к legacy-полям: там нужен `//nolint:staticcheck`, как в
  `common/dialer/dialer.go:90`.

#### G. Что проверить руками до релиза

1. **Один узел, старый конфиг** — реальная подписка, ничего не меняя: работает + одна
   строка в логе.
2. **Тот же узел, переписанный на новую схему** — тот же результат, без строки.
3. **Лог не зашумлён**: N masque-узлов на старых именах дают N строк (по одной на узел),
   а не N×5 (по одной на поле) — см. §8 шаг 5.

Пункт 3 стоит проверить на боевом конфиге с несколькими masque-узлами: это то, что
пользователь увидит первым после обновления.
