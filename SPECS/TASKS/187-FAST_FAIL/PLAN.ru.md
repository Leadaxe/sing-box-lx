# План

> 🌐 English version: **[PLAN.md](PLAN.md)**.

Логика — в [ALGORITHM.ru.md](ALGORITHM.ru.md); код пишется по её правилам после утверждения
владельцем.

## Оглавление

- [1. Где рождается отказ: в роутере, не в sing-tun](#1-где-рождается-отказ-в-роутере-не-в-sing-tun)
- [2. Новые файлы](#2-новые-файлы)
- [3. Правки апстримных файлов](#3-правки-апстримных-файлов)
- [4. Build-tag](#4-build-tag)
- [5. Тесты](#5-тесты)
- [6. Документация при реализации](#6-документация-при-реализации)
- [7. Линия 1.15: `auto` и `ipv6_probe`](#7-линия-115-auto-и-ipv6_probe)

## 1. Где рождается отказ: в роутере, не в sing-tun

Форк-сабмодуль sing-tun не трогается. Каждый стек уже доносит вердикт «отказ» раннего прохода
до программы:

- `flow_dispatch.go`, `judgeAndInstall`: `ActionReject` → `stageReject` → `flow_reject.go`
  строит RST|ACK для TCP и ICMP port unreachable для UDP. Диспетчер стоит перед стеком
  `system` (`stack_system.go`, `dispatchIPv4/6`) и перед `gvisor` и `mixed`
  (`LinkEndpointFilter` в `stack_gvisor_filter.go`) и запоминает вердикт для потока.
- `nfqueue_linux.go` (`auto_redirect`): `ActionReject` для TCP ставит метку сброса, для UDP пакет
  идёт дальше в TUN и получает ответ диспетчера.

Альтернатива — в `createFlow` превращать `createFlowUnsupported` (у порта нет адреса версии) в
отказ — отвергнута: она меняет апстримное поведение для любого конфига без выключателя, не
достаёт TCP за `sniff` (ранний проход останавливается раньше выхода) и выход, который не
пакетный порт, и добавляет форку патч в горячий файл апстрима. Ответ выхода считается в ядре,
по признакам выхода, поэтому апстримная сигнатура `PreMatchFlow(network, destination)` и её
апстримные реализации остаются как есть: сужение `tcp_lookahead` через эту сигнатуру всё равно
не пройдёт.

## 2. Новые файлы

| Файл | Что |
|---|---|
| `option/lx_fast_fail.go` | `LXFastFail` (`true` / `false` / объект) и `LXTCPLookahead` (`true` / `false` / объект, список `ip_version`) с их `UnmarshalJSON` и ошибками C5; `resolveLXFastFail` и перекрёстная проверка C6 по `options.Route.Rules`, вызов из `ResolveLX`; разобранная форма в `LXResolved` |
| `route/fast_fail_lx.go` | суждение J1–J8, раскрытие групп J1, шаги продолжения L1–L4, строка лога G1. Признаки спрашиваются через маленький интерфейс пакета: `FastFailAddressesLx() (inet4, inet6 netip.Addr, mtu uint32, known bool)` (MTU — для J4) и `FastFailAllowedLx(address netip.Addr) bool`. Суждение с F — обёртка `preMatchFlowLx` вокруг апстримного `preMatchFlow` |
| `protocol/wireguard/fast_fail_lx.go` | оба метода: закешированные адреса порта (`PortAddresses()` транспорта, отдаётся из копии конфига) и статичный список префиксов |
| `transport/wireguard/fast_fail_lx.go` | `AllowedContainsLx`: двоичный поиск по `allowedAddress` (статичный отсортированный список, ставится при создании, в том числе у ленивого endpoint'а) |
| `protocol/openvpn/fast_fail_lx.go` | `FastFailAddressesLx` из состояния сессии: `known` только пока туннель настроен; выданный `block-ipv6` снимает IPv6 |
| `protocol/openconnect/fast_fail_lx.go` | `FastFailAddressesLx` из состояния сессии |
| `protocol/masque/fast_fail_lx.go` (линия 1.15) | `FastFailAddressesLx` endpoint'а `masque-client`: `address` из опций клиента в любом состоянии; без него — состояние сессии, `known` только пока клиент `Ready`. Аксессор `StaticAddressesLx` — в `transport/masque/client_lx.go`; апстримные файлы не правятся |
| `option/lx_fast_fail_test.go`, `route/fast_fail_lx_test.go`, `route/fast_fail_hits_lx_test.go`, `*/fast_fail_lx_test.go` в пакетах признаков | тесты из §5 |

## 3. Правки апстримных файлов

Каждая за `// lx:begin SPEC 187` … `// lx:end SPEC 187` или однострочным `// lx: SPEC 187`,
отдельным коммитом:

1. `route/route.go`, `PreMatch`:
   - case `sniff`, перед `return continueResult` для TCP: TCP-поток с включённым
     `tcp_lookahead` и версией IP, которую строка пускает, входит в продолжение и идёт к
     следующему правилу (L1); правило `reject` в продолжении сохраняет свой апстримный вердикт
     (L3);
   - голова switch по действиям: в продолжении шаг делает `route/fast_fail_lx.go` (L3), в
     апстримные case не заходим;
   - после цикла правил, перед вызовом для `route.final`: в продолжении — L4.
   Результат продолжения формируется раньше, чем его читает отложенный счётчик [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.ru.md) (H2).
2. `route/route.go`, `PreMatch`: вызовы `preMatchFlow` у действия `route` и у `route.final`
   заменены на `preMatchFlowLx` — суждение J с F (U2, T2), `отказ` → `PreMatchReject`, затем
   апстримный `preMatchFlow`. Сам `preMatchFlow` не правится: его зовёт и ветка `bypass`, которая не
   судится (ALGORITHM U2).
3. `option/rule_action.go`: поле `TCPLookahead *LXTCPLookahead json:"tcp_lookahead,omitempty"` в
   `RouteActionSniff`.
4. `route/rule/rule_action.go`: поле в `RuleActionSniff` и его копирование в `NewRuleAction`.
5. `route/router.go`: разобранный `lx.fast_fail` читается из контекста один раз в `NewRouter`.
   Если бенчмарк из §5 покажет, что поиск в контексте на каждый новый поток дешёвый, эта правка
   снимается.
6. `option/rule.go`, `Rule.UnmarshalJSONContext`, короткий блок: проверка `tcp_lookahead` по сырому JSON правила.
   Действие правила доходит до своего разбора через `badjson`, который при пересборке выбрасывает
   пустой список: без этой строки `{"ip_version": []}` молча значил бы «обе версии, без
   проверки», а не ошибку C5.

`option/lx.go` — наш файл: поле `FastFail` в `LXOptions` и вызов в `ResolveLX` идут за `// lx:`,
как остальные подблоки.

Зона мержа: `PreMatch` и `preMatchFlow` в `route/route.go` (апстрим меняет этот файл часто; блоки
[SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.ru.md) уже там), структура `RouteActionSniff`. На линии 1.15 `PreMatch` той же формы, перенос —
cherry-pick.

## 4. Build-tag

Не нужен, по CONSTITUTION §3.2: ключи по умолчанию выключены, а конфиг без них ведёт себя как
апстрим. Изоляция — lx-файлы из §2 и помеченные блоки из §3. Счётчики [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.ru.md) остаются за
`with_lx_command`, как сейчас.

## 5. Тесты

- Тесты опций: каждая форма C1–C4, каждый текст ошибки C5–C6, каноническая форма C8.
- Тесты раннего прохода на подменных выходах и настоящем `Router.PreMatch`: сценарии S1–S20,
  по тесту на правило с его номером в имени (`TestFastFail_L3_Reject`, …); красный прогон без
  каждой апстримной вставки.
- Суждение ленивого и разобранного endpoint'а WireGuard: без постройки и без пробуждения (J3, I3).
- Счётчики [SPEC 167](../167-RULE_MATCH_COUNTERS/SPEC.ru.md) под fast-fail: H1–H4 (сборка с `with_lx_command`).
- Бенчмарк `PreMatch` с fast-fail и без.
- `./route/`, `./option/` и `./protocol/wireguard/` уже в списках lx-ci; тесты
  `./protocol/openvpn/` и `./protocol/openconnect/` добавляются туда.
- Стенд NanoPi по матрице `.work/v6-stand-2026-12-19/` (стеки `system`, `gvisor`, `mixed`;
  выходы WireGuard без IPv6, `direct`, VLESS без IPv6; `sniff` первым с `tcp_lookahead` и без;
  TCP на `:80`, `:443`, двухстековый, UDP по IPv6): субагентом, предупредив владельца (он
  переключает выход Mac на роутере).
- Сборка L×Box с этим ядром на эмуляторе Android, стек `system`: TCP по IPv6 отклонён и ушёл на
  IPv4; получает ли программа «соединение отклонено» на UDP от ICMP.

## 6. Документация при реализации

- `docs-lx/lx-config.md` / `.ru.md` — блок `lx.fast_fail` и ключ `tcp_lookahead`, с рекомендацией
  генераторам: отказы без имени выше `sniff`.
- Строка в `docs-lx/lx-changelog.md` в разделе выпуска.
- Статус FEATURE 023, Roadmap, индекс фич.

## 7. Линия 1.15: `auto` и `ipv6_probe`

Ветка `lx-1.15`; начинается только после утверждения владельцем ALGORITHM §10. Линия 1.14 не
меняется. Файлы §2 на `lx-1.15` уже есть (`route/fast_fail_lx.go`, `option/lx_fast_fail.go`,
`protocol/{wireguard,openvpn,openconnect,masque}/fast_fail_lx.go`); работа расширяет их и добавляет
lx-файлы, без новых вставок в апстрим там, где их может нести уже стоящий блок `// lx: SPEC 187`.

1. **Форма.** `option/lx_fast_fail.go`: объект `{auto, ipv6_probe}` с умолчаниями для не
   указанного ключа (K1–K5), тексты ошибок K6, ключ `network` у `tcp_lookahead` и перекрёстная
   проверка K8, каноническая форма K9. `exclude: []` должен дойти до разбора пустым списком
   (`badjson`, §3 пункт 6). Тесты опций по номерам правил; плоская форма линии 1.14 — красным
   случаем.
2. **Признаки `auto`.**
   - `network` (AU3): читать список сетей, который основной проход проверяет в
     `resolveOutbound`, плюс `socks` 4/4a без `udp_over_tcp`; без нового интерфейса у выходов,
     если существующий отдаёт список.
   - `direct` (AU1): адреса `bind_interface` или основного интерфейса из монитора интерфейсов, в
     кэше, заново по его обратному вызову; области — по назначению.
   - `socks` 4/4a (AU1): из опций выхода, в lx-файле `protocol/socks`.
   - `tailscale` (AU2): маршруты текущей карты сети, в lx-файле endpoint'а.
3. **Проба.** Новый lx-файл в `route/` (например, `route/fast_fail_probe_lx.go`): пометка на
   объекте выхода (PR2), не больше одной пробы на выход (PR5), TLS 1.3 рукопожатие с
   X25519MLKEM768 через `DialContext` выхода ко всем `addresses` сразу (PR4), `ttl` и сброс (PR6,
   PR7), строки лога (PR10). Суждение читает пометку, не дожидаясь пробы (§10.7).
4. **Повод.** «Первые байты через узел по IPv4»: крючок после первого чтения маршрутизированного
   соединения, по образцу крючка первого байта
   `round_robin` из [SPEC 019](../019-URLTEST/SPEC.ru.md) (`protocol/group/urltest_rr_firstbyte_lx.go`) и
   крючков дозвона [SPEC 139](../139-CONNECTION_TEST/SPEC.ru.md) в `route/conn.go`; после первого
   чтения ничего не стоит. «Первый IPv6-поток»: из самого суждения (PR3).
5. **Сброс.** `direct` и туннели вне `exclude`: по обратному вызову монитора интерфейсов и когда
   выход под `detour` разворачивается иначе; прокси — только новый объект выхода.
6. **Тесты.** Сценарии S23–S40 с номерами правил в именах; проба против местного TLS-сервера на
   `::1` через поддельный выход — сервер, который отвечает, и сервер, который молчит; повод один
   раз на выход; `go vet`, `gofmt`, пакеты зелёные с `LX_TAGS` и без тегов; новые пакеты
   (`./protocol/socks/`, `./protocol/tailscale/`) — в списки lx-ci, если их тестов там нет.
7. **Стенды.** Узел без IPv6 и путь, режущий большие IPv6-пакеты (`masque-client` по HTTP/3, MTU
   1440, вне `exclude`): IPv6 отклонён, программа отвечает по IPv4; субагентом, предупредив
   владельца.
8. **Документация.** `docs-lx/lx-config.md` / `.ru.md` (форма линии 1.15), строка
   changelog выпуска 1.15, FEATURE 023, генераторы L×Box (форма линии 1.14 на линии 1.15 не
   загружается).
