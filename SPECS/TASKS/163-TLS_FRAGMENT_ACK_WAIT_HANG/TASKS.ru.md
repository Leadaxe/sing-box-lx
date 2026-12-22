# TASKS: 163 — TLS_FRAGMENT_ACK_WAIT_HANG

> 🌐 English version: **[TASKS.md](TASKS.md)**.

- [x] Воспроизвести зависание тестом на darwin (красный до фикса).
- [x] `Close` обрывает ожидание ACK до закрытия сокета.
- [x] Бюджет 10 с на ожидание в первой записи.
- [x] Тесты под `-race`, vet под linux/windows/darwin, сборка с `LX_TAGS`.
- [x] Реестр FEATURE 004, Roadmap, changelog.
- [ ] Стенд на Linux с фильтром, режущим пакеты с данными.
