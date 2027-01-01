# SPEC: 217 — CERTIFICATE_SHA256_114

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [UPSTREAM_SYNC](../../FEATURES/005-UPSTREAM_SYNC/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — временный перенос поля апстрима 1.15 в линию 1.14 |
| Статус | I (implemented) — в ветке `lx-cert-sha256`, не выпущено ([HISTORY.md](HISTORY.md)) |
| Build tag | нет: без поля в конфиге ничего не меняется, кроме двух текстов ошибок (ниже) |
| Апстрим | [`da47aa9483`](https://github.com/SagerNet/sing-box/commit/da47aa9483) «Add full certificate SHA-256 pinning for TLS», 2026-09-22 |

## Проблема

Панели отдают в Xray JSON поле `pinnedPeerCertSha256` для серверов XHTTP и hysteria2 с самоподписанным сертификатом. В sing-box та же проверка — `tls.certificate_sha256`, и она есть только начиная с 1.15. На 1.14 конфиг с этим полем не загружается, а лаунчер по умолчанию стоит на 1.14.

## Правило

1. `tls.certificate_sha256` у outbound — строка или список: SHA-256 сертификата сервера в DER, в base64.
2. Если хеш предъявленного сертификата совпал с одним из значений, сервер принят: цепочка, имя и срок не проверяются.
3. Если не совпал ни один, соединение падает: `unrecognized peer certificate: sha256 …, public key sha256 …`. В тексте — значения, которые у сервера на самом деле. XHTTP по h3 её в журнал не пишет: ошибки QUIC там читаются как обычное закрытие ([SPEC 104](../104-XHTTP_HTTP_VERSION_PARITY/SPEC.ru.md)), и так с любой ошибкой сертификата.
4. Вместе с `certificate_public_key_sha256` достаточно совпадения любого из них.
5. Вместе с `certificate` или `certificate_path` — ошибка загрузки: `certificate_sha256 or certificate_public_key_sha256 is conflict with certificate or certificate_path`.

Имя, формат, поведение и тексты те же, что в 1.15. Тексты пунктов 3 и 5 теперь действуют и для одного `certificate_public_key_sha256`, как в 1.15.

## Где действует

| Где | 1.14 | 1.15 |
|---|---|---|
| TLS-клиент Go и uTLS: trojan, vless, vmess, XHTTP h2 и остальное поверх TCP | проверяется | проверяется |
| QUIC: hysteria2, tuic, XHTTP h3 и остальное | проверяется | проверяется |
| `engine: "apple"` и `"windows"`, HTTP-движок Apple | ошибка загрузки | проверяется |
| `naive` | ошибка загрузки | ошибка загрузки |
| `masque` | ошибка загрузки | такого outbound нет |
| REALITY | игнорируется: сервер опознаётся по ключу REALITY | так же |

Ошибки загрузки — решение этой задачи: отпечаток, который ядро не проверяет, не должен выглядеть работающим. `naive` так же отказывает на `certificate_public_key_sha256`, на обеих линиях: сертификат там проверяет сетевой стек Chromium, и ни один из двух отпечатков до него не доходит. Движки не перенесены: это ещё шесть апстримных файлов, два из них на Objective-C.

Серверное `client_certificate_sha256` не перенесено.

## Почему проходит по CONSTITUTION §3.1

- **(а1)** Нужно лаунчеру: подписки с `pinnedPeerCertSha256`.
- **(а2)** Апстрим даёт поле в 1.15, а не в `stable`. Перенос временный, условие снятия ниже.
- **(а3)** Тронуто пять апстримных файлов, все — вставками с пометкой `// lx: SPEC 217`: `option/tls.go` (1 строка), `common/tls/std_client.go` (3), `common/tls/utls_client.go` (3), `common/tls/system_client.go` (3), `protocol/naive/outbound.go` (6). Сама функция — в нашем файле `common/tls/pinned_certificate_lx.go`.

**Условие снятия:** в `upstream/stable` появилась `VerifyPinnedCertificate`, то есть база перешла на 1.15. Взять апстримную версию первых четырёх файлов и `common/tls/pinned_certificate_test.go`, удалить `pinned_certificate_lx.go`: пока он не удалён, сборка останавливается на двойном определении. Тогда же решить, что делать со строкой в `naive`.

## Тесты

- `common/tls/pinned_certificate_test.go` — клиентская половина апстримного файла.
- `common/tls/pinned_certificate_lx_test.go` — оба клиента: строка и список из JSON, чужое имя, просроченный сертификат, неверный отпечаток, без отпечатка; ошибки загрузки.
- `lx-test/initerr/naive_certificate_sha256_lx_test.go`, `protocol/masque/certificate_sha256_lx_test.go` — ошибки загрузки этих outbound.

Все идут в `lx-ci`. Прогоны с живыми серверами — в [HISTORY.md](HISTORY.md).
