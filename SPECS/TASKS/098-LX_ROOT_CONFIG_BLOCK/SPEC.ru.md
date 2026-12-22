# SPEC: 098 — LX_ROOT_CONFIG_BLOCK

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [ENERGY](../../FEATURES/008-ENERGY/FEATURE.ru.md) (ключи `wg`, `naive`); `masque` — [MASQUE_WARP](../../FEATURES/009-MASQUE_WARP/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | R (refactor) — корневой блок `lx` конфига: все глобальные ручки форка в одном месте, сгруппированные по подсистеме |
| Статус | D (done) — выпущена в v1.14.1-lx.13 (2026-09-24); алиасы `route.lx_idle_*` удалены 2026-11-02 (решение владельца), старые ключи — ошибка загрузки как неизвестные (LxBox — при перепине на lx.13); порядок был 098 → [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md) → релиз; [096](../096-NAIVE_ENGINE_POOL/SPEC.ru.md) добавит `naive` после замера. PLAN.md / TASKS.md / IMPLEMENTATION_REPORT.md; закрыта владельцем 2026-11-14. Раскладка `lx.wg` переделана 2026-11-23 (§2.1, §3): ключи усыпления переехали в `lx.wg.idle`, вышло в `v1.14.4-lx.36`; прежняя раскладка — в [HISTORY.md](HISTORY.md). Осталось вне ядра: генератор LxBox и реестр переменных (§4) |
| Ветка | `lx` |
| Build-tag | нет для самого блока; подблок `wg.idle` действует под `with_lx_idle_suspend`, остальное в `wg` — в любой сборке |
| Связано | [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) (семантика ключей сна), [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md), [096](../096-NAIVE_ENGINE_POOL/SPEC.ru.md), [021](../021-MASQUE_CONNECT_IP_OUTBOUND/SPEC.ru.md) (`idle_timeout` outbound'а `masque`, линия 1.14), [062](../062-MASQUE_CONFIG_SCHEMA/HISTORY.md#task-062) (образец миграции с алиасами), [037](../037-RUNNING_CONFIG_RPC/SPEC.ru.md) (running-config отдаёт блок как есть), [158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md) §9 (`wg.buffers`), [160](../160-WG_DIRECT_SEND_COST/SPEC.ru.md) (`wg.connected_socket`) |

## 1. Зачем

У глобальных опций форка не было своего места в конфиге: до этой задачи они лежали в `route` (`lx_idle_suspend`, `lx_idle_suspend_reachable`, `lx_idle_teardown`), потому что тик усыпления живёт в роутере. Блок `lx` собирает их по подсистемам и принимает новые семьи: ленивую сборку и потолок WG-устройств ([097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md)), глобальный дефолт простоя MASQUE, движки naive ([096](../096-NAIVE_ENGINE_POOL/SPEC.ru.md)). В `route` они превратились бы в список опций ресурсов с префиксом в имени. Клиенты (LxBox, лаунчер) наши, поэтому переезд обошёлся периодом алиасов.

Что в блок не идёт: всё, что описывает конкретный узел, остаётся в его объекте, как в апстриме — поля AWG в endpoint'е, `xhttp`/`xmux` в transport, типы `chain`/dns-`group`, `tls.reality.key_share`.

## 2. Схема

```json
"lx": {
  "wg": {
    "idle": {
      "suspend": "30s",
      "suspend_reachable": "5m",
      "teardown": "10m",
      "lazy_build": true,
      "build_max": 4,
      "build_overflow": "wait"
    },
    "buffers": {
      "read_datagram_count": 8,
      "send_by_mtu": true
    },
    "connected_socket": true
  },
  "masque": {
    "idle_timeout": "5m",
    "receive_queue": 512
  },
  "naive": {
    "single_engine": true,
    "lazy_start": true
  }
}
```

Все подблоки и ключи опциональны; пустой `lx` и отсутствующий `lx` равнозначны.

### 2.1 `lx.wg` — WG/AWG-endpoint'ы

Правило раскладки одно: подблок `idle` требует мобильной сборки (`with_lx_idle_suspend`),
всё остальное в `lx.wg` работает в любой сборке.

| Что | Сборка | Чья задача |
|---|---|---|
| `lx.wg.idle.*` — усыпление, ленивая сборка, потолок устройств | только с `with_lx_idle_suspend` | [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) и [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md); раскладка — эта |
| `lx.wg.buffers.*` — буферы приёма и отправки | любая | [158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md) §9 |
| `lx.wg.connected_socket` — подключённый сокет туннеля | любая | [160](../160-WG_DIRECT_SEND_COST/SPEC.ru.md) |

Смысл ключей `buffers` и `connected_socket` описан в их задачах; здесь — только место в блоке.

#### `lx.wg.idle`

| Ключ | Тип | Дефолт | Значение | Откуда |
|---|---|---|---|---|
| `suspend` | длительность | выкл | Порог простоя endpoint'а, которого нет в активном дереве маршрутизации: после него устройство уводится в Down (сокеты закрыты, приёмные буферы свободны), следующий дайл будит. `0`/отсутствие выключает механизм, тик не стартует | `lx.wg.idle_suspend` |
| `suspend_reachable` | длительность | выкл | Второй, более длинный порог для endpoint'ов в дереве (член urltest-пула, выбранный узел, final); по умолчанию они не спят. Обязан быть ≥ `suspend`, требует его | `lx.wg.idle_suspend_reachable` |
| `teardown` | длительность, явный `"0"` допустим | наследует `suspend_reachable` | Третий уровень: сколько уже спящий endpoint спит до полной разборки устройства и netstack'а; считается от засыпания. Явный `"0"` запрещает разборку. Требует `suspend` | `lx.wg.idle_teardown` |
| `lazy_build` | bool | `false` | Старт ядра не собирает устройство: endpoint начинает в состоянии третьего уровня, устройство собирается при первом дайле ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md) §2.1). Требует `suspend` | `lx.wg.lazy_build` |
| `build_max` | целое ≥ 0 | `0` = без потолка | Не больше N собранных устройств одновременно; (N+1)-я сборка сначала разбирает узел без живых соединений: меньше ссылок, затем дольше без обращений ([SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md) §2.2, §5) | `lx.wg.build_max` |
| `build_overflow` | `wait` \| `build` | `wait` | Когда все N держат живые соединения: ждать освобождения в пределах дедлайна дайла или собрать сверх потолка с предупреждением. Ключ остаётся: решение владельца, [SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md) §5 | `lx.wg.build_overflow` |

