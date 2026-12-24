# HISTORY — SPEC 114 WG_PEER_STATUS

Текущее состояние — [SPEC.md](SPEC.md). Здесь — полные тексты задач, из которых она собрана, новые сверху.

До 2026-12-08 каждая правка области шла своей задачей; владелец решил собрать их в одну под номером первой (114). Тексты задач 145 и прежний текст самой 114 перенесены сюда записями с якорем `task-NNN`; разделы «§N» сохранили нумерацию задачи, поэтому ссылки вида «145 §3» находят место внутри записи. Шапки записей (тип, статус) — как были на 2026-12-08. Каталогов 145 больше нет, их номера заняты строками Roadmap в [SPECS/README.md](../../README.md).

## 2026-12-24 — числа даёт соединение, хендшейк переживает сон

Линия 1.15, десятый синк с апстримом: WireGuard перешёл с `wireguard-go` на `sing-wireguard` ([SPEC 155, ход работы](../155-UPSTREAM_MIGRATION_1_15/SPEC.ru.md#5a-ход-работ)).

**Было.** Статус читался из дампа `device.IpcGet()` (`transport/wireguard/peer_status_lx.go`), сессию вели `markSessionDown` и
`markSessionUp` (`peer_session_lx.go`). Сон стирал ключи, поэтому хендшейк до пробуждения отдавался как `0`.

**Стало.** Счётчики, адрес и время хендшейка ведёт `transport/wireguard/link_lx.go`. Ключи сон переживают, и прежний
хендшейк виден, пока они годны. Пока сервер задан доменом и ещё не ответил, `endpoint` пуст.

**Тест.** `TestPeerStatusSession`. Тесты `TestPeerStatuses_serverLearnsEndpoint` и `TestPeerStatuses_networkWakeStartsSession` ушли
вместе с прежним слоем, замены им нет.

## 2026-12-22 — `api peers` без тега не спотыкается об endpoint Tailscale

**Было.** Команда брала все узлы с непустым `endpointState`. Состояние есть и у endpoint'а Tailscale,
а `GetWireGuardStatus` на него отвечает `InvalidArgument`, и команда завершалась ошибкой, не показав
пиров WG.

**Стало.** Без тега опрашиваются только узлы типа `wireguard` (WG и AWG). С тегом другого узла ошибка
прежняя.

**Тест.** `TestAPIPeersEndpointTags` в `cmd/sing-box/cmd_api_peers_lx_test.go`.

## Задачи, из которых собрана спека

| Запись | Прежнее имя | Статус | Заголовок |
|---|---|---|---|
| [145](#task-145) | `WG_PEER_SESSION_STATUS` | D | WG_PEER_SESSION_STATUS |
| [114](#task-114) | `WG_PEER_STATUS` | D | WG_PEER_STATUS |

---

<a id="task-145"></a>

## 145 — WG_PEER_SESSION_STATUS

Бывшая задача `SPECS/TASKS/145-WG_PEER_SESSION_STATUS`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | B (bug) + расширение контракта — статус пира WG/AWG после включения или пробуждения показывал хендшейк уничтоженной сессии |
| Статус | D (done) — код и юниты, живой юнит выкл/вкл на паре endpoint'ов 2026-11-01; на устройстве не проверялась; закрыта владельцем 2026-11-14 |
| Ветка | `lx` |
| Build-tag | как у [114](#task-114): ядро без тега, RPC и CLI — `with_lx_command` |
| Источник | Запрос LxBox 2026-11-01: карточка узла после выкл/вкл тумблером (SPEC 106) зелёная, хендшейк «1 min ago» |
| Связано | [114](#task-114) (контракт статуса — меняется §2.1–2.3), [106](../106-WG_ENDPOINT_TOGGLE/SPEC.md) (тумблер), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (сон по простою), [071](../071-WG_BIND_DIAL_PAUSE_DEADLOCK/SPEC.md) (пауза сети) |

### §1. Проблема

`device.Down()` в wireguard-go зовёт `peer.Stop()` → `ZeroAndFlushAll()`: ключевые пары и
состояние хендшейка стираются. `peer.lastHandshakeNano`, `rxBytes` и `txBytes` при этом не
трогаются. `PeerStatuses()` (SPEC 114) читал их из UAPI-дампа как есть, поэтому после
следующего `Up()` пир в состоянии `up` показывал хендшейк прошлой сессии. Пока тот моложе
`reject_after_time`, потребитель по правилу CONSUMERS §2 считает пира «на связи», хотя
ключей у него нет и новый хендшейк ещё не прошёл.

`Down` → `Up` бывает в трёх местах:

- тумблер SPEC 106: `SetEnabled(false)` → `Suspend`, `SetEnabled(true)` → `Resume`;
- сон по простою SPEC 020 и пробуждение по dial — те же `Suspend`/`Resume`; так же
  работает AWG-guard;
- пауза сети (`applyPauseEvent`, на Android — выключение экрана) и пробуждение сети.

### §2. Контракт

Сессия начинается при сборке устройства и заново при каждом `Up` после `Down`.

| Поле `PeerStatus` | Было | Стало |
|---|---|---|
| `lastHandshakeUnix` | последний хендшейк устройства | последний хендшейк **текущей сессии**; хендшейк старше её начала отдаётся как `0` |
| `rxBytes` / `txBytes` | счётчики устройства | без изменений: всего с момента сборки устройства |
| `sessionRxBytes` / `sessionTxBytes` (6, 7) | — | с начала текущей сессии |

Пока устройство лежит (`asleep`, `disabled` поверх живого устройства), ответ не
меняется: хендшейк и счётчики прошлой сессии видны как раньше. Новая сессия начинается
в момент `Up`, а не `Down`, поэтому спящий узел по-прежнему может показать «последняя
связь N мин назад».

Пересборка устройства (`torn_down` → сборка, ленивая сборка SPEC 097) начинает сессию с
нулевых счётчиков, у неё `session* == rx/tx`.

`Up` уже поднятого устройства (пробуждение сети без паузы перед ним) сессию не
начинает.

Форма ответа расширяется, а не меняется: в proto два новых поля, в libbox `PeerStatus` —
`SessionRxBytes`, `SessionTxBytes`. Клиенты, не знающие новых полей, получают правильный
`lastHandshakeUnix` без доработки.

CLI `sing-box api peers`: колонки `RX (TOTAL)` / `TX (TOTAL)` — байты сессии, в скобках
всего.

### §3. Реализация

Апстримный код wireguard-go/amneziawg-go не меняется: правка в нашем слое
`transport/wireguard`.

- `transport/wireguard/peer_session_lx.go`: `peerSession` (флаг `down` и снимок
  `base`: момент начала и rx/tx по каждому пиру).
  - `markSessionDown` ставит флаг после `Down` живого устройства.
  - `markSessionUp` перед `Up` забирает флаг и, если он был, снимает счётчики из
    UAPI и запоминает время. Устройство в этот момент лежит, счётчики стоят, хендшейк
    до `Up` пройти не может.
  - `resetSession` при `Teardown`.
  - `applySession` в `PeerStatuses` обнуляет хендшейк старше начала сессии и считает
    `session* = total − снимок`; итог меньше снимка (без пересборки невозможен) считается
    новым началом, а не уходит в переполнение.
- `transport/wireguard/endpoint.go`: вызовы `// lx: SPEC 145` в `Suspend`, `Resume`,
  `Teardown` и обеих ветках `applyPauseEvent`; поле `session` в `Endpoint`.
- `adapter.PeerStatus`: `SessionRxBytes`, `SessionTxBytes`.
- `daemon/started_service.proto` (lx-блок `PeerStatus`): поля 6 и 7, `.pb.go`
  перегенерирован; конверсия в `daemon/started_service_wireguard_lx.go`.
- libbox `command_types_wireguard_lx.go`, CLI `cmd_api_peers_lx.go`.

`TransferTotals()` (тик простоя SPEC 020) читает сырые счётчики и не затронут.

Если `Up` упал, снимок остаётся: устройство лежит, хендшейка нет, `0` верен. Повтор
`Resume` сессию заново не начинает, флаг уже снят, а снимок по-прежнему верен.

### §4. Критерии приёмки

1. Юниты `applySession`: без снимка сессия = всё время устройства; хендшейк до начала
   сессии → 0, после — как есть; вычитание по ключу пира; пир без снимка — с нуля; итог
   меньше снимка — с нуля.
2. Юнит `markSession*`: `Up` без `Down` сессию не начинает; после `Down` — начинает;
   `resetSession` всё забывает.
3. Живой юнит на паре endpoint'ов через loopback (`TestPeerStatuses_serverLearnsEndpoint`):
   после хендшейка `Suspend` — хендшейк прошлой сессии виден; `Resume` — хендшейк `0`,
   `sessionRxBytes == 0`, всего не меньше прежнего; после трафика — новый хендшейк не
   раньше `Resume`, `0 < sessionRx < rx`.
4. На устройстве (LxBox): тумблер выкл/вкл в пределах минуты — сразу после включения
   `lastHandshakeUnix == 0`, сессия около нуля; после хендшейка время новое. То же для сна
   по простою и пробуждения по dial.

---

<a id="task-114"></a>

## 114 — WG_PEER_STATUS

Бывшая задача `SPECS/TASKS/114-WG_PEER_STATUS`; разделы сохранили её нумерацию.

| Поле | Значение |
|------|----------|
| Тип | F (feature) — состояние WG/AWG-endpoint'а и каждого его пира по запросу `GetWireGuardStatus` |
| Статус | D (done) — заведена по просьбе владельца 2026-10-07; в rc.1 отдавалась через `GetOutbounds`, по решению владельца 2026-10-07 переведена на отдельный унарный вызов (см. [HISTORY.md](#task-114-history)); юниты и живой стенд на двух бинарях зелёные; на устройстве не проверялась; закрыта владельцем 2026-11-14 |
| Ветка | `lx` |
| Build-tag | ядро (`adapter`, `transport/wireguard`, `protocol/wireguard`) — без тега, метод без вызова ничего не меняет; RPC и CLI — `with_lx_command` |
| Связано | [145](#task-145) (сессия пира: хендшейк и счётчики после `Up`), [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.md) (`endpointState`), [106](../106-WG_ENDPOINT_TOGGLE/SPEC.md) (`disabled`), [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.md) (уровни сна), [115](../115-TAILSCALE_PEER_PATH_STATUS/SPEC.md) (тот же паттерн для Tailscale) |
| Потребителям | [CONSUMERS.md](#task-114-consumers) — сценарии использования |

### §1. Назначение

Раньше ядро не отвечало на вопрос «есть ли связь с пиром». `endpointState` (SPEC 097) говорит, собрано ли устройство, но не прошёл ли хендшейк. Узнать это можно было только из `debug`-логов wireguard-go (`received handshake response`). Серверу, у пира которого нет `address`, неоткуда было узнать, подключался ли клиент и откуда.

Теперь `GetWireGuardStatus(tag)` отдаёт по WG/AWG-endpoint'у состояние устройства и список пиров: публичный ключ, текущий адрес, время последнего хендшейка, rx/tx.

Принцип размещения (решение владельца 2026-10-07): **у каждого типа endpoint'а свой унарный запрос статуса**, а `GetOutbounds` остаётся списком узлов. Для Tailscale тот же паттерн даёт `GetTailscaleStatus` (SPEC 115).

### §2. Контракт

#### §2.1. Proto

```proto
rpc GetWireGuardStatus(WireGuardStatusRequest) returns (WireGuardEndpointStatus) {}

message WireGuardStatusRequest {
  string tag = 1;                 // тег endpoint'а из конфига
}

message WireGuardEndpointStatus {
  string endpointTag = 1;
  string endpointState = 2;       // то же значение, что GroupItem.endpointState
  int64 idleSinceSeconds = 3;     // секунд с последнего dial'а; 0 пока активен
  repeated PeerStatus peers = 4;  // в порядке конфига; пусто без устройства
}

message PeerStatus {
  string publicKey = 1;         // base64, как public_key в конфиге
  string endpoint = 2;          // ip:port; пусто, пока неизвестен
  int64 lastHandshakeUnix = 3;  // 0 = в текущей сессии хендшейка не было
  int64 rxBytes = 4;            // всего с момента сборки устройства
  int64 txBytes = 5;
  int64 sessionRxBytes = 6;     // с начала текущей сессии (SPEC 145)
  int64 sessionTxBytes = 7;
}
```

Все сообщения объявлены в хвостовом `lx:`-блоке `started_service.proto`, RPC — в `lx:`-блоке сервиса. В `GroupItem` поле `peers = 7` из rc.1 **удалено**, номер зарезервирован (`reserved 7`); `endpointState` (5) и `idleSinceSeconds` (6) остаются — они нужны карточке узла в списке.

#### §2.2. Семантика полей

| Поле | Смысл |
|---|---|
| `endpointState`, `idleSinceSeconds` | Состояние устройства и простой, как в `GroupItem` (SPEC 097/106). Едут в ответе, чтобы пустой `peers` объяснялся без второго вызова |
| `publicKey` | Идентификатор пира. Имени у пира нет (в `WireGuardPeer` нет такого поля); имя по ключу подставляет потребитель из своего конфига |
| `endpoint` | Адрес, на который устройство шлёт пакеты пиру. Если в конфиге задан `address`, это он. Если не задан (серверная сторона), адрес берётся из первого прошедшего проверку пакета пира и обновляется при roaming. Это **последний известный** адрес, а не признак связи: после ухода пира он остаётся. За NAT это внешний адрес NAT; через detour/relay — адрес промежуточного узла |
| `lastHandshakeUnix` | Время последнего завершённого хендшейка **текущей сессии**. Сессия начинается при сборке устройства и при каждом `Up` после `Down` (включение тумблером, пробуждение по dial, пробуждение сети); `Down` уничтожает ключи, поэтому хендшейк старше начала сессии отдаётся как `0` (SPEC 145). Ядро вердикт «подключён» не выносит: порог зависит от таймингов (у AWG они бывают диапазонами), и его вычисляет потребитель |
| `rxBytes` / `txBytes` | Счётчики устройства wireguard-go, всего с момента сборки: включают служебный трафик (хендшейки, keepalive). Обнуляются при пересборке устройства (торн-даун уровня 3, ленивая сборка); `Down` их не обнуляет |
| `sessionRxBytes` / `sessionTxBytes` | То же с начала текущей сессии (SPEC 145). После пересборки равны `rxBytes`/`txBytes` |

#### §2.3. Когда список пуст

У endpoint'а нет устройства: `never_built`, `torn_down`, `down`, а также `building` (на время сборки снимок пропускается). Причину объясняет `endpointState` в том же ответе.

У `asleep` и `disabled` поверх живого устройства список есть: пока устройство лежит, отдаются хендшейк, счётчики и адрес прошлой сессии. При `Up` начинается новая сессия: хендшейк `0`, `session*` с нуля (SPEC 145).

#### §2.4. Ошибки

| Код | Когда |
|---|---|
| `NotFound` | Тега нет среди endpoint'ов (outbound с таким тегом тоже даёт `NotFound`) |
| `InvalidArgument` | Endpoint не WG/AWG (например, Tailscale) — проверяется по интерфейсу `PeerStatusReporter`, не по строке типа |
| `FailedPrecondition` | Сервис не запущен |
| `Unimplemented` | Сборка без `with_lx_command` или ядро старше lx.12-rc.2 |

#### §2.5. Порядок пиров

Порядок пиров в конфиге. Дамп UAPI идёт по map, поэтому ядро пересортировывает его по конфигу.

#### §2.6. CLI

`sing-box api peers [тег]` (тег `with_lx_command`) показывает таблицу с колонками `ENDPOINT STATE PEER ADDRESS HANDSHAKE RX (TOTAL) TX (TOTAL)`: байты текущей сессии, в скобках всего (SPEC 145). Без тега обходит все endpoint'ы, у которых `GetOutbounds` показывает `endpointState`, и зовёт `GetWireGuardStatus` по каждому. Ключ в колонке `PEER` сокращён так же, как в логах wireguard-go (`fIrJ…Gmz4`), чтобы строку можно было сопоставить с логом. Endpoint без устройства выводится строкой с `-` в колонке пира. Неизвестный тег и тег не-WG — ошибка gRPC.

#### §2.7. libbox

`CommandClient.GetWireGuardStatus(tag) (*WireGuardEndpointStatus, error)`; у объекта `EndpointTag`, `EndpointState`, `IdleSinceSeconds` и геттер `Peers() PeerStatusIterator` (gomobile не передаёт срезы структур). `OutboundGroupItem.Peers()` из rc.1 удалён.

### §3. Реализация

- `adapter/peer_status_lx.go`: тип `PeerStatus` и интерфейс `PeerStatusReporter`.
- `transport/wireguard/peer_status_lx.go`: `Endpoint.PeerStatuses()` под `pauseOpAccess` (тем же мьютексом `Close` и `Teardown` освобождают устройство) зовёт `device.IpcGet()`, разбирает блоки пиров, применяет сессию (`peer_session_lx.go`, SPEC 145) и пересортировывает их по конфигу. Строки уровня устройства (`private_key`, AWG-ручки) идут до первого `public_key` и не читаются; `preshared_key` пропускается. Секреты наружу не попадают.
- `protocol/wireguard/peer_status_lx.go`: при `building` возвращает nil (во время сборки транспорт пишет `device` без мьютекса), иначе делегирует транспорту.
- `daemon/started_service_wireguard_lx.go`: обработчик `GetWireGuardStatus` и конверсия (нулевое время хендшейка → `0`, а не отрицательный Unix); `daemon/started_service_wireguard_lx_stub.go` — `Unimplemented` для сборки без тега. `GetOutbounds` пиров больше не заполняет.
- libbox: `command_types_wireguard_lx.go` (объект ответа, `PeerStatus`, итератор), `command_client_wireguard_lx.go` (вызов).
- CLI: `cmd/sing-box/cmd_api_peers_lx.go`.

Вызов не будит и не собирает устройство, на горячий путь не влияет: `IpcGet` выполняется только по запросу.

### §4. Границы

- Провод WG/AWG и сабмодуль `wireguard-go` не меняются.
- Имён у пиров нет; поле `name` в `WireGuardPeer` потребовало бы правки апстримного `option/wireguard.go` и отложено до явной необходимости (имена в логах ядра).
- Порог «жив/не жив» ядро не вычисляет — см. [CONSUMERS.md](#task-114-consumers) §2.
- Tailscale-endpoint — отдельный вызов `GetTailscaleStatus` (SPEC 115).
- Поток `SubscribeOutbounds` и `GroupItem` статус пиров не несут.

### §5. Критерии приёмки

1. Юнит разбора дампа: base64-ключ, порядок по конфигу, нули у пира без хендшейка, ни `private_key`, ни `preshared_key` в результате.
2. Живой юнит на паре настоящих endpoint'ов через loopback: у серверного пира без `address` до трафика адреса и хендшейка нет, после — адрес `127.0.0.1:*`, время хендшейка и rx > 0; закрытый endpoint отдаёт nil.
3. `GetWireGuardStatus` (daemon): состояние и пиры у WG; пустой список и состояние у endpoint'а без устройства; `NotFound` / `InvalidArgument` / `FailedPrecondition`. libbox-клиент: проброс тега, итератор, ошибка.
4. Живой стенд на собранном бинаре: серверный и клиентский WG-конфиг на loopback; `sing-box api peers` до клиента, после трафика (обе стороны) и после остановки клиента; `GetOutbounds` без пиров.
5. Проверка на устройстве (LxBox, лаунчер) — после выпуска.

<a id="task-114-history"></a>

### Хронология (бывший HISTORY.md задачи)

Актуальный контракт — в [SPEC.md](#task-114); здесь только «как было и почему переделали».

---

#### rc.1 (2026-10-07, утро) — пиры внутри `GetOutbounds`

`GroupItem.peers = 7` заполнялся в `GetOutbounds` у каждого WG/AWG-узла; libbox — `OutboundGroupItem.Peers()`; CLI `api peers` читал список узлов. Выпущено в `v1.14.2-lx.12-rc.1` (коммиты `ade25726a` … `46ed51699`).

Мотив тогда: один вызов на экран узлов, `endpointState` рядом.

#### rc.2 (2026-10-07, вечер) — отдельный `GetWireGuardStatus(tag)`

Решение владельца при обсуждении статуса пиров Tailscale: «у каждого типа endpoint'а свой запрос статуса, `GetOutbounds` остаётся списком узлов без чужих потрохов». Параллельно заведён `GetTailscaleStatus` (SPEC 115) по тому же паттерну, что `SubscribeGroups → GetGroups`, `SubscribeOutbounds → GetOutbounds`.

Что изменилось:

- поле `GroupItem.peers = 7` удалено, номер зарезервирован; `endpointState`/`idleSinceSeconds` остались;
- `WireGuardEndpointStatus` несёт состояние устройства вместе с пирами, так что пустой список объясняется тем же ответом;
- libbox: `OutboundGroupItem.Peers()` → `CommandClient.GetWireGuardStatus(tag).Peers()`;
- CLI `api peers` ходит в новый RPC (без тега — по всем endpoint'ам с `endpointState`).

Семантика полей `PeerStatus` и руководство потребителя (вердикт «на связи» выводит потребитель) не менялись. Поскольку rc.1 — пререлиз, совместимость с его потребителем не сохранялась: лаунчер (`cacd727e`, не запушен) переводится на новый вызов после rc.2.

<a id="task-114-plan"></a>

### План (бывший PLAN.md задачи)

1. **Источник данных** — `device.IpcGet()`: на каждого пира `public_key` (hex), `endpoint`, `last_handshake_time_sec/nsec`, `rx_bytes`, `tx_bytes`. Готовая точка чтения уже есть (`TransferTotals`, SPEC 020). Сабмодуль не трогается.
2. **Слои**:
   - `adapter` — тип `PeerStatus` и интерфейс `PeerStatusReporter` (новый файл, без тега);
   - `transport/wireguard` — разбор дампа под `pauseOpAccess`, пересортировка по `e.peers`, hex → base64;
   - `protocol/wireguard` — страж `building`, делегирование;
   - `daemon` — `GetWireGuardStatus` в `lx:`-блоке сервиса, сообщения `WireGuardStatusRequest` / `WireGuardEndpointStatus` / `PeerStatus` в хвостовом `lx:`-блоке proto; обработчик и `Unimplemented`-заглушка в новых файлах; `GroupItem` не трогается (поле 7 зарезервировано);
   - libbox — объект ответа и итератор в новом файле, вызов `CommandClient.GetWireGuardStatus(tag)`;
   - CLI — `sing-box api peers [тег]` в новом файле под `with_lx_command`.
3. **Конкурентность**. `Close`/`Teardown` обнуляют `device` под `pauseOpAccess`, а чтение идёт под тем же мьютексом. Сборка (`Start` после `Rebuild`) пишет `device` без мьютекса; это окно закрыто стражем `building` на протокольном слое. Начальный `Start` на старте ядра завершается до `STARTED` сервиса, поэтому вызов в него не попадает.
4. **Тесты**: разбор дампа; живая пара endpoint'ов на loopback (`with_gvisor`); daemon — обработчик с кодами ошибок; libbox — клиент; `-race`.
5. **Живой стенд**: два процесса `sing-box run` (сервер с пиром без `address` и клиент) и `sing-box api peers`.
6. **Доки**: SPEC, HISTORY, CONSUMERS, FEATURE 006, Roadmap, `lxd-grpc-api(.ru).md`, changelog.

<a id="task-114-tasks"></a>

### Чеклист (бывший TASKS.md задачи)

- [x] 1. `adapter/peer_status_lx.go`: `PeerStatus`, `PeerStatusReporter`
- [x] 2. `transport/wireguard/peer_status_lx.go`: `PeerStatuses()` под `pauseOpAccess`, разбор UAPI, порядок по конфигу, без секретов
- [x] 3. `protocol/wireguard/peer_status_lx.go`: страж `building`
- [x] 4. proto: `GetWireGuardStatus`, `WireGuardStatusRequest`, `WireGuardEndpointStatus`, `PeerStatus`; `GroupItem.peers = 7` из rc.1 → `reserved 7`; регенерация `started_service.pb.go` (шум protogen в других pb.go и gvisor откачен)
- [x] 5. daemon: обработчик `GetWireGuardStatus` + заглушка без тега; `GetOutbounds` пиров не заполняет
- [x] 6. libbox: `WireGuardEndpointStatus.Peers()`, `CommandClient.GetWireGuardStatus(tag)`; `OutboundGroupItem.Peers()` удалён
- [x] 7. CLI `sing-box api peers [тег]` через новый RPC
- [x] 8. Тесты: разбор, живая пара на loopback, daemon (коды ошибок), libbox-клиент; `go test -race` по `transport/wireguard`, `protocol/wireguard`, `daemon`, `experimental/libbox`, `cmd/sing-box` с `LX_TAGS`; `go build ./...` без тегов
- [x] 9. Живой стенд на бинаре: сервер и клиент на loopback (rc.1 — серверный AWG-конфиг владельца; rc.2 — пара WG с ключами `generate wg-keypair`)
- [x] 10. SPEC, HISTORY, CONSUMERS, PLAN, отчёт; FEATURE 006; Roadmap; `lxd-grpc-api(.ru).md`; changelog
- [ ] 11. Проверка на устройстве после выпуска rc.2 (LxBox, лаунчер) → D

<a id="task-114-implementation-report"></a>

### Отчёт о реализации (бывший IMPLEMENTATION_REPORT.md задачи)

Ветка `lx`. rc.1 выпущена с пирами в `GetOutbounds`; rc.2 (ниже) переводит их на `GetWireGuardStatus`.

#### Коммиты

| Коммит | Что |
|---|---|
| `ade25726a` | `adapter/peer_status_lx.go`; `transport/wireguard/peer_status_lx.go` (разбор UAPI под `pauseOpAccess`); `protocol/wireguard/peer_status_lx.go` (страж `building`); тесты разбора и живой пары |
| `e0b4a8575` | `started_service.proto`: `GroupItem.peers = 7` в `lx:`-блоке, `PeerStatus` в конце файла; регенерация `started_service.pb.go` |
| `11a4339e6` | `GetOutbounds` заполняет `peers`; конверсия в `daemon/started_service_peers_lx.go`; тест |
| `6e18dfbbe` | libbox: поле `peers` под `lx:`-блоком в `command_types.go`, `PeerStatus`/`PeerStatusIterator`/`Peers()` в новом файле; тест |
| `d741b90ee` | CLI `sing-box api peers [тег]` |
| `46ed51699` | SPEC, CONSUMERS, PLAN, TASKS, отчёт; FEATURE 006; Roadmap; `lxd-grpc-api(.ru).md` |

#### Файлы

- **Новые:** `adapter/peer_status_lx.go`, `transport/wireguard/peer_status_lx.go`, `protocol/wireguard/peer_status_lx.go`, `daemon/started_service_peers_lx.go`, `experimental/libbox/command_types_peers_lx.go`, `cmd/sing-box/cmd_api_peers_lx.go`; тесты `transport/wireguard/peer_status_lx_test.go`, `transport/wireguard/peer_status_live_lx_test.go` (`with_gvisor`), `daemon/started_service_peers_lx_test.go`, `experimental/libbox/command_types_peers_lx_test.go`.
- **`// lx:` правки апстрима:** `daemon/started_service.proto` (поле в существующем `lx:`-блоке `GroupItem`, сообщение в хвостовом `lx:`-блоке) + сгенерированный `started_service.pb.go`; `experimental/libbox/command_types.go` (две строки в существующих `lx:`-блоках).
- **lx-файл:** `daemon/started_service_command_lx.go` (заполнение в `GetOutbounds`).
- Сабмодули, `go.mod`, `option/` не тронуты.

#### Проверки

- `go build ./...` без тегов — ок.
- `go build` / `go vet` с `LX_TAGS` (`-checklinkname=0`) — ок; vet выдаёт только старые `possible misuse of unsafe.Pointer` в `daemon/managed_service.go` и `experimental/libbox/debug.go`.
- `go test -race` с `LX_TAGS`: `transport/wireguard`, `protocol/wireguard`, `daemon`, `experimental/libbox`, `cmd/sing-box` — зелёные; `transport/wireguard` и `experimental/libbox` без тегов — зелёные.
- Живой стенд (бинарь с `LX_TAGS`, два процесса на loopback): сервер — конфиг владельца с новыми ключами (`listen_port: 51822`, пир без `address`, `jc 6`, `jmin/jmax 40/70`, `s1–s4 20/20/60/30`, `h1–h4`, `ib chrome`, `id www.google.com`, `ip quic`, `mtu 1280`) и `services: [{type: api}]`; клиент — то же с `address/port` сервера и mixed-inbound.
  - до клиента: `🏠 🇳🇱 Daniil  up  RIpg…A1Eo  -  never  0 B  0 B`;
  - после запроса через клиент: `… 127.0.0.1:56793  1s ago  244 B  238 B`;
  - после остановки клиента: адрес тот же, `5s ago` — последний известный адрес не стирается, как и описано в CONSUMERS §3.2;
  - `api peers <неизвестный тег>` — ошибка `endpoint not found`.

#### Регенерация proto

`go run ./cmd/internal/protogen` переписал все `*.pb.go` и `sandbox_options.pb.go` в сабмодуле gvisor (шум версий плагинов). После `gofumpt` по изменённым pb.go отличия остались только в `started_service.pb.go`; правка в gvisor откачена.

#### Зона конфликтов при синке

- `daemon/started_service.proto` / `.pb.go` — если апстрим добавит сообщения в конец proto или поле 7 в `GroupItem`; при конфликте регенерировать.
- `experimental/libbox/command_types.go` — `lx:`-блоки в `OutboundGroupItem` и `outboundGroupItemListFromGRPC`, те же, что у SPEC 097.

#### Вне объёма

- Поле `name` у пира (правка апстримного `option/wireguard.go`).
- Tailscale-пиры, поток `SubscribeOutbounds`.
- Проверка на устройстве (LxBox, лаунчер) — после выпуска.

---

#### rc.2 — переезд на `GetWireGuardStatus(tag)` (2026-10-07)

Решение владельца, мотив и диф контракта — в [HISTORY.md](#task-114-history).

| Коммит | Что |
|---|---|
| `93272b057` | proto: `GetWireGuardStatus`, `WireGuardStatusRequest`, `WireGuardEndpointStatus`; `GroupItem.peers = 7` → `reserved 7`; регенерация; обработчик `daemon/started_service_wireguard_lx.go` + заглушка `_stub.go` + тест; `GetOutbounds` без пиров; libbox `command_types_wireguard_lx.go` (объект ответа) и `OutboundGroupItem` без `peers`; CLI `api peers` через новый RPC. Тем же коммитом заведён `GetTailscaleStatus` (SPEC 115) |
| `8c5e23f16` | libbox `CommandClient.GetWireGuardStatus(tag)` + тест |
| (этот) | SPEC, HISTORY, CONSUMERS, PLAN, TASKS, отчёт; FEATURE 006; Roadmap; `lxd-grpc-api(.ru).md`; changelog rc.2 |

Файлы rc.1 `daemon/started_service_peers_lx*.go` и `experimental/libbox/command_types_peers_lx*.go` переименованы в `*_wireguard_lx*.go`.

##### Проверки

- `go build ./...` без тегов; `go build` / `go vet` с `LX_TAGS` (`-checklinkname=0`) — ок, только старые `unsafe.Pointer`-предупреждения vet.
- `go test -race` с `LX_TAGS`: `daemon`, `experimental/libbox`, `cmd/sing-box` — зелёные.
- Живой стенд (бинарь с `LX_TAGS`, два процесса на loopback, ключи `sing-box generate wg-keypair`): сервер — `wg-server`, `listen_port 51830`, пир без `address`, `services: [{type: api}]`; клиент — `wg-client` с `persistent_keepalive_interval 5`, mixed-inbound, `route.final = wg-client`.
  - до клиента: `wg-server  up  3sML…CBw4  -  never  0 B  0 B`;
  - после `curl` через клиент: сервер `127.0.0.1:60666  2s ago  836 B  812 B`, клиент (`api peers wg-client`) `127.0.0.1:51830  2s ago  764 B  900 B`;
  - после остановки клиента (+6 с): адрес тот же, `9s ago` — последний известный адрес не стирается;
  - `api outbounds` показывает узлы без пиров; `api peers direct` / `api peers nope` → `NotFound`.

<a id="task-114-consumers"></a>

### Потребители (бывший CONSUMERS.md задачи)

**Задача:** [SPEC 114](#task-114) · **Фича:** [OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.md)

Для кого: LxBox (libbox/gomobile), лаунчер и любой клиент `lxd` (gRPC), оператор сервера (CLI `sing-box api`). Нужна сборка ядра с `with_lx_command`; на сборке без тега вызов `GetWireGuardStatus` отвечает `Unimplemented`.

#### 1. Где брать данные

| Канал | Вызов | Что читать |
|---|---|---|
| gRPC (`lxd`, `services: [{type: "api"}]`) | `GetWireGuardStatus(WireGuardStatusRequest{tag})` → `WireGuardEndpointStatus` | `endpointState`, `idleSinceSeconds`, `peers[]` |
| libbox (Android, Apple) | `CommandClient.GetWireGuardStatus(tag)` → `*WireGuardEndpointStatus` | `EndpointState`, `IdleSinceSeconds`, `Peers()` → `PeerStatusIterator` |
| CLI | `sing-box api peers [тег]` (`--url` или `BOX_API_URL`, `--secret` или `BOX_API_SECRET`) | таблица `ENDPOINT STATE PEER ADDRESS HANDSHAKE RX TX` |

Список узлов для экрана по-прежнему даёт `GetOutbounds`: у WG/AWG-узла там `endpointState` и `idleSinceSeconds`, пиров там нет. Окно одного узла зовёт `GetWireGuardStatus(tag)` и получает состояние, простой и пиров одним ответом. Ошибки: `NotFound` — тега нет, `InvalidArgument` — не WG/AWG, `FailedPrecondition` — сервис не запущен, `Unimplemented` — ядро без `with_lx_command` или старше lx.12-rc.2 (в этом случае показывайте узел по `endpointState` без пиров).

Поля пира:

| gRPC / libbox | Тип | Значение |
|---|---|---|
| `publicKey` / `PublicKey` | string | base64-ключ пира, тот же, что `public_key` в конфиге |
| `endpoint` / `Endpoint` | string | `ip:port`; пусто, пока адрес неизвестен |
| `lastHandshakeUnix` / `LastHandshakeUnix` | int64 | Unix-секунды последнего хендшейка текущей сессии; `0` — в этой сессии хендшейка ещё не было |
| `rxBytes`, `txBytes` / `RxBytes`, `TxBytes` | int64 | принятые и отправленные байты устройства с момента сборки, включая служебные |
| `sessionRxBytes`, `sessionTxBytes` / `SessionRxBytes`, `SessionTxBytes` | int64 | то же с начала текущей сессии (ядро новее lx.26; на старом ядре `0`) |

**Сессия** начинается при сборке устройства и заново при каждом подъёме после остановки: включение тумблером (SPEC 106), пробуждение после сна по простою, пробуждение сети после паузы (на Android — после выключения экрана). Остановка уничтожает ключи, поэтому после подъёма пир показывается как «хендшейка не было», пока не пройдёт новый (SPEC 145).

Только pull: потоки `SubscribeOutbounds`/`SubscribeGroups` статус пиров не несут. Вызов не будит спящий узел и не собирает несобранный.

#### 2. Как понять, есть ли связь

Ядро не выносит вердикт «подключён». Его выводит потребитель по трём сигналам: `endpointState`, `lastHandshakeUnix` и изменение `rxBytes` между двумя опросами.

Опора — тайминги WireGuard. Ключ сессии живёт до 180 с (`reject_after_time`). Пока идёт трафик, хендшейк повторяется каждые ~120 с (`rekey_after_time`). Без трафика хендшейк не повторяется: тихий, но исправный пир через 3 минуты выглядит так же, как пропавший, — до следующего пакета.

`age = now − lastHandshakeUnix` (при `lastHandshakeUnix > 0`):

| Условие | Показывать | Почему |
|---|---|---|
| `peers` пуст | по `endpointState` из того же ответа: «не поднят» / «спит» / «выключен» | устройства нет — см. §3.6 |
| `lastHandshakeUnix == 0` | «ещё не подключался» | в текущей сессии хендшейка не было: устройство только собрано, включено или проснулось |
| `age ≤ 180 с` | «на связи» | сессия действует |
| `age > 180 с`, rx растёт | «на связи» | редкий случай гонки опроса и rekey; доверять росту rx |
| `age > 180 с`, rx стоит | «нет активной сессии (последний хендшейк N мин назад)» | либо пир просто молчит, либо пропал; ядро различить не может |

Если у AWG-endpoint'а заданы `reject_after_time` / `rekey_after_time` (числом или диапазоном `"min-max"`), берите верхнюю границу `reject_after_time` вместо 180 с.

Чтобы тихий пир не выглядел пропавшим, на одной из сторон нужен `persistent_keepalive_interval`. Keepalive — это трафик, поэтому хендшейк будет обновляться каждые ~2 минуты, пока пир жив.

#### 3. Сценарии

##### 3.1 Сервер: кто из клиентов сейчас подключён

Конфиг вида «один endpoint, много пиров без `address`, `listen_port` задан».

```bash
BOX_API_URL=127.0.0.1:9090 sing-box api peers
```

```
wg-server  up  RIpg…A1Eo  85.12.34.56:41022  42s ago   1.20 MB  340 KB
wg-server  up  Xk3d…9fQa  -                  never     0 B      0 B
```

Первый клиент на связи, второй ни разу не подключался с момента старта сервера. Для UI то же самое: пройти `peers` и применить таблицу §2.

##### 3.2 Сервер: откуда пришёл клиент

`endpoint` у пира без `address` — это адрес, с которого пришёл его последний проверенный пакет:

- сменил сеть (Wi-Fi → LTE) — адрес обновится после первого пакета из новой сети;
- за NAT/CGNAT — внешний адрес NAT, порт часто случайный;
- через detour/relay/MASQUE — адрес промежуточного узла;
- после отключения клиента адрес остаётся: это последний известный адрес, а не «клиент сейчас там». Показывать его только вместе с возрастом хендшейка.

##### 3.3 Клиент: карточка WG/AWG-узла

На экране узла: «хендшейк N с назад» и признак из §2. У клиентского endpoint'а с одним пиром достаточно `peers[0]`. Сразу после включения или пробуждения узла `lastHandshakeUnix == 0` до первого нового хендшейка: показывайте «подключается», а не прошлую сессию. `endpoint` здесь почти всегда равен адресу сервера из конфига; если адрес доменный — это резолвленный IP.

##### 3.4 Клиент: хендшейк не проходит

Признаки: `endpointState = up`, `txBytes` растёт между опросами, `lastHandshakeUnix` остаётся `0` (или старым), `rxBytes` не растёт. Клиент шлёт инициации, ответа нет. Причины: сервер недоступен, неверный ключ, несовпадение AWG-параметров (`jc`/`s1–s4`/`h1–h4`) с сервером, блокировка по пути. Такой узел стоит показать как «сервер не отвечает», а не «таймаут соединения».

##### 3.5 Трафик по пирам

Два набора счётчиков, оба включают служебный трафик:

- `rxBytes`/`txBytes` — всего с момента сборки устройства. Обнуляются только при пересборке (сон уровня 3 `torn_down`, ленивая сборка SPEC 097); сон, выключение и пауза сети их не трогают.
- `sessionRxBytes`/`sessionTxBytes` — с начала текущей сессии: обнуляются ещё и при каждом включении или пробуждении.

Скорость — разность двух опросов, делённая на интервал. Если новое значение меньше прежнего, считайте его новой базой, а не отрицательной скоростью. Для «рос ли rx» в вердикте §2 годится любой набор.

##### 3.6 Спящий, выключенный, несобранный узел

| `endpointState` | `peers` | Что показывать |
|---|---|---|
| `never_built` | пусто | «не поднят» — устройство соберёт первое соединение через узел |
| `building` | пусто | «поднимается» |
| `up` | есть | по §2 |
| `asleep` | есть | «спит»; хендшейк и `session*` — прошлой сессии; при пробуждении хендшейк станет `0`, `session*` начнутся с нуля |
| `torn_down` | пусто | «спит» (память освобождена) |
| `disabled` | есть или пусто | «выключен вручную» (SPEC 106) |
| `down` | пусто | «остановлен» |

Не опрашивайте узел пробой (`URLTestOutbound`, `GetURLViaOutbound`) только ради статуса: проба будит спящий узел и тратит трафик. Статус пиров ничего не будит.

##### 3.7 Имена пиров

Имён в ядре нет. Потребитель строит таблицу `publicKey → имя` из своего же конфига (у сервера — список клиентов) и показывает имя вместо ключа. Ключ сравнивается строкой base64 как есть.

##### 3.8 Сопоставление с логами ядра

wireguard-go пишет в лог `peer(xxxx…yyyy)`: символы 0–3 и 39–42 base64-ключа (в логе sing-box — в нижнем регистре). CLI `api peers` сокращает ключ так же. В UI сокращение пригодится, если показываете логи рядом со статусом.

##### 3.9 Несколько пиров в одном endpoint'е

Пиры идут в порядке конфига, и этот порядок стабилен между опросами. Идентифицируйте пира по `publicKey`, а не по индексу: после перезагрузки конфига с другим набором пиров индексы сдвинутся.

#### 4. Частота опроса

Вызов дешёвый, но не бесплатный: дамп UAPI под мьютексом устройства. Ориентир — раз в 1–5 с, пока окно узла открыто, и без опроса в фоне. Вызов адресный — один endpoint на запрос; список всех WG/AWG-узлов берите из `GetOutbounds` по непустому `endpointState`.

#### 5. Чего нет

- Вердикта «подключён» — только сырые данные (§2).
- Истории: накопление и графики делает потребитель.
- Статуса пиров Tailscale: для него `GetTailscaleStatus` / `sing-box api tailscale peers` (SPEC 115).
- Пиров в `GetOutbounds` и в потоке `SubscribeOutbounds`: поле `GroupItem.peers` было только в rc.1 и удалено.
