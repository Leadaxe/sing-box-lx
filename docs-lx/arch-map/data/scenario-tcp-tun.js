// Scenario: one TCP connection from an app through TUN to a proxy group.
// Step fields: node (id on the map), title, text (paragraphs), src,
// set (passport fields that change on this step), lx.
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
  fields: ["Пакет", "Inbound", "Source", "Destination", "Process", "Protocol", "Domain", "Правило", "Выход", "Узел"],
  steps: [
    {
      node: "stack.device",
      title: "Пакет приходит в TUN",
      text: [
        "Браузер открывает соединение с адресом 93.184.215.14, порт 443. ОС по таблице маршрутов отправляет первый пакет (SYN) в интерфейс TUN, и ядро читает его оттуда.",
        "На этом шаге у ядра есть только IP-пакет. Ни домена, ни приложения оно пока не знает."
      ],
      src: ["tun:tun.go#Tun"],
      set: { "Пакет": "TCP SYN 172.19.0.1:51234 → 93.184.215.14:443" }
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
        "Если бы первым совпало правило reject или правило на туннель, принимающий пакеты, поток решился бы уже здесь, без сборки соединения."
      ],
      src: ["core:protocol/tun/inbound.go#judgeFlowLx", "core:route/route.go#PreMatch"]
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
        "Собственный TCP-стек ядра завершает рукопожатие с браузером: отвечает SYN-ACK, получает ACK. Браузер считает, что соединился с сервером, и начинает отправлять данные.",
        "Для ядра пакеты кончились. Дальше это поток байтов."
      ],
      src: ["tun:stack_go_tcp_input.go"],
      set: { "Пакет": "соединение собрано, дальше поток байтов" }
    },
    {
      node: "inbound.tun",
      title: "Вход создаёт паспорт",
      text: [
        "Стек отдаёт готовое соединение TUN-входу. Вход создаёт паспорт: записывает своё имя, адрес источника и адрес назначения — и вызывает роутер."
      ],
      src: ["core:protocol/tun/inbound.go#NewConnectionEx"],
      set: { "Inbound": "tun-in (tun)", "Source": "172.19.0.1:51234", "Destination": "93.184.215.14:443" }
    },
    {
      node: "route.prepare",
      title: "Роутер дополняет паспорт",
      text: [
        "До правил роутер выясняет, какой процесс открыл соединение, и проверяет адрес назначения. Адрес настоящий, не fakeip, поэтому домен остаётся неизвестным."
      ],
      src: ["core:route/route.go#prepareMatchMetadata"],
      set: { "Process": "browser" }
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
        "Роутер читает первые байты, которые прислал браузер. Это TLS ClientHello, в нём открытым текстом записано имя сервера. Сниффер вписывает в паспорт протокол и домен.",
        "Прочитанные байты сохраняются в буфере. Их ещё предстоит отправить серверу."
      ],
      src: ["core:common/sniff/sniff.go#PeekStream", "core:route/route.go#actionSniff"],
      set: { "Protocol": "tls", "Domain": "example.com" }
    },
    {
      node: "route.rules",
      title: "Правило 2: совпал домен",
      text: [
        "Обход продолжается. Правило 1 ждёт протокол dns и не совпадает. Правило 2 сравнивает домен — теперь он в паспорте есть — и совпадает. Действие route конечное: обход остановлен.",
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
        "Трекеры оборачивают соединение: с этого момента оно видно в списке соединений клиента, его трафик считается. Роутер прикрепляет соединение к группе, чтобы она могла его закрыть при смене узла."
      ],
      src: ["core:common/trafficcontrol/tracker.go#RoutedConnection", "core:route/route.go#registerInterrupt"]
    },
    {
      node: "conn.manager",
      title: "Менеджер просит открыть соединение",
      text: [
        "Роутер свою работу закончил. Менеджер соединений вызывает у выхода один метод: открыть TCP-соединение к адресу из паспорта."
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
      title: "Настоящий сокет",
      text: [
        "Диалер создаёт сокет ОС и привязывает его к основному интерфейсу устройства: в конфиге включён auto_detect_interface. Без привязки пакеты к серверу узла ушли бы обратно в TUN, и получилась бы петля."
      ],
      src: ["core:common/dialer/default.go#DialContext"],
      set: { "Пакет": "сокет на основном интерфейсе → сервер node-a" }
    },
    {
      node: "transport.tls",
      title: "TLS и транспорт до сервера",
      text: [
        "Поверх сокета узел проходит TLS-рукопожатие со своим сервером и, если настроен транспорт, упаковывает поток в него."
      ],
      src: ["core:common/tls/client.go"]
    },
    {
      node: "outbound.proxy",
      title: "Рукопожатие протокола",
      text: [
        "По готовому каналу узел отправляет серверу заголовок vless с адресом назначения: example.com, порт 443. Сервер сам соединяется с этим адресом. Менеджер получает соединение, которое ведёт себя как прямое соединение с example.com."
      ],
      src: ["core:protocol/vless/outbound.go#DialContext"]
    },
    {
      node: "conn.copy",
      title: "Перекачка",
      text: [
        "Менеджер сообщает входу, что соединение открыто, и запускает два цикла копирования. Первым серверу уходит ClientHello из буфера сниффера, за ним — всё, что браузер пришлёт дальше.",
        "Когда одна сторона закроется, закроется и вторая: трекер снимет запись, группа открепит соединение, стек удалит поток из таблицы."
      ],
      src: ["core:route/conn.go#kickWriteHandshake", "core:route/conn.go#connectionCopy"],
      set: { "Пакет": "браузер ⇄ ядро ⇄ node-a ⇄ example.com" }
    }
  ]
});

// Scenarios planned next; shown as disabled tabs so the scope is visible.
ARCHMAP.planned = [
  "UDP и QUIC",
  "DNS-запрос и fakeip",
  "Пакеты в туннель: внутренний NAT",
  "Соединение из туннеля в ядро",
  "Жизнь соединения: от открытия до закрытия"
];
