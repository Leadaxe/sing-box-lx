# SPEC: 003 — AWG2_CLIENT_ENDPOINT

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [AWG](../../FEATURES/003-AWG/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) |
| Статус | C (complete) — функционален, проверен живым AWG2-сервером |
| Тег сборки | `with_awg` (обфускация); стеку своего тега не нужно (на линии 1.15 это `tun.Go` из sing-tun; на линии 1.14 `with_gvisor`) |

Клиентский AmneziaWG 2.0 endpoint: обычный WireGuard-endpoint sing-box плюс обфускация DPI (junk-пакеты, магические заголовки, размерный padding, CPS-пакеты `I1–I5`). Без тега `with_awg` — обычный WireGuard upstream; AWG-поля в конфиге дают явную ошибку «не собрано».

---

## Что это

AmneziaWG обходит DPI, маскируя WireGuard-трафик:
- **Junk** (`Jc`/`Jmin`/`Jmax`) — `Jc` случайных пакетов размером `rand(Jmin..Jmax)` перед handshake initiation.
- **Магические заголовки** (`H1–H4`) — подменяют 4-байтный тип сообщения (init/response/cookie/transport); в AWG 2.0 — диапазоны `"N-M"`, из которых значение генерируется на лету.
- **Размерный padding** (`S1/S2` — на handshake, `S3` — на cookie-ответ, `S4` — на каждый transport-пакет).
- **CPS-пакеты** (`I1–I5`) — снимки реального протокола (напр. QUIC Initial, STUN), которые уходят вперемешку с handshake, имитируя посторонний трафик. `I1` — центральный (см. [SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md) — декларативные masquerade-профили `ip=quic/sip/dns`, которые генерируют `I1`).

