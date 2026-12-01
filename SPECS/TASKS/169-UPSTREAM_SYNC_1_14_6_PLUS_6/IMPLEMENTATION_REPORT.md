# IMPLEMENTATION REPORT: 169 — UPSTREAM_SYNC_1_14_6_PLUS_6

Контракт — [SPEC.md](SPEC.md). Сделано 2026-11-30 по слову владельца «синк с апстримом — после пререлиза», после выпуска `v1.14.4-lx.40`.

## Что сделано

| Шаг | Коммит | Где |
|-----|--------|-----|
| Форк `sing-tun`: мерж апстримного пина `7247a83ce02d` | `3281352` в `Leadaxe/sing-tun-lx`, ветка `lx` | `redirect_linux.go` (только апстримные правки) |
| Гитлинк `submodules/sing-tun` | `43f39b0f7` | deps |
| Мерж `upstream/stable` `7359b0432` | `169c60e4a` | 41 апстримный файл; конфликты `go.mod`, `go.sum` |
| Пины: `go.version` → `go1.26.11`, `upstream.version` → `1.14.6`, бейджи README | `f5db1730c` | wiring |
| Документы: эта задача, Roadmap, FEATURE 005, черновик changelog | следующий коммит | docs |

Новых файлов и новых швов `// lx:` нет. В апстримных файлах правка одна: комментарий `// lx:` в шапке `go.mod` сокращён (директива `go 1.26.0` теперь совпадает с апстримом) и в блоке `singtun-selfheal` обновлён хеш базы форка.

## Проверки

Раздел 6 [SPEC.md](SPEC.md). Коротко: сборка под `LX_TAGS`, без тегов и с `with_lx_command`; `go vet` для darwin, linux, windows; тесты затронутых пакетов и `-race` для `protocol/group`, `dns/transport`, `route`; `lx-check` по девяти конфигам; тест схемы в `cmd/sing-box`. Всё на `go1.26.11`.

## Зона конфликтов следующего мержа

Этим синком не расширена: те же `go.mod`/`go.sum` (наши `replace` и более новые `x/*`, `grpc`, `go-jose`) и швы в `protocol/group/urltest.go`, `dns/transport/conn_pool.go`, `dns/router.go`, `route/network.go`, `protocol/group/selector.go`.

## Вне скоупа и находки

- Тесты пакета `route` не собирались при одновременных тегах `with_lx_command` и `with_lx_idle_suspend`: `stubOutbound` был объявлен в `rule_hits_lx_test.go` (SPEC 167) и в `reachability_lx_test.go` (SPEC 020). Мержем не вызвано. Исправлено по слову владельца: заглушка SPEC 167 переименована в `ruleHitsStubOutbound`.
- Dry run релизной матрицы зелёный (SPEC §8). AAR на Android проверен после выпуска: L×Box 2.26.0-dev.141, эмулятор API 36.1, 2026-12-01, дефектов ядра нет (SPEC §8).
- По слову владельца 2026-11-30 срезан пререлиз `v1.14.6-lx.41-rc.1`.
- Прогон `auto_redirect` на NanoPi на бинаре `rc.1` зелёный (SPEC §8); по слову владельца после него выпущен стабильный `v1.14.6-lx.41`.
