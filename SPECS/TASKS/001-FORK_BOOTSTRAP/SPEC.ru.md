# SPEC: 001 — FORK_BOOTSTRAP

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [BUILD_CI_CD](../../FEATURES/001-BUILD_CI_CD/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) |
| Статус | C (complete) |

Заложить скелет downstream'а `sing-box-lx`: remotes, рабочая ветка, build-теги, версия с `-lx`, конвенция маркеров `// lx:` и шаблон гейтинга. После задачи репозиторий — корректный «upstream + ноль фич», готовый принимать XHTTP ([SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.ru.md)) и AWG ([SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md)).

---

## 1. Проблема / контекст

`Leadaxe/sing-box-lx` — форк-зеркало upstream (родословная `SagerNet/sing-box` сохранена). До этой задачи у него не было инфраструктуры downstream'а, при которой каждое будущее изменение изолировано и ребейзопригодно (см. [CONSTITUTION §3](../../CONSTITUTION.ru.md)).

## 2. Требования

### 2.1 Git
- `origin = Leadaxe/sing-box-lx`, `upstream = SagerNet/sing-box`. (сделано)
- Ветка `lx` базируется на стабильном теге `v1.13.13`. (сделано)
- Default branch на GitHub = `lx`; шумные зеркальные ветки (`dependabot/*`, `dev-*`, `copilot/*`) — вне внимания (можно удалить с origin, не обязательно).

### 2.2 Build-теги
- Ввести `with_xhttp` и `with_awg` как опознаваемые теги проекта (фактический код — в [SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.ru.md) и [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md)). Зафиксировать канонический набор тегов сборки lx в одном месте (см. PLAN), переиспользуемый в DoD и CI.
- Инвариант: без `with_xhttp`/`with_awg` бинарь ведёт себя как upstream.

### 2.3 Версия
- `sing-box version` должен печатать суффикс `-lx.N` (напр. `1.13.13-lx.1`).
- Суффикс задаётся при сборке (ldflags), не хардкодом в исходниках upstream (минимальный дифф).

### 2.4 Конвенции
- Документировать и применять маркеры правок upstream-файлов: `// lx:begin <feat>` … `// lx:end <feat>`.
- Принять шаблон гейтинга `include/<feat>.go` (+ `<feat>_stub.go`), как у upstream `include/wireguard.go`.

### 2.5 CI-скелет
- Минимальный workflow: сборка `lx` с каноническим набором тегов под linux/amd64 + `go vet` + `sing-box check` на sample-конфиге. (Полная матрица и авто-ребейз — в [SPEC 004](../004-BUILD_CI_RELEASE/SPEC.ru.md).)

## 3. Критерии приёмки

- `go build ./...` (без тегов) — ок.
- `go build -tags "<канон lx>" ./cmd/sing-box` — ок (теги пока no-op).
- Собранный бинарь: `./sing-box version` содержит `-lx.`.
- Имя выходного файла — `sing-box`.
- CI-скелет зелёный на push в `lx`.

## 4. Вне скоупа

- Любой код XHTTP/AWG (это [SPEC 002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.ru.md) и [SPEC 003](../003-AWG2_CLIENT_ENDPOINT/SPEC.ru.md)).
- Полная CI-матрица, релизы, авто-ребейз (это [SPEC 004](../004-BUILD_CI_RELEASE/SPEC.ru.md)).
