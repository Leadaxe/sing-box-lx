# SPEC: 230 — SMALL_DEFECTS

> 🌐 English version: **[SPEC.md](SPEC.md)**.

**Фича:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.ru.md)

| Поле | Значение |
|------|----------|
| Тип | B (баг) — шесть небольших дефектов: один апстримный (§4), остальные наши |
| Статус | I (реализовано) — в ветках обеих линий, в релизах ещё нет. Каждая правка закрыта тестом, который без неё падает; на живых сетях и устройствах не проверялось ([HISTORY.md](HISTORY.md)) |
| Build-тег | нет; сон узлов из §1 — часть `with_lx_idle_suspend`, `lxd` из §5 — `with_lxd` |
| Связано | [020](../020-MULTI_WG_IDLE_BUFFER_HEAT/SPEC.ru.md) (сон WireGuard), [062](../062-MASQUE_CONFIG_SCHEMA/SPEC.ru.md) (блок `tls` у masque), [163](../163-TLS_FRAGMENT_ACK_WAIT_HANG/SPEC.ru.md) (`tls.fragment`) |

## 1. Узел, выбранный только для UDP, засыпал как ненужный

Линия 1.14, сборки со сном узлов (Android).

Группа `urltest` в режиме `fastest` выбирает узел для UDP отдельно от узла для TCP. Сон считал нужным только узел для TCP, поэтому узел WireGuard, выбранный лишь для UDP, засыпал по короткому сроку `lx.wg.idle.suspend`.

Правило: в активное дерево маршрутизации входят оба выбранных узла. На 1.15 так было и раньше.

## 2. `disable_sni` у своего сервера MASQUE

Линия 1.14, узел `masque` с `profile: standard`.

С `tls.disable_sni` и без `tls.insecure` узел не соединялся никогда: библиотека TLS берёт имя для проверки из SNI и без него отказывалась начинать.

Правило: ClientHello уходит без имени, а сертификат проверяется полностью: цепочка и имя из `tls.server_name`, без него — из `server`. Адрес IP в `server` сверяется с адресами в сертификате.

## 3. `tls.certificate` у своего сервера MASQUE

Линия 1.14, узел `masque`.

1. На `profile: standard` ключи `tls.certificate` и `tls.certificate_path` не действовали, и сервер со своим сертификатом отвергался. Теперь сервер проверяется по ним вместо системного хранилища, как у остальных узлов.
2. Конфиг с негодным значением загружается, как раньше: в журнале `WARN`, сервер проверяется по системному хранилищу.
3. На `profile: cloudflare` сервер проверяется по `public_key`. Эти ключи там игнорируются, теперь с `WARN`.
4. Остальные ключи `tls`, которые узел не применяет, названы в одном `WARN` при загрузке; сама загрузка не меняется. `client_certificate`, `client_key` и их формы `_path` не действуют никогда. `certificate_public_key_sha256`, `min_version`, `max_version`, `cipher_suites`, `curve_preferences`, `handshake_timeout` и `spoof` не действуют на HTTP/3, то есть и на `standard` при любом `vhttp`. Текст строки — в [062 §4](../062-MASQUE_CONFIG_SCHEMA/SPEC.ru.md).

## 4. Разрез ClientHello в начале имени

Обе линии, код апстрима: `tls.fragment`, `tls.record_fragment` и методы `fragment` и `record_fragment` блока `lx.sniff_guard`.

Место разреза выбиралось случайно внутри первой метки имени, считая и её начало. При разрезе в начале имя целиком уходило вторым куском. У `www.example.com` так было в одном случае из трёх, у `a.example.com` и `x.com` — всегда.

Правило:

1. Разрез проходит внутри первой метки длиной от двух букв, её начало не берётся. Остальные места по-прежнему равновероятны.
2. Метки из одной буквы пропускаются: `a.example.com` режется внутри `example`, `x.com` — внутри `com`.
3. Имя только из однобуквенных меток режется после первой буквы. Имя из одной буквы разрезать негде.
4. На 1.14 имя с пустой меткой (`.example.com`) или точкой в конце больше не роняет ядро: раньше выбор места паниковал. Такое имя может прислать программа, чей трафик идёт через правило с `tls_fragment`.

На 1.15 метод `disorder` режет иначе и правкой не затронут.

## 5. Отказы `lxd` на Linux

Обе линии. На Linux отказы для `--service=copy`, `--service=status`, `--exec-dir` и `--keep-copy` называли их «macOS-only», хотя они есть и на Windows. Теперь названы обе платформы. То же исправлено в отказах на платформах без установщика службы.

## 6. Размер загрузки в скрипте сноса OpenWrt

Обе линии. Вопрос об удалении бинаря обещал загрузку около 21 МБ, а архив arm64 весит 28,6 МБ. Размер зависит от платформы и версии, поэтому из вопроса он убран.

## Код

- §1: `ActiveTags` в `protocol/group/urltest_balance_lx.go`. Сторож `TestURLTestUDPNodeIsReachable_LX` в `lx-test/startclose`, на обеих линиях.
- §2, §3: `protocol/masque/server_certificate_lx.go` и вызовы в `NewOutbound`. Сторожа `TestLxStandardServerCertificate`, `TestLxStandardDisableSNI`, `TestLxServerCertificateNotApplied`, `TestLxIgnoredTLSKeysNamed`. На 1.15 узла `masque` нет.
- §4: `common/tlsfragment/split_lx.go`, вставки `// lx: SPEC 230` в `conn.go`. Сторожа `TestLxSplitInsideServerName` и `TestLxSplitOddServerName`.
- §5: `lxd/service_linux.go`, `lxd/service_stub.go`. Сторож `TestRefusalsNameBothPlatforms`.
- §6: `scripts-lx/openwrt/lxd-openwrt-uninstall.sh` и русская копия.

Условие снятия есть только у §4: апстрим сам не режет имя в его начале, и `TestLxSplitInsideServerName` проходит без `splitOffsetLx`.
