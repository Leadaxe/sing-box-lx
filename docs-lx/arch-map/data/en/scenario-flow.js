// Scenario: a TCP flow forwarded into a tunnel packet by packet, with address rewriting.
ARCHMAP.scenarios.push({
  id: "flow",
  title: "Packets into a tunnel: NAT",
  lead: "An application contacts a server in a WireGuard network. The core does not assemble a connection. It forwards the packets into the tunnel and rewrites the addresses in them.",
  config: [
    "inbounds: tun-in = tun, address 172.19.0.1, default stack",
    "endpoints: wg-out = wireguard, address in the tunnel 10.7.0.2",
    "route.rules:",
    "  0: { ip_cidr: 10.20.0.0/16, outbound: wg-out }",
    "  1: { action: sniff }",
    "  …"
  ],
  passTitle: "What the stack knows about the flow",
  fields: ["Verdict", "Port", "Source in the packet", "Destination in the packet", "Forward rule", "Reverse rule"],
  steps: [
    {
      node: "world.app",
      title: "A packet to a server in the tunnel",
      text: [
        "An SSH client connects to 10.20.0.5, port 22. The first packet enters the TUN."
      ],
      wire: [["IP", "172.19.0.1 → 10.20.0.5"], ["TCP", "SYN :40000 → :22"]],
      set: { "Source in the packet": "172.19.0.1:40000", "Destination in the packet": "10.20.0.5:22" }
    },
    {
      node: "stack.dispatcher",
      title: "A new flow",
      text: [
        "The flow is not in the table. The stack holds the packet and asks for a verdict. The question is asked aside: packets of other flows do not wait for the answer."
      ],
      src: ["tun:flow_dispatch.go#hold", "tun:flow_dispatch.go#judge"]
    },
    {
      node: "route.prematch",
      title: "A rule by address decides at once",
      text: [
        "Rule 0 matches the destination address. The address is in the first packet, so the rule matches and leads to wg-out.",
        "The rule stands above sniff for a reason. If the router reached sniff first, it would answer 'continue', and the flow would go through connection assembly."
      ],
      src: ["core:route/route.go#PreMatch"]
    },
    {
      node: "outbound.flow",
      title: "The outbound agrees to accept packets",
      text: [
        "The router checks whether the outbound implements the packet interface and asks whether it is ready to accept a flow to this address. The WireGuard endpoint answers 'yes'.",
        "If the rule led to a group, the router would first ask the group for its current node and put the question to that node."
      ],
      src: ["core:route/route.go#resolveOutbound", "core:route/route.go#preMatchFlow", "core:protocol/wireguard/endpoint.go#PreMatchFlow"]
    },
    {
      node: "stack.verdict",
      title: "The Flow verdict",
      text: [
        "The stack receives the Flow verdict and the port, which is the wg-out endpoint. No connection will be assembled."
      ],
      src: ["core:adapter/router.go#JudgeFlow"],
      set: { "Verdict": "Flow", "Port": "wg-out" }
    },
    {
      node: "stack.nat",
      title: "The stack prepares address rewriting",
      text: [
        "The server in the tunnel expects packets from the tunnel address, but the packet carries the address of the device's TUN. The stack asks the port for its address and reserves a port number on it for this flow: it tries the application's port number first and takes another one only if it is busy.",
        "Two rules are prepared at once: the forward rule for the application's packets and the reverse rule for the replies.",
        "For UDP, all packets of one application socket by default leave from one port number, whichever servers they go to. If there is no free number left, the flow is refused."
      ],
      src: ["tun:flow_dispatch.go#createFlow", "tun:flow_nat.go#reserve"],
      set: { "Forward rule": "source → 10.7.0.2:40000", "Reverse rule": "destination → 172.19.0.1:40000" }
    },
    {
      node: "stack.nat",
      title: "And if the rule changes the destination",
      text: [
        "If the rule had override_address: 10.20.0.9, the verdict would carry a new destination. Then the forward rule would also change the destination address, and the reverse rule would restore the original address 10.20.0.5 in the replies. This is DNAT: the application thinks it talks to one server, while the packets go to another."
      ],
      src: ["core:route/route.go#applyRouteOptionsOverride", "tun:flow_dispatch.go#createFlow"]
    },
    {
      node: "stack.nat",
      title: "The packet is rewritten",
      text: [
        "The forward rule is applied to the held packet and to all the following ones. The source address changes, and the checksums are brought in line. In handshake packets the MSS is also lowered to fit the tunnel MTU.",
        "If a packet is still larger than the MTU, the stack cuts TCP into smaller segments and IPv4 into fragments. Otherwise the sender gets the reply that the packet is too big. Fragments that come from the application follow the first one of them."
      ],
      src: ["tun:flow_dispatch.go#relayFlow", "tun:flow_fragment.go#fragmentTable", "tun:flow_rewrite.go#applyRewrite", "tun:flow_rewrite.go#clampTCPMSS"],
      wire: [["IP", "10.7.0.2 → 10.20.0.5"], ["TCP", "SYN :40000 → :22"]],
      set: { "Source in the packet": "10.7.0.2:40000" }
    },
    {
      node: "outbound.sleep",
      title: "The tunnel wakes up",
      text: [
        "The stack hands the packets to the port. If the tunnel was suspended for idleness, the endpoint first brings it up and only then passes the packets on; a tunnel that was taken apart completely is assembled again. This is our insert."
      ],
      src: ["core:protocol/wireguard/endpoint.go#WritePackets"],
      lx: true
    },
    {
      node: "transport.wg",
      title: "Encryption",
      text: [
        "The WireGuard engine finds the peer whose allowed_ips contain 10.20.0.5. If there is none, the application gets the reply that there is no route.",
        "The engine encrypts the whole IP packet and sends it as a UDP packet to the address of the tunnel server. The socket for this is opened by the core's ordinary dialer, bypassing the TUN."
      ],
      src: ["core:transport/wireguard/port.go#WritePackets", "core:transport/wireguard/endpoint.go", "core:transport/wireguard/client_bind.go"],
      wire: [["IP", "device → tunnel server"], ["UDP", ":51820"], ["WireGuard", "encrypted"], ["IP", "10.7.0.2 → 10.20.0.5"], ["TCP", "SYN :40000 → :22"]]
    },
    {
      node: "net.peer",
      title: "The tunnel server",
      text: [
        "The server decrypts the packet and delivers it to 10.20.0.5. The reply comes back the same way."
      ]
    },
    {
      node: "stack.port",
      title: "The return path",
      text: [
        "The endpoint hands the decrypted replies to the stack through the return channel. The stack subscribed to it when it first saw this port."
      ],
      src: ["tun:flow.go#Return", "tun:flow_dispatch.go#natFor"],
      wire: [["IP", "10.20.0.5 → 10.7.0.2"], ["TCP", "SYN-ACK :22 → :40000"]]
    },
    {
      node: "stack.nat",
      title: "Reverse rewriting",
      text: [
        "The stack finds the flow by the addresses and ports of the packet and applies the reverse rule. The packet is written to the TUN, and the SSH client gets a reply from the address it contacted."
      ],
      src: ["tun:flow_nat.go#lookup", "tun:flow_rewrite.go#applyRewrite"],
      wire: [["IP", "10.20.0.5 → 172.19.0.1"], ["TCP", "SYN-ACK :22 → :40000"]],
      set: { "Source in the packet": "10.20.0.5:22", "Destination in the packet": "172.19.0.1:40000" }
    },
    {
      node: "route.trackers",
      title: "Accounting without a connection",
      text: [
        "The flow shows in the list of connections although it was never a connection: together with the verdict the router passed counters to the stack, and the stack reports every packet and the close to them.",
        "TCP is not sniffed on this path, and there is no connection manager. The flow closes when the stack sees the TCP termination, when the idle timeout expires or when the network changes. If the node was selected by a group, a node change in it can close the flow too."
      ],
      src: ["core:route/flow_tracker.go#newFlowInterrupter", "tun:flow_dispatch.go#ResetNetwork", "core:route/route.go#preMatchFlow", "tun:flow.go#FlowTracker"]
    }
  ]
});
