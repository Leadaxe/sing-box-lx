# TASKS — 040-SINGTUN_ACCEPTLOOP_SELFHEAL

> 🌐 English version: **[TASKS.md](TASKS.md)**.

- [x] Сабмодуль `submodules/sing-tun` на upstream `2d9b8aed5fe2` + `replace` в go.mod; сборка ядра без правок — идентична (санити)
- [x] Патч `stack_system.go`: closing-флаг, атомарные `tcpPort`/`tcpPort6`, самолечение `acceptLoop` (warn + relisten + счётчик)
- [x] Тест red/green: убийство listener'а мимо `System.Close` → восстановление; красный на апстрим-коде подтверждён прогоном (FAIL 5s timeout)
- [x] Регрессия: штатный `System.Close()` — без warn/восстановлений (`TestSystemAcceptLoopQuietOnClose`)
- [x] `go build ./...` ядра с replace; `gofmt -l` чист; `go test -race -count=5` зелёный; полный тест-набор форка зелёный
- [x] Скорректировать по результатам воркфлоу-аудита LxBox: все 16 статических сценариев опровергнуты → план поимки триггера = fdsan FATAL на устройстве (задача в репо LxBox, чип создан)
- [x] Доки: строка реестра HOTFIXES + changelog-секция v1.14.0-lx.17-rc.4 (тег не резался)
- [x] Device-прогон (AAR + LxBox) — критерий SPEC §4: подтверждён живыми восстановлениями на устройстве (см. шапку SPEC)
- [x] 2026-12-01, инцидент lex: `EMFILE` и родственные ошибки `Accept` — ожидание с паузой на том же listener'е; relisten повторяется, пока стек жив (`stack_system.go`, `stack_system_selfheal_{nonwindows,windows}.go`)
- [x] Тесты `stack_system_selfheal_unix_test.go`: красные на прежнем коде патча, зелёные на новом (`go test -race -count=3`); `go vet` под linux, сборка под windows
- [x] Пауза между повторными пересозданиями listener'а без принятых соединений (тестом не покрыта)
- [x] Бамп гитлинка `submodules/sing-tun` в суперпроекте (`92e253b`, не запушен)
- [x] Шаг `lx-ci`: тесты `TestSystemAcceptLoop*` форка на Linux-раннере под `-race`
- [ ] Push сабмодуля, затем суперпроекта; строка в changelog следующего релиза
- [x] Тесты форка на Linux: NanoPi (arm64, ядро 6.1), тестовый бинарь без tun — новый код зелёный, прежний красный
- [ ] Живой прогон ядра на роутере: tun + `ulimit -n` ниже рабочего числа соединений, TCP возвращается без рестарта
