# SPEC: 062 — MASQUE_CONFIG_SCHEMA

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — схема конфига outbound `masque` и разбор старых ключей |
| Статус | C (complete) — вложенный `tls` и `vhttp` в релизах с `v1.14.0-lx.26`; ключ `network` снят в `v1.14.3-lx.18`; плоские TLS-алиасы читаются с предупреждением и остаются до конца линии 1.14 (в линии 1.15 outbound'а `masque` нет). Обе формы проверены на живом WARP по h3; `tls.disable_sni` на проводе не проверялся |
| Build-tag | — собственного нет; тип `masque` собирается с апстрим-тегом `with_quic` |
| Связано | [FEATURE 009](../../FEATURES/009-MASQUE_WARP/FEATURE.ru.md); [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md) — сам outbound; [074](../074-MASQUE_VHTTP_AUTO/SPEC.ru.md) — `vhttp: auto`; [060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md) — авто-фрагментация; [091](../091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.ru.md) — порядок проверок `uri`/`vhttp`; [110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) — линия 1.15 |
| Собрана из | [062](HISTORY.md#task-062) (2026-08), [131](HISTORY.md#task-131) (2026-10) |

> 🔀 **Линия 1.15:** outbound `masque` там удалён с 2026-12-21, конфиг с `type: masque` не загружается; WARP задаётся на апстримном endpoint `masque-client` ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md) §13). Эта спека описывает линию 1.14.

Задача собирает всё, что делалось со схемой конфига `masque`: переход к общей конвенции sing-box (вложенный `tls`, версия HTTP в `vhttp`) и снятие старых ключей. Новые правки этой области идут сюда же: новое поведение — правкой SPEC.md и записью в [HISTORY.md](HISTORY.md), а не новым номером (решение владельца 2026-12-08).

## Оглавление

