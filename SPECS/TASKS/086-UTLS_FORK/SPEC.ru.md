# SPEC: 086 — UTLS_FORK

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [REALITY](../../FEATURES/017-REALITY/FEATURE.ru.md) · [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | Постоянная задача области: форк-сабмодуль `submodules/utls` ([Leadaxe/utls-lx](https://github.com/Leadaxe/utls-lx)), пресеты `tls.utls.fingerprint`, uTLS-обёртки ядра. Каждый бамп форка и каждый новый пресет — правка этого SPEC.md и запись в [HISTORY.md](HISTORY.md) |
| Статус | O (open) — живая. Всё собранное в релизах: Firefox 148 и Safari 26.3 — с `v1.14.1-lx.2`/`lx.3`, `chrome_155` — с `v1.14.2-lx.13`, освобождение состояния и согласованный `randomized` — с `v1.14.3-lx.15`, форк на `metacubex/utls v1.9.0-alpha.1` — с `v1.14.4-lx.35`. Стендом Xray проверены `chrome`, `firefox`, `safari`; `chrome_155`, `randomized` и долгое соединение после освобождения состояния стендом не проверялись, AAR против стенда на устройстве не гонялся |
| Build-tag | своего нет: всё внутри `with_utls`, как весь `common/tls/utls_*`; форк подключён `replace` в `go.mod` |
| Связано | [FEATURE 017](../../FEATURES/017-REALITY/FEATURE.ru.md); [083 REALITY_KEY_SHARE](../083-REALITY_KEY_SHARE/SPEC.ru.md) (гибридный шар, `AuthKey`, `key_share`); [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.ru.md) (фрагментация REALITY); [051](../051-UPSTREAM_MERGES/SPEC.ru.md) (сабмодули на синке); [048](../048-GVISOR_HANDSHAKE_NIL_CRASH/SPEC.ru.md) (прецедент форк-сабмодуля); [009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md) (QUIC-маскировка AWG на пресетах utls); [раннбук §1.1](../../../docs-lx/lx-release-runbook.ru.md); реестр [FEATURE 004](../../FEATURES/004-HOTFIXES/FEATURE.ru.md) |
| Собрана из | [086](HISTORY.md#task-086) (2026-09, форк и Firefox 148), [087](HISTORY.md#task-087) (2026-09, Safari 26.3), [118](HISTORY.md#task-118) (2026-10, Chrome 155), [122](HISTORY.md#task-122) (2026-10, освобождение состояния рукопожатия), [123](HISTORY.md#task-123) (2026-10, согласованный `randomized`) |

Задача описывает форк utls и отпечатки uTLS в ядре; новые правки этой области идут сюда же. Новое поведение вносится правкой SPEC.md и записью в HISTORY.md, а не новым номером (решение владельца 2026-12-08).

## 1. Что делает ядро сейчас

REALITY-сервер Xray ≥ v26.9.8 принимает только ClientHello с гибридным шаром `X25519MLKEM768` перед `X25519` ([083](../083-REALITY_KEY_SHARE/SPEC.ru.md)). Шар несёт пресет utls, ядро отпечаток не подменяет. Поэтому область держит три вещи:

1. **Форк utls** с тем, чего нет в `metacubex/utls`, но нужно ядру: пресет Chrome 155 и метод освобождения состояния рукопожатия.
2. **Сопоставление имён `fingerprint` пресетам**, включая `random` и `randomized`, которые всегда несут гибрид.
3. **Обёртку uTLS-соединения**, которая отдаёт первое рукопожатие апстримной обёртке, а после TLS 1.3-рукопожатия отпускает ClientHello, ключи key share и объекты расширений: −18…−25 КБ на живое соединение ([122 §2, отчёт](HISTORY.md#task-122-implementation-report)).

## 2. Форк utls сейчас

| | Значение |
|---|---|
| Репозиторий | `Leadaxe/utls-lx` — самостоятельный репозиторий, не GitHub-fork (как `gvisor-lx`, `sing-tun-lx`); remotes в checkout — `origin`, `metacubex`, `refraction` |
| Ветка | `lx` (по умолчанию; в `.gitmodules` — `branch = lx`). Форс-пушей нет, старые гитлинки достижимы |
| Гитлинк | `5b1d579` (2026-11-14) — перенос на новую базу, коммит с двумя родителями: старая линия (`ad69b19` = `v1.8.7` + восемь коммитов) и перенесённая; дерево = перенесённая |
| База | `metacubex/utls v1.9.0-alpha.1` — `require` в `go.mod` ядра, совпадает с пином апстрима sing-box |
| Подключение | `replace github.com/metacubex/utls => ./submodules/utls`, блок `lx:begin utls-firefox148` в `go.mod`. Путь модуля прежний: `//go:linkname` в `common/badtls` и `common/ktls` резолвятся, REALITY-сервер апстрима — из того же модуля |

Поверх тега пять коммитов, все про Chrome 155 и освобождение состояния:

| Коммит | Источник | Что | Запись |
|---|---|---|---|
| `162c1cd` | наш, подмножество refraction `f08c33d` | только кодпоинты `MLDSA44/65/87` и стрингер; проверки подписи ML-DSA нет (нужен `crypto/mldsa`, Go 1.27) | [118](HISTORY.md#task-118) |
| `e4b1808` | `cherry-pick -x` refraction `6ebdceb` | пресет `HelloChrome_155`, `TrustAnchorsExtension` (`0xca34`), 28 ID Chrome Root Store, GREASE в `signature_algorithms`, захват `testdata/chrome155_clienthello.hex` | [118](HISTORY.md#task-118) |
| `8a87f04` | наш | убраны `TestChrome155MLDSAHandshake` и `TestChrome155PresetOwnership`, пути импорта тестов — на `metacubex/utls` | [118](HISTORY.md#task-118) |
| `5878f85` | наш | `HelloChrome_Auto` остаётся `HelloChrome_133` | [118](HISTORY.md#task-118) |
| `cf9f705` | наш, новый файл `u_conn_release_lx.go` + тест | `(*UConn).ReleaseHandshakeState()` | [122](HISTORY.md#task-122) |

Firefox 148 с общим X25519-ключом (refraction `fc716b2` + `ddebe39`, [086](HISTORY.md#task-086)) и Safari 26.3 (refraction `aa6edf4`, [087](HISTORY.md#task-087)) с `v1.9.0-alpha.1` приходят из самого metacubex; наши cherry-pick'и остались только в истории старой линии. `git diff --stat v1.9.0-alpha.1 HEAD` в форке — 19 файлов: Chrome 155, ML-DSA-кодпоинты, `trust_anchors`, `u_common.go`, `u_conn_release_lx*.go` и их тесты.

## 3. Пресеты `fingerprint`

Сопоставление — `uTLSClientHelloID` в `common/tls/utls_client.go`. Неизвестное имя — ошибка загрузки `unknown uTLS fingerprint: <имя>`. Имена Xray `randomizednoalpn` и `hello*` не принимаются ([123 §6](HISTORY.md#task-123)).

| `fingerprint` | Пресет | Шары `key_share` | Откуда | REALITY к Xray ≥ v26.9.8 |
|---|---|---|---|---|
| `chrome`, `""`, `chrome_psk`, `chrome_psk_shuffle`, `chrome_padding_psk_shuffle`, `chrome_pq`, `chrome_pq_psk` | `HelloChrome_Auto` = `HelloChrome_133` | GREASE, `X25519MLKEM768`, `X25519` | metacubex; `Auto` = 133 держит коммит форка | ходит |
| `chrome_155` | `HelloChrome_155` | как у 133; плюс ML-DSA в `signature_algorithms` и `trust_anchors`, ClientHello на ~200 байт длиннее ([118](HISTORY.md#task-118)) | форк | по стражу; стендом не проверялся |
| `firefox` | `HelloFirefox_Auto` = `HelloFirefox_148` | `X25519MLKEM768`, `X25519` (один ключ в обеих записях), P-256; GREASE ECH | metacubex | ходит ([086](HISTORY.md#task-086)) |
| `safari` | `HelloSafari_Auto` = `HelloSafari_26_3` | GREASE, `X25519MLKEM768`, `X25519` | metacubex | ходит ([087](HISTORY.md#task-087)) |
| `edge`, `ios`, `360`, `qq`, `android` | `*_Auto`; `android` — `HelloAndroid_11_OkHttp` | только классические | metacubex | отвергается |
| `random` | один из `chrome`, `firefox`, `safari`, раз на процесс | как у выпавшего | ядро | ходит |
| `randomized` | `HelloRandomizedALPN`, seed раз на процесс; веса: TLS 1.3, P-256 не первым, гибрид в группах и шарах всегда | `X25519MLKEM768`, `X25519`, P-256; ALPN всегда | ядро, `utls_randomized_lx.go` | по стражу; стендом не проверялся ([123](HISTORY.md#task-123)) |

`chrome_155` есть в теге `enum` поля `Fingerprint` (`option/tls.go`, строка под `// lx:`); `docs/schema.json` не перегенерирован — это артефакт апстрима.

## 4. Швы в ядре

- `common/tls/utls_client.go` — три `// lx:`-строки области: `case "chrome_155"` ([118](HISTORY.md#task-118)); `lxRandomFingerprints()` последней строкой `init` ([123](HISTORY.md#task-123)); `Client` возвращает `newLXUTLSConn(…)` вместо апстримного `utlsALPNWrapper` ([122](HISTORY.md#task-122)). Остальные `// lx:` в файле — других задач ([060](../060-TLS_FRAGMENT_AUTO_ON_DETOUR/SPEC.ru.md), [088](../088-REALITY_FRAGMENT_BYPASS/SPEC.ru.md), [156](../156-RECORD_FRAGMENT_EXPLICIT_FALSE/SPEC.ru.md)).
- `common/tls/reality_client.go` — `releaseHandshakeState(uConn)` после проверки `verified` ([122](HISTORY.md#task-122)).
- `common/tls/utls_randomized_lx.go` — пул `random` и сборка `randomized`.
- `common/tls/utls_release_lx.go` — `lxUTLSConn`, `releaseHandshakeState`.
- `go.mod` — `replace` и комментарий о составе форка.

## 5. Правила и гарантии

- **Ядро отпечаток не подменяет.** Что в `fingerprint`, то и уходит; гибрид — свойство пресета ([083](../083-REALITY_KEY_SHARE/SPEC.ru.md)).
- **`chrome` = Chrome 133, Chrome 155 — только по имени `chrome_155`** (решение владельца 2026-10-08). У 155 два риска, которых нет у 133: ML-DSA объявлен, но проверить такую подпись форк не может; сервер, знающий `trust_anchors`, может отдать цепочку под корень Chrome, которого нет у клиента ([118, «Решение владельца»](HISTORY.md#task-118)).
- **Гибрид перед `X25519`, по одному разу** в `key_share` и `supported_groups` у `chrome`, `chrome_155`, `firefox`, `safari`, у всего пула `random` и у `randomized` на любом seed.
- **`AuthKey` REALITY** считается по `KeySharePrivateKeys.Ecdhe`, при `nil` — по `MlkemEcdhe`. У Firefox 148 это один и тот же объект, поэтому reuse ключа с контрактом [083](../083-REALITY_KEY_SHARE/SPEC.ru.md) не расходится ([086, критерий 4](HISTORY.md#task-086)).
- **`random` и `randomized` выбираются раз на процесс**, поэтому в них нет вариантов без гибрида и без ALPN: иначе узел REALITY + gRPC/XHTTP не работает до рестарта ([123 §1–§2](HISTORY.md#task-123)). Остальные поля `randomized` (шифры, подписи, порядок расширений, ALPS, padding) случайны, как в апстриме.
- **Первое рукопожатие целиком делает апстримная `utlsALPNWrapper`** — `lxUTLSConn` вызывает её под мьютексом и своей логики рукопожатия не держит. Поэтому до uTLS-соединения доходит всё, что апстрим правит в обёртке: подмена ALPN, фильтр ALPS (в ALPS остаются только протоколы из ALPN, без них расширение не шлётся) и перевод отказа ECH в ошибку `crypto/tls`, по которой дозвон повторяет рукопожатие с конфигом от сервера. После успеха `lxUTLSConn` забирает у апстримной обёртки список протоколов: повторный вызов идёт в fast path `isHandshakeComplete` без пересборки. После ошибки список остаётся, повтор пересобирает ClientHello, как в апстриме. Без `NextProtos` уходят ALPN и ALPS пресета ([122 §3.1](HISTORY.md#task-122), [правка 2026-12-08](HISTORY.md#wrapper-2026-12-08)).
- **Освобождение состояния — только после успешного TLS 1.3-рукопожатия.** Ядро обнуляет `HandshakeState.Hello`, `ServerHello`, `State13`, `Extensions`; метод форка — `clientHelloSpec`, `echCtx`, `ech`. Ядро вызывает метод через проверку интерфейса, без форка остаётся только часть ядра. На TLS 1.2 состояние остаётся: браузерные пресеты сами включают ренегоциацию через `renegotiation_info`. При ошибке рукопожатия состояние не трогается, REALITY уходит в fallback с целым `UConn` ([122 §5 R1, R1a](HISTORY.md#task-122)).
- **Известное ограничение:** неявное рукопожатие из `UConn.Read`/`Write` идёт мимо `lxUTLSConn`, без подмены ALPN (как в апстриме) и без освобождения. Вызывающих в дереве нет ([122 §3.1](HISTORY.md#task-122)).
- **Приложения держат набор синхронно с ядром.** LxBox (`kRealityHybridFingerprints`) и контракт лаунчера молчат на семействе `chrome`, `firefox`, `safari` и предупреждают на остальных. Потеря гибрида любым из этих имён в ядре требует сузить набор в приложениях той же поставкой ([086, «Условие снятия»](HISTORY.md#task-086)).

## 6. Границы

- Только клиент: `RealityServer` в форке не трогаем.
- Гибридных пресетов для `edge`, `ios`, `android`, `360`, `qq` нет ни у metacubex, ни у refraction; ядро их не сочиняет, подмену делают приложения (решение владельца 2026-09-16, [087, «Границы»](HISTORY.md#task-087)).
- Проверка подписи ML-DSA не переносится до Go 1.27.
- `chrome_155` в LxBox и контракт лаунчера не добавляется (решение владельца 2026-10-08): имя только для ручных конфигов ядра.
- Правки в форке — только то, что требует перенесённый пресет, и новые файлы `*_lx.go`; поведение, которое можно задать публичным API utls (веса `randomized`), меняется в ядре ([123 §2](HISTORY.md#task-123)).
- metacubex внешних PR не принимает, синк форка только своими силами.

## 7. Стражи и тесты

**Ядро**, `go test -tags with_utls -ldflags=-checklinkname=0 ./common/tls/` (тесты [122](../086-UTLS_FORK/HISTORY.md#task-122) — ещё и под `-race`):

| Файл | Тесты | Что держит |
|---|---|---|
| `utls_firefox148_lx_test.go` | `TestLxChromeFingerprintStaysChrome133`, `TestLxChrome155FingerprintIsOptIn`, `TestLxFirefoxFingerprintIsFirefox148`, `TestLxSafariFingerprintIsSafari26_3` | имя → пресет |
| | `TestLxRealityFingerprintsCarryHybridShareFirst` | гибрид перед `X25519` по разу, длины 1216/32: `chrome`, `chrome_155`, `firefox`, `safari` |
| | `TestLxFirefox148ReusesClassicalKeyAcrossShares` | X25519-хвост гибрида = запись `X25519`, `Ecdhe` и `MlkemEcdhe` — один объект |
| `utls_randomized_lx_test.go` | `TestLxRandomizedAlwaysHybridAndALPN` (500 семян), `TestLxRandomizedSeedDeterministic`, `TestLxRandomPoolCarriesHybrid` | `randomized` и пул `random` |
| `utls_release_lx_test.go` | `TestLxUTLSReleaseAfterHandshake`, `…ConcurrentHandshake`, `…FailedHandshakeKeepsState`, `…KeepsTLS12`, `TestLxRealityReleaseAfterHandshake` | ALPN на проводе, освобождение, повторный и конкурентный `HandshakeContext`, ошибка, TLS 1.2, REALITY end-to-end |
| `utls_alps_lx_test.go` | `TestLxUTLSALPSFollowsALPNOnWire`, `TestLxUTLSECHRejectionCarriesRetryConfigs` | ALPN и ALPS в байтах ClientHello, который ушёл в сокет (Chrome и Chrome 120, свой список и пресет); отказ ECH от сервера `crypto/tls` с другим ключом приходит как `tls.ECHRejectionError` с его списком конфигов |
| `reality_client_lx_test.go` | `TestLxRealityKeyShareDefaultKeepsHybrid`, `…ClassicalStripsHybrid` | `key_share` и на `random`/`randomized` |

Без форка `common/tls` под `with_utls` не собирается: `HelloChrome_155` в metacubex нет. Эта ошибка сборки и служит стражем `replace`; проверки Firefox 148 и Safari 26.3 с `v1.9.0-alpha.1` проходят и на голом metacubex.

**Форк**, `go test .` в `submodules/utls`: `TestChrome155CapturedClientHello` (сверка с живым захватом Chrome 155), `TestChrome155DefaultFingerprintRoundTrip`, `TestChrome155SignatureGREASESeed`, `TestChrome133CapabilitiesPreserved`, `TestTrustAnchorsExtension*`, `TestBoringGREASEPublicAPI`, `TestMLDSASignatureSchemeJSON`, `TestReleaseHandshakeState`, `TestReleaseHandshakeStateRenegotiation`.

**Соседи на тех же пресетах:** `transport/wireguard/quic_clienthello_utls_awg_test.go` (`with_awg,with_utls`) — `TestQUICInitialBrowserFingerprint`, `TestQUICInitialCaptureParity`. На бампе до `v1.9.0-alpha.1` они поймали, что `SetTransportParameters` стирал параметры пресета в QUIC-маскировке AWG (changelog `v1.14.4-lx.35`).

**Стенд** ([086, критерии 4–5](HISTORY.md#task-086), [087](HISTORY.md#task-087)): Xray на loopback `127.0.0.1:14443`, VLESS + REALITY + `xtls-rprx-vision`, dest `www.apple.com` или `www.cloudflare.com` (не `www.microsoft.com`), Xray v26.9.9 / v26.7.28 / v26.7.11, `curl` на `generate_204` ×3 на отпечаток. 2026-09-16: `chrome`, `firefox`, `safari` — 204 везде; ядро до фикса — `reality verification failed`. Полевой прогон — узел из singbox-launcher#124 через лаунчер.

## 8. Как вести бамп форка

Бамп нужен, когда апстрим sing-box поднимает `metacubex/utls` в `go.mod`, или когда нужен новый пресет. Встречный бамп пина на мерже ядра вслепую не принимается: сабмодули разбираются до мержа ([раннбук §1, §1.1](../../../docs-lx/lx-release-runbook.ru.md)).

1. **Дрейф.** `merge-base --is-ancestor <тег> HEAD` и `diff --stat <тег> HEAD` в форке — в дельте только файлы §2. `git log <тег>..HEAD` не годится: metacubex пересобирает историю между тегами (`v1.9.0-alpha.1` не потомок `v1.8.7`), сравниваются деревья.
2. **Перенос (re-graft).** Боковая ветка от нового тега; `cherry-pick -x` коммитов §2. Отпадает то, что тег уже несёт: кодпоинты ML-DSA, если они есть в базе; коммит с тестами, если появилась проверка ML-DSA; cherry-pick Chrome 155, если в базе есть `HelloChrome_155`. Если база сама переключила `HelloChrome_Auto` на 155, коммит «Auto = 133» остаётся, а решение выносится владельцу. Затем коммит на `lx` с двумя родителями (старый `lx` и боковая ветка) и деревом боковой. Без форс-пуша; push форка — до push суперпроекта.
3. **Форк:** `go build ./...`, `go vet .`, `go test .` на Go из `go.version`.
4. **Ядро:** гитлинк; `require` = новый тег; комментарий блока `lx:begin utls-firefox148`, раннбук §1.1 и FEATURE 017 «Особенности сопровождения» — под новый состав коммитов. `go list -m github.com/metacubex/utls` → `./submodules/utls`. Тесты §7: `common/tls` и `transport/wireguard` с `with_awg,with_utls`. `make -f Makefile.lx lx-build` полным `LX_TAGS` (linkname `badtls`/`ktls`, `-checklinkname=0`); AAR — dry run `lx-release` в CI.
5. **Апстримные обёртки.** Сверить `init` в `utls_client.go` с нашим `lxRandomFingerprints`: это копия апстримной логики, и правку апстрима нужно перенести в неё. `utlsALPNWrapper.HandshakeContext` копии у нас больше не имеет — `lxUTLSConn` вызывает её саму; проверить, что она по-прежнему пересобирает ClientHello только при непустом списке протоколов, иначе повторный вызов после освобождения упадёт.
6. **Провод.** Если тег меняет пресеты `chrome`, `firefox` или `safari`, сравнить сырой ClientHello с тем же пресетом refraction в scratch-модуле вне ядра (метод [086, критерий 3](HISTORY.md#task-086)); при изменении шаров — стенд Xray по §7.
7. **Приложения.** Если имя из набора LxBox и лаунчера теряет гибрид, набор сужается той же поставкой (§5).

**Запись в HISTORY.md** — сверху, под оглавлением. Бамп: якорь `<a id="bump-YYYY-MM-DD"></a>`, заголовок `## YYYY-MM-DD — metacubex/utls <старый тег> → <новый тег>`. Новый пресет или другая правка области: якорь `<a id="change-YYYY-MM-DD"></a>`, заголовок `## YYYY-MM-DD — <что>`. Строка в таблице-оглавлении — тоже сверху. В записи бампа: старый и новый гитлинк; какие коммиты перенесены и какие отпали, с причиной; конфликты cherry-pick и их разрешение; что изменилось на проводе по пресетам; проверки шагов 3–6 и стенд, если был. Тем же коммитом правятся §2 и §3 этого SPEC.md.

## 9. Условие снятия

- **Форк:** metacubex выпускает тег с `HelloChrome_155`, или апстрим sing-box переезжает на библиотеку с ним → `replace` и сабмодуль убрать; `case "chrome_155"` продолжит работать. Освобождение состояния при этом теряет только часть форка (~2,9 КиБ на соединение), ядро без метода работает через проверку интерфейса ([122 §4](HISTORY.md#task-122)). Снять форк раньше — значит убрать `chrome_155`, и конфиги с ним перестанут загружаться.
- **`utls_randomized_lx.go`:** апстрим с синка 2026-11-14 сам держит пул `chrome`/`firefox`/`safari` и веса «гибрид всегда»; наша дельта — только `HelloRandomizedALPN` вместо `HelloRandomized`. Когда апстрим перейдёт на ALPN-вариант, lx-файл и строку в `init` удалить, стражи [123](../086-UTLS_FORK/HISTORY.md#task-123) оставить.

## 10. Открыто

1. **Устаревший комментарий в `utls_randomized_lx.go`:** он описывает апстримный `init` до синка 2026-11-14 (пул с `edge`/`ios`, три независимых случайных выбора). Апстрим отличается от нас только `HelloRandomized` против `HelloRandomizedALPN`, перевыбор пула в `lxRandomFingerprints` дублирует апстрим.
2. **Страж в раннбуке не отвечает новой базе:** раннбук §3 называет `TestLxFirefox…` признаком съехавшего `replace` для `utls`, но с `v1.9.0-alpha.1` Firefox 148 несёт сам metacubex, и без нашего форка этот тест зелёный. Съехавший `replace` ловит пресет `chrome_155`: без форка он не собирается.
3. **Переноса 2026-11-14 нет в HISTORY.md:** он описан только в changelog `v1.14.4-lx.35` и раннбуке §1.1. Решить, добавлять ли запись задним числом.
4. **Стенды не прогонялись:** `chrome_155` против Xray ≥ и < v26.9.8 и обычный TLS через Cloudflare ([118](HISTORY.md#task-118)); `randomized` × VLESS-TCP-REALITY и gRPC-REALITY, 10 перезапусков ядра ([123 §4](HISTORY.md#task-123)); соединение дольше минуты после освобождения состояния ([122 §6](HISTORY.md#task-122)); AAR на устройстве против стенда Xray.
5. **Правка обёртки на живом прокси-узле не проверена.** Рабочего узла с отпечатком uTLS поверх обычного TLS для сравнения не нашлось; на своём сервере и на рукопожатиях с публичными серверами lx.51 ведёт себя как lx.50 ([правка 2026-12-08](HISTORY.md#wrapper-2026-12-08)).
6. **Повтор ECH на живом сервере не проверен.** При отказе ECH библиотека uTLS сверяет сертификат с именем узла, а не с публичным именем конфига ECH ([правка 2026-12-08](HISTORY.md#wrapper-2026-12-08)); сервер с сертификатом только на публичное имя даст ошибку сертификата вместо повтора. Чинить это — правка форка, решение владельца.
