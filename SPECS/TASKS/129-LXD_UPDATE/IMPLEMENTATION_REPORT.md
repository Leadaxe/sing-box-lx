# IMPLEMENTATION REPORT: 129 — LXD_UPDATE

**Фича:** [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md) · контракт — [SPEC.md](SPEC.md)

## Что сделано

| Файл | Содержимое |
|------|-----------|
| `lxd/update.go` | `parseLxVersion` (`vX.Y.Z-lx.N[-rc.M]`), `compareLxVersion` (semver → lx → rc, без rc новее). `parseChecksums`: строка `sing-box-<ver>-<platform>.tar.gz` по точному суффиксу (не подстроке — `mips` ≠ `mipsle`), `*` binary-mode допускается. `extractBinary`: `TeeReader` в sha256 → gzip → tar, пишется только регулярная запись с базовым именем `sing-box` (вторая — отказ), поток дочитывается до конца, несовпадение суммы удаляет `.new`. `serviceCommands`: procd/systemd/openrc. `runUpdate` — §2.2 целиком: гварды goos/euid, очистка `.new`/`.old`, `SHA256SUMS` (stable — `releases/latest/download`, `--prerelease` — тег из API), сравнение версий (не-релизная установленная — предупреждение и продолжение), место ≥ размер + 10 %, `--dry-run`, скачивание `releases/download/v<ver>/<asset>`, `version`/`check` новым бинарём (без `last_good.json` — строка `skipping check`), `link`+`rename`, рестарт, провал команды restart → бинарь остаётся, выход 0; здоровье 15×1 с + 3 с; откат `rename(.old)` + повторный restart, выход 2. `Update()`: HTTP-клиент с таймаутом 10 мин, `User-Agent`, не-200 — ошибка; прокси — дефолтный транспорт (`ProxyFromEnvironment`) |
| `lxd/update_unix.go`, `_windows.go` | `freeBytes` через `Statfs` (`Bfree×Bsize` — процесс root); `runCombined` |
| `lxd/initsystem.go` | `PlatformSummary()` |
| `cmd/sing-box/cmd_lxd_lx.go` | `commandLxdUpdate`: `--dry-run`, `--prerelease`, `--no-restart`, `--service` (дефолт `sing-box-lxd`); state-dir — явный `--state-dir`, иначе `FindServiceStateDir()`, иначе пусто (check пропускается); `os.Exit(code)`, ошибка в stderr как `update: ERROR: …`; `Long` с кодами выхода и примером `commands`. `Long` у `lxd` упоминает `update` и `commands` |
| `cmd/sing-box/cmd_version.go` | `// lx:begin lxd` … `version += versionExtraLx()` … `// lx:end lxd` — единственная правка апстримного файла |
| `cmd/sing-box/cmd_version_lx.go`, `cmd_version_nolx.go` | `Platform:` всегда, `Init:` при распознанном, `Update:` только на linux; без `with_lxd` — пусто |
| `scripts-lx/openwrt/lxd-openwrt-setup.sh`, `-ru.sh` | `"commands": {"update": "$BIN lxd update"}` в heredoc `daemon.json`; README EN/RU — две строки в «Служба и логи» |
| `lxd/update_test.go` | порядок версий и отказ мусора; `SHA256SUMS` (mips vs mipsle, `*`, нет платформы, zip не ассет); распаковка (содержимое, `0755`, несовпадение удаляет, два бинаря); `fakeUpdateHost` (URL→байты, скриптованные ответы `running`, падения команд): успех (точная последовательность вызовов, `done`, без хвостов), откат (старое содержимое, второй restart, `skipping check`), restart упал (новый бинарь, без health-проб), `--no-restart`/неизвестный init (init не трогается), `--dry-run`/актуально/даунгрейд, `--prerelease`, гварды goos/euid/место/нет ассета ничего не меняют; `serviceCommands` |

## Довесок 2026-10-12: гонка рестарта под procd (§2.6)

Живой прогон lx.15-test128 → lx.16 на RouteRich: update вернул `done`, а ядро нового демона не
поднялось (`TUNSETIFF: device or resource busy` — старый процесс ещё держал `lxd-tun0`), VPN
лежал ~80 с до ручного `restart`.

