# SPEC: 115 — TAILSCALE_PEER_PATH_STATUS

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — статус Tailscale-endpoint'а по запросу `GetTailscaleStatus` с путём к каждому пиру (direct / peer relay / DERP) и предупреждениями бэкенда |
| Статус | D (done) — выпущено в `v1.14.2-lx.12`; контракт согласован с лаунчером и утверждён владельцем 2026-10-07; юниты зелёные; живой Tailscale-прогон — на стороне лаунчера после rc.2; закрыта владельцем 2026-11-14 |
| Ветка | `lx` |
| Build-tag | ядро (`protocol/tailscale`) — `with_tailscale`, как сам endpoint (на линии 1.14 ещё `with_gvisor`); RPC и CLI — `with_lx_command` |
| Связано | [114](../114-WG_PEER_STATUS/HISTORY.md#task-114) (тот же паттерн для WG/AWG), [112](../112-TAILSCALE_DIRECT_PATH_SEND_HEADROOM/SPEC.ru.md) (прямой путь не работал; такой отказ виден в статусе без `trace`), [113](../113-TAILSCALE_ALWAYS_DERP_REBIND_LEAK/SPEC.ru.md) |
| Потребителям | [CONSUMERS.md](CONSUMERS.ru.md) |

## 1. Назначение

Без этой задачи клиент не видит, каким путём Tailscale-узел шлёт пакеты пиру. Путь — прямой UDP, peer relay или DERP — транспорт узла выбирает сам и может сменить на любом пакете. Библиотека знала этот выбор, но ядро наружу его не отдавало: в `TailscalePeer` были только `online` и `active`, а путь узнавали поштучным `StartTailscalePing`. Исправность exit-node была видна только как «выбран и подключён к control-plane».

Задача добавляет:

- в `TailscalePeer` — вердикт пути и его детали: прямой адрес, relay, домашний DERP-регион, время хендшейка;
- в `TailscaleEndpointStatus` — предупреждения бэкенда (`health`);
- унарный `GetTailscaleStatus(endpointTag)` даёт свежий снимок по запросу — для вкладки диагностики узла. Поток `SubscribeTailscaleStatus` остаётся событийным, без тика (решение владельца: «не засорять подписчиков»).

## 2. Контракт

### 2.1 Proto

```proto
rpc GetTailscaleStatus(TailscaleStatusRequest) returns (TailscaleEndpointStatus) {}

message TailscaleStatusRequest { string endpointTag = 1; }

message TailscaleEndpointStatus {
  ...
  repeated string health = 16;       // предупреждения бэкенда; пусто = здоров
}

message TailscalePeer {
  ...
  TailscalePeerPath path = 18;
  string endpoint = 19;              // ip:port прямого пути; иначе пусто
  string peerRelay = 20;             // ip:port:vni:N peer relay; иначе пусто
  string derpRegionCode = 21;        // DERP-регион, через который идут пакеты, иначе домашний регион пира; есть и при DIRECT; пусто, пока регион неизвестен
  int64 lastHandshake = 22;          // Unix-секунды последнего хендшейка WireGuard; 0 = не было
}

enum TailscalePeerPath {
  TAILSCALE_PEER_PATH_NONE = 0;        // узел ни разу не слал пиру; путь не выбран
  TAILSCALE_PEER_PATH_DIRECT = 1;
  TAILSCALE_PEER_PATH_PEER_RELAY = 2;
  TAILSCALE_PEER_PATH_DERP = 3;
}
```

Поля в апстримных сообщениях — в `lx:`-блоках; RPC, запрос и enum — в `lx:`-блоках сервиса и хвоста proto. Имена `endpoint` / `peerRelay` / `derpRegionCode` совпадают с `TailscalePingResponse`, чтобы по пиру и по пингу читалось одно и то же.

### 2.2 Вердикт `path`

Считает ядро, потому что приоритет — правило транспорта, а не потребителя. Источник — `Client.PeerPath` нашего форка `sing-tailscale` ([`lx.go`](https://github.com/Leadaxe/sing-tailscale-lx/blob/8e1468e972a41a78920aff435b8072204e8ecca2/lx.go)): читает текущий выбор транспорта («куда бы послал сейчас») и ничего не шлёт.

| Поле `PeerPath` | `path` |
|---|---|
| `Endpoint` задан | `DIRECT` |
| иначе `PeerRelay` непустой | `PEER_RELAY` |
| иначе `LastActive` ненулевой (узел хоть раз слал пиру) | `DERP` |
| иначе | `NONE` |

Прямому адресу и relay транспорт верит 10 с после последнего ответа на свою пробу, а пробует пира 45 с после последнего отправленного ему пакета (`pathLifetime` и `activeLifetime` в [`paths.go`](https://github.com/Leadaxe/sing-tailscale-lx/blob/8e1468e972a41a78920aff435b8072204e8ecca2/internal/transport/paths.go)). Поэтому примерно через минуту после того, как трафик к пиру стих, его путь меняется с `DIRECT` на `DERP`: следующий пакет ушёл бы через DERP, пока прямой путь ищется заново. У выключенного или спящего узла ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.ru.md)) транспорта нет, и все его пиры — `NONE`.

`active` (поле 8) в вердикт не входит: это отдельный флаг апстрима, на линии 1.15 — «с пиром есть сессия WireGuard моложе 180 с». `derpRegionCode` известен и до трафика (домашний DERP пира), поэтому отдаётся при любом пути.

### 2.3 Свежесть

| Канал | Что в полях пути |
|---|---|
| `GetTailscaleStatus` | Состояние на момент запроса: `Client.Snapshot`, а по каждому пиру `PeerPath` и счётчики — читаются на каждый вызов |
| `SubscribeTailscaleStatus` | То же на момент последнего события: новое состояние узла или новая карта сети, смена exit-node, событие Taildrop. Смена пути события не даёт, тика нет — поля могут отставать до следующего события |

Сигнала о смене пути библиотека не даёт: транспорт пишет её только в debug-лог, а клиент публикует снимок при смене своего состояния или карты сети. Потому опрос по запросу, частоту задаёт вкладка.

### 2.4 Ошибки

| Код | Когда |
|---|---|
| `NotFound` | Тега нет среди endpoint'ов |
| `InvalidArgument` | Endpoint не Tailscale |
| `FailedPrecondition` | Сервис не запущен; endpoint ещё не стартовал. Endpoint, у которого не удался старт, отвечает статусом `Failed` ([175](../175-TAILSCALE_STATE_RECOVERY/SPEC.ru.md)) |
| `Unimplemented` | Сборка без `with_lx_command` или ядро старше lx.12-rc.2 |

Ответ — полный `TailscaleEndpointStatus` с `self`, `exitNode`, `userGroups`, тем же конвертером, что в потоке: диагностике не нужно склеивать два источника.

### 2.5 CLI

`sing-box api tailscale peers [--endpoint тег]` (тег `with_lx_command`) — таблица `PEER IP ONLINE PATH VIA HANDSHAKE RX TX`; `VIA` — адрес прямого пути (с домашним регионом в скобках), relay или код DERP-региона. Ниже — строка `Health`, если предупреждения есть. Endpoint выбирается как у остальных подкоманд `tailscale`.

### 2.6 libbox

`CommandClient.GetTailscaleStatus(endpointTag) (TailscaleEndpointStatus, error)`. У `TailscalePeer` — `Path` строкой (`"direct"` / `"peer_relay"` / `"derp"` / `""`), `Endpoint`, `PeerRelay`, `DERPRegionCode`, `LastHandshake`; у `TailscaleEndpointStatus` — `Health []string` (на линии 1.14 `Health() StringIterator`). Те же поля заполняются и в объектах потока.

## 3. Реализация

- `adapter/tailscale_status_lx.go`: константы `TailscalePeerPath*` и интерфейс `TailscaleStatusProvider`; поля в `adapter/tailscale.go` — `lx:`-блоки.
- `protocol/tailscale/status_lx.go`: `TailscaleStatus()` (ошибка до старта) и `fillTailscalePeerPath` — вердикт. Сборщик у потока и запроса общий, апстримный `convertStatus` в `status.go`; `lx:`-строки там — `Health` и вызов `fillTailscalePeerPath`.
- Форк `sing-tailscale`: `lx.go` (`Client.PeerPath`, `Snapshot.Warnings`), `internal/transport/path_lx.go` (выбор транспорта), `internal/engine/path_lx.go` (время последнего хендшейка), `internal/controlclient/health_lx.go` (сообщения сервера управления).
- `health` — это `Snapshot.Warnings`: сообщения сервера управления, которые приходят с картой сети, exit-node, которым нельзя пользоваться (`exit node unavailable: …`), неудачная проверка Tailnet Lock (`locked out by Tailnet Lock: …`), включённый Tailnet Lock, когда у узла нет данных для проверки подписей (`Tailnet Lock signatures cannot be checked, unsigned nodes are not filtered out`). Отвергнутый auth key там тоже есть, `auth key rejected: <ответ сервера>`, пока вход не удастся или не дадут другой ключ ([149](../149-TAILSCALE_LOGIN_TOGGLE/SPEC.ru.md) §3).
- `daemon/started_service_tailscale_lx.go`: обработчик (`resolveTailscaleEndpoint` даёт `NotFound`/`InvalidArgument`); `_stub.go` — `Unimplemented`; `daemon/tailscale_path_lx.go` — маппинг в enum без тега (его зовёт апстримный конвертер потока). В `started_service.go` — `lx:`-блок в `tailscalePeerToProto` и строка `Health`.
- libbox: `command_client_tailscale_lx.go` (вызов, маппинг enum → строка), `lx:`-блоки в `command_types_tailscale.go`.
- CLI: `cmd/sing-box/cmd_api_tailscale_peers_lx.go`.

Стоимость запроса: одно чтение готового снимка и короткий лок каждого пира ради его пути и сессии. Для десятков пиров незаметно; выполняется только по запросу.

## 4. Границы

- Тика в потоке нет (решение владельца).
- `Connection.tailscalePeerID` (к какому пиру идёт соединение) — следующая спека, после ресинка daemonpb у лаунчера.
- Вердикты «быстро/медленно», история переключений, счётчики по путям, имя пира в соединении — уровень потребителя.
- Пина конкретного endpoint'а на пир у Tailscale нет, и без правки библиотеки он не появится.

## 5. Критерии приёмки

1. Юнит вердикта над `tailscale.PeerPath` (`TestFillTailscalePeerPath_LX`): direct (в т.ч. у пира, которому ещё не слали), peer relay, DERP, none, регион неизвестен. Сообщения сервера управления — `TestHealthPatches` в форке.
2. daemon: полный статус с путём/регионом/хендшейком у `exitNode` и пиров; `NotFound` / `InvalidArgument` / `FailedPrecondition`.
3. libbox-клиент: проброс тега, строки пути, `Health()`.
4. Живой прогон на tailnet (лаунчер после rc.2): пир с прямым путём показывает `direct ip:port`, пир за DERP — `derp <регион>`. На линии 1.14 `TS_DEBUG_NEVER_DIRECT_UDP` переводит все пути в `derp`; `sing-tailscale` переменных `TS_*` не читает.
