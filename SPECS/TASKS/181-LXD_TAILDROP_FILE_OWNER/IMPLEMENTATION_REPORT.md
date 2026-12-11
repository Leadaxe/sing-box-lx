# IMPLEMENTATION REPORT 181

[SPEC](SPEC.md) · [PLAN](PLAN.md) · [TASKS](TASKS.md) · [HISTORY](HISTORY.md)

## Что сделано (2026-12-11)

Ветка `lx-spec181-183-owners`, вместе с [183](../183-LXD_FOREIGN_DIRS/SPEC.ru.md).

**Ядро** (`with_tailscale`):
- `common/lxtaildrop/lxtaildrop.go` — переменная `FileCreated func(*os.File) error`; без демона она `nil`, поведение апстримное (`0644` от umask).
- `protocol/tailscale/taildrop.go` — блоки `// lx:`: хук зовётся на недокачанном файле сразу после `root.OpenFile`; ошибка хука закрывает файл, ставит его на удаление и обрывает приём. Поле `disabled`: с ним `readDirectory`, `openFile`, `deleteFile` отвечают `ErrTaildropDisabled`, `start` ничего не делает.
- `protocol/tailscale/endpoint.go` — при `disable_taildrop` папка не создаётся (§5.4).

**Демон:**
- `lxd/trustdir*.go` — обход пути покомпонентно с раскрытием ссылок, общий с 183; допустимые владельцы — параметр (`rootTrustRule`, `daemonTrustRule`), режим файла для журналов, режим «только раскрыть ссылки» для сравнения путей, тексты и советы §3.1 183. `makeTrustedDir` создаёт недостающее по одному каталогу и ставит владельца и права по дескриптору.
- `lxd/taildrop_owner.go` — `tailscale.taildrop_owner`: имя или число, группа по умолчанию — основная группа пользователя, тексты выключения из §2; без `nobody` — 65534 с `WARN`.
- `lxd/taildrop_dirs.go` — свои папки (`<temp>/sing-box-lxd`, `taildrop_dir`, папки узлов) за root с группой владельца `0750`; чужое на месте `<temp>/sing-box-lxd` отодвигается один раз через `rename` без замены (`RENAME_NOREPLACE` / `RENAME_EXCL`); проверка папки §4.2; пересечение `taildrop_dir` с папками демона (§4.1).
- `lxd/taildrop_pass*.go` — хук демона (`Chown` и `Chmod 0600` по дескриптору) и проход на старте по папкам узлов.
- `lxd/tailscale_path.go` — `disable_taildrop: true` в копии для ядра у узлов с непригодной папкой, `WARN` узла, `422` для `taildrop_directory` среди папок демона (§4.3).
- `lxd/dirs.go` — `taildrop_dir` старт не роняет, запасной папки `<state_dir>/taildrop` больше нет.
- §6 по сверке 2026-12-11: у демона не от root папка Taildrop и вся цепочка выше проверяются правилом 183 §2.1 (`trustedDir` с правилом демона) вместо проверки одной папки по 180 §3.2 шаг 5; создаётся тем же обходом, срок хранения не трогает непрошедшую папку; на Windows — как было. Тест `TestTaildropNonRootChain`.
- `.github/workflows/lx-ci.yml` — шаг «go test (lxd owners, root)»: тестовые бинари собираются от пользователя раннера и запускаются под `sudo`.

## Проверка

| Что | Как | Итог |
|-----|-----|------|
| Тесты демона | `go test -count=1 -ldflags=-checklinkname=0 -tags "<LX>,with_lxd" ./lxd/` на macOS | зелёные |
| Тесты ядра | `go test … ./protocol/tailscale/ -run Taildrop` на macOS | зелёные (под root — пропуск) |
| Тесты под root | шаг `sudo` в lx-ci, фильтр `Root\|Taildrop\|Trust\|DaemonDirs` и `Taildrop` | зелёные, lx-ci run 48669821565 на e9cf66574; первый прогон нашёл три ошибки самих тестов (папка `0777` под umask 0, права папки в тесте отодвигания), исправлены |
| Сборка | `go vet` под darwin, linux/arm64, linux/arm, linux/mipsle softfloat, linux/386, windows | чисто |
| Слияние с `lx` | `git merge-tree origin/lx HEAD` | без конфликтов |

## Что не проверено

- Роутер с OpenWrt, USB-диск `vfat`/`exfat` (папка без владельцев должна выключать Taildrop).
- Приём настоящего файла от участника tailnet под демоном: владелец проверен тестом ядра с подставным хуком, не на живом узле.
- Служба Windows: там ключ `taildrop_owner` только даёт `WARN`.

## Отступления и решения по ходу

- «Свои папки демона» — это раскладка по умолчанию (ключа `taildrop_dir` нет). Проход на старте обходит только папки узлов `<taildrop_dir>/<узел>` и старые `<зона>/<узел>/taildrop`; сами `<temp>/sing-box-lxd` и `taildrop_dir` он не обходит, чтобы не писать `WARN` о папках узлов. Папка оператора со старой группой после смены `taildrop_owner` выключает Taildrop с подсказкой `chgrp`.
- Apply считает копию для ядра дважды: для проверки и после создания папок узлов, чтобы неудача создания выключила Taildrop в той копии, с которой ядро стартует.
- Риск: last-good с `taildrop_directory`, который теперь даёт `422`, не загрузится (тот же класс, что и конфликт двух узлов с одной папкой).
