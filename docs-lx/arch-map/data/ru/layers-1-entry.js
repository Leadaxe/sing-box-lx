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
          "Каждый компонент реализует один метод Start(stage, scope). Box вызывает его четыре раза, по разу на стадию. Так компоненты, которые зависят друг от друга, поднимаются по частям: сначала все инициализируются, потом стартует то, что нужно для выхода наружу (выходы, endpoint'ы, DNS, роутер), а входы и службы стартуют последними.",
          "Закрытие компонент регистрирует сам: scope.Add(close). При остановке scope вызывает зарегистрированное в обратном порядке."
        ],
        iface: "adapter.Lifecycle: Start(stage StartStage, scope *Scope) error",
        src: ["core:adapter/lifecycle.go#Lifecycle", "core:box.go#startComponents"],
        inside: [
          { t: "Initialize", d: "Все компоненты по очереди: сеть, DNS, менеджер соединений, роутер, выходы, endpoint'ы, поставщики сертификатов, входы, службы.", src: "core:box.go#preStart" },
          { t: "Start, первая половина", d: "Выходы и endpoint'ы, затем DNS-транспорты, сеть, менеджер соединений, роутер. После неё ядро уже умеет открывать соединения наружу.", src: "core:box.go#preStart" },
          { t: "Порядок внутри первой половины", d: "Выходы и endpoint'ы стартуют одним списком, отсортированным по зависимостям: если узел идёт через другой (detour), тот стартует раньше.", src: "core:adapter/outbound/manager.go#sortOutbounds" },
          { t: "Start, вторая половина", d: "Поставщики сертификатов, входы, службы. Входы, которые слушают порт, с этого момента принимают соединения.", src: "core:box.go#start" },
          { t: "PostStart и Started", d: "Действия, которым нужны уже работающие соседи. Сюда относится TUN: интерфейс он открывает на Start, а сетевой стек запускает только на PostStart.", src: "core:protocol/tun/inbound.go#Start" }
        ]
      },
      {
        id: "frame.registry", title: "Реестры протоколов", lx: "part",
        brief: "Тип из конфига («vless», «tun») → конструктор компонента.",
        what: [
          "Каждый протокол регистрирует свой конструктор в реестре. Менеджер по полю type из конфига находит конструктор и создаёт компонент. Ядро не перечисляет протоколы в условиях, оно обращается только к реестру.",
          "Протоколы за build-тегом подключаются парой файлов: настоящий и заглушка. Так устроены и наши добавления: цепочки, XHTTP, TrustTunnel."
        ],
        iface: "inbound.Registry, outbound.Registry, endpoint.Registry",
        src: ["core:include/registry.go#OutboundRegistry", "core:include/lx_chain.go", "core:include/trusttunnel.go"]
      },
      {
        id: "frame.lxd", title: "Демон lxd", lx: true,
        brief: "Процесс, в котором работает ядро: держит экземпляр, применяет конфиг, отвечает клиентам.",
        what: [
          "Команда sing-box lxd запускает долгоживущий процесс, внутри которого работает ядро. Управляющий порт принадлежит демону, а не экземпляру: при новом конфиге демон заменяет экземпляр, а клиенты сохраняют свои подключения. На одном порту два интерфейса: gRPC для наблюдения и REST для управления (применить конфиг, откатить, запустить, остановить)."
        ],
        iface: "sing-box lxd",
        src: ["core:lxd/daemon.go#Run", "core:lxd/apply.go#Apply"],
        inside: [
          { t: "Проверка", d: "Новый конфиг сначала проверяет отдельный процесс. Если проверка не прошла, работающий экземпляр не трогают.", src: "core:lxd/apply.go#execSelfCheck" },
          { t: "Замена", d: "Демон заменяет экземпляр и сохраняет конфиг как последний рабочий.", src: "core:lxd/apply.go#Apply" },
          { t: "Возврат", d: "Если экземпляр не стартовал на новом конфиге, демон сам возвращает последний рабочий. То же можно сделать командой отката.", src: "core:lxd/apply.go#Rollback" }
        ]
      },
      {
        id: "frame.command", title: "API наблюдаемости", lx: "part",
        brief: "gRPC-методы, через которые клиент читает состояние ядра.",
        what: [
          "Сама служба — из апстрима. Мы добавили в неё методы: состояние групп и endpoint'ов, правила, поток DNS-запросов, проверки узлов. В конфиг они ничего не добавляют. В сборке без тега with_lx_command эти методы отвечают, что не реализованы.",
          "Поток соединений умеет показывать и отклонённые: поток, который остановило правило reject, соединением не становится, но ядро его запоминает. Клиент запрашивает такие записи явно. Одинаковые отказы сливаются в одну запись со счётчиком."
        ],
        iface: "daemon.StartedService (gRPC)",
        src: ["core:daemon/started_service.go", "core:daemon/started_service_command_lx.go", "core:daemon/started_service_command_lx_stub.go", "core:daemon/started_service_refused_lx.go#refusedEventsLx", "core:route/refusal_lx.go#recordRefusalLx"]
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
          "Пакеты — это ещё не соединения. Превращает их в соединения сетевой стек (следующий слой), а TUN-вход отвечает стеку на два вопроса: что делать с новым потоком и куда отдать готовое соединение.",
          "TUN сообщает ОС адрес своего DNS-сервера. Для запросов на этот адрес вход не спрашивает правила: UDP-запрос сразу уходит в DNS ядра, а TCP принимается как соединение, уже помеченное как DNS."
        ],
        iface: "tun.Handler: JudgeFlow, NewConnectionEx, NewPacketConnectionEx, NewDNSPacket",
        src: ["core:protocol/tun/inbound.go#NewInbound", "core:protocol/tun/inbound.go#JudgeFlow", "core:protocol/tun/inbound.go#judgeFlowLx", "core:protocol/tun/inbound.go#NewConnectionEx"]
      },
      {
        id: "inbound.autoredirect", title: "TUN auto_redirect",
        brief: "Linux и Android с root: файрвол отдаёт ядру TCP в обход стека TUN.",
        what: [
          "Дополнение к TUN, включается опцией auto_redirect вместе с auto_route. При старте ядро создаёт правила файрвола, и TCP-соединения попадают в ядро через них, а не пакетами. Такой TCP завершает сама ОС, а не стек ядра.",
          "На Linux правила пишутся через nftables, а если его нет — через iptables. На Android это всегда iptables, с правами root. Когда ядро работает внутри приложения, создание правил может взять на себя приложение."
        ],
        iface: "tun.AutoRedirect",
        src: ["core:protocol/tun/inbound.go#autoRedirectHandler", "tun:redirect_linux.go#initializeBackend", "core:protocol/tun/redirect_platform_linux.go#platformAutoRedirect"],
        inside: [
          { t: "Первый пакет ждёт", d: "Файрвол держит первый пакет нового потока в очереди, а ядро выносит по нему вердикт. Вопрос тот же, что и от стека TUN.", src: "tun:nfqueue_linux.go#judge" },
          { t: "Bypass и отказ", d: "При Bypass поток идёт мимо ядра, силами ОС. При Reject приложение получает сброс TCP, при Drop пакет пропадает.", src: "tun:nfqueue_linux.go#applyVerdict" },
          { t: "Accept для TCP", d: "ОС перенаправляет соединение на порт, который слушает ядро. Исходный адрес назначения ядро узнаёт у ОС и отдаёт соединение TUN-входу.", src: "tun:redirect_server.go#loopIn" },
          { t: "Всё остальное", d: "UDP и потоки с вердиктом Flow идут в интерфейс TUN как обычно.", src: "tun:nfqueue_linux.go#applyVerdict" },
          { t: "Списки адресов", d: "Если маршруты заданы наборами правил, адреса в файрволе обновляются на ходу вместе с набором.", src: "core:protocol/tun/inbound.go#updateRouteAddressSet" }
        ]
      },
      {
        id: "inbound.local", title: "Локальные прокси",
        brief: "mixed, socks, http: приложение само подключается к ядру как к прокси.",
        what: [
          "Ядро слушает порт. Приложение подключается и называет адрес назначения по протоколу SOCKS или HTTP CONNECT. Сетевой стек здесь не нужен: соединение уже готово, адрес назначения известен из запроса.",
          "Вход mixed отличает SOCKS от HTTP по первому байту. Вход http обслуживает на одном порту HTTP/1 и HTTP/2, а с TLS умеет и HTTP/3. UDP проходит и через SOCKS, и через HTTP."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/mixed/inbound.go#NewConnection", "core:protocol/socks/inbound.go#streamUserPacketConnection", "core:protocol/http/inbound.go#NewInbound"]
      },
      {
        id: "inbound.redirect", title: "redirect и tproxy",
        brief: "Перехват средствами файрвола Linux, без TUN.",
        what: [
          "Правила файрвола, которые пишут вне ядра, отправляют чужой трафик на порт ядра. При redirect (только TCP) ядро спрашивает исходный адрес назначения у ОС. При tproxy (TCP и UDP) адрес не переписан: ядро берёт его у самого сокета, а для UDP — из данных, которые приходят вместе с пакетом."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/redirect/redirect.go#NewConnection", "core:protocol/redirect/tproxy.go#NewConnection", "core:protocol/redirect/tproxy.go#NewPacket"]
      },
      {
        id: "inbound.server", title: "Серверные протоколы", lx: "part",
        brief: "vless, trojan, vmess, shadowsocks и другие: ядро в роли сервера.",
        what: [
          "Те же прокси-протоколы, но с серверной стороны: ядро принимает зашифрованное соединение клиента, снимает протокол и получает адрес назначения.",
          "Проект делает клиент, поэтому серверную часть мы добавляем только там, где фича без неё неполна. Это вход trusttunnel: HTTP/2 поверх TCP и HTTP/3 поверх UDP. Клиенту он отвечает только после того, как роутер сообщил, открылось ли соединение."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/vless/inbound.go", "core:protocol/trusttunnel/inbound.go#NewConnection"]
      },
      {
        id: "inbound.endpoint", title: "Endpoint как вход", lx: "part",
        brief: "Трафик, который прислал из туннеля другой пир сети.",
        what: [
          "Endpoint (WireGuard, Tailscale и другие) работает в обе стороны. У туннеля внутри свой сетевой стек, и для него endpoint играет ту же роль, что TUN-вход для стека устройства: выносит вердикт по новому потоку и принимает готовые соединения.",
          "Пакет от пира на собственный адрес туннеля адресован самому устройству. Если в ядре нет TUN-входа с собственным стеком, endpoint собирает соединение, заменяет адрес назначения на 127.0.0.1 (для IPv6 — ::1) и отдаёт его роутеру.",
          "Если такой TUN-вход есть, наше ядро сначала спрашивает правила маршрутизации (узел «Пир туннеля к устройству» в слое маршрутизации). В обычном случае после этого пакеты пересылаются прямо в интерфейс TUN, и локальное приложение видит настоящий адрес пира. Апстрим пересылает их, не спрашивая правил.",
          "Пакеты на чужие адреса endpoint проводит через правила роутера, как обычный вход. Tailscale перед этим проверяет правила доступа своей сети."
        ],
        iface: "adapter.Endpoint; tun.Handler для стека туннеля",
        src: ["core:protocol/wireguard/endpoint.go#JudgeFlow", "core:adapter/host.go#JudgeHostFlow", "core:protocol/wireguard/endpoint.go#NewConnectionEx", "core:protocol/tailscale/port.go#JudgeFlow", "core:adapter/host_ingress_lx.go#judgeHostIngressLx"]
      },
      {
        id: "inbound.context", title: "InboundContext",
        brief: "Метаданные соединения: всё, что ядро о нём узнало.",
        what: [
          "Эту структуру вход создаёт для каждого соединения и передаёт дальше. В начале в ней только вход, адрес источника и адрес назначения. По пути её дополняют: сниффинг вписывает протокол и домен, роутер — процесс, правило и выбранный выход.",
          "Правила маршрутизации сравниваются именно с ней. Чтобы понять, почему соединение ушло туда, куда ушло, смотрите, что было в метаданных в момент обхода правил."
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
          "Обёртка над интерфейсом ОС: отдаёт стеку прочитанные пакеты и пишет в интерфейс ответы. Здесь же настраиваются адреса и маршруты интерфейса."
        ],
        iface: "tun.Tun",
        src: ["tun:tun.go#Tun"]
      },
      {
        id: "stack.dispatcher", title: "Таблица потоков",
        brief: "По таблице стек отличает пакет известного потока от первого пакета нового.",
        what: [
          "Поток — это пара адресов и портов плюс протокол. Стек разбирает заголовок пакета и ищет поток в таблице. Если поток известен, пакет сразу идёт по решённому пути.",
          "Если потока нет, стек задерживает пакет и спрашивает у входа вердикт. Вердикт выносится отдельно, поэтому другие потоки его не ждут. Пакеты того же потока, пришедшие за это время, ждут вместе с первым: до 128 на поток и до 512 всего, лишние выбрасываются."
        ],
        iface: "tun.ForwardDispatcher, tun.ForwardStage",
        src: ["tun:flow_dispatch.go#ForwardDispatcher", "tun:flow_dispatch.go#judge", "tun:flow_dispatch.go#hold", "tun:flow_dispatch.go#flowHoldPerFlow"]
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
          { t: "Bypass", d: "Пропустить мимо ядра, силами ОС. Это умеет только auto_redirect. Стек TUN вместо этого пересылает пакеты, как при Flow, если названный в правиле выход их принимает, иначе собирает соединение, как при Accept.", src: "tun:flow.go#ActionBypass" },
          { t: "Reject и Drop", d: "Отклонить с ответом отправителю или молча выбросить. Таблица запоминает решение, и со следующими пакетами потока поступают так же.", src: "tun:flow.go#ActionReject" },
          { t: "HijackDNS", d: "Это DNS-запрос по UDP: на него отвечает само ядро.", src: "tun:flow.go#ActionHijackDNS" },
          { t: "Если Flow невозможен", d: "У туннеля нет адреса этой версии IP, или его MTU мал для IPv6. Тогда стек возвращается к Accept.", src: "tun:flow_dispatch.go#createFlowUnsupported" }
        ]
      },
      {
        id: "stack.terminate", title: "Завершение TCP и UDP",
        brief: "Собственный TCP/IP-стек: из пакетов получается net.Conn.",
        what: [
          "Для вердикта Accept стек сам отвечает приложению на TCP-рукопожатие, как это сделал бы удалённый сервер. Дальше ядро работает с обычным потоком байтов и ничего не знает о пакетах.",
          "Стек выбирает опция stack. По умолчанию это стек, написанный в sing-tun (go), второй вариант — system. Значениям gvisor и mixed нужна сборка с gVisor, а в наших сборках его нет: ядро молча заменяет их на стек по умолчанию. Сама опция объявлена устаревшей."
        ],
        iface: "N.TCPConnectionHandlerEx, N.UDPConnectionHandlerEx",
        src: ["tun:stack.go#NewStack", "tun:stack_go_tcp_input.go#handleTCPSyn", "tun:stack_gvisor_stub.go#WithGVisor", "core:protocol/tun/inbound.go#WithGVisor"]
      },
      {
        id: "stack.halfclose", title: "Лимит полузакрытых соединений", lx: true,
        brief: "TCP-соединение, закрытое только с одной стороны, ядро закрывает после 2 минут тишины.",
        what: [
          "Лимит нужен соединениям, которые уходят наружу через сокет ОС: в них байты между приложением и сокетом перекладывает сам стек, без циклов копирования. Одна сторона может закончить, а другая — молчать и не закрываться. Без лимита такое соединение держит сокет до остановки стека.",
          "Мы закрываем его после 2 минут без единого байта в обе стороны. Каждый байт начинает отсчёт заново. Если первым закончило приложение, оно получает обычное завершение соединения, иначе — сброс. У соединений, которые идут через циклы копирования, лимит такой же."
        ],
        iface: "tun.SpliceHalfCloseIdleTimeout",
        src: ["tun:stack_go_splice_idle.go#SpliceHalfCloseIdleTimeout", "tun:stack_go_splice_idle.go#spliceIdleArm", "core:route/splice.go#spliceConnection", "core:route/conn_halfclose_idle_lx.go#lxHalfCloseIdleTimeout"]
      },
      {
        id: "stack.nat", title: "Внутренний NAT",
        brief: "Подмена адресов в пакетах потока, который пересылается в туннель.",
        what: [
          "Стек подменяет адреса, когда вердикт — Flow. У туннеля свой адрес, и удалённая сторона ждёт пакеты именно с него. Поэтому в каждом пакете потока стек меняет адрес источника на адрес туннеля и выдаёт потоку свободный номер порта. Если правило маршрутизации задало другой адрес или порт назначения (override_address, override_port), меняется и назначение — это DNAT.",
          "Для обратных пакетов заранее готовится зеркальное правило: назначение возвращается к адресу приложения, источник — к адресу, на который приложение обращалось. Checksum обновляется по разнице, без пересчёта всего пакета. Исключение — пакеты TCP-рукопожатия, в которых изменили размер сегмента."
        ],
        iface: "portNAT, rewriteRule",
        src: ["tun:flow_dispatch.go#createFlow", "tun:flow_nat.go#portNAT", "tun:flow_rewrite.go#applyRewrite"],
        inside: [
          { t: "Адрес туннеля", d: "Стек спрашивает у порта его адреса IPv4 и IPv6 и берёт подходящий версии пакета.", src: "tun:flow_dispatch.go#createFlow" },
          { t: "Новое назначение", d: "Если вердикт несёт Destination, адрес и порт сервера берутся из него. Иначе остаются как в пакете.", src: "tun:flow_dispatch.go#createFlow" },
          { t: "Резерв порта", d: "На адресе туннеля резервируется номер порта: сначала пробуется порт приложения, другой берётся, только если он занят. В TCP один номер может обслуживать соединения с разными серверами. В UDP за портом приложения по умолчанию держится один номер для всех серверов. Если свободных нет, пакет отклоняется, а поток не создаётся.", src: "tun:flow_nat.go#reserve" },
          { t: "Прямое правило", d: "Источник → адрес туннеля и выданный номер порта. Назначение → новое, если оно менялось.", src: "tun:flow_rewrite.go#rewriteRule" },
          { t: "Обратное правило", d: "Назначение → адрес и порт приложения. Источник → исходное назначение, если оно менялось.", src: "tun:flow_rewrite.go#applyRewrite" },
          { t: "Размер сегмента", d: "В пакетах TCP-рукопожатия стек уменьшает MSS до размера, который помещается и в MTU туннеля, и в MTU интерфейса, из которого пришёл пакет.", src: "tun:flow_rewrite.go#clampTCPMSS" },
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
          "При stack: system ядро не завершает TCP своим кодом. Оно подменяет адреса и направляет соединение на локальный слушающий сокет. Таблица потоков и вердикты работают так же, как в собственном стеке."
        ],
        iface: "tun.Stack",
        src: ["tun:stack_system.go", "tun:stack_system_nat.go"]
      },
      {
        id: "stack.selfheal", title: "Самовосстановление приёма", lx: true,
        brief: "Наш патч стека system: приём соединений переживает нехватку ресурсов.",
        what: [
          "Когда у ОС кончаются ресурсы, приём нового соединения возвращает ошибку, хотя сам слушающий сокет остаётся рабочим. После такой ошибки патч ждёт немного и пробует тот же сокет снова. При любой другой ошибке он создаёт слушающий сокет заново. В обоих случаях стек продолжает принимать соединения."
        ],
        iface: "sing-tun-lx",
        src: ["tun:stack_system.go#acceptLoop", "tun:stack_system.go#healListener", "tun:stack_system_selfheal_nonwindows.go#transientAcceptError"]
      }
    ]
  },
  {
    id: "sniff",
    title: "Сниффинг",
    lead: "Чтение первых байтов соединения, чтобы узнать протокол и домен.",
    nodes: [
      {
        id: "sniff.stream", title: "Потоковые снифферы", lx: "part",
        brief: "TLS, HTTP, DNS, BitTorrent, SSH, RDP — по первым байтам TCP.",
        what: [
          "В метаданных соединения из TUN есть только IP-адрес назначения. Правила же обычно пишут по доменам. Сниффер читает первые байты, которые прислал клиент, и достаёт из них имя: для TLS — SNI из ClientHello, для HTTP — заголовок Host.",
          "Прочитанные байты не теряются: они сохраняются в буфере и уходят на сервер первыми, когда соединение будет открыто. Сниффинг запускает действие sniff в правилах маршрутизации. На почтовых портах, где первым говорит сервер, он пропускается.",
          "Вердикт по первому пакету TCP обычно останавливается на правиле sniff: читать ещё нечего. Наша опция tcp_lookahead в этом правиле позволяет проверке раннего отказа (lx.fast_fail) заглянуть в правила ниже."
        ],
        iface: "sniff.StreamSniffer; sniff.PeekStream",
        src: ["core:common/sniff/sniff.go#PeekStream", "core:common/sniff/sniff.go#Skip", "core:common/sniff/tls.go", "core:route/route.go#actionSniff", "core:option/lx_fast_fail.go#LXTCPLookahead"]
      },
      {
        id: "sniff.packet", title: "Пакетные снифферы",
        brief: "QUIC, DNS, STUN, WireGuard, DTLS, NTP и другие — по первым пакетам UDP.",
        what: [
          "То же для UDP: протокол и домен определяются по содержимому первого пакета. Для QUIC сниффер расшифровывает начальный пакет и достаёт из него SNI. ClientHello может не поместиться в один пакет, и тогда роутер ждёт следующие, до 16."
        ],
        iface: "sniff.PacketSniffer; sniff.PeekPacket",
        src: ["core:common/sniff/sniff.go#PeekPacket", "core:common/sniff/quic.go", "core:route/route.go#defaultPacketSniffers", "core:route/route.go#maxSniffPacketBuffers"]
      },
      {
        id: "sniff.lx", title: "Снифферы VPN и телефонии", lx: true,
        brief: "OpenVPN, IKE, SIP и дополнения к WireGuard и BitTorrent.",
        what: [
          "Из VPN апстрим узнаёт WireGuard и Tailscale. Мы добавили OpenVPN, IKE и телефонию SIP, чтобы правилами можно было отправить их отдельным путём: например, не заворачивать чужой VPN в свой туннель. Из SIP сниффер берёт и домен.",
          "Наш сниффер WireGuard закрывает то, что апстрим пропускает: пакеты с ненулевыми зарезервированными байтами, как у WARP, и пакеты данных туннеля, который уже работал, когда ядро запустилось.",
          "Апстримный сниффер bittorrent знает TCP-хендшейк, uTP и UDP-трекер. Мы добавили Mainline DHT, поиск пиров торрент-клиентов, под тем же именем bittorrent, чтобы одно правило ловило весь трафик торрент-клиента."
        ],
        iface: "sniff.StreamSniffer, sniff.PacketSniffer",
        src: ["core:common/sniff/wireguard_lx.go#WireGuardLx", "core:common/sniff/openvpn_lx.go#OpenVPN", "core:common/sniff/ike_lx.go#IKE", "core:common/sniff/sip_lx.go#SIP", "core:common/sniff/dht_lx.go#DHT", "core:common/sniff/wireguard.go#WireGuard", "core:common/sniff/tailscale.go#TailscaleDisco"]
      },
      {
        id: "sniff.guard", title: "sniff_guard", lx: true,
        brief: "Защищает рукопожатие узла от релея, который читает SNI и меняет назначение.",
        what: [
          "Блок lx.sniff_guard меняет форму рукопожатия узла так, чтобы имя сервера не читалось из первого пакета. Это нужно, когда узел идёт через релей, который сам сниффит трафик, например через другой прокси. Релей читает из рукопожатия имя сервера и соединяется с этим именем, а не с запрошенным адресом. Узел, у которого в SNI для маскировки стоит чужой сайт, попадает на этот сайт.",
          "Защита нужна не каждому пути, а релей о себе не сообщает. Поэтому ядро учится по исходам: для каждого пути оно держит метку — чистый или подозрительный, отдельно для TLS и QUIC.",
          "Обёртка показывает ровно те возможности, что есть у обёрнутого узла, поэтому остальное ядро её не замечает. Группы не оборачиваются."
        ],
        iface: "lx.sniff_guard",
        src: ["core:common/lxsniffguard/guard.go#Guard", "core:adapter/outbound/sniff_guard_lx.go#sniffGuardOutbound", "core:common/tls/sniff_guard_lx.go#sniffGuardShapeLx"],
        inside: [
          { t: "Решение", d: "По чистому пути узел соединяется как обычно, по подозрительному — с защитой.", src: "core:common/lxsniffguard/node.go#Dial" },
          { t: "Защита", d: "Для TLS ClientHello режется на несколько записей или сегментов либо уходит после паузы. Для QUIC перед первым пакетом уходит байт-обманка либо тоже делается пауза.", src: "core:option/lx_sniff_guard.go#LXSniffGuardTLSRecordFragment" },
          { t: "Обратная попытка", d: "После быстрой неудачи узел сразу пробует противоположное решение. После таймаута его пробует следующее соединение.", src: "core:common/lxsniffguard/node.go#settleLocked" },
          { t: "Смена метки", d: "Метка меняется только по паре исходов на одном узле: неудача с одним решением, затем успех с противоположным. Пара считается внутри одного протокола: исход по QUIC не закрывает пару, которая ждёт по TLS.", src: "core:common/lxsniffguard/node.go#pairCompleted" }
        ]
      }
    ]
  }
);
