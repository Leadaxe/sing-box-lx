# SPEC: 220 — OPTION_LIMITS

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.ru.md) · [CHAIN](../../FEATURES/015-CHAIN/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | F (feature) — пределы числовых полей XHTTP и того, что меняет `rewrite` цепочки |
| Статус | I (реализовано) — в релизах с `v1.14.12-lx.65` и `v1.15.0-lx.1-rc.18` ([HISTORY.md](HISTORY.md)) |
| Build tag | `with_xhttp`, `with_lx_chain` |
| Связано | [002](../002-XHTTP_CLIENT_TRANSPORT/SPEC.ru.md) и [059](../059-XHTTP_XMUX/SPEC.ru.md) (поля), [073](../073-CHAIN/SPEC.ru.md) (цепочка) |

## XHTTP: слишком большие значения

Значение выше предела приводится к нему при создании узла. Конфиг загружается, в журнале одно предупреждение на узел, в нём все уменьшенные поля.

| Поле | Предел |
|---|---|
| `x_padding_bytes` | 65535 |
| `session_length` | 1024 |
| `sc_max_each_post_bytes` | 16777216 (16 МиБ) |
| `sc_min_posts_interval_ms` | 60000 (минута) |
| `xmux.max_connections` | 1024 |
| `xmux.max_concurrency`, `xmux.c_max_reuse_times`, `xmux.h_max_request_times`, `xmux.h_max_reusable_secs`, `xmux.h_keep_alive_period` | 2147483647 |

1. До предела значение действует, как написано, и запросы на проводе не меняются.
2. В диапазоне уменьшаются оба конца. Число, которое не помещается в машинное, — тоже значение выше предела, а не ошибка загрузки.
3. У `uplink_chunk_size` своего предела нет: кусок — часть POST и длиннее его не бывает.
4. Отрицательное число во второй половине диапазона считается нулём. Отрицательный `h_keep_alive_period`, как и раньше, выключает пинги.
5. Остальные проверки по-прежнему дают ошибку загрузки: текст вместо числа, `session_table` без `session_length`, слишком мало идентификаторов сессии. Идентификаторы всех длин из `session_length` считаются вместе, как в Xray: нужно не меньше 2³¹.

Предупреждение: `xhttp: outbound <tag>: values above the limit are reduced to it: x_padding_bytes 100000 -> 65535`.

## `rewrite` цепочки: чего он не меняет

`rewrite` настраивает узел под его позицию. Куда узел подключается, чем входит и как проверяет сервер, остаётся таким, как записано в самом узле.

| Что | Поля |
|---|---|
| Куда | `server`, `server_port`, `server_ports`, `servers`, `peers` целиком, `path`, `service_name`, `uri`, `host` (и в `headers`), `domain_resolver`, `handshake_detour`, `realm`, `http_client`, адреса управляющих и relay-серверов Tailscale и NetBird, `exit_node`, `plugin` и `plugin_opts`, настройки процесса Tor |
| Чем | `uuid`, `username`, `user`, `password`, `psk`, `method`, закрытые и общие ключи, `auth*`, токены, `cookie`, клиентские сертификаты, `encryption`, `obfs.type` и пароль `obfs`, `state_directory` |
| Как проверяется сервер | в `tls`: `enabled`, `insecure`, `server_name`, `disable_sni`, `certificate*`, `reality`, `ech`; открытые ключи, `host_key*`, `peer_fingerprint` и подобное у других протоколов; `profile` у MASQUE |

Полный список — `protocol/chain/rewrite_fields.go`. Остальное менять можно: `mtu`, keepalive, тайм-ауты, `multiplex`, `flow`, параметры AmneziaWG, паддинг XHTTP, `alpn`, `utls`, версии и фрагментацию TLS.

1. Такое поле пропускается, остальная часть патча применяется, конфиг загружается.
2. Правило действует и на вложенные поля, и на `null`: удаление ключа — тоже изменение.
3. Значение, которое заменяет или удаляет объект целиком, пропускается, если в объекте есть такое поле: `"tls": null`, `"transport": null`. `"multiplex": null` работает.
4. Регистр букв в ключе не важен, как и в конфиге.
5. В журнале одно предупреждение на цепочку и тип узла, с именами полей и без значений: `chain <tag>: rewrite[vless] does not change where a node connects, its credentials and the check of the server, skipped: server, tls.insecure`.
6. `detour` в `rewrite` — ошибка загрузки, как и раньше.

## Код

- `transport/v2rayxhttp/limits_lx.go` — пределы; `client.go` применяет их после разбора полей.
- `protocol/chain/rewrite_fields.go` — список и отбор полей патча; вызывается из `rewriteNode`.

## Тесты

Все идут в `lx-ci`.

- `transport/v2rayxhttp/limits_lx_test.go` — каждое поле на пределе, выше него и с числом длиннее машинного; одно предупреждение на узел; длина настоящих паддинга и идентификатора сессии.
- `protocol/chain/rewrite_fields_test.go` — вложенные поля, `null`, объекты целиком, регистр ключей, предупреждение. `TestRewriteFieldsClassified` обходит опции всех типов узлов: новое поле, похожее на адрес, учётные данные или проверку, роняет его, пока не попадёт в один из списков.
