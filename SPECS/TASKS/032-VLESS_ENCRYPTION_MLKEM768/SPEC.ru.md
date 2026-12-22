# SPEC: 032 — VLESS_ENCRYPTION_MLKEM768

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [VLESS_ENCRYPTION](../../FEATURES/012-VLESS_ENCRYPTION/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — VLESS Encryption (`mlkem768x25519plus`), клиент |
| Статус | D (done) — реализовано и device-verified |
| Ветка | `lx` |
| Build-tag | без нового (ядро VLESS собирается всегда) |
| Связанные | [SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.ru.md) · [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md) · [SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md) |

## Оглавление

- [1. Проблема](#1-проблема)
- [2. Архитектура](#2-архитектура)
- [3. Зона касания upstream](#3-зона-касания-upstream)
- [4. Критерии приёмки](#4-критерии-приёмки)
- [5. Объём](#5-объём)
- [6. Открытые вопросы — закрыты](#6-открытые-вопросы--закрыты)
- [7. Не в scope](#7-не-в-scope)
- [8. Источники](#8-источники)

## 1. Проблема

Без этой фичи ядро отвергает конфиг с полем `encryption` VLESS-аутбаунда:

```json
{ "type": "vless", "uuid": "…", "flow": "xtls-rprx-vision",
  "encryption": "mlkem768x25519plus.native.0rtt.<base64>",
  "tls": { "enabled": true, "reality": { "enabled": true, "public_key": "…" } } }
```

До реализации поддержки не было на трёх слоях:

| Слой | Файл | Что есть | Чего нет |
|------|------|----------|----------|
| Схема конфига | `option/vless.go` | `uuid`, `flow`, `network`, tls, `multiplex`, `transport`, `packet_encoding` | поля `encryption` — декодер строгий, конфиг отвергается до старта |
| Клиент VLESS | `protocol/vless/outbound.go:89` | `vless.NewClient(uuid, flow, logger)` | параметра под слой шифрования |
| Протокол | `sing-vmess` (внешний, `go.mod:58`) | `Request` = `version(0)+uuid+addons+cmd+addr` | самого слоя: ни handshake, ни AEAD-обёртки |

**Следствие для пользователя:** такие конфиги не поднимаются в клиентах на
ванильном sing-box (Karing в том числе), приложение здесь ни при чём.
Совместимы Xray-core (референс) и mihomo. Апстрим слой не реализовал: запрос
[SagerNet/sing-box#4179](https://github.com/SagerNet/sing-box/issues/4179) удалён,
публичного обязательства нет. Обход на сервере — отдельный inbound с
`"decryption": "none"`.

Слой живёт внутри VLESS, под транспортом и независимо от TLS. REALITY — другой
механизм, `encryption` с ним комбинируется; PQ-фичи самого REALITY вынесены в §7
и в scope не входят.

Цель — принимать `encryption`-конфиги наравне с Xray/mihomo.

## 2. Архитектура

### 2.1 Формат строки и парсер — `protocol/vless/lx_encryption.go`

```
mlkem768x25519plus.<appearance>.<0rtt|1rtt>[.<padding>][.<delay>].<ключ>[.<ключ>…]
```

| Сегмент | Значения | Смысл |
|---------|----------|-------|
| handshake | `mlkem768x25519plus` (единственный) | должен совпасть с сервером |
| appearance | `native` \| `xorpub` \| `random` | вид на проводе: AEAD-заголовки как TLSv1.3 / XOR по публичным ключам / полностью случайный (XOR-ятся только 5-байтные заголовки) |
| rtt | `0rtt` \| `1rtt` | переиспользование тикета или всегда полный handshake |
| padding, delay | `100-111-1111.75-0-111.50-0-3333` | блоки `вероятность-от-до`; действуют в полном handshake — в обоих режимах, при `0rtt` когда нет живого тикета |
| ключ | base64 | публичный параметр сервера (`xray x25519` или `xray mlkem768`) |

Разбор — `parseClientEncryption` в `protocol/vless/lx_encryption.go`; пусто или `none` → слой выключен.
Ошибка парса — это ошибка конфига на `check`/старте с указанием сегмента: fail-fast по
образцу [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md), а не падение в рантайме.

Источник формата — текущая дока Project X. Текст PR устарел: после мержа формат
менялся (padding переведён в `probability-from-to` в v25.8.31).

### 2.2 Handshake — обёртка `net.Conn` между транспортом и `vless.Client`

Пять сообщений; `unitedKey` комбинирует `pfsKey` (forward-secret, ML-KEM-768 +
X25519) и `nfsKey` (из конфигурационного пароля):

1. **Client Hello** — длина под `nfsKey`, PFS-публичный ключ, паддинг
2. **Server Hello** — PFS-ключ под `nfsKey`, тикет под `unitedKey`
3. **Ticket Hello** — длина/тикет под `nfsKey`, внутренний VLESS под `unitedKey`
4. **Server Random** — 16 случайных байт + внутренний VLESS под `unitedKey`
5. **0-RTT** — шаги 1–2 пропускаются по кэшированному тикету

Точка врезки — `protocol/vless/outbound.go`: обёртка ставится над транспортом/TLS
и под `vless.Client`, который остаётся нетронутым. Тикет хранит `ClientInstance` —
один на outbound, TTL из Server Hello; персистентности нет.

**Криптопримитивы:** stdlib `crypto/mlkem` (Go 1.24) и `crypto/ecdh`, плюс
`lukechampine.com/blake3`. С Vision слой не пере-шифрует уже
зашифрованный TLSv1.3-payload.

### 2.3 Схема конфига

`option.VLESSOutboundOptions`: одно поле `Encryption string json:"encryption,omitempty"`.
Отсутствие → текущее поведение байт-в-байт.

## 3. Зона касания upstream

- `option/vless.go`, `protocol/vless/outbound.go` — 2 файла, +1 поле и врезка
  обёртки; остальное в `protocol/vless/lx_encryption.go` и пакете
  `protocol/vless/encryption/` (lx-owned). Так апстримный
  мерж этой фичи даст конфликт в двух строках, а не в криптокоде.
- `sing-vmess` не трогаем — слой снаружи от него.
- Inbound (`decryption`) — вне scope: форк client-focused (issue
  [#5](https://github.com/Leadaxe/sing-box-lx/issues/5) закрыт not planned).

## 4. Критерии приёмки

1. `check` принимает `encryption: "mlkem768x25519plus.native.0rtt.<key>"`; битые строки
   дают ошибку с указанием сегмента.
2. Юниты парсера на строках из доки Project X и mihomo-вики, включая негативные.
3. Живой Xray-сервер с `decryption: "mlkem768x25519plus.native.600s.<key>"`:
   handshake + DNS + HTTPS + download (основной критерий, стендовый).
4. Оба режима: `1rtt` с паддингом и `0rtt` с реконнектом по тикету.
5. Все три appearance: `native`, `xorpub`, `random`.
6. Комбинация с REALITY + Vision + XHTTP ([SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.ru.md)) несёт трафик.
7. Регресс: конфиги без `encryption` не изменили поведения.
8. `gofmt -l` чист по lx-файлам, `lx-check` зелёный.

## 5. Объём

| Слой | Файлы | Характер | LOC |
|------|-------|----------|-----|
| Схема конфига | `option/vless.go` | +1 поле | ~5 |
| Парсер spec-строки, запуск и отмена handshake | `protocol/vless/lx_encryption.go` | сегменты + валидация; дедлайн и отмена по контексту | 207 |
| Handshake, AEAD, паддинг, тикет, XOR | `protocol/vless/encryption/{client,common,xor}.go` | порт из `starifly/sing-box`: 5 сообщений, точный wire-формат | 624 |
| Сопряжение с ядром | `protocol/vless/encryption/{lx_support,lx_vision}.go` | случайные числа, регистрация в Vision | 74 |
| Врезка | `protocol/vless/outbound.go` | обёртка conn | ~20–30 |
| Тесты | `protocol/vless/lx_encryption*_test.go`, `encryption/{lx_vision,handshake_lx}_test.go` | парсер, отмена и дедлайн handshake, Vision; полный handshake и реконнект по тикету во всех appearance против серверной половины, написанной для теста | 762 |

Риск сосредоточен в §2.2: при ошибке в порядке вывода ключей или в
паддинге соединение не устанавливается, а диагностики нет.

## 6. Открытые вопросы — закрыты

Все три сняты при реализации (2026-08-01):

- **Эталон.** Клиентская часть портирована из форка `starifly/sing-box`
  (`protocol/vless/encryption`, 948 LOC на клиент+сервер) — ядра NekoBox+, которое
  поднимает эти ноды в поле. Риск §5 (ошибка в порядке вывода ключей без диагностики) этим
  снят.
- **Лицензия.** Вопрос отпал со сменой источника: `starifly/sing-box` —
  тот же GPL-3.0 и та же upstream-база, что у нас. Заимствование внутри одной
  лицензии; происхождение отмечено в заголовках портированных файлов.
- **Приоритет.** Кейс воспроизводимый: 8 нод рабочей
  подписки владельца требуют этот слой. Симптом — WS-апгрейд проходит, дальше
  сервер рвёт связь; в логе пусто. Диагноз подтверждён дампом конфигурации
  NekoBox+ (`sager_net.db`), где у этих же серверов стоит
  `mlkem768x25519plus.native.0rtt.<ML-KEM-768 key>`.

## 7. Не в scope

- Серверная сторона (`decryption`).
- Другие handshake-методы: у Xray он один.
- Персистентный кэш тикетов между запусками.
- **PQ-фичи самого REALITY** — отдельная зона, не нужна для этой задачи:
  - `mldsa65Verify` в схеме нет (`OutboundRealityOptions` в `option/tls.go`). Но сервер с
    `mldsa65Seed` наш клиент не отвергает: по дизайну Xray клиент без
    `mldsa65Verify` соединяется, лишь пропуская доп-проверку. Реализация упирается в
    отсутствие `crypto/mldsa` в stdlib → внешняя криптозависимость, решение владельца.
  - Гибридный key share `X25519MLKEM768` в ClientHello REALITY — отдельная
    [SPEC 083](../083-REALITY_KEY_SHARE/SPEC.ru.md): на момент этой задачи его вырезал
    апстримный фильтр, сейчас он уходит на провод.

  Отдельная спека нужна, только если появится такой кейс у пользователя.

## 8. Источники

- PR [XTLS/Xray-core#5067](https://github.com/XTLS/Xray-core/pull/5067) — механизм,
  wire-формат, `proxy/vless/encryption/{client,server}.go`; merged 2025-08-28
- [Project X — VLESS outbound](https://xtls.github.io/en/config/outbounds/vless.html) —
  дока поля `encryption`, `xray vlessenc`/`x25519`/`mlkem768`
- [mihomo — VLESS](https://wiki.metacubex.one/en/config/proxies/vless/) — второй
  независимый клиент, подтверждает формат
- Xray-core [v25.8.31](https://newreleases.io/project/github/XTLS/Xray-core/release/v25.8.31) —
  padding переведён в `probability-from-to`
- PR [XTLS/Xray-core#4915](https://github.com/XTLS/Xray-core/pull/4915) и
  [дока REALITY](https://xtls.github.io/en/config/transports/reality.html) — §7, ML-DSA-65
