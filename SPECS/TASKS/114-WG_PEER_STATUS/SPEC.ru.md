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

> **Линия 1.15 с 2026-12-24** (WireGuard — `sing-wireguard`, Tailscale — `sing-tailscale`: [SPEC 155, ход работы](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md#5a-ход-работ)). Числа даёт само соединение ([`link_lx.go`](../../../transport/wireguard/link_lx.go)), а не дамп uapi; рукопожатия и keepalive, как прежде, учитываются. Ключи переживают сон, поэтому рукопожатие, сделанное до него, показывается, пока сессия действительна, а потом считается прошлым; счётчики трафика сессии начинаются заново с каждым пробуждением (SPEC 145).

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

`device.Down()` в wireguard-go уничтожает ключевые пары, но не трогает время последнего хендшейка и счётчики rx/tx. Поэтому ядро считает статус по сессиям ([145 §1–2](HISTORY.md#task-145)):

- сессия начинается при сборке устройства и заново при каждом `Up` после `Down`: включение тумблером, пробуждение после сна по простою (и AWG-guard), пробуждение сети после паузы (на Android — после выключения экрана);
- `Up` уже поднятого устройства сессию не начинает;
- хендшейк старше начала сессии отдаётся как `0`;
- пока устройство лежит (`asleep`, `disabled` поверх живого устройства), ответ не меняется: видны хендшейк и счётчики прошлой сессии. Новая сессия начинается в момент `Up`, а не `Down`;
- пересборка устройства (`torn_down` → сборка, ленивая сборка [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md)) начинает с нулевых счётчиков, у неё `session*` равны итогу устройства;
- если `Up` упал, снимок остаётся: устройство лежит, хендшейка нет, `0` верен. Повторный `Resume` сессию заново не начинает.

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
| `endpoint` | `ip:port`, на который устройство шлёт пакеты пиру. Задан `address` — это он; не задан (сервер) — адрес первого прошедшего проверку пакета, обновляется при roaming. Это последний известный адрес, а не признак связи: после ухода пира он остаётся. За NAT — внешний адрес NAT, через detour или relay — адрес промежуточного узла. Пусто, пока адрес неизвестен |
| `lastHandshakeUnix` | Unix-секунды последнего завершённого хендшейка текущей сессии (§2); `0` — в этой сессии хендшейка не было. Нулевое время ядро отдаёт как `0`, а не отрицательным Unix |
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

Порядок конфига, стабильный между опросами. Дамп UAPI идёт по map, ядро пересортировывает его по конфигу; пир, которого нет в конфиге (не должно случаться), идёт в конце.

### 3.6. libbox

`CommandClient.GetWireGuardStatus(tag) (WireGuardEndpointStatus, error)`. У структуры `EndpointTag`, `EndpointState`, `IdleSinceSeconds` и `Peers []PeerStatus` (на линии 1.14, где libbox собирает gomobile, — объект с итератором `Peers()`). `PeerStatus` несёт те же семь полей: `PublicKey`, `Endpoint`, `LastHandshakeUnix`, `RxBytes`, `TxBytes`, `SessionRxBytes`, `SessionTxBytes`.

### 3.7. CLI

`sing-box api peers [тег]` (`--url` или `BOX_API_URL`, `--secret` или `BOX_API_SECRET`). Колонки: `ENDPOINT STATE PEER ADDRESS HANDSHAKE RX (TOTAL) TX (TOTAL)` — байты сессии, в скобках итог устройства. Без тега команда обходит узлы, которые `GetOutbounds` отдаёт с типом `wireguard` (WG и AWG; у endpoint'а Tailscale `endpointState` тоже есть, но пиров WG нет), и зовёт `GetWireGuardStatus` по каждому. Ключ в `PEER` сокращён как в логах wireguard-go (символы 0–3 и 39–42 base64, `fIrJ…Gmz4`). Хендшейка нет — `never`. Endpoint без устройства — строка с `-` в колонке пира. Ошибка gRPC по любому тегу прерывает команду.

## 4. Как устроено

- Источник — `device.IpcGet()`; сабмодуль wireguard-go и амнезия-код не меняются, правка в нашем слое `transport/wireguard`.
- `transport/wireguard/peer_status_lx.go`: `PeerStatuses()` читает дамп под `stateAccess` (тем же мьютексом `Close` и `Teardown` освобождают устройство), разбирает блоки пиров, применяет сессию и пересортировывает по конфигу. Строки уровня устройства (`private_key`, AWG-ручки) идут до первого `public_key` и не читаются, `preshared_key` пропускается: секреты наружу не попадают.
- `transport/wireguard/peer_session_lx.go`: флаг `down` и снимок (момент начала, rx/tx по ключу пира). `markSessionDown` — после `Down` живого устройства, `markSessionUp` — перед `Up`, `resetSession` — в `Teardown`; `applySession` переписывает разобранный дамп в вид сессии. Вызовы помечены `// lx: SPEC 145` в `endpoint_suspended_lx.go`, `endpoint_lazy_lx.go` и `endpoint.go`: `Suspend`, `Resume`, `Teardown` ([145 §3](HISTORY.md#task-145)); и обработчик паузы: обе ветки апстримного `updateNetworkPause`.
- `protocol/wireguard/peer_status_lx.go`: при `building` возвращает nil (во время сборки транспорт пишет `device` без мьютекса), иначе делегирует транспорту.
- `adapter/peer_status_lx.go`: тип `PeerStatus` и интерфейс `PeerStatusReporter`.
- `daemon/started_service_wireguard_lx.go` — обработчик и конверсия; `_stub.go` — `Unimplemented` без тега.
- libbox: `command_types_wireguard_lx.go`, `command_client_wireguard_lx.go`; CLI: `cmd/sing-box/cmd_api_peers_lx.go`.

Вызов не будит и не собирает устройство и на горячий путь не влияет: `IpcGet` идёт только по запросу. `TransferTotals()` тика простоя [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) читает сырые счётчики, сессия его не трогает.

## 5. Потребителям

Кто потребляет: LxBox (libbox), лаунчер и любой клиент `lxd` (gRPC), оператор сервера (CLI). Полное руководство со сценариями — запись [114 consumers](HISTORY.md#task-114-consumers); здесь его выжимка.

- **Как получать.** Только pull: потоки `SubscribeOutbounds`/`SubscribeGroups` статус пиров не несут. Список узлов — `GetOutbounds` по непустому `endpointState`; окно одного узла опрашивает `GetWireGuardStatus(tag)` раз в 1–5 с, пока открыто, в фоне не опрашивать. На `Unimplemented` показывать узел по `endpointState` без пиров.
- **Вердикт «на связи»** выводится из `endpointState`, `lastHandshakeUnix` и роста rx между опросами. Опора — тайминги WireGuard: ключ живёт до 180 с (`reject_after_time`), при трафике хендшейк повторяется каждые ~120 с. При `age = now − lastHandshakeUnix`:

  | Условие | Показывать |
  |---|---|
  | `peers` пуст | по `endpointState`: «не поднят» / «поднимается» / «спит» / «выключен» / «остановлен» |
  | `lastHandshakeUnix == 0` | «ещё не подключался» (сразу после включения или пробуждения — «подключается») |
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

- Провод WG/AWG и сабмодуль `wireguard-go` не меняются.
- Имён у пиров нет: поле `name` в `WireGuardPeer` потребовало бы правки апстримного `option/wireguard.go`; отложено до явной необходимости.
- Ядро не вычисляет «жив/не жив» и не хранит историю.
- Tailscale — отдельный `GetTailscaleStatus` ([115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.ru.md)).
- `GetOutbounds`, `GroupItem` и `SubscribeOutbounds` пиров не несут.

## 7. Чем проверено

- Юниты `transport/wireguard/peer_status_lx_test.go`: разбор дампа (base64-ключ, порядок по конфигу, нули у пира без хендшейка, ни `private_key`, ни `preshared_key` в результате); `applySession` (без снимка, после `Resume`, хендшейк до начала сессии → `0`, вычитание по ключу); `markSession*` (`Up` без `Down` сессию не начинает, `resetSession` всё забывает) ([114 §5](HISTORY.md#task-114), [145 §4](HISTORY.md#task-145)).
- Живой юнит `TestPeerStatuses_serverLearnsEndpoint` (на линии 1.14 под `with_gvisor`) на паре endpoint'ов через loopback: серверный пир без `address` выучивает адрес `127.0.0.1:*`, время хендшейка и rx; `Suspend` оставляет прошлую сессию, `Resume` даёт хендшейк `0` и `sessionRxBytes == 0`, после трафика новый хендшейк не раньше `Resume`; закрытый endpoint отдаёт nil. На линии 1.15 ещё `TestPeerStatuses_networkWakeStartsSession` (`peer_status_pause_lx_test.go`): та же пара через настоящий менеджер паузы — пока сеть на паузе, видна прошлая сессия, после пробуждения хендшейк `0` и `sessionRxBytes == 0`, после трафика хендшейк новый; без вызовов в `updateNetworkPause` красный.
- `daemon/started_service_wireguard_lx_test.go`: состояние и пиры, пустой список у endpoint'а без устройства, коды `NotFound` / `InvalidArgument` / `FailedPrecondition`. libbox `command_types_wireguard_lx_test.go`: проброс тега, список пиров, ошибка.
- Пакеты `transport/wireguard`, `protocol/wireguard`, `daemon`, `experimental/libbox` идут в lx-ci.
- Живой стенд на двух бинарях (сервер с пиром без `address`, клиент; AWG-конфиг владельца в rc.1, пара WG в rc.2): `api peers` до клиента, после трафика с обеих сторон и после остановки клиента — адрес остаётся, возраст хендшейка растёт ([114, отчёт](HISTORY.md#task-114-implementation-report)).

## 8. Зона конфликтов при синке

- `daemon/started_service.proto` и `started_service.pb.go` — если апстрим добавит сообщения в конец proto или займёт номер 7 в `GroupItem`; при конфликте регенерировать (шум protogen в других `pb.go` и в gvisor откатывать).
- `transport/wireguard/endpoint.go`, `endpoint_suspended_lx.go`, `endpoint_lazy_lx.go` — вызовы `// lx: SPEC 145` в `Suspend`/`Resume`/`Teardown` и в обработчике паузы (`updateNetworkPause`); если апстрим перестроит подъём и остановку устройства, проверить, что каждый `Down` живого устройства и каждый следующий `Up` по-прежнему проходят через `markSessionDown`/`markSessionUp`.

## 9. Открыто

- Проверка на устройстве (LxBox, лаунчер): тумблер выкл/вкл в пределах минуты — сразу после включения `lastHandshakeUnix == 0`, сессия около нуля, после хендшейка время новое; то же для сна по простою и пробуждения по dial ([145 §4](HISTORY.md#task-145) п. 4).
- Устаревшие комментарии в коде: шапки `transport/wireguard/peer_status_lx.go` и `protocol/wireguard/peer_status_lx.go` говорят «for GetOutbounds», хотя пиры с rc.2 отдаются только через `GetWireGuardStatus`. На поведение не влияет; поправить при следующей правке области.
- В руководстве потребителя ([114 consumers §1](HISTORY.md#task-114-consumers)) колонки CLI названы `RX TX`; в коде — `RX (TOTAL)`/`TX (TOTAL)`, как в §3.7.
