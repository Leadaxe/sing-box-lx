# TASKS: 162 — HTTP_FORWARD_CLIENT_GONE

> 🌐 English version: **[TASKS.md](TASKS.md)**.

Подготовка (2026-11-25):

- [x] Разобрать дефект на 1.14 и 1.15, затронутые пути.
- [x] Сравнить варианты для 1.14 (сторож, форк `sing`) — [HISTORY.md](HISTORY.md).
- [x] Решение владельца: на 1.14 не чиним, на 1.15 — в `transport/http`.
- [x] Алгоритм и размещение проверены на Fable.

Реализация (после перехода на 1.15, ветка `lx-1.15`):

- [x] Сверить номера строк `forward.go`, `server_h2.go` с текущим `upstream/testing` (`3e6a65787`).
- [x] Тест «GET к молчащему узлу» — красный без сторожа, зелёный с ним.
- [x] `transport/http/forward_watch_lx.go` и вставки `// lx: SPEC 162`.
- [x] Тесты под `-race`: уход клиента, keep-alive, pipelining, соединение без дедлайнов; пакет в lx-ci. Не написаны: POST 1 МБ, Upgrade до 101, клиент по TLS.
- [ ] Решить с владельцем: жёсткий разрыв трубы и в HTTP/2 / HTTP/3.
- [ ] Стенд на loopback: `mixed` + `direct` + молчащий сервер.
- [x] Сборка с `LX_TAGS` и без тегов.
- [x] Реестр HOTFIXES, Roadmap, changelog.
- [ ] IMPLEMENTATION_REPORT.
- [ ] Ответ в issue #84 со ссылкой на коммит.
