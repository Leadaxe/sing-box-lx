// Scenario: one TCP connection from an app through TUN to a proxy group.
// Step fields: node (id on the map), title, text (paragraphs), src,
// set (passport fields that change on this step), lx,
// wire (what is on the wire now, outer header first: [label, text] pairs;
// a step without wire keeps the previous picture).
ARCHMAP.scenarios.push({
  id: "tcp-tun",
  title: "TCP through TUN",
  lead: "A browser opens https://example.com. The core works through TUN, and a rule sends the domain to a group of proxy nodes.",
  config: [
    "inbounds: tun-in = tun, default stack",
    "route.auto_detect_interface: true",
    "route.rules:",
    "  0: { action: sniff }",
    "  1: { protocol: dns, action: hijack-dns }",
    "  2: { domain_suffix: example.com, outbound: proxy }",
    "route.final: direct",
    "outbounds: proxy = urltest [node-a, node-b]"
  ],
  fields: ["Inbound", "Source", "Destination", "Process", "Protocol", "Domain", "Rule", "Outbound", "Node"],
  steps: [
    {
      node: "world.app",
      title: "The browser opens a connection",
      text: [
        "The browser has already learned the address of example.com and asks the OS to connect it to 93.184.215.14, port 443. The OS builds the first packet of the TCP handshake, a SYN."
      ],
      wire: [["IP", "172.19.0.1 → 93.184.215.14"], ["TCP", "SYN :51234 → :443"]]
    },
    {
      node: "world.routes",
      title: "The OS sends the packet to TUN",
      text: [
        "By the routing table the packet goes not to Wi-Fi but to the TUN interface. For the OS this is a regular send to the network."
      ]
    },
    {
      node: "stack.device",
      title: "The core reads the packet",
      text: [
        "The core reads the packet from the interface. At this step it has only an IP packet. It knows neither the domain nor the app yet."
      ],
      src: ["tun:tun.go#Tun"]
    },
    {
      node: "stack.dispatcher",
      title: "A new flow",
      text: [
        "The stack parses the header and looks the flow up in the table. It is not there: this is the first packet. The stack holds the packet and asks the TUN inbound for a verdict."
      ],
      src: ["tun:flow_dispatch.go#judge"]
    },
    {
      node: "route.prematch",
      title: "The verdict on the first packet",
      text: [
        "The TUN inbound passes the question to the router. The router goes through the rules with what the packet contains. The very first rule is sniff, and TCP sniffing needs connection data, which a SYN does not have. The router answers “continue”.",
        "If the first matching rule were reject or a rule to a tunnel that accepts packets, the flow would be decided right here, without assembling a connection. The core remembers a refusal by a rule and can show it in the connection stream.",
        "If the config has lx.fast_fail, the router also checks here whether the chosen outbound can carry this flow at all: for example, whether it has an address of this IP version. If not, the browser gets a refusal at once and does not wait for a timeout. In this scenario the sniff rule comes first, so the check needs the tcp_lookahead option in it: with it the router looks at the rules below."
      ],
      src: ["core:protocol/tun/inbound.go#judgeFlowLx", "core:route/route.go#PreMatch", "core:route/refusal_lx.go#preMatchRefusedLx", "core:route/fast_fail_lx.go#fastFailEnterLx"],
      lx: "part"
    },
    {
      node: "stack.verdict",
      title: "Accept: assemble a connection",
      text: [
        "The answer “continue” turns into the Accept verdict. The stack writes the flow to the table, and the following packets of this flow no longer wait for a verdict."
      ],
      src: ["core:adapter/router.go#JudgeFlow", "tun:flow_dispatch.go#installAccept"]
    },
    {
      node: "stack.terminate",
      title: "The stack answers for the server",
      text: [
        "The core's own TCP stack completes the handshake with the browser: it replies with SYN-ACK and receives the ACK. The browser considers itself connected to the server and sends the first data, a TLS ClientHello.",
        "From here on the core works with a byte stream, not with packets."
      ],
      src: ["tun:stack_go_tcp_input.go#handleTCPSyn", "tun:stack_go_tcp_input.go#establishConn"],
      wire: [["byte stream", "browser ⇄ core"], ["TLS", "ClientHello · SNI example.com"]]
    },
    {
      node: "inbound.tun",
      title: "The inbound creates the metadata",
      text: [
        "The stack hands the finished connection to the TUN inbound. The inbound creates the metadata: it records its own name, the source address and the destination address. Then it calls the router."
      ],
      src: ["core:protocol/tun/inbound.go#NewConnectionEx"],
      set: { "Inbound": "tun-in (tun)", "Source": "172.19.0.1:51234", "Destination": "93.184.215.14:443" }
    },
    {
      node: "route.prepare",
      title: "The router completes the metadata",
      text: [
        "Before the rules the router finds out which process opened the connection and checks the destination address. The address is real, not fakeip, so the domain stays unknown. The same preparation already ran for the verdict on the first packet: the metadata was temporary then, and now it is filled in for the connection."
      ],
      src: ["core:route/route.go#prepareMatchMetadata"]
    },
    {
      node: "platform.owner",
      title: "Android: whose connection this is",
      text: [
        "On Android 10 and later the core cannot find the owner by itself. The call goes through libbox to Kotlin, which asks the system and returns the app's package name. The core asked this at the verdict on the first packet, so now it takes the answer from its cache."
      ],
      src: ["kt:PlatformInterfaceWrapper.kt#findConnectionOwner", "core:route/process_cache.go#searchProcessInfo", "core:route/process_cache.go#findProcessInfoCached"],
      set: { "Process": "com.android.chrome" }
    },
    {
      node: "route.rules",
      title: "Rule 0: sniff",
      text: [
        "The rule has no conditions, so it matches any connection. The action is sniff. It is non-final, so rule matching does not stop on it."
      ],
      src: ["core:route/route.go#matchRule"]
    },
    {
      node: "sniff.stream",
      title: "The sniffer reads the ClientHello",
      text: [
        "The router reads the first bytes the browser sent. This is a TLS ClientHello, and it carries the server name in plain text. The sniffer writes the protocol and the domain into the metadata.",
        "The bytes that were read are kept in a buffer. They still have to be sent to the server."
      ],
      src: ["core:common/sniff/sniff.go#PeekStream", "core:route/route.go#actionSniff"],
      set: { "Protocol": "tls", "Domain": "example.com" }
    },
    {
      node: "route.rules",
      title: "Rule 2: the domain matched",
      text: [
        "Rule matching continues. Rule 1 expects the dns protocol and does not match. Rule 2 compares the domain, which is now in the metadata, and matches. The route action is final: matching stops.",
        "The core increments the hit counter of this rule."
      ],
      src: ["core:route/route.go#matchRule", "core:route/rule_hits_lx.go#countRuleHit"],
      set: { "Rule": "2: domain_suffix=example.com → route(proxy)" },
      lx: "part"
    },
    {
      node: "route.resolve",
      title: "The outbound is a group",
      text: [
        "The proxy outbound is a urltest group. Upstream would ask it for the current node and hand the connection to that node. Here the resolution stops at the group: it selects the node itself when it opens the connection."
      ],
      src: ["core:route/group_resolve_lx.go#resolveOutboundLx"],
      set: { "Outbound": "proxy (urltest)" },
      lx: true
    },
    {
      node: "route.trackers",
      title: "The connection is tracked",
      text: [
        "The trackers wrap the connection: from this point it is visible in the connection list on the app's screen and its traffic is counted. The router attaches the connection to the group, so that the group can close it when the node changes."
      ],
      src: ["core:common/trafficcontrol/tracker.go#RoutedConnection", "core:route/route.go#registerInterrupt"]
    },
    {
      node: "conn.manager",
      title: "The manager asks to open a connection",
      text: [
        "The router has finished its work. The connection manager calls one method on the outbound: open a TCP connection to the address from the metadata."
      ],
      src: ["core:route/conn.go#NewConnection"]
    },
    {
      node: "group.pick",
      title: "The group selects a node",
      text: [
        "The group selects a node for this connection according to its mode and passes the call to it. If the node does not open the connection, the group makes a second attempt on another one."
      ],
      src: ["core:protocol/group/urltest.go#DialContext"],
      set: { "Node": "node-a (vless)" },
      lx: true
    },
    {
      node: "outbound.proxy",
      title: "The node connects to its server",
      text: [
        "The vless outbound does not go to example.com. First it needs a connection to its own server, and it asks its dialer for one."
      ],
      src: ["core:protocol/vless/outbound.go#DialContext"]
    },
    {
      node: "dialer.default",
      title: "An OS socket",
      text: [
        "The dialer creates an OS socket. Its packets must not get back into TUN, otherwise a loop forms. The config has auto_detect_interface enabled, so the socket is taken out from under the tunnel."
      ],
      src: ["core:common/dialer/default.go#DialContext"]
    },
    {
      node: "platform.protect",
      title: "Android: protect",
      text: [
        "On Android the system does this. The core passes the socket descriptor to Kotlin, which calls VpnService.protect. From this point the socket's packets go past the tunnel."
      ],
      src: ["kt:BoxVpnService.kt#autoDetectInterfaceControl", "core:common/dialer/default.go#ProtectFunc"]
    },
    {
      node: "net.iface",
      title: "Packets leave for the network",
      text: [
        "The socket connects to the node's server over Wi-Fi or the mobile network. These are the first packets that have left the device."
      ],
      wire: [["IP", "device → node-a server"], ["TCP", "SYN → :443"]]
    },
    {
      node: "transport.tls",
      title: "TLS and transport to the server",
      text: [
        "On top of the socket the node completes a TLS handshake with its server and, if a transport is configured, packs the stream into it."
      ],
      src: ["core:common/tls/client.go"],
      wire: [["IP", "device → node-a server"], ["TCP", ":443"], ["TLS", "to the node-a server"]]
    },
    {
      node: "net.proxy",
      title: "The protocol handshake",
      text: [
        "The node prepares a vless header with the destination address from the metadata: 93.184.215.14, port 443. Sniffing gave the domain to the rules but did not change the destination. The header goes out together with the first data, not separately. The manager gets a connection that behaves like a direct connection to the site."
      ],
      src: ["core:protocol/vless/outbound.go#DialContext"],
      wire: [["IP", "device → node-a server"], ["TCP", ":443"], ["TLS", "to the node-a server"], ["VLESS", "→ 93.184.215.14:443"]]
    },
    {
      node: "conn.copy",
      title: "Relay",
      text: [
        "The manager tells the inbound that the connection is open and starts the two copy loops. The vless header and the ClientHello from the sniffer's buffer go to the server first, followed by everything the browser sends next.",
        "We added a limit to the copying: if one side has finished and not a byte passes for 2 minutes, the core closes the connection."
      ],
      src: ["core:route/conn.go#kickWriteHandshake", "core:route/conn.go#connectionCopy", "core:route/conn_halfclose_idle_lx.go#lxHalfCloseIdleTimeout"],
      wire: [["IP", "device → node-a server"], ["TCP", ":443"], ["TLS", "to the node-a server"], ["VLESS", "→ 93.184.215.14:443"], ["TLS", "ClientHello · SNI example.com"]],
      lx: "part"
    },
    {
      node: "net.site",
      title: "The site answers",
      text: [
        "The node's server connects to 93.184.215.14, forwards the ClientHello there and returns the reply. The browser completes its own TLS handshake with the site through the whole chain. The core does not look into the content: after sniffing it only moves bytes.",
        "What happens when the connection closes is shown in the “Life of a connection” scenario."
      ],
      wire: [["node-a server → site", "93.184.215.14:443"], ["TLS", "browser ⇄ example.com"]]
    }
  ]
});
