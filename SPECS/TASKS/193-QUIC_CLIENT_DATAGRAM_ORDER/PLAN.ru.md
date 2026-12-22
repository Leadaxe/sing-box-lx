# План

> 🌐 English version: **[PLAN.md](PLAN.md)**.

1. Репозиторий форка `Leadaxe/sing-quic-lx` (обычный репозиторий с полной историей: форкнуть
   репозиторий SagerNet GitHub не даёт). Ветка `lx` от пина `lx` (`a512d1004402`), ветка `lx-1.15`
   от пина `lx-1.15` (`5d931954bd65`).
2. На обеих ветках: коммит автора через cherry-pick с `-x`, затем наш для `tuic` и `hysteria` —
   `loopMessages` вызывает `receiveMessages`, который обрабатывает каждую датаграмму в горутине
   чтения; тест порядка в каждом пакете.
3. Ядро: сабмодуль `submodules/sing-quic` (в `.gitmodules` ветка `lx` на `lx`, `lx-1.15` на
   `lx-1.15`), блок `replace` `lx:begin sing-quic-order` в `go.mod`, строки `sing-quic` убраны из
   `go.sum`, шаг lx-ci с тестами порядка форка.
4. Ветки форка отправляются раньше веток ядра.
5. Документы: списки форк-сабмодулей (AGENTS, CONSTITUTION, IMPLEMENTATION_PROMPT, CONTRIBUTING,
   README, задача [004](../004-BUILD_CI_RELEASE/SPEC.ru.md), раннбук §1, §2a, §3), строка HOTFIXES, changelog.
