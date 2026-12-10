# Live baseline — idle-suspend OFF, реальный пользовательский конфиг

> 🌐 English version: **[README.md](README.md)**.

Полный снимок метрик **реальной боевой установки LxBox** с **выключенным idle-suspend**,
снят 2026-07-01 около 09:34 MSK. Это точка «до» для будущего сравнения с «после»
(idle-suspend включён) и — важнее — прямая демонстрация той *цены*, которую фича должна
убрать, на настоящем конфиге, а не синтетическом.

Все учётные данные вычищены: приватные ключи, pre-shared-ключи, публичные ключи, токены,
аккаунт WARP, логин/пароль прокси, URL подписок и LAN IP заменены на `<redacted*>` в
`config-scrubbed.json`. В `.pb` pprof и дампах горутин только адреса памяти и пути
Go-пакетов.

## Device / build

| | |
|---|---|
| Устройство | CPH2411, Android 15 (SDK 35), arm64-v8a |
| Приложение | LxBox 2.8.0-dev.2 (build 2972) |
| Ядро | `1.14.0-lx.1-rc.18` |
| Оптимизация батареи отключена для приложения | да |
| Аптайм приложения на момент съёмки | ~5,7 ч |

## Форма конфига (реальная подписка, очищенная)

Полный очищенный конфиг: [`config-scrubbed.json`](config-scrubbed.json).

- **11 WireGuard/AmneziaWG-эндпоинтов**, все `Up`:
  `WARP (AWG 1.5)` ×6, `WARP` (обычный) ×1, `home`, `awg2-home`, `wg-parnas`, +1.
- outbounds: 55 vless, 32 socks, 4 selector, 1 urltest, direct, block.
- `route.final = vpn-1` (selector, содержащий **urltest в режиме round_robin `pool:4`**).
- **`route.lx_idle_suspend` — отсутствует → фича ВЫКЛЮЧЕНА.**

Итого: 11 WG-эндпоинтов живы, но трафик идёт только через небольшой активный пул в `vpn-1`.
Остальные эндпоинты простаивают, оставаясь полностью `Up`.

## Числа — idle-suspend OFF

Сырые дампы: [`heap-inuse_space.txt`](heap-inuse_space.txt),
[`heap-inuse_objects.txt`](heap-inuse_objects.txt),
[`cpu-profile-top.txt`](cpu-profile-top.txt), [`meminfo.txt`](meminfo.txt),
[`goroutine.txt`](goroutine.txt), плюс `.pb` для `go tool pprof`.

| Метрика | Значение | Источник |
|---|---|---|
| Живые WG-эндпоинты | **11** | конфиг |
| `RoutineReceiveIncoming` (recv-воркеры) | **22** (2 × 11) | goroutine.txt |
| всего горутин | 527 | goroutine.txt |
| `RoutineDecryption` | 0 (ленивый — во время съёмки не было трафика) | goroutine.txt |
| **`PopulatePools.func3` inuse_space** (пул messageBuffers) | **263,29 МБ** | heap |
| `func3` inuse_objects | **4212 буферов** × 65535 Б | heap |
| `inuse_space` кучи целиком | 276,91 МБ | heap |
| **CPU (процесс)** | **259,64 %** (26,33 с сэмплов / 10,14 с) | cpu |
| **`runtime.scanobject`** | **56,06 % cum CPU** | cpu |
| Функции GC суммарно (scanobject+sweep+mark+findObject+…) | **~50 % flat** | cpu |
| Native Heap (dumpsys) | 36,6 МБ | meminfo |
| TOTAL PSS / RSS | 397,5 МБ / 403,9 МБ | meminfo |

## Почему эта база важна

Два факта, оба из профилей выше, на **реальном** конфиге при выключенной фиче:

1. **11 эндпоинтов WG, способных простаивать, держат 263 МБ живых буферов** в пуле
   `messageBuffers` (`PopulatePools.func3`) — ровно та аллокация, которую RESEARCH.ru.md
   определил как держателя RAM и GC-нагрева.

2. **Больше половины CPU ядра — сборщик мусора** (`scanobject` 56 % cumulative;
   функции GC ~50 % flat), работающий **в простое, без полезного трафика**. GC занят
   сканированием этих 263 МБ буферов, которые держат эндпоинты без трафика.

Это причинная цепочка, постулированная в RESEARCH.ru.md, — *много живых WG → большой пул
буферов → GC сканирует его каждый цикл → CPU горит → устройство греется* — теперь
наблюдаемая целиком на реальном устройстве: пул буферов (263 МБ) и цена GC (56 % CPU)
измерены вместе, а не выведены.

Задача idle-suspend — перевести эндпоинты вне активного маршрута в `Down()`, схлопнув этот
пул и убрав работу GC по сканированию. Снимок «после» (фича включена) будет добавлен рядом с
этой папкой, чтобы измерить падение CPU/GC, а не только памяти.

## Воспроизвести

```
go tool pprof -top -inuse_space heap.pb | grep PopulatePools   # 263.29 MB
go tool pprof -top cpu.pb | grep scanobject                    # 56.06% cum
```
