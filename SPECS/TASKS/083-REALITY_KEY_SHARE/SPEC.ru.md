# SPEC: 083 — REALITY_KEY_SHARE

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [REALITY](../../FEATURES/017-REALITY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F + B — гибридный key share `X25519MLKEM768` в REALITY ClientHello и ручка `tls.reality.key_share` по узлу; обе половины числятся в реестре [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md) |
| Статус | D — гибрид в `v1.14.0-lx.36`, `key_share` в `v1.14.1-lx.4`; стенд против Xray v26.9.9, v26.7.28, v26.7.11 и полевой прогон репортёра LxBox #142 (2026-09-18) пройдены; `classical` против живого Xray на стенде не прогонялся |
| Build-tag | нет — правки внутри `with_utls`, без которого REALITY не собирается и в апстриме |
| Связано | [FEATURE 017](../../FEATURES/017-REALITY/FEATURE.ru.md); [086](../086-UTLS_FORK/SPEC.ru.md) — отпечатки `firefox` / `safari` / `chrome_155`, `random` / `randomized`; [053](../053-REALITY_MIN_CLIENT_VER/SPEC.ru.md) — версия клиента в session id; [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.ru.md) — фрагментация REALITY-рукопожатия; [090](../090-REALITY_SHORT_ID_OVERFLOW_PANIC/SPEC.ru.md) — длинный `short_id`; LxBox [#142](https://github.com/Leadaxe/LxBox/issues/142); [SagerNet/sing-box#4520](https://github.com/SagerNet/sing-box/issues/4520) |
| Собрана из | [083 REALITY_MLKEM_KEYSHARE](HISTORY.md#task-083) (2026-09), [089 REALITY_KEY_SHARE_OPTION](HISTORY.md#task-089) (2026-09) |

Задача собирает всё, что делалось в области «какой key share несёт REALITY ClientHello»; новые правки области идут сюда же. Новое поведение — правкой этого SPEC.md и записью в [HISTORY.md](HISTORY.md), а не новым номером (решение владельца 2026-12-08). Отпечатки и форк utls — в соседней сводной задаче [086](../086-UTLS_FORK/SPEC.ru.md).

## 1. Зачем

Сервер REALITY с `XTLS/REALITY@8cdf7bf` (Xray v26.9.8 и новее) принимает ClientHello, только если в нём есть key share `X25519MLKEM768`, он стоит раньше чистого `X25519` и каждый из двух шаров встречается не больше одного раза. Иначе сервер не рвёт соединение, а молча проксирует его на камуфляжный `dest`; на клиенте это `reality verification failed`, неотличимое от чужого ключа или неверного `short_id` ([083 §1.1, §1.4](HISTORY.md#task-083)).

Апстрим sing-box с 2025 года вырезал гибрид из ClientHello: костыль под utls 1.7.2, где ключи гибрида и чистого X25519 не различались. В нашей `metacubex/utls` v1.8.7 ключи лежат в раздельных полях, и фильтр стал не нужен ([083 §1.2, §1.3](HISTORY.md#task-083)). Мы сняли его в сентябре 2026-го; апстрим снял свой 2026-11-14 (`v1.14.5`, §5).

Гибридный ClientHello длиннее классического на 1216 байт и уходит двумя TCP-сегментами. Сеть, которая такое приветствие теряет, при новом сервере ничего не выигрывает от классики, а при старом — выигрывает. Выбор между совместимостью с сервером и проходимостью сети ядро за пользователя сделать не может, поэтому он вынесен в узел ([089 Why](HISTORY.md#task-089)).

## 2. Что делает ядро

Всё — в `prepareClientHello` в `common/tls/reality_client.go`, общей для рукопожатия и тестов функции, которая строит ClientHello, не отправляя его.

1. **ClientHello строится из пресета отпечатка без правок.** `BuildHandshakeState()` один раз; `supported_groups` и `key_share` — как заложено в спеке utls. Какие отпечатки несут гибрид, решает пресет (§4).
2. **Политика `key_share` поверх отпечатка** (§3): `classical` вырезает гибрид и пересобирает hello, `hybrid` проверяет, что гибрид есть.
3. **Версия клиента** в session id — `26.3.27` ([053](../053-REALITY_MIN_CLIENT_VER/SPEC.ru.md)).
4. **`AuthKey` считается по тому X25519-ключу, который возьмёт сервер:** `KeyShareKeys.Ecdhe` (первый чистый X25519 в hello), а если его нет — `KeyShareKeys.MlkemEcdhe` (X25519-часть гибрида); если нет обоих — ошибка `nil ecdheKey`. Это порядок выбора сервера `XTLS/REALITY@8cdf7bf`, так же считают Xray-клиент и mihomo ([083 §1.3](HISTORY.md#task-083)). У всех пресетов, которые мы шлём, чистый X25519 есть, поэтому на практике берётся `Ecdhe`; у Firefox 148 это тот же ключ, что в гибридной записи ([086](../086-UTLS_FORK/SPEC.ru.md)). Запасной путь через `MlkemEcdhe` нужен пресету, где гибрид есть, а чистого X25519 нет.

Старые серверы (до `8cdf7bf`) берут первый чистый X25519 — тот же ключ, что у нас в `Ecdhe`; регрессии нет, проверено стендом ([083 §2](HISTORY.md#task-083)).

## 3. Ручка `tls.reality.key_share`

Строка в блоке `tls.reality` outbound'а (`OutboundRealityOptions.KeyShare` в `option/tls.go`, константы `RealityKeyShare*` в `constant/tls.go`).

| Значение | Поведение |
|---|---|
| `""` (не задано, дефолт) | Как несёт отпечаток: `chrome`, `firefox`, `safari` — гибрид; `edge`, `ios`, `android`, `360`, `qq` — только X25519 |
| `"classical"` | `X25519MLKEM768` вырезается из `supported_groups` и `key_share`, затем второй `BuildHandshakeState()` перемаршаливает hello из отфильтрованных расширений (пресет повторно не применяется). Остаётся одна запись X25519 на 32 байта, `Ecdhe` совпадает с ней. ClientHello `chrome` — 594 байта против 1720 с гибридом. Сервер Xray ≥ v26.9.8 такой hello отвергает |
| `"hybrid"` | Гибрид обязателен. На отпечатке без него рукопожатие сразу падает с `reality key_share "hybrid": fingerprint <имя> <версия> carries no X25519MLKEM768 key share` — вместо тихого `reality verification failed`. На отпечатке с гибридом ничего не меняет |
| любое другое | ошибка при построении outbound'а в `newRealityClient`: `unknown reality key_share: <значение> (expected "hybrid" or "classical")` |

```json
"reality": { "enabled": true, "public_key": "…", "short_id": "0123abcd", "key_share": "classical" }
```

`Clone()` переносит политику: outbound'ы клонируют TLS-конфиг на каждый dial. Наличие гибрида `hybrid` проверяет по проводному факту — записи `X25519MLKEM768` в `KeyShareExtension` (`realityHelloCarriesHybridShare`).

Почему строка с тремя значениями, а не булево ([089 Опция](HISTORY.md#task-089)): пустое значение обязано значить «как у отпечатка» — иначе пересборка конфига в приложениях (`badjson` схлопывает отсутствующее поле в дефолт) подменит политику отпечатка политикой ядра; `hybrid` нужен как проверка, раз ядро не может добавить гибрид в пресет, где его нет. Имя — по названию расширения TLS.

Документация пользователя — `docs-lx/lx-config.md` / `.ru.md` §7 и раздел REALITY в README.

## 4. Отпечатки и гибрид

Источник правды по пресетам — [086](../086-UTLS_FORK/SPEC.ru.md); здесь — только то, что решает судьбу узла на новом сервере.

| `utls.fingerprint` | Гибрид в ClientHello | Xray ≥ v26.9.8 |
|---|---|---|
| `chrome` и его синонимы, `chrome_155` | GREASE, `X25519MLKEM768`, `X25519` | ходит |
| `firefox` (Firefox 148), `safari` (Safari 26.3) | `X25519MLKEM768`, `X25519` | ходит |
| `random`, `randomized` | пул и генератор только с гибридом | ходит |
| `edge`, `ios`, `android`, `360`, `qq` | нет | отвергается |

Ядро отпечаток не подменяет: `fingerprint` — явный выбор пользователя. Предупреждение и подмена на отпечатках без гибрида — уровень приложений (LxBox, лаунчер) ([083 §5](HISTORY.md#task-083), решение владельца 2026-09-16).

## 5. Апстрим и наша дельта

Апстрим снял фильтр гибрида коммитом «Stop removing X25519MLKEM768 from reality ClientHello» (2026-11-14, в `upstream/stable` с `v1.14.5`). Запасного пути `MlkemEcdhe` у апстрима нет: `AuthKey` только по `Ecdhe`, при `nil` — ошибка.

Наша дельта в `common/tls/reality_client.go`:

- `// lx: SPEC 083` — комментарий на месте снятого фильтра и запасной путь `MlkemEcdhe` для `AuthKey`;
- `// lx: SPEC 089` — поле `keyShare` в `RealityClientConfig`, проверка значения в `newRealityClient`, `switch` по политике в `prepareClientHello`, `realityHelloCarriesHybridShare`.

На каждом мерже сторожить:

- фильтр `X25519MLKEM768` стоит только под `case C.RealityKeyShareClassical`; безусловный фильтр уронит `TestLxRealityKeyShareDefaultKeepsHybrid`;
- пресеты по-прежнему ставят гибрид перед X25519 по одному разу — `TestLxRealityFingerprintsCarryHybridShareFirst` (`common/tls/utls_firefox148_lx_test.go`); смена порядка в utls убьёт узлы так же тихо, как фильтр.

Если апстрим заведёт свою опцию того же смысла — переехать на его имя, оставив `key_share` алиасом на один релиз ([089 Условие снятия](HISTORY.md#task-089)).

## 6. Правила и границы

- **Пустой `key_share` — поведение отпечатка.** Отсутствующее поле никогда не меняет hello.
- **Автоматического перехода между `hybrid` и `classical` нет.** Режим с ретраем hybrid→classical владелец отверг 2026-10-11; не переоткрывать. Причины: подтверждённого случая «гибрид не проходит, классика проходит» нет (§7); против Xray ≥ v26.9.8 классика отвергается всегда; ретрай — тихий откат постквантовой защиты; отказ гибрида виден только по таймауту, а повторы к одному адресу сами могут вызывать блокировки с состоянием.
- **`classical` — не ответ для новых серверов.** Для сети, теряющей длинный hello, остаются [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.ru.md) и `detour`.
- **`key_share` — про содержимое приветствия, не про отпечаток:** форма hello по-прежнему от пресета.
- **Только клиент.** `reality_server.go` не трогается.
- Вне задачи: постквантовая подпись REALITY (`pqv`, ML-DSA-65), `spiderX`; `X25519Kyber768Draft00` из старых `chrome_pq`-пресетов сервер за гибрид не считает, у нас эти имена и так ведут на Chrome 133 ([083 §5](HISTORY.md#task-083)).

## 7. Чем проверено

**Стенд 2026-09-13** (macOS arm64, loopback, Xray-сервер VLESS + REALITY + Vision, `curl` через `mixed`, по три запроса на отпечаток; [083 §2](HISTORY.md#task-083)):

- Xray v26.9.9: ядро до снятия фильтра — `reality verification failed` на всех отпечатках; после — `chrome` 204, остальные (тогда ещё без своих пресетов) отвергаются. `firefox` и `safari` закрыты позже форком utls ([086](../086-UTLS_FORK/SPEC.ru.md)).
- Xray v26.7.28 и v26.7.11: все отпечатки 204 до и после — регрессии нет. Тем же стендом закрыта [053](../053-REALITY_MIN_CLIENT_VER/SPEC.ru.md).
- Ловушка стенда: `dest` с длинным сертификатом (`www.microsoft.com`) роняет рукопожатие у серверов до `8cdf7bf` даже с Xray-клиентом; брать `dest` с коротким сертификатом.

**Unit-стражи** (`go test -tags with_utls -ldflags "-checklinkname=0" ./common/tls/`):

- `common/tls/reality_client_lx_test.go`: `TestLxRealityKeyShareDefaultKeepsHybrid` (пустое значение шлёт гибрид перед X25519), `TestLxRealityKeyShareClassicalStripsHybrid` (гибрида нет ни в одном расширении, одна запись X25519, `Ecdhe` совпадает с ней; hello короче 1184 байт, гибридный — не короче 1216), `TestLxRealityKeyShareHybridRequiresShare` (`edge` — ошибка с именем отпечатка), `TestLxRealityKeyShareUnknownValueRejected`, `TestLxRealityKeyShareSurvivesClone`.
- `common/tls/utls_firefox148_lx_test.go`: `TestLxRealityFingerprintsCarryHybridShareFirst` для `chrome`, `chrome_155`, `firefox`, `safari`.

Размеры двух независимо собранных hello друг с другом не сравниваются: у Chrome-пресета GREASE-ECH случайной длины ([089 Требования R2](HISTORY.md#task-089)).

**Поле — LxBox #142, 2026-09-18** (Android, мобильный оператор, серверные pcap): `classical` 24/24 и 20/20, `hybrid` 50/50. С паузами в две минуты между конфигурациями проходят все варианты; исходные зависания оказались временным состоянием сети по адресу назначения на 1–2 минуты, а не формой ClientHello. То есть повод для `key_share` подтвердить не удалось; ручка остаётся ручной опцией.

**Приложения.** По коду соседних репозиториев на 2026-12-08 поле `key_share` у узла есть в LxBox (`app/lib/models/tls_spec.dart`) и в генераторе лаунчера.

## 8. Открыто

- **Стенд для `classical`** ([089 критерий 3](HISTORY.md#task-089)): против Xray < v26.9.8 — 204, против ≥ v26.9.8 — `reality verification failed`. Покрыто только unit-стражами.
- **Полевого случая, где `classical` спасает узел, нет.** Сравнение `classical` и `record_fragment` на одном узле в сети, теряющей гибридный hello, не проведено ([088](../088-REALITY_FRAGMENT_BYPASS/SPEC.ru.md)).
- **Условие снятия 083 устарело.** В [083 §6](HISTORY.md#task-083), строке 083 реестра [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md) и в FEATURE 017 сказано «апстрим уберёт фильтр сам (#4520)» — апстрим это сделал в `v1.14.5`, а записи синков в [051](../051-UPSTREAM_MERGES/SPEC.ru.md) этого не отмечают. От хотфикса осталась одна часть — запасной путь `MlkemEcdhe`, который ни один наш пресет сейчас не задействует. Решение за владельцем: держать его как страховку под будущие пресеты и переписать условие снятия на «апстрим добавит запасной путь», или снять маркер 083 и оставить в задаче только `key_share`.
