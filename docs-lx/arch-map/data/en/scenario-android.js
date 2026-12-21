// Scenario: how the core starts inside the Android app.
ARCHMAP.scenarios.push({
  id: "android",
  title: "Start on Android",
  lead: "The user taps the start button in L×Box. The path from the button on the screen to the first packet in the tunnel: Dart, Kotlin, Go and back.",
  config: [
    "the L×Box app, Android",
    "config: tun inbound, a group of nodes"
  ],
  passTitle: "Where control is now",
  fields: ["Language", "Process", "What is passed", "Tunnel state"],
  steps: [
    {
      node: "platform.dart",
      title: "The config is ready in advance",
      text: [
        "From subscriptions, rules and settings the app builds the core's JSON config. Usually it is already built and saved: the app rebuilds it when settings change. If unsaved changes remain at the moment of the tap, Dart rebuilds the config now."
      ],
      src: ["dart:services/builder/build_config.dart#buildConfig"],
      set: { "Language": "Dart", "Process": "UI process", "What is passed": "JSON config", "Tunnel state": "off" }
    },
    {
      node: "platform.channel",
      title: "Calls over the channel",
      text: [
        "If the config was rebuilt, Dart first saves it with a saveConfig call. Then it passes the notification texts and calls startVPN. Each call is a method name and arguments.",
        "On the first start the plugin shows the system VPN permission request."
      ],
      src: ["dart:vpn/box_vpn_client.dart#saveConfig", "dart:vpn/box_vpn_client.dart#startVPN", "kt:VpnPlugin.kt#startVpn"],
      set: { "Language": "Dart → Kotlin", "What is passed": "saveConfig, notification texts, startVPN" }
    },
    {
      node: "platform.procs",
      title: "From the UI process to the service process",
      text: [
        "The plugin runs in the UI process, and the core will live in the service process. The plugin puts the calls into a single queue to preserve their order, and passes them one by one to the service process through a system inter-process call.",
        "The config itself is not sent: the UI process wrote a file, the service process will read it."
      ],
      src: ["kt:BgClient.kt#BgClient", "kt:BgControlProvider.kt#BgControlProvider"],
      set: { "Language": "Kotlin", "Process": "UI process → service process", "What is passed": "start command" }
    },
    {
      node: "platform.service",
      title: "The service starts",
      text: [
        "The service process asks the system to start the VPN service. The service shows a notification, announces the 'starting' state and prepares the core library."
      ],
      src: ["kt:BoxVpnService.kt#onStartCommand", "kt:BoxService.kt#startSingbox"],
      set: { "Process": "service process", "Tunnel state": "starting" }
    },
    {
      node: "platform.libbox",
      title: "The boundary: Kotlin calls Go",
      text: [
        "The service creates the command server and, together with it, gives the core the platform object. Through it Go will call back into Kotlin. Then the service reads the saved config and calls start: the config as a string plus a few small overrides, for example its own package, when the config has a list of allowed apps."
      ],
      src: ["kt:BoxService.kt#startCommandServer", "kt:BoxService.kt#buildOverrideOptions", "core:experimental/libbox/command_server.go#StartOrReloadService"],
      set: { "Language": "Kotlin → Go", "What is passed": "config as a string, overrides, platform object" }
    },
    {
      node: "frame.box",
      title: "The core builds an instance",
      text: [
        "The core parses the JSON and creates components from the registries: inbounds, outbounds, endpoints, DNS, the router. A config error is detected here and returned to Kotlin as text."
      ],
      src: ["core:box.go#New", "core:include/registry.go"],
      set: { "Language": "Go", "What is passed": "—" }
    },
    {
      node: "platform.netmon",
      title: "Network change listener",
      text: [
        "Kotlin subscribed to system events before the core started. At the first start stage the core passes its listener to the platform. Kotlin immediately reports the current network to it and will call it on every change."
      ],
      src: ["kt:DefaultNetworkMonitor.kt#setListener", "core:experimental/libbox/platform.go#StartDefaultInterfaceMonitor"],
      set: { "Language": "Go → Kotlin", "What is passed": "network listener" }
    },
    {
      node: "frame.lifecycle",
      title: "Start stages",
      text: [
        "Components start in stages. Outbounds, endpoints and DNS come first, so that the core can already connect outward. A node that dials through another node starts after it. Inbounds come after them."
      ],
      src: ["core:box.go#start", "core:adapter/outbound/manager.go#StartEndpoint"],
      set: { "Language": "Go", "What is passed": "—" }
    },
    {
      node: "inbound.tun",
      title: "The TUN inbound asks for an interface",
      text: [
        "The TUN inbound reaches its start. On Android it does not open the device itself. It passes the interface parameters to the platform object."
      ],
      src: ["core:protocol/tun/inbound.go#OpenInterface", "core:experimental/libbox/service.go#OpenInterface"],
      set: { "Language": "Go → Kotlin", "What is passed": "addresses, MTU, routes, DNS, list of apps" }
    },
    {
      node: "platform.opentun",
      title: "Kotlin creates the tunnel",
      text: [
        "Kotlin copies the parameters into VpnService.Builder: addresses, MTU, and with auto_route enabled also DNS, routes and the list of apps. Then it calls establish(). The system creates the interface and returns a file descriptor. Kotlin gives the core its number, and the core makes its own copy."
      ],
      src: ["kt:BoxVpnService.kt#openTun", "core:experimental/libbox/service.go#OpenInterface"],
      set: { "Language": "Kotlin → Go", "What is passed": "file descriptor" }
    },
    {
      node: "world.tunif",
      title: "The interface appears",
      text: [
        "A TUN interface has appeared in the system, and the routing table now leads into it. The VPN icon appears in the status bar. Apps noticed nothing, but their next packets will go to the core."
      ],
      set: { "Language": "—", "What is passed": "—", "Tunnel state": "interface created" }
    },
    {
      node: "stack.device",
      title: "The stack starts reading",
      text: [
        "The core's network stack receives the descriptor. At the last start stage, when all components are up, it starts the packet read loop. From this moment everything shown in the other scenarios works."
      ],
      src: ["tun:stack_go.go", "core:protocol/tun/inbound.go#NewStack"],
      set: { "Language": "Go" }
    },
    {
      node: "platform.service",
      title: "The service announces 'started'",
      text: [
        "The core start call returned without an error. The service announces the 'started' state and sends it to the UI process as a system broadcast message. This state comes from the service, not from the core."
      ],
      src: ["kt:BoxService.kt#setStatus"],
      set: { "Language": "Kotlin", "Process": "service process → UI process", "What is passed": "tunnel state", "Tunnel state": "started" }
    },
    {
      node: "platform.cc",
      title: "Command clients",
      text: [
        "Then the service connects its own small client to the command server. If the UI is connected, Kotlin also opens the screen's clients. Through them the core sends speed and memory, and, when the screen asks, groups and connections. Kotlin forwards this data to the UI process as frames, and from there it reaches Dart as event streams."
      ],
      src: ["kt:ScreenCoreSession.kt#ScreenCoreSession", "kt:BoxCommandClient.kt#BoxCommandClient", "kt:ServiceCommandClient.kt#ServiceCommandClient", "dart:vpn/cc_channel.dart"],
      set: { "Language": "Go → Kotlin → Dart", "What is passed": "speed, groups, connections" }
    },
    {
      node: "platform.dart",
      title: "The screen shows a started tunnel",
      text: [
        "Dart receives the 'started' state from the service and redraws the screen. From the tap on the button the request passed through three languages and two processes and came back."
      ],
      set: { "Language": "Dart", "Process": "UI process", "What is passed": "—" }
    }
  ]
});