| Файл | Содержимое |
|------|-----------|
| `lxd/daemon.go` | `startRetryingBusy`: в `bootstrap` старт повторяется каждые 500 мс до 10 с, пока `isDeviceBusy(err)` (`errors.Is(err, syscall.EBUSY)` по цепочке `E.Cause` либо текст `device or resource busy`); первая попытка — `WARN … retrying for up to 10s`; пауза — `bootBusyRetrySleep` (ctx-aware, тесты подменяют); другая ошибка — окончательна сразу |
| `lxd/admin.go` | `GET /admin/status` на операторском mux тоже; корневой demux `pinnedOrOperator`: без сертификата с loopback-пира → операторский путь (секрет), иначе → пин (удалённый без сертификата получает прежний `401`); `isLoopbackPeer` вынесен из `requireLoopback` |
| `lxd/localclient.go` | `CoreStatus{Status, LastError}`, `(*LocalClient).Status()` — `GET /admin/status`, не-200 — ошибка с текстом демона |
| `lxd/update.go` | `updateEnv.coreStatus`/`coreStatusSkip`; шаг 8b `waitForCore`: 21 проба с паузой 1 с (счётчик, не часы — тесты мгновенны), `started` → ok, `fatal` → ошибка с `last_error`, `idle` до конца → `still idle after 20s`, без единого ответа → `core status unknown`, выход 0; провал ядра идёт в общий откат шага 8 с текстом `<ver> is up but the core did not start: …`. `coreProbe(stateDir)`: `daemon.json` → `loopbackAdminAddress` (loopback как есть, `0.0.0.0`/`::`/пустой хост → `127.0.0.1`/`::1`, только LAN → нет пробы), run-state `stopped` → нет пробы; `NewLocalClient(address, secret, tls)` |
| `lxd/bootstrap_test.go` | `TestBootstrapRetriesBusyDevice` (`busyReloader` со скриптованными ошибками) |
| `lxd/admin_test.go` | `TestAdminStatusOperatorRoute` |
| `lxd/update_test.go` | `TestUpdateWaitsForCore` (4 сценария + «пробы нет»), `TestLoopbackAdminAddress` (+ `coreProbe`) |
| `cmd/sing-box/cmd_lxd_lx.go` | `Long`: ожидание ядра |
| `docs-lx/lxd-daemon.md`, `.ru.md` | §8.6 шаг 7 → 7–8; операторские маршруты — `/admin/status`; `lx-changelog.md` Unreleased |

## Проверка

- `gofmt -l lxd/ cmd/` — пусто.
- `go vet -tags with_lxd,with_lx_command ./lxd/ ./cmd/sing-box/` для `GOOS=darwin|linux|windows`; `go build ./cmd/sing-box` без тегов (заглушка `versionExtraLx`) — чисто.
- `go test -tags "$(make -s -f Makefile.lx lx-print-tags)" -ldflags=-checklinkname=0 ./lxd/` (go1.26.8) — ok.
- Полная сборка на маке: `sing-box version` печатает `Platform: darwin-arm64`, `Init: launchd`, без `Update:`; `sing-box lxd update --dry-run` отказывает: «works on linux only», выход 1.

## Открыто

- Живой прогон lx.15-test128 → lx.16 на RouteRich 2026-10-12 — прошёл (подмена, сумма, procd, `/admin/commands` на lx.16 = 200, паспорт платформы пришёл), вскрыл §2.6. Ретрай `EBUSY` и шаг 8b на роутере ещё не прогонялись — следующий update (lx.16 → lx.17) должен показать `core started` в `update.log` и ни одной строки `TUNSETIFF` в `lxd.log` либо один `WARN … retrying`.
- `Bfree` считает место для root; на ФС с резервом для root это верно для нашего процесса.

---

## Режим малого места (§2.7, issue #79) — 2026-11-23

| Файл | Что |
|------|-----|
| `lxd/update_lowspace.go` (новый) | `runLowSpaceUpdate` (подготовка в `os.TempDir()`, gzip-копия, `exec`), `finishLowSpaceUpdate` (stop → unlink → запись → start → здоровье → откат), `serviceStopStart`, `stageRoom`, `FinishLowSpaceUpdate` |
| `lxd/update_lowspace_test.go` (новый) | обе стороны на фейковом хосте: успех, `--low-space`, переход по tar-заголовку, сбои подготовки, четыре причины отката, неудавшийся откат, сбои до `unlink`, `--dry-run` |
| `lxd/update.go` | `UpdateOptions.LowSpace`, `UpdateExitBroken = 3`, поля `updateEnv` (`tempDir`, `memAvailable`, `replaceProcess`, `writeBinary`); `noRoomError` и переход в режим на шагах 3 и 4; шаги 5 и 8–8b вынесены в `checkNewBinary` / `waitHealthy` (поведение обычного пути прежнее); `hostUpdateEnv` |
| `lxd/update_unix.go`, `update_windows.go` | `memAvailable` (`/proc/meminfo`), `replaceProcess` (`syscall.Exec`); на Windows — заглушки |
| `lxd/update_test.go` | фейковый хост получил `replaceProcess`; `TestUpdateRoomForTheNewBinary` ждёт отказ режима малого места |
| `cmd/sing-box/cmd_lxd_lx.go` | `--low-space`; скрытые `--finish-low-space`, `--target`, `--from-version`; `Long` |
| `.github/workflows/lx-release.yml` | шаг UPX: `qemu-user-static`, иначе `qemu-user`; имя эмулятора с суффиксом `-static` или без |
| `docs-lx/lxd-daemon.md`, `.ru.md` | §8.6: режим малого места, код выхода 3; строка CLI |

