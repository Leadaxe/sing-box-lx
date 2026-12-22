// Layers 7-10: connection handling, outbounds and endpoints, transports, dialer.
ARCHMAP.layers.push(
  {
    id: "conn",
    title: "Обработка соединений",
    lead: "Открывает встречное соединение и перекачивает данные между двумя сторонами.",
    nodes: [
      {
        id: "conn.manager", title: "Менеджер соединений", lx: "part",
        brief: "Открывает соединение через выход и связывает его с входящим.",
        what: [
          "Менеджер получает от роутера входящее соединение, метаданные и выход. Он просит выход открыть соединение к адресу назначения. Если получилось, менеджер сообщает входу об успехе и запускает перекачку.",
          "Если не получилось, менеджер закрывает входящее соединение с ошибкой. Если соединение шло через группу urltest в режиме balancer или failover, он просит её проверить узлы заново. В режиме fastest не просит, и это наша вставка: отказы узлов группа учитывает сама (узел «Режимы urltest»).",
          "Менеджер держит список сокетов, которые открыл обычный диалер: к серверам узлов, к DNS-серверам, напрямую. Он закрывает их все сразу при смене сети и при остановке ядра."
        ],
        iface: "adapter.ConnectionManager: NewConnection, NewPacketConnection",
        src: ["core:route/conn.go#NewConnection", "core:route/conn.go#deleteURLTestHistoryLx", "core:route/conn.go#TrackConn"]
      },
      {
        id: "conn.copy", title: "Перекачка", lx: "part",
        brief: "Два цикла копирования: туда и обратно.",
        what: [
          "На каждое TCP-соединение запускаются два цикла: один читает у приложения и пишет серверу, другой наоборот. Первыми серверу уходят байты, которые прочитал сниффер.",
          "Когда одна сторона штатно закончила отправку, цикл закрывает только запись в другую сторону, если соединение это умеет, а встречный цикл продолжает работать. Если не умеет — закрывает его целиком. Когда закончились оба цикла, вызываются обработчики закрытия (группа открепляет соединение), затем закрываются обе стороны, и трекер снимает запись. При ошибке обе стороны закрываются сразу.",
          "Апстрим ждёт завершения второго направления без ограничения. У нас есть лимит для полузакрытого соединения: если одно направление закончилось и 2 минуты ни в одну сторону не прошло ни байта, закрываются обе стороны. Иначе соединение, сервер которого так и не закрыл свою половину, осталось бы в памяти до остановки ядра."
        ],
        iface: "connectionCopy",
        src: ["core:route/conn.go#connectionCopy", "core:route/conn.go#kickWriteHandshake", "core:route/conn_halfclose_idle_lx.go#lxHalfCloseIdleTimeout"]
      },
      {
        id: "conn.splice", title: "Splice сокетов", lx: "part",
        brief: "Короткий путь для соединений из собственного стека TUN.",
        what: [
          "Если входящее соединение пришло из собственного стека TUN, а исходящее — сокет ОС, менеджер соединяет их напрямую, без двух циклов копирования. Исходящее может быть обёрнуто, например счётчиками трафика: обёртки, которые это допускают, менеджер снимает, а счётчики продолжают считать. Сначала он отправляет серверу байты, прочитанные сниффером.",
          "У UDP такой же короткий путь: пакеты идут между стеком и сокетом напрямую, подмена адресов и таймаут простоя сохраняются. Если условия не выполнены, идёт обычная перекачка.",
          "Лимит в 2 минуты для полузакрытого соединения действует и здесь, для этого мы изменили сам стек."
        ],
        iface: "spliceConnection, splicePacketConnection",
        src: ["core:route/splice.go#spliceConnection", "core:route/splice.go#unwrapSpliceTarget", "core:route/splice.go#splicePacketConnection", "tun:stack_go_splice_idle.go#SpliceHalfCloseIdleTimeout"]
      },
      {
        id: "conn.packet", title: "Пакетные соединения",
        brief: "UDP: без рукопожатия, с таймаутом простоя.",
        what: [
          "Для UDP выход открывает не поток, а пакетный сокет. У UDP нет закрытия соединения, поэтому менеджер закрывает его сам после простоя. Таймаут берётся из правила, иначе по протоколу, который определил сниффер, иначе протокол угадывается по номеру порта. Если не вышло и это, действует таймаут входа."
        ],
        iface: "NewPacketConnection",
        src: ["core:route/conn.go#NewPacketConnection", "core:route/conn.go#packetConnectionCopy"]
      },
      {
        id: "conn.nat", title: "Подмена адресов в UDP",
        brief: "Ответ должен прийти с того адреса, на который приложение отправляло.",
        what: [
          "Адрес, на который ядро отправляет пакеты, может отличаться от адреса в пакете приложения: домен разрешился в другой адрес, правило задало override_address, приложение обращалось на адрес fakeip.",
          "Приложение при этом ждёт ответ со своего исходного адреса и чужой пакет отбросит. Поэтому роутер (для fakeip) или менеджер оборачивают пакетное соединение: в ответных пакетах адрес источника заменяется обратно на исходный. Это та же подмена адресов, что во внутреннем NAT стека, только на уровне соединения, а не IP-пакета."
        ],
        iface: "bufio.NATPacketConn",
        src: ["core:route/conn.go#NewNATPacketConn", "core:route/route.go#newFakeIPNATPacketConn", "core:route/fakeip_conn.go"]
      },
      {
        id: "conn.tls", title: "Изменение ClientHello",
        brief: "Обёртки, которые прячут имя сервера в первом TLS-пакете приложения.",
        what: [
          "Если этого требует правило, менеджер оборачивает исходящее соединение. Обёртка меняет только первое сообщение TLS, ClientHello: в нём открытым текстом идёт имя сервера.",
          "Такое соединение не идёт через splice: первые байты должны пройти через обёртку."
        ],
        iface: "route-options: tls_fragment, tls_spoof",
        src: ["core:route/conn.go#NewConnection", "core:common/tlsfragment/conn.go#NewConn", "core:route/conn.go#TLSSpoof"],
        inside: [
          { t: "tls_fragment: segment", d: "Сообщение режется внутри имени сервера на два TCP-сегмента. Второй уходит после подтверждения первого или после короткой задержки.", src: "core:common/tlsfragment/conn.go#writeSegments" },
          { t: "tls_fragment: disorder", d: "Первый кусок отправляется так, что теряется по дороге, и ОС посылает его повторно. До сервера куски доходят не по порядку. Нужно прямое TCP-соединение.", src: "core:common/tlsfragment/disorder.go#writeDisorder" },
          { t: "tls_fragment: record", d: "Сообщение делится на две записи TLS. Работает поверх любого соединения, в том числе через другой узел.", src: "core:common/tlsfragment/conn.go#writeRecords" },
          { t: "tls_spoof", d: "Перед настоящим ClientHello уходит поддельный: с другим именем и с такими полями TCP, что сервер его отбросит.", src: "core:common/tlsspoof/packet.go#buildSpoofFrame" }
        ]
      },
      {
        id: "conn.refs", title: "Менеджер ссылок", lx: "part",
        brief: "Определяет, какие выходы и DNS-серверы конфиг использует в эту минуту.",
        what: [
          "Менеджер идёт от правил, route.final, DNS-правил, входов и служб через группы и detour и отмечает всё, до чего может дойти новое соединение. Группа сама сообщает, какими узлами сейчас пользуется, поэтому после смены узла набор меняется. Обход повторяется, когда меняется результат проверки, режим Clash или устройство засыпает и просыпается.",
          "Узлы и DNS-серверы вне набора закрывают простаивающие соединения и новых про запас не держат. Туннель с on_demand вне набора засыпает.",
          "Наша вставка берёт этот же набор для сна туннелей WireGuard: по нему видно, какой туннель нужен, а на какой ничего не ведёт."
        ],
        iface: "adapter.IdleConnectionKeeper, adapter.OnDemandEndpoint",
        src: ["core:route/reference.go#ReferenceManager", "core:route/reference.go#update", "core:route/reference.go#applyKeepIdle", "core:route/reference.go#publishLx"]
      }
    ]
  },
  {
    id: "outbound",
    hero: "Выход",
    title: "Выходы и endpoint'ы",
    lead: "Открывают соединение к адресу назначения, напрямую или через сервер.",
    nodes: [
      {
        id: "outbound.iface", title: "Outbound",
        brief: "Главная абстракция выхода: «открой мне соединение туда-то».",
        what: [
          "Выход — это диалер с именем. У него два метода: открыть поток к адресу (TCP) и открыть пакетный сокет (UDP). Что происходит внутри — прямое соединение, прокси-протокол, туннель, — вызывающему не видно.",
          "На этом держится композиция: группа — тоже выход, цепочка — тоже выход, и выход может открывать своё соединение через другой выход."
        ],
        iface: "adapter.Outbound = N.Dialer + Type, Tag, Network",
        src: ["core:adapter/outbound.go#Outbound", "core:adapter/outbound/manager.go"]
      },
      {
        id: "outbound.direct", title: "direct и block",
        brief: "Напрямую в сеть — или никуда.",
        what: [
          "direct открывает обычное соединение с интерфейса устройства. Ping идёт через него пакетами, без сборки соединения. Адресу из собственного диапазона интерфейса TUN direct отказывает: иначе ядро по кругу соединялось бы само с собой. block отказывает сразу."
        ],
        iface: "adapter.Outbound",
        src: ["core:protocol/direct/outbound.go#PreMatchFlow", "core:protocol/direct/outbound.go#isMyLoopbackAddress", "core:protocol/block/outbound.go"]
      },
      {
        id: "outbound.proxy", title: "Прокси-протоколы", lx: "part",
        brief: "vless, vmess, trojan, shadowsocks, hysteria2, tuic и другие.",
        what: [
          "Выход открывает соединение со своим сервером, проходит рукопожатие протокола и сообщает серверу адрес назначения. С этого момента соединение с сервером выглядит для ядра как соединение с адресом назначения.",
          "Выход объявляет, какие сети он переносит, и роутер на это опирается. UDP умеют не все: SOCKS4 не умеет, SOCKS4a — только с udp_over_tcp. Имён SOCKS4 тоже не принимает, поэтому домен разрешается до него. Апстрим объявляет UDP и для SOCKS4, у нас выход socks отвечает верно.",
          "Hysteria2, TUIC и Hysteria работают поверх QUIC. В нашем форке QUIC-библиотеки пакеты одного UDP-соединения доходят до приложения в том порядке, в котором пришли.",
          "Другие наши добавления здесь: шифрование VLESS, REALITY против актуального Xray, выход trusttunnel. Если сессия trusttunnel, hysteria2 или tuic идёт через группу в detour, смена узла в этой группе закрывает сессию, и она открывается заново через новый узел."
        ],
        iface: "adapter.Outbound",
        src: ["core:protocol/vless/outbound.go#DialContext", "core:protocol/socks/outbound_network_lx.go#lxOutboundNetworks", "core:protocol/hysteria2/outbound.go", "core:protocol/vless/lx_encryption.go", "core:protocol/trusttunnel/outbound.go", "core:common/dialer/session_lx.go#NewSessionDialerLx"]
      },
      {
        id: "outbound.endpoint", title: "Endpoint",
        brief: "Туннель с собственным адресом: и выход, и вход сразу.",
        what: [
          "WireGuard, Tailscale, MASQUE, OpenVPN, OpenConnect, IKEv2, SSTP — это не прокси, а сетевые туннели. У туннеля есть свой IP-адрес, внутри него свой сетевой стек. Endpoint открывает соединения через туннель как выход и принимает соединения из туннеля как вход.",
          "У endpoint'а есть жизненный цикл: он поднимает туннель при старте и держит его. Endpoint с on_demand поднимается, только когда на него что-то ведёт."
        ],
        iface: "adapter.Endpoint = Outbound + Lifecycle",
        src: ["core:adapter/endpoint.go#Endpoint", "core:adapter/endpoint.go#OnDemandEndpoint", "core:protocol/wireguard/endpoint.go", "core:protocol/tailscale/endpoint.go", "core:protocol/masque/endpoint.go"],
        inside: [
          { t: "Устройство туннеля", d: "У VPN-типов общая реализация: либо собственный стек ядра, либо, при system: true, интерфейс ОС.", src: "core:transport/device/device.go#New" },
          { t: "Настройка на ходу", d: "Сервер может выдать или сменить адрес и MTU у работающего туннеля. Устройство применяет их без перезапуска и закрывает UDP-сокеты, открытые со старого адреса.", src: "core:transport/device/stack.go#UpdateConfiguration" },
          { t: "Состояние", d: "Все VPN-типы сообщают состояние одинаково: соединяется, ждёт входа, соединён, ошибка.", src: "core:adapter/vpn.go#VPNStatus" },
          { t: "Вход пользователя", d: "Если сервер просит пароль, код или страницу в браузере, endpoint передаёт вопрос клиентскому приложению и продолжает с его ответом.", src: "core:adapter/vpn.go#VPNAuthEndpoint" },
          { t: "Сторона сервера", d: "VPN-сервер выдаёт пользователю адрес из его собственного пула. Трафик из туннеля приходит в роутер с именем пользователя, и правила могут его сравнивать.", src: "core:option/vpn.go#BuildVPNAddressPools" }
        ]
      },
      {
        id: "outbound.flow", title: "Пакетный выход",
        brief: "Выход, который принимает IP-пакеты без сборки соединения.",
        what: [
          "Выход с этим интерфейсом объявляет себя портом стека TUN и получает пакеты как есть, с подменой адресов. Собирать соединение здесь незачем: туннель снова разобрал бы его на пакеты.",
          "Перед этим выход отвечает, готов ли он принять поток к данному адресу. Этот ответ и становится вердиктом стека.",
          "Порт сообщает стеку и свой MTU. Если у разных пиров туннеля MTU разный, стек спрашивает тот, что действует для адреса этого потока."
        ],
        iface: "adapter.FlowOutbound = Outbound + tun.Port + PreMatchFlow",
        src: ["core:adapter/outbound.go#FlowOutbound", "core:protocol/wireguard/endpoint.go#PreMatchFlow", "core:protocol/direct/outbound.go#PreMatchFlow", "tun:flow.go#PortWithPathMTU"]
      },
      {
        id: "outbound.awg", title: "AmneziaWG", lx: true,
        brief: "WireGuard с маскировкой рукопожатия.",
        what: [
          "Тот же endpoint WireGuard на нашем форке wireguard-go: пакеты туннеля, включая рукопожатие, меняют размер и заголовки, перед ними уходят пакеты-обманки, похожие на другие протоколы.",
          "Добавленные байты занимают место в пакете, поэтому с добивкой MTU туннеля должен быть меньше."
        ],
        iface: "endpoint wireguard на форке wireguard-go",
        src: ["core:transport/wireguard/device_awg.go", "core:transport/wireguard/quic_initial_awg.go", "core:common/lxmtu/graph.go#tunnelPadding"]
      },
      {
        id: "outbound.sleep", title: "Сон туннелей", lx: true,
        brief: "Простаивающий туннель освобождает память и не будит радио.",
        what: [
          "Туннель WireGuard, через который ничего не идёт, засыпает: освобождает буферы и останавливает таймеры, которые будят радио телефона. В апстриме 1.15 туннель с on_demand засыпает, только когда на него никто не ссылается. Мы добавили сон по простою и ручное выключение.",
          "Приложение замечает пробуждение только по задержке: первое соединение или пакет поднимает туннель, и WireGuard проходит рукопожатие заново. Туннель с listen_port не засыпает: к нему в любой момент могут обратиться пиры."
        ],
        iface: "lx.wg.idle",
        src: ["core:protocol/wireguard/endpoint.go#SuspendIfIdle", "core:protocol/wireguard/endpoint_ondemand_lx.go", "core:transport/wireguard/endpoint_suspended_lx.go"],
        inside: [
          { t: "Когда засыпает", d: "На туннель не ведёт ни одно правило и ни одна группа, в нём нет открытых TCP-соединений, и за заданное время он почти ничего не передал. Нужный туннель засыпает, только если для него задано отдельное, более долгое время.", src: "core:protocol/wireguard/endpoint.go#SuspendIfIdle", lx: true },
          { t: "Полное освобождение", d: "Туннель, который спит долго, разбирается целиком: в памяти остаётся только его конфиг.", src: "core:protocol/wireguard/endpoint.go#TeardownIfSlept", lx: true },
          { t: "Сборка при первом обращении", d: "При lazy_build туннель на старте не собирается вовсе — только когда придёт первое соединение.", src: "core:protocol/wireguard/endpoint_lazy_lx.go", lx: true },
          { t: "Предел живых туннелей", d: "Если сразу нужно много туннелей, ради нового разбирается простаивающий. Если заняты все, новый ждёт или собирается сверх предела — как задано в конфиге.", src: "core:protocol/wireguard/build_budget_lx.go", lx: true },
          { t: "Ручное выключение", d: "Клиентское приложение может выключить туннель, тогда трафик его не будит.", src: "core:protocol/wireguard/endpoint_toggle_lx.go#SetEnabled", lx: true }
        ]
      },
      {
        id: "outbound.masque", title: "MASQUE", lx: "part",
        brief: "Туннель поверх HTTP/3 или HTTP/2, совместимый с Cloudflare WARP.",
        what: [
          "Endpoint masque-client HTTP-запросом просит сервер открыть туннель и дальше отправляет в нём IP-пакеты целиком. Для сети это выглядит как HTTPS-трафик. Endpoint открывает туннель при старте, а если тот оборвался, открывает снова с растущей паузой: от секунды до минуты.",
          "Сам endpoint — из апстрима. Наши здесь профиль WARP, сон по простою, предел MTU и проверка пути, чистое переподключение после смены сети. Соединение, которое пришло, пока туннель не готов, сразу получает отказ. Если же endpoint спит или работает по on_demand, соединение ждёт туннель."
        ],
        iface: "type: masque-client",
        src: ["core:transport/masque/client.go#loop", "core:transport/masque/client.go#connect", "core:protocol/masque/client.go#waitReady"],
        inside: [
          { t: "Профиль WARP", d: "При profile: cloudflare к адресам туннеля (address) достаточно добавить private_key и public_key. Ядро разворачивает профиль в настройки апстрима: протокол, заголовки, имя сервера, клиентский сертификат, отпечаток ключа сервера, MTU 1300.", src: "core:option/masque_client_lx.go#ExpandLXProfile", lx: true },
          { t: "Версия HTTP", d: "Если конфиг разрешает HTTP/3, сначала пробуется он, затем HTTP/2, затем HTTP/1.1. Неудавшийся HTTP/3 какое-то время пропускается.", src: "core:transport/http/tunnel_client.go#openTunnel" },
          { t: "Адрес и маршруты", d: "Берутся из конфига или приходят от сервера. На пакет к адресу вне маршрутов туннель отвечает, что маршрута нет.", src: "core:transport/masque/client.go#handleAddressAssign" },
          { t: "MTU поверх HTTP/3", d: "Внутренний пакет должен поместиться в один пакет QUIC, поэтому поверх HTTP/3 MTU туннеля не больше 1408. На пакет больше этого отправитель получает ответ, что пакет слишком велик. Поверх HTTP/2 действует значение из конфига.", src: "core:transport/masque/client_mtu_lx.go#TunnelMTULx", lx: true },
          { t: "Проверка пути", d: "Если заданы адреса для path_probe, туннель поверх HTTP/3 отправляет маленький и большой ping. Если возвращается только маленький, путь слишком узкий, и туннель открывается заново поверх HTTP/2. На нём он остаётся до смены сети.", src: "core:transport/masque/client_path_probe_lx.go#ReopenHTTP2Lx", lx: true },
          { t: "Сон по простою", d: "Простаивающий туннель закрывается. Первый пакет или соединение будит его; до 512 пакетов ждут в очереди и уходят, когда туннель готов.", src: "core:protocol/masque/idle_lx.go#idleLx", lx: true },
          { t: "Смена сети", d: "Старое соединение сбрасывается, а память о неудачах версий HTTP очищается до переподключения. В новой сети всё снова начинается с HTTP/3.", src: "core:transport/masque/client.go#RestartSession", lx: true },
          { t: "Через группу", d: "Если в detour стоит группа, смена узла в ней закрывает соединение туннеля, и он открывается заново через новый узел.", src: "core:adapter/inbound.go#ContextForMultiplexSession" }
        ]
      }
    ]
  },
  {
    id: "transport",
    title: "Транспорт и TLS",
    lead: "Во что завёрнут прокси-протокол на пути к серверу.",
    nodes: [
      {
        id: "transport.tls", title: "TLS", lx: "part",
        brief: "Шифрование и маскировка под обычный HTTPS.",
        what: [
          "Клиентская сторона TLS в нескольких реализациях: стандартная, uTLS с отпечатком браузера, REALITY; на системах Apple и в Windows можно взять TLS самой системы. Какую использовать, выбирает конфиг выхода.",
          "Сертификат сервера проверяется по удостоверяющим центрам или по отпечатку из конфига: всего сертификата или только его открытого ключа.",
          "Наше здесь: совместимость REALITY с актуальным Xray и форк uTLS со свежими отпечатками браузеров."
        ],
        iface: "tls.Config, tls.Dialer",
        src: ["core:common/tls/client.go#NewClientWithOptions", "core:common/tls/std_client.go#VerifyPinnedCertificate", "core:common/tls/reality_client.go", "core:common/tls/reality_client_version_lx.go"],
        inside: [
          { t: "ECH", d: "Шифрует имя сервера в ClientHello. Если сервер отверг ключ и прислал новый, ядро повторяет рукопожатие с ним.", src: "core:common/tls/client.go#DialTLSContext" },
          { t: "Фрагментация и подделка", d: "У узла есть те же приёмы, что у правила для TLS приложения: ClientHello режется на части или перед ним уходит поддельный.", src: "core:common/tls/client.go#wrapConn" },
          { t: "Версия клиента REALITY", d: "Клиент сообщает серверу свою версию. По умолчанию мы отправляем такую, какую принимает актуальный Xray, иначе сервер может отвергнуть клиента как устаревший.", src: "core:common/tls/reality_client_version_lx.go#realityDefaultClientVersion", lx: true }
        ]
      },
      {
        id: "transport.v2ray", title: "Транспорты V2Ray",
        brief: "WebSocket, gRPC, HTTP, HTTPUpgrade, QUIC.",
        what: [
          "Слой между TLS и прокси-протоколом: поток байтов упаковывается в сообщения другого протокола, чтобы соединение проходило через CDN и выглядело как обычный веб-трафик.",
          "WebSocket и HTTPUpgrade открывают на каждое соединение приложения отдельное соединение с сервером. gRPC, HTTP поверх TLS и QUIC держат одно соединение и открывают в нём по потоку на каждое соединение приложения."
        ],
        iface: "adapter.V2RayClientTransport",
        src: ["core:transport/v2ray/transport.go#NewClientTransport", "core:transport/v2raywebsocket", "core:transport/v2rayhttpupgrade", "core:transport/v2raygrpc", "core:transport/v2rayhttp/client.go", "core:transport/v2rayquic/client.go"]
      },
      {
        id: "transport.http", title: "HTTP-клиент", lx: "part",
        brief: "Одна реализация HTTP/2 и HTTP/3 для всего, что передаётся внутри HTTP.",
        what: [
          "HTTP-прокси, транспорт V2Ray HTTP, облегчённый клиент gRPC и туннель MASQUE пользуются одним клиентом HTTP/2. Он держит соединения с сервером и открывает в них потоки. Новое соединение открывается, только когда в имеющихся нет места, и все, кто в этот момент ждёт, делят одно.",
          "Такое соединение не принадлежит ни одному соединению приложения и переживает то, ради которого открылось. Если оно идёт через группу, смена узла его закрывает."
        ],
        iface: "http2client.Client, http.Client",
        src: ["core:transport/http2client/client.go#Client", "core:transport/http2client/client.go#Open", "core:transport/http/client.go#DialContext"],
        inside: [
          { t: "Выбор версии", d: "HTTP-прокси и MASQUE начинают со старшей версии, разрешённой в конфиге, и спускаются ниже. После неудачи HTTP/3 откладывается на пять секунд, с каждой новой неудачей дольше, до пяти минут.", src: "core:transport/http/client.go#markHTTP3Broken" },
          { t: "Смена соединения", d: "При connection_rotation_interval новые потоки через заданное время переходят в новое соединение. Старое закрывается, когда кончится последний поток.", src: "core:transport/http2client/client_conn.go#rotateAt" },
          { t: "Уход с HTTP/3", d: "Клиенту можно запретить HTTP/3 до отмены. Это нужно проверке пути в MASQUE.", src: "core:transport/http/avoid_http3_lx.go#AvoidHTTP3Lx", lx: true }
        ]
      },
      {
        id: "transport.xhttp", title: "XHTTP", lx: true,
        brief: "Транспорт Xray: поток разбит на обычные HTTP-запросы.",
        what: [
          "Транспорт, совместимый с XHTTP из Xray. Поток приложения идёт внутри HTTP-запросов, похожих на запросы браузера. Работает поверх HTTP/1.1, HTTP/2 и HTTP/3; версия следует из настроек TLS. С TLS это HTTP/2, если в alpn не названа другая."
        ],
        iface: "transport.type = xhttp",
        src: ["core:transport/v2rayxhttp/client.go#dialMode", "core:transport/v2rayxhttp/http_version.go#decideHTTPVersion", "core:transport/v2rayxhttp/packetup.go"],
        inside: [
          { t: "Режимы", d: "packet-up: данные к серверу идут отдельными запросами, ответ — одним длинным ответом. stream-up: один длинный запрос туда и один ответ обратно. stream-one: оба направления в одном запросе. В режиме auto при REALITY берётся stream-one, в остальных случаях packet-up.", src: "core:transport/v2rayxhttp/client.go#dialMode", lx: true },
          { t: "Пул соединений", d: "XMUX решает, сколько запросов делят одно HTTP-соединение и когда его заменить: по числу использований, по возрасту, после нескольких неудач подряд.", src: "core:transport/v2rayxhttp/xmux.go#xmuxManager", lx: true },
          { t: "Заголовки", d: "По умолчанию у запросов заголовки Chrome. Заголовок из конфига заменяет одноимённый, регистр букв не важен. Если в конфиге свой User-Agent, набор Chrome не добавляется вовсе.", src: "core:transport/v2rayxhttp/headers.go#applyDefaultHeaders", lx: true }
        ]
      },
      {
        id: "transport.mux", title: "Мультиплексирование",
        brief: "Много соединений внутри одного.",
        what: [
          "Выход держит одно соединение с сервером и открывает внутри него по потоку на каждое соединение приложения. Новое рукопожатие с сервером для этого не нужно. UDP при необходимости переносится поверх TCP."
        ],
        iface: "mux.Client, uot",
        src: ["core:common/mux/client.go", "core:common/uot/router.go"]
      },
      {
        id: "transport.wg", title: "Устройство WireGuard", lx: "part",
        brief: "Шифрование пакетов туннеля и связь с сокетом.",
        what: [
          "Движок wireguard-go получает IP-пакет, находит пира, в чьи allowed_ips входит адрес назначения, шифрует пакет и отправляет по UDP на адрес этого пира. Если не подошёл никто, отправителю возвращается ответ, что маршрута нет. В обратную сторону движок расшифровывает: пакет пересылаемого потока возвращается в стек TUN, остальные идут в собственный стек туннеля.",
          "У каждого пира своя очередь, поэтому медленный не задерживает остальных. После смены интерфейса устройства движок открывает новый сокет, а сессию сохраняет.",
          "В нашем форке движка два случая решаются быстрее. WARP не принимает сессию, переехавшую на другой порт, и на каждый пакет отвечает отказом: движок узнаёт его и сразу начинает новое рукопожатие, не выжидая 15 секунд. Если рукопожатия остаются без ответа, endpoint сам открывает новый сокет."
        ],
        iface: "wireguard.Endpoint, device",
        src: ["core:transport/wireguard/port.go#WritePackets", "core:transport/wireguard/device_peer_router.go#peerRouter", "core:transport/wireguard/endpoint.go#BindUpdate", "core:transport/wireguard/endpoint.go#SetGiveUpRebind", "core:transport/wireguard/client_bind.go"]
      }
    ]
  },
  {
    id: "dialer",
    hero: "Диалер",
    title: "Диалер и сеть",
    lead: "Последний шаг: сокет ОС на сетевом интерфейсе.",
    nodes: [
      {
        id: "dialer.new", title: "Сборка диалера",
        brief: "Каждый выход получает свой диалер, собранный из его настроек.",
        what: [
          "Выходу нужно соединиться со своим сервером. Для этого ему при создании собирают диалер: либо обычный, либо «через другой выход», и поверх — разрешение доменов, если сервер задан именем.",
          "Разрешение доменов добавляется только прямому диалеру. Через другой выход домен уходит как есть, и разрешает его сервер того выхода. Явный domain_resolver у узла это меняет."
        ],
        iface: "dialer.New(ctx, options) → N.Dialer",
        src: ["core:common/dialer/dialer.go#NewWithOptions"]
      },
      {
        id: "dialer.default", title: "Обычный диалер",
        brief: "Открывает сокет ОС в обход TUN.",
        what: [
          "Диалер создаёт сокет ОС. Пакеты этого сокета не должны попасть обратно в TUN, иначе получится петля. При включённом auto_detect_interface сокет привязывается к основному интерфейсу устройства; на мобильных платформах его защищает от захвата сама платформа. Другой способ — метка маршрутизации (routing_mark).",
          "Если платформа сообщает сразу о нескольких сетях, диалер умеет пробовать их параллельно или переходить на запасную: это задаёт network_strategy.",
          "Здесь же применяются настройки сокета из конфига: TCP Fast Open, таймауты, адрес привязки. Адрес привязки можно задать префиксом: тогда при каждом соединении диалер берёт адрес устройства из этого префикса, а если такого нет, отказывает."
        ],
        iface: "dialer.DefaultDialer: DialContext, ListenPacket",
        src: ["core:common/dialer/default.go#NewDefault", "core:common/dialer/default.go#DialContext", "core:common/dialer/default.go#localAddress", "core:common/sourceaddr/address.go#Lookup"]
      },
      {
        id: "dialer.detour", title: "Диалер через выход",
        brief: "Поле detour: соединиться со своим сервером через другой выход.",
        what: [
          "Вместо сокета ОС диалер вызывает указанный выход. Так строятся цепочки: соединение с сервером второго узла открывается через первый узел.",
          "В detour может стоять и группа. Она выбирает узел при каждом новом соединении с сервером."
        ],
        iface: "dialer.DetourDialer",
        src: ["core:common/dialer/detour.go#DetourDialer"]
      },
      {
        id: "dialer.resolve", title: "Разрешение имён",
        brief: "Если адрес сервера задан доменом, спрашивает DNS-роутер.",
        what: [
          "Обёртка над диалером: перед соединением разрешает домен через DNS ядра и пробует полученные адреса. Прямой диалер пробует IPv4 и IPv6 параллельно, диалер через выход — по очереди.",
          "DNS-сервер для этого берётся из domain_resolver узла, иначе — из общей настройки в route."
        ],
        iface: "dialer.ResolveDialer",
        src: ["core:common/dialer/resolve.go#NewResolveDialer", "core:common/dialer/dialer.go#NewDNSQueryOptions"]
      },
      {
        id: "dialer.network", title: "Менеджер сети",
        brief: "Следит за интерфейсами устройства.",
        what: [
          "Менеджер знает, какой интерфейс сейчас основной, и следит за сменой сети: Wi-Fi сменился на мобильную, появился или пропал интерфейс. По этому сигналу менеджер закрывает все сокеты, открытые обычным диалером, и оповещает компоненты: выходы сбрасывают свои транспорты и мультиплексные сессии, стек TUN — таблицу потоков, WireGuard пересоздаёт сокет, группы запускают проверку.",
          "Если не осталось ни одного интерфейса, менеджер ставит ядро на паузу: туннели останавливают таймеры. Когда сеть возвращается, он будит ядро и подаёт тот же сигнал.",
          "Ещё менеджер хранит порт хоста: через него ядро отдаёт пакеты обратно в ОС. Порт регистрирует TUN-вход с собственным стеком, а туннели доставляют через него пакеты программам на устройстве."
        ],
        iface: "adapter.NetworkManager",
        src: ["core:route/network.go#NetworkManager", "core:route/network.go#ResetNetwork", "core:route/network.go#RegisterHostPort"]
      },
      {
        id: "dialer.lxdetour", title: "lx.detour", lx: true,
        brief: "Правила для узлов, работающих через другой узел.",
        what: [
          "Когда узел идёт через detour, настройки его сокета не применяются. Так устроен апстрим, а мы показываем это в действующем конфиге. Сам блок lx.detour делает две вещи."
        ],
        iface: "lx.detour",
        src: ["core:box_lx_detour.go#withoutIgnoredUnderDetour", "core:option/lx_detour.go"],
        inside: [
          { t: "MTU вложенных туннелей", d: "До создания узлов ядро проходит по ссылкам detour и уменьшает размер пакета внутреннего туннеля, чтобы он помещался во внешний. Для группы берётся наименьшее значение её узлов, для MASQUE поверх HTTP/3 — не больше 1408.", src: "core:common/lxmtu/graph.go#Align", lx: true },
          { t: "Приёмы TLS, которым нужен сокет", d: "У такого узла нет собственного сокета ОС к серверу, поэтому фрагментация ClientHello по сегментам, tls_spoof и kTLS пропускаются, а системный TLS Apple заменяется обычным. Деление на записи TLS остаётся.", src: "core:common/tls/lx_detour_lx.go#lxDetourDecide", lx: true }
        ]
      }
    ]
  }
);
