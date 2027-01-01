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
          "Every component implements one method, Start(stage, scope). Box calls it four times, once per stage. This lets components that depend on each other come up in parts: first all of them initialize, then what is needed to reach the outside starts (outbounds, endpoints, DNS, the router), and the inbounds and services start last.",
          "A component registers its own closing: scope.Add(close). On stop, the scope calls what was registered in reverse order."
        ],
        iface: "adapter.Lifecycle: Start(stage StartStage, scope *Scope) error",
        src: ["core:adapter/lifecycle.go#Lifecycle", "core:box.go#startComponents"],
        inside: [
          { t: "Initialize", d: "All components in turn: network, DNS, connection manager, router, outbounds, endpoints, certificate providers, inbounds, services.", src: "core:box.go#preStart" },
          { t: "Start, first half", d: "Outbounds and endpoints, then DNS transports, network, connection manager, router. After it the core can already open connections to the outside.", src: "core:box.go#preStart" },
          { t: "Order inside the first half", d: "Outbounds and endpoints start in one list, sorted by dependency: if a node goes through another one (detour), the other one starts first.", src: "core:adapter/outbound/manager.go#sortOutbounds" },
          { t: "Start, second half", d: "Certificate providers, inbounds, services. Inbounds that listen on a port accept connections from this moment.", src: "core:box.go#start" },
          { t: "PostStart and Started", d: "Actions that need neighbors that are already running. TUN belongs here: it opens the interface at Start, but starts its network stack only at PostStart.", src: "core:protocol/tun/inbound.go#Start" }
        ]
      },
      {
        id: "frame.registry", title: "Protocol registries", lx: "part",
        brief: "A type from the config (“vless”, “tun”) → a component constructor.",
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
        src: ["core:lxd/daemon.go#Run", "core:lxd/apply.go#Apply"],
        inside: [
          { t: "Check", d: "A new config is first checked by a separate process. If the check fails, the running instance is not touched.", src: "core:lxd/apply.go#execSelfCheck" },
          { t: "Replacement", d: "The daemon replaces the instance and saves the config as the last good one.", src: "core:lxd/apply.go#Apply" },
          { t: "Return", d: "If the instance does not start on the new config, the daemon brings back the last good one by itself. The same can be requested by a rollback command.", src: "core:lxd/apply.go#Rollback" }
        ]
      },
      {
        id: "frame.command", title: "Observability API", lx: "part",
        brief: "gRPC methods a client uses to read the state of the core.",
        what: [
          "The service itself is from upstream. We added methods to it: the state of groups and endpoints, the rules, the stream of DNS queries, node tests. They add nothing to the config. In a build without the with_lx_command tag these methods answer that they are not implemented.",
          "The connection stream can also show refused connections: a flow ended by a reject rule never becomes a connection, but the core remembers it. The client asks for such entries explicitly. Identical refusals are merged into one entry with a count."
        ],
        iface: "daemon.StartedService (gRPC)",
        src: ["core:daemon/started_service.go", "core:daemon/started_service_command_lx.go", "core:daemon/started_service_command_lx_stub.go", "core:daemon/started_service_refused_lx.go#refusedEventsLx", "core:route/refusal_lx.go#recordRefusalLx"]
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
          "The OS routes app packets into the TUN interface, and the core reads them from there. Apps do not know about it. They need no proxy settings.",
          "Packets are not connections yet. The network stack (the next layer) turns them into connections. The TUN inbound answers two questions for the stack: what to do with a new flow and where to hand a finished connection.",
          "TUN gives the OS its own DNS server address. For queries to that address the inbound does not ask the rules: a UDP query goes straight to the core's DNS, and a TCP one is accepted as a connection already marked as DNS."
        ],
        iface: "tun.Handler: JudgeFlow, NewConnectionEx, NewPacketConnectionEx, NewDNSPacket",
        src: ["core:protocol/tun/inbound.go#NewInbound", "core:protocol/tun/inbound.go#JudgeFlow", "core:protocol/tun/inbound.go#judgeFlowLx", "core:protocol/tun/inbound.go#NewConnectionEx"]
      },
      {
        id: "inbound.autoredirect", title: "TUN auto_redirect",
        brief: "Linux and Android with root: the firewall hands TCP to the core without the TUN stack.",
        what: [
          "An addition to TUN, enabled by the auto_redirect option together with auto_route. On start the core creates firewall rules, and TCP connections reach the core through them, not as packets. The OS itself terminates such TCP, not the core's stack.",
          "On Linux the rules are written through nftables, or through iptables if nftables is not available. On Android it is always iptables, with root rights. When the core runs inside an app, the app can take the creation of the rules on itself."
        ],
        iface: "tun.AutoRedirect",
        src: ["core:protocol/tun/inbound.go#autoRedirectHandler", "tun:redirect_linux.go#initializeBackend", "core:protocol/tun/redirect_platform_linux.go#platformAutoRedirect"],
        inside: [
          { t: "The first packet waits", d: "The firewall holds the first packet of a new flow in a queue, and the core gives a verdict on it. The question is the same as from the TUN stack.", src: "tun:nfqueue_linux.go#judge" },
          { t: "Bypass and refusal", d: "On Bypass the flow goes past the core, inside the OS. On Reject the app gets a TCP reset, on Drop the packet disappears.", src: "tun:nfqueue_linux.go#applyVerdict" },
          { t: "Accept for TCP", d: "The OS redirects the connection to a port the core listens on. The core learns the original destination address from the OS and hands the connection to the TUN inbound.", src: "tun:redirect_server.go#loopIn" },
          { t: "Everything else", d: "UDP and flows with the Flow verdict go into the TUN interface as usual.", src: "tun:nfqueue_linux.go#applyVerdict" },
          { t: "Address lists", d: "If the routes are given by rule sets, the addresses in the firewall are updated on the fly together with the set.", src: "core:protocol/tun/inbound.go#updateRouteAddressSet" }
        ]
      },
      {
        id: "inbound.local", title: "Local proxies",
        brief: "mixed, socks, http: the app itself connects to the core as to a proxy.",
        what: [
          "The core listens on a port. The app connects and names the destination address over the SOCKS or HTTP CONNECT protocol. No network stack is needed here: the connection is already there, and the destination address is known from the request.",
          "The mixed inbound tells SOCKS from HTTP by the first byte. The http inbound serves HTTP/1 and HTTP/2 on one port, and with TLS it can serve HTTP/3 as well. UDP can pass through both SOCKS and HTTP."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/mixed/inbound.go#NewConnection", "core:protocol/socks/inbound.go#streamUserPacketConnection", "core:protocol/http/inbound.go#NewInbound"]
      },
      {
        id: "inbound.redirect", title: "redirect and tproxy",
        brief: "Interception by the Linux firewall, without TUN.",
        what: [
          "Firewall rules, which are written outside the core, send other programs' traffic to a port of the core. With redirect (TCP only) the core asks the OS for the original destination address. With tproxy (TCP and UDP) the address is not rewritten: the core takes it from the socket itself, and for UDP from the data that comes with the packet."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/redirect/redirect.go#NewConnection", "core:protocol/redirect/tproxy.go#NewConnection", "core:protocol/redirect/tproxy.go#NewPacket"]
      },
      {
        id: "inbound.server", title: "Server protocols", lx: "part",
        brief: "vless, trojan, vmess, shadowsocks and others: the core in the server role.",
        what: [
          "The same proxy protocols, but from the server side: the core accepts the client's encrypted connection, strips the protocol and gets the destination address.",
          "The project builds a client, so we add a server side only where a feature is incomplete without it. That is the trusttunnel inbound: HTTP/2 over TCP and HTTP/3 over UDP. It answers the client only after the router has reported whether the connection was opened."
        ],
        iface: "adapter.Inbound",
        src: ["core:protocol/vless/inbound.go", "core:protocol/trusttunnel/inbound.go#NewConnection"]
      },
      {
        id: "inbound.endpoint", title: "Endpoint as an inbound", lx: "part",
        brief: "Traffic that arrives from a tunnel, sent by another peer of the network.",
        what: [
          "An endpoint (WireGuard, Tailscale and others) works in both directions. The tunnel has its own network stack inside, and for that stack the endpoint plays the same role as the TUN inbound plays for the device stack: it gives the verdict on a new flow and accepts finished connections.",
          "A packet from a peer to the tunnel's own address is addressed to the device itself. If the core has no TUN inbound with the core's own stack, the endpoint assembles a connection, replaces the destination address with 127.0.0.1 (::1 for IPv6) and hands it to the router.",
          "If there is such a TUN inbound, our core asks the routing rules first (the “Tunnel peer to the device” node in the routing layer). In the usual case the packets are then forwarded straight into the TUN interface, and the local app sees the real address of the peer. Upstream forwards them without asking the rules.",
          "Packets to other addresses go through the router rules, as with an ordinary inbound. Tailscale checks the access rules of its own network before that."
        ],
        iface: "adapter.Endpoint; tun.Handler for the tunnel stack",
        src: ["core:protocol/wireguard/endpoint.go#JudgeFlow", "core:adapter/host.go#JudgeHostFlow", "core:protocol/wireguard/endpoint.go#NewConnectionEx", "core:protocol/tailscale/port.go#JudgeFlow", "core:adapter/host_ingress_lx.go#judgeHostIngressLx"]
      },
      {
        id: "inbound.context", title: "InboundContext",
        brief: "The connection metadata: everything the core has learned about the connection.",
        what: [
          "The inbound creates this structure for every connection and passes it on. At first it holds only the inbound, the source address and the destination address. More is added along the way: sniffing writes in the protocol and the domain, the router writes in the process, the rule and the selected outbound.",
          "Routing rules are matched against this structure. To understand why a connection went where it went, look at what the metadata held at the moment of rule matching."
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
          "A wrapper over the OS interface: it hands the packets it reads to the stack and writes replies into the interface. The addresses and routes of the interface are also configured here."
        ],
        iface: "tun.Tun",
        src: ["tun:tun.go#Tun"]
      },
      {
        id: "stack.dispatcher", title: "Flow table",
        brief: "By the table the stack tells a packet of a known flow from the first packet of a new one.",
        what: [
          "A flow is a pair of addresses and ports plus the protocol. The stack parses the packet header and looks the flow up in the table. If the flow is known, the packet goes straight along the path already decided.",
          "If there is no such flow, the stack holds the packet and asks the inbound for a verdict. The verdict is worked out separately, so other flows do not wait for it. Packets of the same flow that arrive in the meantime wait together with the first one: up to 128 per flow and 512 in total, the rest are dropped."
        ],
        iface: "tun.ForwardDispatcher, tun.ForwardStage",
        src: ["tun:flow_dispatch.go#ForwardDispatcher", "tun:flow_dispatch.go#judge", "tun:flow_dispatch.go#hold", "tun:flow_dispatch.go#flowHoldPerFlow"]
      },
      {
        id: "stack.verdict", title: "Verdict",
        brief: "Six outcomes for a new flow.",
        what: [
          "The router gives the verdict on the first packet (the “Verdict on the first packet” node in the routing layer), and the stack carries it out."
        ],
        iface: "tun.FlowVerdict{Action, Port, Destination}",
        src: ["tun:flow.go#FlowVerdict", "core:adapter/router.go#JudgeFlow"],
        inside: [
          { t: "Accept", d: "Terminate the flow in the stack: assemble a connection from the packets and hand it to the router. The usual path for proxy outbounds.", src: "tun:flow.go#ActionAccept" },
          { t: "Flow", d: "Do not assemble a connection. Forward the packets into the tunnel as they are, with address rewriting. Possible when the outbound can accept IP packets.", src: "tun:flow.go#ActionFlow" },
          { t: "Bypass", d: "Let the flow go past the core, inside the OS. Only auto_redirect can do this. The TUN stack instead forwards the packets, as with Flow, if the outbound named in the rule accepts them, and otherwise assembles a connection, as with Accept.", src: "tun:flow.go#ActionBypass" },
          { t: "Reject and Drop", d: "Reject with a reply to the sender, or drop silently. The table remembers the decision, and the following packets of the flow get the same.", src: "tun:flow.go#ActionReject" },
          { t: "HijackDNS", d: "This is a DNS query over UDP: the core answers it itself.", src: "tun:flow.go#ActionHijackDNS" },
          { t: "If Flow is impossible", d: "The tunnel has no address of this IP version, or its MTU is too small for IPv6. The stack then falls back to Accept.", src: "tun:flow_dispatch.go#createFlowUnsupported" }
        ]
      },
      {
        id: "stack.terminate", title: "TCP and UDP termination",
        brief: "The core's own TCP/IP stack: packets become a net.Conn.",
        what: [
          "For the Accept verdict the stack itself answers the app's TCP handshake, as the remote server would. From then on the core works with an ordinary byte stream and knows nothing about packets.",
          "The stack option chooses among them. By default it is the stack written in sing-tun (go), and the other one is system. The gvisor and mixed values need a build with gVisor, and our builds do not include it: the core silently replaces them with the default stack. The option itself is deprecated."
        ],
        iface: "N.TCPConnectionHandlerEx, N.UDPConnectionHandlerEx",
        src: ["tun:stack.go#NewStack", "tun:stack_go_tcp_input.go#handleTCPSyn", "tun:stack_gvisor_stub.go#WithGVisor", "core:protocol/tun/inbound.go#WithGVisor"]
      },
      {
        id: "stack.halfclose", title: "Half-closed idle limit", lx: true,
        brief: "The core closes a TCP connection closed on one side only after 2 minutes of silence.",
        what: [
          "The limit is for connections that go out through an OS socket: in them the stack itself moves the bytes between the app and the socket, without the copy loops. One side may finish while the other stays silent and does not close. Without a limit such a connection holds its socket until the stack stops.",
          "We close it after 2 minutes without a byte in either direction. Every byte starts the count again. If the app finished first, it gets a normal end of the connection, otherwise a reset. Connections that go through the copy loops have the same limit."
        ],
        iface: "tun.SpliceHalfCloseIdleTimeout",
        src: ["tun:stack_go_splice_idle.go#SpliceHalfCloseIdleTimeout", "tun:stack_go_splice_idle.go#spliceIdleArm", "core:route/splice.go#spliceConnection", "core:route/conn_halfclose_idle_lx.go#lxHalfCloseIdleTimeout"]
      },
      {
        id: "stack.nat", title: "Internal NAT",
        brief: "Address rewriting in the packets of a flow that is forwarded into a tunnel.",
        what: [
          "The stack rewrites addresses when the verdict is Flow. The tunnel has its own address, and the remote side expects packets from exactly that address. So in every packet of the flow the stack replaces the source address with the tunnel address and gives the flow a free port number. If the routing rule set a different destination address or port (override_address, override_port), the destination changes too. This is DNAT.",
          "A mirror rule for return packets is prepared in advance: the destination goes back to the app's address, and the source goes back to the address the app contacted. Checksums are updated by the difference, without recomputing the whole packet. The exception is TCP handshake packets where the segment size was changed."
        ],
        iface: "portNAT, rewriteRule",
        src: ["tun:flow_dispatch.go#createFlow", "tun:flow_nat.go#portNAT", "tun:flow_rewrite.go#applyRewrite"],
        inside: [
          { t: "Tunnel address", d: "The stack asks the port for its IPv4 and IPv6 addresses and takes the one that fits the IP version of the packet.", src: "tun:flow_dispatch.go#createFlow" },
          { t: "New destination", d: "If the verdict carries a Destination, the server address and port are taken from it. Otherwise they stay as in the packet.", src: "tun:flow_dispatch.go#createFlow" },
          { t: "Port reservation", d: "A port number is reserved on the tunnel address: the app's port is tried first, and another one is taken only if it is busy. In TCP one number can serve connections to different servers. In UDP an app's port keeps one number for all servers by default. If no number is free, the packet is refused and the flow is not created.", src: "tun:flow_nat.go#reserve" },
          { t: "Forward rule", d: "Source → the tunnel address and the reserved port number. Destination → the new one, if it was changed.", src: "tun:flow_rewrite.go#rewriteRule" },
          { t: "Reverse rule", d: "Destination → the app's address and port. Source → the original destination, if it was changed.", src: "tun:flow_rewrite.go#applyRewrite" },
          { t: "Segment size", d: "In TCP handshake packets the stack lowers the MSS to what fits into the MTU of both the tunnel and the interface the packet came from.", src: "tun:flow_rewrite.go#clampTCPMSS" },
          { t: "Exception: host port", d: "When packets go from a tunnel into the TUN interface of the device, the source address does not change: the app on the device sees the real address of the sender.", src: "tun:flow_nat.go#routed" }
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
          "With stack: system the core does not terminate TCP in its own code. It rewrites addresses and directs the connection to a local listening socket. The flow table and the verdicts work the same way as in the core's own stack."
        ],
        iface: "tun.Stack",
        src: ["tun:stack_system.go", "tun:stack_system_nat.go"]
      },
      {
        id: "stack.selfheal", title: "Accept self-healing", lx: true,
        brief: "Our patch to the system stack: accepting connections survives resource exhaustion.",
        what: [
          "When the OS runs out of resources, accepting a new connection returns an error, although the listening socket itself stays usable. After such an error the patch waits a little and tries the same socket again. On any other error it creates the listening socket anew. Either way the stack keeps accepting connections."
        ],
        iface: "sing-tun-lx",
        src: ["tun:stack_system.go#acceptLoop", "tun:stack_system.go#healListener", "tun:stack_system_selfheal_nonwindows.go#transientAcceptError"]
      }
    ]
  },
  {
    id: "sniff",
    title: "Sniffing",
    lead: "Reading the first bytes of a connection to learn the protocol and the domain.",
    nodes: [
      {
        id: "sniff.stream", title: "Stream sniffers", lx: "part",
        brief: "TLS, HTTP, DNS, BitTorrent, SSH, RDP: by the first bytes of TCP.",
        what: [
          "The metadata of a connection from TUN holds only the destination IP address. Rules, however, are usually written by domain. A sniffer reads the first bytes the client sent and extracts the name from them: for TLS it is the SNI from the ClientHello, for HTTP it is the Host header.",
          "The bytes that were read are not lost: they are kept in a buffer and go to the server first once the connection is opened. Sniffing is started by the sniff action in the routing rules. It is skipped on mail ports, where the server speaks first.",
          "The verdict on the first TCP packet usually stops at the sniff rule, since there is nothing to read yet. Our tcp_lookahead option in this rule lets the early refusal check (lx.fast_fail) look at the rules below it."
        ],
        iface: "sniff.StreamSniffer; sniff.PeekStream",
        src: ["core:common/sniff/sniff.go#PeekStream", "core:common/sniff/sniff.go#Skip", "core:common/sniff/tls.go", "core:route/route.go#actionSniff", "core:option/lx_fast_fail.go#LXTCPLookahead"]
      },
      {
        id: "sniff.packet", title: "Packet sniffers",
        brief: "QUIC, DNS, STUN, WireGuard, DTLS, NTP and others: by the first UDP packets.",
        what: [
          "The same for UDP: the protocol and the domain are determined from the contents of the first packet. For QUIC the sniffer decrypts the initial packet and extracts the SNI from it. The ClientHello may not fit into one packet, and then the router waits for the next ones, up to 16."
        ],
        iface: "sniff.PacketSniffer; sniff.PeekPacket",
        src: ["core:common/sniff/sniff.go#PeekPacket", "core:common/sniff/quic.go", "core:route/route.go#defaultPacketSniffers", "core:route/route.go#maxSniffPacketBuffers"]
      },
      {
        id: "sniff.lx", title: "VPN and telephony sniffers", lx: true,
        brief: "OpenVPN, IKE, SIP and additions to WireGuard and BitTorrent.",
        what: [
          "Upstream recognizes WireGuard and Tailscale among VPNs. We added OpenVPN, IKE and SIP telephony so that rules can send them along a separate path: for example, to keep a third-party VPN out of our own tunnel. From SIP the sniffer also takes the domain.",
          "Our WireGuard sniffer covers what upstream misses: packets with non-zero reserved bytes, as in WARP, and data packets of a tunnel that was already running when the core started.",
          "Upstream's bittorrent sniffer knows the TCP handshake, uTP and the UDP tracker. We added Mainline DHT, the peer search of torrent clients, under the same name bittorrent, so that one rule catches all the traffic of a torrent client."
        ],
        iface: "sniff.StreamSniffer, sniff.PacketSniffer",
        src: ["core:common/sniff/wireguard_lx.go#WireGuardLx", "core:common/sniff/openvpn_lx.go#OpenVPN", "core:common/sniff/ike_lx.go#IKE", "core:common/sniff/sip_lx.go#SIP", "core:common/sniff/dht_lx.go#DHT", "core:common/sniff/wireguard.go#WireGuard", "core:common/sniff/tailscale.go#TailscaleDisco"]
      },
      {
        id: "sniff.guard", title: "sniff_guard", lx: true,
        brief: "Protects a node's handshake from a relay that sniffs the SNI and changes the destination.",
        what: [
          "The lx.sniff_guard block changes the form of a node's handshake so that the server name cannot be read from the first packet. This is needed when the node goes through a relay that sniffs traffic itself, for example another proxy. The relay reads the server name from the handshake and connects to that name instead of the requested address. A node whose SNI names someone else's site as a disguise ends up at that site.",
          "Not every path needs the protection, and a relay does not report itself. So the core learns by outcomes: it keeps a mark for each path, clean or suspect, separately for TLS and QUIC.",
          "The wrapper exposes exactly the abilities of the wrapped node, so the rest of the core does not notice it. Groups are not wrapped."
        ],
        iface: "lx.sniff_guard",
        src: ["core:common/lxsniffguard/guard.go#Guard", "core:adapter/outbound/sniff_guard_lx.go#sniffGuardOutbound", "core:common/tls/sniff_guard_lx.go#sniffGuardShapeLx"],
        inside: [
          { t: "Decision", d: "On a clean path the node connects as usual, on a suspect one with protection.", src: "core:common/lxsniffguard/node.go#Dial" },
          { t: "Protection", d: "For TLS the ClientHello is split into several records or segments, or sent after a pause. For QUIC a decoy byte goes before the first packet, or there is also a pause.", src: "core:option/lx_sniff_guard.go#LXSniffGuardTLSRecordFragment" },
          { t: "The opposite attempt", d: "After a quick failure the node immediately tries the opposite decision. After a timeout the next connection tries it.", src: "core:common/lxsniffguard/node.go#settleLocked" },
          { t: "Changing the mark", d: "The mark changes only on a pair of outcomes on one node: failure with one decision, then success with the opposite one. A pair is counted within one protocol: a QUIC outcome does not close a pair that is waiting on TLS.", src: "core:common/lxsniffguard/node.go#pairCompleted" }
        ]
      }
    ]
  }
);
