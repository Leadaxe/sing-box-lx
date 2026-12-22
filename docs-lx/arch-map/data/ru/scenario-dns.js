// Scenario: a DNS query of an app answered with a fake address, then the connection to it.
ARCHMAP.scenarios.push({
  id: "dns",
  title: "DNS и fakeip",
  lead: "Приложение спрашивает адрес example.com. Ядро отвечает само и сразу, поддельным адресом, а настоящий домен вспоминает, когда приложение начинает соединение.",
  config: [
    "inbounds: tun-in = tun, адрес 172.19.0.1, auto_route",
    "dns.servers:",
    "  fake   = fakeip, диапазон 198.18.0.0/15",
    "  remote = https, через выход proxy",
    "dns.rules:",
    "  0: { query_type: [A, AAAA], server: fake }",
    "dns.final: remote",
    "route.default_domain_resolver: remote",
    "route.rules:",
    "  0: { action: sniff }",
    "  1: { protocol: dns, action: hijack-dns }",
    "  2: { domain_suffix: example.com, outbound: proxy }"
  ],
  passTitle: "Что ядро знает о запросе и соединении",
  fields: ["Запрос", "Process", "DNS-правило", "Сервер", "Ответ", "Destination", "FakeIP"],
  steps: [
    {
      node: "world.resolver",
      title: "Приложение спрашивает адрес",
      text: [
        "Браузер просит ОС разрешить example.com. ОС отправляет DNS-запрос на сервер из настроек сети. При поднятом туннеле это адрес внутри TUN, и пакет уходит туда же, куда весь остальной трафик."
      ],
      wire: [["IP", "172.19.0.1 → 172.19.0.2"], ["UDP", ":38110 → :53"], ["DNS", "A example.com ?"]],
      set: { "Запрос": "A example.com" }
    },
    {
      node: "inbound.tun",
      title: "Вердикт: это DNS",
      text: [
        "Стек видит новый поток и запрашивает вердикт. Запрос идёт на адрес DNS самого туннеля — следующий за адресом TUN. Для него TUN-вход отвечает сам, не спрашивая роутер: вердикт HijackDNS.",
        "Если бы приложение обратилось к другому серверу, например 8.8.8.8, вердикт вынес бы роутер: sniff по первому пакету определяет протокол dns, правило 1 совпадает, действие hijack-dns."
      ],
      src: ["core:protocol/tun/inbound.go#judgeFlowLx", "core:route/route.go#PreMatch"]
    },
    {
      node: "stack.verdict",
      title: "HijackDNS: соединение не нужно",
      text: [
        "Стек не собирает из запроса соединение. Он отдаёт содержимое пакета входу вместе с объектом, через который можно записать ответ."
      ],
      src: ["tun:flow_dns.go", "core:protocol/tun/inbound.go#NewDNSPacket"]
    },
    {
      node: "dns.hijack",
      title: "Запрос уходит во встроенный DNS",
      text: [
        "Роутер разбирает запрос, выясняет приложение-владельца и передаёт запрос DNS-роутеру.",
        "Обработка идёт в отдельной горутине. Вызов пришёл из цикла чтения пакетов, и ждать в нём ответа сервера нельзя: остановится весь трафик. Это наша вставка. Одновременно обрабатывается не больше 256 запросов. Лишние ядро отбрасывает, и приложение повторяет их само."
      ],
      src: ["core:route/dns.go#HijackDNSPacket"],
      set: { "Process": "com.android.chrome" },
      lx: "part"
    },
    {
      node: "dns.router",
      title: "DNS-правила",
      text: [
        "У DNS свой список правил. Запрос типа A совпадает с правилом 0, оно называет сервер fake."
      ],
      src: ["core:dns/router.go#ExchangeAsync", "core:dns/router.go#walkDNSRules"],
      set: { "DNS-правило": "0: query_type=A → fake", "Сервер": "fake (fakeip)" }
    },
    {
      node: "dns.fakeip",
      title: "Поддельный адрес",
      text: [
        "Сервер fakeip никуда не обращается. Он берёт следующий свободный адрес из своего диапазона, запоминает пару «адрес — домен» и отвечает этим адресом. Пара сохраняется раньше, чем уходит ответ: когда приложение придёт с этим адресом, домен уже есть в таблице. На повторный запрос про example.com выдаётся тот же адрес."
      ],
      src: ["core:dns/transport/fakeip/fakeip.go#Exchange", "core:dns/transport/fakeip/store.go#Create"],
      set: { "Ответ": "198.18.0.5 (вместо настоящего адреса)" }
    },
    {
      node: "world.tunif",
      title: "Ответ возвращается приложению",
      text: [
        "Роутер записывает ответ, стек оформляет его UDP-пакетом и пишет в TUN. Для ОС это ответ DNS-сервера. Наружу при этом не ушло ни одного пакета."
      ],
      src: ["core:route/dns.go#writeDNSPacketResponse"],
      wire: [["IP", "172.19.0.2 → 172.19.0.1"], ["UDP", ":53 → :38110"], ["DNS", "example.com A 198.18.0.5"]]
    },
    {
      node: "world.app",
      title: "Соединение на поддельный адрес",
      text: [
        "Браузер открывает соединение с 198.18.0.5, порт 443. Такого сервера не существует, но пакет попадает в TUN, и стек собирает соединение, как в сценарии TCP."
      ],
      wire: [["IP", "172.19.0.1 → 198.18.0.5"], ["TCP", "SYN :51240 → :443"]],
      set: { "Destination": "198.18.0.5:443" }
    },
    {
      node: "route.prepare",
      title: "Роутер восстанавливает домен",
      text: [
        "Перед обходом правил роутер проверяет адрес назначения по таблице fakeip. Адрес найден: назначение в метаданных заменяется на домен, поддельный адрес сохраняется отдельно.",
        "Домен известен до сниффинга и не зависит от того, шифрует ли приложение имя сервера."
      ],
      src: ["core:route/route.go#prepareMatchMetadata", "core:dns/transport/fakeip/store.go#Lookup"],
      set: { "Destination": "example.com:443", "FakeIP": "да, исходный адрес 198.18.0.5" }
    },
    {
      node: "outbound.proxy",
      title: "Домен уходит серверу узла",
      text: [
        "Правило по домену выбирает группу proxy. Узел передаёт своему серверу не адрес, а домен, и разрешает его уже сервер. DNS-запрос про example.com с устройства в сеть не ушёл."
      ],
      src: ["core:route/route.go#matchRule"],
      wire: [["IP", "устройство → сервер node-a"], ["TCP", ":443"], ["TLS", "к серверу node-a"], ["VLESS", "→ example.com:443"]]
    },
    {
      node: "dialer.resolve",
      title: "Если выход — direct",
      text: [
        "Прямому выходу домен не подходит: сокету нужен адрес. Тогда домен разрешает само ядро, внутренним запросом к DNS-роутеру.",
        "DNS-сервер для таких запросов называет default_domain_resolver, здесь это remote, и DNS-правила не спрашиваются. Если запрос ядра всё же идёт через правила, те, что ведут на fakeip, пропускаются: ядру нужен настоящий адрес."
      ],
      src: ["core:common/dialer/resolve.go#NewResolveDialer", "core:dns/router.go#Lookup", "core:common/dialer/dialer.go#NewDNSQueryOptions", "core:dns/router.go#resolveDNSRoute"],
      set: { "Сервер": "remote (https)" }
    },
    {
      node: "dns.transports",
      title: "Настоящий запрос",
      text: [
        "Транспорт https открывает соединение с DNS-сервером через свой диалер и отправляет запрос. В этом конфиге соединение идёт через выход proxy. Ответ попадает в кеш."
      ],
      src: ["core:dns/transport/https.go", "core:dns/client.go#Exchange"],
      wire: [["IP", "устройство → сервер node-a"], ["TLS", "к серверу node-a"], ["VLESS", "→ DNS-сервер :443"], ["HTTPS", "DNS-запрос A example.com"]]
    },
    {
      node: "net.dns",
      title: "DNS-сервер отвечает",
      text: [
        "Внешний сервер возвращает настоящие адреса. Ядро соединяется с одним из них напрямую."
      ],
      set: { "Ответ": "93.184.215.14" }
    }
  ]
});
