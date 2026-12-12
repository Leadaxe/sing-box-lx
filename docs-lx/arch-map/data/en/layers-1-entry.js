// Layers 0-3: frame, inbound, TUN stack, sniffing.
// Node fields: id, title, lx (true = ours, "part" = upstream with our inserts),
// brief (one line on the chip tooltip and lists), what (paragraphs), iface,
// src (refs like core:path#Symbol or tun:path#Symbol, see tools/refs.py), inside (ordered inner steps).
ARCHMAP.layers.push(
  {
    id: "frame",
    zoneTitle: "sing-box-lx core · Go",
    title: "Framework",
    lead: "How a config becomes a running core instance.",
    nodes: [
      {
        id: "frame.box", title: "Box",
        brief: "The core instance: creates all components from the config and starts them.",
        what: [
          "Box reads the parsed config and creates the managers: inbounds, outbounds, endpoints, DNS transports, services. Then it creates the router and the connection manager and ties everything together through a shared context.",
          "Box itself does not handle traffic. Its job is to build the components, start them in the right order and close them in reverse order."
        ],
        iface: "box.New(options) → *Box; Start(), Close()",
        src: ["core:box.go#New", "core:box.go#preStart"]
      },
      {
        id: "frame.lifecycle", title: "Start stages",
        brief: "Four stages: Initialize → Start → PostStart → Started.",
        what: [
          "Every component implements one method, Start(stage, scope). Box calls it four times, once per stage. This lets components that depend on each other come up in parts: first all of them initialize, then outbounds and DNS start, then endpoints and inbounds.",
          "A component registers its own closing: scope.Add(close). On stop, the scope calls what was registered in reverse order."
        ],
        iface: "adapter.Lifecycle: Start(stage StartStage, scope *Scope) error",
        src: ["core:adapter/lifecycle.go#Lifecycle", "core:box.go#startComponents"],
        inside: [
          { t: "Initialize", d: "All components in turn: network, DNS, connection manager, router, outbounds, endpoints, inbounds, services.", src: "core:box.go#preStart" },
          { t: "Start, first half", d: "Outbounds, DNS transports, network, router. After it the core can already open connections to the outside.", src: "core:box.go#preStart" },
          { t: "Start, second half", d: "Endpoints, inbounds, services. From this moment the core accepts traffic.", src: "core:box.go#start" },
          { t: "PostStart and Started", d: "Actions that need neighbors that are already running.", src: "core:box.go#start" }
        ]
      },
      {
        id: "frame.registry", title: "Protocol registries", lx: "part",
        brief: "A type from the config ('vless', 'tun') → a component constructor.",
        what: [
          "Every protocol registers its constructor in a registry. A manager takes the type field from the config, finds the constructor and creates the component. The core never lists protocols in conditions. It uses only the registry.",
          "Protocols behind a build tag are wired in by a pair of files: the real one and a stub. Our additions work the same way: chains, XHTTP, TrustTunnel."
        ],
        iface: "inbound.Registry, outbound.Registry, endpoint.Registry",
        src: ["core:include/registry.go#OutboundRegistry", "core:include/lx_chain.go", "core:include/trusttunnel.go"]
      },
      {
        id: "frame.lxd", title: "The lxd daemon", lx: true,
        brief: "The process that hosts the core: holds the instance, applies the config, answers clients.",
        what: [
          "The sing-box lxd command starts a long-lived process with the core running inside it. The control port belongs to the daemon, not to the instance: on a new config the daemon replaces the instance, and clients keep their connections. One port serves two interfaces: gRPC for observation and REST for control (apply a config, roll back, start, stop)."
        ],
        iface: "sing-box lxd",
        src: ["core:lxd/daemon.go", "core:lxd/apply.go"]
      },
      {
        id: "frame.command", title: "Observability API", lx: true,
        brief: "gRPC methods a client uses to look inside the core.",
        what: [
          "Additions to the client API: the state of groups and endpoints, the list of connections, node checks. They add nothing to the config: the methods appear in a build with the with_lx_command tag, and the client calls them."
        ],
        iface: "daemon.StartedService (gRPC)",
        src: ["core:daemon/started_service.go", "core:daemon/started_service_command_lx.go"]
      }
    ]
  },
  {
    id: "inbound",
    title: "Inbound",
    lead: "Where traffic enters the core.",
    nodes: [
      {
        id: "inbound.tun", title: "TUN",
        brief: "A virtual network interface: the core receives all traffic of the device as IP packets.",
        what: [
          "The OS routes application packets into the TUN interface, and the core reads them from there. Applications do not know about it. They need no proxy settings.",
          "Packets are not connections yet. The network stack (the next layer) turns them into connections. The TUN inbound answers two questions for the stack: what to do with a new flow and where to hand a finished connection."
        ],
        iface: "tun.Handler: JudgeFlow, NewConnectionEx, NewPacketConnectionEx, NewDNSPacket",
        src: ["core:protocol/tun/inbound.go#NewInbound", "core:protocol/tun/inbound.go#JudgeFlow", "core:protocol/tun/inbound.go#NewConnectionEx"]
      },
      {
        id: "inbound.local", title: "Local proxies",
        brief: "mixed, socks, http: the application itself connects to the core as to a proxy.",
        what: [
          "The core listens on a port. The application connects and names the destination address over the SOCKS or HTTP CONNECT protocol. No network stack is needed here: the connection is already there, and the destination address is known from the request."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/mixed/inbound.go", "core:protocol/socks/inbound.go", "core:protocol/http/inbound.go"]
      },
      {
        id: "inbound.redirect", title: "redirect and tproxy",
        brief: "Interception by the Linux firewall, without TUN.",
        what: [
          "Firewall rules redirect other programs' connections to a port of the core. The core learns the original destination address from the OS."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/redirect/redirect.go", "core:protocol/redirect/tproxy.go"]
      },
      {
        id: "inbound.server", title: "Server protocols", lx: "part",
        brief: "vless, trojan, vmess, shadowsocks and others: the core in the server role.",
        what: [
          "The same proxy protocols, but from the server side: the core accepts the client's encrypted connection, strips the protocol and gets the destination address.",
          "The project builds a client, so we add a server side only where a feature is incomplete without it. Today that is the trusttunnel inbound."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/vless/inbound.go", "core:protocol/trusttunnel/inbound.go"]
      },
      {
        id: "inbound.endpoint", title: "Endpoint as an inbound",
        brief: "Traffic that arrives from a tunnel, sent by another peer of the network.",
        what: [
          "An endpoint (WireGuard, Tailscale and others) works in both directions. The tunnel has its own network stack inside, and for that stack the endpoint plays the same role as the TUN inbound plays for the device stack: it gives the verdict on a new flow and accepts finished connections.",
          "A packet from a peer to the tunnel's own address takes one of two paths. If the core has a TUN inbound, the packet is forwarded straight into the TUN interface, and the local application sees the real address of the peer. If there is no TUN inbound, the endpoint assembles a connection, replaces the destination address with 127.0.0.1 and hands it to the router.",
          "Packets to other addresses go through the router rules, as with an ordinary inbound."
        ],
        iface: "adapter.Endpoint; tun.Handler for the tunnel stack",
        src: ["core:protocol/wireguard/endpoint.go#JudgeFlow", "core:adapter/host.go#JudgeHostFlow", "core:protocol/wireguard/endpoint.go#NewConnectionEx", "core:protocol/tailscale/endpoint.go"]
      },
      {
        id: "inbound.context", title: "InboundContext",
        brief: "The connection metadata: everything the core has learned about the connection.",
        what: [
          "A structure that the inbound creates for every connection and passes on. At first it holds only the inbound, the source address and the destination address. More is added along the way: sniffing writes in the protocol and the domain, the router writes in the process, the rule and the selected outbound.",
          "Routing rules are matched against this structure. To understand why a connection went where it went, look at what the metadata held at the moment the rules were walked."
        ],
        iface: "adapter.InboundContext",
        src: ["core:adapter/inbound.go#InboundContext"]
      }
    ]
  },
  {
    id: "stack",
    hero: "TUN stack",
    title: "TUN network stack",
    lead: "Turns IP packets into connections, or forwards them as packets with address rewriting.",
    nodes: [
      {
        id: "stack.device", title: "TUN device",
        brief: "Reading and writing raw IP packets.",
        what: [
          "A wrapper over the OS interface. It hands the packets it reads to the stack and writes replies into the interface. The addresses and routes of the interface are also configured here."
        ],
        iface: "tun.Tun",
        src: ["tun:tun.go#Tun"]
      },
      {
        id: "stack.dispatcher", title: "Flow table",
        brief: "For every packet: a known flow or a new one?",
        what: [
          "A flow is a pair of addresses and ports plus the protocol. The stack parses the packet header and looks the flow up in the table. If the flow is known, the packet goes straight along the path already decided.",
          "If there is no such flow, the stack holds the packet and asks the inbound for a verdict. Packets of the same flow that arrive in the meantime wait together with the first one."
        ],
        iface: "tun.ForwardDispatcher, tun.ForwardStage",
        src: ["tun:flow_dispatch.go#ForwardDispatcher", "tun:flow_dispatch.go#judge", "tun:flow_dispatch.go#hold"]
      },
      {
        id: "stack.verdict", title: "Verdict",
        brief: "Six outcomes for a new flow.",
        what: [
          "The router gives the verdict on the first packet (the 'Verdict on the first packet' node in the routing layer), and the stack carries it out."
        ],
        iface: "tun.FlowVerdict{Action, Port, Destination}",
        src: ["tun:flow.go#FlowVerdict", "core:adapter/router.go#JudgeFlow"],
        inside: [
          { t: "Accept", d: "Terminate the flow in the stack: assemble a connection from the packets and hand it to the router. The usual path for proxy outbounds.", src: "tun:flow.go#ActionAccept" },
          { t: "Flow", d: "Do not assemble a connection. Forward the packets into the tunnel as they are, with address rewriting. Possible when the outbound can accept IP packets.", src: "tun:flow.go#ActionFlow" },
          { t: "Bypass", d: "Let the flow pass around the core.", src: "tun:flow.go#ActionBypass" },
          { t: "Reject and Drop", d: "Reject with a reply to the sender, or drop silently.", src: "tun:flow.go#ActionReject" },
          { t: "HijackDNS", d: "This is a DNS query: the core answers it itself.", src: "tun:flow.go#ActionHijackDNS" }
        ]
      },
      {
        id: "stack.terminate", title: "TCP and UDP termination",
        brief: "The core's own TCP/IP stack: packets become a net.Conn.",
        what: [
          "For the Accept verdict the stack itself answers the application's TCP handshake, as the remote server would. From then on the core works with an ordinary byte stream and knows nothing about packets.",
          "In the 1.15 line this is a stack written in sing-tun. gVisor is removed from the build: the core silently replaces the gvisor and mixed values in the config with its own stack."
        ],
        iface: "N.TCPConnectionHandlerEx, N.UDPConnectionHandlerEx",
        src: ["tun:stack_go.go", "tun:stack_go_tcp_input.go", "core:protocol/tun/inbound.go#WithGVisor"]
      },
      {
        id: "stack.nat", title: "Internal NAT",
        brief: "Address rewriting in the packets of a flow that is forwarded into a tunnel.",
        what: [
          "It works for the Flow verdict. The tunnel has its own address, and the remote side expects packets from exactly that address. So in every packet of the flow the stack replaces the source address with the tunnel address and gives the flow a free port number. If the routing rule set a different destination address or port (override_address, override_port), the destination changes too. This is DNAT.",
          "A mirror rule for return packets is prepared in advance: the destination goes back to the application's address, and the source goes back to the address the application contacted. Checksums are updated by the difference, without recomputing the whole packet."
        ],
        iface: "portNAT, rewriteRule",
        src: ["tun:flow_dispatch.go#createFlow", "tun:flow_nat.go#portNAT", "tun:flow_rewrite.go#applyRewrite"],
        inside: [
          { t: "Tunnel address", d: "The stack asks the port for its IPv4 and IPv6 addresses and takes the one that fits the IP version of the packet.", src: "tun:flow_dispatch.go#createFlow" },
          { t: "New destination", d: "If the verdict carries a Destination, the server address and port are taken from it. Otherwise they stay as in the packet.", src: "tun:flow_dispatch.go#createFlow" },
          { t: "Port reservation", d: "A port number on the tunnel address is reserved for the 'source, server' pair: the application's port is tried first, and another one is taken only if it is busy. If no port is free, the flow is not created.", src: "tun:flow_nat.go#reserve" },
          { t: "Forward rule", d: "Source → the tunnel address and the reserved port number. Destination → the new one, if it was changed.", src: "tun:flow_rewrite.go#rewriteRule" },
          { t: "Reverse rule", d: "Destination → the application's address and port. Source → the original destination, if it was changed.", src: "tun:flow_rewrite.go#applyRewrite" },
          { t: "Segment size", d: "In TCP handshake packets the stack lowers the MSS to what fits into the tunnel MTU.", src: "tun:flow_rewrite.go#clampTCPMSS" },
          { t: "Exception: host port", d: "When packets go from a tunnel into the TUN interface of the device, the source address does not change: the application on the device sees the real address of the sender.", src: "tun:flow_nat.go#routed" }
        ]
      },
      {
        id: "stack.port", title: "Port",
        brief: "A tunnel that accepts IP packets directly.",
        what: [
          "The interface through which the stack talks to a tunnel at the packet level: learn the addresses and the MTU, send packets, subscribe to return packets. Endpoints and the direct outbound implement it."
        ],
        iface: "tun.Port: PortAddresses, PortMTU, WritePackets, AttachReturn",
        src: ["tun:flow.go#Port", "core:adapter/outbound.go#FlowOutbound"]
      },
      {
        id: "stack.system", title: "The system stack",
        brief: "A different mode: the OS itself terminates TCP.",
        what: [
          "With stack: system the core does not terminate TCP in its own code. It uses address rewriting to turn the connection onto a local listening socket. The flow table and the verdicts work the same way as in the core's own stack."
        ],
        iface: "tun.Stack",
        src: ["tun:stack_system.go", "tun:stack_system_nat.go"]
      },
      {
        id: "stack.selfheal", title: "Accept self-healing", lx: true,
        brief: "Our patch to the system stack: accepting connections survives resource exhaustion.",
        what: [
          "When the OS runs out of resources, accepting a new connection returns an error, although the listening socket itself stays usable. The patch tells such errors from a real failure and keeps accepting connections."
        ],
        iface: "sing-tun-lx",
        src: ["tun:stack_system_selfheal_nonwindows.go"]
      }
    ]
  },
  {
    id: "sniff",
    title: "Sniffing",
    lead: "Reading the first bytes of a connection to learn the protocol and the domain.",
    nodes: [
      {
        id: "sniff.stream", title: "Stream sniffers",
        brief: "TLS, HTTP, DNS, BitTorrent, SSH, RDP: by the first bytes of TCP.",
        what: [
          "The metadata of a connection from TUN holds only the destination IP address. Rules, however, are usually written by domain. A sniffer reads the first bytes the client sent and extracts the name from them: for TLS it is the SNI from the ClientHello, for HTTP it is the Host header.",
          "The bytes that were read are not lost: they are kept in a buffer and go to the server first once the connection is opened. Sniffing is started by the sniff action in the routing rules."
        ],
        iface: "sniff.StreamSniffer; sniff.PeekStream",
        src: ["core:common/sniff/sniff.go#PeekStream", "core:common/sniff/tls.go", "core:route/route.go#actionSniff"]
      },
      {
        id: "sniff.packet", title: "Packet sniffers",
        brief: "QUIC, STUN, DNS, DTLS, NTP: by the first UDP packet.",
        what: [
          "The same for UDP: the protocol and the domain are determined from the contents of the first packet. For QUIC the sniffer decrypts the initial packet and extracts the SNI from it."
        ],
        iface: "sniff.PacketSniffer; sniff.PeekPacket",
        src: ["core:common/sniff/sniff.go#PeekPacket", "core:common/sniff/quic.go"]
      },
      {
        id: "sniff.lx", title: "VPN and telephony sniffers", lx: true,
        brief: "WireGuard, OpenVPN, IKE, Tailscale, SIP.",
        what: [
          "Upstream recognizes web traffic and torrents. We added VPN and telephony protocols so that rules can send them along a separate path: for example, to keep a third-party VPN out of our own tunnel."
        ],
        iface: "sniff.StreamSniffer, sniff.PacketSniffer",
        src: ["core:common/sniff/wireguard_lx.go", "core:common/sniff/openvpn_lx.go", "core:common/sniff/ike_lx.go", "core:common/sniff/tailscale_lx.go", "core:common/sniff/sip_lx.go"]
      },
      {
        id: "sniff.guard", title: "sniff_guard", lx: true,
        brief: "Protects our own handshake from SNI reading along the path.",
        what: [
          "The reverse problem: not only our core can sniff, the equipment on the path to the server can too. The lx.sniff_guard block wraps a node so that its TLS handshake leaves split into parts and the server name cannot be read from the first packet.",
          "Not every server accepts a split handshake. So the wrapper can retry with the opposite decision, and it remembers which path worked."
        ],
        iface: "lx.sniff_guard",
        src: ["core:adapter/outbound/sniff_guard_lx.go#sniffGuardOutbound", "core:common/tls/sniff_guard_lx.go"]
      }
    ]
  }
);