Upstream sing-box AWG не принимает ([#4045](https://github.com/SagerNet/sing-box/issues/4045), closed not-planned) — реализовано в форке.

## Архитектура (два слоя)

AmneziaWG — слой вокруг модуля WireGuard. Модуль, `sing-wireguard`, про обфускацию не знает: каждую датаграмму он отдаёт своему `Endpoint`, а пришедшие берёт у UDP-транспорта, и наш слой стоит в обоих местах. На этот модуль ядро перешло 2026-12-24 ([SPEC 155, ход работ](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md#5a-ход-работ)); на линии 1.14 обфускация живёт внутри форка `wireguard-go`, см. [HISTORY.md](HISTORY.md).

### Слой 1 — форк модуля (`submodules/sing-wireguard`)

Форк `Leadaxe/sing-wireguard-lx`, ветка `lx-1.15`, подключён git-сабмодулем и строкой `replace github.com/sagernet/sing-wireguard => ./submodules/sing-wireguard` в `go.mod`. В нём только то, чего не сделать снаружи; любое нулевое значение оставляет поведение апстрима ([lx.go](https://github.com/Leadaxe/sing-wireguard-lx/blob/238da1d51960788077dc268ee6da8370d3265065/lx.go)). Для AmneziaWG:

- `Options.HandshakeType` и `Datagram.WireType` — слово типа, с которым сообщение рукопожатия уходит, и слово, с которым оно пришло. MAC рукопожатия считается по тому слову, что на проводе, поэтому модуль должен его знать;
- `Options.Timings`, `Options.DisableCookies`, `PeerOptions.PersistentKeepaliveMax` — тайминги и выключатели AWG 3.x ([SPEC 080](../080-AWG3_HEADER_PROTECTION_TIMINGS/SPEC.ru.md));
- `Options.PrepareKeepalive` — keepalive можно дополнить так же, как пакет данных;
- `ResponseSender` — endpoint отличает ответ на рукопожатие от данных: при `H1–H4` слово типа этого не говорит;
- `Device.HasIndex` — принадлежит ли индекс получателя живой сессии ([SPEC 081](../081-AWG_RECEIVE_INDEX_FIRST_CLASSIFICATION/SPEC.ru.md)).

### Слой 2 — sing-box (`option`, `transport/wireguard`, `protocol/wireguard`)

- **`option/wireguard_awg.go`** — `AmneziaWGOptions`: `Jc/Jmin/Jmax`, `S1–S4`, `H1–H4` (тип `MagicHeader` — строка `"N"` или диапазон `"N-M"`, JSON-совместим с прежним uint32), `I1–I5` (string, регистр сохраняется). Promoted-встроены в `WireGuardEndpointOptions`.
- **[`transport/wireguard/awg_layer.go`](../../../transport/wireguard/awg_layer.go)** (`//go:build with_awg`) — `awgLayer`, параметры одного endpoint'а. `newAWGLayer` разбирает их и проверяет; `encode` ставит перед сообщением паддинг `S1–S4`, пишет слово типа из `H1–H4`, маскирует заголовок и добавляет хвост AWG 3.x; `decode` снимает всё это и отдаёт модулю обычное сообщение WireGuard; `burst` собирает то, что уходит перед инициацией.
- **`transport/wireguard/awg_template.go`** — шаблоны `I1–I5`: `<b 0xHEX>`, `<r N>`, `<rc N>`, `<rd N>`, `<t>`, а также `<d>`, `<ds>`, `<dz N>`: они обозначают завёрнутую нагрузку, которой здесь нет, поэтому первые два ничего не добавляют, а `<dz N>` даёт N нулевых байт. Длина — 0–65535.
- **[`transport/wireguard/link_lx.go`](../../../transport/wireguard/link_lx.go)** — `Link`, UDP-линк модуля со слоем посередине. `linkPeer` отправляет: пачку, каждую датаграмму отдельной отправкой, затем закодированную инициацию; `linkDevice.Receive` декодирует пришедшее. Здесь же наш код, не относящийся к AmneziaWG (статус пиров, самолечение, отказ WARP, сокет через detour).
- **`transport/wireguard/device_awg.go`** — `validateSizes` и предупреждения: `jmin > jmax` и размеры, которые роняют процесс, отвергаются, размеры, с которыми рукопожатие не пройдёт, дают предупреждение. Числа — в [SPEC 008](../008-AWG_JUNK_PARAM_VALIDATION/SPEC.ru.md) §3.1. `device_stub_awg.go` (`//go:build !with_awg`) даёт явную ошибку при заданных AWG-полях.
- **`transport/wireguard/endpoint_awg_mtu_lx.go`** — MTU-политика для AWG (см. ниже).
- **`protocol/wireguard/endpoint.go`** — `NewEndpoint` зовёт `NewAmneziaWG`, поэтому ошибка в `H1–H4`, `I1–I5` или в размере находится при загрузке конфига, в том числе в `sing-box check`. В буферах пакетов спереди заранее есть место под `S4` (`awgLayer.apply`), и после шифрования пакет никуда не сдвигается.

Без AWG-полей `newAWGLayer` возвращает nil: это обычный WireGuard, датаграммы проходят линк нетронутыми.

Регистрация endpoint остаётся `C.TypeWireGuard` (AWG = WG + доп. поля, отдельный тип не вводим).

**Эталон.** Формат на проводе и порядок, в котором различаются пришедшие датаграммы, — от amneziawg-go v3, перенесены из нашего форка `wireguard-go`. Сам форк, `submodules/wireguard-go`, остался в дереве только собеседником для тестов: `awg_reference_test.go` сверяет с ним слой по настоящему UDP на loopback — 11 профилей, рукопожатие начинает любая сторона, cookie под нагрузкой. Ни один пакет сборки его не импортирует.

## MTU-политика (следствие S4)

`S4` ставит junk перед каждым transport-сообщением (`S3` — только перед cookie-ответом, в бюджет не входит) → обфусцированный data-пакет перерастает path MTU физического интерфейса (1500, DF) → ядро спамит `sendmsg: message too long` (EMSGSIZE), handshake проходит, а трафик — нет.

Бюджет: `mtu ≤ pathMTU − 28 (UDP/IP) − 32 (WireGuard) − S4`.

Логика в [transport/wireguard/endpoint_awg_mtu_lx.go](../../../transport/wireguard/endpoint_awg_mtu_lx.go) (gated `s4 > 0`, plain WG нетронут):
- **auto-default**: при незаданном `mtu` на AWG-эндпоинте — рекомендованный 1280 вместо upstream-дефолта 1408.
- **warn**: при явном `mtu` выше бюджета — предупреждение (`pathMTU = 1492`, консервативно под PPPoE). Для `s4=60` → `mtu ≤ 1372`.

`Jmax` держать ниже системного MTU, иначе junk-пакет фрагментируется и теряется на узких путях. Подробности — в [lx-config.ru.md](../../../docs-lx/lx-config.ru.md), раздел про MTU.

## Синк модуля (при бампе апстримного sing-wireguard)

Обфускация лежит в наших файлах, и при синке её переносить не надо. Двигается вот что:

1. **Форк**: в ветку `lx-1.15` сабмодуля `submodules/sing-wireguard` мержится коммит, который требует `go.mod`. Наши швы — в `lx.go` и в местах с меткой `lx:` в `handshake.go`, `timers.go`, `wireguard.go`, `udp/link.go`, `udp/endpoint.go`, `udp/transport.go`.
2. **На что опирается слой**: `Endpoint` (`Send`, `SendInitiation`, `Authenticated`), `Source` (`Identity`, `Reply`), `udp.Device` и то, что в буферах, которые приходят в `Send`, есть место из `FrontHeadroom` и `RearHeadroom`.
3. **Проверки**: `go test ./...` в сабмодуле; `go test ./transport/wireguard/ ./protocol/wireguard/` с `with_awg` — `TestAWGAgainstReference`, `TestAWGHandshakeOnTheWire`, `TestAWGCookies`; живой AWG-туннель (junk, рукопожатие, трафик).

`submodules/wireguard-go` не обновляется: он стоит на последнем коммите своей ветки `lx-1.15`. Процедура re-graft для него действует на линии 1.14; базы, через которые он прошёл, — в [HISTORY.md](HISTORY.md).

## Критерии готовности

- `sing-box check -c` принимает wireguard-endpoint c `jc/h1/i1…` под `with_awg`.
- Реальный коннект к AmneziaWG 2.0 (device-verify): рукопожатие → keepalive → трафик через сервер, с непустыми `Jc` и хотя бы одним `I1`. Сделано на линии 1.14 с её форком `wireguard-go`; слой на `sing-wireguard` сверен с этим форком (`awg_reference_test.go`) и двумя ядрами через loopback, живой AWG-сервер впереди ([SPEC 155, ход работ](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md#5a-ход-работ)).
- Сборка без `with_awg`: обычный WG как upstream; AWG-поля → явная ошибка.
- `gofmt -l` чист на наших файлах; `go vet`, тесты `transport/wireguard` + `protocol/wireguard` — зелёные.

## Изоляция и merge-зона

- **sing-box-lx**: `transport/wireguard` целиком наш, у апстрима на 1.15 такого пакета нет. В апстримных файлах: `go.mod` (replace), поля в `option/wireguard.go`, блоки `lx: awg` в `protocol/wireguard/endpoint.go`.
- **submodule sing-wireguard**: синкается отдельно (см. выше), до ядра.

## Смежные фичи

- [SPEC 009](../009-WIRESOCK_MASQUERADE_PROFILES/SPEC.ru.md) — декларативные masquerade-профили (`ip=quic/sip/dns`), генерирующие приманку перед рукопожатием.
- [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) — усыпление простаивающих WG/AWG-endpoint'ов.
- [SPEC 025](../025-AWG_TRANSPORT_PADDING_OVERRUN/SPEC.ru.md) — класс рантайм-крашей первой реализации (запись `s4` за буфер, двойной счёт rx, значения из конфига) и чем их исключает слой.

## Вне скоупа

- AWG inbound/server — форк client-focused.
- Парсинг `awg-quick`/`.conf` — забота лаунчера/UI.
- AmneziaWG 1.x как отдельный режим (2.0 обратно совместима по базовым полям).

## Ссылки

- [AmneziaWG 2.0 — Amnezia Docs](https://docs.amnezia.org/documentation/instructions/new-amneziawg-selfhosted/)
- [amneziawg-go](https://github.com/amnezia-vpn/amneziawg-go) · [hoaxisr/amnezia-box (референс интеграции)](https://github.com/hoaxisr/amnezia-box)
