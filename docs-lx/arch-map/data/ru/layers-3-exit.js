// Layers 7-10: connection handling, outbounds and endpoints, transports, dialer.
ARCHMAP.layers.push(
  {
    id: "conn",
    title: "Обработка соединений",
    lead: "Открывает встречное соединение и перекачивает данные между двумя сторонами.",
    nodes: [
      {
        id: "conn.manager", title: "Менеджер соединений",
        brief: "Открыть соединение через выход и связать его с входящим.",
        what: [
          "Получает от роутера входящее соединение, паспорт и выход. Просит выход открыть соединение к адресу назначения. Если не получилось — закрывает входящее с ошибкой. Если получилось — сообщает входу об успехе и запускает перекачку.",
          "Менеджер держит список сокетов, которые открыл обычный диалер: к серверам узлов, к DNS-серверам, напрямую. Их он закрывает разом при смене сети и при остановке ядра."
        ],
        iface: "adapter.ConnectionManager: NewConnection, NewPacketConnection",
        src: ["core:route/conn.go#NewConnection", "core:route/conn.go#TrackConn"]
      },
      {
        id: "conn.copy", title: "Перекачка",
        brief: "Два цикла копирования: туда и обратно.",
        what: [
          "На каждое TCP-соединение запускаются два цикла: один читает у приложения и пишет серверу, другой наоборот. Первыми серверу уходят байты, которые прочитал сниффер.",
          "Когда одна сторона штатно закончила отправку, цикл закрывает только запись в другую сторону, если соединение это умеет, а встречный цикл продолжает работать. Если не умеет — закрывает его целиком. Когда закончились оба цикла, вызываются обработчики закрытия (группа открепляет соединение), затем закрываются обе стороны, и трекер снимает запись. При ошибке обе стороны закрываются сразу."
        ],
        iface: "connectionCopy",
        src: ["core:route/conn.go#connectionCopy", "core:route/conn.go#kickWriteHandshake"]
      },
      {
        id: "conn.splice", title: "Сращивание сокетов",
        brief: "Короткий путь для соединений из собственного стека TUN.",
        what: [
          "Если входящее соединение пришло из собственного стека TUN, а исходящее подходит для прямой связи, менеджер соединяет их напрямую, без двух циклов копирования. Сначала он отправляет серверу байты, прочитанные сниффером. Если условия не выполнены, идёт обычная перекачка."
        ],
        iface: "spliceConnection",
        src: ["core:route/splice.go#spliceConnection"]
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
          "Адрес, на который ядро реально отправляет пакеты, может отличаться от адреса в пакете приложения: домен разрешился в другой адрес, правило задало override_address, приложение обращалось на адрес fakeip.",
          "Приложение при этом ждёт ответ со своего исходного адреса и чужой пакет отбросит. Поэтому роутер (для fakeip) или менеджер оборачивают пакетное соединение: в ответных пакетах адрес источника заменяется обратно на исходный. Это та же подмена адресов, что во внутреннем NAT стека, только на уровне соединения, а не IP-пакета."
        ],
        iface: "bufio.NATPacketConn",
        src: ["core:route/conn.go#NewNATPacketConn", "core:route/route.go#newFakeIPNATPacketConn", "core:route/fakeip_conn.go"]
      },
      {
        id: "conn.tls", title: "Фрагментация TLS",
        brief: "Обёртка, которая режет первый TLS-пакет исходящего соединения.",
        what: [
          "Если правило включило tls_fragment или tls_record_fragment, менеджер оборачивает исходящее соединение. Обёртка отправляет ClientHello приложения частями."
        ],
        iface: "route-options: tls_fragment, tls_record_fragment",
        src: ["core:route/conn.go#NewConnection"]
      }
    ]
  },
  {
    id: "outbound",
    hero: "Выход",
    title: "Выходы и endpoint'ы",
    lead: "Умеют открыть соединение к адресу назначения — напрямую или через сервер.",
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
          "direct открывает обычное соединение с интерфейса устройства. block отказывает сразу."
        ],
        iface: "adapter.Outbound",
        src: ["core:protocol/direct/outbound.go", "core:protocol/block/outbound.go"]
      },
      {
        id: "outbound.proxy", title: "Прокси-протоколы", lx: "part",
        brief: "vless, vmess, trojan, shadowsocks, hysteria2, tuic и другие.",
        what: [
          "Выход открывает соединение со своим сервером, проходит рукопожатие протокола и сообщает серверу адрес назначения. С этого момента соединение с сервером выглядит для ядра как соединение с адресом назначения.",
          "Наши добавления здесь: шифрование VLESS, REALITY против актуального Xray, выход trusttunnel."
        ],
        iface: "adapter.Outbound",
        src: ["core:protocol/vless/outbound.go#DialContext", "core:protocol/vless/lx_encryption.go", "core:protocol/trusttunnel/outbound.go"]
      },
      {
        id: "outbound.endpoint", title: "Endpoint",
        brief: "Туннель с собственным адресом: и выход, и вход сразу.",
        what: [
          "WireGuard, Tailscale, MASQUE, OpenVPN, OpenConnect — это не прокси, а сетевые туннели. У туннеля есть свой IP-адрес, внутри него свой сетевой стек. Endpoint открывает соединения через туннель как выход и принимает соединения из туннеля как вход.",
          "У endpoint'а есть жизненный цикл: он поднимает туннель при старте и держит его."
        ],
        iface: "adapter.Endpoint = Outbound + Lifecycle",
        src: ["core:adapter/endpoint.go#Endpoint", "core:protocol/wireguard/endpoint.go", "core:protocol/tailscale/endpoint.go", "core:protocol/masque/endpoint.go"]
      },
      {
        id: "outbound.flow", title: "Пакетный выход",
        brief: "Выход, который принимает IP-пакеты без сборки соединения.",
        what: [
          "Туннелю незачем получать соединение, собранное из пакетов, чтобы тут же снова разобрать его на пакеты. Выход с этим интерфейсом объявляет себя портом стека TUN и получает пакеты как есть, с подменой адресов.",
          "Перед этим выход отвечает, готов ли он принять поток к данному адресу. Этот ответ и становится вердиктом стека."
        ],
        iface: "adapter.FlowOutbound = Outbound + tun.Port + PreMatchFlow",
        src: ["core:adapter/outbound.go#FlowOutbound", "core:protocol/wireguard/endpoint.go#PreMatchFlow", "core:protocol/direct/outbound.go#PreMatchFlow"]
      },
      {
        id: "outbound.awg", title: "AmneziaWG", lx: true,
        brief: "WireGuard с маскировкой рукопожатия.",
        what: [
          "Тот же endpoint WireGuard на нашем форке wireguard-go: пакеты туннеля, включая рукопожатие, меняют размер и заголовки, перед ними уходят пакеты-обманки, похожие на другие протоколы."
        ],
        iface: "endpoint wireguard на форке wireguard-go",
        src: ["core:transport/wireguard/device_awg.go", "core:transport/wireguard/quic_initial_awg.go"]
      },
      {
        id: "outbound.sleep", title: "Сон туннелей", lx: true,
        brief: "Простаивающий туннель освобождает память и не будит радио.",
        what: [
          "Живой туннель WireGuard занимает буферы, а его таймеры будят радио телефона. В апстриме 1.15 туннель с on_demand засыпает, только когда на него никто не ссылается. Мы добавили сон по простою, полное освобождение устройства спящего туннеля, сборку при первом обращении и ручное выключение."
        ],
        iface: "lx.wg.idle",
        src: ["core:protocol/wireguard/endpoint_lazy_lx.go", "core:protocol/wireguard/endpoint_ondemand_lx.go", "core:transport/wireguard/endpoint_suspended_lx.go"]
      },
      {
        id: "outbound.masque", title: "MASQUE", lx: true,
        brief: "Туннель поверх HTTP/3 или HTTP/2, совместимый с Cloudflare WARP.",
        what: [
          "MASQUE на линии 1.15 — апстримный endpoint masque-client; форк добавляет к нему профиль WARP и сон по простою."
        ],
        iface: "type: masque-client",
        src: ["core:protocol/masque/client.go", "core:protocol/masque/client_lx.go"]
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
          "Клиентская сторона TLS в нескольких реализациях: стандартная, uTLS с отпечатком браузера, REALITY, ECH. Какую использовать, выбирает конфиг выхода.",
          "Наше здесь: совместимость REALITY с актуальным Xray и форк uTLS со свежими отпечатками браузеров."
        ],
        iface: "tls.Config, tls.Dialer",
        src: ["core:common/tls/client.go", "core:common/tls/reality_client.go", "core:common/tls/reality_client_version_lx.go"]
      },
      {
        id: "transport.v2ray", title: "Транспорты V2Ray",
        brief: "WebSocket, gRPC, HTTP, HTTPUpgrade, QUIC.",
        what: [
          "Слой между TLS и прокси-протоколом: поток байтов упаковывается в сообщения другого протокола, чтобы соединение проходило через CDN и выглядело как обычный веб-трафик."
        ],
        iface: "adapter.V2RayClientTransport",
        src: ["core:transport/v2ray/transport.go", "core:transport/v2raywebsocket", "core:transport/v2raygrpc"]
      },
      {
        id: "transport.xhttp", title: "XHTTP", lx: true,
        brief: "Транспорт Xray: поток разбит на обычные HTTP-запросы.",
        what: [
          "Транспорт, совместимый с XHTTP из Xray. В режиме packet-up данные к серверу идут отдельными HTTP-запросами. Работает поверх HTTP/1.1, HTTP/2 и HTTP/3."
        ],
        iface: "transport.type = xhttp",
        src: ["core:transport/v2rayxhttp/client.go", "core:transport/v2rayxhttp/packetup.go"]
      },
      {
        id: "transport.mux", title: "Мультиплексирование",
        brief: "Много соединений внутри одного.",
        what: [
          "Вместо нового рукопожатия с сервером на каждое соединение приложения выход держит одно соединение и открывает внутри него потоки. UDP при необходимости переносится поверх TCP."
        ],
        iface: "mux.Client, uot",
        src: ["core:common/mux/client.go", "core:common/uot/router.go"]
      },
      {
        id: "transport.wg", title: "Устройство WireGuard", lx: "part",
        brief: "Шифрование пакетов туннеля и связь с сокетом.",
        what: [
          "Движок wireguard-go: получает IP-пакет от стека туннеля, шифрует его и отправляет UDP-пакетом на адрес сервера. В обратную сторону расшифровывает и отдаёт стеку."
        ],
        iface: "wireguard.Endpoint, device",
        src: ["core:transport/wireguard/endpoint.go", "core:transport/wireguard/device.go", "core:transport/wireguard/client_bind.go"]
      }
    ]
  },
  {
    id: "dialer",
    hero: "Диалер",
    title: "Диалер и сеть",
    lead: "Последний шаг: настоящий сокет на настоящем интерфейсе.",
    nodes: [
      {
        id: "dialer.new", title: "Сборка диалера",
        brief: "Каждый выход получает свой диалер, собранный из его настроек.",
        what: [
          "Выходу нужно соединиться со своим сервером. Для этого ему при создании собирают диалер: либо обычный, либо «через другой выход», и поверх — разрешение доменов, если сервер задан именем."
        ],
        iface: "dialer.New(ctx, options) → N.Dialer",
        src: ["core:common/dialer/dialer.go#NewWithOptions"]
      },
      {
        id: "dialer.default", title: "Обычный диалер",
        brief: "Открывает сокет ОС в обход TUN.",
        what: [
          "Создаёт настоящий сокет. Главная забота — чтобы пакеты этого сокета не попали обратно в TUN, иначе получится петля. При включённом auto_detect_interface сокет привязывается к основному интерфейсу устройства; на мобильных платформах его защищает от захвата сама платформа. Другой способ — метка маршрутизации (routing_mark).",
          "Здесь же применяются настройки сокета из конфига: адрес привязки, TCP Fast Open, таймауты."
        ],
        iface: "dialer.DefaultDialer: DialContext, ListenPacket",
        src: ["core:common/dialer/default.go#NewDefault", "core:common/dialer/default.go#DialContext"]
      },
      {
        id: "dialer.detour", title: "Диалер через выход",
        brief: "Поле detour: соединиться со своим сервером через другой выход.",
        what: [
          "Вместо сокета ОС диалер вызывает указанный выход. Так строятся цепочки: соединение с сервером второго узла открывается через первый узел."
        ],
        iface: "dialer.DetourDialer",
        src: ["core:common/dialer/detour.go#DetourDialer"]
      },
      {
        id: "dialer.resolve", title: "Разрешение имён",
        brief: "Адрес сервера задан доменом — спросить DNS-роутер.",
        what: [
          "Обёртка над диалером: перед соединением разрешает домен через DNS ядра и пробует полученные адреса."
        ],
        iface: "dialer.ResolveDialer",
        src: ["core:common/dialer/resolve.go#NewResolveDialer"]
      },
      {
        id: "dialer.network", title: "Менеджер сети",
        brief: "Следит за интерфейсами устройства.",
        what: [
          "Знает, какой интерфейс сейчас основной, и сообщает компонентам о смене сети: Wi-Fi сменился на мобильную, появился или пропал интерфейс. По этому сигналу менеджер закрывает все сокеты, открытые обычным диалером, и оповещает компоненты: выходы сбрасывают свои транспорты и мультиплексные сессии, стек TUN — таблицу потоков, WireGuard пересоздаёт сокет, группы запускают проверку."
        ],
        iface: "adapter.NetworkManager",
        src: ["core:route/network.go#NetworkManager"]
      },
      {
        id: "dialer.lxdetour", title: "lx.detour", lx: true,
        brief: "Правила для узлов, работающих через другой узел.",
        what: [
          "Когда узел идёт через detour, настройки его сокета не применяются — так устроен апстрим; мы показываем это в действующем конфиге. Сам блок lx.detour делает две вещи: выравнивает MTU вложенных туннелей и отключает у таких узлов приёмы TLS, которым нужен настоящий сокет ОС (фрагментация ClientHello, tls_spoof, kTLS)."
        ],
        iface: "lx.detour",
        src: ["core:box_lx_detour.go#withoutIgnoredUnderDetour"]
      }
    ]
  }
);