Семантика трёх ключей сна — [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md), трёх ключей сборки — [SPEC 097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md); переезд в подблок меняет
только имена. Дефолт ядра остаётся «выключено», включают приложения. Столбец «Откуда» — прежнее
плоское имя.

Имена ключей внутри `idle` предложены при реализации 2026-11-23; владелец задал имя блока, имена внутри него отдельно не утверждал.

### 2.2 `lx.masque` — endpoint'ы `masque-client`

| Ключ | Тип | Дефолт | Значение |
|---|---|---|---|
| `idle_timeout` | длительность | выкл | Окно простоя каждого endpoint'а `masque-client`: после него туннель ставится на паузу, следующий дайл или пакет его будит ([110, ALGORITHM](../110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.ru.md)). Своего ключа у узла нет |
| `receive_queue` | целое 0–1024 | `0` — очереди нет, как в апстриме | Сколько принятых по HTTP/3 датаграмм каждый туннель `masque-client` держит для устройства; рекомендуется `512` ([110 §14](../110-MASQUE_ON_UPSTREAM_TRANSPORT/SPEC.ru.md#14-очередь-приёма-http3-lxmasquereceive_queue)). Своего ключа у узла нет |

На линии 1.14 блок относится к outbound'у `masque`: `idle_timeout` — дефолт для узлов без своего ключа.

### 2.3 `lx.naive` — зарезервировано (096)

`single_engine` (один движок Cronet на узел при `insecure_concurrency`, приём iOS) и `lazy_start` (движок при первом дайле). Парсер 098 подблок не заводит: ключи появятся вместе с реализацией [096](../096-NAIVE_ENGINE_POOL/SPEC.ru.md), до этого неизвестный подблок отвергается как любой неизвестный ключ. Имена заданы здесь заранее, чтобы не переименовывать ключи второй раз.

## 3. Правила

- **Валидация на загрузке**, тексты ошибок называют полный путь ключа (`lx.wg.idle.suspend_reachable must be >= lx.wg.idle.suspend`). Опечатка в имени ключа — ошибка, не молчаливый дефолт (принцип [SPEC 089](../083-REALITY_KEY_SHARE/HISTORY.md#task-089)/[091](../091-CONFIG_VALIDATION_TUIC_MASQUE/SPEC.ru.md)).
- **Гейт сборки** относится только к подблоку `idle`: действующий ключ в `lx.wg.idle` в сборке без `with_lx_idle_suspend` пропускается с одним `WARN` на старте: `lx.wg.idle.* is ignored: this build lacks idle-suspend support (mobile-only feature), WireGuard endpoints stay up`. Endpoint'ы собираются на старте и не усыпляются: `lazy_build` и `build_max` тоже не действуют, ленивой сборки и лимита туннелей нет (`protocol/wireguard/lazy_build_stub_lx.go`). `build_overflow: "wait"` (значение по умолчанию) не считается. `lx.wg.buffers` и `lx.wg.connected_socket` действуют в любой сборке и в гейте не участвуют. До 2026-12-13 гейт был ошибкой старта (`lx.wg.idle.* is set but this build lacks idle-suspend support; …`): конфиг с телефона, куда L×Box по умолчанию пишет `lx.wg.idle`, не стартовал на десктопном ядре; решение владельца 2026-12-13 — предупреждение вместо отказа.
- **Прежние плоские имена** (`lx.wg.idle_suspend`, `idle_suspend_reachable`, `idle_teardown`, `lazy_build`, `build_max`, `build_overflow`) не принимаются: конфиг с любым из них не загружается, ошибка называет новое имя (`lx.wg.idle_suspend is moved to lx.wg.idle.suspend`). Периода, когда действуют оба написания, нет.
- **Приоритет** для masque: у `lx.masque.idle_timeout` и `lx.masque.receive_queue` ключей в узле нет.
- **Алиасы `route.lx_idle_*` удалены** (владелец 2026-11-02). Они принимались с v1.14.1-lx.13 с предупреждением на каждый ключ; поля сняты из `option/route.go` (файл вернулся к апстримному виду), конфиг с ними не загружается с ошибкой неизвестного поля, `ResolveLX` больше не возвращает предупреждений.
- **Running-config** ([SPEC 037](../037-RUNNING_CONFIG_RPC/SPEC.ru.md)) отдаёт блок `lx` в канонической форме (пустые подблоки отброшены, в том числе пустой `wg.idle`); `FormatConfig` даёт ту же форму (с 2026-11-28).
- **Провод, дефолты и поведение** ни одного узла не меняются: 098 только переносит и группирует ключи. Разобранные значения, которыми пользуются роутер и endpoint'ы, при переезде в `idle` не переименовываются.

## 4. Реализация (границы для PLAN)

- Новый lx-файл `option/lx.go`: `LXOptions{WG *LXWGOptions; MASQUE *LXMASQUEOptions}` с валидацией; в апстримном `option/options.go` одна строка `LX *LXOptions json:"lx,omitempty"` под маркером; алиасы жили в `option/route.go` до снятия 2026-11-02; файл вернулся к апстримному виду.
- Точки чтения: `route/router.go` (поля idle-suspend) переходят на разрешённые значения `lx.wg`; endpoint `masque-client` (`protocol/masque/idle_lx.go`) получает глобальное значение из контекста, а не через сигнатуру. В контексте лежит `*option.LXResolved` (`service.ContextWithPtr` в `box.New`, чтение — `service.PtrFromContext[option.LXResolved]`; пара `FromContext[*T]` ключуется по `**T` и молча отдаёт nil).
- Тесты: парсинг блока, валидация каждого правила, алиасы (оба места, конфликт, совпадение), приоритет masque, гейт сборки; `sing-box check` на всех `lx-test/config/*.json` плюс новый `lx_block.json`; running-config отдаёт канонический блок.
- Доки: `docs-lx/lx-config.md`/`.ru.md` (раздел «Блок `lx`» + таблица снятых имён), `docs-lx/lx-energy.md`/`.ru.md` (пути ключей), changelog; контракт LxBox/лаунчера — по их регламенту, синхронно.

**Переезд в `lx.wg.idle` (сделано в ядре; пункт «вне ядра» — нет):**

- `LXWGOptions` получает вложенный `Idle` с шестью прежними полями; рядом — `Buffers` ([SPEC 158](../158-WG_QUEUED_PACKET_BUFFERS/SPEC.ru.md) §9) и `ConnectedSocket` ([160](../160-WG_DIRECT_SEND_COST/SPEC.ru.md)). Шесть прежних плоских имён остаются в структуре только как сторож с ошибкой загрузки — тем же приёмом, что снятый `lx.awg_masquerade`.
- Заглушка без тега (`route/idle_suspend_stub_lx.go`) смотрит только на значения подблока `idle`; текст предупреждения называет его.
- Вставок в апстримные файлы нет.
- Тесты: каждый ключ в `idle` даёт то же разобранное значение, что раньше плоский; взаимные условия с новыми именами; каждый из шести старых — ошибка с новым именем; пустой `idle` отбрасывается, `teardown: "0"` сохраняется; сборка без тега — старт с одним предупреждением на `idle` (до 2026-12-13 — отказ, §3), старт без предупреждения на `buffers`/`connected_socket`; сборка с тегом — тесты роутера и endpoint'ов на усыпление, ленивую сборку и потолок на новой раскладке; схема (`DescribeSchema`).
- Доки: `docs-lx/lx-config.md` (пример, таблица ключей, раздел про сборки, тексты ошибок, таблица снятых имён), `docs-lx/lx-energy.md`, таблица параметров фичи ENERGY, имена ключей в [SPEC 020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) и [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md); changelog с ⚠️ и таблицей «было → стало».
- Вне ядра: ключи усыпления пишет только LxBox (в общем реестре переменных они помечены `mobile`). Шаблон и генератор LxBox переходят на новые имена одним шагом с пином ядра; в реестре переменных (общем с лаунчером) примечания к `wg_idle_suspend`, `wg_idle_suspend_reachable`, `wg_lazy_build`, `wg_build_max` называют новые пути, а фраза про отказ десктопных сборок — блок `lx.wg.idle`. Имена переменных реестра и настроек приложения не меняются.

## 5. Критерии приёмки

1. Конфиг с блоком `lx` даёт роутеру окна тика из `lx.wg` (юнит на резолв + `check`); старые `route.lx_idle_*` — ошибка загрузки (после удаления алиасов 2026-11-02).
2. `lx.masque.idle_timeout` действует на каждый endpoint `masque-client`; `0` или отсутствие ключа оставляет усыпление выключенным.
3. Новые ключи `wg.idle.lazy_build`/`build_max`/`build_overflow` (до 2026-11-23 — плоские в `wg`) принимаются и валидируются; до [097](../097-LAZY_WG_DEVICE_BUILD/SPEC.ru.md) они инертны и об этом сказано в доке.
4. `option/` меняется только этой задачей и по её списку; `go build` без тегов и с полным `LX_TAGS`; стенды `lx-test`.
5. LxBox и лаунчер пишут `lx.*` до релиза, снимающего алиасы.

Переезд в `lx.wg.idle` (6 и 7 выполнены — тесты `option` и `route` в обеих сборках, проверка готовой сборки на NanoPi; 8 — нет, ждёт LxBox):

6. Конфиг с подблоком `idle` даёт роутеру и endpoint'ам те же значения, что прежний плоский; каждый из шести старых ключей — ошибка загрузки с новым именем.
7. Сборка без `with_lx_idle_suspend` стартует с `lx.wg.buffers` и `lx.wg.connected_socket`; с действующим ключом в `lx.wg.idle` тоже стартует и один раз пишет предупреждение из §3.
8. Конфиг, сгенерированный LxBox, стартует на новом ядре; усыпление работает на устройстве.
