# Документация sing-box-lx

> 🌐 English version: **[README.md](README.md)**.

В этой папке лежат документы для тех, кто пользуется ядром: пишет конфиг, выбирает узел, запускает демон, ищет
причину отказа. Каждый документ отвечает на один вопрос; какой — сказано в таблицах ниже. Что форк добавляет к
апстримному sing-box, по фичам, — в [корневом README](../README.md); как фича устроена внутри — в
[SPECS/FEATURES](../SPECS/FEATURES/README.ru.md).

## С чего начать

| Вопрос | Документ |
|---|---|
| Какие поля добавляет форк и какие у них умолчания | [lx-config.ru.md](lx-config.ru.md) |
| Нужен готовый конфиг со всеми полями | [lx-config-example.ru.md](lx-config-example.ru.md) |
| Узел работает в другом клиенте и не работает здесь | [protocols-transports.ru.md](protocols-transports.ru.md), затем [lx-reference-cores.ru.md](lx-reference-cores.ru.md) |
| Правило в `route.rules` не срабатывает, или программа ждёт вместо отказа | [lx-connection-path.ru.md](lx-connection-path.ru.md) |
| Группа выбирает не тот узел или прыгает между узлами | [lx-urltest.ru.md](lx-urltest.ru.md) |
| Узел подключён, а сайты открываются с задержкой или виснут | [mtu-ipv6-quic.ru.md](mtu-ipv6-quic.ru.md) |
| Соединения ждут или получают `endpoint is not ready yet` сразу после включения VPN | [lx-connection-path.ru.md](lx-connection-path.ru.md#пока-туннель-поднимается-соединение-ждёт); строки журнала WARP — [masque-explained.ru.md](masque-explained.ru.md#34-что-видно-в-журнале) |
| Батарея садится, когда в профиле много узлов WireGuard | [lx-energy.ru.md](lx-energy.ru.md) |
| Нужно ядро как служба на компьютере или роутере | [lxd-daemon.ru.md](lxd-daemon.ru.md) |
| Как посмотреть соединения, группы и узлы работающего ядра | [lx-cli.ru.md](lx-cli.ru.md) |

## Конфигурация

| Документ | О чём |
|---|---|
| [lx-config.ru.md](lx-config.ru.md) | Все фичи форка: build-тег, поля, умолчания, пример для каждой. |
| [lx-config-example.ru.md](lx-config-example.ru.md) | Один конфиг, в котором есть все поля сразу. |
| [lx-block.ru.md](lx-block.ru.md) | Корневой блок `lx`: глобальные настройки форка по подсистемам. |
| [protocols-transports.ru.md](protocols-transports.ru.md) | Полный справочник параметров протоколов и транспортов, с диагностикой. |

## Как устроены протоколы

Эти документы читают, когда вопрос «почему», а не «какое поле»: что протокол делает на проводе и как его
поддерживает ядро.

| Документ | О чём |
|---|---|
| [amneziawg-explained.ru.md](amneziawg-explained.ru.md) | AmneziaWG: WireGuard с изменённой формой пакетов; паддинг, декои, цена в MTU. |
| [masque-explained.ru.md](masque-explained.ru.md) | MASQUE и Cloudflare WARP: IP-пакеты внутри HTTP/3 или HTTP/2, размер пакета. |
| [warp-servers-2027-01.ru.md](warp-servers-2027-01.ru.md) | Серверы WARP: какие адреса и порты отвечают по WireGuard, HTTP/3 и HTTP/2, замер из трёх сетей. |
| [mtu-ipv6-quic.ru.md](mtu-ipv6-quic.ru.md) | Размер пакета в туннеле: MTU, пороги IPv6 и QUIC, все типы узлов, указатель по симптомам. |
| [xray-protocols-explained.ru.md](xray-protocols-explained.ru.md) | REALITY, Vision, XHTTP и VLESS `encryption`. |
| [trusttunnel-protocols-explained.ru.md](trusttunnel-protocols-explained.ru.md) | TrustTunnel, протокол AdGuard VPN. |

## Маршрутизация, группы и трафик

| Документ | О чём |
|---|---|
| [lx-connection-path.ru.md](lx-connection-path.ru.md) | Путь соединения через ядро: два прохода правил, сниффинг, `lx.fast_fail`. |
| [lx-urltest.ru.md](lx-urltest.ru.md) | Режимы `urltest`: самый быстрый узел, пул для балансировки, резерв по порядку списка. |
| [lx-chain.ru.md](lx-chain.ru.md) | Outbound `chain`: многохоповый путь из существующих узлов и групп. |
| [lx-dns-group.ru.md](lx-dns-group.ru.md) | Группа DNS-серверов под одним тегом: когда один молчит, отвечает другой. |
| [lx-sniff.ru.md](lx-sniff.ru.md) | Снифферы протоколов для трафика из LAN. |
| [mtu-ipv6-quic.ru.md](mtu-ipv6-quic.ru.md) | Размер пакета в туннеле: MTU, IPv6 и QUIC; что ядро подстраивает само и что настраивают руками. |
| [lx-energy.ru.md](lx-energy.ru.md) | Экономия батареи и памяти: простаивающие узлы WireGuard и AmneziaWG засыпают. |
| [lx-impair.ru.md](lx-impair.ru.md) | Тестовый outbound `impair`: намеренно плохая линия для испытаний балансировки. |

## Демон lxd и наблюдаемость

| Документ | О чём |
|---|---|
| [lxd-daemon.ru.md](lxd-daemon.ru.md) | Руководство оператора: что такое `sing-box lxd`, как его поставить и настроить. |
| [lxd-grpc-api.ru.md](lxd-grpc-api.ru.md) | Как клиент читает живое состояние демона по gRPC. |
| [lx-observability.ru.md](lx-observability.ru.md) | Дополнения клиентского API, которые вызывает L×Box. |
| [lx-cli.ru.md](lx-cli.ru.md) | Команды `sing-box api` и `sing-box tools`: спросить работающее ядро и проверить узел без него. |
| [openwrt-vpn-ssid.ru.md](openwrt-vpn-ssid.ru.md) | Отдельный Wi-Fi на OpenWrt, трафик которого идёт через ядро. |

## Проект

| Документ | О чём |
|---|---|
| [consumers.ru.md](consumers.ru.md) | Кто поставляет или встраивает sing-box-lx; что менять авторам клиентов на 1.15 и между её пререлизами. |
| [lx-reference-cores.ru.md](lx-reference-cores.ru.md) | Какой соседний проект на какой вопрос о wire-протоколе отвечает. |
| [arch-map/](arch-map/README.md) | Интерактивная карта ядра по слоям: <https://leadaxe.github.io/sing-box-lx/>. |
| [lx-release-runbook.ru.md](lx-release-runbook.ru.md) | Как делается мерж апстрима и выпуск релиза. |
| [releases/](releases/) | Заметки к каждому релизу. |
| [lx-changelog.md](lx-changelog.md) | Инженерный журнал изменений. |
| [donate.ru.md](donate.ru.md) | Как поддержать проект. |
