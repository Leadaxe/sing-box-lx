// Scenario: a packet from a tunnel peer addressed to the tunnel's own address.
ARCHMAP.scenarios.push({
  id: "peer",
  title: "A connection from a tunnel",
  lead: "Another peer of the WireGuard network reaches a program that listens on a port on this device. The path runs in the opposite direction: from the network into the core and out, to the app.",
  config: [
    "inbounds: tun-in = tun, address 172.19.0.1, default stack",
    "endpoints: wg-out = wireguard, address in the tunnel 10.7.0.2",
    "route.rules:",
    "  0: { inbound: wg-out, port: 8080, outbound: direct }",
    "  1: { inbound: wg-out, action: reject }",
    "peer: 10.7.0.9",
    "a program on the device listens on port 8080"
  ],
  passTitle: "What the stack knows about the flow",
  fields: ["Verdict", "Source in the packet", "Destination in the packet", "What the program sees"],
  steps: [
    {
      node: "net.peer",
      title: "A packet from a peer",
      text: [
        "The peer with address 10.7.0.9 connects to 10.7.0.2, port 8080. Its packet arrives at the device encrypted, inside UDP."
      ],
      wire: [["IP", "tunnel server → device"], ["UDP", ":51820"], ["WireGuard", "encrypted"], ["IP", "10.7.0.9 → 10.7.0.2"], ["TCP", "SYN :33000 → :8080"]]
    },
    {
      node: "transport.wg",
      title: "Decryption",
      text: [
        "The WireGuard engine decrypts the packet and checks that the source address belongs to this peer according to its allowed_ips. Then it passes the packet to the tunnel's network stack. The tunnel has its own stack, separate from the stack of the TUN inbound."
      ],
      src: ["core:transport/wireguard/device_stack.go"],
      wire: [["IP", "10.7.0.9 → 10.7.0.2"], ["TCP", "SYN :33000 → :8080"]],
      set: { "Source in the packet": "10.7.0.9:33000", "Destination in the packet": "10.7.0.2:8080" }
    },
    {
      node: "inbound.endpoint",
      title: "The endpoint gives a verdict",
      text: [
        "The tunnel's stack asks the endpoint for a verdict, the same way the device's stack asks the TUN inbound. The endpoint first checks whether the address is its own. It is: the packet is addressed to the device itself."
      ],
      src: ["core:protocol/wireguard/endpoint.go#JudgeFlow"]
    },
    {
      node: "dialer.network",
      title: "Is there a way out to the device",
      text: [
        "The endpoint asks the network manager for the host port. The TUN inbound registers it at start: through this port the core hands packets back to the OS. The config has a TUN inbound, so the port is found."
      ],
      src: ["core:adapter/host.go#JudgeHostFlow", "core:route/network.go#RegisterHostPort"]
    },
    {
      node: "route.rules",
      title: "The rules decide whether to let the peer in",
      text: [
        "The rules decide whether to let the peer reach the device. The inbound for them is wg-out, the destination is 127.0.0.1 with the same port: that is how a program on the device is seen. Rule 0 matches and leads to direct, so the packet may pass.",
        "If no rule had matched, the packet would pass too, unless route.final leads to block. A reject rule answers the peer with a refusal right here: in this config that is what happens to every other port."
      ],
      src: ["core:adapter/host_ingress_lx.go#judgeHostIngressLx", "core:route/host_ingress_lx.go#JudgeHostIngressLx", "core:route/host_ingress_lx.go#hostIngressDeliverLx"],
      lx: true
    },
    {
      node: "stack.verdict",
      title: "Verdict Flow to the host port",
      text: [
        "The verdict is to forward as packets, the port is the device's TUN, the new destination is the address of the TUN interface with the same port number."
      ],
      src: ["core:adapter/host.go#JudgeHostFlow"],
      set: { "Verdict": "Flow → host port" }
    },
    {
      node: "stack.nat",
      title: "Destination rewriting",
      text: [
        "The program on the device does not listen on the tunnel address: the OS knows nothing about it. So the destination address in the packet is changed to the address of the TUN interface. This is DNAT.",
        "The source address does not change: the host port is a special case, and address rewriting is disabled for it. The source port number usually stays the same too; the stack replaces it only if that number is already taken."
      ],
      src: ["tun:flow_dispatch.go#createFlow", "tun:flow_nat.go#routed"],
      wire: [["IP", "10.7.0.9 → 172.19.0.1"], ["TCP", "SYN :33000 → :8080"]],
      set: { "Destination in the packet": "172.19.0.1:8080" }
    },
    {
      node: "world.tunif",
      title: "The packet goes out to the OS",
      text: [
        "The packet is written to the TUN interface. If it is larger than the MTU of this interface, the stack first splits it. The OS accepts it as if it came from the network and delivers it to the program listening on port 8080."
      ]
    },
    {
      node: "world.app",
      title: "The program sees the real peer",
      text: [
        "The program receives a connection from 10.7.0.9, the peer's real address. Replies go back along the same path, with the reverse rewriting.",
        "The flow shows in the list of connections with the rule and the outbound that let it in. No connection was assembled for it."
      ],
      set: { "What the program sees": "connection from 10.7.0.9" }
    },
    {
      node: "inbound.endpoint",
      title: "Fallback path: through a connection",
      text: [
        "If the config has no TUN inbound with the core's own stack, there is no host port either. The packets also cannot be passed as they are if the rule leads to another outbound, changes the destination, or needs a name that only the sniffer can find out. Then the verdict is Accept: the tunnel's stack assembles a connection, and the endpoint hands it to the router after replacing the destination address with 127.0.0.1.",
        "The connection passes the rules as one that came from the inbound wg-out. If the rules or route.final lead to direct, direct connects to the local port."
      ],
      src: ["core:adapter/host.go#JudgeHostFlow", "core:route/host_ingress_lx.go#hostIngressAcceptLx", "core:protocol/wireguard/endpoint.go#NewConnectionEx", "core:route/route.go#routeConnection"],
      set: { "Verdict": "Accept → router", "Destination in the packet": "127.0.0.1:8080", "What the program sees": "connection from 127.0.0.1" }
    },
    {
      node: "route.prematch",
      title: "A packet not to its own address",
      text: [
        "A peer can use the device as a gateway and send packets to other addresses. The endpoint takes such a flow through the router's rules: the inbound is wg-out, and the rest is the same as for traffic from TUN. It can leave into another tunnel as packets, or be assembled into a connection and sent through a proxy."
      ],
      src: ["core:protocol/wireguard/endpoint.go#JudgeFlow", "core:adapter/router.go#JudgeFlow"]
    }
  ]
});