Проверка: `gofmt -l lxd cmd/sing-box` — пусто; `go vet` с тегами lx-ci для `GOOS=linux|windows|darwin`
на `./lxd/ ./cmd/sing-box/` — чисто; `go test` с тегами lx-ci `./lxd/` (go1.26.10) — ok.

Не проверено: живой прогон (TASKS п. 13); шаг UPX на раннере — до первого тега; `lx-changelog.md`
не тронут — секция пишется под тег, в который правка войдёт.

Зона конфликтов при мерже upstream: нет, апстримные файлы не тронуты.

---

## macOS через launchd (§2.8) — 2026-12-09

| Файл | Что |
|------|-----|
| `lxd/update.go` | допуск `darwin`; `launchdTarget` (задание загружено, программа plist — этот файл; область по вызывающему), `serviceRunning` (у launchd — `state = running`), случай `launchd` в `serviceCommands`, `refreshInstallMarker` (сайдкар копии под новый файл, возврат при откате), `shellQuoteArg`; режим малого места только на Linux; поле `updateEnv.launchdProgram` |
| `lxd/launchctl.go` (новый) | `parseLaunchctlPrint`, перенесён из `service_darwin.go` без изменений: без darwin-тега поток исполняется в тесте на любом хосте |
| `lxd/update_launchd_darwin.go` (новый) | `launchdProgram` (программа из plist области), `ServiceUpdateCommand` |
| `lxd/update_launchd_other.go` (новый) | заглушки вне macOS |
| `lxd/update_launchd_test.go` (новый) | фейковый macOS: успех с сайдкаром, откат, задание не загружено, чужая программа, `--low-space`, нехватка места, область пользователя; `shellQuoteArg` |
| `lxd/update_test.go` | отказ переведён с `darwin` на `windows`; `serviceCommands` для `launchd` |
| `cmd/sing-box/cmd_lxd_lx.go` | `prepareServiceConfig` дописывает `commands.update`; справка |
| `cmd/sing-box/cmd_version_lx.go` | строка `Update:` и на macOS |
| `docs-lx/lxd-daemon.md`, `.ru.md` | §7 шаг 3, §7.1, §8.5, §8.6 |

Проверка: `go vet` для `GOOS=darwin|linux|windows` на `./lxd/ ./cmd/sing-box/` — чисто; `go test
./lxd/ ./cmd/sing-box/` на macOS локально, на Linux под `-race` и на Windows в lx-ci (прогон
48168729492) — ok. Последовательность вызовов на Linux в прежних тестах не менялась.

**Живой прогон на Linux, NanoPi (FriendlyWrt 25.12, aarch64, procd), 2026-12-09.** Сборка
`cbca98a06` с версией `1.14.8-lx.51-rc.9`, отдельный каталог и своя procd-служба, конфиг без TUN,
`tls: false`. `--dry-run` — `installed 1.14.8-lx.51-rc.9, available 1.14.8-lx.51 (linux-arm64)`.
`POST /admin/commands/update` → через 12 с `done`, код 0:

```
update: installed 1.14.8-lx.51-rc.9, available 1.14.8-lx.51 (linux-arm64)
update: downloading sing-box-1.14.8-lx.51-linux-arm64.tar.gz
update: sha256 match
update: binary replaced: /root/upd129/sing-box is 1.14.8-lx.51
update: restarting upd129-lxd via procd
update: core started
update: done: 1.14.8-lx.51 is running
```

`/admin/info.version` — `1.14.8-lx.51`, `/admin/status` — `started`, рядом с бинарём нет ни
`.new`, ни `.old`. Плата возвращена в исходное: служба и каталог стенда удалены, снимки «до» и
«после» расходятся только счётчиками.

**Живой прогон на macOS, область пользователя (Mac владельца, arm64, macOS 26), 2026-12-09.**
Сборка `fdba174e8` с версией `1.14.8-lx.51-rc.9`, служба поставлена `--service=install-user` из
каталога с пробелом в пути, конфиг без TUN (`mixed` на loopback), `tls: true`, без sudo. Системная
служба владельца стояла рядом и не затронута (тот же pid до и после). Установщик сам записал
`"update": "'<путь с пробелом>/sing-box' lxd update"`. Команда запускалась только через демон:
клиент записан по коду, `POST /admin/commands/update` с его сертификатом.