- [1. Что делает ядро сейчас](#1-что-делает-ядро-сейчас)
- [2. Ключи схемы](#2-ключи-схемы)
- [3. Что из блока `tls` действует](#3-что-из-блока-tls-действует)
- [4. Предупреждения на неприменимое](#4-предупреждения-на-неприменимое)
- [5. Алиасы, которые ещё читаются](#5-алиасы-которые-ещё-читаются)
- [6. Что отвергается ошибкой загрузки](#6-что-отвергается-ошибкой-загрузки)
- [7. Правила и гарантии](#7-правила-и-гарантии)
- [8. Границы](#8-границы)
- [9. Чем проверено](#9-чем-проверено)
- [10. Открыто](#10-открыто)

## 1. Что делает ядро сейчас

`masque` был единственным outbound со своим диалектом: плоские `sni` / `skip_cert_verify` / `fragment*` вместо блока `tls`, и `network` в значении «версия HTTP», хотя у всех остальных outbound это список `tcp`/`udp` ([062 §0](HISTORY.md#task-062)). Схема приведена к общей:

- TLS настраивается стандартным блоком `tls` — тем же `OutboundTLSOptionsContainer`, что у vless/trojan/vmess.
- Версия HTTP — ключ `vhttp`.
- Ключа `network` в схеме нет. Конфиг с ним не разбирается ([131 §6](HISTORY.md#task-131)).
- Плоские TLS-ключи ещё читаются как алиасы: `resolveLegacyOptions` в начале `NewOutbound` переносит их в `tls` и сообщает о депрекации. Остальной код outbound видит только `options.TLS`.

Код: схема — `option/masque_lx.go`, разбор алиасов и предупреждения — `protocol/masque/legacy_options_lx.go`, проводка — `protocol/masque/outbound.go`, нота депрекации — `experimental/deprecated/constants.go`.

## 2. Ключи схемы

Ключи, которые трогала эта задача. Остальные (`profile`, `server`, ключи, `ip`/`ipv6`, `uri`, `mtu`, `idle_timeout`, `keep_alive_period`) — в [FEATURE 009](../../FEATURES/009-MASQUE_WARP/FEATURE.ru.md) и [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md).

| Ключ | Значения | Дефолт | Смысл |
|---|---|---|---|
| `vhttp` | `h3` · `h2` · `auto` | `auto` | Версия HTTP, несущая туннель. `auto` — h3 с откатом на h2 ([074](../074-MASQUE_VHTTP_AUTO/SPEC.ru.md)); на профиле `standard` h2 нет, и `auto` там означает h3 |
| `network_list` | `tcp` · `udp` | оба | Протоколы L4, которые пускаются в туннель. Не переименован в `network` |
| `tls` | объект `OutboundTLSOptions` | нет блока | Стандартный TLS-блок; что из него действует, зависит от версии HTTP (§3) |

Имя `vhttp` выбрано владельцем 2026-08-12. `transport` отвергнут: у vless/trojan/vmess это объект V2Ray-транспорта, и строка под тем же именем повторила бы путаницу. `mode` и `version` в форке уже заняты в другом смысле ([062 §4](HISTORY.md#task-062)).

## 3. Что из блока `tls` действует

**h3.** `quic.DialEarly` берёт `*crypto/tls.Config` из `masque.PrepareTLSConfig`. Из блока туда попадают:

- `server_name` — имя в ClientHello. Пустое значение заменяется дефолтом профиля (у `cloudflare` нейтральный хост, см. [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md)), а без дефолта — адресом `server`.
- `disable_sni` — ClientHello без SNI. Пустой `server_name` такого не даёт, он подменяется дефолтом. Нужно для эндпоинтов, которые отдают свой сертификат только на приветствие без имени ([062 §8 шаг 6](HISTORY.md#task-062)).
- `insecure` — на профиле `cloudflare` снимает пиннинг ключа эндпоинта. На профиле без пиннинга (`standard`) снимает обычную проверку цепочки.
- `certificate`, `certificate_path` — на `standard` сертификаты, по которым проверяется сервер вместо системного хранилища ([230](../230-SMALL_DEFECTS/SPEC.ru.md)). На `cloudflare` проверяется ключ, поэтому они игнорируются со своим предупреждением.

При `disable_sni` на `standard` сертификат проверяется по `server_name`, а без него по `server` ([230](../230-SMALL_DEFECTS/SPEC.ru.md)).

**h2.** `buildH2TLSClient` отдаёт весь пользовательский блок в общий `tls.NewClientWithOptions` и перекрывает четыре поля:

- `enabled = true`;
- `server_name` — разрешённое имя из списка выше;
- `alpn` — по версии HTTP;
- `insecure = true` — цепочка сертификатов эндпоинт WARP не подтверждает.

Шесть ключей, которые masque не применяет (§4), из блока перед этим убираются: `engine`, `utls`, `reality`, `ech`, `kernel_tx`, `kernel_rx`. Общий слой по `utls`, `reality` и системному `engine` (`apple`, `windows`) выбирает клиента без стандартного `*tls.Config`, `ech` применяет, а kTLS вне Linux отвергает; до `v1.14.8-lx.51` outbound с таким ключом на h2 и в `auto` не создавался ([запись 2026-12-08](HISTORY.md#ignored-keys-2026-12-08)).

Пиннинг и решение по `insecure` возвращаются поверх, на итоговом `*tls.Config`, из `PrepareTLSConfig`. Поэтому на h2 работают фрагментация (`fragment`, `fragment_fallback_delay`, `record_fragment`) и остальные поля общего слоя ([021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md) Ф4).

**auto.** Собирает оба клиента заранее: h3 по правилам h3, h2 по правилам h2.

## 4. Предупреждения на неприменимое

`warnUnsupportedTLSOptions` пишет `Warn` после разбора алиасов. Конфиг при этом остаётся валидным, поле игнорируется ([062 §1.3](HISTORY.md#task-062)). На узел пишется одна строка со всем, что не применено ([запись 2026-12-08](HISTORY.md#ignored-keys-2026-12-08)):

```
masque: ignored in `tls`: `alpn` (ALPN follows `vhttp`); `engine`, `ech`, `utls`, `reality`, `kernel_tx`, `kernel_rx` (not supported for masque); fragmentation (on `vhttp: h3` QUIC carries no TLS records over TCP)
```

Три части разделены `;`, в строку попадают только сработавшие:

| Условие | Часть строки |
|---|---|
| `tls.alpn` непустой | `` `alpn` (ALPN follows `vhttp`) `` |
| `tls.engine` не пустой и не `go`, `tls.ech.enabled`, `tls.utls.enabled`, `tls.reality.enabled`, `tls.kernel_tx`, `tls.kernel_rx` | имена сработавших ключей через запятую и `(not supported for masque)` |
| итоговая версия h3 и `tls.fragment` или `tls.record_fragment` | `` fragmentation (on `vhttp: h3` QUIC carries no TLS records over TCP) `` |

Предупреждение о фрагментации зависит от итоговой версии. Его дают явный `h3` и `auto` на профиле `standard` (там `auto` и есть h3). При `auto` на `cloudflare` его нет: у этого режима есть h2-нога, где фрагментация работает.

Для ключей `ech`, `utls` и `reality` нужен `enabled: true`: блок с `enabled: false` молчит.

Предупреждение и игнор не зависят от версии HTTP: на h3 эти ключи не читаются (§3), на h2 и в `auto` убираются до общего TLS-слоя.

## 5. Алиасы, которые ещё читаются

Все алиасы — поля `MASQUEOutboundOptions` с пометкой `// Deprecated:`.

| Старый ключ | Новый | Как переносится | Когда ошибка загрузки |
|---|---|---|---|
| `sni` | `tls.server_name` | заполняет пустой `server_name` | оба заданы и различаются; в тексте оба значения |
| `skip_cert_verify` | `tls.insecure` | только `true`, перекрывает | никогда |
| `fragment` | `tls.fragment` | только `true`, перекрывает | никогда |
| `record_fragment` | `tls.record_fragment` | только `true`, перекрывает | никогда |
| `fragment_fallback_delay` | `tls.fragment_fallback_delay` | заполняет нулевое значение | оба ненулевые и различаются |

Правило для строковых и длительностей ([062 §2](HISTORY.md#task-062)):

- новое значение главнее;
- одно старое значение принимается, о нём сообщается депрекацией;
- оба совпадают — принимается молча;
- оба различаются — ошибка. Молча выбирать нельзя: пользователь не узнает, какое поле проигнорировано.

Тексты ошибок:

```
masque: `tls.server_name` is <новое> but deprecated `sni` is <старое> — remove `sni`
masque: `tls.fragment_fallback_delay` and deprecated `fragment_fallback_delay` disagree — remove the latter
```

У трёх булевых конфликта нет. В плоском поле «не задано» и `false` неразличимы, поэтому переносится только `true`, и он перекрывает новое значение. Так сохраняется то, о чём просил старый конфиг. Выключить можно только через форму `tls`. Обоснование — в комментарии `resolveLegacyOptions`; первоначальный замысел с отказом на «старое `true` против нового `false`» — в [062 §8 шаг 2](HISTORY.md#task-062).

**Депрекация.** Если сработал хотя бы один алиас, вызывается `deprecated.Report` с нотой `OptionMASQUELegacyFields` (`masque-legacy-fields`, `EnvName` `MASQUE_LEGACY_FIELDS`). Отчёт один на outbound, а не по полю. Оба менеджера ядра — `stderr` в CLI и менеджер демона — к тому же склеивают ноты по имени. В итоге получается одна строка на процесс (или на сбор нот демоном), а не по строке на каждый узел. Уровень `Warn`, текст:

```
legacy flat masque TLS options (sni, skip_cert_verify, fragment*), replaced by the standard `tls` block is deprecated in sing-box 1.14.0-lx.26 and will be removed in a future version.
```

`ScheduledVersion` у ноты пустой намеренно. Апстримный `Note.Impending()` сравнивает минорные версии. Любая lx-цель внутри 1.14 для него означает «снятие вот-вот», и `stderrManager` превратил бы предупреждение в фатальную ошибку с требованием `ENABLE_DEPRECATED_MASQUE_LEGACY_FIELDS`. С пустым полем `Impending()` возвращает `false`. Наша вставка в `MessageWithLink()` пишет «a future version» вместо оборванного «sing-box .» ([062 §3](HISTORY.md#task-062)).

## 6. Что отвергается ошибкой загрузки

**При декодировании** (`badjson`, строгий декодер). Любой неизвестный ключ тела `masque`, в том числе `network`, отвергает весь конфиг:

```
outbounds[N].network: json: unknown field "network"
```

Исключения для `network` нет, отдельного сообщения тоже: лечение — переименовать ключ в `vhttp`, значения те же. Семантику `tcp`/`udp` ключ не получил ([131 §3](HISTORY.md#task-131), решение владельца 2026-10-13).

**В `NewOutbound`**, по порядку проверок:

1. конфликт алиаса с новым ключом (§5);
2. `profile: standard` без `uri` — проверка стоит раньше `vhttp`, текст один при любом `vhttp` ([091](../091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.ru.md));
3. `vhttp` вне `h3|h2|auto`: `masque: invalid vhttp: … (expected h3, h2 or auto)`;
4. `vhttp: h2` на `standard`: `masque: vhttp h2 is not implemented for the standard profile`;
5. нет ни `ip`, ни `ipv6`; на `cloudflare` нет `private_key`/`public_key`; ключи не разбираются;
6. `mtu` больше 16000 при h2: `masque: mtu … too large for h2 (max 16000)`.

## 7. Правила и гарантии

- Остальной код outbound читает только `options.TLS`, после разбора алиасов он не `nil` (`TestResolveLegacyAllocatesTLS`).
- Конфиг на новой форме не получает строки депрекации.
- ALPN всегда задаёт версия HTTP, пользовательский игнорируется с предупреждением.
- Подлинность эндпоинта `cloudflare` проверяется пиннингом ключа поверх общего TLS-слоя; блок `tls` её не заменяет.
- Клиенты (лаунчер, LxBox) пишут `vhttp` и вложенный `tls`, `network` у `masque` не пропускают до ядра ([131 §1, §3 п.5](HISTORY.md#task-131)).

## 8. Границы

- Схема — линии `lx` (1.14). На линии 1.15 свой outbound `masque` заменён апстримным endpoint `masque-client` ([110](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md)), и эта схема там не действует.
- Поведение туннеля, пиннинг, регистрация в WARP — вне задачи ([021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md)).
- Переезд `network_list` в `network` с типом `NetworkList` не делается. Ключ свободен, решения нет ([131 §3 п.2](HISTORY.md#task-131)).
- `tls.utls` для masque не поддержан ([062 §4](HISTORY.md#task-062)): ключ игнорируется с предупреждением (§4). На h3 uTLS работает иначе и требует отдельной проверки.

## 9. Чем проверено

Юнит-тесты `protocol/masque/legacy_options_lx_test.go` гоняются в lx-ci в составе `./protocol/masque/...`:

| Тест | Что проверяет |
|---|---|
| `TestResolveLegacySNI` | перенос `sni`; конфликт с `server_name` даёт ошибку с обоими значениями; совпадение — без ошибки |
| `TestResolveLegacyBools` | старый `true` переносится; старый `false` не трогает явный `tls.insecure: true` |
| `TestResolveLegacyFallbackDelay` | перенос `fragment_fallback_delay` |
| `TestResolveLegacyAllocatesTLS` | блок `tls` создаётся, если его не было |
| `TestResolveLegacyNoReportWithoutLegacy` | новая форма проходит без изменений |
| `TestWarnUnsupportedTLSOptions` | точный текст строки на `alpn`, `engine`, `utls`, `reality`, `ech`, kTLS и фрагментацию на h3; `engine: go` молчит; всё сразу даёт одну строку; выключенный блок и фрагментация на h2 молчат |

Рядом: `TestResolveVHTTP*` в `auto_vhttp_lx_test.go` — дефолт `auto`, допустимые и отвергнутые значения ([074](../074-MASQUE_VHTTP_AUTO/SPEC.ru.md)); `h2_tls_client_lx_test.go` — пиннинг, `insecure` и пустой `server_name` на h2; `TestH2TLSClientIgnoresUnsupportedTLSKeys` там же — h2-клиент собирается при `utls`, `reality`, `ech`, kTLS и `engine: apple`/`windows` в блоке, пиннинг на месте, ECH в итоговый конфиг не попадает.

Живые проверки:

- 2026-08-12, WARP h3: обе формы конфига поднимают `warp=on` ([062 §10](HISTORY.md#task-062)). Там же проверены:
  - одна строка депрекации;
  - отказ на конфликт с именами обоих полей;
  - предупреждение про `tls.alpn`;
  - `sing-box check` принимает обе формы.
- 2026-10-13, `sing-box check` на двух конфигах ([131 §6](HISTORY.md#task-131)): конфиг с `network` отвергнут с `unknown field "network"`, конфиг с `vhttp` проходит декодирование.

Декодирование через registry покрывает `TestMASQUEOptionDecode` в `test/masque_lx_test.go`. Модуль `test/` в CI не собирается, так что это тест для ручного запуска.

Не записаны результаты пунктов плана проверки ([062, план](HISTORY.md#task-062-test-plan)):

- A3–A5: фрагментация на старых ключах по факту на проводе, авто-`record_fragment` под `detour`;
- B4: пустой `tls: {}` живым `box.New`;
- B6: `disable_sni` на проводе;
- D2–D5: предупреждения на живом узле.

Теста на конфликт `fragment_fallback_delay` нет. Игнор неприменимых ключей проверен юнит-тестами и на плате с живым WARP: lx.51 с `tls.utls` стартует на `h2`, `auto` и `h3`, пишет одну строку и пропускает трафик, lx.50 на `h2` и `auto` не стартует ([запись 2026-12-08](HISTORY.md#ignored-keys-2026-12-08)).

## 10. Открыто

- **Расхождение доков с кодом про булевы.** [FEATURE 009](../../FEATURES/009-MASQUE_WARP/FEATURE.ru.md) и `docs-lx/protocols-transports.md`/`.ru.md` §3.10 называют ошибкой любое расхождение старой и новой формы. В коде ошибка только у `sni` и `fragment_fallback_delay`, у булевых старый `true` перекрывает (§5). Там же сказано, что строку депрекации пишет каждое плоское поле; по коду она одна на процесс.
- **На h3 остальные поля молча игнорируются** (§3): `certificate_public_key_sha256`, `client_certificate`, `client_key` и их формы `_path`, `curve_preferences`, `min_version`, `max_version`, `cipher_suites`, `handshake_timeout`, `spoof`. Предупреждения нет; делать ли его — не решалось.
