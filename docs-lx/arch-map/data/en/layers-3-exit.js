// Layers 7-10: connection handling, outbounds and endpoints, transports, dialer.
ARCHMAP.layers.push(
  {
    id: "conn",
    title: "Connection handling",
    lead: "Opens the opposite connection and relays data between the two sides.",
    nodes: [
      {
        id: "conn.manager", title: "Connection manager", lx: "part",
        brief: "Opens a connection through the outbound and ties it to the incoming one.",
        what: [
          "The manager receives the incoming connection, the metadata and the outbound from the router. It asks the outbound to open a connection to the destination address. If it succeeds, the manager reports success to the inbound and starts the relay.",
          "If it fails, the manager closes the incoming connection with an error. If the connection went through a urltest group in balancer or failover mode, the manager asks the group to test its nodes again. In fastest mode it does not, and this is our insert: the group counts the failures of its nodes itself (the “urltest modes” node).",
          "The manager keeps a list of the sockets opened by the default dialer: to node servers, to DNS servers, direct. It closes them all at once on a network change and when the core stops."
        ],
        iface: "adapter.ConnectionManager: NewConnection, NewPacketConnection",
        src: ["core:route/conn.go#NewConnection", "core:route/conn.go#deleteURLTestHistoryLx", "core:route/conn.go#TrackConn"]
      },
      {
        id: "conn.copy", title: "Relay", lx: "part",
        brief: "Two copy loops: one in each direction.",
        what: [
          "Each TCP connection gets two loops: one reads from the app and writes to the server, the other does the reverse. The bytes the sniffer has read go to the server first.",
          "When one side finishes sending normally, the loop closes only the write half of the other side, if the connection supports that, and the opposite loop keeps running. If it does not, the loop closes the whole connection. When both loops have finished, the close handlers are called (the group detaches the connection), then both sides are closed and the tracker removes its record. On an error both sides are closed at once.",
          "Upstream waits without a limit for the second direction to finish. We have a limit for a half-closed connection: if one direction has finished and not a byte passes either way for 2 minutes, both sides are closed. Otherwise a connection whose server never closes its half would stay in memory until the core stops."
        ],
        iface: "connectionCopy",
        src: ["core:route/conn.go#connectionCopy", "core:route/conn.go#kickWriteHandshake", "core:route/conn_halfclose_idle_lx.go#lxHalfCloseIdleTimeout"]
      },
      {
        id: "conn.splice", title: "Socket splice", lx: "part",
        brief: "A short path for connections from the core's own TUN stack.",
        what: [
          "If the incoming connection came from the core's own TUN stack and the outgoing one is an OS socket, the manager joins them directly, without the two copy loops. The outgoing connection may be wrapped, for example in traffic counters: the manager removes the wrappers that allow it, and the counters keep counting. First it sends the server the bytes read by the sniffer.",
          "UDP has the same short path: packets go between the stack and the socket directly, with the address rewriting and the idle timeout kept. If the conditions are not met, the regular relay runs.",
          "The 2-minute limit for a half-closed connection works here too; for that we changed the stack itself."
        ],
        iface: "spliceConnection, splicePacketConnection",
        src: ["core:route/splice.go#spliceConnection", "core:route/splice.go#unwrapSpliceTarget", "core:route/splice.go#splicePacketConnection", "tun:stack_go_splice_idle.go#SpliceHalfCloseIdleTimeout"]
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
          "The address the core sends packets to can differ from the address in the app's packet: the domain resolved to another address, a rule set override_address, the app addressed a fakeip address.",
          "The app still expects the reply from its original address and drops a packet from any other. So the router (for fakeip) or the manager wraps the packet connection: in reply packets the source address is replaced back with the original one. This is the same address rewriting as in the stack's internal NAT, but at the connection level, not the IP packet level."
        ],
        iface: "bufio.NATPacketConn",
        src: ["core:route/conn.go#NewNATPacketConn", "core:route/route.go#newFakeIPNATPacketConn", "core:route/fakeip_conn.go"]
      },
      {
        id: "conn.tls", title: "Changing the ClientHello",
        brief: "Wrappers that hide the server name in the first TLS packet of the app.",
        what: [
          "If a rule asks for it, the manager wraps the outgoing connection. The wrapper changes only the first TLS message, the ClientHello: it carries the server name in clear text.",
          "Such a connection does not go through splice: the first bytes have to pass through the wrapper."
        ],
        iface: "route-options: tls_fragment, tls_spoof",
        src: ["core:route/conn.go#NewConnection", "core:common/tlsfragment/conn.go#NewConn", "core:route/conn.go#TLSSpoof"],
        inside: [
          { t: "tls_fragment: segment", d: "The message is split inside the server name into two TCP segments. The second goes out after the first is acknowledged or after a short delay.", src: "core:common/tlsfragment/conn.go#writeSegments" },
          { t: "tls_fragment: disorder", d: "The first piece is sent so that it gets lost on the way and the OS sends it again. The pieces reach the server out of order. Needs a direct TCP connection.", src: "core:common/tlsfragment/disorder.go#writeDisorder" },
          { t: "tls_fragment: record", d: "The message is split into two TLS records. This works over any connection, through another node too.", src: "core:common/tlsfragment/conn.go#writeRecords" },
          { t: "tls_spoof", d: "Before the real ClientHello a forged one goes out, with another name and with TCP fields that make the server discard it.", src: "core:common/tlsspoof/packet.go#buildSpoofFrame" }
        ]
      },
      {
        id: "conn.refs", title: "Reference manager", lx: "part",
        brief: "Works out which outbounds and DNS servers the config uses at this minute.",
        what: [
          "The manager walks from the rules, route.final, the DNS rules, the inbounds and the services through the groups and detours, and marks everything that a new connection can reach. A group itself says which of its nodes it uses now, so after a node is switched the set changes. The walk is repeated when a test result or the Clash mode changes, and when the device goes to sleep or wakes up.",
          "Nodes and DNS servers outside the set close their idle connections and do not keep new ones. A tunnel with on_demand outside the set is suspended.",
          "Our insert takes the same set for the sleep of WireGuard tunnels: it tells a tunnel that is in use from one that nothing leads to."
        ],
        iface: "adapter.IdleConnectionKeeper, adapter.OnDemandEndpoint",
        src: ["core:route/reference.go#ReferenceManager", "core:route/reference.go#update", "core:route/reference.go#applyKeepIdle", "core:route/reference.go#publishLx"]
      }
    ]
  },
  {
    id: "outbound",
    hero: "Outbound",
    title: "Outbounds and endpoints",
    lead: "Open a connection to the destination address, directly or through a server.",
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
          "direct opens a regular connection from the device's interface. Ping goes through it as packets, without assembling a connection. A destination in the TUN interface's own range is refused: otherwise the core would connect to itself in a loop. block refuses at once."
        ],
        iface: "adapter.Outbound",
        src: ["core:protocol/direct/outbound.go#PreMatchFlow", "core:protocol/direct/outbound.go#isMyLoopbackAddress", "core:protocol/block/outbound.go"]
      },
      {
        id: "outbound.proxy", title: "Proxy protocols", lx: "part",
        brief: "vless, vmess, trojan, shadowsocks, hysteria2, tuic and others.",
        what: [
          "The outbound opens a connection to its server, completes the protocol handshake and tells the server the destination address. From this point the connection to the server looks to the core like a connection to the destination address.",
          "The outbound declares which networks it carries, and the router relies on that. Not every protocol carries UDP: SOCKS4 does not, SOCKS4a does only with udp_over_tcp. SOCKS4 also takes no names, so the domain is resolved before it. Upstream declares UDP for SOCKS4 too; our socks outbound answers correctly.",
          "Hysteria2, TUIC and Hysteria run over QUIC. In our fork of the QUIC library the packets of one UDP connection reach the app in the order in which they arrived.",
          "Our other additions here: VLESS encryption, REALITY against current Xray, the trusttunnel outbound. When a session of trusttunnel, hysteria2 or tuic goes through a group in detour, a node change in that group closes the session, and it opens again through the new node."
        ],
        iface: "adapter.Outbound",
        src: ["core:protocol/vless/outbound.go#DialContext", "core:protocol/socks/outbound_network_lx.go#lxOutboundNetworks", "core:protocol/hysteria2/outbound.go", "core:protocol/vless/lx_encryption.go", "core:protocol/trusttunnel/outbound.go", "core:common/dialer/session_lx.go#NewSessionDialerLx"]
      },
      {
        id: "outbound.endpoint", title: "Endpoint",
        brief: "A tunnel with its own address: an outbound and an inbound at once.",
        what: [
          "WireGuard, Tailscale, MASQUE, OpenVPN, OpenConnect, IKEv2, SSTP are not proxies but network tunnels. A tunnel has its own IP address and its own network stack inside. An endpoint opens connections through the tunnel as an outbound and accepts connections from the tunnel as an inbound.",
          "An endpoint has a lifecycle: it brings the tunnel up at start and keeps it up. An endpoint with on_demand is brought up only when something leads to it."
        ],
        iface: "adapter.Endpoint = Outbound + Lifecycle",
        src: ["core:adapter/endpoint.go#Endpoint", "core:adapter/endpoint.go#OnDemandEndpoint", "core:protocol/wireguard/endpoint.go", "core:protocol/tailscale/endpoint.go", "core:protocol/masque/endpoint.go"],
        inside: [
          { t: "Tunnel device", d: "The VPN types share one implementation: either the core's own stack or, with system: true, an OS interface.", src: "core:transport/device/device.go#New" },
          { t: "Live configuration", d: "The server can assign or change the address and the MTU while the tunnel runs. The device applies them without a restart and closes the UDP sockets opened from the old address.", src: "core:transport/device/stack.go#UpdateConfiguration" },
          { t: "State", d: "All VPN types report their state in one form: connecting, waiting for sign-in, connected, error.", src: "core:adapter/vpn.go#VPNStatus" },
          { t: "Sign-in", d: "If the server asks for a password, a code or a page in a browser, the endpoint passes the question to the client app and continues with its answer.", src: "core:adapter/vpn.go#VPNAuthEndpoint" },
          { t: "Server side", d: "A VPN server gives each user an address from that user's own pool. Traffic from the tunnel enters the router with the user's name, and rules can match it.", src: "core:option/vpn.go#BuildVPNAddressPools" }
        ]
      },
      {
        id: "outbound.flow", title: "Packet outbound",
        brief: "An outbound that accepts IP packets without assembling a connection.",
        what: [
          "An outbound with this interface declares itself a port of the TUN stack and receives packets as they are, with address rewriting. There is no point in assembling a connection here: the tunnel would split it into packets again.",
          "Before that the outbound answers whether it is ready to accept a flow to the given address. This answer becomes the stack's verdict.",
          "A port also tells the stack its MTU. If the MTU differs between the peers of the tunnel, the stack asks for the one that applies to the address of this flow."
        ],
        iface: "adapter.FlowOutbound = Outbound + tun.Port + PreMatchFlow",
        src: ["core:adapter/outbound.go#FlowOutbound", "core:protocol/wireguard/endpoint.go#PreMatchFlow", "core:protocol/direct/outbound.go#PreMatchFlow", "tun:flow.go#PortWithPathMTU"]
      },
      {
        id: "outbound.awg", title: "AmneziaWG", lx: true,
        brief: "WireGuard with a disguised handshake.",
        what: [
          "The same WireGuard endpoint on our wireguard-go fork: tunnel packets, including the handshake, change their size and headers, and decoy packets that resemble other protocols go out before them.",
          "The added bytes take room in the packet, so with padding the tunnel's MTU has to be smaller."
        ],
        iface: "wireguard endpoint on the wireguard-go fork",
        src: ["core:transport/wireguard/device_awg.go", "core:transport/wireguard/quic_initial_awg.go", "core:common/lxmtu/graph.go#tunnelPadding"]
      },
      {
        id: "outbound.sleep", title: "Tunnel sleep", lx: true,
        brief: "An idle tunnel frees memory and does not wake the radio.",
        what: [
          "A WireGuard tunnel that carries nothing goes to sleep: it frees its buffers and stops the timers that wake the phone's radio. In upstream 1.15 a tunnel with on_demand goes to sleep only when nothing references it. We added sleep on idle and manual switch-off.",
          "Waking is invisible to the app except for a delay: the first connection or packet brings the tunnel up, and WireGuard makes a new handshake. A tunnel with listen_port does not sleep: peers may connect to it at any moment."
        ],
        iface: "lx.wg.idle",
        src: ["core:protocol/wireguard/endpoint.go#SuspendIfIdle", "core:protocol/wireguard/endpoint_ondemand_lx.go", "core:transport/wireguard/endpoint_suspended_lx.go"],
        inside: [
          { t: "When it sleeps", d: "No rule or group leads to the tunnel, it has no open TCP connections and has carried almost no data for the set time. A tunnel in use sleeps only if a separate, longer time is set for it.", src: "core:protocol/wireguard/endpoint.go#SuspendIfIdle", lx: true },
          { t: "Full release", d: "A tunnel that sleeps for a long time is taken apart: only its config stays in memory.", src: "core:protocol/wireguard/endpoint.go#TeardownIfSlept", lx: true },
          { t: "Assembly on first use", d: "With lazy_build the tunnel is not assembled at start at all, only when the first connection comes.", src: "core:protocol/wireguard/endpoint_lazy_lx.go", lx: true },
          { t: "Limit on live tunnels", d: "If many tunnels are needed at once, an idle tunnel is taken apart to make room for a new one. If all are busy, the new one waits or is assembled above the limit, as the config says.", src: "core:protocol/wireguard/build_budget_lx.go", lx: true },
          { t: "Manual switch", d: "The client app can switch the tunnel off; then traffic does not wake it.", src: "core:protocol/wireguard/endpoint_toggle_lx.go#SetEnabled", lx: true }
        ]
      },
      {
        id: "outbound.masque", title: "MASQUE", lx: "part",
        brief: "A tunnel over HTTP/3 or HTTP/2, compatible with Cloudflare WARP.",
        what: [
          "The masque-client endpoint asks the server to open a tunnel with an HTTP request and then sends whole IP packets inside it. To the network it looks like HTTPS traffic. The endpoint opens the tunnel at start and, if it breaks, opens it again with a growing pause: from a second to a minute.",
          "The endpoint comes from upstream. Ours are the WARP profile, sleep on idle, the MTU limit and the path probe, and a clean reconnect after a network change. A connection that comes while the tunnel is not ready is refused at once, unless the endpoint is asleep or on_demand: then it waits for the tunnel."
        ],
        iface: "type: masque-client",
        src: ["core:transport/masque/client.go#loop", "core:transport/masque/client.go#connect", "core:protocol/masque/client.go#waitReady"],
        inside: [
          { t: "WARP profile", d: "With profile: cloudflare it is enough to add private_key and public_key to the tunnel addresses (address). The core expands the profile into the upstream settings: protocol, headers, server name, client certificate, fingerprint of the server's key, MTU 1300.", src: "core:option/masque_client_lx.go#ExpandLXProfile", lx: true },
          { t: "HTTP version", d: "If the config allows HTTP/3, it is tried first, then HTTP/2, then HTTP/1.1. A failed HTTP/3 is skipped for a while.", src: "core:transport/http/tunnel_client.go#openTunnel" },
          { t: "Address and routes", d: "They come from the config or from the server. A packet to an address outside the routes gets the reply that there is no route.", src: "core:transport/masque/client.go#handleAddressAssign" },
          { t: "MTU over HTTP/3", d: "One inner packet has to fit into one QUIC packet, so over HTTP/3 the tunnel's MTU is no more than 1408. For a larger packet the sender gets the reply that the packet is too big. Over HTTP/2 the configured value applies.", src: "core:transport/masque/client_mtu_lx.go#TunnelMTULx", lx: true },
          { t: "Path probe", d: "If path_probe targets are set, the tunnel over HTTP/3 sends a small and a large ping. If only the small one returns, the path is too tight, and the tunnel opens again over HTTP/2. It stays there until the network changes.", src: "core:transport/masque/client_path_probe_lx.go#ReopenHTTP2Lx", lx: true },
          { t: "Sleep on idle", d: "An idle tunnel closes. The first packet or connection wakes it; up to 512 packets wait in a queue and go out when the tunnel is ready.", src: "core:protocol/masque/idle_lx.go#idleLx", lx: true },
          { t: "Network change", d: "The old connection is dropped and the memory of failed HTTP versions is cleared before the tunnel reconnects. The new network starts with HTTP/3 again.", src: "core:transport/masque/client.go#RestartSession", lx: true },
          { t: "Through a group", d: "If detour holds a group, a node change in it closes the tunnel's connection, and the tunnel opens again through the new node.", src: "core:adapter/inbound.go#ContextForMultiplexSession" }
        ]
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
          "The client side of TLS in several implementations: standard, uTLS with a browser fingerprint, REALITY; on Apple systems and Windows the system's own TLS can be used. The outbound's config chooses which one to use.",
          "The server's certificate is checked against the certificate authorities or against a fingerprint from the config: of the whole certificate or only of its public key.",
          "Ours here: REALITY compatibility with current Xray and a uTLS fork with recent browser fingerprints."
        ],
        iface: "tls.Config, tls.Dialer",
        src: ["core:common/tls/client.go#NewClientWithOptions", "core:common/tls/std_client.go#VerifyPinnedCertificate", "core:common/tls/reality_client.go", "core:common/tls/reality_client_version_lx.go"],
        inside: [
          { t: "ECH", d: "Encrypts the server name in the ClientHello. If the server rejects the key and sends a new one, the core repeats the handshake with it.", src: "core:common/tls/client.go#DialTLSContext" },
          { t: "Fragmentation and spoofing", d: "The node has the same techniques as a rule has for the app's TLS: the ClientHello is split, or a forged one goes before it.", src: "core:common/tls/client.go#wrapConn" },
          { t: "REALITY client version", d: "The client tells the server its version. By default we send one that current Xray accepts, otherwise a server may refuse the client as outdated.", src: "core:common/tls/reality_client_version_lx.go#realityDefaultClientVersion", lx: true }
        ]
      },
      {
        id: "transport.v2ray", title: "V2Ray transports",
        brief: "WebSocket, gRPC, HTTP, HTTPUpgrade, QUIC.",
        what: [
          "A layer between TLS and the proxy protocol: the byte stream is packed into messages of another protocol, so that the connection passes through a CDN and looks like regular web traffic.",
          "WebSocket and HTTPUpgrade open a separate connection to the server for each app connection. gRPC, HTTP over TLS and QUIC keep one connection and open a stream in it for each app connection."
        ],
        iface: "adapter.V2RayClientTransport",
        src: ["core:transport/v2ray/transport.go#NewClientTransport", "core:transport/v2raywebsocket", "core:transport/v2rayhttpupgrade", "core:transport/v2raygrpc", "core:transport/v2rayhttp/client.go", "core:transport/v2rayquic/client.go"]
      },
      {
        id: "transport.http", title: "HTTP client", lx: "part",
        brief: "One implementation of HTTP/2 and HTTP/3 for everything that travels inside HTTP.",
        what: [
          "The HTTP proxy, the V2Ray HTTP transport, the light gRPC client and the MASQUE tunnel share one HTTP/2 client. It keeps connections to the server and opens streams in them. A new connection is opened only when the existing ones have no room, and all who wait at that moment share one.",
          "Such a connection belongs to no single app connection: it outlives the one that caused it. If it goes through a group, a node change closes it."
        ],
        iface: "http2client.Client, http.Client",
        src: ["core:transport/http2client/client.go#Client", "core:transport/http2client/client.go#Open", "core:transport/http/client.go#DialContext"],
        inside: [
          { t: "Version choice", d: "The HTTP proxy and MASQUE start with the highest version allowed by the config and go down. After a failure HTTP/3 is set aside for five seconds, and longer with every new failure, up to five minutes.", src: "core:transport/http/client.go#markHTTP3Broken" },
          { t: "Connection rotation", d: "With connection_rotation_interval new streams move to a fresh connection after the set time. The old one closes when its last stream ends.", src: "core:transport/http2client/client_conn.go#rotateAt" },
          { t: "Leaving HTTP/3", d: "The client can be told not to use HTTP/3 until further notice. The MASQUE path probe needs this.", src: "core:transport/http/avoid_http3_lx.go#AvoidHTTP3Lx", lx: true }
        ]
      },
      {
        id: "transport.xhttp", title: "XHTTP", lx: true,
        brief: "The Xray transport: the stream is split into regular HTTP requests.",
        what: [
          "A transport compatible with XHTTP from Xray. The app's stream travels inside HTTP requests that look like the requests of a browser. Works over HTTP/1.1, HTTP/2 and HTTP/3; the version follows from the TLS settings. With TLS it is HTTP/2, unless alpn names another one."
        ],
        iface: "transport.type = xhttp",
        src: ["core:transport/v2rayxhttp/client.go#dialMode", "core:transport/v2rayxhttp/http_version.go#decideHTTPVersion", "core:transport/v2rayxhttp/packetup.go"],
        inside: [
          { t: "Modes", d: "packet-up: data to the server goes as separate requests, the reply as one long response. stream-up: one long request up and one response down. stream-one: both directions in one request. In auto mode REALITY gives stream-one, everything else packet-up.", src: "core:transport/v2rayxhttp/client.go#dialMode", lx: true },
          { t: "Connection pool", d: "XMUX decides how many requests share one HTTP connection and when to replace it: by the number of uses, by age, after several failures in a row.", src: "core:transport/v2rayxhttp/xmux.go#xmuxManager", lx: true },
          { t: "Headers", d: "By default the requests carry the headers of Chrome. A header from the config replaces the one with the same name, whatever the case of its letters. With its own User-Agent the Chrome set is not added at all.", src: "core:transport/v2rayxhttp/headers.go#applyDefaultHeaders", lx: true }
        ]
      },
      {
        id: "transport.mux", title: "Multiplexing",
        brief: "Many connections inside one.",
        what: [
          "The outbound keeps one connection to the server and opens a stream inside it for each app connection. This needs no new handshake with the server. UDP is carried over TCP when needed."
        ],
        iface: "mux.Client, uot",
        src: ["core:common/mux/client.go", "core:common/uot/router.go"]
      },
      {
        id: "transport.wg", title: "WireGuard device", lx: "part",
        brief: "Encryption of tunnel packets and the link to the socket.",
        what: [
          "The wireguard-go engine receives an IP packet, finds the peer whose allowed_ips contain the destination, encrypts the packet and sends it over UDP to the address of that peer. If no peer fits, the sender gets the reply that there is no route. In the reverse direction the engine decrypts: a packet of a forwarded flow returns to the TUN stack, and the rest goes to the tunnel's own stack.",
          "Each peer has its own queue, so a slow one does not hold up the others. After a change of the device's interface the engine opens a new socket and keeps the session.",
          "In our fork of the engine two cases are handled faster. WARP does not accept a session moved to another port and answers every packet with a refusal: the engine recognizes it and starts a new handshake at once, without waiting 15 seconds. If handshakes stay without an answer, the endpoint opens a new socket itself."
        ],
        iface: "wireguard.Endpoint, device",
        src: ["core:transport/wireguard/port.go#WritePackets", "core:transport/wireguard/device_peer_router.go#peerRouter", "core:transport/wireguard/endpoint.go#BindUpdate", "core:transport/wireguard/endpoint.go#SetGiveUpRebind", "core:transport/wireguard/client_bind.go"]
      }
    ]
  },
  {
    id: "dialer",
    hero: "Dialer",
    title: "Dialer and network",
    lead: "The last step: an OS socket on a network interface.",
    nodes: [
      {
        id: "dialer.new", title: "Dialer assembly",
        brief: "Each outbound gets its own dialer, assembled from its settings.",
        what: [
          "An outbound needs to connect to its server. For that a dialer is assembled for it at creation: either the default one or one that goes “through another outbound”, and on top of it domain resolution, if the server is given by name.",
          "Name resolution is added only for a direct dialer. Through another outbound the domain goes as it is, and the server of that outbound resolves it. An explicit domain_resolver of the node changes this."
        ],
        iface: "dialer.New(ctx, options) → N.Dialer",
        src: ["core:common/dialer/dialer.go#NewWithOptions"]
      },
      {
        id: "dialer.default", title: "Default dialer",
        brief: "Opens an OS socket that bypasses TUN.",
        what: [
          "The dialer creates an OS socket. The packets of this socket must not get back into TUN, otherwise a loop forms. With auto_detect_interface enabled the socket is bound to the device's default interface; on mobile platforms the platform itself protects it from capture. Another way is a routing mark (routing_mark).",
          "If the platform reports several networks at once, the dialer can try them in parallel or fall back to the next one: this is set by network_strategy.",
          "The socket settings from the config are applied here too: TCP Fast Open, timeouts, bind address. The bind address can be a prefix: then the dialer takes an address of the device from this prefix at each connection, and refuses if there is none."
        ],
        iface: "dialer.DefaultDialer: DialContext, ListenPacket",
        src: ["core:common/dialer/default.go#NewDefault", "core:common/dialer/default.go#DialContext", "core:common/dialer/default.go#localAddress", "core:common/sourceaddr/address.go#Lookup"]
      },
      {
        id: "dialer.detour", title: "Detour dialer",
        brief: "The detour field: connect to your server through another outbound.",
        what: [
          "Instead of an OS socket the dialer calls the specified outbound. This is how chains are built: the connection to the second node's server is opened through the first node.",
          "A group can stand in detour too. The group selects a node at each new connection to the server."
        ],
        iface: "dialer.DetourDialer",
        src: ["core:common/dialer/detour.go#DetourDialer"]
      },
      {
        id: "dialer.resolve", title: "Name resolution",
        brief: "If the server address is a domain, asks the DNS router.",
        what: [
          "A wrapper over the dialer: before connecting it resolves the domain through the core's DNS and tries the addresses it got. A direct dialer tries IPv4 and IPv6 in parallel, a detour dialer goes through them one after another.",
          "The DNS server for this is taken from the node's domain_resolver, otherwise from the common setting in route."
        ],
        iface: "dialer.ResolveDialer",
        src: ["core:common/dialer/resolve.go#NewResolveDialer", "core:common/dialer/dialer.go#NewDNSQueryOptions"]
      },
      {
        id: "dialer.network", title: "Network manager",
        brief: "Watches the device's interfaces.",
        what: [
          "The manager knows which interface is the default one now and watches for a network change: Wi-Fi switched to mobile, an interface appeared or disappeared. On this signal the manager closes all sockets opened by the default dialer and notifies the components: outbounds reset their transports and multiplex sessions, the TUN stack resets its flow table, WireGuard recreates its socket, groups test their nodes.",
          "If no interface is left, the manager puts the core on pause: tunnels stop their timers. When the network returns, it wakes the core and sends the same signal.",
          "The manager also holds the host port: through it the core hands packets back to the OS. The TUN inbound with the core's own stack registers the port, and tunnels use it to deliver packets to programs on the device."
        ],
        iface: "adapter.NetworkManager",
        src: ["core:route/network.go#NetworkManager", "core:route/network.go#ResetNetwork", "core:route/network.go#RegisterHostPort"]
      },
      {
        id: "dialer.lxdetour", title: "lx.detour", lx: true,
        brief: "Rules for nodes that work through another node.",
        what: [
          "When a node goes through a detour, its socket settings are not applied. This is how upstream works; we show it in the effective config. The lx.detour block itself does two things."
        ],
        iface: "lx.detour",
        src: ["core:box_lx_detour.go#withoutIgnoredUnderDetour", "core:option/lx_detour.go"],
        inside: [
          { t: "MTU of nested tunnels", d: "Before the nodes are created, the core walks the detour links and reduces the packet size of each inner tunnel so that it fits into the outer one. For a group the smallest value of its nodes counts, for MASQUE over HTTP/3 no more than 1408.", src: "core:common/lxmtu/graph.go#Align", lx: true },
          { t: "TLS techniques that need a socket", d: "Such a node has no OS socket of its own to the server, so ClientHello fragmentation by segments, tls_spoof and kTLS are skipped, and Apple's system TLS is replaced with the regular one. Splitting into TLS records stays.", src: "core:common/tls/lx_detour_lx.go#lxDetourDecide", lx: true }
        ]
      }
    ]
  }
);