| Случай | Итог |
|--------|------|
| Ядро запущено | `done`, код 0 за 13 с: `restarting gui/501/com.leadaxe.sing-box-lxd via launchd` → `core started` → `done: 1.14.8-lx.51 is running`. Команда пережила `kickstart -k` своего демона; проба ядра прошла по TLS |
| Ядро остановлено (`POST /admin/stop`) | `done`, код 0: `core status not checked: the core is stopped by the operator`; после рестарта ядро осталось `idle` |
| Ядро не стартует после подмены (файлу кеша стенда снят доступ) | код 2: `… is up but the core did not start: initialize cache-file: … permission denied, rolled back to 1.14.8-lx.51-rc.9`; `/admin/info.version` снова `rc.9`, сумма файла — прежней сборки, `.old` рядом нет |

После успешного обновления sha256 файла — `4ed0d535…9165`, та же, что у релизного ядра в папке
лаунчера: `--service=status` из него отвечает OK. Служба убрана `--service=uninstall --purge` без
sudo; системный plist при этом не тронут (команда без root на нём останавливается).

Попутно: служба `install-user` с конфигом, где у `cache_file` нет абсолютного пути, не поднимает
ядро — рабочий каталог задания launchd `/`, а он только для чтения (`open cache.db: read-only file
system`). К `lxd update` не относится, было и раньше; на стенде путь кеша задан явно.

**Живой прогон на macOS, системная область (служба лаунчера на том же Mac), 2026-12-09.** С
согласия владельца; ядро в демоне было остановлено (VPN выключен), TUN не поднимался.

1. `sudo <тестовая сборка> lxd --service=install` (пароль ввёл владелец): копия
   `/Library/PrivilegedHelperTools/sing-box-lxd` стала `rc.9`, plist побайтно прежний, клиент
   лаунчера остался записанным, в `daemon.json` появилась
   `"update": "/Library/PrivilegedHelperTools/sing-box-lxd lxd update"`. До установки на демоне
   lx.51 без `commands` маршрут `GET /admin/commands` отвечал 404.
2. Обновление запущено через отладочный API лаунчера (`/daemon/raw/rest` →
   `POST /admin/commands/update`, клиент в записи команды — `singbox-launcher`). Через 13 с `done`,
   код 0:

```
update: installed 1.14.8-lx.51-rc.9, available 1.14.8-lx.51 (darwin-arm64)
update: downloading sing-box-1.14.8-lx.51-darwin-arm64.tar.gz
update: sha256 match
update: binary replaced: /Library/PrivilegedHelperTools/sing-box-lxd is 1.14.8-lx.51
update: restarting system/com.leadaxe.sing-box-lxd via launchd
update: core status not checked: the core is stopped by the operator
update: done: 1.14.8-lx.51 is running
```

3. После: копия root:wheel 0755, sha256 `4ed0d535…9165` (релизная), сайдкар переписан —
   `version: 1.14.8-lx.51`, та же сумма, `source` — URL ассета релиза; `--service=status` из ядра
   в папке лаунчера — OK, код 0; `/daemon/status` лаунчера — `paired`, `reachable`,
   `daemon_version: 1.14.8-lx.51`, `service_state: ok`. Служба оставлена на релизе lx.51; от
   прогона в `daemon.json` осталась запись `commands.update`.

Не проверено:

- откат в системной области вживую (возврат сайдкара на настоящей копии) — покрыт тестом на
  фейковом хосте и живым откатом в области пользователя, где сайдкара нет;
- системная область с запущенным ядром и TUN: здесь ядро было остановлено. Проба ядра по TLS и
  случай «ядро запущено» прошли в области пользователя, без TUN. На роутере именно TUN дважды
  давал откат (§2.6: потомок команды наследовал дескриптор); простановка `FD_CLOEXEC` перед
  запуском команды и её тесты собираются под `unix` и на macOS исполняются, но с настоящим utun
  обновление не прогонялось;
- повторный запуск на уже обновлённой службе (`already up to date`) вживую не вызывался ни на
  NanoPi, ни на Mac (покрыт тестом);
- кнопка в интерфейсе лаунчера: вызов шёл через его отладочный API тем же клиентом;
- откат на Linux вживую не вызывался (покрыт тестами на фейковом хосте);
- `tls: true` на Linux-стенде: там проба ядра шла по HTTP (на macOS — по TLS).

Зона конфликтов при мерже upstream: нет, апстримные файлы не тронуты.
