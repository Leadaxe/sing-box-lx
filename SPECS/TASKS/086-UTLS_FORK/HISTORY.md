# HISTORY — SPEC 086 UTLS_FORK

Текущее состояние — [SPEC.md](SPEC.md). Здесь — полные тексты задач, из которых она собрана, новые сверху.

До 2026-12-08 каждая правка области шла своей задачей; владелец решил собрать их в одну под номером первой (086). Тексты задач 087, 118, 122, 123 и прежний текст самой 086 перенесены сюда записями с якорем `task-NNN`; разделы «§N» сохранили нумерацию задачи, поэтому ссылки вида «123 §3» находят место внутри записи. Шапки записей (тип, статус) — как были на 2026-12-08. Каталогов 087, 118, 122, 123 больше нет, их номера заняты строками Roadmap в [SPECS/README.md](../../README.md).

| Запись | Прежнее имя | Статус | Заголовок |
|---|---|---|---|
| [2026-12-08](#wrapper-2026-12-08) | — | D | Первое рукопожатие делает апстримная обёртка: ALPS и повтор ECH |
| [123](#task-123) | `UTLS_RANDOMIZED_CONSISTENT` | D | UTLS_RANDOMIZED_CONSISTENT |
| [122](#task-122) | `UTLS_RELEASE_HANDSHAKE_STATE` | D | UTLS_RELEASE_HANDSHAKE_STATE |
| [118](#task-118) | `UTLS_CHROME_155` | D | UTLS_CHROME_155 |
| [087](#task-087) | `UTLS_SAFARI_26_3` | C | UTLS_SAFARI_26_3 |
| [086](#task-086) | `UTLS_FORK_FIREFOX148` | C | UTLS_FORK_FIREFOX148 |

---

<a id="wrapper-2026-12-08"></a>

## 2026-12-08 — первое рукопожатие делает апстримная обёртка, `v1.14.8-lx.51`

**Что было.** С задачи 122 `Client` возвращал `lxUTLSConn`, который апстримной `utlsALPNWrapper` отдавал пустой список протоколов, а ALPN подменял своей копией её тогдашней логики (`lxApplyALPN`). Апстрим после этого дважды правил обёртку, и обе правки до uTLS-соединения не доходили:

- `0cdfc45e2` (2026-11-24, у нас с `v1.14.4-lx.37`): отказ ECH переводится из ошибки uTLS в `tls.ECHRejectionError`, по которой дозвон повторяет рукопожатие с конфигом от сервера. `lxUTLSConn` звал `UConn.HandshakeContext` напрямую, перевода не было, повтор не запускался;
- `ac752224f` (2026-12-01, у нас с `v1.14.7-lx.44`): при своём ALPN в ALPS остаются только протоколы из ALPN. `lxApplyALPN` менял один ALPN, и отпечаток Chrome при ALPN `http/1.1` (его сами ставят транспорты WebSocket и HTTPUpgrade) слал ALPS с `h2`.

Нашла сверка кода при сборке задач области в одну, 2026-12-08. Подтверждено тестом на байтах ClientHello: `chrome` несёт расширение 17613 с `h2`, `chrome_120` — 17513 с `h2`.

**Что стало.** `lxUTLSConn` своей логики рукопожатия не держит: первое рукопожатие целиком делает апстримная обёртка, после успеха у неё забирается список протоколов, чтобы повторный вызов не пересобирал освобождённое состояние. `lxApplyALPN` удалён. Поведение, которое изменилось для пользователя:

- при ALPN без `h2` отпечаток Chrome больше не шлёт ALPS;
- отказ ECH с отпечатком uTLS приходит дозвону в виде `tls.ECHRejectionError` со списком конфигов сервера, и дозвон повторяет рукопожатие с ним;
- повторный `HandshakeContext` после неудавшегося рукопожатия пересобирает ClientHello, как в апстриме, и возвращает ту же сохранённую ошибку (раньше не пересобирал).

**Проверка.** `utls_alps_lx_test.go`: ALPN и ALPS читаются из первой записи TLS, ушедшей в сокет; отказ ECH даёт сервер `crypto/tls` с другим ключом. Тесты задачи 122 зелёные без правок, кроме одной строки про снятый флаг. Против живого сервера с ECH не проверялось.

Стенд NanoPi 2026-12-08, ядро пробной сборки `1.14.8-lx.51-dryrun` (`71d7ca2eb`) против `v1.14.7-lx.50` — проверка на регресс, не доказательство содержимого ClientHello (его даёт юнит-тест):

- свой сервер на плате (lx.50, vless + TLS: `ws`, `httpupgrade`, `grpc`, tcp с ALPN `h2`), клиент lx.50 и lx.51 с отпечатками `chrome`, `firefox`, `safari`, `random`: все 16 сочетаний отдают 204 на обоих ядрах;
- рукопожатие с `www.cloudflare.com`, `www.google.com`, `www.microsoft.com` через `ws`, `httpupgrade`, `grpc` (отпечаток `chrome`, для `ws` ещё `firefox` и `safari`, 15 сочетаний): текст ошибки одинаков на обоих ядрах; в 14 случаях это ответ уровня HTTP (`unexpected HTTP response status: 200`, `400 Bad Request`, `403 Forbidden` и подобные), то есть TLS-рукопожатие состоялось; `microsoft` + `grpc` на обоих ядрах уходит в таймаут без строки ошибки;
- живого прокси-узла с отпечатком uTLS поверх обычного TLS не нашлось: 109 узлов публичного списка (ws, httpupgrade, grpc, tcp с h2) не ответили и на lx.50. На эмуляторе Android оба таких узла стенда мертвы и на lx.49.
 REALITY правка не задевает: `reality_client.go` собирает ClientHello сам и ALPN пресета не подменяет.

**Ограничение, найденное тестом.** При отказе ECH библиотека uTLS сверяет сертификат сервера с именем узла (`Config.ServerName`), а не с публичным именем из конфига ECH, как `crypto/tls`. Это код самой библиотеки (`handshake_client.go`, блок `[UTLS SECTION]`), наш форк его не менял. Сервер, чей внешний сертификат выписан только на публичное имя, даст на отказе ошибку сертификата, а не `ECHRejectionError`, и повтора не будет. В тесте имя узла и публичное имя совпадают.

---

<a id="task-123"></a>

## 123 — UTLS_RANDOMIZED_CONSISTENT

Бывшая задача `SPECS/TASKS/123-UTLS_RANDOMIZED_CONSISTENT`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | B (bug) — `fingerprint: "randomized"` раз на процесс выбрасывает ClientHello без гибридного шара или без ALPN; узел мёртв до рестарта |
| Статус | D (done) — 2026-10-11: код и стражи, `random` включён в задачу решением владельца ([IMPLEMENTATION_REPORT.md](#task-123-implementation-report)); стенд Xray не прогонялся; закрыта владельцем 2026-11-14 |
| Ветка | `lx` |
| Build-tag | нет (`with_utls`, как весь `common/tls/utls_*`) |
| Источник | [shtorm-7/sing-box-extended#162](https://github.com/shtorm-7/sing-box-extended/issues/162) п.2 — патч podkop-engine `0010-utls-keep-the-randomized-fingerprint-consistent`; разбор по нашему дереву ниже. Патч не скачался (сеть), спека написана по нашему коду |
| Связанные | [083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083) (Xray ≥ v26.9.8 требует гибрид), [089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089) (`key_share`), [086](#task-086) (форк utls) |

**Touches:** `common/tls/utls_client.go` (одна `// lx:`-строка в конце `init`), новый `common/tls/utls_randomized_lx.go`, новый `utls_randomized_lx_test.go`, два списка отпечатков в `reality_client_lx_test.go`, строка 123 в реестре `SPECS/README.md`, строка `randomized` в таблицах `SPECS/FEATURES/017-REALITY/FEATURE.md` и `docs-lx/protocols-transports.{ru.,}md` §5.2. Форк `submodules/utls` не трогается.

### §1. Проблема

`randomized` = `utls.HelloRandomized` с весами из `init` (`common/tls/utls_client.go:372-377`): `DefaultWeights`, TLS 1.3 принудительно, P-256 первым шаром выключен. Seed — один на процесс (`NewPRNGSeed` в `init`), поэтому выпавший спек один для всех соединений всех узлов с `randomized` до рестарта.

Спек строит `generateRandomizedSpec` (`submodules/utls/u_parrots.go:3320-3528`). Три независимые монеты решают то, что должно решаться вместе:

| Что | Где | Вес | Монета |
|---|---|---|---|
| `X25519MLKEM768` в `supported_groups` | `u_parrots.go:3426` | `CurveIDs_Append_X25519` = 0.71 | своя |
| шар `X25519MLKEM768` в `key_share` | `u_parrots.go:3486` | `KeyShare_Append_RandomGroups` = 0.50 | своя (та же монета весом 0.5 перед ней решает шар P-256) |
| расширение ALPN | `u_parrots.go:3350` | `Extensions_Append_ALPN` = 0.70 | своя, только у `helloRandomized`; `helloRandomizedALPN` ставит ALPN всегда |

Распределение по процессам (TLS 1.3 принудительно, `X25519` в группах и шарах всегда):

| Гибрид в группах | Гибридный шар | Доля | Обычный TLS | REALITY → Xray ≥ v26.9.8 |
|---|---|---|---|---|
| да | да | 35,5 % | ок | ок |
| да | нет | 35,5 % | ок (сервер выберет X25519 или пошлёт HelloRetryRequest) | `reality verification failed` — REALITY не умеет HRR, сервер молча проксирует на dest |
| нет | нет | 14,5 % | ок | `reality verification failed` |
| нет | да | 14,5 % | нарушение RFC 8446 §4.2.8 (шар для группы, которой нет в `supported_groups`); реакция строгого сервера не проверялась | не проверялось |

Независимо от групп, в 30 % процессов нет ALPN. Транспорты поверх HTTP/2 — gRPC, XHTTP (h2), `http` — без ALPN не поднимаются: сервер с `alpn: [h2]` выбирает http/1.1 или рвёт рукопожатие. Это касается и обычного TLS, и REALITY: `prepareClientHello` в `common/tls/reality_client.go:231-238` и `utlsALPNWrapper` переписывают ALPN, только если расширение в спеке есть; добавить отсутствующее они не умеют.

Итого `randomized` на REALITY к Xray ≥ v26.9.8 с gRPC/XHTTP жив в ~25 % процессов (0,355 × 0,7), если исход «шар без группы» сервер тоже отвергает. `key_share: "hybrid"` (089) превращает молчание в явную ошибку, но вероятность не меняет.

Xray для `randomized` берёт `HelloRandomizedALPN` (сверка 2026-10-09), ALPN у него есть всегда. Монеты групп и шара в refraction/utls с нашим кодом не сверялись.

### §2. Решение

Строить `randomized` в нашем lx-файле с тремя отличиями от апстрима, форк utls не трогать:

1. `utls.HelloRandomizedALPN` вместо `utls.HelloRandomized` — ALPN всегда. Без `config.NextProtos` спек ставит `h2, http/1.1` (`u_parrots.go:3450-3456`), с ними — их; ALPS (вес 0.33, `h2`) остаётся случайным.
2. `CurveIDs_Append_X25519 = 1` — гибрид всегда в `supported_groups`.
3. `KeyShare_Append_RandomGroups = 1` — гибридный шар всегда. Побочно шар P-256 тоже всегда: ClientHello получает три шара (`X25519MLKEM768`, `X25519`, `P-256`), как у Firefox. Порядок «гибрид перед X25519» уже даёт сам генератор (`u_parrots.go:3487` ставит гибрид в начало списка).

`FlipWeightedCoin(1.0)` возвращает `true` для любого выхода PRNG, кроме нуля `Int63()` (`u_prng.go:145-151`), то есть всегда.

Остальное остаётся случайным, как раньше: набор и порядок шифров, `signature_algorithms`, P-521, padding, status_request, SCT, renegotiation, EMS, ALPS, порядок расширений, минимальная версия TLS.

`AuthKey` REALITY не меняется: чистый `X25519` в шарах есть всегда, `reality_client.go` берёт `Ecdhe` (083). Ключи гибрида и чистого X25519 у `randomized` независимые (маркеров повторного использования, как у Firefox 148, в спеке нет; `u_parrots.go:3228-3285`), так же как у `chrome` — тот проходит на Xray ≥ v26.9.8 (083, device-verified). `Ecdhe` достаётся первому классическому шару, а это `X25519`: P-256 добавляется после него.

#### Почему не в форке utls

Связать монеты внутри `generateRandomizedSpec` (одна монета на «гибрид или нет», как делает podkop) — восьмой коммит в форке в файле, куда приходят cherry-pick'и refraction, и ещё одна строка в сверке раннбука §1.1. При этом исход «гибрида нет» REALITY к новому Xray всё равно убивает, так что для нашего клиента монета здесь не нужна. Веса — публичный API utls (`Weights`), правка в ядре переживает бамп библиотеки без переноса.

### §3. Требования

- **R1.** `common/tls/utls_randomized_lx.go` (`with_utls`): `func lxRandomizedFingerprint(seed *utls.PRNGSeed) utls.ClientHelloID` — `HelloRandomizedALPN`, копия `DefaultWeights` с `TLSVersMax_Set_VersionTLS13 = 1`, `FirstKeyShare_Set_CurveP256 = 0` (как сейчас) и п. 2–3 выше. Seed параметром — чтобы страж перебирал семена.
- **R2.** `common/tls/utls_client.go` `init`: апстримные строки не меняются, в конец добавлена одна `// lx: SPEC 123`-строка `lxRandomFingerprints()`. Она перевыбирает `randomFingerprint` из пула R6 и строит `randomizedFingerprint = lxRandomizedFingerprint(seed)` на seed, сгенерированном апстримным `init`. Ветки `case "random"`/`"randomized"` в `uTLSClientHelloID` не меняются.
- **R6.** Пул `random` — `chrome`, `firefox`, `safari` (пресеты с гибридным шаром); `edge` и `ios` исключены. Решение владельца 2026-10-11 (был открытый вопрос §6).
- **R3.** Страж (`with_utls`), 500 семян: в каждом ClientHello гибрид есть в `supported_groups` и в `key_share` ровно по разу и стоит перед `X25519`; расширение ALPN есть; при `NextProtos = ["h2"]` ALPN = `["h2"]`, без `NextProtos` — `["h2","http/1.1"]`. Ещё одна проверка: при одном и том же seed спеки двух `UClient` совпадают (seed на процесс остаётся детерминированным).
- **R4.** `TestLxRealityKeyShareClassicalStripsHybrid` и `TestLxRealityKeyShareHybridRequiresShare` (`reality_client_lx_test.go`) дополнить случаем `randomized`: `classical` вырезает гибрид и из групп, и из шаров; `hybrid` проходит.
- **R5.** Доки: строка `randomized` в таблице отпечатков FEATURE 017 и `docs-lx/protocols-transports.{ru.,}md` §5.2 — «X25519MLKEM768, X25519, P-256; ALPN всегда | ходит».

### §4. Критерии приёмки

1. `go test -tags with_utls -ldflags=-checklinkname=0 ./common/tls/` зелёный, страж R3 падает на старом `init` (проверить откатом одной строки).
2. `make -f Makefile.lx lx-build`, `sing-box check` на VLESS+REALITY с `fingerprint: "randomized"`.
3. Стенд 083/086 (Xray на loopback, dest `www.apple.com`): `randomized` × VLESS-TCP-REALITY и × gRPC-REALITY против Xray v26.9.9 → 204 в 10 перезапусках ядра подряд (каждый перезапуск — новый seed). До фикса тот же прогон даёт отказы.
4. `chrome`, `firefox`, `safari`, `random` на проводе без изменений (существующие стражи).

### §5. Риски

- **ClientHello всегда длинный.** Гибридный шар — +1216 байт, P-256 — +65: ~1,9 КБ, два TCP-сегмента. Раньше в половине процессов `randomized` слал короткий ClientHello. Сети, теряющие длинный первый пакет ([089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089), LxBox #142), теперь видят длинный всегда; ручки прежние — `key_share: classical`, фрагментация (088).
- **Меньше разнообразия в одной точке.** Группы и шары у `randomized` теперь постоянны; разброс по остальным полям прежний. Отпечаток «три шара + случайные шифры» не совпадает ни с одним браузером — так было и до правки, `randomized` не мимикрия по определению.
- **ALPS `h2` при ALPN без `h2`.** Если транспорт выставил `NextProtos = ["http/1.1"]` (WS), ALPS с `h2` может выпасть рядом. Было и раньше в 70 % процессов; сервер расширение игнорирует.

### §6. Открытые вопросы к владельцу

- ~~**`random`.**~~ Решено владельцем 2026-10-11 — входит в задачу (R6).
- **Имена Xray.** `randomizednoalpn` и `hello*`-имена у нас не принимаются (`unknown uTLS fingerprint`). Добавлять не предлагается — только фиксирую.

### Условие снятия

Апстрим sing-box сам перейдёт на `HelloRandomizedALPN` и согласует гибрид в группах и шарах (или utls свяжет монеты в `generateRandomizedSpec`) → lx-файл удалить, `init` вернуть к апстриму; страж R3 оставить, если он проходит на апстримном коде.

<a id="task-123-plan"></a>

### План (бывший PLAN.md задачи)

#### Файлы

| Файл | Что меняется |
|------|--------------|
| `common/tls/utls_randomized_lx.go` | `lxRandomPool` (chrome/firefox/safari), `lxRandomFingerprints()` — перевыбор `randomFingerprint` и сборка `randomizedFingerprint` на апстримном seed, `lxRandomizedFingerprint(seed)` — `HelloRandomizedALPN`, `DefaultWeights` + TLS 1.3, без P-256 первым шаром, `CurveIDs_Append_X25519 = 1`, `KeyShare_Append_RandomGroups = 1` |
| `common/tls/utls_client.go` | `lxRandomFingerprints()` последней строкой `init` (`// lx: SPEC 123`) |
| `common/tls/utls_randomized_lx_test.go` | 500 семян (гибрид в группах и шарах по разу, перед X25519; ALPN по умолчанию и из `NextProtos`), детерминизм seed, пул `random` |
| `common/tls/reality_client_lx_test.go` | `random`, `randomized` в списках `DefaultKeepsHybrid` и `ClassicalStripsHybrid` |
| FEATURE 017, `docs-lx/protocols-transports{,.ru}.md` §5.2, `SPECS/README.md`, `docs-lx/lx-changelog.md` | строки `random`/`randomized` |

#### Почему строка в конце `init`, а не замена трёх строк

Апстримные строки `init` остаются как есть — синк не конфликтует с ними; lx-строка перезаписывает
обе переменные после апстримного выбора. Цена — апстримный `rand.Intn` для пула и сборка весов
выполняются впустую один раз при старте.

#### Проверка

- `gofmt`, `go vet -tags with_utls ./common/tls/`, `go test -tags with_utls -ldflags=-checklinkname=0 ./common/tls/`.
- Откат весов и пула к апстримным — стражи падают.

<a id="task-123-tasks"></a>

### Чеклист (бывший TASKS.md задачи)

- [x] 1. SPEC; решение владельца по `random` (R6)
- [x] 2. `utls_randomized_lx.go`, строка в `init`
- [x] 3. Стражи R3/R4, пул `random`; падают на старом поведении
- [x] 4. FEATURE 017, protocols-transports EN/RU, Roadmap, changelog
- [x] 5. IMPLEMENTATION_REPORT.md; статус I
- [ ] 6. `make -f Makefile.lx lx-build`, `sing-box check` с `randomized`
- [ ] 7. Стенд 083/086: `randomized` × VLESS-TCP-REALITY и gRPC-REALITY против Xray v26.9.9, 10 перезапусков ядра

<a id="task-123-implementation-report"></a>

### Отчёт о реализации (бывший IMPLEMENTATION_REPORT.md задачи)

#### Что сделано

| Файл | Содержимое |
|------|-----------|
| `common/tls/utls_randomized_lx.go` | `lxRandomPool` = `HelloChrome_Auto`, `HelloFirefox_Auto`, `HelloSafari_Auto`; `lxRandomFingerprints()`; `lxRandomizedFingerprint(seed)` — `HelloRandomizedALPN` с весами R1 |
| `common/tls/utls_client.go` | одна строка в конце `init`: `lxRandomFingerprints() // lx: SPEC 123` |
| `common/tls/utls_randomized_lx_test.go` | `TestLxRandomizedAlwaysHybridAndALPN` (500 семян), `TestLxRandomizedSeedDeterministic`, `TestLxRandomPoolCarriesHybrid` |
| `common/tls/reality_client_lx_test.go` | `random`/`randomized` в `TestLxRealityKeyShareDefaultKeepsHybrid` и `…ClassicalStripsHybrid` — `classical` вырезает гибрид и у них, `AuthKey` из X25519 на месте |

Форк utls не тронут. Апстримные строки `init` не тронуты.

#### Проверка

- `gofmt`, `go vet -tags with_utls ./common/tls/`, `go test -tags with_utls -ldflags=-checklinkname=0 -run TestLx ./common/tls/` (go1.26.8) — ok.
- С откатом к `HelloRandomized` без весов 123 и пулом с `edge`/`ios`: `TestLxRandomizedAlwaysHybridAndALPN` падает на первом же семени («hybrid share»), `TestLxRandomPoolCarriesHybrid` — «Edge-85 has no hybrid share».

#### Открыто

- Полная сборка `lx-build` и `sing-box check`.
- Стенд Xray v26.9.9 (критерий 3).

---

<a id="task-122"></a>

## 122 — UTLS_RELEASE_HANDSHAKE_STATE

Бывшая задача `SPECS/TASKS/122-UTLS_RELEASE_HANDSHAKE_STATE`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | R (refactor, память) — после успешного uTLS/REALITY-рукопожатия соединение отпускает ClientHello, приватные ключи key share и объекты расширений; провод и поведение не меняются |
| Статус | D (done) — 2026-10-11: форк (`u_conn_release_lx.go`, восьмой коммит) и ядро, тесты под `-race` включая REALITY end-to-end, замер −18…−25 КБ на соединение; финальное ревью кода (Fable) — «можно сдавать» ([IMPLEMENTATION_REPORT.md](#task-122-implementation-report)); стенд Xray не прогонялся; закрыта владельцем 2026-11-14 |
| Ветка | `lx` |
| Build-tag | нет (внутри `with_utls`, как вся фича) |
| Источник | podkop-engine [`0026 — tls: release the uTLS handshake state after the handshake`](https://github.com/FiyeroT/podkop-engine/blob/main/patches/v1.14/0026-tls-release-the-uTLS-handshake-state-after-the-hands.patch) и его обязательное дополнение [`0086 — tls: do not rebuild the Client Hello after the handshake`](https://github.com/FiyeroT/podkop-engine/blob/main/patches/v1.14/0086-tls-do-not-rebuild-the-Client-Hello-after-the-handsh.patch); обсуждение — [sing-box-extended#162](https://github.com/shtorm-7/sing-box-extended/issues/162) п. 4 |
| Связанные | [083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083) (`AuthKey` из `KeyShareKeys` до отправки), [086](#task-086) / [118](#task-118) (форк utls, стражи), [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.md) / [089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089) (`prepareClientHello`) |

**Touches:** `common/tls/utls_client.go` (одна `// lx:`-строка в `UTLSClientConfig.Client`), `common/tls/reality_client.go` (одна `// lx:`-строка в `ClientHandshake`), новые `common/tls/utls_release_lx.go` + `utls_release_lx_test.go`; новый файл в форке `submodules/utls` (восьмой коммит), гитлинк, абзац `lx:begin utls-firefox148` в `go.mod`, раннбук §1.1, FEATURE 017 «Особенности сопровождения», `SPECS/README.md`, `docs-lx/lx-changelog.md`. Апстримный `utlsALPNWrapper.HandshakeContext` не меняется.

### §1. Что удерживает соединение после рукопожатия

`utls.UConn` держит состояние рукопожатия в экспортированных полях для осмотра и правки ClientHello до отправки — так его читает `prepareClientHello` (`common/tls/reality_client.go:195-300`) и ALPN-обёртка (`common/tls/utls_client.go:178-191`). После рукопожатия библиотека записывает состояние обратно в соединение и больше его не читает:

| Что | Где удерживается | Размер (порядок) |
|---|---|---|
| ClientHello (`PubClientHelloMsg`: `Raw`, `KeyShares` с гибридной долей 1216 Б, списки) | `HandshakeState.Hello` — `u_handshake_client.go:387` (defer пишет обратно), `:576` (`c.HandshakeState = *handshakeState` после `hs13.handshake()`) | ~2–3 КиБ |
| Приватные ключи key share: `Ecdhe`, `Mlkem *DecapsulationKey768`, `MlkemEcdhe` (`u_public.go:912-917`) | `HandshakeState.State13.KeyShareKeys` — `u_public.go:95-120` (`toPublic13`) | ML-KEM-768: 128 + 15 × 512 = 7808 Б (`internal/mlkem/mlkem768.go:74-83,155-163`) |
| ServerHello, `Transcript` (hash), `TrafficSecret`, `Suite`, `CertReq` | `HandshakeState.ServerHello`, `.State13` | сотни байт |
| Объекты расширений (`KeyShareExtension`, `SupportedCurves`, ALPN, GREASE ECH, padding…) | **два** держателя: `UConn.Extensions` и неэкспортированный `UConn.clientHelloSpec` (`u_parrots.go:3059-3082` — спека хранится на всё время жизни, `:3163-3164` — `Extensions` = копия среза **тех же** указателей) | ~3 КиБ |
| `echCtx` (контекст ECH, при пресетах с GREASE ECH) | `UConn.echCtx` (`u_parrots.go:3106`) | сотни байт |

Следствие для патча podkop: `uConn.Extensions = nil` освобождает заголовок среза, объекты расширений остаются живы через `clientHelloSpec`. Часть объектов держат и `UConn.ech` (`u_ech.go:166`) и `sessionController` (`pskExt` у пресетов Chrome с `UtlsPreSharedKeyExtension`, `u_parrots.go:2788`); метод форка (B) может обнулять и `ech` — замер −2,9 КиБ снят с этим остатком. Это видно в замере (§2): ещё −2,9 КиБ даёт только метод внутри форка, где поле доступно.

#### Кто читает состояние после рукопожатия

Проверено по дереву (`grep HandshakeState|\.Extensions|UConn` вне `submodules/`, вне тестов):

- **Ядро** — только до рукопожатия: `reality_client.go:195-300` (`prepareClientHello`), `utls_client.go:178-191` (ALPN). Стражи 083/086/118 (`utls_firefox148_lx_test.go`, `reality_client_lx_test.go`) осматривают `UConn` после `BuildHandshakeState`/`prepareClientHello`, не после рукопожатия.
- **`ConnectionState()`** обеих обёрток (`utls_client.go:140`, `reality_client.go:389`) берёт `c.Conn.ConnectionState()` — состояние `Conn`, не `HandshakeState`.
- **Vision** (`sing-vmess/vless/vision_utls.go:17-19`) и **badtls** (`common/badtls/registry_utls.go:19`) берут у `UConn` только `uConn.Conn`; **ktls** — то же через linkname в `Conn`.
- **Библиотека после рукопожатия**: `handlePostHandshakeMessage` (`conn.go:1358`) → `handleNewSessionTicket` (`handshake_client_tls13.go:1029`, читает `c.resumptionSecret`, `c.config`) и `handleKeyUpdate` (`conn.go:1387`, `c.in`/`c.out`). `HandshakeState` там не участвует. Ренегоциация TLS 1.2 (`conn.go:1312-1334`): `Renegotiation` в `utls.Config` ядро не выставляет → `RenegotiateNever` → alert `no_renegotiation`, повторный `clientHandshake` недостижим.
- **Повторный `HandshakeContext`** на `UConn` — быстрый выход по `isHandshakeComplete` (`u_conn.go:321-323`), `BuildHandshakeState` не вызывается. На нашей ALPN-обёртке — иначе, см. §3.

Особенности форка, названные в задаче, после рукопожатия не нужны: reuse ключа Firefox 148 (`Ecdhe` и `MlkemEcdhe` — один объект) живёт в `KeyShareKeys`, который обнуляется целиком; `AuthKey` REALITY считается в `prepareClientHello` **до** отправки ClientHello (`reality_client.go:268-293`) и хранится в `realityVerifier.authKey` (32 Б); `VerifyPeerCertificate` выполняется внутри рукопожатия; PSK/resumption выключены (`SessionTicketsDisabled` в REALITY `:176`, `ClientSessionCache` у uTLS-клиента не задаётся).

### §2. Замер

Loopback, go1.26.8 darwin/arm64, 200 соединений, 3 раунда, медиана; `runtime.GC()` ×2 + `ReadMemStats().HeapAlloc` до и после; серверы в отдельных процессах (обычный TLS 1.3 на `crypto/tls`; REALITY на `utls.RealityServer` — тот же код, что оборачивает `reality_server.go:204`, dest = тот TLS-сервер). Прототип — вне дерева репо: `scratchpad/0026/bench/` (`client/` — чистый utls с вариантами освобождения через reflect для неэкспортированных полей; `sb/` — через наш `common/tls`, `tls.NewClient` + `tls.ClientHandshake`, теги `with_utls`).

#### Через `common/tls` ядра (наш путь, Б на соединение)

| Клиент | как есть | podkop 0026 | выигрыш |
|---|---|---|---|
| uTLS + ALPN `chrome` | 25 164 | 11 099 | −14 065 (−56 %) |
| uTLS + ALPN `firefox` | 25 153 | 11 116 | −14 037 |
| uTLS + ALPN `chrome_155` | 26 294 | 12 018 | −14 276 |
| **REALITY `chrome`** | **27 354** | **13 313** | **−14 041 (−51 %)** |
| REALITY `firefox` | 27 364 | 13 346 | −14 018 |
| REALITY `chrome_155` | 28 509 | 14 231 | −14 278 |

Заявка автора «69 → 56 КиБ на idle VLESS REALITY» (−13 КиБ на всё соединение вместе с буферами VLESS) совпадает с нашими −14,0 КиБ TLS-слоя.

#### Чистый utls (что даёт форк сверх патча, Б на соединение)

| Отпечаток | как есть | podkop 0026 | + `clientHelloSpec`/`echCtx` = nil | всё `HandshakeState` = {} |
|---|---|---|---|---|
| `chrome` (133) | 25 273 | 11 118 | 8 230 | 8 190 |
| `chrome_155` | 26 277 | 12 031 | 8 254 | 8 210 |
| `firefox` (148) | 25 119 | 11 085 | 8 189 | 8 225 |
| `safari` (26.3) | 24 159 | 10 429 | 7 645 | 7 633 |
| `ios` (без гибрида) | 10 033 | 7 059 | 6 037 | 6 025 |
| TCP без TLS | 313 | — | — | — |

Гибридные отпечатки стоят +15 КиБ против `ios` в основном из-за ключа ML-KEM-768 и доли в `Raw`. Остаток ~8 КиБ — `Conn`, два `halfConn` с AEAD, буферы записи, разобранный сертификат сервера, клон `utls.Config` на соединение (`utls_client.go:102`, `reality_client.go:174`); в этой задаче не разбирается.

#### Функциональная проверка (тот же прототип)

- После освобождения данные ходят в обе стороны по обоим путям (echo через uTLS+ALPN и через REALITY).
- Повторный `HandshakeContext` на `realityClientConnWrapper` после освобождения → `nil`.
- Повторный `HandshakeContext` на `utlsALPNWrapper` после освобождения → **паника** `nil pointer dereference` (см. §3).

### §3. Применимость патча к нашему дереву

Патч 0026 ложится на наши файлы без адаптации: `reality_client.go:163` (`return &realityClientConnWrapper{uConn}`) и `utls_client.go:193` (`return c.UConn.HandshakeContext(ctx)`) — те же строки, что у podkop. Но один 0026 недостаточен:

- **ALPN-обёртка пересобирает ClientHello на каждом вызове** `HandshakeContext` (`utls_client.go:177-191`: `BuildHandshakeState` → `MarshalClientHello`, `u_conn.go:599` разыменовывает `HandshakeState.Hello`). После освобождения второй вызов роняет процесс — воспроизведено в §2. Сегодня второго вызова нет: `tls.ClientHandshake` (`client.go:168`) → `aTLS.ClientHandshake` вызывает его один раз, `ECHClientConfig.ClientHandshake` (`ech.go:123`) — один раз; но обёртка — `net.Conn`, уходящий в чужие транспорты (http2, gRPC, XHTTP), и гарантии единственного вызова у неё нет. Поэтому podkop добавил 0086: если `HandshakeState.Hello == nil`, обёртка идёт сразу в `UConn.HandshakeContext`, который отвечает «готово». Берём вместе, как 086 брала два коммита refraction.
#### §3.1. Решение: ALPN один раз в первом `HandshakeContext` lx-типа, а не страж

Пересборка ClientHello в `utlsALPNWrapper.HandshakeContext` — способ подменить ALPN пресета
(utls для пресетов игнорирует `Config.NextProtos`), а не потребность рукопожатия. Её достаточно
сделать **один раз**. Так уже устроен REALITY: `prepareClientHello` подменяет ALPN однократно до
рукопожатия (`reality_client.go:231-238`).

Решение владельца 2026-10-11 (вместо стража 0086; две редакции проверены ревью кода):

- `UTLSClientConfig.Client` одной `// lx:`-строкой возвращает
  `*lxUTLSConn{utlsALPNWrapper{utlsConnWrapper{uConn}, nil}, nextProtos: c.config.NextProtos}`.
  Поля lx-типа: `nextProtos []string`, `alpnApplied bool`, `access sync.Mutex`.
- `(*lxUTLSConn).HandshakeContext(ctx)` целиком под `access`:
  1. если `!alpnApplied && len(nextProtos) > 0` — `BuildHandshakeState` → подмена
     `ALPNExtension.AlpnProtocols` → `BuildHandshakeState` (код апстримной обёртки). Ошибка —
     вернуть её, флаг не ставить (повтор пересоберёт, как апстрим). Успех — `alpnApplied = true`;
  2. `UConn.HandshakeContext(ctx)`; при `nil` — `releaseHandshakeState` (R1, идемпотентно, страж R1a).
- Апстримный `utlsALPNWrapper.HandshakeContext` не меняется: при пустом `nextProtocols` он не
  достигается.

**Провод эквивалентен апстриму полностью:** та же последовательность в тот же момент (первый
`HandshakeContext`); `UConn.handshakeContext` затем сам ещё раз зовёт `BuildHandshakeState`
(`u_conn.go:374-379`) — как сейчас; ключи генерируются один раз в `ApplyPreset`
(`u_parrots.go:3096-3104`). ECH-список кладётся до `Client` (`ech.go:169,179`), GREASE ECH,
фрагментация и spoof (обёртки `net.Conn` до `UClient`), kTLS (после рукопожатия) не задеты.
`Client` остаётся дешёвым, как в апстриме: под `ECHClientConfig.access` (`ech.go:131-179`) сборка
не попадает.

Отвергнутая редакция — сборка в `Client`: замер `UClient` + 2×`BuildHandshakeState`
(`NextProtos = ["h2"]`) — Chrome 133 ~0,25 мс, Firefox 148 ~0,20 мс на соединение (машина под
нагрузкой); под мьютексом ECH это сериализовало бы новые ECH-подключения (~25 мс на пачку из 100).

**Синхронизация.** `UConn` сериализует только своё рукопожатие (`handshakeMutex`, `c.in`,
`u_conn.go:362,370`); код обёртки до него в апстриме идёт без замка. Мьютекс lx-типа покрывает
флаг, подмену, рукопожатие и release: второй конкурент ждёт, видит флаг и уходит в fast path.
`sync.Once` не подходит — нужен повтор после ошибки сборки. Дедлока с неявным рукопожатием нет:
`Read`/`Write` наш мьютекс не берут.

**Ошибки и повтор.**
- Ошибка `BuildHandshakeState`: флаг не выставлен, `handshakeErr` не выставлен — повтор
  пересобирает, как апстрим; release не вызывался, состояние целое.
- Ошибка рукопожатия (в том числе отмена `ctx`): флаг стоит, release не было. Повторный вызов
  возвращает кешированный `handshakeErr` (`u_conn.go:357-359`) — тот же результат, что в апстриме,
  без лишней пересборки.
- Повтор после успеха: fast path `isHandshakeComplete` (`u_conn.go:321-323`), без пересборки.

**Известное ограничение.** `UConn.Read`/`Write` при незавершённом рукопожатии сами зовут
`c.Handshake()` (`u_conn.go:440,862`) — мимо lx-типа: без подмены ALPN (как в апстриме) и без
release. Вызывающих в дереве нет: оба входа в `Client` — `aTLS.ClientHandshake` и
`ECHClientConfig` — сразу зовут `HandshakeContext`. Методы `utlsConnWrapper`
(`ConnectionState`, `Upstream`, `Reader/WriterReplaceable`) продвигаются через встраивание;
`badtls` и Vision достают `*utls.UConn` через `N.CastReader` по `Upstream()`; type-assertions на
обёртки в дереве нет.

- **Освобождение только после успеха.** При ошибке REALITY `uConn` уходит в `realityClientFallback` (`reality_client.go:159`) как `net.Conn` — состояние ему не нужно, но порядок «сначала проверка `verified`, потом release» сохраняется, как в патче.

### §4. Где делать — варианты для решения владельца

| | A — только ядро (0026 + 0086 как есть) | B — ядро + метод форка | C — автоматически внутри форка |
|---|---|---|---|
| Что освобождается | `Hello`, `ServerHello`, `State13`, срез `Extensions` | A + `clientHelloSpec`, `echCtx` (+ при желании весь `HandshakeState`, включая `State12`, `MasterSecret`, `Session`) | как B |
| Выигрыш (REALITY `chrome`) | −14,0 КиБ | −16,9 КиБ | −16,9 КиБ |
| Апстримные файлы ядра | `utls_client.go` (~9 строк в `HandshakeContext`, уже `// lx:`-зона 088/118), `reality_client.go` (1 строка в `ClientHandshake`, файл с восемью lx-коммитами) | те же две точки касания | те же (0086-страж нужен всё равно: пересборка hello в обёртке — код ядра) |
| Форк utls | не трогается | **новый файл** `u_conn_release_lx.go` с методом `(*UConn) ReleaseHandshakeState()` — ноль конфликтов на переезде форка, восьмой коммит в счётчике раннбука §1.1 | правка `u_conn.go:handshakeContext` — зона конфликта на каждом переезде форка; меняет семантику библиотеки (осмотр `HandshakeState` после рукопожатия) |
| Связь с условием снятия форка (086/087/118) | нет | вызов метода, которого нет в metacubex: снятие форка потребует вернуться к A. Развязка — вызывать через проверку интерфейса `interface{ ReleaseHandshakeState() }` на `any(uConn)`: без метода компилируется и работает как A | при снятии форка освобождение исчезает молча |

**Решение владельца 2026-10-11 — B с развязкой через интерфейс.** Форк utls уже есть (семь коммитов), восьмой — новый файл без правок файлов metacubex. Рекомендация черновика была та же — **B с развязкой через интерфейс**: вся логика в двух новых файлах (`common/tls/utls_release_lx.go`, файл форка), в апстримных файлах ядра — вызов и страж 0086; при снятии форка ничего не ломается, теряются только 2,9 КиБ. Если владелец считает лишний коммит форка дороже 2,9 КиБ на соединение — A.

### §5. Требования

- **R1. Освобождение после успеха.** В `HandshakeContext` lx-типа uTLS-соединения (§3.1) и в `RealityClientConfig.ClientHandshake` после успешного рукопожатия (для REALITY — после `verifier.verified`) обнуляются `HandshakeState.Hello`, `HandshakeState.ServerHello`, `HandshakeState.State13`, `Extensions`; при варианте B — также `clientHelloSpec` и `echCtx` методом форка. При ошибке состояние не трогается.
- **R2. Повторный `HandshakeContext` не роняет процесс — по построению.** ALPN подменяется один раз (флаг `alpnApplied` под мьютексом lx-типа, §3.1); после успеха повторный вызов уходит в fast path `isHandshakeComplete`, освобождённые поля никто не читает. Страж 0086 не нужен. На `realityClientConnWrapper` поведение уже такое.
- **R2a. Провод ALPN прежний.** Для каждого транспорта ALPN в ClientHello тот же, что до задачи: `NextProtos` подменяет список пресета; при пустом `NextProtos` — список пресета.
- **R3. Провод и поведение не меняются.** ClientHello, `AuthKey`, `key_share`, фрагментация, ALPN — как до задачи: стражи 083/086/088/089/118 проходят без правок. Данные, `KeyUpdate` и `NewSessionTicket` после рукопожатия обрабатываются как раньше.
- **R4. Вариант B — метод форка в новом файле**, без правок файлов metacubex; тест метода там же; гитлинк в ядре, комментарий `go.mod`, раннбук §1.1 и FEATURE 017 обновлены на «восемь коммитов».
- **R1a. Освобождение только на TLS 1.3.** `releaseHandshakeState` ничего не трогает, если согласована не TLS 1.3; метод форка — no-op до завершения рукопожатия и при `vers != TLS13 && Renegotiation != Never`. Отступление от черновика (страж «`Renegotiation != Never`»), найденное при реализации: браузерные пресеты сами включают ренегоциацию — `RenegotiationInfoExtension.writeToUConn` пишет `Config.Renegotiation = RenegotiateOnceAsClient` (`u_tls_extensions.go:1700-1706`), и такой страж отключил бы освобождение для `chrome`/`firefox`/`safari`. Ренегоциация есть только в TLS 1.2 (на 1.3 `handleRenegotiation` — ошибка, `conn.go:1313`). На TLS 1.2 выигрыша нет; REALITY и Xray — только TLS 1.3.
- **R5. Сборка без `with_utls`** не затрагивается (новые файлы под тегом, как соседи).

### §6. Критерии приёмки

1. Новый тест `common/tls/utls_release_lx_test.go` (`with_utls`, прогон под `-race`): два конкурентных `HandshakeContext` на одном соединении — один release, без паники; ошибка рукопожатия — флаг стоит, состояние цело, повтор возвращает ту же ошибку; ALPN на проводе для `NextProtos` = `["h2"]`, `["http/1.1"]` и пустого совпадает с апстримной обёрткой; пресет без ALPN при непустом `NextProtos` — ALPN не добавляется, `Build` один (как в апстриме); рукопожатие uTLS+ALPN против `crypto/tls`-сервера на `net.Pipe` → `HandshakeState.Hello == nil`, `KeyShareKeys == nil`, `Extensions == nil`; данные ходят; второй `HandshakeContext` → `nil` без паники. REALITY: `utls.RealityServer` в процессе с `DialContext` на внутренний TLS-сервер → те же проверки через `realityClientConnWrapper`; рукопожатие с ошибкой (пайп, закрытый после первого flight'а, как `lxRealityFirstFlight`) состояние не трогает.
2. `go test -ldflags=-checklinkname=0 -tags with_utls ./common/tls/` — зелёный, включая стражи 083/086/118 без правок.
3. Повтор замера §2 на реализации: REALITY `chrome` ≤ 13,5 КиБ (A) или ≤ 10,5 КиБ (B) на соединение.
4. `make -f Makefile.lx lx-build` полным `LX_TAGS`; при B — `go test .` форка.
5. Стенд: VLESS+REALITY на Xray ≥ v26.9.8 (стенд 086/118), `fp=chrome`/`firefox`, трафик через соединение дольше минуты (чтобы прошёл хотя бы один `NewSessionTicket`/`KeyUpdate` сервера, если он их шлёт) → 204 и нет обрывов.

### §7. Риски

- **Чтение состояния после рукопожатия из будущего кода.** Сегодня читателей нет (§1); новый код, которому понадобится, например, `ServerHello` после рукопожатия, получит `nil`. Страховка — комментарий у функции освобождения и тест критерия 1.
- **Гонки.** Освобождение идёт в горутине, вызвавшей `HandshakeContext`, до того как соединение отдано наружу (`tls.ClientHandshake` возвращает `Conn` после него); библиотека после рукопожатия поля не читает. Отдельной синхронизации не нужно.
- **Второй вызов `HandshakeContext`** — закрыт R2 по построению (§3.1); без него паника (§2).
- **ECH и мьютекс конфига** — снят выбором редакции §3.1: сборка остаётся в `HandshakeContext`, вне `ECHClientConfig.access`, как в апстриме.
- **Неявное рукопожатие через `Read`/`Write`** — без освобождения (§3.1, известное ограничение).
- **Ренегоциация TLS 1.2** — закрыта R1a (на TLS 1.2 состояние не освобождается). Прежняя оценка: недостижима (`RenegotiateNever`), но если когда-нибудь ядро выставит `Renegotiation`, `clientHandshake` упадёт на `nil` Hello. Метод форка (B) может отказываться освобождать при `config.Renegotiation != RenegotiateNever`.
- **Сопровождение.** A: две точки в апстримных файлах, обе в зонах, которые upstream правил 16 и 11 раз с 2025-01 (`git log --since=2025-01-01 upstream/stable`), конфликты ожидаемы и тривиальны. B: плюс коммит форка в новом файле — переезжает `cherry-pick` без конфликтов; счётчик коммитов в раннбуке §1.1 и `go.mod` растёт до восьми.
- **Снятие форка** (условие снятия 086/087/118): при развязке через интерфейс — без последствий, кроме потери 2,9 КиБ.

### §8. Решения владельца (2026-10-11)

1. Делать — да: выигрыш значим для роутерного профиля (сотни–тысячи одновременных соединений).
2. Вариант — B (§4).
3. Состав обнуления в форке — набор podkop + `clientHelloSpec`/`echCtx` (п. 3 ниже не решался отдельно; по умолчанию — без `State12`/`Session`).
4. Фича-владелец — 017-REALITY.
5. Страж 0086 заменён однократной подменой ALPN в первом `HandshakeContext` lx-типа (§3.1); редакция «сборка в `Client`» отвергнута замером (мьютекс ECH).

#### Исходные вопросы черновика

1. **Нужна ли задача вообще** (критерий (а1) CONSTITUTION §3.1): запроса от лаунчера, LxBox или роутеров нет — есть сторонний issue sing-box-extended#162 и наш замер. Выигрыш — 14–17 КиБ на каждое живое uTLS/REALITY-соединение (десятки МБ только при сотнях одновременных соединений, роутерный профиль); на LxBox — ещё и меньше объектов для сканирования GC (§208).
2. **Вариант A или B** (§4).
3. При B — обнулять весь `HandshakeState` (и `State12`, `MasterSecret`, `Session`) или только набор podkop + `clientHelloSpec`/`echCtx`? Разница в замере — 40 Б на TLS 1.3; `State12` имеет смысл только для TLS 1.2-серверов.
4. **Фича-владелец**: 017-REALITY (форк utls и uTLS-клиент живут там) или 008-ENERGY (ресурсы на устройстве)?

<a id="task-122-plan"></a>

### План (бывший PLAN.md задачи)

План под вариант B (§4 SPEC, решение владельца 2026-10-11) и однократной подмене ALPN в первом `HandshakeContext` lx-типа (§3.1).

#### Файлы

| Файл | Что меняется |
|------|--------------|
| `common/tls/utls_release_lx.go` (новый, `with_utls`) | `lxUTLSConn` — встраивает `utlsALPNWrapper` с пустым `nextProtocols`; поля `nextProtos`, `alpnApplied`, `access sync.Mutex`. `HandshakeContext` под `access`: при `!alpnApplied && len(nextProtos) > 0` — `BuildHandshakeState` → подмена `ALPNExtension.AlpnProtocols` → `BuildHandshakeState` (ошибка — вернуть, флаг не ставить), `alpnApplied = true`; затем `UConn.HandshakeContext(ctx)`, при `nil` — `releaseHandshakeState`. `releaseHandshakeState(uConn *utls.UConn, config *utls.Config)`: no-op при `config.Renegotiation != RenegotiateNever` (R1a); иначе обнуляет `HandshakeState.Hello`, `.ServerHello`, `.State13`, `Extensions`; затем `if r, ok := any(uConn).(interface{ ReleaseHandshakeState() }); ok { r.ReleaseHandshakeState() }` — метод форка, если он есть. Комментарий: что отпускается, почему безопасно (§1 SPEC), кто не должен читать состояние после рукопожатия |
| `common/tls/utls_client.go` | `UTLSClientConfig.Client`: `// lx: SPEC 122` — `return &lxUTLSConn{utlsALPNWrapper: utlsALPNWrapper{utlsConnWrapper{utls.UClient(conn, c.config.Clone(), c.id)}, nil}, nextProtos: c.config.NextProtos}, nil` вместо `&utlsALPNWrapper{…}`. `utlsALPNWrapper.HandshakeContext` не меняется |
| `common/tls/reality_client.go` | `ClientHandshake`: одна строка `releaseHandshakeState(uConn)` перед `return &realityClientConnWrapper{uConn}` (`// lx: SPEC 122`) |
| `common/tls/utls_release_lx_test.go` (новый, `with_utls`) | Критерий 1 SPEC: uTLS+ALPN на `net.Pipe` против `crypto/tls`-сервера в горутине; REALITY через `utls.RealityServer` с `DialContext` на внутренний TLS-сервер; проверка полей, данные, второй `HandshakeContext`; ALPN на проводе для `NextProtos` = `["h2"]`, `["http/1.1"]` и пустого — как до задачи; неуспешное рукопожатие состояние не трогает |
| `submodules/utls/u_conn_release_lx.go` (новый, форк) | `func (uconn *UConn) ReleaseHandshakeState()`: `clientHelloSpec = nil`, `echCtx = nil` (и, по решению владельца, `HandshakeState = PubClientHandshakeState{}`); no-op при `config.Renegotiation != RenegotiateNever`; тест в `u_conn_release_lx_test.go` |
| `go.mod` | абзац `lx:begin utls-firefox148`: «seven commits» → восемь, строка про новый файл |
| `docs-lx/lx-release-runbook.{ru.,}md` §1.1 | ожидаемое число строк `git log` форка: 7 → 8 |
| `SPECS/FEATURES/017-REALITY/FEATURE.md` | «Особенности сопровождения»: восемь коммитов; строка 122 в таблице задач |
| `SPECS/README.md`, `docs-lx/lx-changelog.md` | строка 122 в Roadmap; пункт в секции текущего релиза |

#### Порядок коммитов (IMPLEMENTATION_PROMPT §3.2)

1. форк: новый файл + тест → push форка **до** суперпроекта;
2. ядро: `utls_release_lx.go` + тест (новые файлы);
3. ядро: `// lx:` строки в `utls_client.go` (`Client`) и `reality_client.go` (`ClientHandshake`) — один коммит;
4. гитлинк + `go.mod` + раннбук + FEATURE/Roadmap/changelog.

#### Что не меняется

- `prepareClientHello`, `AuthKey`, `key_share`, фрагментация, ALPN — провод прежний; стражи 083/086/088/089/118 без правок.
- Путь ошибки рукопожатия (REALITY fallback, `realityClientFallback`) — состояние остаётся.
- `std_client.go`, ECH-обёртка, kTLS — не трогаются (ECH и kTLS получают освобождение через обёрнутый uTLS-клиент).

#### Проверка

- `gofmt -l` по lx-файлам; `go vet`; `go test -ldflags=-checklinkname=0 -tags with_utls ./common/tls/`.
- Форк: `go test -run Release .` и полный `go test .`.
- Повтор замера §2 SPEC прототипом из scratchpad (`bench/sb`, переменные `LXB_ADDR`, `LXB_REALITY_BIN`) на собранном дереве — без `releasePodkop`, так как освобождение теперь внутри ядра: ожидание ≤ 10,5 КиБ на REALITY `chrome`.
- Стенд Xray ≥ v26.9.8 — критерий 5 SPEC.

<a id="task-122-tasks"></a>

### Чеклист (бывший TASKS.md задачи)

- [x] 0. Проверка идеи по нашему дереву и замер на loopback (SPEC §1–3), черновик SPEC/PLAN/TASKS — 2026-10-10
- [x] 1. Решение владельца 2026-10-11: делать; B; ALPN однократно в первом `HandshakeContext` lx-типа вместо стража 0086; фича 017 (SPEC §8)
- [x] 2. Форк (B): `u_conn_release_lx.go` + тест, `go test .`, push форка
- [x] 3. Ядро: `utls_release_lx.go`, `utls_release_lx_test.go`; `// lx:` в `utls_client.go` (`Client` → `lxUTLSConn`) и `reality_client.go` (release)
- [x] 4. `go test -tags with_utls ./common/tls/` зелёный, стражи 083/086/118 без правок (`lx-build` — открыто)
- [x] 5. Гитлинк, `go.mod` (восемь коммитов), раннбук §1.1, FEATURE 017, Roadmap `SPECS/README.md`, changelog
- [ ] 6. Повтор замера — сделан (−18…−25 КБ, отчёт); стенд Xray ≥ v26.9.8 (критерий 5)
- [x] 7. IMPLEMENTATION_REPORT.md; статус I

<a id="task-122-implementation-report"></a>

### Отчёт о реализации (бывший IMPLEMENTATION_REPORT.md задачи)

#### Что сделано

| Файл | Содержимое |
|------|-----------|
| `submodules/utls/u_conn_release_lx.go` (форк, восьмой коммит `ad69b19`) | `(*UConn).ReleaseHandshakeState()`: no-op до `isHandshakeComplete` и при `vers != TLS13 && Renegotiation != Never`; иначе `clientHelloSpec`, `echCtx`, `ech` = nil |
| `submodules/utls/u_conn_release_lx_test.go` | Chrome/Firefox/Safari против `crypto/tls`: до рукопожатия не освобождает, после — да, повторный `Handshake` и `Write` работают; TLS 1.2 с ренегоциацией пресета — состояние остаётся, TLS 1.3 — освобождается |
| `common/tls/utls_release_lx.go` | `lxUTLSConn` (встраивает `utlsALPNWrapper` с пустым списком; `nextProtos`, `alpnApplied`, `access sync.Mutex`), `HandshakeContext` под мьютексом: однократная подмена ALPN (`lxApplyALPN` — логика апстримной обёртки), рукопожатие, при успехе `releaseHandshakeState`. `releaseHandshakeState`: только TLS 1.3 — `Hello`, `ServerHello`, `State13`, `Extensions` = nil, затем метод форка через проверку интерфейса |
| `common/tls/utls_client.go` | `Client` → `newLXUTLSConn(…)` (одна `// lx:`-строка) |
| `common/tls/reality_client.go` | `releaseHandshakeState(uConn)` после проверки `verified` (одна `// lx:`-строка) |
| `common/tls/utls_release_lx_test.go` | ALPN на проводе (`h2`, `http/1.1`, пусто → список пресета, `randomized`), освобождение, повторный `HandshakeContext`, данные; два конкурентных `HandshakeContext`; неудачное рукопожатие — состояние цело, флаг стоит, повтор — ошибка; TLS 1.2 — состояние остаётся; REALITY end-to-end через `NewRealityServer` (dest — локальный TLS-сервер): освобождение и эхо; неверный ключ — ошибка без паники |
| `go.mod` (комментарий `lx:begin utls-firefox148`), `docs-lx/lx-release-runbook{,.ru}.md` §1.1, FEATURE 017 | восемь коммитов форка |

Апстримный `utlsALPNWrapper.HandshakeContext` не тронут.

#### Отступление от спеки

Страж ренегоциации заменён условием «только TLS 1.3» (R1a): браузерные пресеты сами ставят
`Config.Renegotiation = RenegotiateOnceAsClient` (`u_tls_extensions.go:1700-1706`), и страж
«`Renegotiation != Never`» выключил бы освобождение для `chrome`/`firefox`/`safari`. Найдено при
реализации, подтверждено финальным ревью.

#### Проверка

- Форк: `go vet .`, `go test -race -run TestReleaseHandshakeState .`, полный `go test .` — ok.
- Ядро: `gofmt`, `go vet -tags with_utls ./common/tls/`; тесты 122 под `-race` ×5; полный `go test -tags with_utls ./common/tls/` (стражи 083/086/088/089/118/123) — ok.
- Замер (временный тест, в репо нет): 200 живых uTLS-соединений через loopback, ALPN `h2`, сервер в том же процессе (абсолют включает его), разница апстримная обёртка → 122:

  | Пресет | Апстрим | 122 | Разница |
  |---|---|---|---|
  | Chrome 133 | 42 102 Б | 16 605 Б | −25,5 КБ |
  | Firefox 148 | 36 085 Б | 18 415 Б | −17,7 КБ |

- Ревью кода (Fable, три прохода: дизайн, редакция ALPN, реализация) — «можно сдавать»; правки (REALITY-кейс ошибки, комментарий, фиксация R1a) внесены.

#### Открыто

- `make -f Makefile.lx lx-build` полным набором тегов.
- Стенд Xray ≥ v26.9.8 (критерий 5).

---

<a id="task-118"></a>

## 118 — UTLS_CHROME_155

Бывшая задача `SPECS/TASKS/118-UTLS_CHROME_155`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | F (feature) — отпечаток Chrome 155 по явному имени `fp=chrome_155`; `chrome` (и пустой `fingerprint`, и алиасы `chrome_*`) остаётся `HelloChrome_133` |
| Статус | D (done) — 2026-10-08: в форке [Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx) четвёртый `cherry-pick -x` из refraction (`6ebdceb`) и три наших коммита, локально; в ядре имя `chrome_155` и страж в `common/tls`; `make -f Makefile.lx lx-build` и тесты зелёные. Форк не запушен, гитлинк в ядре не закоммичен. Полевая проверка (REALITY на Xray ≥ v26.9.8 со стенда 086 и обычный TLS через Cloudflare) не прогонялась. Открыт пункт по приложениям — см. «Открытые вопросы»; закрыта владельцем 2026-11-14 |
| Ветка | `lx` |
| Связанные | [086](#task-086) (форк-сабмодуль и метод), [087](#task-087) (третий cherry-pick), [083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083) (контракт `AuthKey`, гибрид перед X25519), [089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089) (сети, теряющие длинный ClientHello) |

**Touches:** `submodules/utls` (гитлинк → седьмой коммит форка), `common/tls/utls_client.go` (`// lx:`-ветка `case "chrome_155"` в `uTLSClientHelloID`), `common/tls/utls_firefox148_lx_test.go` (стражи `chrome` = 133, `chrome_155` = 155, гибрид у `chrome_155`), `go.mod` (комментарий блока `lx:begin utls-firefox148`; `replace` не менялся), `docs-lx/lx-release-runbook.{ru.,}md` §1.1, `docs-lx/protocols-transports.{ru.,}md` §5.2, `docs-lx/xray-protocols-explained.{ru.,}md`, `SPECS/README.md`, `SPECS/FEATURES/017-REALITY/FEATURE.md`.

### Why

`HelloChrome_Auto` в `metacubex/utls` v1.8.7 и в форке после 087 = `HelloChrome_133` — Chrome начала 2025 года. Текущий стабильный Chrome шлёт другой ClientHello: ML-DSA в `signature_algorithms` с отдельным GREASE и расширение `trust_anchors` (`0xca34`, draft-ietf-tls-trust-anchor-ids) со списком ID Chrome Root Store. По этим признакам отпечаток 133 отличим от живого браузера.

refraction-networking/utls 2026-10-06 добавил `HelloChrome_155` (коммит `6ebdceb`): ClientHello Chrome 155.0.8059.40 (macOS arm64) снят с живого браузера на чистом профиле, байты лежат в `testdata/chrome155_clienthello.hex`, тест сравнивает с ними сгенерированный пресет. Форк-сабмодуль и метод переноса уже есть (086/087).

### Решение владельца 2026-10-08: по умолчанию остаётся 133

refraction переключает на 155 `HelloChrome_Auto`. Мы так не делаем: `chrome` остаётся Chrome 133, Chrome 155 доступен только по имени `chrome_155`. Причины — два свойства пресета 155, которых нет у 133:

1. **ML-DSA в `signature_algorithms`, но без проверки.** Форк объявляет `MLDSA44/65/87`, а проверить такую подпись в CertificateVerify не может (нужен `crypto/mldsa`, Go 1.27). Сервер, который выберет ML-DSA, получит обрыв рукопожатия.
2. **`trust_anchors` меняет выбор цепочки на сервере.** Сервер с поддержкой расширения подбирает цепочку под перечисленные ID Chrome Root Store. Клиент же проверяет сертификат своими корнями (системными или `Config.RootCAs`), и если в них нет корня, под который сервер подобрал цепочку, проверка упадёт.

Обоих рисков нет у тех, кто `chrome_155` не выставил: дефолт не меняется ни для одного существующего конфига.

### Что переносим

| Коммит | Что делает |
|---|---|
| `6ebdceb` Add Chrome 155 fingerprint verified against a fresh browser capture (2026-10-06, Mingye Chen) | пресет `HelloChrome_155` в `u_parrots.go` (в refraction ещё и `HelloChrome_Auto = HelloChrome_155` — у нас откачено); `u_chrome155.go` — 28 ID Chrome Root Store; `u_trust_anchors.go` — `TrustAnchorsExtension` (+ JSON, Fingerprinter); `dicttls` — `mldsa44/65/87` и `trust_anchors`; GREASE: `ssl_grease_seed_count`, отдельный слот BoringSSL под GREASE в `signature_algorithms`; `testdata/chrome155_clienthello.{hex,md}` |

Чем `chrome_155` отличается от `chrome` на проводе:

- `signature_algorithms`: впереди GREASE (слот 7 сида BoringSSL), затем `MLDSA44`/`MLDSA65`/`MLDSA87` (`0x0904…0x0906`), затем прежний набор.
- `trust_anchors` (`0xca34`): 28 ID Chrome Root Store в лексикографическом порядке — снимок этой сборки браузера.
- key_share и supported_groups: `X25519MLKEM768` перед `X25519`, как у 133 — условие приёма REALITY на Xray ≥ v26.9.8 ([083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083)) выполнено.

### Наши три коммита в форке

`6ebdceb` применяется без конфликтов, но не собирается на базе форка, а его `HelloChrome_Auto` противоречит решению выше.

- **Перед cherry-pick: кодпоинты ML-DSA.** Константы `MLDSA44/65/87` в refraction пришли синком Go 1.27.1 (`f08c33d` «crypto/tls: add ML-DSA support»). Этот синк взять нельзя: форк стоит на metacubex (go 1.20 в `go.mod`, свой `internal/mlkem`), тулчейн ядра go1.26.8, `crypto/mldsa` в нём нет. Коммит переносит только кодпоинты в `common.go` и записи стрингера в `common_string.go` — один в один с refraction. Пресету этого достаточно: он только объявляет схемы.
- **После: тесты.** `TestChrome155MLDSAHandshake` импортирует `crypto/mldsa` и сертификаты-фикстуры из синка Go 1.27.1; `TestChrome155PresetOwnership` опирается на `ClientHelloSpec.clone` и клонирующий `ApplyPreset` из refraction `98f1bbc`, которого в форке нет; два новых тестовых файла импортируют путь модуля `github.com/refraction-networking/utls`. Коммит убирает два теста (с `// lx:`-пояснением в начале файла) и меняет путь импорта на `github.com/metacubex/utls`. Сверка с живым захватом (`TestChrome155CapturedClientHello`) и остальные тесты остаются. `TestChrome155PresetOwnership` ядру не нужен: `UClient(…, id)` строит спек заново на каждое соединение, `chrome155TrustAnchorIDs()` возвращает свежие срезы.
- **После: `HelloChrome_Auto` = 133.** `u_common.go` возвращает `HelloChrome_Auto = HelloChrome_133`, абзац README, добавленный cherry-pick'ом, говорит, что 155 включается явно; проверка `HelloChrome_Auto == HelloChrome_155` в `TestChrome155CapturedClientHello` перенацелена на сам `HelloChrome_155`.

### Требования

- **R1. Перенос.** В ветку `lx` форка поверх `59e89bb`: кодпоинты ML-DSA, `cherry-pick -x 6ebdceb`, тесты, `HelloChrome_Auto` = 133. Конфликты — в этот SPEC. Верификацию ML-DSA на стороне рукопожатия не переносить.
- **R2. Маппинг.** В `uTLSClientHelloID` (`common/tls/utls_client.go`) — `// lx:`-ветка `case "chrome_155": return utls.HelloChrome_155, nil`. `"chrome"`, `""` и `chrome_*` по-прежнему → `HelloChrome_Auto` = 133.
- **R3. Страж.** `common/tls/utls_firefox148_lx_test.go`: `"chrome"` и `""` = `HelloChrome_Auto` = `HelloChrome_133`; `"chrome_155"` = `HelloChrome_155`; `chrome_155` в проверке «гибрид перед X25519 по разу».
- **R4. CI.** Правок workflow нет (сабмодуль тот же, `submodules: recursive`).

### Критерии приёмки

1. Конфликты cherry-pick (или их отсутствие) записаны в SPEC. ✅
2. Форк: `go build ./...`, `go vet .`, `go test .` зелёные под go1.26.8; сгенерированный `HelloChrome_155` совпадает с захватом Chrome 155 (`TestChrome155CapturedClientHello`). ✅
3. Ядро: `make -f Makefile.lx lx-build` полным `LX_TAGS`, `go test -tags with_utls -ldflags=-checklinkname=0 ./common/tls/` зелёные; `sing-box check` принимает `fingerprint: "chrome_155"`. ✅
4. REALITY `fp=chrome_155` против Xray ≥ v26.9.8 и < v26.9.8 → 204 (стенд 086/087). ⏳ не прогонялось
5. Обычный TLS `fp=chrome_155` через Cloudflare → рукопожатие проходит. ⏳ не прогонялось
6. `chrome`, `firefox`, `safari` без изменений на проводе. ✅ страж

### Риски (только для `chrome_155`)

- **Сервер, выбравший ML-DSA для CertificateVerify, получит отказ** — прежней ошибкой неподдерживаемой подписи. Публичных ML-DSA-сертификатов сейчас нет; REALITY-сервер Xray подписывает Ed25519 — не затронут.
- **Цепочка под Root Store Chrome.** Неизвестное расширение сервер обязан игнорировать (RFC 8446 §4.2), но сервер, который `trust_anchors` знает, может отдать цепочку под корень из списка Chrome, которого нет в корнях клиента. REALITY не затронут: клиент проверяет подпись REALITY, а не цепочку сайта-прикрытия.
- **ClientHello длиннее на ~200 байт.** Замер в форке на `www.example.com` (50 сборок, разброс от длины GREASE ECH): Chrome 133 — 1720…1816 байт, Chrome 155 — 1918…2014; 190 байт даёт `trust_anchors`, 8 — четыре новые подписи. Для сетей, теряющих длинный первый пакет ([089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089), LxBox #142), это дополнительный вес; ручки прежние — `key_share: classical`, фрагментация ([088](../088-REALITY_FRAGMENT_BYPASS/SPEC.md)).
- **Список ID — снимок.** Root Store Chrome обновляется компонентом без смены версии браузера; пресет со временем разойдётся с живым Chrome по этому списку.

### Открытые вопросы

- **Приложения.** Имени `chrome_155` нет в наборе отпечатков LxBox (`kRealityHybridFingerprints`, §281) и в контракте лаунчера (D-119). Пока его туда не добавят, приложения не могут предложить `chrome_155`, а на узле из подписки с этим именем LxBox покажет предупреждение о негибридном отпечатке, хотя гибрид у пресета есть. **Решение владельца 2026-10-08: пока не делаем** — имя остаётся только для ручных конфигов ядра.
- **JSON-схема.** `chrome_155` добавлен в тег `enum` поля `Fingerprint` в `option/tls.go` (апстримный файл, одна строка под `// lx:`), `sing-box schema` выдаёт имя в перечислении. `docs/schema.json` не перегенерирован: это апстримный артефакт, его обновляет апстрим своим набором тегов.

### Реализация — 2026-10-08

#### Форк `Leadaxe/utls-lx`

Ветка `lx` = тег `v1.8.7` + семь коммитов:

| Коммит форка | Источник | Что |
|---|---|---|
| `9fd088e` | refraction `fc716b2` | Firefox 148 + reuse ключа (086) |
| `6b7f051` | refraction `ddebe39` | reuse через байт-маркеры (086) |
| `59e89bb` | refraction `aa6edf4` | Safari 26.3 (087) |
| `7ff1e9e` | наш | `crypto/tls: add ML-DSA signature scheme codepoints` |
| `c3e6746` | refraction `6ebdceb` | Chrome 155 |
| `e21488d` | наш | `test: drop ML-DSA handshake test (no crypto/mldsa before Go 1.27)` |
| `47b8493` | наш | `keep HelloChrome_Auto at Chrome 133` |

#### Критерий 1 — конфликты cherry-pick

**Конфликтов не было** (автослияние `README.md`, `u_common.go`, `u_conn.go`, `u_parrots.go`, `u_tls_extensions.go`). Без коммита с кодпоинтами не собирается библиотека (`undefined: MLDSA44/MLDSA65/MLDSA87` в `u_parrots.go`), без коммита с тестами — тестовый бинарь (`crypto/mldsa is not in std`, `spec.clone undefined`, путь модуля refraction).

#### Критерий 2 — проверка форка (go1.26.8)

- `go build ./...`, `go vet .` — ✅; `gofmt -l` по затронутым файлам пуст.
- `go test -run 'Chrome155|MLDSA|TrustAnchor|GREASE|Grease' .` — ✅, среди них `TestChrome155CapturedClientHello` (сверка с захватом: игнорируются только перестановка расширений, значения GREASE, эфемерные ключи и случайное содержимое GREASE ECH), `TestChrome155DefaultFingerprintRoundTrip`, `TestChrome155SignatureGREASESeed`, `TestMLDSASignatureSchemeJSON`, `TestTrustAnchorsExtension*`, `TestBoringGREASEPublicAPI`; `TestChrome133CapabilitiesPreserved` — ✅.
- `go test .` целиком — ✅.

#### Ядро

- `common/tls/utls_client.go`: одна `// lx: SPEC 118`-ветка `case "chrome_155"`.
- Стражи (`with_utls`): `TestLxChromeFingerprintStaysChrome133`, `TestLxChrome155FingerprintIsOptIn`; `TestLxRealityFingerprintsCarryHybridShareFirst` — `chrome`, `chrome_155`, `firefox`, `safari`.
- `go test -ldflags=-checklinkname=0 -tags with_utls ./common/tls/` — ✅.
- `make -f Makefile.lx lx-build` — ✅ (`sing-box version 1.14.2-lx.1`, локальная сборка без `LX_VERSION`, go1.26.8 darwin/arm64); `sing-box check` на VLESS+REALITY с `fingerprint: "chrome_155"` — ✅, с `chrome_999` — `unknown uTLS fingerprint: chrome_999`.
- linkname `badtls`/`ktls` не затронуты: экспортируемые символы, на которых они стоят, коммиты не меняют.

### Состояние у соседей (2026-10-08)

- **metacubex/utls:** ветка `v1.9.0-mod-meta` (без тега, 2026-09-30) уже несёт Firefox 148 и Safari 26.3, но `HelloChrome_Auto = HelloChrome_133` и ML-DSA нет.
- **sing-box апстрим:** и `stable`, и `testing` держат `metacubex/utls v1.8.7`.

### Цена сопровождения

- В `submodules/utls` ожидается **семь** коммитов поверх тега `v1.8.7` — сверка в [раннбуке §1.1](../../../docs-lx/lx-release-runbook.md).
- Бамп `metacubex/utls` в апстриме → ветка `lx` форка переезжает на новый тег со всеми семью коммитами. Если в новой базе появятся константы ML-DSA, коммит с кодпоинтами отпадает; если появится `crypto/mldsa`-верификация — и коммит с тестами. Если новая база сама переключит `HelloChrome_Auto`, коммит «Auto = 133» остаётся и решение пересматривается владельцем.

### Условие снятия

metacubex выпустит тег с `HelloChrome_155` (вместе с Firefox 148 + reuse и Safari 26.3, см. [087](#условие-снятия-2)), либо апстрим sing-box переедет на библиотеку, где они есть → убрать `replace` и сабмодуль; ветка `case "chrome_155"` останется рабочей, пока в библиотеке есть `HelloChrome_155`. Снятие форка до этого потребует убрать и эту ветку, и конфиги с `chrome_155` перестанут загружаться (`unknown uTLS fingerprint`).

---

<a id="task-087"></a>

## 087 — UTLS_SAFARI_26_3

Бывшая задача `SPECS/TASKS/087-UTLS_SAFARI_26_3`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | B (bug) — остаток границы [086](#task-086): REALITY с `fp=safari` не проходит на Xray ≥ v26.9.8, потому что `HelloSafari_Auto` в `metacubex/utls` v1.8.7 = `HelloSafari_16_0` без гибридного key share |
| Статус | C (complete) — критерии закрыты стендом на Mac 2026-09-16 (Xray v26.9.9: `fp=safari` 204 ×3, ядро lx.2 на том же стенде — `reality verification failed` ×3; v26.7.28/v26.7.11 и `chrome`/`firefox` без регрессии). Реализовано 2026-09-16: третий `cherry-pick -x` в форк [Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx) (`aa6edf4` «feat: add safari 26.3»), страж в `common/tls` расширен. Выпущено в `v1.14.1-lx.3`. LxBox v2.24.1 на пине lx.3 снял предупреждение и для `safari` (подробности — в 086). Остаток — как в 086: прогон AAR на AVD/устройстве — за владельцем |
| Ветка | `lx` |
| Связанные | предшествующая [086](#task-086) (форк-сабмодуль и метод), [083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083) (контракт `AuthKey`); issue [#22](https://github.com/Leadaxe/sing-box-lx/issues/22) (закрыт); полевой отчёт [singbox-launcher#124](https://github.com/Leadaxe/singbox-launcher/issues/124) |

**Touches:** `submodules/utls` (гитлинк → третий коммит форка), `go.mod` (комментарий блока `lx:begin utls-firefox148` — упомянут третий коммит; `replace` не менялся), `common/tls/utls_firefox148_lx_test.go` (страж расширен), `common/tls/utls_client.go` (маппинг `"safari"` не менялся — проверен тестом), реестр HOTFIXES, `SPECS/README.md`, `README.md`/`README.ru.md`, `docs-lx/lx-release-runbook.{ru.,}md` §1.1/§3, `SPECS/CONSTITUTION.md`, `docs-lx/lx-changelog.md`.

### Why

[086](#task-086) закрыла `fp=firefox`, но её граница («только Firefox 148») оставила в поле те же симптомы у `fp=safari`: сервер `XTLS/REALITY@8cdf7bf` требует key share `X25519MLKEM768` перед `X25519`, а в `metacubex/utls` v1.8.7 `HelloSafari_Auto = HelloSafari_16_0` — гибрида нет. Клиент получает `reality verification failed`, соединение молча уходит на камуфляжный сайт. Отпечаток приходит из подписки, пользователь его не меняет.

Приём уже отработан 086: форк-сабмодуль есть, метод переноса и сверки есть, цена — один cherry-pick.

### Что переносим — один коммит `refraction-networking/utls`

| Коммит | Что делает |
|---|---|
| `aa6edf4` feat: add safari 26.3 (2026-02-28, Mingye Chen) | `u_common.go`: `HelloSafari_Auto = HelloSafari_26_3`, новый `HelloSafari_26_3 = ClientHelloID{helloSafari, "26.3", nil, nil}`; `u_parrots.go`: +110 строк — сам пресет |

В ленте refraction `aa6edf4` идёт **сразу за** `ddebe39` (вторым коммитом 086) — промежуточных коммитов нет, переносить ленту целиком = перенести один этот коммит. Reuse ключа (механика `fc716b2`/`ddebe39`) пресет Safari 26.3 не использует: гибридная и классическая записи key share несут разные ключи, как у chrome.

### Требования

- **R1. Перенос.** `cherry-pick -x aa6edf4` в ветку `lx` форка поверх `6b7f051`. Конфликты и их разрешение — в этот SPEC. Собственных правок библиотеки по-прежнему не заводить.
- **R2. Маппинг.** Наш `"safari"` смотрит в `HelloSafari_Auto` (`common/tls/utls_client.go`). После переноса проверить, что алиас переключился на 26.3, иначе — явно.
- **R3. Страж.** Расширить `common/tls/utls_firefox148_lx_test.go`: `"safari"` = Safari 26.3, и `safari` — в проверке «гибрид перед X25519 по разу». Тест должен падать, если `replace` съедет на голый metacubex.
- **R4. CI.** Правок workflow нет (как в 086: все `lx-*.yml` чекаутят `submodules: recursive`).

### Критерии приёмки

1. Конфликты cherry-pick (или их отсутствие) записаны в SPEC. ✅ (Реализация → форк)
2. `make -f Makefile.lx lx-build` полным `LX_TAGS`; `go test ./...` с `-ldflags "-checklinkname=0"`; оба AAR зелёные. ✅ сборка и тесты локально; кросс-сборка android/arm64 и AAR — CI `lx-release` (linkname не затронуты: пресет декларативный, как в 086)
3. ClientHello `fp=safari`: `X25519MLKEM768` стоит перед `X25519`, по одному разу в key_share и в supported_groups. Структура приветствия совпадает с тем же пресетом из refraction. ✅ (Реализация → сравнение с refraction + страж)
4. REALITY `fp=safari` против Xray ≥ v26.9.8 → 204; против Xray < v26.9.8 → 204. ✅ стенд 2026-09-16
5. `fp=chrome` и `fp=firefox` без регрессии ([083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083), [086](#task-086)). ✅ тот же стенд

### Границы

- Только `safari`. **Решение владельца 2026-09-16:** `edge`, `ios`, `android`, `360`, `qq` остаются как есть — подмену отпечатка делают приложения (LxBox §281, лаунчер), ядро их не трогает. Основание: пресетов с гибридным шаром для этих имён нет **ни у metacubex, ни у refraction** — новейшие там Edge 106, iOS 14, 360 11.0, QQ 11.1, Android 11 OkHttp, все без гибрида. Xray-core сидит на тех же пресетах refraction, поэтому по этим четырём именам мы с Xray в равном положении: у него они тоже не проходят. Гибридный шар в refraction есть только у Chrome 131/133 (+115_PQ_PSK), Firefox 148 и Safari 26.3 — все три у нас закрыты (083, 086, 087).
- В форке — только три коммита refraction, собственных lx-правок библиотеки нет.
- Серверная сторона REALITY (`RealityServer` в форке) не трогается.
- Ядро по-прежнему не подменяет отпечаток ([083 §5](../083-REALITY_KEY_SHARE/HISTORY.md#5-границы)).

### Реализация — 2026-09-16

#### Форк `Leadaxe/utls-lx`

- Третий `cherry-pick -x` поверх `6b7f051`: `aa6edf4b11af82e110eea845bb2983d30138d651` → `59e89bb121d8cc7a0a1c87a930864122b5685d00`.
- Ветка `lx` теперь = тег `v1.8.7` + ровно три коммита: `9fd088e` (`fc716b2`), `6b7f051` (`ddebe39`), `59e89bb` (`aa6edf4`).
- Проверка форка: `go build ./...`, `go vet .`, `go test ./...` — зелёные под go1.26.8.
- В ядре: гитлинк `submodules/utls` → `59e89bb`; `replace` и `.gitmodules` не менялись, комментарий блока `lx:begin utls-firefox148` в `go.mod` дополнен третьим коммитом.

#### Критерий 1 — конфликты cherry-pick

**Конфликтов не было.** `aa6edf4` трогает `u_common.go` (алиас + `ClientHelloID`) и `u_parrots.go` (тело пресета) — в обоих случаях добавление, а не правка общих регионов; ожидавшаяся зона 086 (генерация key share в `ApplyPreset`) этим коммитом не затрагивается, потому что пресет Safari 26.3 механику reuse не использует.

#### Критерий 3 — пресет и сравнение с refraction

Метод — тот же, что в [086](#критерий-3--clienthello-firefox-148-против-refraction): scratch-модуль вне ядра (в `go.mod` ядра refraction не добавлялся) с двумя импортами — `github.com/metacubex/utls` (→ форк через `replace`) и `github.com/refraction-networking/utls`; у обоих `UClient(…, HelloSafari_26_3)` + `BuildHandshakeState()` с детерминированным `Config.Rand`, затем разбор **сырого** ClientHello по байтам.

Результат: `HelloSafari_Auto` = 26.3 у обоих (R2 закрыт — `"safari"` в `utls_client.go` менять не пришлось); 15 расширений одного типа в одном порядке; структурная форма идентична. Заодно повторно подтверждено, что Firefox 148 не изменился.

| Поле | Значение |
|---|---|
| cipher_suites | GREASE, `1302 1303 1301 c02c c02b cca9 c030 c02f cca8 c00a c009 c014 c013 009d 009c 0035 002f c008 c012 000a` |
| расширения по порядку | GREASE, sni, extended_master_secret, renegotiation_info, supported_groups, ec_point_formats, alpn (`h2`, `http/1.1`), status_request, signature_algorithms, sct, key_share, psk_key_exchange_modes, supported_versions (GREASE, `1.3`, `1.2`), compress_certificate (zlib), GREASE |
| supported_groups | GREASE, `X25519MLKEM768`, `X25519`, P-256, P-384, P-521 |
| key_share | GREASE: 1 байт, `X25519MLKEM768`: 1216, `X25519`: 32 — гибрид **перед** X25519, каждый по разу |

ECH GREASE в этом пресете нет (в отличие от Firefox 148) — различий по сырым байтам между форком и refraction не осталось вовсе.

#### Страж в ядре — `common/tls/utls_firefox148_lx_test.go` (`with_utls`)

- Новый `TestLxSafariFingerprintIsSafari26_3` — `"safari"` → `HelloSafari_Auto` == `HelloSafari_26_3`, версия `"26.3"` (на голом metacubex упадёт: там `Auto = 16_0`).
- `TestLxRealityFingerprintsCarryHybridShareFirst` — в список добавлен `safari`: `X25519MLKEM768` перед `X25519` и ровно по одному разу в key_share и в supported_groups, длины записей 1216/32.
- Все 5 тестов файла зелёные (`go test -tags with_utls -ldflags "-checklinkname=0" ./common/tls/`).

#### Критерий 2 — сборка и тесты ядра

- `make -f Makefile.lx lx-build` полным `LX_TAGS` — ✅.
- `go test ./...` под `LX_TAGS` с `-ldflags "-checklinkname=0"` — ✅.
- Кросс-сборка android/arm64 и оба AAR — прогон CI `lx-release` на теге. linkname `badtls`/`ktls` этим коммитом не затронуты: как и в 086, перенос декларативный (пресет + алиас), экспортов библиотека не меняет.

#### Критерии 4 и 5 — стенд (Mac, 2026-09-16)

Как в [083 §2](../083-REALITY_KEY_SHARE/HISTORY.md#2-доказательство) и [086](#критерии-4-и-5--стенд-mac-2026-09-16-1): Xray-сервер на loopback (`127.0.0.1:14443`, VLESS + REALITY, `xtls-rprx-vision`), `dest`/`serverNames` = `www.apple.com`, `mixed`-inbound, `curl` ×3 на `http://www.gstatic.com/generate_204` на отпечаток. Ядро «до» = `v1.14.1-lx.2` (форк на `6b7f051`, без Safari 26.3).

| Ядро | Xray | chrome | firefox | safari |
|---|---|---|---|---|
| **lx.3** (utls-lx `59e89bb`) | **v26.9.9** | 204 ×3 | 204 ×3 | **204 ×3** |
| lx.2 (utls-lx `6b7f051`) | v26.9.9 | — | — | ✗ ×3 `reality verification failed` |
| lx.3 | v26.7.28 | 204 ×3 | 204 ×3 | 204 ×3 |
| lx.3 | v26.7.11 | — | — | 204 ×3 |

- Лог Xray v26.9.9 «после» для `safari`, каждое соединение: `hs.c.ClientVer: [26 3 27]`, `hs.c.conn == conn: true` — сервер посчитал `AuthKey` по тому же ключу, что и мы (контракт 083 держится, критерий 4 ✅).
- «До»: `forwarded SNI: www.apple.com`, затем `processed invalid connection … authentication failed or validation criteria not met` — та же отсечка, что в 083 §2 и 086.
- `chrome` и `firefox` — 204 на всех проверенных версиях Xray, регрессии нет (критерий 5 ✅).

#### CI

Правок workflow нет (R4) — все `actions/checkout` в `lx-*.yml` уже с `submodules: recursive`, сверено в 086; сабмодуль тот же, новых гитлинков не появилось.

### Цена сопровождения

- В `submodules/utls` теперь ожидается **три** коммита поверх тега `v1.8.7` (`fc716b2`, `ddebe39`, `aa6edf4`), а не два — сверка в [раннбуке §1.1](../../../docs-lx/lx-release-runbook.ru.md).
- Бамп `metacubex/utls` в апстриме sing-box → ветка `lx` форка переезжает на новый тег с сохранением всех трёх коммитов.
- metacubex внешние PR не принимает — синк только своими силами.

### Условие снятия

metacubex выпустит тег с Firefox 148 + reuse **и** Safari 26.3, либо апстрим sing-box переедет на библиотеку, где они есть → убрать `replace` и сабмодуль; `"safari"` и `"firefox"` уже смотрят в соответствующие `*_Auto`.

⚠️ Связь с приложениями — [086, «Условие снятия»](#условие-снятия-3): набор без предупреждения в LxBox v2.24.1 включает `safari`, поэтому потеря гибрида у этого имени в ядре требует сузить набор в LxBox и контракте лаунчера в той же поставке.

---

<a id="task-086"></a>

## 086 — UTLS_FORK_FIREFOX148

Бывшая задача `SPECS/TASKS/086-UTLS_FORK_FIREFOX148`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | B (bug) — граница фикса [083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083): REALITY с `fp=firefox` не проходит на Xray ≥ v26.9.8, потому что в `metacubex/utls` нет пресета Firefox с гибридным key share |
| Статус | C (complete) — все пять критериев закрыты 2026-09-16 (dry run релизной матрицы: оба AAR зелёные; полевой прогон на узле репортёра singbox-launcher#124 через лаунчер — `fp=firefox` 204 на Xray ≥ 26.9.8, на v1.14.1-lx.1 тот же узел падал; выпущено в v1.14.1-lx.2). LxBox подхватил в v2.24.1 (2026-09-16, пин `v1.14.1-lx.3`): Java-поверхность AAR та же, что у lx.39, предупреждение `reality_fp_not_chrome` снято для `firefox` и `safari` контрактом, синхронизированным с лаунчером. Остаток — прогон AAR на AVD/устройстве против стенда Xray — за владельцем. Реализовано 2026-09-16: форк [Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx) (`v1.8.7` + `fc716b2` + `ddebe39`, единственный конфликт — блок import), сабмодуль + `replace`, страж-тесты в `common/tls`. Критерии 1, 3, 4, 5 закрыты стендом на Mac (Xray v26.9.9: `fp=firefox` 204, ядро до фикса — `reality verification failed`; v26.7.28/v26.7.11 и `chrome` без регрессии); критерий 2 — локально (сборка полным `LX_TAGS`, `go test ./...`, кросс-сборка android/arm64 с linkname), оба AAR — CI после push суперпроекта. Push и полевой прогон — за владельцем (стоп-точки в «Передаче реализации») |
| Ветка | `lx` |
| Связанные | предшествующая [083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083) (§5a — почему без форка не обойтись); продолжение [087](#task-087) (`safari` тем же приёмом); issue [#22](https://github.com/Leadaxe/sing-box-lx/issues/22); полевой отчёт [singbox-launcher#124](https://github.com/Leadaxe/singbox-launcher/issues/124); прецедент форк-сабмодуля — [048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.md) |

**Touches:** `go.mod` (`replace`, блок `lx:begin utls-firefox148`) + `go.sum` (сняты строки заменённого модуля), `.gitmodules` (`submodules/utls`), `common/tls/utls_client.go` (маппинг `"firefox"` не менялся — проверен тестом), новый `common/tls/utls_firefox148_lx_test.go` (страж), реестр HOTFIXES, `SPECS/README.md`, `README.md`/`README.ru.md` (таблица сабмодулей), `docs-lx/lx-release-runbook.{ru.,}md` §1.1/§3 (четвёртый сабмодуль), `SPECS/CONSTITUTION.md`, `SPECS/IMPLEMENTATION_PROMPT.md`, `docs-lx/lx-changelog.md`.

### Why

[083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083) вернула гибридную долю `X25519MLKEM768` в ClientHello, но гибрид есть только в chrome-пресетах `metacubex/utls` v1.8.7. У `HelloFirefox_Auto = HelloFirefox_120` его нет, поэтому узлы с `fp=firefox` в подписке провайдера (пользователь его не меняет) на Xray ≥ v26.9.8 отдают `reality verification failed`. Ждать и просить бесполезно: у metacubex на `master` Firefox 148 нет, issues отключены, из внешних PR не влит ни один — разбор в [083 §5a](../083-REALITY_KEY_SHARE/HISTORY.md#5a-граница-фикса-не-chrome-отпечатки-исследование-2026-09-16).

### Что переносим — ровно два коммита `refraction-networking/utls`

| Коммит | Что делает |
|---|---|
| `fc716b2` feat: add ff 148 spec and impl keyshare reuse | пресет `HelloFirefox_148` + переиспользование одного классического X25519-ключа в гибридной и классической записях key share |
| `ddebe39` fix: dont add unexported field | переделка той же механики через час: поле `KeyShare.hybridClassicalReuseWith` удалено, признак reuse — байт-маркер в `KeyShare.Data` (`keyShareHybridReuseMarker` / `keyShareClassicalReuseMarker`) |

⚠️ **Только вместе.** Один `fc716b2` — это реализация, от которой апстрим сам отказался. Других коммитов, трогающих Firefox 148 или reuse, в ленте после `fc716b2` нет (`git log -S` по `HelloFirefox_148`, `ReuseMarker`, `ReuseHybridAndClassicalKeyShares`). `6d6e1c6` (ML-KEM в supported groups) меняет только имена в `dicttls/supported_groups.go` — не нужен.

**Почему не в нашем слое.** Reuse — это логика генерации ключей внутри `ApplyPreset` библиотеки. Спека с маркерами, собранная в нашем коде, на metacubex без этой логики ушла бы с однобайтовыми `Data` вместо ключей. Без reuse отпечаток не совпадёт с настоящим Firefox 148, а мимикрия — весь смысл `fp=firefox`.

### Требования

- **R1. Форк сабмодулем.** `metacubex/utls` → `Leadaxe/utls-lx` (по аналогии с `gvisor-lx`, `sing-tun-lx`), ветка `lx` от тега `v1.8.7` (= текущий пин ядра и апстрима), сабмодуль `submodules/utls`, `replace github.com/metacubex/utls => ./submodules/utls`. Путь модуля не меняется — `//go:linkname github.com/metacubex/utls.…` в `common/badtls` и `common/ktls` продолжают резолвиться.
- **R2. Перенос.** Cherry-pick `fc716b2` + `ddebe39` через расхождение веток (с апреля 2025, 34 коммита). Каждый конфликт и его разрешение — в этот SPEC.
- **R3. Маппинг.** На `master` refraction `HelloFirefox_Auto = HelloFirefox_148`; наш `"firefox"` уже смотрит в `HelloFirefox_Auto` (`common/tls/utls_client.go`). После переноса проверить, что алиас переключён, иначе — явно.
- **R4. CI.** Правок workflow нет: все `lx-*.yml` уже чекаутят `submodules: recursive`. Проверить прогоном, что `libbox` и `libbox-legacy` собираются.

### Критерии приёмки

1. Список конфликтов cherry-pick и их разрешение записаны в SPEC. ✅ (Реализация → критерий 1)
2. `make -f Makefile.lx lx-build` полным `LX_TAGS`; `go test ./...` с `-ldflags "-checklinkname=0"`; оба AAR — зелёные (linkname в `badtls`/`ktls` резолвятся). ✅ сборка, тесты и кросс-сборка android/arm64 локально; оба AAR — ✅ dry run `lx-release` [run 35089037951](https://github.com/Leadaxe/sing-box-lx/actions/runs/35089037951) (11 сборочных джоб зелёные, все на go1.26.8)
3. ClientHello `fp=firefox`: `X25519MLKEM768` стоит перед `X25519`, классическая часть гибрида и отдельная запись `X25519` — один ключ. Структура приветствия совпадает с тем же пресетом из refraction. ✅ (Реализация → критерий 3 + страж-тесты)
4. REALITY `fp=firefox` против Xray ≥ v26.9.8 → 204; против Xray < v26.9.8 → 204. ⚠️ dest стенда — `swdist.apple.com` или `www.cloudflare.com`, **не** `www.microsoft.com` (серверная ловушка, [комментарий в #22](https://github.com/Leadaxe/sing-box-lx/issues/22#issuecomment-5694711194)). ✅ стенд 2026-09-16 (Реализация → критерии 4 и 5)
5. `fp=chrome` без регрессии ([083](../083-REALITY_KEY_SHARE/HISTORY.md#task-083)). ✅ (тот же стенд)

### Границы

- Только Firefox 148. Остальные имена (`safari`, `ios`, `android`, `edge`, `360`, `qq`, `random`) — отдельное решение (#22, план п.3) → решено 2026-09-16: `safari` — [087](#task-087) (тот же форк, третий cherry-pick); `edge`/`ios`/`android`/`360`/`qq` по решению владельца остаются как есть — пресетов с гибридом для них нет ни у metacubex, ни у refraction (у Xray-core та же граница), подмена на уровне приложений.
- В форке — только эти два коммита, собственных lx-правок библиотеки нет.
- Серверная сторона REALITY (`RealityServer` в форке) не трогается; SagerNet/sing-box#4290 не чиним.
- Ядро по-прежнему не подменяет отпечаток ([083 §5](../083-REALITY_KEY_SHARE/HISTORY.md#5-границы)).

### Передача реализации

**Источники (полные хеши).**
- База форка: `metacubex/utls` тег `v1.8.7` = `f7d52c22f3a8d2f510ad1470f75cb6c3fe26aa37`.
- Переносимые коммиты `refraction-networking/utls`: `fc716b2d1316dbf12aa46f66916061098d6664e4`, затем `ddebe3904b4d7c7f2c6c89181b349f0bb7bd1d00`.

**Ожидаемая зона конфликтов** — генерация key share в `u_parrots.go` (`ApplyPreset`) и `KeyShare`/`KeySharePrivateKeys` в `u_public.go`. Коммит metacubex `800edd4` намеренно генерирует для гибрида **отдельный** ECDHE-ключ (его сообщение само оговаривает: «this will have to change when we support more browsers with different ways of handling this»), а `fc716b2`/`ddebe39` добавляют опциональный reuse ровно там. Поведение существующих пресетов (Chrome — раздельные ключи) не меняется; reuse включается только маркерами Firefox 148.

**Контракт с 083, который нельзя сломать.** `common/tls/reality_client.go` считает `AuthKey` по `KeySharePrivateKeys.Ecdhe`, а при `nil` — по `MlkemEcdhe`. Под reuse оба поля должны остаться заполненными (одним и тем же ключом), иначе `AuthKey` разойдётся с сервером. Нужен тест на Firefox 148.

**CI.** Все `lx-*.yml` чекаутят `submodules: recursive` — новый сабмодуль подхватится без правок workflow; только проверить прогоном.

**Метод для критерия 3.** В тесте форка после `BuildHandshakeState` сравнить: порядок расширений, группы key share (`X25519MLKEM768` перед `X25519`), совпадение X25519-хвоста гибрида с классической записью. Эталон refraction собирать в отдельном scratch-модуле — в `go.mod` ядра `refraction-networking/utls` не добавлять.

**Стенд для критерия 4** — как в [083 §2](../083-REALITY_KEY_SHARE/HISTORY.md#2-доказательство) (Xray на loopback, v26.9.9 и v26.7.28), dest не `www.microsoft.com`.

**Только с явного «да» владельца.**
- Создание репозитория `Leadaxe/utls-lx` на GitHub и первый push.
- Порядок push: сабмодуль → суперпроект (иначе «not our ref» во всех джобах).
- Тег/релиз не резать; другие отпечатки не трогать; полевой прогон — за владельцем.

### Реализация — 2026-09-16

#### Форк `Leadaxe/utls-lx`

- Самостоятельный репозиторий (не GitHub-fork — как `gvisor-lx`/`sing-tun-lx`), ветка `lx`
  (default) от тега `v1.8.7` = `f7d52c22f3a8d2f510ad1470f75cb6c3fe26aa37`; тег `v1.8.7` запушен
  вместе с веткой, чтобы база сверялась с remote (`git describe` → `v1.8.7-2-g6b7f051`). История
  metacubex взята целиком — клон 9.9 МБ, снапшот как у gvisor не нужен.
- Коммиты поверх базы: `9fd088e` = `cherry-pick -x fc716b2`, `6b7f051` = `cherry-pick -x ddebe39`.
  Собственных правок библиотеки нет; апстримный workflow `go.yml` metacubex не трогался.
- `go.mod` форка не менялся: metacubex держит `go 1.20`, refraction — `go 1.24`, но перенесённый код
  ничего новее 1.20 не использует (`crypto/ecdh` есть с 1.20; ML-KEM — через metacubex-овский
  `internal/mlkem`, см. конфликт ниже). Сборка под go1.26.8 идёт с языковой версией модуля 1.20 —
  проверено.
- Проверка форка: `go build ./...`, `go vet .`, `go test ./...` — весь набор metacubex плюс
  перенесённый `u_parrots_test.go` (`TestParrotFingerprintsReuseHybridClassicalKeyShare`,
  `TestHybridClassicalKeySharesAreIndependentByDefault`) — зелёные под go1.26.8.
- Подключение в ядре: сабмодуль `submodules/utls` (`.gitmodules`: `branch = lx`), `replace
  github.com/metacubex/utls => ./submodules/utls` (блок `lx:begin utls-firefox148` в `go.mod`);
  `go list -m github.com/metacubex/utls` → `v1.8.7 => ./submodules/utls`. Из `go.sum` сняты две
  строки `metacubex/utls v1.8.7` (h1 и /go.mod) — ровно то, что предлагает `go mod tidy -diff`;
  для директорийного `replace` хеш не проверяется, у `sing-tun`/`gvisor` таких строк тоже нет.
  (`tidy -diff` попутно показывает давно лишние строки `sagernet/wireguard-go v0.0.6` — чужой
  хвост, здесь не трогался.)

#### Критерий 1 — конфликты cherry-pick

| Коммит | Конфликт | Разрешение |
|---|---|---|
| `fc716b2` | один, `u_parrots.go`, блок `import`: refraction добавляет `"crypto/ecdh"` рядом со своим `"crypto/mlkem"`, а у metacubex `crypto/mlkem` нет — ML-KEM живёт в `github.com/metacubex/utls/internal/mlkem` (совместимость с go1.20; `crypto/mlkem` появился в Go 1.24) | оставлен metacubex-овский `internal/mlkem`, добавлен только `"crypto/ecdh"`; API совпадает (`mlkem.SeedSize`, `NewDecapsulationKey768`, `EncapsulationKey().Bytes()`), тело коммита легло без правок |
| `ddebe39` | нет | — |

Ожидавшийся конфликт в зоне генерации key share **не случился**: регион `case *KeyShareExtension`
в `ApplyPreset` у metacubex `v1.8.7` и у refraction на `fc716b2^` текстуально идентичен (сверено
`diff`), структуры `KeyShare` и `KeySharePrivateKeys` — тоже; `800edd4` (раздельный ECDHE-ключ
для гибрида) лежит в обеих ветках после точки расхождения (`9dd2a0b`, 2025-04-20). Дельта форка
= дельта двух коммитов refraction + одна строка импорта.

#### Критерий 3 — ClientHello Firefox 148 против refraction

Метод — по разделу «Передача реализации»: scratch-модуль вне ядра (в `go.mod` ядра refraction не
добавлялся) с двумя импортами — `github.com/metacubex/utls` (→ форк через `replace`) и
`github.com/refraction-networking/utls` на пине Xray `v1.8.3-0.20260301010127-aa6edf4b11af`
(потомок `ddebe39`). У обоих `UClient(…, HelloFirefox_148)` + `BuildHandshakeState()` с
детерминированным `Config.Rand`, затем разбор **сырого** ClientHello по байтам, без библиотечных
типов: версия, длины random/session_id, cipher suites, compression, порядок и содержимое
расширений (для key_share — группы и длины записей).

Результат: `HelloFirefox_Auto` = `148` у обоих (R3 закрыт — `"firefox"` в `utls_client.go`
менять не пришлось); 15 расширений одного типа в одном порядке; форма приветствия идентична:

| Поле | Значение (одинаково у форка и refraction) |
|---|---|
| cipher_suites | `1301 1303 1302 c02b c02f cca9 cca8 c02c c030 c00a c009 c013 c014 009c 009d 002f 0035` |
| расширения по порядку | sni, extended_master_secret, renegotiation_info, supported_groups, ec_point_formats, alpn (`h2`, `http/1.1`), status_request, delegated_credentials (`0403 0503 0603 0203`), sct, key_share, supported_versions (`0304 0303`), signature_algorithms (`0403 0503 0603 0804 0805 0806 0401 0501 0601 0203 0201`), record_size_limit (`0x4001`), compress_certificate (zlib, brotli, zstd), ECH GREASE (281 байт, payload 239) |
| supported_groups | `X25519MLKEM768 (11ec), X25519 (001d), P-256, P-384, P-521, ffdhe2048, ffdhe3072` |
| key_share | `X25519MLKEM768: 1216 байт, X25519: 32, P-256: 65` — гибрид **перед** X25519, каждый по разу |
| reuse | последние 32 байта гибридной записи == запись `X25519` (проверено на обеих библиотеках) |

Единственное различие сырых байтов — AEAD в ECH GREASE (`0x0001`/`0x0003`): обе библиотеки
выбирают его монетой из одного набора кандидатов (`AES-128-GCM`, `ChaCha20-Poly1305`; за 40
приветствий — lx 9/31, refraction 17/23). Это случайность внутри одного пресета, не структура.

#### Страж в ядре — `common/tls/utls_firefox148_lx_test.go` (`with_utls`)

- `TestLxFirefoxFingerprintIsFirefox148` — `"firefox"` → `HelloFirefox_Auto` == `HelloFirefox_148`
  (R3; на голом metacubex упадёт: там `Auto = 120`).
- `TestLxRealityFingerprintsCarryHybridShareFirst` — для `chrome` и `firefox`: `X25519MLKEM768`
  перед `X25519` и ровно по одному разу в key_share и в supported_groups, длины записей 1216/32.
  Это же автоматизирует проверку из [083 §6](../083-REALITY_KEY_SHARE/HISTORY.md#6-условие-снятия)
  («`HelloChrome_Auto` несёт гибрид перед X25519») — теперь она падает в CI, а не в поле.
- `TestLxFirefox148ReusesClassicalKeyAcrossShares` — X25519-хвост гибрида == запись `X25519`;
  `KeySharePrivateKeys.Ecdhe` и `.MlkemEcdhe` оба не nil и **один и тот же** объект
  (`require.Same`), публичный ключ `Ecdhe` == записи `X25519` — контракт `AuthKey` из 083
  (`Ecdhe`, при nil — `MlkemEcdhe`) под reuse держится: сервер возьмёт чистый X25519, мы считаем
  по тому же ключу.

Три теста зелёные (`go test -tags with_utls -ldflags "-checklinkname=0" ./common/tls/`).

#### Критерий 2 — сборка и тесты ядра

- `make -f Makefile.lx lx-build` полным `LX_TAGS` (go1.26.8, darwin/amd64) — ✅, версия
  `1.14.1-lx.1`.
- `go test ./...` под `LX_TAGS` с `-ldflags "-checklinkname=0"` — ✅ 39 пакетов ok. В первом прогоне три
  пакета упали по таймингам при load average ≈35 (параллельная сборка + сторонняя нагрузка на Mac):
  `common/tls` — пять Apple-платформенных `TestAppleClient*` (`context deadline exceeded`), `dns` —
  `TestDNSEvaluateParallelFallback`/`TestDNSLogicalRace` («436ms is not less than 350ms»),
  `dns/transport/group` — `TestTargetBudgetLeavesRoomForRescue`/`TestTraceElectionFanned`. Повтор
  тех же тестов на разгруженной машине — все три пакета ok; к utls отношения не имеют.
- linkname `badtls`/`ktls` на android — ✅ кросс-сборка `GOOS=android GOARCH=arm64 CGO_ENABLED=0 go
  build ./cmd/sing-box` с тегами AAR (`cmd/internal/build_libbox/main.go`, без `with_naive_outbound`:
  cronet без cgo не собирается, к linkname это не относится) и `-ldflags "-checklinkname=0"` —
  слинковалась (ELF aarch64 для android). Это проверка резолва linkname под android-таргет, не
  замена AAR: сам gomobile-билд — в CI.
- Оба AAR — ✅ dry run `lx-release` (run 35089037951, 2026-09-16): `build android (libbox.aar)` зелёная вместе с остальными десятью сборочными джобами (darwin ×2 cgo naive, windows ×3 incl. Win7/386, linux mips, musl ×4), все на go1.26.8, публикация пропущена.

#### Полевой прогон (лаунчер, 2026-09-16)

Агент singbox-launcher собрал ядро из `lx` (`submodules/utls` = `6b7f051`, `LX_VERSION=1.14.1-lx.2-local`, штатный `LX_TAGS`) и прогнал реальный узел репортёра [singbox-launcher#124](https://github.com/Leadaxe/singbox-launcher/issues/124) (`ger10.nekosocks.com:443`, vless+reality+vision, `fp` из подписки): на релизном `1.14.1-lx.1` — `firefox` → `reality verification failed`, `chrome` → 204; на `lx.2-local` — `firefox` 204 ×3 и `api.ipify.org` 200, `chrome` 204 ×3, в логе ни одного `reality verification failed` ([комментарий в #124](https://github.com/Leadaxe/singbox-launcher/issues/124#issuecomment-5696611981)). Мобильная сторона — LxBox v2.24.1 (2026-09-16) на пине `v1.14.1-lx.3`: AAR получен `scripts/fetch-libbox.sh` (SHA256 сошёлся), javap-diff `PlatformInterface`/`CommandClient`/`Libbox` против lx.39 пуст, версия в `libbox.so` — `1.14.1-lx.3`. Предупреждение §281 (`reality_fp_not_chrome`) снято не односторонне, а контрактом, синхронизированным с лаунчером (корпус LxBox проходит без локальных отступлений): без предупреждения — набор `kRealityHybridFingerprints` = семейство chrome + `firefox` + `safari`; `edge`/`ios`/`android`/`360`/`qq` остаются под предупреждением ([087, «Границы»](#границы)); D-119 — явный отпечаток из подписки уходит в конфиг как есть — не менялся. Набор нормативен только для ядра ≥ lx.3: на апстримном `metacubex/utls` у `firefox` и `safari` гибрида нет. Прогон AAR на AVD против стенда Xray не делался — за владельцем.

#### Критерии 4 и 5 — стенд (Mac, 2026-09-16)

Как в [083 §2](../083-REALITY_KEY_SHARE/HISTORY.md#2-доказательство): Xray-сервер на loopback
(`127.0.0.1:14443`, VLESS + REALITY, `xtls-rprx-vision`, `show: true`), `dest`/`serverNames` =
`www.apple.com` — тот же стенд, что закрыл 083, чтобы «до/после» сравнивались один в один, — плюс
контрольный прогон с `www.cloudflare.com` (один из двух dest, названных в критерии 4). Ядро «после» =
эта ветка (`sing-box-086`, darwin/amd64, полный `LX_TAGS`); ядро «до» = сборка со стенда 083 (фильтр
083 снят, utls — стоковый metacubex v1.8.7). `mixed`-inbound, `curl -x socks5h://…
http://www.gstatic.com/generate_204` ×3 на отпечаток. Пробник ждёт открытия портов, а не спит
фиксированные паузы: первый прогон под load average ≈35 от параллельного `go test ./...` дал `000`
по всем клеткам, включая базовые из 083, — стенд, не ядро.

| Ядро | Xray | chrome | firefox |
|---|---|---|---|
| **после (086)** | **v26.9.9** | 204 204 204 | **204 204 204** |
| до (083, стоковый utls) | v26.9.9 | 204 204 204 | ✗ ✗ ✗ `reality verification failed` |
| после (086) | v26.7.28 | 204 204 204 | 204 204 204 |
| после (086) | v26.7.11 | 204 204 204 | 204 204 204 |
| до (083) | v26.7.28 | — | 204 204 204 |
| после (086), dest `www.cloudflare.com` | v26.9.9 | 204 204 204 | 204 204 204 |

- Лог Xray v26.9.9 «после», каждое соединение: `hs.c.AuthKey[:16]: […]`, `hs.c.ClientVer: [26 3 27]`,
  `hs.c.conn == conn: true`, затем `accepted tcp:www.gstatic.com:80` — сервер посчитал `AuthKey` по
  тому же ключу, что и мы: reuse не разошёлся с контрактом 083 (критерий 4 ✅).
- «До» с `fp=firefox`: `forwarded SNI: www.apple.com` без `AuthKey`, затем `processed invalid
  connection … authentication failed or validation criteria not met` — та же отсечка, что в 083 §2,
  теперь только у стокового utls.
- Строка `processed invalid connection … failed to read client hello` в начале каждого лога Xray —
  это проверка открытого порта пробником (`nc -z`), не клиент.
- `fp=chrome` — 204 на всех трёх версиях Xray, регрессии 083 нет (критерий 5 ✅).

#### CI

Правок workflow нет (R4): все `actions/checkout` в `lx-*.yml` уже с `submodules: recursive`
(сверено по каждому чекауту, включая `lx-rebase.yml` с явным `git submodule update --init
--recursive`). Единственный чекаут без сабмодулей — job публикации релиза в `lx-release.yml`,
который Go не собирает.

### Цена сопровождения

- Четвёртый форк-сабмодуль: дрейф сабмодулей разбирается **до** мержа ядра ([раннбук §1](../../../docs-lx/lx-release-runbook.ru.md)), иначе ядро зелёное, а AAR сломан.
- Бамп `metacubex/utls` в апстриме sing-box → ветка `lx` форка переезжает на новый тег metacubex с сохранением перенесённых коммитов — с [087](#task-087) их три (`fc716b2`, `ddebe39`, `aa6edf4`).
- metacubex внешние PR не принимает — синк только своими силами.

### Условие снятия

metacubex выпустит тег с Firefox 148 и reuse, либо апстрим sing-box переедет на библиотеку, где он есть → убрать `replace` и сабмодуль; `"firefox"` уже смотрит в `HelloFirefox_Auto`. ⚠️ С [087](#task-087) форк несёт три коммита: снимать его можно только когда в библиотеке есть и Safari 26.3, иначе снятие вернёт баг `fp=safari`.

⚠️ Снятие касается и приложений. С LxBox v2.24.1 `firefox` и `safari` не получают предупреждение `reality_fp_not_chrome` (набор `kRealityHybridFingerprints`, нормативен для ядра ≥ lx.3; контракт общий с лаунчером). Любая правка ядра, после которой эти имена теряют гибридный key share, — снятие форка раньше, чем гибрид появится в библиотеке, откат перенесённых коммитов, — требует в той же поставке сузить набор в LxBox и в контракте лаунчера.
