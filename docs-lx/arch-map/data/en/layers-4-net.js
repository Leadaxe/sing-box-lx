// The zone below the core: the network and the servers.
ARCHMAP.layers.push({
  id: "net",
  zone: "outside",
  zoneTitle: "Network · not our code",
  hero: "Network",
  title: "Network",
  lead: "What lies outside the device.",
  nodes: [
    {
      id: "net.iface", title: "Network interface",
      brief: "Wi-Fi, mobile network, cable: the device's real way out.",
      what: [
        "Packets of the core's own sockets leave through here. If the interface changes, the core's network manager learns about it from the OS (on Android, from the app) and closes the connections opened through the previous interface."
      ]
    },
    {
      id: "net.dns", title: "DNS server",
      brief: "An external server to which the core forwards DNS queries.",
      what: [
        "A server from the dns.servers section of the config. A query to it can go directly or through any outbound."
      ]
    },
    {
      id: "net.proxy", title: "Node server",
      brief: "A proxy server: it accepts the core's connection and connects to the destination address itself.",
      what: [
        "To the network between the device and the server this is a single encrypted connection. Only the server sees where the traffic actually goes."
      ]
    },
    {
      id: "net.peer", title: "Tunnel server",
      brief: "The other side of WireGuard, MASQUE, OpenVPN, OpenConnect, IKEv2, SSTP; for Tailscale, another device of the same network.",
      what: [
        "Receives encrypted IP packets, decrypts them and releases them into its own network. It returns replies along the same path."
      ]
    },
    {
      id: "net.site", title: "Destination address",
      brief: "The site or service the app was reaching.",
      what: [
        "Sees a connection that came from the node server or the tunnel server, not from the device."
      ]
    }
  ]
});
