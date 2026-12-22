// Scenario: a QUIC (UDP) flow from an app through TUN to a proxy group.
ARCHMAP.scenarios.push({
  id: "udp",
  title: "UDP и QUIC",
  lead: "Браузер открывает тот же сайт по HTTP/3. Это UDP: рукопожатия нет, первый же пакет несёт данные.",
  config: [
    "inbounds: tun-in = tun, стек по умолчанию",
    "route.rules:",
    "  0: { action: sniff }",
    "  1: { protocol: dns, action: hijack-dns }",
    "  2: { domain_suffix: example.com, outbound: proxy }",
    "route.final: direct",
    "outbounds: proxy = urltest [node-a, node-b]"
  ],
  fields: ["Inbound", "Network", "Destination", "Protocol", "Domain", "Правило", "Выход", "Таймаут"],
  steps: [
    {
      node: "world.app",
      title: "Первый пакет QUIC",
      text: [
        "Браузер отправляет на 93.184.215.14, порт 443, пакет QUIC Initial. В отличие от TCP, в нём уже есть данные: ClientHello с именем сервера, зашифрованный ключом, который вычисляется из самого пакета."
      ],
      wire: [["IP", "172.19.0.1 → 93.184.215.14"], ["UDP", ":50411 → :443"], ["QUIC", "Initial · ClientHello"]]
    },
    {
      node: "stack.dispatcher",
      title: "Новый поток",
      text: [
        "Пакет прочитан из TUN, потока в таблице нет. Стек задерживает пакет и запрашивает вердикт, передавая сам пакет."
      ],
      src: ["tun:flow_dispatch.go#judge"]
    },
    {
      node: "route.prematch",
      title: "Сниффинг уже на первом пакете",
      text: [
        "Здесь UDP отличается от TCP. Правило sniff выполнимо сразу: данные есть в первом пакете. Роутер узнаёт протокол и домен ещё до сборки соединения и идёт по правилам дальше. Если снифферу мало одного пакета, роутер сразу отвечает «продолжать».",
        "Правило 2 совпадает и ведёт на группу proxy. Роутер разворачивает группу до узла и проверяет, принимает ли он IP-пакеты. Узел vless не принимает — ответ «продолжать»."
      ],
      src: ["core:route/route.go#PreMatch", "core:common/sniff/sniff.go#PeekPacket", "core:route/route.go#preMatchFlow"]
    },
    {
      node: "stack.terminate",
      title: "Пакетное соединение",
      text: [
        "Вердикт Accept. У UDP нет соединений, поэтому стек создаёт своё: все пакеты с одного адреса и порта приложения считаются одним пакетным соединением, куда бы они ни шли. Так по умолчанию; режим меняет настройка udp_mapping. Вход получает его и создаёт метаданные."
      ],
      src: ["tun:stack_go_udp.go", "core:protocol/tun/inbound.go#NewPacketConnectionEx"],
      set: { "Inbound": "tun-in (tun)", "Network": "udp", "Destination": "93.184.215.14:443" }
    },
    {
      node: "sniff.packet",
      title: "Сниффер читает пакеты",
      text: [
        "В полном обходе правил sniff выполняется снова, теперь над пакетным соединением. Сниффер QUIC расшифровывает Initial и достаёт имя сервера. Если ClientHello не поместился в один пакет, сниффер ждёт следующие.",
        "Прочитанные пакеты сохраняются и уйдут серверу первыми."
      ],
      src: ["core:route/route.go#actionSniff", "core:common/sniff/quic.go"],
      set: { "Protocol": "quic", "Domain": "example.com" }
    },
    {
      node: "route.rules",
      title: "Правило 2: совпал домен",
      text: [
        "Дальше как в TCP: правило по домену, выход proxy, разворот останавливается на группе, трекеры берут соединение на учёт.",
        "Если бы правило отклонило поток, роутер помнил бы это 30 секунд после последней попытки. Браузер повторяет QUIC пакетами, в которых имени может уже не быть; повтор отклонит то же правило."
      ],
      src: ["core:route/route.go#routePacketConnection", "core:route/group_resolve_lx.go#resolveOutboundLx", "core:route/udp_refusal_lx.go#rememberRefusalLx"],
      set: { "Правило": "2: domain_suffix=example.com → route(proxy)", "Выход": "proxy (urltest)" },
      lx: "part"
    },
    {
      node: "conn.packet",
      title: "Менеджер открывает пакетный сокет",
      text: [
        "Менеджер просит у выхода не поток, а пакетный сокет. Группа выбирает узел, узел открывает соединение со своим сервером и переносит UDP-пакеты внутри него."
      ],
      src: ["core:route/conn.go#NewPacketConnection", "core:protocol/group/urltest.go#ListenPacket"]
    },
    {
      node: "net.proxy",
      title: "UDP внутри соединения с сервером",
      text: [
        "По сети идёт не UDP на example.com, а соединение узла с его сервером. Сервер распаковывает пакеты и отправляет их на адрес назначения уже как обычный UDP."
      ],
      wire: [["IP", "устройство → сервер node-a"], ["TCP", ":443"], ["TLS", "к серверу node-a"], ["VLESS", "UDP → 93.184.215.14:443"], ["QUIC", "Initial · ClientHello"]]
    },
    {
      node: "conn.nat",
      title: "Адрес в ответных пакетах",
      text: [
        "Сервер узла возвращает ответы. Браузер ждёт их с адреса 93.184.215.14:443 и пакет с другого адреса отбросит. Если ядро отправляло на другой адрес, чем называл браузер, менеджер подменяет адрес источника в ответах обратно. В этом сценарии адреса совпадают, и подмена не нужна."
      ],
      src: ["core:route/conn.go#NewPacketConnection"]
    },
    {
      node: "conn.packet",
      title: "Перекачка и таймаут",
      text: [
        "Если две стороны можно соединить напрямую, ядро отдаёт копирование более быстрому пути (splice). Иначе запускаются два цикла копирования пакетов. Закрытия у UDP нет, поэтому менеджер следит за простоем. Таймаут берётся из правила, если оно его задало, иначе — по протоколу, который определил сниффер или который угадан по номеру порта.",
        "Когда пакетов нет дольше таймаута, соединение закрывается с обеих сторон, и стек удаляет поток из таблицы."
      ],
      src: ["core:route/splice.go#packetTimeout", "core:route/conn.go#packetConnectionCopy", "core:route/splice.go#splicePacketConnection"],
      set: { "Таймаут": "по протоколу quic" }
    }
  ]
});
