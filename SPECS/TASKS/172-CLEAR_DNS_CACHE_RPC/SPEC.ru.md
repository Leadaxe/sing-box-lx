# SPEC: 172 — CLEAR_DNS_CACHE_RPC

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [006-OBSERVABILITY](../../FEATURES/006-OBSERVABILITY/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — очистка DNS-кэша ядра вызовом gRPC, без Clash API |
| Статус | I (implemented) — утверждено 2026-12-02 (владелец, состав — через AI PM); в `lx`, вышло в v1.14.7-lx.45. Тесты пакетов `daemon` и `libbox` зелёные с тегом и без (тест заглушки без тега lx-ci не гоняет, прогнан локально); CLI проверен против локального демона. В лаунчере и L×Box не прогонялось |
| Ветка | `lx` |
| Build-tag | `with_lx_command`; без тега вызов отвечает `Unimplemented` |
| Источник | [singbox-launcher#158](https://github.com/Leadaxe/singbox-launcher/issues/158), запрос 2026-12-02 |
| Связано | [014-LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.ru.md) (режим демона лаунчера), [013-DNS_GROUP](../../FEATURES/013-DNS_GROUP/FEATURE.ru.md) |

## 1. Назначение

Кнопка лаунчера «Clear DNS cache» в режиме демона не работает: лаунчер убирает `clash_api` из конфига, а единственная ручка очистки кэша — `POST /cache/dns/flush` Clash API. `ClearDNSCache` даёт тот же эффект вызовом gRPC, которым лаунчер и L×Box уже управляют ядром.

## 2. Вызов

`rpc ClearDNSCache(google.protobuf.Empty) returns (google.protobuf.Empty)` в блоке `lx_command` файла `daemon/started_service.proto`.

- Делает то же, что обработчик Clash API: вызывает `ClearCache()` DNS-роутера запущенного инстанса. Это очищает:
  - кэш ответов ядра в памяти и постоянный кэш ответов в cache-файле, если он включён. DNS-группа своего кэша не держит: её ответы лежат в этом же кэше;
  - кэш платформы (Android, Apple) и системный DNS-кэш ОС — последний сбрасывают tun-inbound'ы; без tun системный кэш не трогается, как и у Clash API;
  - обратное отображение адрес → домен и кэш ECH-имён.
- FakeIP не трогает: у Clash API это отдельная ручка `/cache/fakeip/flush`, в запросе её нет.
- Сервис не запущен — `FailedPrecondition`, как у `SetEndpointEnabled`. В контексте инстанса нет DNS-роутера — `Unavailable`.
- Режим attached (`Instance` без `*box.Box`): роутер берётся из контекста инстанса, как в остальных lx-вызовах.
- Вызов синхронный, параметров и полей ответа нет. Новых сообщений в proto нет.

## 3. Клиенты

- libbox: `CommandClient.ClearDNSCache() error`.
- CLI: `sing-box api dns clear-cache`.
- Лаунчер синкает `daemonpb` и поднимает `SYNC_REV`; до синка старый лаунчер нового вызова не видит и работает как раньше.

## 4. Где код

| Что | Где |
|---|---|
| строка в proto | `daemon/started_service.proto`, блок `lx:begin lx_command`; перегенерация `started_service.pb.go`, `started_service_grpc.pb.go` |
| обработчик | новый `daemon/started_service_dnscache_lx.go` (`with_lx_command`) и близнец-заглушка `started_service_dnscache_lx_stub.go` |
| libbox | новый `experimental/libbox/command_client_dnscache_lx.go` |
| CLI | новый `cmd/sing-box/cmd_api_dns_lx.go` (`with_lx_command`) |

Апстримные файлы: одна строка в proto и сгенерированный код.

## 5. Критерии

1. Вызов доходит до `ClearCache()` DNS-роутера инстанса один раз: тест с подставным роутером. Сама очистка — апстримный код, отдельно не тестируется.
2. Без запущенного сервиса — `FailedPrecondition`.
3. Сборка без `with_lx_command`: вызов отвечает `Unimplemented`, тест заглушки.
4. libbox-метод передаёт вызов и ошибку; метод виден в биндинге (сигнатура `() error`, в AAR — `clearDNSCache` у `CommandClient`).
5. `sing-box api dns clear-cache` против живого демона завершается кодом 0.

## 6. Чего нет

- Очистки FakeIP.
- Очистки кэша одного транспорта или одного домена.
- Изменений в Clash API: его ручка работает как раньше.
