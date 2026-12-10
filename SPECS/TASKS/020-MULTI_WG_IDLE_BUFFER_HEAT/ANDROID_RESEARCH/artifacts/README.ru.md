# Artifacts — прогон idle-suspend на Android

> 🌐 English version: **[README.md](README.md)**.

Сырые свидетельства к [`../RESULTS.ru.md`](../RESULTS.ru.md). Без учётных данных: полный лог ядра
(в нём были ещё DNS-запросы пользователя и строки соединений по приложениям) отфильтрован до одних
переходов `lx idle:`; дампы горутин и heap содержат только адреса стека и пути Go-пакетов
(ни IP, ни токенов, ни серийных номеров).

| Файл | Что | Как читать |
|---|---|---|
| `device-core-suspend.jsonl` | 8 строк `lx idle: suspend` с устройства, по одному JSON-объекту на строку | время и сообщение |
| `desktop-rc18-lxidle.log` | те же 8 suspend из предварительного десктопного прогона rc.18 (перекрёстная проверка) | обычный текст |
| `device-goroutine-before.txt` | `pprof goroutine?debug=1` при всех 9 эндпоинтах `Up` | число `RoutineReceiveIncoming` = 18 |
| `device-goroutine-after.txt` | то же после suspend 8 эндпоинтов | число `RoutineReceiveIncoming` = 2 |
| `device-heap-before.pb` | `pprof heap?gc=1`, все up | `go tool pprof -top -inuse_space device-heap-before.pb` |
| `device-heap-after.pb` | то же, 8 в suspend | `go tool pprof -top -inuse_space device-heap-after.pb` |
| `heap-before-top.txt` | текстовый рендер профиля «до» | `PopulatePools.func3 = 223.93 MB` |
| `heap-after-top.txt` | текстовый рендер профиля «после» | `PopulatePools.func3 = 89.89 MB` |

Воспроизвести дельту:

```
go tool pprof -top -inuse_space device-heap-before.pb | grep PopulatePools   # 223.93MB
go tool pprof -top -inuse_space device-heap-after.pb  | grep PopulatePools   #  89.89MB
```

Посчитать recv-воркеры:

```
grep -c RoutineReceiveIncoming device-goroutine-before.txt   # стеки; сложить ведущие счётчики → 18
```
(формат `debug=1` группирует горутины по стеку с ведущим счётчиком, поэтому нужно суммировать
заголовки `N @ …`, в стеке которых есть `RoutineReceiveIncoming`, а не считать сырые строки.)
