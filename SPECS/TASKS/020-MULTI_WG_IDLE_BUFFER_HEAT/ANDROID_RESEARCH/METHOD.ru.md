# Метод — прогон idle-suspend на Android

> 🌐 English version: **[METHOD.md](METHOD.md)**.

Воспроизводимая процедура. Без учётных данных: токен Debug API, серийный номер устройства, Wi-Fi
IP и синтетические приватные ключи WG намеренно опущены. Подставьте свои.

## 1. Сборка ядра (rc.18 AAR)

На момент прогона **GitHub-релиза** для rc.18 не было (ядро было пре-релизом), поэтому AAR
собрали локально из ветки `lx-1.14`, с `HEAD` на теге `v1.14.0-lx.1-rc.18`:

```
cd sing-box-lx
make lib_install          # gomobile/gobind @ v0.1.13
make lib_android          # gomobile bind → libbox.aar
                          # вшивает with_gvisor,with_wireguard,with_quic,with_utls,
                          #       with_awg,with_xhttp,...
                          # Libbox.version() ставится из `git describe`
```

- Тулчейн: Go 1.25.5, Android NDK r28, gomobile v0.1.13.
- Выходной `libbox.aar` (~97 МБ) положили в `libs/` приложения LxBox, приложение собрали
  как обычный release APK.
- **Ловушка с версией:** `strings` **не** достаёт версию из gomobile `.so`
  (версия живёт в Go-строке, которую линкер инлайнит). Надёжная проверка — `/device` →
  `core_version` в Debug API приложения: он вернул `1.14.0-lx.1-rc.18`, то есть подтвердил
  работающее ядро, а не просто запиненный тег.

Для локальной валидации конфига собрали ещё и десктопный бинарь. Он обязан включать
`with_awg`, иначе настоящий узел WARP-AWG не загрузится из конфига
(`AmneziaWG (awg) support is not included in this build`):

```
go build -tags "with_gvisor,with_wireguard,with_quic,with_utls,with_awg" \
  -o /tmp/sbox-rc18-awg ./cmd/sing-box
/tmp/sbox-rc18-awg check -c <test-config>.json      # проверяет схему lx_idle_suspend
```

## 2. Форма тестового конфига (ключевой сценарий)

9 WireGuard-эндпоинтов, `route.final = wg-1`, правил нет → достижим **только `wg-1`**,
`wg-2..wg-9` недостижимы:

- **`wg-1`** — настоящий достижимый узел (здесь: эндпоинт WARP-AWG с живым
  трафиком). Он `final`, поэтому должен оставаться `Up` и никогда не попадать в строку
  `lx idle:`.
- **`wg-2 … wg-9`** — 8 синтетических обычных WG-эндпоинтов: свежие валидные ключи X25519, пир
  указывает на **TEST-NET-1 `192.0.2.x`** (RFC 5737, гарантированно немаршрутизируемый). Рукопожатий
  у них не бывает → они остаются `Up` с живыми recv-воркерами/`bufsArrs` — ровно тот простаивающий
  объект, на который нацелена фича.

```jsonc
{
  "log": { "level": "info", "timestamp": true },   // нужен INFO ради строк `lx idle:`
  "dns": { "servers": [ { "tag": "cf", "type": "udp", "server": "1.1.1.1" } ], "final": "cf" },
  "inbounds": [ { "type": "tun", ... } ],           // настоящий VpnService tun на устройстве
  "endpoints": [ /* wg-1 (настоящий, достижимый) ... wg-9 (синтетический, недостижимый) */ ],
  "outbounds": [ { "type": "direct", "tag": "direct-out" }, { "type": "block", "tag": "block" } ],
  "route": {
    "lx_idle_suspend": "30s",       // тик = max(30/2, 5) = 15 с
    "final": "wg-1",
    "rules": [],
    "default_domain_resolver": "cf"
  }
}
```

> **Грабли rc.18 (к этой фиче не относятся):** DNS-сервер с `detour` на `direct`-аутбаунд
> *без настроек* теперь не стартует:
> `start dns/udp[cf]: detour to an empty direct outbound makes no sense`. Поэтому тестовый
> конфиг использует обычный UDP-резолвер **без** `detour`. Это задело и десктопный, и
> девайсный прогон, пока конфиг не упростили.

