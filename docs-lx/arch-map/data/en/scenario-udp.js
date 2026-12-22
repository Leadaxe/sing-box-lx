// Scenario: a QUIC (UDP) flow from an app through TUN to a proxy group.
ARCHMAP.scenarios.push({
  id: "udp",
  title: "UDP and QUIC",
  lead: "The browser opens the same site over HTTP/3. This is UDP: there is no handshake, and the very first packet carries data.",
  config: [
    "inbounds: tun-in = tun, default stack",
    "route.rules:",
    "  0: { action: sniff }",
    "  1: { protocol: dns, action: hijack-dns }",
    "  2: { domain_suffix: example.com, outbound: proxy }",
    "route.final: direct",
    "outbounds: proxy = urltest [node-a, node-b]"
  ],
  fields: ["Inbound", "Network", "Destination", "Protocol", "Domain", "Rule", "Outbound", "Timeout"],
  steps: [
    {
      node: "world.app",
      title: "The first QUIC packet",
      text: [
        "The browser sends a QUIC Initial packet to 93.184.215.14, port 443. Unlike TCP, it already carries data: a ClientHello with the server name, encrypted with a key that is computed from the packet itself."
      ],
      wire: [["IP", "172.19.0.1 → 93.184.215.14"], ["UDP", ":50411 → :443"], ["QUIC", "Initial · ClientHello"]]
    },
    {
      node: "stack.dispatcher",
      title: "A new flow",
      text: [
        "The packet is read from TUN, and the table has no flow for it. The stack holds the packet and requests a verdict, passing the packet itself."
      ],
      src: ["tun:flow_dispatch.go#judge"]
    },
    {
      node: "route.prematch",
      title: "Sniffing on the first packet",
      text: [
        "Here UDP differs from TCP. The sniff rule can run right away: the first packet carries data. The router learns the protocol and the domain before the connection is assembled and continues down the rules. If one packet is not enough for the sniffer, the answer is “continue” right away.",
        "Rule 2 matches and leads to the proxy group. The router resolves the group down to a node and checks whether it accepts IP packets. A vless node does not, so the answer is “continue”."
      ],
      src: ["core:route/route.go#PreMatch", "core:common/sniff/sniff.go#PeekPacket", "core:route/route.go#preMatchFlow"]
    },
    {
      node: "stack.terminate",
      title: "Packet connection",
      text: [
        "The verdict is Accept. UDP has no connections, so the stack creates its own: all packets from one app address and port count as one packet connection, wherever they go. This is the default; the udp_mapping setting changes the mode. The inbound receives the packet connection and creates the metadata."
      ],
      src: ["tun:stack_go_udp.go", "core:protocol/tun/inbound.go#NewPacketConnectionEx"],
      set: { "Inbound": "tun-in (tun)", "Network": "udp", "Destination": "93.184.215.14:443" }
    },
    {
      node: "sniff.packet",
      title: "The sniffer reads packets",
      text: [
        "In the full rule matching sniff runs again, this time over the packet connection. The QUIC sniffer decrypts the Initial and extracts the server name. If the ClientHello did not fit into one packet, the sniffer waits for the next ones.",
        "The packets that were read are kept and go to the server first."
      ],
      src: ["core:route/route.go#actionSniff", "core:common/sniff/quic.go"],
      set: { "Protocol": "quic", "Domain": "example.com" }
    },
    {
      node: "route.rules",
      title: "Rule 2: the domain matched",
      text: [
        "From here it goes as in TCP: the domain rule, the outbound proxy, resolution stops at the group, trackers start tracking the connection.",
        "If the rule refused the flow, the router would remember it for 30 seconds after the last attempt. A browser repeats QUIC with packets that may no longer carry the name; the repeat is refused by the same rule."
      ],
      src: ["core:route/route.go#routePacketConnection", "core:route/group_resolve_lx.go#resolveOutboundLx", "core:route/udp_refusal_lx.go#rememberRefusalLx"],
      set: { "Rule": "2: domain_suffix=example.com → route(proxy)", "Outbound": "proxy (urltest)" },
      lx: "part"
    },
    {
      node: "conn.packet",
      title: "The manager opens a packet socket",
      text: [
        "The manager asks the outbound for a packet socket, not a stream. The group selects a node, the node opens a connection to its server and carries the UDP packets inside it."
      ],
      src: ["core:route/conn.go#NewPacketConnection", "core:protocol/group/urltest.go#ListenPacket"]
    },
    {
      node: "net.proxy",
      title: "UDP inside the connection to the server",
      text: [
        "What travels over the network is not UDP to example.com but the node's connection to its server. The server unpacks the packets and sends them to the destination address as ordinary UDP."
      ],
      wire: [["IP", "device → node-a server"], ["TCP", ":443"], ["TLS", "to the node-a server"], ["VLESS", "UDP → 93.184.215.14:443"], ["QUIC", "Initial · ClientHello"]]
    },
    {
      node: "conn.nat",
      title: "The address in reply packets",
      text: [
        "The node's server returns the replies. The browser expects them from 93.184.215.14:443 and drops a packet from any other address. If the core sent to a different address than the one the browser named, the manager rewrites the source address in the replies back. In this scenario the addresses are the same, and no rewriting is needed."
      ],
      src: ["core:route/conn.go#NewPacketConnection"]
    },
    {
      node: "conn.packet",
      title: "Relay and timeout",
      text: [
        "If the two sides can be joined directly, the core hands the copying over to a faster path (splice). Otherwise two packet copy loops start. UDP has no close, so the manager watches for idleness. The timeout comes from the rule if the rule set one. Otherwise it is chosen by the protocol that the sniffer detected or that was guessed from the port number.",
        "When there are no packets for longer than the timeout, the connection is closed on both sides, and the stack removes the flow from the table."
      ],
      src: ["core:route/splice.go#packetTimeout", "core:route/conn.go#packetConnectionCopy", "core:route/splice.go#splicePacketConnection"],
      set: { "Timeout": "by protocol quic" }
    }
  ]
});
