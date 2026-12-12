// Scenario: how the core starts inside the Android app.
ARCHMAP.scenarios.push({
  id: "android",
  title: "Запуск на Android",
  lead: "Пользователь нажимает «Подключить» в L×Box. Путь от кнопки на экране до первого пакета в туннеле: Dart, Kotlin, Go и обратно.",
  config: [
    "приложение L×Box, Android",
    "конфиг: вход tun, группа узлов"
  ],
  passTitle: "Где сейчас управление",
  fields: ["Язык", "Процесс", "Что передаётся", "Состояние туннеля"],
  steps: [
    {
      node: "platform.dart",
      title: "Dart собирает конфиг",
      text: [
        "Из подписок, правил и настроек приложение собирает JSON-конфиг ядра. Всё, что пользователь настроил на экране, к этому моменту превращено в поля, которые понимает ядро."
      ],
      src: ["dart:services/builder/build_config.dart#buildConfig"],
      set: { "Язык": "Dart", "Процесс": "окно", "Что передаётся": "JSON-конфиг", "Состояние туннеля": "выключен" }
    },
    {
      node: "platform.channel",
      title: "Вызовы по каналу",
      text: [
        "Dart отправляет в Kotlin два вызова: сохранить конфиг и запустить VPN. Каждый вызов — имя метода и аргументы."
      ],
      src: ["dart:vpn/box_vpn_client.dart#saveConfig", "dart:vpn/box_vpn_client.dart#startVPN", "kt:VpnPlugin.kt#startVpn"],
      set: { "Язык": "Dart → Kotlin", "Что передаётся": "saveConfig, startVPN" }
    },
    {
      node: "platform.procs",
      title: "Из окна в службу",
      text: [
        "Плагин работает в процессе окна, а ядро будет жить в процессе службы. Вызов переходит между процессами по упорядоченной полосе."
      ],
      src: ["kt:BgClient.kt#BgClient"],
      set: { "Язык": "Kotlin", "Процесс": "окно → служба" }
    },
    {
      node: "platform.service",
      title: "Служба запускается",
      text: [
        "Android запускает VPN-службу. Она показывает уведомление, читает сохранённый конфиг и готовит библиотеку ядра."
      ],
      src: ["kt:BoxVpnService.kt#onStartCommand", "kt:BoxService.kt#startSingbox"],
      set: { "Процесс": "служба", "Состояние туннеля": "запускается" }
    },
    {
      node: "platform.libbox",
      title: "Граница: Kotlin вызывает Go",
      text: [
        "Служба создаёт сервер команд и вызывает у него запуск, передавая конфиг строкой. Вместе с сервером в ядро уходит объект платформы — через него Go будет вызывать Kotlin обратно."
      ],
      src: ["kt:BoxService.kt#startCommandServer", "core:experimental/libbox/command_server.go#StartOrReloadService"],
      set: { "Язык": "Kotlin → Go", "Что передаётся": "конфиг строкой + объект платформы" }
    },
    {
      node: "frame.box",
      title: "Ядро собирает экземпляр",
      text: [
        "Ядро разбирает JSON и по реестрам создаёт компоненты: входы, выходы, endpoint'ы, DNS, роутер. Ошибка в конфиге обнаруживается здесь и возвращается в Kotlin текстом."
      ],
      src: ["core:box.go#New", "core:include/registry.go"],
      set: { "Язык": "Go", "Что передаётся": "—" }
    },
    {
      node: "frame.lifecycle",
      title: "Стадии запуска",
      text: [
        "Компоненты стартуют по стадиям. Сначала выходы и DNS, чтобы ядро уже умело соединяться наружу. Входы — после них."
      ],
      src: ["core:box.go#start"]
    },
    {
      node: "inbound.tun",
      title: "Вход TUN просит интерфейс",
      text: [
        "Вход TUN доходит до своего старта. На Android он не открывает устройство сам, а передаёт параметры интерфейса объекту платформы."
      ],
      src: ["core:protocol/tun/inbound.go#OpenInterface", "core:experimental/libbox/service.go#OpenInterface"],
      set: { "Язык": "Go → Kotlin", "Что передаётся": "адреса, MTU, маршруты, DNS" }
    },
    {
      node: "platform.opentun",
      title: "Kotlin создаёт туннель",
      text: [
        "Kotlin переносит параметры в VpnService.Builder, добавляет список приложений и вызывает establish(). Система создаёт интерфейс и возвращает файловый дескриптор, Kotlin отдаёт его ядру числом."
      ],
      src: ["kt:BoxVpnService.kt#openTun"],
      set: { "Язык": "Kotlin → Go", "Что передаётся": "файловый дескриптор" }
    },
    {
      node: "world.tunif",
      title: "Интерфейс появился",
      text: [
        "В системе появился интерфейс TUN, и таблица маршрутов теперь ведёт в него. В шторке загорается значок ключа. Приложения ничего не заметили, но их следующие пакеты пойдут в ядро."
      ],
      set: { "Язык": "—", "Что передаётся": "—", "Состояние туннеля": "интерфейс создан" }
    },
    {
      node: "stack.device",
      title: "Стек начинает читать",
      text: [
        "Сетевой стек ядра получает дескриптор и запускает цикл чтения пакетов. С этого момента работает всё, что показано в остальных сценариях."
      ],
      src: ["tun:stack_go.go", "core:protocol/tun/inbound.go#NewStack"],
      set: { "Язык": "Go" }
    },
    {
      node: "platform.netmon",
      title: "Подписка на смену сети",
      text: [
        "Ядро просит платформу следить за основной сетью. Kotlin подписывается на события системы и будет вызывать слушателя ядра при каждой смене."
      ],
      src: ["kt:DefaultNetworkMonitor.kt#start", "core:experimental/libbox/platform.go#StartDefaultInterfaceMonitor"],
      set: { "Язык": "Go → Kotlin" }
    },
    {
      node: "platform.cc",
      title: "Экран узнаёт о запуске",
      text: [
        "Kotlin подключает к серверу команд клиентов с подписками. Ядро начинает присылать состояние, группы и соединения, Kotlin пересылает их в процесс окна, а тот — в Dart кадрами потоков событий."
      ],
      src: ["kt:BoxCommandClient.kt#BoxCommandClient", "dart:vpn/cc_channel.dart"],
      set: { "Язык": "Go → Kotlin → Dart", "Процесс": "служба → окно", "Что передаётся": "состояние, группы, соединения" }
    },
    {
      node: "platform.dart",
      title: "На экране «Подключено»",
      text: [
        "Dart получает состояние и перерисовывает экран. От нажатия кнопки запрос прошёл три языка и два процесса и вернулся обратно."
      ],
      set: { "Язык": "Dart", "Процесс": "окно", "Что передаётся": "—", "Состояние туннеля": "подключено" }
    }
  ]
});
