// Layers 0-3: frame, inbound, TUN stack, sniffing.
// Node fields: id, title, lx (true = ours, "part" = upstream with our inserts),
// brief (one line on the chip tooltip and lists), what (paragraphs), iface,
// src (refs like core:path#Symbol or tun:path#Symbol, see tools/refs.py), inside (ordered inner steps).
ARCHMAP.layers.push(
  {
    id: "frame",
    zoneTitle: "Ядро sing-box-lx · Go",
    title: "Каркас",
    lead: "Как из конфига получается работающий экземпляр ядра.",
    nodes: [
      {
        id: "frame.box", title: "Box",
        brief: "Экземпляр ядра: создаёт все компоненты из конфига и запускает их.",
        what: [
          "Box читает разобранный конфиг и создаёт менеджеры: входы (inbound), выходы (outbound), endpoint'ы, DNS-транспорты, службы. Затем создаёт роутер и менеджер соединений и связывает всё через общий контекст.",
          "Сам Box трафик не обрабатывает. Его работа — собрать компоненты, запустить их в правильном порядке и закрыть в обратном."
        ],
        iface: "box.New(options) → *Box; Start(), Close()",
        src: ["core:box.go#New", "core:box.go#preStart"]
      },
      {
        id: "frame.lifecycle", title: "Стадии запуска",
        brief: "Четыре стадии: Initialize → Start → PostStart → Started.",
        what: [
          "Каждый компонент реализует один метод Start(stage, scope). Box вызывает его четыре раза, по разу на стадию. Так компоненты, которые зависят друг от друга, поднимаются по частям: сначала все инициализируются, потом стартуют выходы и DNS, потом endpoint'ы и входы.",
          "Закрытие компонент регистрирует сам: scope.Add(close). При остановке scope вызывает зарегистрированное в обратном порядке."
        ],
        iface: "adapter.Lifecycle: Start(stage StartStage, scope *Scope) error",
        src: ["core:adapter/lifecycle.go#Lifecycle", "core:box.go#startComponents"],
        inside: [
          { t: "Initialize", d: "Все компоненты по очереди: сеть, DNS, менеджер соединений, роутер, выходы, endpoint'ы, входы, службы.", src: "core:box.go#preStart" },
          { t: "Start, первая половина", d: "Выходы, DNS-транспорты, сеть, роутер. После неё ядро уже умеет открывать соединения наружу.", src: "core:box.go#preStart" },
          { t: "Start, вторая половина", d: "Endpoint'ы, входы, службы. С этого момента ядро принимает трафик.", src: "core:box.go#start" },
          { t: "PostStart и Started", d: "Действия, которым нужны уже работающие соседи.", src: "core:box.go#start" }
        ]
      },
      {
        id: "frame.registry", title: "Реестры протоколов", lx: "part",
        brief: "Тип из конфига («vless», «tun») → конструктор компонента.",
        what: [
          "Каждый протокол регистрирует свой конструктор в реестре. Менеджер по полю type из конфига находит конструктор и создаёт компонент. Ядро нигде не перечисляет протоколы условиями — только реестр.",
          "Протоколы за build-тегом подключаются парой файлов: настоящий и заглушка. Так устроены и наши добавления: цепочки, XHTTP, TrustTunnel."
        ],
        iface: "inbound.Registry, outbound.Registry, endpoint.Registry",
        src: ["core:include/registry.go#OutboundRegistry", "core:include/lx_chain.go", "core:include/trusttunnel.go"]
      },
      {
        id: "frame.lxd", title: "Демон lxd", lx: true,
        brief: "Процесс-хозяин ядра: держит экземпляр, применяет конфиг, отвечает клиентам.",
        what: [
          "Команда sing-box lxd запускает долгоживущий процесс, внутри которого работает ядро. Управляющий порт принадлежит демону, а не экземпляру: при новом конфиге демон заменяет экземпляр, а клиенты сохраняют свои подключения. На одном порту два интерфейса: gRPC для наблюдения и REST для управления (применить конфиг, откатить, запустить, остановить)."
        ],
        iface: "sing-box lxd",
        src: ["core:lxd/daemon.go", "core:lxd/apply.go"]
      },
      {
        id: "frame.command", title: "API наблюдаемости", lx: true,
        brief: "gRPC-методы, которыми клиент смотрит внутрь ядра.",
        what: [
          "Дополнения клиентского API: состояние групп и endpoint'ов, список соединений, проверки узлов. В конфиг они ничего не добавляют: методы появляются в сборке с тегом with_lx_command, вызывает их клиент."
        ],
        iface: "daemon.StartedService (gRPC)",
        src: ["core:daemon/started_service.go", "core:daemon/started_service_command_lx.go"]
      }
    ]
  },
  {
    id: "inbound",
    title: "Вход",
    lead: "Откуда трафик попадает в ядро.",
    nodes: [
      {
        id: "inbound.tun", title: "TUN",
        brief: "Виртуальный сетевой интерфейс: ядро получает весь трафик устройства IP-пакетами.",
        what: [
          "ОС направляет пакеты приложений в интерфейс TUN, ядро читает их оттуда. Приложения об этом не знают — им не нужна настройка прокси.",
          "Пакеты — это ещё не соединения. Превращает их в соединения сетевой стек (следующий слой), а TUN-вход отвечает стеку на два вопроса: что делать с новым потоком и куда отдать готовое соединение."
        ],
        iface: "tun.Handler: JudgeFlow, NewConnectionEx, NewPacketConnectionEx, NewDNSPacket",
        src: ["core:protocol/tun/inbound.go#NewInbound", "core:protocol/tun/inbound.go#JudgeFlow", "core:protocol/tun/inbound.go#NewConnectionEx"]
      },
      {
        id: "inbound.local", title: "Локальные прокси",
        brief: "mixed, socks, http: приложение само подключается к ядру как к прокси.",
        what: [
          "Ядро слушает порт. Приложение подключается и называет адрес назначения по протоколу SOCKS или HTTP CONNECT. Сетевой стек здесь не нужен: соединение уже готово, адрес назначения известен из запроса."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/mixed/inbound.go", "core:protocol/socks/inbound.go", "core:protocol/http/inbound.go"]
      },
      {
        id: "inbound.redirect", title: "redirect и tproxy",
        brief: "Перехват средствами файрвола Linux, без TUN.",
        what: [
          "Правила файрвола перенаправляют чужие соединения на порт ядра. Исходный адрес назначения ядро узнаёт у ОС."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/redirect/redirect.go", "core:protocol/redirect/tproxy.go"]
      },
      {
        id: "inbound.server", title: "Серверные протоколы", lx: "part",
        brief: "vless, trojan, vmess, shadowsocks и другие: ядро в роли сервера.",
        what: [
          "Те же прокси-протоколы, но с серверной стороны: ядро принимает зашифрованное соединение клиента, снимает протокол и получает адрес назначения.",
          "Проект делает клиент, поэтому серверную часть мы добавляем только там, где фича без неё неполна. Сейчас это вход trusttunnel."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/vless/inbound.go", "core:protocol/trusttunnel/inbound.go"]
      },
      {
        id: "inbound.endpoint", title: "Endpoint как вход",
        brief: "Трафик, пришедший из туннеля от другого участника сети.",
        what: [
          "Endpoint (WireGuard, Tailscale и другие) работает в обе стороны. У туннеля внутри свой сетевой стек, и для него endpoint играет ту же роль, что TUN-вход для стека устройства: выносит вердикт по новому потоку и принимает готовые соединения.",
          "Пакет от участника сети на собственный адрес туннеля идёт одним из двух путей. Если в ядре есть TUN-вход, пакет пересылается прямо в интерфейс TUN, и локальное приложение видит настоящий адрес участника. Если TUN-входа нет, endpoint собирает соединение, заменяет адрес назначения на 127.0.0.1 и отдаёт его роутеру.",
          "Пакеты на чужие адреса endpoint проводит через правила роутера, как обычный вход."
        ],
        iface: "adapter.Endpoint; tun.Handler для стека туннеля",
        src: ["core:protocol/wireguard/endpoint.go#JudgeFlow", "core:adapter/host.go#JudgeHostFlow", "core:protocol/wireguard/endpoint.go#NewConnectionEx", "core:protocol/tailscale/endpoint.go"]
      },
      {
        id: "inbound.context", title: "InboundContext",
        brief: "Паспорт соединения: всё, что ядро о нём узнало.",
        what: [
          "Структура, которую вход создаёт для каждого соединения и передаёт дальше. В начале в ней только вход, адрес источника и адрес назначения. По пути её дополняют: сниффинг вписывает протокол и домен, роутер — процесс, правило и выбранный выход.",
          "Правила маршрутизации сравниваются именно с ней. Чтобы понять, почему соединение ушло туда, куда ушло, смотрите, что было в паспорте в момент обхода правил."
        ],
        iface: "adapter.InboundContext",
        src: ["core:adapter/inbound.go#InboundContext"]
      }
    ]
  },
  {
    id: "stack",
    hero: "Стек TUN",
    title: "Сетевой стек TUN",
    lead: "Превращает IP-пакеты в соединения — или пересылает их пакетами, подменяя адреса.",
    nodes: [
      {
        id: "stack.device", title: "Устройство TUN",
        brief: "Чтение и запись сырых IP-пакетов.",
        what: [
          "Обёртка над интерфейсом ОС. Отдаёт стеку прочитанные пакеты и пишет в интерфейс ответы. Здесь же настраиваются адреса и маршруты интерфейса."
        ],
        iface: "tun.Tun",
        src: ["tun:tun.go#Tun"]
      },
      {
        id: "stack.dispatcher", title: "Таблица потоков",
        brief: "Для каждого пакета: известный поток или новый?",
        what: [
          "Поток — это пара адресов и портов плюс протокол. Стек разбирает заголовок пакета и ищет поток в таблице. Если поток известен, пакет сразу идёт по решённому пути.",
          "Если потока нет, стек задерживает пакет и спрашивает у входа вердикт. Пакеты того же потока, пришедшие за это время, ждут вместе с первым."
        ],
        iface: "tun.ForwardDispatcher, tun.ForwardStage",
        src: ["tun:flow_dispatch.go#ForwardDispatcher", "tun:flow_dispatch.go#judge", "tun:flow_dispatch.go#hold"]
      },
      {
        id: "stack.verdict", title: "Вердикт",
        brief: "Шесть исходов для нового потока.",
        what: [
          "Вердикт выносит роутер по первому пакету (узел «Вердикт по первому пакету» в слое маршрутизации), стек его исполняет."
        ],
        iface: "tun.FlowVerdict{Action, Port, Destination}",
        src: ["tun:flow.go#FlowVerdict", "core:adapter/router.go#JudgeFlow"],
        inside: [
          { t: "Accept", d: "Завершить поток в стеке: собрать из пакетов соединение и отдать его роутеру. Обычный путь для прокси-выходов.", src: "tun:flow.go#ActionAccept" },
          { t: "Flow", d: "Не собирать соединение. Пересылать пакеты в туннель как есть, подменяя адреса. Возможен, когда выход умеет принимать IP-пакеты.", src: "tun:flow.go#ActionFlow" },
          { t: "Bypass", d: "Пропустить мимо ядра.", src: "tun:flow.go#ActionBypass" },
          { t: "Reject и Drop", d: "Отклонить с ответом отправителю или молча выбросить.", src: "tun:flow.go#ActionReject" },
          { t: "HijackDNS", d: "Это DNS-запрос: ответить на него самим ядром.", src: "tun:flow.go#ActionHijackDNS" }
        ]
      },
      {
        id: "stack.terminate", title: "Завершение TCP и UDP",
        brief: "Собственный TCP/IP-стек: из пакетов получается net.Conn.",
        what: [
          "Для вердикта Accept стек сам отвечает приложению на TCP-рукопожатие, как это сделал бы удалённый сервер. Дальше ядро работает с обычным потоком байтов и ничего не знает о пакетах.",
          "В линии 1.15 это стек, написанный в sing-tun. gVisor из сборки убран: значения gvisor и mixed в конфиге ядро молча заменяет на собственный стек."
        ],
        iface: "N.TCPConnectionHandlerEx, N.UDPConnectionHandlerEx",
        src: ["tun:stack_go.go", "tun:stack_go_tcp_input.go", "core:protocol/tun/inbound.go#WithGVisor"]
      },
      {
        id: "stack.nat", title: "Внутренний NAT",
        brief: "Подмена адресов в пакетах потока, который пересылается в туннель.",
        what: [
          "Работает для вердикта Flow. У туннеля свой адрес, и удалённая сторона ждёт пакеты именно с него. Поэтому в каждом пакете потока стек меняет адрес источника на адрес туннеля и выдаёт потоку свободный порт. Если правило маршрутизации задало другой адрес или порт назначения (override_address, override_port), меняется и назначение — это DNAT.",
          "Для обратных пакетов заранее готовится зеркальное правило: назначение возвращается к адресу приложения, источник — к адресу, на который приложение обращалось. Контрольные суммы пересчитываются по разнице, без пересчёта всего пакета."
        ],
        iface: "portNAT, rewriteRule",
        src: ["tun:flow_dispatch.go#createFlow", "tun:flow_nat.go#portNAT", "tun:flow_rewrite.go#applyRewrite"],
        inside: [
          { t: "Адрес туннеля", d: "Стек спрашивает у порта его адреса IPv4 и IPv6 и берёт подходящий версии пакета.", src: "tun:flow_dispatch.go#createFlow" },
          { t: "Новое назначение", d: "Если вердикт несёт Destination, адрес и порт сервера берутся из него. Иначе остаются как в пакете.", src: "tun:flow_dispatch.go#createFlow" },
          { t: "Резерв порта", d: "Для пары «источник — сервер» резервируется номер порта на адресе туннеля: сначала пробуется порт приложения, другой берётся, только если он занят. Если свободных нет, поток не создаётся.", src: "tun:flow_nat.go#reserve" },
          { t: "Прямое правило", d: "Источник → адрес туннеля и выданный порт. Назначение → новое, если оно менялось.", src: "tun:flow_rewrite.go#rewriteRule" },
          { t: "Обратное правило", d: "Назначение → адрес и порт приложения. Источник → исходное назначение, если оно менялось.", src: "tun:flow_rewrite.go#applyRewrite" },
          { t: "Размер сегмента", d: "В пакетах TCP-рукопожатия стек уменьшает MSS до того, что пролезет в MTU туннеля.", src: "tun:flow_rewrite.go#clampTCPMSS" },
          { t: "Исключение: порт хоста", d: "Когда пакеты идут из туннеля в интерфейс TUN устройства, адрес источника не меняется: приложение на устройстве видит настоящий адрес отправителя.", src: "tun:flow_nat.go#routed" }
        ]
      },
      {
        id: "stack.port", title: "Порт",
        brief: "Туннель, который принимает IP-пакеты напрямую.",
        what: [
          "Интерфейс, через который стек общается с туннелем на уровне пакетов: узнать адреса и MTU, отправить пакеты, подписаться на обратные. Его реализуют endpoint'ы и выход direct."
        ],
        iface: "tun.Port: PortAddresses, PortMTU, WritePackets, AttachReturn",
        src: ["tun:flow.go#Port", "core:adapter/outbound.go#FlowOutbound"]
      },
      {
        id: "stack.system", title: "Стек system",
        brief: "Другой режим: TCP завершает сама ОС.",
        what: [
          "При stack: system ядро не завершает TCP своим кодом, а подменой адресов заворачивает соединение на локальный слушающий сокет. Таблица потоков и вердикты работают так же, как в собственном стеке."
        ],
        iface: "tun.Stack",
        src: ["tun:stack_system.go", "tun:stack_system_nat.go"]
      },
      {
        id: "stack.selfheal", title: "Самовосстановление приёма", lx: true,
        brief: "Наш патч стека system: приём соединений переживает нехватку ресурсов.",
        what: [
          "Когда у ОС кончаются ресурсы, приём нового соединения возвращает ошибку, хотя сам слушающий сокет остаётся рабочим. Патч отличает такие ошибки от настоящего отказа и продолжает принимать соединения."
        ],
        iface: "sing-tun-lx",
        src: ["tun:stack_system_selfheal_nonwindows.go"]
      }
    ]
  },
  {
    id: "sniff",
    title: "Сниффинг",
    lead: "Чтение первых байтов соединения, чтобы узнать протокол и домен.",
    nodes: [
      {
        id: "sniff.stream", title: "Потоковые снифферы",
        brief: "TLS, HTTP, DNS, BitTorrent, SSH, RDP — по первым байтам TCP.",
        what: [
          "В паспорте соединения из TUN есть только IP-адрес назначения. Правила же обычно пишут по доменам. Сниффер читает первые байты, которые прислал клиент, и достаёт из них имя: для TLS — SNI из ClientHello, для HTTP — заголовок Host.",
          "Прочитанные байты не теряются: они сохраняются в буфере и уходят на сервер первыми, когда соединение будет открыто. Сниффинг запускает действие sniff в правилах маршрутизации."
        ],
        iface: "sniff.StreamSniffer; sniff.PeekStream",
        src: ["core:common/sniff/sniff.go#PeekStream", "core:common/sniff/tls.go", "core:route/route.go#actionSniff"]
      },
      {
        id: "sniff.packet", title: "Пакетные снифферы",
        brief: "QUIC, STUN, DNS, DTLS, NTP — по первому пакету UDP.",
        what: [
          "То же для UDP: протокол и домен определяются по содержимому первого пакета. Для QUIC сниффер расшифровывает начальный пакет и достаёт из него SNI."
        ],
        iface: "sniff.PacketSniffer; sniff.PeekPacket",
        src: ["core:common/sniff/sniff.go#PeekPacket", "core:common/sniff/quic.go"]
      },
      {
        id: "sniff.lx", title: "Снифферы VPN и телефонии", lx: true,
        brief: "WireGuard, OpenVPN, IKE, Tailscale, SIP.",
        what: [
          "Апстрим узнаёт веб и торренты. Мы добавили протоколы VPN и телефонии, чтобы правилами можно было отправить их отдельным путём: например, не заворачивать чужой VPN в свой туннель."
        ],
        iface: "sniff.StreamSniffer, sniff.PacketSniffer",
        src: ["core:common/sniff/wireguard_lx.go", "core:common/sniff/openvpn_lx.go", "core:common/sniff/ike_lx.go", "core:common/sniff/tailscale_lx.go", "core:common/sniff/sip_lx.go"]
      },
      {
        id: "sniff.guard", title: "sniff_guard", lx: true,
        brief: "Защита собственного рукопожатия от чтения SNI по пути.",
        what: [
          "Обратная задача: сниффить умеет не только наше ядро, но и оборудование на пути к серверу. Блок lx.sniff_guard оборачивает узел так, что его TLS-рукопожатие уходит разрезанным на части и имя сервера по первому пакету не читается.",
          "Не каждый сервер принимает разрезанное рукопожатие. Поэтому обёртка может повторить попытку с противоположным решением и запоминает, какой путь сработал."
        ],
        iface: "lx.sniff_guard",
        src: ["core:adapter/outbound/sniff_guard_lx.go#sniffGuardOutbound", "core:common/tls/sniff_guard_lx.go"]
      }
    ]
  }
);
