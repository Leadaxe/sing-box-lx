# Путь пира Tailscale: руководство для потребителей

> 🌐 English version: **[CONSUMERS.md](CONSUMERS.md)**.

**Задача:** [SPEC 115](SPEC.ru.md) · **Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

## 1. Где брать

| Канал | Вызов | Что читать |
|---|---|---|
| gRPC | `GetTailscaleStatus(TailscaleStatusRequest{endpointTag})` → `TailscaleEndpointStatus` | у каждого `TailscalePeer` (в `userGroups[].peers[]`, `exitNode`): `path`, `endpoint`, `peerRelay`, `derpRegionCode`, `lastHandshake`; у статуса — `health[]` |
| libbox | `CommandClient.GetTailscaleStatus(endpointTag)` → `*TailscaleEndpointStatus` | `TailscalePeer.Path` (строка), `Endpoint`, `PeerRelay`, `DERPRegionCode`, `LastHandshake`; `Health()` |
| CLI | `sing-box api tailscale peers [--endpoint тег]` | таблица `PEER IP ONLINE PATH VIA HANDSHAKE RX TX` + строка `Health` |

Список устройств для вкладки Network по-прежнему даёт поток `SubscribeTailscaleStatus`: те же поля там есть, но это снимок на момент последнего события — путь мог смениться после. Вкладка диагностики узла опрашивает `GetTailscaleStatus`, пока открыта; ориентир — раз в 2–5 с, в фоне не опрашивать.

## 2. Что показывать

| `path` | Строка | Откуда детали |
|---|---|---|
| `DIRECT` | `direct 1.2.3.4:41641` | `endpoint`; регион в `derpRegionCode` — справочно («home fra») |
| `PEER_RELAY` | `peer relay` | `peerRelay` |
| `DERP` | `relay fra` | `derpRegionCode` |
| `NONE` | пусто | узел ни разу не слал пиру |

`path` — куда ушёл бы следующий пакет. Примерно через минуту после того, как трафик к пиру стих, `DIRECT` сменяется на `DERP`: прямой путь больше не подтверждён и ищется заново со следующим пакетом. Это не поломка; пока трафик идёт, `DERP` означает, что прямого пути нет. Точку активности рисуйте по `active`, как раньше. `lastHandshake` показывайте возрастом (`now − lastHandshake`), давность снимка на это не влияет; `0` — «хендшейка не было».

**Состояние exit-node.** `exitNode.online` — виден control-plane; `exitNode.path != NONE` и свежий `lastHandshake` — с ним есть туннель; `health` — что мешает: `exit node unavailable: …`, сообщения сервера управления, неудачная проверка Tailnet Lock. Отвергнутый auth key там виден строкой `auth key rejected: …`, а узел — в `NeedsLogin`.

## 3. Ошибки

`NotFound` — тега нет; `InvalidArgument` — не Tailscale; `FailedPrecondition` — сервис или endpoint не запущен; `Unimplemented` — ядро без `with_lx_command` или старше lx.12-rc.2 (показывайте то, что даёт поток, без пути).

## 4. Чего нет

- Тика в потоке; смена пути события не даёт.
- Привязки соединения к пиру — следующая спека (`Connection.tailscalePeerID`).
- Вердиктов «быстро/медленно», истории переключений, счётчиков по путям.
