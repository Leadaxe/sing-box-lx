// Scenario: one TCP connection from an app through TUN to a proxy group.
// Step fields: node (id on the map), title, text (paragraphs), src,
// set (passport fields that change on this step), lx,
// wire (what is on the wire now, outer header first: [label, text] pairs;
// a step without wire keeps the previous picture).
ARCHMAP.scenarios.push({
  id: "tcp-tun",
  title: "TCP через TUN",
  lead: "Браузер открывает https://example.com. Ядро работает через TUN, домен по правилу уходит в группу прокси-узлов.",
  config: [
    "inbounds: tun-in = tun, стек по умолчанию",
    "route.auto_detect_interface: true",
    "route.rules:",
    "  0: { action: sniff }",
    "  1: { protocol: dns, action: hijack-dns }",
    "  2: { domain_suffix: example.com, outbound: proxy }",
    "route.final: direct",
    "outbounds: proxy = urltest [node-a, node-b]"
  ],
  fields: ["Inbound", "Source", "Destination", "Process", "Protocol", "Domain", "Правило", "Выход", "Узел"],
  steps: [
    {
      node: "world.app",
      title: "Браузер открывает соединение",
      text: [
        "Браузер уже узнал адрес example.com и просит ОС соединить его с 93.184.215.14, порт 443. ОС формирует первый пакет TCP-рукопожатия — SYN."
      ],
      wire: [["IP", "172.19.0.1 → 93.184.215.14"], ["TCP", "SYN :51234 → :443"]]
    },
    {
      node: "world.routes",
      title: "ОС отправляет пакет в TUN",
      text: [
        "По таблице маршрутов пакет уходит не в Wi-Fi, а в интерфейс TUN. Для ОС это обычная отправка в сеть."
      ]
    },
    {
      node: "stack.device",
      title: "Ядро читает пакет",
      text: [
        "Ядро читает пакет из интерфейса. На этом шаге у него есть только IP-пакет. Ни домена, ни приложения оно пока не знает."
      ],
      src: ["tun:tun.go#Tun"]
    },
    {
      node: "stack.dispatcher",
      title: "Новый поток",
      text: [
        "Стек разбирает заголовок и ищет поток в таблице. Его там нет: это первый пакет. Стек задерживает пакет и спрашивает у TUN-входа вердикт."
      ],
      src: ["tun:flow_dispatch.go#judge"]
    },
    {
      node: "route.prematch",
      title: "Вердикт по первому пакету",
      text: [
        "TUN-вход передаёт вопрос роутеру. Роутер идёт по правилам с тем, что есть в пакете. Первое же правило — sniff, а сниффингу TCP нужны данные соединения, которых в SYN нет. Роутер отвечает «продолжать».",
        "Если бы первым совпало правило reject или правило на туннель, принимающий пакеты, поток решился бы уже здесь, без сборки соединения. Отказ по правилу ядро запоминает и может показать в потоке соединений.",
        "Если в конфиге есть lx.fast_fail, роутер здесь же проверяет, может ли выбранный выход вообще нести этот поток: например, есть ли у него адрес этой версии IP. Если нет, браузер получает отказ сразу и не ждёт таймаута. В этом сценарии первым стоит правило sniff, поэтому проверке нужна опция tcp_lookahead в нём: с ней роутер смотрит правила ниже."
      ],
      src: ["core:protocol/tun/inbound.go#judgeFlowLx", "core:route/route.go#PreMatch", "core:route/refusal_lx.go#preMatchRefusedLx", "core:route/fast_fail_lx.go#fastFailEnterLx"],
      lx: "part"
    },
    {
      node: "stack.verdict",
      title: "Accept: собрать соединение",
      text: [
        "Ответ «продолжать» превращается в вердикт Accept. Стек записывает поток в таблицу, и следующие пакеты этого потока вердикта уже не ждут."
      ],
      src: ["core:adapter/router.go#JudgeFlow", "tun:flow_dispatch.go#installAccept"]
    },
    {
      node: "stack.terminate",
      title: "Стек отвечает за сервер",
      text: [
        "Собственный TCP-стек ядра завершает рукопожатие с браузером: отвечает SYN-ACK, получает ACK. Браузер считает, что соединился с сервером, и отправляет первые данные — TLS ClientHello.",
        "Дальше ядро работает с потоком байтов, а не с пакетами."
      ],
      src: ["tun:stack_go_tcp_input.go#handleTCPSyn", "tun:stack_go_tcp_input.go#establishConn"],
      wire: [["поток байтов", "браузер ⇄ ядро"], ["TLS", "ClientHello · SNI example.com"]]
    },
    {
      node: "inbound.tun",
      title: "Вход создаёт метаданные",
      text: [
        "Стек отдаёт готовое соединение TUN-входу. Вход создаёт метаданные: записывает своё имя, адрес источника и адрес назначения. Затем он вызывает роутер."
      ],
      src: ["core:protocol/tun/inbound.go#NewConnectionEx"],
      set: { "Inbound": "tun-in (tun)", "Source": "172.19.0.1:51234", "Destination": "93.184.215.14:443" }
    },
    {
      node: "route.prepare",
      title: "Роутер дополняет метаданные",
      text: [
        "До правил роутер выясняет, какой процесс открыл соединение, и проверяет адрес назначения. Адрес настоящий, не fakeip, поэтому домен остаётся неизвестным. Такая же подготовка уже шла для вердикта по первому пакету: тогда метаданные были временными, теперь они заполняются для соединения."
      ],
      src: ["core:route/route.go#prepareMatchMetadata"]
    },
    {
      node: "platform.owner",
      title: "Android: чьё это соединение",
      text: [
        "На Android 10 и новее ядро не может узнать владельца само. Вызов уходит через libbox в Kotlin, тот спрашивает систему и возвращает имя пакета приложения. Ядро спросило об этом ещё при вердикте по первому пакету, поэтому сейчас берёт ответ из кеша."
      ],
      src: ["kt:PlatformInterfaceWrapper.kt#findConnectionOwner", "core:route/process_cache.go#searchProcessInfo", "core:route/process_cache.go#findProcessInfoCached"],
      set: { "Process": "com.android.chrome" }
    },
    {
      node: "route.rules",
      title: "Правило 0: sniff",
      text: [
        "Условий у правила нет, оно совпадает с любым соединением. Действие — sniff. Оно промежуточное, обход на нём не остановится."
      ],
      src: ["core:route/route.go#matchRule"]
    },
    {
      node: "sniff.stream",
      title: "Сниффер читает ClientHello",
      text: [
        "Роутер читает первые байты, которые прислал браузер. Это TLS ClientHello, в нём открытым текстом записано имя сервера. Сниффер вписывает в метаданные протокол и домен.",
        "Прочитанные байты сохраняются в буфере. Их ещё предстоит отправить серверу."
      ],
      src: ["core:common/sniff/sniff.go#PeekStream", "core:route/route.go#actionSniff"],
      set: { "Protocol": "tls", "Domain": "example.com" }
    },
    {
      node: "route.rules",
      title: "Правило 2: совпал домен",
      text: [
        "Обход продолжается. Правило 1 ждёт протокол dns и не совпадает. Правило 2 сравнивает домен, который уже есть в метаданных, и совпадает. Действие route конечное: обход остановлен.",
        "Ядро увеличивает счётчик срабатываний этого правила."
      ],
      src: ["core:route/route.go#matchRule", "core:route/rule_hits_lx.go#countRuleHit"],
      set: { "Правило": "2: domain_suffix=example.com → route(proxy)" },
      lx: "part"
    },
    {
      node: "route.resolve",
      title: "Выход — группа",
      text: [
        "Выход proxy — группа urltest. Апстрим спросил бы у неё текущий узел и отдал соединение узлу. У нас разворот останавливается на группе: она выберет узел сама, когда будет открывать соединение."
      ],
      src: ["core:route/group_resolve_lx.go#resolveOutboundLx"],
      set: { "Выход": "proxy (urltest)" },
      lx: true
    },
    {
      node: "route.trackers",
      title: "Соединение берётся на учёт",
      text: [
        "Трекеры оборачивают соединение: с этого момента оно видно в списке соединений на экране приложения, его трафик считается. Роутер прикрепляет соединение к группе, чтобы она могла его закрыть при смене узла."
      ],
      src: ["core:common/trafficcontrol/tracker.go#RoutedConnection", "core:route/route.go#registerInterrupt"]
    },
    {
      node: "conn.manager",
      title: "Менеджер просит открыть соединение",
      text: [
        "Роутер свою работу закончил. Менеджер соединений вызывает у выхода один метод: открыть TCP-соединение к адресу из метаданных."
      ],
      src: ["core:route/conn.go#NewConnection"]
    },
    {
      node: "group.pick",
      title: "Группа выбирает узел",
      text: [
        "Группа выбирает узел для этого соединения по своему режиму и передаёт вызов ему. Если узел не откроет соединение, группа сделает вторую попытку на другом."
      ],
      src: ["core:protocol/group/urltest.go#DialContext"],
      set: { "Узел": "node-a (vless)" },
      lx: true
    },
    {
      node: "outbound.proxy",
      title: "Узел соединяется со своим сервером",
      text: [
        "Выход vless не идёт на example.com. Сначала ему нужно соединение со своим сервером, и он просит его у своего диалера."
      ],
      src: ["core:protocol/vless/outbound.go#DialContext"]
    },
    {
      node: "dialer.default",
      title: "Сокет ОС",
      text: [
        "Диалер создаёт сокет ОС. Его пакеты не должны попасть обратно в TUN, иначе получится петля. В конфиге включён auto_detect_interface, поэтому сокет выводится из-под туннеля."
      ],
      src: ["core:common/dialer/default.go#DialContext"]
    },
    {
      node: "platform.protect",
      title: "Android: protect",
      text: [
        "На Android это делает система. Ядро передаёт дескриптор сокета в Kotlin, тот вызывает VpnService.protect. С этого момента пакеты сокета идут мимо туннеля."
      ],
      src: ["kt:BoxVpnService.kt#autoDetectInterfaceControl", "core:common/dialer/default.go#ProtectFunc"]
    },
    {
      node: "net.iface",
      title: "Пакеты уходят в сеть",
      text: [
        "Сокет соединяется с сервером узла через Wi-Fi или мобильную сеть. Это первые пакеты, которые покинули устройство."
      ],
      wire: [["IP", "устройство → сервер node-a"], ["TCP", "SYN → :443"]]
    },
    {
      node: "transport.tls",
      title: "TLS и транспорт до сервера",
      text: [
        "Поверх сокета узел проходит TLS-рукопожатие со своим сервером и, если настроен транспорт, упаковывает поток в него."
      ],
      src: ["core:common/tls/client.go"],
      wire: [["IP", "устройство → сервер node-a"], ["TCP", ":443"], ["TLS", "к серверу node-a"]]
    },
    {
      node: "net.proxy",
      title: "Рукопожатие протокола",
      text: [
        "Узел готовит заголовок vless с адресом назначения из метаданных: 93.184.215.14, порт 443. Сниффинг дал домен правилам, но назначение не изменил. Заголовок уходит вместе с первыми данными, а не отдельно. Менеджер получает соединение, которое ведёт себя как прямое соединение с сайтом."
      ],
      src: ["core:protocol/vless/outbound.go#DialContext"],
      wire: [["IP", "устройство → сервер node-a"], ["TCP", ":443"], ["TLS", "к серверу node-a"], ["VLESS", "→ 93.184.215.14:443"]]
    },
    {
      node: "conn.copy",
      title: "Перекачка",
      text: [
        "Менеджер сообщает входу, что соединение открыто, и запускает два цикла копирования. Первыми серверу уходят заголовок vless и ClientHello из буфера сниффера, за ними — всё, что браузер пришлёт дальше.",
        "Мы добавили к копированию лимит: если одна сторона закончила и 2 минуты не проходит ни байта, ядро закрывает соединение."
      ],
      src: ["core:route/conn.go#kickWriteHandshake", "core:route/conn.go#connectionCopy", "core:route/conn_halfclose_idle_lx.go#lxHalfCloseIdleTimeout"],
      wire: [["IP", "устройство → сервер node-a"], ["TCP", ":443"], ["TLS", "к серверу node-a"], ["VLESS", "→ 93.184.215.14:443"], ["TLS", "ClientHello · SNI example.com"]],
      lx: "part"
    },
    {
      node: "net.site",
      title: "Сайт отвечает",
      text: [
        "Сервер узла соединяется с 93.184.215.14, пересылает туда ClientHello и возвращает ответ. Браузер завершает своё TLS-рукопожатие с сайтом сквозь всю цепочку. Ядро в содержимое не заглядывает: после сниффинга оно только перекладывает байты.",
        "Что происходит, когда соединение закрывается, показано в сценарии «Жизнь соединения»."
      ],
      wire: [["сервер node-a → сайт", "93.184.215.14:443"], ["TLS", "браузер ⇄ example.com"]]
    }
  ]
});
