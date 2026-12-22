# PLAN: 135 — LXD_HOOKS

> 🌐 English version: **[PLAN.md](PLAN.md)**.

**Фича:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.ru.md) · контракт — [SPEC.ru.md](SPEC.ru.md)

## Файлы

| Файл | Что меняется |
|------|--------------|
| `lxd/hooks.go` | валидация `HooksConfig`; `hookRunner` (создание каталога и заготовок, «не настроен» по побайтовому совпадению со встроенными заготовками, гейт владельца, исходы по событиям для `/admin/status`, запись/удаление `core_snapshot.json`, `recover` при загрузке); `coreFacts` (факты tun из JSON-дерева конфига, фактические имена интерфейсов из box); окружение из §2.3; `hookOrigin` в контексте (причина + клиент) |
| `lxd/hooks_unix.go` | `runHookProcess`: `exec.Command(path)` в собственной группе процессов, cwd `/`, stdin `/dev/null`, stdout/stderr в `<log dir>/hooks/<event>.log`, `flock` на `hooks/.lock`, `markInheritableCloseOnExec`, таймаут → `SIGKILL` группе |
| `lxd/hooks_other.go` | Windows и остальные: `hooksSupported = false`, раннера нет |
| `lxd/daemonconfig.go` | `Hooks *HooksConfig` (`enabled`, `timeout_seconds`, `unsafe_skip_owner_check`), валидируется в `LoadDaemonConfig` |
| `lxd/daemon.go` | `Options.Hooks`; создание раннера в `Run` (Warn на Windows); `post_stop(recover)` в начале `bootstrap`; `pre_start`/`post_start`/`post_stop(fatal)` вокруг `startRetryingBusy`; `post_stop(shutdown)` внутри `shutdown`; источник SIGHUP |
| `lxd/apply.go` | `controller.hooks`; `post_reload(apply|sighup|rollback)` и `post_stop(fatal)` в `Apply`; `Rollback` делится на reload (`post_reload`) и start (`pre_start`/`post_start`/`post_stop(fatal)`); `post_stop(stop)` в `Stop` |
| `lxd/admin.go` | источник запроса (имя клиента) в контекст для apply/start/stop/rollback; объект `hooks` в `GET /admin/status` |
| `lxd/statsource.go` | `TunInterfaceNames(tags)` на `observableService` — фактические имена из менеджера inbound'ов box |
| `protocol/tun/inbound.go` | один `// lx:` аксессор `InterfaceName() string` |
| `cmd/sing-box/cmd_lxd_lx.go` | `Hooks: fileConfig.Hooks` |
| `scripts-lx/openwrt/lxd-openwrt-setup.sh`, `-ru.sh` | `procd_set_param term_timeout 30` |
| `scripts-lx/openwrt/README.md`, `README.ru.md` | абзац о каталоге хуков |
| `docs-lx/lxd-daemon.md`, `.ru.md` | `hooks` в §3, раздел «Hooks» после §6, поле `hooks` в §10 |
| `docs-lx/lx-changelog.md` | пункт со ссылкой на SPEC |
| `lxd/hooks_test.go`, `lxd/daemonconfig_test.go`, `protocol/tun/inbound_lx_test.go` | тесты из §3 |

## Решения, принятые при реализации

- Причина и клиент едут в контексте запроса (`withHookOrigin`), поэтому сигнатуры `Apply`/`Rollback`/`Stop` остаются такими, какими их используют тесты [056](../056-LXD_APPLY_ROLLBACK/SPEC.ru.md)/[057](../057-LXD_MTLS_SERVICE/SPEC.ru.md); контекст без источника означает `apply` без клиента.
- `POST /admin/rollback` и `POST /admin/start` делят `Rollback`: при живом ядре это reload (`post_reload`, причина `rollback`, `LXD_ERROR` пуст — ручной откат), без него — start (`pre_start`/`post_start`, причина `start`).
- `post_stop(fatal)` после неудачного apply несёт факты инстанса, который был жив до подмены (того, чего уже нет), а не конфига, который не прошёл, — тот никогда не существовал; случай загрузки сохраняет формулировку спеки (факты из конфига, интерфейс только явный).
- Факты живого инстанса собираются до подмены/закрытия (`liveFacts`): факты конфига из активного содержимого плюс фактические имена через `TunInterfaceNames`.
- При `enabled: false` оставшийся `core_snapshot.json` удаляется молча: выключенный демон не даёт обещаний о хуках и не должен позже вызывать `post_stop(recover)` для давно исчезнувшего ядра, когда хуки включат снова.

## Не меняется

- Гейт admin, `/admin/info`, плоскость gRPC; upstream-файлы сверх единственного аксессора.

## Верификация

- `gofmt`, `go vet -tags with_lxd` (darwin, `GOOS=linux`, `GOOS=windows`), `go test -tags with_lxd ./lxd/ ./protocol/tun/` с тулчейном из `go.version`.
