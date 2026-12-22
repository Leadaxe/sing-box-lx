# HISTORY — SPEC 066: справочник клиентов lxd

Как менялась [SPEC](SPEC.md). Актуальное состояние — в SPEC.md.

## 2026-12-22 — пустой список источников

**Было.** Когда ни один источник ничего не дал, `GET /admin/clients-info` отдавал
`"sources": null`. **Стало.** `"sources": []`, как и обещает SPEC («пустой
`sources`»). Тест — `TestClientInfoEmptySnapshotIsAMapNotNull`.
