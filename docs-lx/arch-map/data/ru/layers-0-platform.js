// Zones outside the core process: the device around it and the Android app.
// zone: "outside" (not our code), "platform" (the app: Dart and Kotlin).
// Nodes of the app carry lang: "Dart" | "Kotlin" | "Go".
// Source kinds here: kt: (Kotlin of the app), dart: (Dart of the app), see data/meta.js.
(function () {
  ARCHMAP.layers.push(
    {
      id: "world",
      zone: "outside",
      zoneTitle: "Устройство · не наш код",
      hero: "Приложение",
      title: "Устройство",
      lead: "То, что вокруг ядра: приложения и сетевая часть ОС.",
      nodes: [
        {
          id: "world.app", title: "Приложение",
          brief: "Браузер, мессенджер, игра — любая программа, которой нужна сеть.",
          what: [
            "Приложение ничего не знает о ядре. Оно открывает обычный сокет и просит ОС соединить его с адресом. Всё остальное на этой карте происходит без его участия."
          ]
        },
        {
          id: "world.resolver", title: "Резолвер ОС",
          brief: "Системная служба, через которую приложения узнают адреса по именам.",
          what: [
            "Перед соединением приложение спрашивает у ОС адрес домена. ОС отправляет DNS-запрос на сервер из настроек сети. Когда работает TUN, сервером назначен адрес внутри туннеля, и запрос попадает в ядро как обычный пакет."
          ]
        },
        {
          id: "world.routes", title: "Таблица маршрутов",
          brief: "Правило ОС: какой пакет в какой интерфейс отправить.",
          what: [
            "Когда туннель поднят, в таблице маршрутов стоит запись: весь трафик или выбранные сети — в интерфейс TUN. Так пакеты приложений попадают в ядро.",
            "Собственные сокеты ядра должны эту запись обходить, иначе ядро будет отправлять трафик само себе. Как это делается, показано в слое «Диалер и сеть»."
          ]
        },
        {
          id: "world.tunif", title: "Интерфейс TUN",
          brief: "Виртуальная сетевая карта. С одной стороны ОС, с другой — ядро.",
          what: [
            "Для ОС это обычный сетевой интерфейс с адресом. Но провода за ним нет: всё, что ОС в него отправляет, читает процесс ядра, и всё, что ядро в него пишет, ОС принимает как пришедшее из сети.",
            "На Android интерфейс создаёт не ядро, а система по запросу приложения. Ядро получает уже открытый файловый дескриптор."
          ]
        }
      ]
    },
    {
      id: "platform",
      zone: "platform",
      zoneTitle: "Приложение L×Box · Dart и Kotlin",
      title: "Платформа: Android",
      lead: "Как ядро встроено в приложение L×Box. Dart рисует экран и собирает конфиг, Kotlin держит VPN-службу, ядро на Go подключено библиотекой.",
      nodes: [
        {
          id: "platform.dart", title: "Экран и сборка конфига", lang: "Dart",
          brief: "Flutter: интерфейс приложения и генератор конфига ядра.",
          what: [
            "Всё, что пользователь видит и настраивает, написано на Dart. Из настроек, подписок и правил Dart собирает JSON-конфиг — тот самый, который читает ядро. Ядро о настройках приложения не знает: оно получает готовый конфиг.",
            "Приложение собирается с ядром линии 1.15 — той же, которую описывает эта карта."
          ],
          iface: "buildConfig() → JSON",
          src: ["dart:services/builder/build_config.dart#buildConfig"]
        },
        {
          id: "platform.channel", title: "Канал Dart ↔ Kotlin", lang: "Dart",
          brief: "Вызовы по имени: startVPN, saveConfig и ответы потоками событий.",
          what: [
            "Dart не может вызвать Kotlin напрямую. Flutter даёт канал: Dart отправляет имя метода и аргументы, Kotlin отвечает. В обратную сторону идут потоки событий: состояние туннеля, список групп, соединения.",
            "Со стороны Dart это тонкий клиент с типизированными методами, со стороны Kotlin — плагин, который разбирает вызовы по именам."
          ],
          iface: "MethodChannel, EventChannel",
          src: ["dart:vpn/box_vpn_client.dart#startVPN", "kt:VpnPlugin.kt#startVpn", "dart:vpn/cc_channel.dart"]
        },
        {
          id: "platform.procs", title: "Два процесса", lang: "Kotlin",
          brief: "Окно работает в одном процессе, VPN-служба с ядром — в другом.",
          what: [
            "Приложение разделено на процесс окна и процесс службы. Ядро работает в процессе службы. Если система выгрузит окно, туннель продолжит работать.",
            "Вызовы из окна выстраиваются в одну очередь, чтобы порядок команд Dart сохранялся, и уходят в службу системным межпроцессным вызовом (Binder, через ContentProvider). Обратно данные приходят кадрами по каналу (pipe), а состояние туннеля — широковещательным сообщением."
          ],
          iface: ":ui → BgClient → :bg",
          src: ["kt:BgClient.kt#BgClient", "kt:BgControlProvider.kt#BgControlProvider"]
        },
        {
          id: "platform.service", title: "VPN-служба", lang: "Kotlin",
          brief: "Системная служба Android, внутри которой работает ядро.",
          what: [
            "Android разрешает перехватывать трафик только приложению со службой VpnService. Служба держит уведомление в шторке, реагирует на отзыв разрешения и владеет экземпляром ядра.",
            "Запуск ядра — три вызова библиотеки: создать сервер команд, запустить его, передать конфиг строкой и несколько переопределений к нему."
          ],
          iface: "BoxVpnService : VpnService; BoxService.startSingbox",
          src: ["kt:BoxVpnService.kt#BoxVpnService", "kt:BoxService.kt#startSingbox"]
        },
        {
          id: "platform.libbox", title: "libbox", lang: "Go",
          brief: "Ядро, собранное в библиотеку для Android. Граница между Kotlin и Go.",
          what: [
            "Генератор sing-ffi превращает пакет Go в библиотеку AAR с классами Kotlin. Данные, например владелец соединения или сетевой интерфейс, проходят границу по значению, простыми структурами, а списки приходят обычными списками Kotlin. Долгие вызовы, например DNS-запрос, в Kotlin — suspend-функции: Go ждёт ответа и может отменить запрос.",
            "Главных точек стыка три: сервер команд, интерфейс платформы и клиент команд, через которого приложение читает состояние ядра. Сервер команд принимает от приложения «запусти с таким конфигом». Интерфейс платформы — это список вопросов, которые ядро задаёт приложению: открой туннель, защити сокет, чьё это соединение, узнай адрес по имени."
          ],
          iface: "libbox.CommandServer, libbox.PlatformInterface",
          src: ["core:experimental/libbox/command_server.go#StartOrReloadService", "core:experimental/libbox/platform.go#PlatformInterface", "core:experimental/libbox/ffi.json"]
        },
        {
          id: "platform.opentun", title: "openTun", lang: "Kotlin",
          brief: "Ядро просит открыть туннель — Kotlin создаёт интерфейс и отдаёт дескриптор.",
          what: [
            "Создать интерфейс TUN на Android может только VpnService. Поэтому TUN-вход не открывает устройство сам, а вызывает приложение и передаёт параметры из конфига: адреса, MTU, маршруты, DNS, список приложений.",
            "Kotlin переносит их в VpnService.Builder и вызывает establish(). Система создаёт интерфейс и возвращает файловый дескриптор, с которым дальше работает сетевой стек ядра.",
            "При включённом auto_redirect ядро ещё спрашивает, возьмёт ли платформа перенаправление на себя. L×Box отвечает «нет», и ядро само ставит правила файрвола, а для этого нужен root."
          ],
          iface: "PlatformInterface.OpenTun(options) → fd",
          src: ["kt:BoxVpnService.kt#openTun", "core:experimental/libbox/service.go#OpenInterface", "core:protocol/tun/inbound.go#platformInterface", "core:protocol/tun/inbound.go#usePlatformAutoRedirect", "kt:PlatformInterfaceWrapper.kt#usePlatformAutoRedirect"]
        },
        {
          id: "platform.protect", title: "protect", lang: "Kotlin",
          brief: "Выводит сокет ядра из-под его собственного туннеля.",
          what: [
            "Когда в конфиге включён auto_detect_interface (в L×Box — по умолчанию), каждый сокет, который ядро открывает наружу без собственной привязки к интерфейсу, при создании передаётся в Kotlin. Там вызывается VpnService.protect(fd): система помечает сокет, и его пакеты идут мимо TUN, прямо в сеть.",
            "Без этого вызова соединение ядра со своим сервером ушло бы обратно в туннель."
          ],
          iface: "PlatformInterface.AutoDetectInterfaceControl(fd)",
          src: ["kt:BoxVpnService.kt#autoDetectInterfaceControl", "core:experimental/libbox/service.go#AutoDetectInterfaceControl", "core:common/dialer/default.go#ProtectFunc"]
        },
        {
          id: "platform.owner", title: "Чьё соединение", lang: "Kotlin",
          brief: "По адресам и портам система называет приложение-владельца.",
          what: [
            "Чтобы правила могли различать приложения, роутер спрашивает, кто открыл соединение. На Android 10 и новее ответ знает только система: Kotlin вызывает getConnectionOwnerUid и по номеру пользователя находит пакеты приложения. На более старых версиях Kotlin возвращает вопрос библиотеке, и она ищет владельца по /proc.",
            "Вопрос возникает на каждое соединение, открытое на устройстве; повторы ядро берёт из кеша. Ошибки системы здесь не должны ронять ядро, поэтому при любой неудаче Kotlin отвечает «владелец неизвестен»."
          ],
          iface: "PlatformInterface.FindConnectionOwner",
          src: ["kt:PlatformInterfaceWrapper.kt#findConnectionOwner", "core:experimental/libbox/service.go#FindConnectionOwner", "core:route/process_cache.go#findProcessInfoCached"]
        },
        {
          id: "platform.dns", title: "Локальный DNS", lang: "Kotlin",
          brief: "Ядро просит систему узнать адрес по имени.",
          what: [
            "Когда в конфиге выбран DNS-сервер типа local, ядро не отправляет запрос само. Оно отдаёт его в Kotlin, а Kotlin спрашивает системный резолвер в текущей физической сети, мимо туннеля.",
            "На Android 10 и новее DNS-сообщение передаётся как есть, поэтому работают любые типы записей. На более старых версиях доступен только поиск адресов по имени. Если сети нет, Kotlin отвечает ошибкой сервера."
          ],
          iface: "PlatformInterface.LocalDNSTransport",
          src: ["kt:LocalResolver.kt#LocalResolver", "core:experimental/libbox/dns.go#platformTransport"]
        },
        {
          id: "platform.netmon", title: "Монитор сети", lang: "Kotlin",
          brief: "Сообщает ядру, что Wi-Fi сменился на мобильную сеть.",
          what: [
            "Ядро не подписано на события Android само. Kotlin следит за основной сетью через ConnectivityManager и при смене вызывает слушателя, которого ядро передало при старте. Дальше работает менеджер сети ядра. Если сети не осталось, ядро ставит периодическую работу на паузу, пока сеть не появится.",
            "Ещё ядро запрашивает у Kotlin список интерфейсов: их тип, DNS-серверы и признак платного трафика. Если сменился интерфейс, приложение через 1,5 секунды само просит ядро сбросить сеть ещё раз. Задержка нужна, чтобы серия событий дала один сброс."
          ],
          iface: "PlatformInterface.StartDefaultInterfaceMonitor",
          src: ["kt:DefaultNetworkMonitor.kt#DefaultNetworkMonitor", "kt:DefaultNetworkListener.kt", "kt:PlatformInterfaceWrapper.kt#getInterfaces", "core:route/network.go#NetworkPause"]
        },
        {
          id: "platform.cc", title: "Клиент команд", lang: "Kotlin",
          brief: "Подписки на состояние ядра: статус, группы, соединения, DNS.",
          what: [
            "Экрану нужны живые данные из ядра. Kotlin открывает к серверу команд клиентов с подписками, получает обновления и пересылает их в Dart кадрами потоков событий. Эти клиенты существуют, только пока подключено окно. У службы есть свой небольшой клиент, который от окна не зависит.",
            "Наши методы наблюдаемости (состояние туннелей, проверки узлов, цепочки) идут через того же клиента команд, но разовыми запросами: Dart спрашивает — ядро отвечает.",
            "Строки лога в ядре — объекты: уровень, текст, время, время от старта ядра, номер соединения. В таком виде их получают подписчики сервера команд. L×Box берёт лог другим путём: библиотека вызывает Kotlin и передаёт каждую строку готовым текстом."
          ],
          iface: "libbox.CommandClient",
          src: ["kt:BoxCommandClient.kt#BoxCommandClient", "kt:ScreenCoreSession.kt#ScreenCoreSession", "kt:ServiceCommandClient.kt#ServiceCommandClient", "kt:BoxService.kt#writeDebugMessage", "core:daemon/log_line_lx.go#WriteLogEntry", "core:experimental/libbox/command_client.go#NewCommandClient", "core:experimental/libbox/command_client_command_lx.go"],
          lx: "part"
        }
      ]
    }
  );
})();
