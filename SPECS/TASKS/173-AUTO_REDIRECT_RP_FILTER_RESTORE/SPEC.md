# SPEC 173 — rp_filter остаётся выключенным после остановки auto_redirect

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Поле | Значение |
|------|----------|
| Тип | B (bug) — апстримный: sing-tun обнуляет `rp_filter` и не возвращает |
| Статус | I (implemented) — проверено в network namespace на ubuntu-раннере; на роутере не прогонялось |
| Затронуты | Linux с `auto_redirect` (роутеры OpenWrt через лаунчер, Linux-десктоп), теги `v1.14.6-lx.41` … `v1.14.7-lx.46`. Android и macOS — нет |
| Решение | владелец 2026-12-02: берём в lx.47 |

## Проблема

При старте tun с `auto_redirect` sing-tun пишет `rp_filter=0` во все записи
`/proc/sys/net/ipv4/conf`: `all`, `default`, `lo` и каждый интерфейс. После
остановки sing-box значения не возвращаются, и проверка обратного пути на
машине выключена до перезагрузки. На OpenWrt по умолчанию `all` и `default`
равны 1, так что роутер после остановки ядра молча теряет защиту от подмены
адреса источника.

## Где дефект

- `submodules/sing-tun/redirect_linux.go`, `enableForwarding`: цикл по
  `/proc/sys/net/ipv4/conf/*` с записью `0`. Пришло апстримным `7247a83`
  (2026-11-29). За две минуты до него апстрим коммитом `0ec7ffa` убрал
  восстановление forwarding-ключей при закрытии, осознанно; rp_filter
  добавлен уже без восстановления. Причина в коммитах и issues не названа.
- В `up/dev` sing-tun (f1dd9d4) то же самое.
- Не дефект: `tun_linux.go` ставит `rp_filter=2` на свой tun, а
  `protocol/bridge/netfilter_linux.go` — на свой интерфейс; ключи исчезают
  вместе с интерфейсом. Чистый `auto_route` глобальные ключи не трогает.

## Контракт

1. Перед обнулением запоминаются ненулевые значения `rp_filter` всех записей
   `conf`.
2. При закрытии последнего auto-redirect в этом network namespace (общий
   реестр на процесс, ключ — `NetNs`) значения возвращаются.
3. Ключ возвращается, только если в нём всё ещё `0`: изменённый кем-то за
   время работы не трогаем.
4. `ip_forward`, ipv6 `forwarding`, `accept_ra` остаются как у апстрима —
   включёнными после закрытия.

Пределы: интерфейсы, созданные во время работы, наследуют `default=0` и
остаются с ним; при SIGKILL или падении процесса восстановления нет.
Перекрытие двух процессов sing-box не поддержано, но и не возникает:
`sing-box run` (SIGHUP), демон (`StartOrReloadService`, lxd `/admin/apply`)
и лаунчер (classic, procd `stop → start`) закрывают старое ядро до старта
нового.

## Реализация

Форк sing-tun (`Leadaxe/sing-tun-lx`, ветка `lx`, `a7cbc75`): новый файл
`redirect_rpfilter_linux.go` (`saveRPFilter`, `restoreRPFilter`) и три
вставки `// lx:` в `redirect_linux.go` — вызов сохранения в
`enableForwarding` и восстановления в обеих ветках `Close` (в nft-ветке —
внутри `runInNetworkNamespace`).

## Условие снятия

Апстрим начнёт возвращать `rp_filter` при закрытии auto-redirect или
перестанет его обнулять. На мерже sing-tun сверять `enableForwarding` и
`Close` в `redirect_linux.go`. Линия `lx-1.15`: в её sing-tun строки пока
нет, правку переносить вместе с синком, который её принесёт.

## Приёмка

Ubuntu-раннер GitHub Actions, отдельный network namespace с veth, начальные
значения `all=1 default=1 lo=0 vn=2` (run 46935348852):

| Сценарий | lx.45 после остановки | с правкой |
|---|---|---|
| старт → стоп | `all=0 default=0 vn=0` | исходные |
| старт → SIGHUP → стоп | `all=0 default=0 vn=0` | исходные |
| `vn` изменён руками во время работы | `all=0 default=0 vn=1` | `all=1 default=1 vn=1` |

Вживую не исполнялись: iptables-ветка (OpenWrt без fw4), опция `netns`
самого tun, два auto-redirect в одном процессе.
