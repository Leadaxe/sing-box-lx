# SPEC: 031 — AWG_PARITY_AUDIT_ADVANCED_SECURITY

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [AWG](../../FEATURES/003-AWG/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | Q (question/исследование) — сверка паритета AWG и параметр `AdvancedSecurity` |
| Статус | C (complete) — реализовывать нечего, см. §5 |
| Что сверялось | `submodules/wireguard-go` (HEAD `d892107`, база sagernet + LX-прививка AWG); на линии 1.15 параметры применяет [`transport/wireguard/awg_layer.go`](../../../transport/wireguard/awg_layer.go) |
| Связанные | [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md) · [SPEC 005](../005-AWG2_RANGED_MAGIC_HEADERS/SPEC.ru.md) · [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md) · [SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md) · [SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md) · [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md) · [SPEC 026](../026-AWG_MAGIC_VS_RESERVED_CLEAR/SPEC.ru.md) |

Клиент форка реализует все 16 параметров обфускации AWG2 (§2). Единственный
отсутствующий параметр, `AdvancedSecurity`, — серверный, клиенту он не нужен (§5).

Сверка сделана в июле 2026 года по AWG2. В августе 2026 года Amnezia выпустила AmneziaWG 3.0 и 3.1
с новыми ключами (§3); они реализованы в
[SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.ru.md).

Прежнее имя папки — `031-AWG2_TIMED_JUNK_J_ITIME`: исходная фича «timed junk
J1–J3/Itime» отозвана, таких параметров в AmneziaWG нет (§3,
[HISTORY.md](HISTORY.md)).

## Оглавление

- [1. Вопрос](#1-вопрос)
- [2. Ответ: паритет по обфускации полный — 16 из 16](#2-ответ-паритет-по-обфускации-полный--16-из-16)
- [3. Чего в AWG нет (отозванные гипотезы)](#3-чего-в-awg-нет-отозванные-гипотезы)
- [4. Практический ответ про совместимость](#4-практический-ответ-про-совместимость)
- [5. `AdvancedSecurity` — серверное поле, вне scope клиента](#5-advancedsecurity--серверное-поле-вне-scope-клиента)
- [6. Критерии приёмки](#6-критерии-приёмки)
- [7. Открытые вопросы](#7-открытые-вопросы)
- [8. Источники](#8-источники)

## 1. Вопрос

Все ли параметры AWG реализованы в форке? Ответ должен проверяться по исходникам
официальных реализаций.

## 2. Ответ: паритет по обфускации полный — 16 из 16

У AmneziaWG нет нормативной спецификации (ни RFC, ни whitepaper — в отличие
от WireGuard). Протокол задан реализациями, поэтому эталон — пересечение
официальных реализаций. Сверка по трём источникам:

| Источник | Роль | Набор параметров обфускации |
|---|---|---|
| `amneziawg-tools` `src/config.c` | что пользователь пишет в `.conf` (ближайшее к спеке конфига) | `Jc Jmin Jmax` · `S1–S4` · `H1–H4` · `I1–I5` · `AdvancedSecurity` |
| `amneziawg-linux-kernel-module` `src/uapi/wireguard.h` | netlink-контракт | `WGDEVICE_A_{JC,JMIN,JMAX,S1..S4,H1..H4,I1..I5}` · `WGPEER_A_ADVANCED_SECURITY` |
| наше ядро (`option/wireguard_awg.go` → `transport/wireguard/awg_layer.go`; на момент сверки `option/` → `device_awg.go` → `device/uapi.go`) | — | `jc jmin jmax` · `s1–s4` · `h1–h4` · `i1–i5` |

Все 16 параметров обфускации AWG у нас реализованы, сквозной цепочкой
конфиг → слой → датаграмма. CPS-мини-язык `I1–I5` совпадает 1:1 — те же 8 тегов
(`b, d, ds, dz, r, rc, rd, t`), `parseTemplateTag` в `awg_template.go`; сверено с `obfBuilders` апстрима.

В наборе есть ещё `AdvancedSecurity`, но это серверное поле, неприменимое к
клиенту (§5): по клиентской части паритет полный.

**Интроспекция** была только там, где есть UAPI, — в форке `wireguard-go` (линия 1.14). Его get-путь отдаёт все 16
параметров, включая `i1..i5` — они эмитятся циклом `sendf("i%d=%s", …)` в `device/uapi.go`, а не
отдельными `sendf("i1=…")`, поэтому при аудите грепом по литералам их легко
не заметить. Проверено живым прогоном `IpcSet` → `IpcGet`, а не грепом:
`device/lx_ipcget_awg_test.go` (`TestIpcGetReportsAWGParams`) — пинит все 16 ключей
в выводе и отсутствие незаданных слотов (`i2`/`i4`). У `sing-wireguard` линии 1.15 UAPI нет, прочитать параметры
обратно неоткуда; то, что каждый действует, держит `awg_reference_test.go`.

## 3. Чего в AWG нет (отозванные гипотезы)

**`J1`, `J2`, `J3`, `Itime` — не существуют.** Ни в `amneziawg-go`, ни в
`amneziawg-tools`, ни в ядерном модуле. Исходная версия этой спеки описывала их
как «поздний слой advanced security» по ошибке: код этого не подтверждает.

**«Advanced»-ключи из ветки `master` `amneziawg-go`** —
`header_protection_key`, `content_padding_addition`, `rekey_after_time`,
`rekey_timeout`, `reject_after_time`, `keepalive_timeout`,
`max_handshake_attempts` — не часть AWG2. На момент сверки `amneziawg-tools` их не
отправлял, а ядерный модуль не знал: это была невыпущенная разработка Go-ветки.
В августе 2026 года Amnezia выпустила их как AmneziaWG 3.0 (amneziawg-go v3.0.0, tools
v3.0.20260730) и 3.1 (добавились `random_trailers`, `disable_cookies`; amneziawg-go
v3.1.20260812+, tools v3.1.20260812), с netlink-атрибутами для ядерного модуля и
экспортом в контейнере `amnezia-awg2` (`protocol_version: "3.1"`). Сервер AWG 3.x их
требует. В форке они реализованы в [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.ru.md).

`master` одной реализации протокол не определяет: сверять нужно по `amneziawg-tools`
(пользовательский набор) с кросс-проверкой ядерным модулем.

Часть этих ключей (`rekey_after_time`, `keepalive_timeout`,
`max_handshake_attempts`) — локальные тайминги WireGuard, вынесенные в
настройку: они не согласуются с пиром и на совместимость не влияют.

### 3.1 `content_padding_addition` и `header_protection_key` — разбор по существу

Эти два ключа меняют пакет на проводе, поэтому разобраны отдельно.

**Оба симметричны, оба требуют сервер с той же настройкой.** `content_padding_addition`
меняет длину payload до `Seal`, `header_protection_key` XOR-ит (ChaCha20)
`header[0:16]` transport-пакета, закрывая type + receiver index + counter. Приёмник,
который их не знает, не разберёт пакет. Следствия:

- на WARP ключи неприменимы — там сервер Cloudflare, обычный plain
  WireGuard ([SPEC 021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md));
- на серверах AWG2 тоже — эти ключи есть только в AmneziaWG 3.x.

**`content_padding_addition` не закрывает решётку по 16 на bulk-трафике.** Это верно
уже для базового выравнивания, без добавки. `calculatePaddingSize` в `wireguard-go` (`device/send.go`) клампится по
MTU, и `seal` в `sing-wireguard` считает так же:

```go
paddedSize := ((lastUnit + PaddingMultiple - 1) & ^(PaddingMultiple - 1))
if paddedSize > mtu { paddedSize = mtu }
return paddedSize - lastUnit
```

На full-MTU пакете `lastUnit == mtu`, `paddedSize` клампится до `mtu`, добавка = 0.
На bulk-трафике, где пакеты упираются в MTU, дополнять нечем: параметр
вырождается в ноль и закрывал бы решётку только на мелких пакетах.

**Вывод:** для серверов AWG2 эти ключи не нужны, для серверов AWG 3.x они обязательны и
реализованы в [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.ru.md).

## 4. Практический ответ про совместимость

Наш клиент подключается к любому серверу на официальном AmneziaWG (Go-реализация
или ядерный модуль, версии AWG2): набор параметров обфускации полный.

Всё это работает под тегом сборки `with_awg`;
без него конфиг с любым AWG-полем отвергается при загрузке
(`newAWGLayer` в `transport/wireguard/device_stub_awg.go`).

## 5. `AdvancedSecurity` — серверное поле, вне scope клиента

`AdvancedSecurity` — единственный параметр официальных реализаций, которого у нас
нет. Реализовывать его не нужно: это серверное поле, а не переключатель
обфускации.

### 5.1 Device-level — не задаётся пользователем вообще

`wg->advanced_security` выводится автоматически: установка любого
junk-параметра по netlink ставит его в `true` (`netlink.c:780+`, 10+ одинаковых мест):

```c
if (info->attrs[WGDEVICE_A_JC]) {
	wg->advanced_security = true;
	wg->jc = nla_get_u16(info->attrs[WGDEVICE_A_JC]);
}
```

В `false` код его не выставляет нигде; отдельного device-атрибута для него нет.
Смысл один: «на этом устройстве заданы AWG-параметры». У нас этот факт известен
по наличию параметров в конфиге, и на нём же держится
[SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md) (у нас валидация безусловная — строже,
чем гейт `device.c:562`, который в модуле пропускает проверки при выключенном флаге).

### 5.2 Peer-level — про входящие соединения, роль сервера

Вычисляется при разборе приходящего handshake initiation (`noise.c:601`):

```c
bool advanced_security = wg->advanced_security &&
	mh_validate(SKB_TYPE_LE32(skb), &wg->headers[MSGIDX_HANDSHAKE_INIT]);
...
peer->advanced_security = advanced_security;          // noise.c:633
```

`mh_validate` проверяет magic header пришедшего пакета. Поле записывает факт
«этот пир прислал обфусцированный хендшейк»: так сервер различает AWG- и
обычных WG-клиентов на одном интерфейсе; значение уходит в
`wg_genl_mcast_peer_unknown(...)` (уведомление о неизвестном пире).

В `.conf` (`[Peer] AdvancedSecurity = true`) поле нужно серверу, чтобы заранее
пометить конкретного клиента как AWG. Об этом же говорит расположение секций:
все 16 параметров обфускации — в `[Interface]`, а `AdvancedSecurity` —
единственный в `[Peer]` (`config.c:587`, ветка `ctx->is_peer_section`).

### 5.3 Почему клиенту это не нужно

- На send-пути его нет: в `send.c`/`receive.c` поле не встречается, отправка от
  него не зависит.
- В клиентском конфиге `[Peer]` описывает сервер; клиент не разбирает входящие
  initiation в этой роли и не рассылает уведомления о неизвестных пирах.
- Форк client-first ([CONSTITUTION](../../CONSTITUTION.ru.md)) — серверная сторона вне scope.

## 6. Критерии приёмки

Задача исследовательская — критерий один: ответ получен и обоснован ссылками на
код трёх реализаций (§2–§5). Выполнено, кода менять не требуется.

Побочный результат, покрытый тестом в форке `wireguard-go`: `device/lx_ipcget_awg_test.go`
(`TestIpcGetReportsAWGParams`) — round-trip `IpcSet` → `IpcGet` по всем 16 ключам.

## 7. Открытые вопросы

Нет. Все вопросы закрыты по коду, живой стенд не потребовался:

- ~~Нужен ли `AdvancedSecurity` практически?~~ — нет: серверное поле, §5.
- ~~Есть ли аналог флага в выпущенных `amneziawg-go`?~~ — вопрос снят вместе с
  предыдущим; в UAPI ветки `master` его нет, а клиенту он не нужен.
- ~~Расхождение get-пути (`i1..i5` не отдаются нашим UAPI)~~ — расхождения
  не было: параметры отдаются циклом `i%d=`, подтверждено живым round-trip-тестом
  (см. §2). Ложная находка от грепа по литералам `sendf("i1=`.
- ~~«Всё, что может официальный AWG-сервер, мы можем?»~~ — да, по клиентской части:
  16/16 обфускации (§2), 17-й `AdvancedSecurity` — серверный и на send-путь не влияет
  (§5). Форк не умеет быть AWG-сервером (различать входящих AWG-клиентов,
  рассылать уведомления о неизвестных пирах) — это вне scope форка.
- ~~`content_padding_addition` / `header_protection_key` из v3.0.0 — портировать?~~ —
  да, сделано в [SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.ru.md) после выхода AWG 3.x.
  До выпуска подключаться было не к чему; где ключи неприменимы — §3.1.

## 8. Источники

Все проверены загрузкой исходников (не по документации и не по памяти):

- `amnezia-vpn/amneziawg-tools` — `src/config.c` (`key_match` — набор `.conf`),
  `src/set.c`, `src/setconf.c`
- `amnezia-vpn/amneziawg-linux-kernel-module` — `src/uapi/wireguard.h`,
  `src/netlink.c`, `src/device.c:562`, `src/noise.c:601-633`, `src/send.c`, `src/receive.c`
- `amnezia-vpn/amneziawg-go` — `device/uapi.go` (ветка `master`; см. оговорку §3)
- наше ядро — `option/wireguard_awg.go`, `transport/wireguard/{awg_layer,awg_template,device_awg}.go`; на момент
  сверки — `transport/wireguard/device_awg.go` и `submodules/wireguard-go/device/{uapi.go,obf.go,obf_*.go,device.go,send.go}`
