// Zones outside the core process: the device around it and the Android app.
// zone: "outside" (not our code), "platform" (the app: Dart and Kotlin).
// Nodes of the app carry lang: "Dart" | "Kotlin" | "Go".
// Source kinds here: kt: (Kotlin of the app), dart: (Dart of the app), see data/meta.js.
(function () {
  ARCHMAP.layers.push(
    {
      id: "world",
      zone: "outside",
      zoneTitle: "Device · not our code",
      hero: "App",
      title: "Device",
      lead: "What surrounds the core: apps and the networking part of the OS.",
      nodes: [
        {
          id: "world.app", title: "App",
          brief: "A browser, a messenger, a game: any program that needs the network.",
          what: [
            "The app knows nothing about the core. It opens an ordinary socket and asks the OS to connect it to an address. Everything else on this map happens without its involvement."
          ]
        },
        {
          id: "world.resolver", title: "OS resolver",
          brief: "The system service through which apps look up addresses by name.",
          what: [
            "Before connecting, the app asks the OS for the address of a domain. The OS sends a DNS query to the server from the network settings. When TUN is running, that server is an address inside the tunnel, and the query reaches the core as an ordinary packet."
          ]
        },
        {
          id: "world.routes", title: "Routing table",
          brief: "An OS rule: which packet goes to which interface.",
          what: [
            "When the tunnel is up, the routing table has an entry: all traffic or selected networks go to the TUN interface. This is how app packets reach the core.",
            "The core's own sockets must bypass this entry, otherwise the core would send traffic to itself. The 'Dialer and network' layer shows how this is done."
          ]
        },
        {
          id: "world.tunif", title: "TUN interface",
          brief: "A virtual network card. The OS is on one side, the core is on the other.",
          what: [
            "To the OS this is an ordinary network interface with an address. But there is no wire behind it: the core process reads everything the OS sends into it, and the OS accepts everything the core writes into it as if it came from the network.",
            "On Android the interface is created not by the core but by the system, at the app's request. The core receives an already open file descriptor."
          ]
        }
      ]
    },
    {
      id: "platform",
      zone: "platform",
      zoneTitle: "The L×Box app · Dart and Kotlin",
      title: "Platform: Android",
      lead: "How the core is built into the L×Box app. Dart draws the screen and builds the config, Kotlin runs the VPN service, the Go core is linked in as a library.",
      nodes: [
        {
          id: "platform.dart", title: "Screen and config build", lang: "Dart",
          brief: "Flutter: the app's interface and the generator of the core config.",
          what: [
            "Everything the user sees and configures is written in Dart. From settings, subscriptions and rules Dart builds a JSON config, the same one the core reads. The core knows nothing about the app's settings: it receives a finished config.",
            "The app is currently built with a core of the 1.14 line. On 1.15 the boundary is built the same way; two platform methods for auto_redirect are added."
          ],
          iface: "buildConfig() → JSON",
          src: ["dart:services/builder/build_config.dart#buildConfig"]
        },
        {
          id: "platform.channel", title: "Dart ↔ Kotlin channel", lang: "Dart",
          brief: "Calls by name: startVPN, saveConfig, and replies as event streams.",
          what: [
            "Dart cannot call Kotlin directly. Flutter provides a channel: Dart sends a method name and arguments, Kotlin replies. Event streams go the other way: tunnel state, the list of groups, connections.",
            "On the Dart side this is a thin client with typed methods. On the Kotlin side it is a plugin that dispatches calls by name."
          ],
          iface: "MethodChannel, EventChannel",
          src: ["dart:vpn/box_vpn_client.dart#startVPN", "kt:VpnPlugin.kt#startVpn", "dart:vpn/cc_channel.dart"]
        },
        {
          id: "platform.procs", title: "Two processes", lang: "Kotlin",
          brief: "The UI lives in one process, the VPN service with the core in another.",
          what: [
            "The app is split into a UI process and a service process. The core runs in the service process. If the system unloads the UI, the tunnel keeps working.",
            "Calls from the UI process are lined up in a single queue so that the order of Dart commands is preserved, and go to the service process through a system inter-process call (Binder, via ContentProvider). Data comes back as frames over a pipe, and tunnel state comes back as a broadcast message."
          ],
          iface: ":ui → BgClient → :bg",
          src: ["kt:BgClient.kt#BgClient", "kt:BgControlProvider.kt#BgControlProvider"]
        },
        {
          id: "platform.service", title: "VPN service", lang: "Kotlin",
          brief: "The Android system service inside which the core lives.",
          what: [
            "Android lets only an app with a VpnService intercept traffic. The service keeps a notification in the notification shade, reacts when the permission is revoked, and owns the core instance.",
            "Starting the core takes three library calls: create the command server, start it, pass the config as a string together with a few small overrides."
          ],
          iface: "BoxVpnService : VpnService; BoxService.startSingbox",
          src: ["kt:BoxVpnService.kt#BoxVpnService", "kt:BoxService.kt#startSingbox"]
        },
        {
          id: "platform.libbox", title: "libbox", lang: "Go",
          brief: "The core built as a library for Android. The boundary between Kotlin and Go.",
          what: [
            "gomobile turns a Go package into an AAR library with Java classes. Kotlin calls them as ordinary objects. Only simple types cross this boundary: numbers, strings, wrapper objects.",
            "The boundary has three main points: the command server, the platform interface, and the command client through which the app reads the core's state. The command server accepts 'start with this config' from the app. The platform interface is a list of questions the core asks the app: open the tunnel, protect a socket, whose connection is this."
          ],
          iface: "libbox.CommandServer, libbox.PlatformInterface",
          src: ["core:experimental/libbox/command_server.go#StartOrReloadService", "core:experimental/libbox/platform.go#PlatformInterface"]
        },
        {
          id: "platform.opentun", title: "openTun", lang: "Kotlin",
          brief: "The core asks to open the tunnel. Kotlin creates the interface and hands over the descriptor.",
          what: [
            "On Android only VpnService can create a TUN interface. So the TUN inbound does not open the device itself. It calls the app and passes the parameters from the config: addresses, MTU, routes, DNS, the list of apps.",
            "Kotlin copies them into VpnService.Builder and calls establish(). The system creates the interface and returns a file descriptor, which the core's network stack works with from then on."
          ],
          iface: "PlatformInterface.OpenTun(options) → fd",
          src: ["kt:BoxVpnService.kt#openTun", "core:experimental/libbox/service.go#OpenInterface", "core:protocol/tun/inbound.go#platformInterface"]
        },
        {
          id: "platform.protect", title: "protect", lang: "Kotlin",
          brief: "Take a core socket out from under the core's own tunnel.",
          what: [
            "When auto_detect_interface is enabled in the config (in L×Box it is by default), every socket that the core opens outward without its own interface binding is passed to Kotlin at creation. There VpnService.protect(fd) is called: the system marks the socket, and its packets bypass TUN and go straight to the network.",
            "Without this call the core's connection to its server would go back into the tunnel."
          ],
          iface: "PlatformInterface.AutoDetectInterfaceControl(fd)",
          src: ["kt:BoxVpnService.kt#autoDetectInterfaceControl", "core:experimental/libbox/service.go#AutoDetectInterfaceControl", "core:common/dialer/default.go#ProtectFunc"]
        },
        {
          id: "platform.owner", title: "Whose connection", lang: "Kotlin",
          brief: "Given addresses and ports, the system names the owning app.",
          what: [
            "So that rules can tell apps apart, the router asks who opened the connection. On Android 10 and later only the system knows the answer: Kotlin calls getConnectionOwnerUid and finds the app's packages by the user ID. On older versions the core itself looks up the owner through /proc.",
            "The call is made for every connection, so system errors here must not crash the core: on any failure Kotlin answers 'owner unknown'."
          ],
          iface: "PlatformInterface.FindConnectionOwner",
          src: ["kt:PlatformInterfaceWrapper.kt#findConnectionOwner", "core:experimental/libbox/service.go#FindConnectionOwner", "core:route/process_cache.go#searchProcessInfo"]
        },
        {
          id: "platform.netmon", title: "Network monitor", lang: "Kotlin",
          brief: "Tells the core that Wi-Fi has changed to the mobile network.",
          what: [
            "The core does not subscribe to Android events itself. Kotlin watches the default network through ConnectivityManager and, on a change, calls the listener that the core passed at start. From there the core's network manager takes over."
          ],
          iface: "PlatformInterface.StartDefaultInterfaceMonitor",
          src: ["kt:DefaultNetworkMonitor.kt#DefaultNetworkMonitor", "kt:DefaultNetworkListener.kt"]
        },
        {
          id: "platform.cc", title: "Command client", lang: "Kotlin",
          brief: "Subscriptions to the core's state: status, groups, connections, DNS.",
          what: [
            "The screen needs live data from the core. Kotlin opens clients with subscriptions to the command server, receives updates and forwards them to Dart as event stream frames.",
            "Our observability methods (tunnel state, node checks, chains) go through the same command client, but as one-off requests: Dart asks, the core answers."
          ],
          iface: "libbox.CommandClient",
          src: ["kt:BoxCommandClient.kt#BoxCommandClient", "core:experimental/libbox/command_client.go#NewCommandClient", "core:experimental/libbox/command_client_command_lx.go"],
          lx: "part"
        }
      ]
    }
  );
})();
