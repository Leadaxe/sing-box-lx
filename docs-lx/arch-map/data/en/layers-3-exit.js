// Layers 7-10: connection handling, outbounds and endpoints, transports, dialer.
ARCHMAP.layers.push(
  {
    id: "conn",
    title: "Connection handling",
    lead: "Opens the opposite connection and relays data between the two sides.",
    nodes: [
      {
        id: "conn.manager", title: "Connection manager",
        brief: "Open a connection through the outbound and tie it to the incoming one.",
        what: [
          "Receives the incoming connection, the metadata and the outbound from the router. Asks the outbound to open a connection to the destination address. If that fails, it closes the incoming connection with an error. If it succeeds, it reports success to the inbound and starts the relay.",
          "The manager keeps a list of the sockets opened by the default dialer: to node servers, to DNS servers, direct. It closes them all at once on a network change and when the core stops."
        ],
        iface: "adapter.ConnectionManager: NewConnection, NewPacketConnection",
        src: ["core:route/conn.go#NewConnection", "core:route/conn.go#TrackConn"]
      },
      {
        id: "conn.copy", title: "Relay",
        brief: "Two copy loops: one in each direction.",
        what: [
          "Each TCP connection gets two loops: one reads from the app and writes to the server, the other does the reverse. The bytes the sniffer has read go to the server first.",
          "When one side finishes sending normally, the loop closes only the write half of the other side, if the connection supports that, and the opposite loop keeps running. If it does not, the loop closes the whole connection. When both loops have finished, the close handlers are called (the group detaches the connection), then both sides are closed and the tracker removes its record. On an error both sides are closed at once."
        ],
        iface: "connectionCopy",
        src: ["core:route/conn.go#connectionCopy", "core:route/conn.go#kickWriteHandshake"]
      },
      {
        id: "conn.splice", title: "Socket splicing",
        brief: "A short path for connections from the core's own TUN stack.",
        what: [
          "If the incoming connection came from the core's own TUN stack and the outgoing one is suitable for a direct link, the manager joins them directly, without the two copy loops. First it sends the server the bytes read by the sniffer. If the conditions are not met, the regular relay runs."
        ],
        iface: "spliceConnection",
        src: ["core:route/splice.go#spliceConnection"]
      },
      {
        id: "conn.packet", title: "Packet connections",
        brief: "UDP: no handshake, an idle timeout.",
        what: [
          "For UDP the outbound opens a packet socket, not a stream. UDP has no connection close, so the manager closes it itself after an idle period. The timeout comes from the rule, otherwise from the protocol the sniffer detected, otherwise the protocol is guessed from the port number. If that fails too, the inbound's timeout applies."
        ],
        iface: "NewPacketConnection",
        src: ["core:route/conn.go#NewPacketConnection", "core:route/conn.go#packetConnectionCopy"]
      },
      {
        id: "conn.nat", title: "Address rewriting in UDP",
        brief: "The reply must come from the address the app sent to.",
        what: [
          "The address the core actually sends packets to can differ from the address in the app's packet: the domain resolved to another address, a rule set override_address, the app addressed a fakeip address.",
          "The app still expects the reply from its original address and drops a packet from any other. So the router (for fakeip) or the manager wraps the packet connection: in reply packets the source address is replaced back with the original one. This is the same address rewriting as in the stack's internal NAT, but at the connection level, not the IP packet level."
        ],
        iface: "bufio.NATPacketConn",
        src: ["core:route/conn.go#NewNATPacketConn", "core:route/route.go#newFakeIPNATPacketConn", "core:route/fakeip_conn.go"]
      },
      {
        id: "conn.tls", title: "TLS fragmentation",
        brief: "A wrapper that splits the first TLS packet of the outgoing connection.",
        what: [
          "If a rule enabled tls_fragment or tls_record_fragment, the manager wraps the outgoing connection. The wrapper sends the app's ClientHello in parts."
        ],
        iface: "route-options: tls_fragment, tls_record_fragment",
        src: ["core:route/conn.go#NewConnection"]
      }
    ]
  },
  {
    id: "outbound",
    hero: "Outbound",
    title: "Outbounds and endpoints",
    lead: "Can open a connection to the destination address, directly or through a server.",
    nodes: [
      {
        id: "outbound.iface", title: "Outbound",
        brief: "The main outbound abstraction: “open me a connection to this address”.",
        what: [
          "An outbound is a dialer with a name. It has two methods: open a stream to an address (TCP) and open a packet socket (UDP). What happens inside is not visible to the caller: a direct connection, a proxy protocol, a tunnel.",
          "Composition rests on this: a group is also an outbound, a chain is also an outbound, and an outbound can open its own connection through another outbound."
        ],
        iface: "adapter.Outbound = N.Dialer + Type, Tag, Network",
        src: ["core:adapter/outbound.go#Outbound", "core:adapter/outbound/manager.go"]
      },
      {
        id: "outbound.direct", title: "direct and block",
        brief: "Straight to the network, or nowhere.",
        what: [
          "direct opens a regular connection from the device's interface. block refuses at once."
        ],
        iface: "adapter.Outbound",
        src: ["core:protocol/direct/outbound.go", "core:protocol/block/outbound.go"]
      },
      {
        id: "outbound.proxy", title: "Proxy protocols", lx: "part",
        brief: "vless, vmess, trojan, shadowsocks, hysteria2, tuic and others.",
        what: [
          "The outbound opens a connection to its server, completes the protocol handshake and tells the server the destination address. From this point the connection to the server looks to the core like a connection to the destination address.",
          "Our additions here: VLESS encryption, REALITY against current Xray, the trusttunnel outbound."
        ],
        iface: "adapter.Outbound",
        src: ["core:protocol/vless/outbound.go#DialContext", "core:protocol/vless/lx_encryption.go", "core:protocol/trusttunnel/outbound.go"]
      },
      {
        id: "outbound.endpoint", title: "Endpoint",
        brief: "A tunnel with its own address: an outbound and an inbound at once.",
        what: [
          "WireGuard, Tailscale, MASQUE, OpenVPN, OpenConnect are not proxies but network tunnels. A tunnel has its own IP address and its own network stack inside. An endpoint opens connections through the tunnel as an outbound and accepts connections from the tunnel as an inbound.",
          "An endpoint has a lifecycle: it brings the tunnel up at start and keeps it up."
        ],
        iface: "adapter.Endpoint = Outbound + Lifecycle",
        src: ["core:adapter/endpoint.go#Endpoint", "core:protocol/wireguard/endpoint.go", "core:protocol/tailscale/endpoint.go", "core:protocol/masque/endpoint.go"]
      },
      {
        id: "outbound.flow", title: "Packet outbound",
        brief: "An outbound that accepts IP packets without assembling a connection.",
        what: [
          "A tunnel has no use for a connection assembled from packets, only to split it into packets again. An outbound with this interface declares itself a port of the TUN stack and receives packets as they are, with address rewriting.",
          "Before that the outbound answers whether it is ready to accept a flow to the given address. This answer becomes the stack's verdict."
        ],
        iface: "adapter.FlowOutbound = Outbound + tun.Port + PreMatchFlow",
        src: ["core:adapter/outbound.go#FlowOutbound", "core:protocol/wireguard/endpoint.go#PreMatchFlow", "core:protocol/direct/outbound.go#PreMatchFlow"]
      },
      {
        id: "outbound.awg", title: "AmneziaWG", lx: true,
        brief: "WireGuard with a disguised handshake.",
        what: [
          "The same WireGuard endpoint on our wireguard-go fork: tunnel packets, including the handshake, change their size and headers, and decoy packets that resemble other protocols go out before them."
        ],
        iface: "wireguard endpoint on the wireguard-go fork",
        src: ["core:transport/wireguard/device_awg.go", "core:transport/wireguard/quic_initial_awg.go"]
      },
      {
        id: "outbound.sleep", title: "Tunnel sleep", lx: true,
        brief: "An idle tunnel frees memory and does not wake the radio.",
        what: [
          "A live WireGuard tunnel holds buffers, and its timers wake the phone's radio. In upstream 1.15 a tunnel with on_demand goes to sleep only when nothing references it. We added sleep on idle, full release of a sleeping tunnel's device, assembly on first use and manual switch-off."
        ],
        iface: "lx.wg.idle",
        src: ["core:protocol/wireguard/endpoint_lazy_lx.go", "core:protocol/wireguard/endpoint_ondemand_lx.go", "core:transport/wireguard/endpoint_suspended_lx.go"]
      },
      {
        id: "outbound.masque", title: "MASQUE", lx: true,
        brief: "A tunnel over HTTP/3 or HTTP/2, compatible with Cloudflare WARP.",
        what: [
          "On the 1.15 line MASQUE is the upstream masque-client endpoint; the fork adds the WARP profile and sleep on idle to it."
        ],
        iface: "type: masque-client",
        src: ["core:protocol/masque/client.go", "core:protocol/masque/client_lx.go"]
      }
    ]
  },
  {
    id: "transport",
    title: "Transport and TLS",
    lead: "What the proxy protocol is wrapped in on the way to the server.",
    nodes: [
      {
        id: "transport.tls", title: "TLS", lx: "part",
        brief: "Encryption and disguise as regular HTTPS.",
        what: [
          "The client side of TLS in several implementations: standard, uTLS with a browser fingerprint, REALITY, ECH. The outbound's config chooses which one to use.",
          "Ours here: REALITY compatibility with current Xray and a uTLS fork with recent browser fingerprints."
        ],
        iface: "tls.Config, tls.Dialer",
        src: ["core:common/tls/client.go", "core:common/tls/reality_client.go", "core:common/tls/reality_client_version_lx.go"]
      },
      {
        id: "transport.v2ray", title: "V2Ray transports",
        brief: "WebSocket, gRPC, HTTP, HTTPUpgrade, QUIC.",
        what: [
          "A layer between TLS and the proxy protocol: the byte stream is packed into messages of another protocol, so that the connection passes through a CDN and looks like regular web traffic."
        ],
        iface: "adapter.V2RayClientTransport",
        src: ["core:transport/v2ray/transport.go", "core:transport/v2raywebsocket", "core:transport/v2raygrpc"]
      },
      {
        id: "transport.xhttp", title: "XHTTP", lx: true,
        brief: "The Xray transport: the stream is split into regular HTTP requests.",
        what: [
          "A transport compatible with XHTTP from Xray. In packet-up mode data to the server goes as separate HTTP requests. Works over HTTP/1.1, HTTP/2 and HTTP/3."
        ],
        iface: "transport.type = xhttp",
        src: ["core:transport/v2rayxhttp/client.go", "core:transport/v2rayxhttp/packetup.go"]
      },
      {
        id: "transport.mux", title: "Multiplexing",
        brief: "Many connections inside one.",
        what: [
          "Instead of a new handshake with the server for each app connection, the outbound keeps one connection and opens streams inside it. UDP is carried over TCP when needed."
        ],
        iface: "mux.Client, uot",
        src: ["core:common/mux/client.go", "core:common/uot/router.go"]
      },
      {
        id: "transport.wg", title: "WireGuard device", lx: "part",
        brief: "Encryption of tunnel packets and the link to the socket.",
        what: [
          "The wireguard-go engine: it receives an IP packet from the tunnel's stack, encrypts it and sends it as a UDP packet to the server's address. In the reverse direction it decrypts and hands the packet to the stack."
        ],
        iface: "wireguard.Endpoint, device",
        src: ["core:transport/wireguard/endpoint.go", "core:transport/wireguard/device.go", "core:transport/wireguard/client_bind.go"]
      }
    ]
  },
  {
    id: "dialer",
    hero: "Dialer",
    title: "Dialer and network",
    lead: "The last step: a real socket on a real interface.",
    nodes: [
      {
        id: "dialer.new", title: "Dialer assembly",
        brief: "Each outbound gets its own dialer, assembled from its settings.",
        what: [
          "An outbound needs to connect to its server. For that a dialer is assembled for it at creation: either the default one or one that goes “through another outbound”, and on top of it domain resolution, if the server is given by name."
        ],
        iface: "dialer.New(ctx, options) → N.Dialer",
        src: ["core:common/dialer/dialer.go#NewWithOptions"]
      },
      {
        id: "dialer.default", title: "Default dialer",
        brief: "Opens an OS socket that bypasses TUN.",
        what: [
          "Creates a real socket. Its main concern is that the packets of this socket do not get back into TUN, otherwise a loop forms. With auto_detect_interface enabled the socket is bound to the device's default interface; on mobile platforms the platform itself protects it from capture. Another way is a routing mark (routing_mark).",
          "The socket settings from the config are applied here too: bind address, TCP Fast Open, timeouts."
        ],
        iface: "dialer.DefaultDialer: DialContext, ListenPacket",
        src: ["core:common/dialer/default.go#NewDefault", "core:common/dialer/default.go#DialContext"]
      },
      {
        id: "dialer.detour", title: "Detour dialer",
        brief: "The detour field: connect to your server through another outbound.",
        what: [
          "Instead of an OS socket the dialer calls the specified outbound. This is how chains are built: the connection to the second node's server is opened through the first node."
        ],
        iface: "dialer.DetourDialer",
        src: ["core:common/dialer/detour.go#DetourDialer"]
      },
      {
        id: "dialer.resolve", title: "Name resolution",
        brief: "The server address is a domain: ask the DNS router.",
        what: [
          "A wrapper over the dialer: before connecting it resolves the domain through the core's DNS and tries the addresses it got."
        ],
        iface: "dialer.ResolveDialer",
        src: ["core:common/dialer/resolve.go#NewResolveDialer"]
      },
      {
        id: "dialer.network", title: "Network manager",
        brief: "Watches the device's interfaces.",
        what: [
          "Knows which interface is the default one now and notifies components of a network change: Wi-Fi switched to mobile, an interface appeared or disappeared. On this signal the manager closes all sockets opened by the default dialer and notifies the components: outbounds reset their transports and multiplex sessions, the TUN stack resets its flow table, WireGuard recreates its socket, groups start a check."
        ],
        iface: "adapter.NetworkManager",
        src: ["core:route/network.go#NetworkManager"]
      },
      {
        id: "dialer.lxdetour", title: "lx.detour", lx: true,
        brief: "Rules for nodes that work through another node.",
        what: [
          "When a node goes through a detour, its socket settings are not applied. This is how upstream works; we show it in the effective config. The lx.detour block itself does two things: it aligns the MTU of nested tunnels and disables, for such nodes, the TLS techniques that need a real OS socket (ClientHello fragmentation, tls_spoof, kTLS)."
        ],
        iface: "lx.detour",
        src: ["core:box_lx_detour.go#withoutIgnoredUnderDetour"]
      }
    ]
  }
);
