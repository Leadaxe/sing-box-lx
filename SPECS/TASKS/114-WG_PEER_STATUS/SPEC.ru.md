# SPEC: 114 — WG_PEER_STATUS

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — состояние WG/AWG-endpoint'а и каждого его пира по унарному запросу `GetWireGuardStatus(tag)` |
| Статус | D (done) — в релизах с `v1.14.2-lx.12`, статус по сессиям — с `v1.14.4-lx.27`; юниты, живой юнит на паре endpoint'ов и стенд на двух бинарях зелёные; на устройстве (LxBox, лаунчер) не проверялось |
| Build-tag | ядро (`adapter`, `transport/wireguard`, `protocol/wireguard`) — без тега, без вызова ничего не делает; RPC, libbox-вызов и CLI — `with_lx_command`; живой юнит — без тега на линии 1.15 |
| Связано | [FEATURE 006](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md), [FEATURE 008](../../FEATURES/008-ENERGY/FEATURE.ru.md) (сон и тумблер), [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md) (`endpointState`), [106](../106-WG_ENDPOINT_TOGGLE/SPEC.ru.md) (тумблер, `disabled`), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) (сон по простою), [071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.ru.md) (пауза сети), [115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md) (тот же паттерн для Tailscale) |
| Собрана из | [114](HISTORY.md#task-114) (2026-10), [145](HISTORY.md#task-145) (2026-11) |

Задача собирает всё, что делалось по статусу пиров WG/AWG: сам вызов `GetWireGuardStatus` ([114](HISTORY.md#task-114)) и статус по сессиям после выключения, сна и паузы сети ([145](HISTORY.md#task-145), меняет контракт 114 §2.1–2.3). Новые правки области идут сюда же: новое поведение — правкой этого SPEC.md и записью в [HISTORY.md](HISTORY.md), а не новым номером (решение владельца 2026-12-08).

## Оглавление

- [1. Что делает ядро](#1-что-делает-ядро)
- [2. Сессия пира](#2-сессия-пира)
- [3. Контракт RPC](#3-контракт-rpc)
- [4. Как устроено](#4-как-устроено)
- [5. Потребителям](#5-потребителям)
- [6. Границы](#6-границы)
- [7. Чем проверено](#7-чем-проверено)
- [8. Зона конфликтов при синке](#8-зона-конфликтов-при-синке)
- [9. Открыто](#9-открыто)

## 1. Что делает ядро

`GetWireGuardStatus(tag)` отдаёт по одному WG/AWG-endpoint'у состояние устройства, время простоя и список пиров: публичный ключ, последний известный адрес, время последнего хендшейка текущей сессии, счётчики трафика всего и за сессию. Так видно, прошёл ли хендшейк с пиром, а сервер с пирами без `address` узнаёт, подключался ли клиент и откуда ([114 §1](HISTORY.md#task-114)).

Ядро отдаёт сырые факты и вердикт «на связи» не выносит: порог зависит от таймингов, у AWG они бывают диапазонами, поэтому его выводит потребитель (§5).

Принцип размещения — решение владельца 2026-10-07: у каждого типа endpoint'а свой унарный запрос статуса, `GetOutbounds` остаётся списком узлов. У WG/AWG-узла в `GetOutbounds` есть только `endpointState` и `idleSinceSeconds`, пиров там нет. Для Tailscale тот же паттерн — `GetTailscaleStatus` ([115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md)). Прежняя форма с пирами в `GroupItem` (rc.1) — в [записи 114](HISTORY.md#task-114-history).

## 2. Сессия пира

Статус считается по сессиям, чтобы только что включённый узел не показывал вчерашний трафик ([145 §1–2](HISTORY.md#task-145)):

- сессия начинается при сборке устройства и заново каждый раз, когда туннель открывает сокет после сна: включение тумблером, пробуждение после сна по простою, возвращение сети после паузы (на Android — после выключения экрана). Смена сети без паузы и самолечение ([041](../041-WG_HANDSHAKE_GIVEUP_REBIND/SPEC.ru.md)) сокет переоткрывают, но сессию не начинают;
- счётчики трафика сессии идут с нуля;
- ключи сон переживают, поэтому хендшейк, сделанный до начала сессии, отдаётся, пока они годны (180 с, на AWG 3.x — верхняя граница `reject_after_time`), а потом — как `0`;
- пока туннель лежит (`asleep`, `disabled` поверх живого устройства), видны хендшейк и счётчики прошлой сессии. Новая сессия начинается в момент пробуждения, а не засыпания;
- пересборка устройства (`torn_down` → сборка, ленивая сборка [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md)) начинает с нулевых счётчиков и без хендшейка, у неё `session*` равны итогу устройства;
- если пробуждение сорвалось, потому что сокет не открылся, повторное сессию заново не начинает.

На линии 1.14 (`wireguard-go`) сон уничтожает ключи, и любой хендшейк старше начала сессии отдаётся как `0`.

## 3. Контракт RPC

### 3.1. Proto

Сообщения — в хвостовом `lx:`-блоке `daemon/started_service.proto`, RPC — в `lx:`-блоке сервиса.

```proto
rpc GetWireGuardStatus(WireGuardStatusRequest) returns (WireGuardEndpointStatus) {}

message WireGuardStatusRequest {
  string tag = 1;                 // тег endpoint'а из конфига
}

message WireGuardEndpointStatus {
  string endpointTag = 1;
  string endpointState = 2;       // то же значение, что GroupItem.endpointState
  int64 idleSinceSeconds = 3;     // секунд с последнего dial'а; 0, пока активен
  repeated PeerStatus peers = 4;  // в порядке конфига; пусто без устройства
}

message PeerStatus {
  string publicKey = 1;
  string endpoint = 2;
  int64 lastHandshakeUnix = 3;
  int64 rxBytes = 4;
  int64 txBytes = 5;
  int64 sessionRxBytes = 6;
  int64 sessionTxBytes = 7;
}
```

В `GroupItem` номер 7 зарезервирован (`reserved 7`): там было поле `peers` из rc.1.

### 3.2. Поля

| Поле | Смысл |
|---|---|
| `endpointState`, `idleSinceSeconds` | Состояние устройства и простой, как в `GroupItem` ([097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md), [106](../106-WG_ENDPOINT_TOGGLE/SPEC.ru.md)): `never_built`, `building`, `up`, `asleep`, `torn_down`, `down`, `disabled`. Едут в ответе, чтобы пустой `peers` объяснялся без второго вызова |
| `publicKey` | base64, та же строка, что `public_key` пира в конфиге; идентификатор пира. Имён у пиров нет |
| `endpoint` | `ip:port`, на который устройство шлёт пакеты пиру. Задан `address` — это он; не задан (сервер) — адрес первого прошедшего проверку пакета, обновляется при roaming. Если в `address` домен, поле пусто до первого ответа сервера, дальше — адрес, который ответил. Это последний известный адрес, а не признак связи: после ухода пира он остаётся. За NAT — внешний адрес NAT, через detour или relay — адрес промежуточного узла. Пусто, пока адрес неизвестен |
| `lastHandshakeUnix` | Unix-секунды последнего завершённого хендшейка текущей сессии или более ранней, чьи ключи ещё годны (§2); `0` — такого нет. Нулевое время ядро отдаёт как `0`, а не отрицательным Unix |
| `rxBytes`, `txBytes` | Счётчики устройства с момента сборки, служебный трафик (хендшейки, keepalive) включён. Обнуляются только пересборкой; сон, выключение и пауза их не трогают |
| `sessionRxBytes`, `sessionTxBytes` | То же с начала текущей сессии. Без снимка (сессия с момента сборки) равны итогу. Если итог меньше снимка, счёт идёт с нуля, а не уходит в переполнение. На ядре старше `lx.27` — `0` |

### 3.3. Когда список пуст

Устройства нет: `never_built`, `torn_down`, `down`, а также `building` — на время сборки снимок пропускается. У `disabled` список есть, если устройство под ним живое, и пуст, если оно разобрано. У `asleep` список есть (§2). Причину пустого списка объясняет `endpointState` того же ответа ([114 §2.3](HISTORY.md#task-114)).

### 3.4. Ошибки

| Код | Когда |
|---|---|
| `NotFound` | Тега нет среди endpoint'ов; outbound с таким тегом тоже даёт `NotFound` |
| `InvalidArgument` | Endpoint не WG/AWG (например, Tailscale). Проверка по интерфейсу `adapter.PeerStatusReporter`, не по строке типа |
| `FailedPrecondition` | Сервис не запущен |
| `Unimplemented` | Сборка без `with_lx_command` или ядро старше `lx.12-rc.2` |

### 3.5. Порядок пиров

Порядок конфига, стабильный между опросами: соединение держит своих пиров в этом порядке.

### 3.6. libbox

`CommandClient.GetWireGuardStatus(tag) (WireGuardEndpointStatus, error)`. У структуры `EndpointTag`, `EndpointState`, `IdleSinceSeconds` и `Peers []PeerStatus` (на линии 1.14, где libbox собирает gomobile, — объект с итератором `Peers()`). `PeerStatus` несёт те же семь полей: `PublicKey`, `Endpoint`, `LastHandshakeUnix`, `RxBytes`, `TxBytes`, `SessionRxBytes`, `SessionTxBytes`.

### 3.7. CLI

`sing-box api peers [тег]` (`--url` или `BOX_API_URL`, `--secret` или `BOX_API_SECRET`). Колонки: `ENDPOINT STATE PEER ADDRESS HANDSHAKE RX (TOTAL) TX (TOTAL)` — байты сессии, в скобках итог устройства. Без тега команда обходит узлы, которые `GetOutbounds` отдаёт с типом `wireguard` (WG и AWG; у endpoint'а Tailscale `endpointState` тоже есть, но пиров WG нет), и зовёт `GetWireGuardStatus` по каждому. Ключ в `PEER` сокращён как в логах WireGuard (символы 0–3 и 39–42 base64, `fIrJ…Gmz4`). Хендшейка нет — `never`. Endpoint без устройства — строка с `-` в колонке пира. Ошибка gRPC по любому тегу прерывает команду.

## 4. Как устроено

- Источник — наше соединение между модулем WireGuard и сокетом, [`link_lx.go`](../../../transport/wireguard/link_lx.go): через него проходит каждая датаграмма в обе стороны. Оно считает байты каждого пира (`rx`, `tx`: данные, хендшейки, keepalive, на AWG ещё и пачку маскировки), помнит адрес последнего аутентифицированного пакета и время, когда установилась сессия (`OnSession`). Дампа uapi нет, секреты к статусу и близко не попадают.
- `Link.PeerStatuses()` читает это из атомиков, без локов жизненного цикла; годны ли ещё ключи, говорит `peer.Active()` модуля.
- Сессия: `Link.Suspend` ставит отметку, следующий `Link.Start` делает снимок (момент, rx/tx по пирам). Через эти два вызова идут все пути вниз и вверх — тик простоя, тумблер, `on_demand`, пауза сети в апстримном `updateNetworkPause`, — поэтому расставлять вызовы в апстримном коде не нужно.
- `protocol/wireguard/peer_status_lx.go`: при `building` возвращает nil, иначе спрашивает туннель; без туннеля ответ — nil ([`tunnel_lx.go`](../../../protocol/wireguard/tunnel_lx.go)).
- `adapter/peer_status_lx.go`: тип `PeerStatus` и интерфейс `PeerStatusReporter`.
- `daemon/started_service_wireguard_lx.go` — обработчик и конверсия; `_stub.go` — `Unimplemented` без тега.
- libbox: `command_types_wireguard_lx.go`, `command_client_wireguard_lx.go`; CLI: `cmd/sing-box/cmd_api_peers_lx.go`.

Вызов не будит и не собирает устройство и к горячему пути добавляет только счётчики. `TransferTotals()` тика простоя [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) читает сырые счётчики, сессия его не трогает.

## 5. Потребителям

Кто потребляет: LxBox (libbox), лаунчер и любой клиент `lxd` (gRPC), оператор сервера (CLI). Полное руководство со сценариями — запись [114 consumers](HISTORY.md#task-114-consumers); здесь его выжимка.

- **Как получать.** Только pull: потоки `SubscribeOutbounds`/`SubscribeGroups` статус пиров не несут. Список узлов — `GetOutbounds` по непустому `endpointState`; окно одного узла опрашивает `GetWireGuardStatus(tag)` раз в 1–5 с, пока открыто, в фоне не опрашивать. На `Unimplemented` показывать узел по `endpointState` без пиров.
- **Вердикт «на связи»** выводится из `endpointState`, `lastHandshakeUnix` и роста rx между опросами. Опора — тайминги WireGuard: ключ живёт до 180 с (`reject_after_time`), при трафике хендшейк повторяется каждые ~120 с. При `age = now − lastHandshakeUnix`:

  | Условие | Показывать |
  |---|---|
  | `peers` пуст | по `endpointState`: «не поднят» / «поднимается» / «спит» / «выключен» / «остановлен» |
  | `lastHandshakeUnix == 0` | «ещё не подключался» (сразу после включения или пробуждения с истёкшей сессией — «подключается») |
  | `age ≤ 180 с` | «на связи» |
  | `age > 180 с`, rx растёт | «на связи» |
  | `age > 180 с`, rx стоит | «нет активной сессии (последний хендшейк N мин назад)» |

  Если у AWG-endpoint'а задан `reject_after_time` (числом или диапазоном `"min-max"`), берётся его верхняя граница вместо 180 с. Чтобы тихий пир не выглядел пропавшим, на одной из сторон нужен `persistent_keepalive_interval`.
- **Хендшейк не проходит:** `up`, `txBytes` растёт, `rxBytes` стоит, `lastHandshakeUnix` `0` или старый — показывать «сервер не отвечает».
- **Адрес** у сервера показывать только вместе с возрастом хендшейка: он не стирается после ухода клиента.
- **Скорость** — разность двух опросов; значение меньше прежнего — новая база, а не отрицательная скорость.
- **Имена** потребитель подставляет сам по таблице `publicKey → имя` из своего конфига; пира идентифицировать по ключу, не по индексу.
- **Не будить узел пробой** (`URLTestOutbound`, `GetURLViaOutbound`) ради статуса: статус пиров ничего не будит.

## 6. Границы

- Провод WG/AWG и модуль WireGuard не меняются.
- Имён у пиров нет: поле `name` в `WireGuardPeer` потребовало бы правки апстримного `option/wireguard.go`; отложено до явной необходимости.
- Ядро не вычисляет «жив/не жив» и не хранит историю.
- Tailscale — отдельный `GetTailscaleStatus` ([115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md)).
- `GetOutbounds`, `GroupItem` и `SubscribeOutbounds` пиров не несут.

## 7. Чем проверено

- Линия 1.15. `TestPeerStatusSession` ([`link_lx_test.go`](../../../transport/wireguard/link_lx_test.go)): адрес из конфига до первого пакета, счётчики после него, время хендшейка; после сна и пробуждения хендшейк по-прежнему отдаётся, а трафик сессии идёт с нуля. `TestLiveTunnel` ([`endpoint_live_lx_test.go`](../../../protocol/wireguard/endpoint_live_lx_test.go)): время хендшейка у пары endpoint'ов через тумблер и через снос. Тестом не покрыто: сервер, который узнаёт адрес пира; сессия, начатая возвращением сети; хендшейк, истёкший за время сна.
- Линия 1.14, юниты `transport/wireguard/peer_status_lx_test.go`: разбор дампа, `applySession`, `markSession*` ([114 §5](HISTORY.md#task-114), [145 §4](HISTORY.md#task-145)); живой юнит `TestPeerStatuses_serverLearnsEndpoint` под `with_gvisor`: серверный пир без `address` выучивает адрес `127.0.0.1:*`, время хендшейка и rx.
- `daemon/started_service_wireguard_lx_test.go`: состояние и пиры, пустой список у endpoint'а без устройства, коды `NotFound` / `InvalidArgument` / `FailedPrecondition`. libbox `command_types_wireguard_lx_test.go`: проброс тега, список пиров, ошибка.
- Пакеты `transport/wireguard`, `protocol/wireguard`, `daemon`, `experimental/libbox` идут в lx-ci.
- Живой стенд на двух бинарях, линия 1.14 (сервер с пиром без `address`, клиент; AWG-конфиг владельца в rc.1, пара WG в rc.2): `api peers` до клиента, после трафика с обеих сторон и после остановки клиента — адрес остаётся, возраст хендшейка растёт ([114, отчёт](HISTORY.md#task-114-implementation-report)).

## 8. Зона конфликтов при синке

- `daemon/started_service.proto` и `started_service.pb.go` — если апстрим добавит сообщения в конец proto или займёт номер 7 в `GroupItem`; при конфликте регенерировать (шум protogen в других `pb.go` и в gvisor откатывать).
- `protocol/wireguard/endpoint.go` — если апстрим перестроит закрытие и открытие сокета, проверить, что каждый путь по-прежнему идёт через `Link.Suspend` и `Link.Start` из `transport/wireguard/link_lx.go`: снимок сессии живёт там.

## 9. Открыто

- Проверка на устройстве (LxBox, лаунчер): тумблер выкл/вкл в пределах минуты — время хендшейка остаётся, трафик сессии около нуля; после выключения дольше трёх минут `lastHandshakeUnix == 0` до нового хендшейка; то же для сна по простою и пробуждения по dial.
- Устаревшие комментарии в коде: шапка `protocol/wireguard/peer_status_lx.go` говорит «for GetOutbounds», хотя пиры с rc.2 отдаются только через `GetWireGuardStatus`; `adapter/peer_status_lx.go` говорит про дамп UAPI и про ключи, уничтоженные сном, — на линии 1.15 нет ни того, ни другого. На поведение не влияет; поправить при следующей правке области.
- В руководстве потребителя ([114 consumers §1](HISTORY.md#task-114-consumers)) колонки CLI названы `RX TX`; в коде — `RX (TOTAL)`/`TX (TOTAL)`, как в §3.7.