Шаблон синтетического эндпоинта (ключи опущены):

```jsonc
{
  "type": "wireguard", "tag": "wg-2", "mtu": 1420,
  "address": ["10.66.0.2/32"], "private_key": "<throwaway>",
  "peers": [ {
    "address": "192.0.2.10", "port": 51820,            // TEST-NET-1, никогда не достижим
    "public_key": "<throwaway>", "allowed_ips": ["0.0.0.0/0"],
    "persistent_keepalive_interval": 25
  } ]
}
```

## 3. Доставка и измерение (на устройстве, через Debug API приложения)

Конфиг отправили в работающее приложение и перезагрузили ядро — всё через Debug HTTP API
приложения (localhost, проброшен через adb). Использованные ручки (только имена методов, без
токена):

| Шаг | Вызов Debug API | Зачем |
|---|---|---|
| включить пересылку логов ядра | `PUT /settings/core_logs_enabled {enabled:true}`, затем **force-stop + повторный запуск** приложения | строки `lx idle:` попадают в `/logs/core` (`Libbox.setup` вызывается один раз на процесс, поэтому нужен полный перезапуск приложения) |
| запинить отправленный конфиг | `PUT /settings/config_locked {locked:true}` | не дать автопересборке стереть тестовый конфиг |
| отправить и перезагрузить | `PUT /config` (сырой sing-box JSON) | перезаписать config.json и перезагрузить ядро |
| чистый рестарт туннеля | `POST /action/stop-vpn` → `POST /action/start-vpn-headless` | свежий establish, чтобы стартовали все recv-воркеры (18) и переустановилась пересылка логов |
| прочитать переходы | `GET /logs/core` | собрать строки `lx idle: suspend/wake` |
| число recv-воркеров | `GET /diag/pprof?profile=goroutine&query=debug=1` | посчитать горутины `RoutineReceiveIncoming` |
| heap A/B | `GET /diag/pprof?profile=heap&query=gc=1` | `.pb` для `go tool pprof -inuse_space` |
| wake-by-dial | `POST /action/urltest?tag=wg-2` | дайл через спящий эндпоинт → `wake … by=dial` |

`/diag/pprof` — проброс приложения к `PProfServer` из libbox, то есть к собственному pprof ядра:
цифры отражают реальную живую кучу ядра, а не оценку на стороне приложения.

### Дисциплина измерений для heap A/B

A/B нужны чистое «до» (18 recv-воркеров, все эндпоинты `Up`) и чистое «после» (2 recv-воркера,
8 в suspend):

1. `stop-vpn` → `start-vpn-headless` для свежего establish.
2. На **T+~5 с** (эндпоинты подняты, до порога 30 с): снять heap и goroutine
   → это **до**. Подтверждено `RoutineReceiveIncoming = 18`.
3. Выдержать простой за порогом; опрашивать goroutine, пока `RoutineReceiveIncoming` не упадёт
   до 2 (8 синтетических эндпоинтов ушли в suspend).
4. Снять heap и goroutine → это **после**.
5. `go tool pprof -top -inuse_space` на обоих `.pb`; сравнить
   `PopulatePools.func3`.

> Урок, добытый на практике: **перезагрузка на месте** через `PUT /config` не даёт чистой базы
> из 18 воркеров (она пересобирает работающее ядро на ходу). Свежие 18 даёт только настоящий
> `stop → start`. Для A/B используйте его.

## 4. Уборка

После прогона: `PUT /settings/config_locked {locked:false}` →
`POST /action/rebuild-config` (пересобирает настоящий конфиг подписки из настроек) →
`PUT /settings/core_logs_enabled {enabled:false}`. Туннель возвращается на реальную подписку
пользователя. (Примечание: после `rebuild-config` лучше сделать явный `stop → start`, чтобы
выбранный в UI канал привязался сразу; один мягкий `rebuild-config` может ненадолго показать
баннер «Config changed — restart to apply» и пустой канал, пока command-client не
пересинхронизируется.)
