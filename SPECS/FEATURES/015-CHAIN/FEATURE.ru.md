# FEATURE 015 — CHAIN — цепочка хопов из групп и узлов

> 🌐 English version: **[FEATURE.md](FEATURE.md)**.

| Поле | Значение |
|------|----------|
| Тип | Продуктовая фича |
| Build-tag | `with_lx_chain` (состояние цепочки и ручки конфига — за `with_lx_command`, см. [OBSERVABILITY](../006-OBSERVABILITY/FEATURE.ru.md)) |
| Состояние | ✅ Модель переписана задачей [165](../../TASKS/073-CHAIN/HISTORY.md#task-165): в `lx` с 2026-11-26, в релизах с `v1.14.4-lx.37`; юниты и живые стенды `lx-test/chain` (shadowsocks-хопы, WireGuard на позиции) зелёные. До: [073](../../TASKS/073-CHAIN/HISTORY.md#task-073) (рантайм-звенья, см. её HISTORY), [075](../../TASKS/073-CHAIN/HISTORY.md#task-075) |

## Назначение

Многохоповый маршрут `клиент → хоп 1 → хоп 2 → … → цель` вручную — это `detour` каждому узлу на
узел ниже, и группа (`selector`, `urltest`) не может быть «хопом ниже» сразу для набора узлов.
Outbound типа `chain` — упорядоченный список позиций, каждая из которых узел, endpoint **или
группа**; переключение группы на любой позиции меняет путь без перезапуска. Снаружи цепочка —
обычный outbound.

## Контролируемые параметры

```json
{
  "type": "chain",
  "tag": "virtualisation",
  "outbounds": ["selector-in", "selector-mid", "selector-exit"],
  "rewrite": { "wireguard": { "mtu": 1200 } },
  "interrupt_exist_connections": false
}
```

| Ключ | Тип | По умолчанию | Значение |
|------|-----|--------------|----------|
| `outbounds` | список тегов, ≥ 2, все разные | обязателен | Позиции **в порядке пакета**: `[0]` — вход (касается реальной сети), последний — узел, чей адрес видит цель |
| `rewrite` | карта тип узла → JSON merge-patch | `{}` | Применяется к каждому узлу, который перехватывает позиция ≥ 1; `detour` им менять нельзя |
| `interrupt_exist_connections` | bool | `false` | При переключении позиции рвать и пользовательские соединения через цепочку (семантика selector'а); сокеты, которые узлы держат через хопы, рвутся всегда |

`idle_timeout`, `strip_evasion` и `strip` прежней модели звеньев — ошибки загрузки с указанием,
что их заменило. Что ядро делает с узлом под `detour` — выравнивание MTU и фильтры `strip` —
живёт в корневом блоке `lx.detour` ([SPEC 165 §2.1](../../TASKS/073-CHAIN/HISTORY.md#task-165)):

```json
"lx": { "detour": {
  "mtu_align": "clamp",
  "strip": { "filters": { "tls": { "fragment": true, "spoof": true, "kernel": true, "engine": true } } },
  "except_outbounds": ["foreign-node"]
} }
```

| `lx.detour` | `mtu_align` | `strip` |
|-------------|-------------|---------|
| нет / `true` | `clamp` | весь каталог |
| `false` | `off` | ничего — поведение апстрима |
| объект | как написано, нет ключа → `clamp` | как написано, нет ключа → каталог; объект `filters` заменяет каталог целиком |

## Как работает

```
config load (lx pre-pass, before any node is created)
   chain C = [P0, P1, …, Pn−1]
   ├─ hops C#0 … C#n−1 appended as outbounds of type chain-hop
   ├─ every node reached on Pi, i ≥ 1 (group members of any depth, not direct/block)
   │    gets detour = C#(i−1); its own detour is overridden; rewrite by type applied
   ├─ conflicts fail the load (node taken over twice, taken over and on an entry,
   │    nested chain above position 0, node without detour support,
   │    WireGuard with listen_port; a ring is upstream's circular dependency)
   └─ then path-MTU alignment (lx.detour.mtu_align), then the sniff guard graph
runtime
   C ──► C#(n−1) ──► Pn−1 (node: dials itself, its detour is C#(n−2);
                          group: picks by its own logic, the pick goes its detour)
        C#i: position disabled → C#(i−1); P0 disabled → the kernel's direct dialer;
             direct on Pi (i ≥ 1) → C#(i−1); block → refused
```

При загрузке конфига, до создания узлов, цепочка добавляет хопы `<цепочка>#<i>` (тип
`chain-hop`) и каждому узлу, до которого доходит позиция `i ≥ 1` (члены групп любой вложенности,
кроме `direct` и `block`), ставит `detour` на хоп позиции ниже; собственный `detour` узла
перекрывается, `rewrite` применяется по типу. Конфликты — ошибки загрузки. Затем идут выравнивание
MTU и граф носителей `sniff_guard`. Во время работы цепочка дозванивается через верхний хоп; хоп
идёт в свою позицию, узел позиции — своим `detour` в хоп ниже. Выключенная позиция пропускается,
выключенный вход — прямой dialer ядра, `direct` на позиции ≥ 1 — хоп ниже, `block` — отказ.

## Правила и гарантии

- **Один экземпляр, один путь.** У узла один экземпляр; прямой маршрут на перехваченный узел идёт
  путём цепочки. Группа на позиции проверяет те самые экземпляры, что несут её трафик: узел,
  мёртвый путём цепочки, уходит из пула, даже если жив своим `detour` (LxBox#233).
- **Позиция 0 не перезаписывается**: её узлы идут своим путём.
- **Группы не перезаписываются**, только их листья; вся логика выбора остаётся у группы.
- **`direct` на позиции ≥ 1** — позицией или выбором группы — передаёт дозвон хопу ниже: мимо
  нижних позиций трафик не уходит.
- **Каждое изменение записано.** `GetOutboundConfig(tag)` отдаёт `original` (как написано),
  `effective` (после пре-пасса) и `changes` (`chain`, `chain_rewrite`, `masque_profile`, `lx.detour`, `mtu_align`, в этом
  порядке); применённые к `original`, они дают `effective`. `GetEffectiveConfig` отдаёт весь
  итоговый конфиг вместе с хопами.
- **MTU.** Выравнивание [SPEC 120](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-120) /
  [144](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-144) действует на перехваченные узлы, как на любой
  `detour`; ёмкость хопа — `min(позиция, хоп ниже)`, поэтому узел над ним помещается и при
  включённой, и при выключенной позиции, и при выбранном `direct`.
- **Фильтры `strip`** действуют на любой узел с `detour`, на каждом рукопожатии, только когда его
  соединение — не сокет ядра: `tls.fragment` (`"fragment": "segment"` узла спит 500 мс между
  кусками внутри туннеля, `"disorder"` требует прямого TCP-сокета; оба снимаются, `"record"` остаётся), `tls.spoof`, `tls.kernel` (kTLS), `tls.engine` (`apple` → `go`).
  Решение `lx.sniff_guard` сильнее фильтра.
- **Выключение позиции на лету** (`SetChainPositionEnabled`), с сохранением в cache-file.
- **Теги хопов** `<цепочка>#<i>` — публичный контракт; UI скрывает тип `chain-hop`.

## Границы

- Колец в цепочке нет: после перезаписи кольцо — обычный цикл `detour`, и апстримная
  проверка порядка запуска валит загрузку (`circular outbound dependency`, с тегами хопов);
  `[A, Dir{A, X}]` — кольцо. Ядро само проверяет только конфликт перезаписи — узел или группа
  в двух цепочках или на двух позициях >= 1 одной цепочки. Клиенты собирают цепочки без того
  и другого.
- У перехваченного узла не может быть фиксированного локального порта: загрузка падает
  (ALGORITHM К5). Опции сокета, которые апстрим под любым `detour` игнорирует
  (`bind_interface`, `routing_mark`, `tcp_fast_open`, …), не действуют и здесь;
  `GetOutboundConfig` показывает их записями `lx.detour` (Д1).
- UDP-способность хопа ниже статически не проверяется: ошибка дозвона называет позиции.
- Вложенная цепочка разрешена только на позиции 0.

## Задачи фичи

| Задача | Что даёт |
|--------|----------|
| [073 — CHAIN](../../TASKS/073-CHAIN/SPEC.ru.md) | Сводная задача (2026-12-08): область цепочек, текущее состояние и [ALGORITHM.md](../../TASKS/073-CHAIN/ALGORITHM.ru.md); строки 073, 075, 165 ниже — её записи в HISTORY.md |
| [073](../../TASKS/073-CHAIN/HISTORY.md#task-073) | Первая модель: рантайм-звенья по позициям; заменена задачей 165, см. её HISTORY |
| [075](../../TASKS/073-CHAIN/HISTORY.md#task-075) | Вкл/выкл любой позиции на лету, сохранение в cache-file, разрыв по модели selector'а |
| [120 — MTU_ALIGN](../../TASKS/120-MTU_ALIGN/SPEC.ru.md) | Сводная задача (2026-12-08): выравнивание MTU по пути; строки 120 и 144 ниже — её записи в HISTORY.md |
| [120](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-120) | Выравнивание MTU под `detour` (теперь `lx.detour.mtu_align`) |
| [144](../../TASKS/120-MTU_ALIGN/HISTORY.md#task-144) | Ёмкость наверх несут только IP-туннели и группы; пол IPv6 1280; `s4` AWG |
| [165](../../TASKS/073-CHAIN/HISTORY.md#task-165) | Цепочка как перезапись `detour`, `lx.detour` (mtu_align + фильтры strip), `GetEffectiveConfig` / `GetOutboundConfig` |
