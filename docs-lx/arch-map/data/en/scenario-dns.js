// Scenario: a DNS query of an app answered with a fake address, then the connection to it.
ARCHMAP.scenarios.push({
  id: "dns",
  title: "DNS and fakeip",
  lead: "An app asks for the address of example.com. The core answers itself and at once, with a fake address, and recalls the real domain when the app starts a connection.",
  config: [
    "inbounds: tun-in = tun, address 172.19.0.1, auto_route",
    "dns.servers:",
    "  fake   = fakeip, range 198.18.0.0/15",
    "  remote = https, through outbound proxy",
    "dns.rules:",
    "  0: { query_type: [A, AAAA], server: fake }",
    "dns.final: remote",
    "route.default_domain_resolver: remote",
    "route.rules:",
    "  0: { action: sniff }",
    "  1: { protocol: dns, action: hijack-dns }",
    "  2: { domain_suffix: example.com, outbound: proxy }"
  ],
  passTitle: "What the core knows about the query and the connection",
  fields: ["Query", "Process", "DNS rule", "Server", "Answer", "Destination", "FakeIP"],
  steps: [
    {
      node: "world.resolver",
      title: "The app asks for an address",
      text: [
        "The browser asks the OS to resolve example.com. The OS sends a DNS query to the server from the network settings. With the tunnel up, this is an address inside TUN, and the packet goes the same way as all other traffic."
      ],
      wire: [["IP", "172.19.0.1 → 172.19.0.2"], ["UDP", ":38110 → :53"], ["DNS", "A example.com ?"]],
      set: { "Query": "A example.com" }
    },
    {
      node: "inbound.tun",
      title: "Verdict: this is DNS",
      text: [
        "The stack sees a new flow and requests a verdict. The query goes to the DNS address of the tunnel itself, the one after the TUN address. For it the TUN inbound answers itself, without asking the router: the verdict is HijackDNS.",
        "If the app had queried another server, for example 8.8.8.8, the router would have given the verdict: sniff on the first packet detects the dns protocol, rule 1 matches, the action is hijack-dns."
      ],
      src: ["core:protocol/tun/inbound.go#judgeFlowLx", "core:route/route.go#PreMatch"]
    },
    {
      node: "stack.verdict",
      title: "HijackDNS: no connection needed",
      text: [
        "The stack does not assemble a connection from the query. It hands the packet payload to the inbound together with an object through which the answer can be written."
      ],
      src: ["tun:flow_dns.go", "core:protocol/tun/inbound.go#NewDNSPacket"]
    },
    {
      node: "dns.hijack",
      title: "The query goes to the built-in DNS",
      text: [
        "The router parses the query, finds the app that owns it and hands the query to the DNS router.",
        "Handling runs in a separate goroutine. The call came from the packet read loop, and waiting for the server's answer there is not allowed: all traffic would stop. This is our insert. No more than 256 queries run at once. The core drops the excess ones, and the app repeats them itself."
      ],
      src: ["core:route/dns.go#HijackDNSPacket"],
      set: { "Process": "com.android.chrome" },
      lx: "part"
    },
    {
      node: "dns.router",
      title: "DNS rules",
      text: [
        "DNS has its own list of rules. A query of type A matches rule 0, which names the server fake."
      ],
      src: ["core:dns/router.go#ExchangeAsync", "core:dns/router.go#walkDNSRules"],
      set: { "DNS rule": "0: query_type=A → fake", "Server": "fake (fakeip)" }
    },
    {
      node: "dns.fakeip",
      title: "Fake address",
      text: [
        "The fakeip server contacts nothing. It takes the next free address from its range, remembers the “address, domain” pair and answers with this address. The pair is stored before the answer goes out: when the app comes with this address, the domain is already in the table. A repeated query about example.com gets the same address."
      ],
      src: ["core:dns/transport/fakeip/fakeip.go#Exchange", "core:dns/transport/fakeip/store.go#Create"],
      set: { "Answer": "198.18.0.5 (instead of the real address)" }
    },
    {
      node: "world.tunif",
      title: "The answer returns to the app",
      text: [
        "The router writes the answer, the stack wraps it in a UDP packet and writes it to TUN. For the OS this is the answer of a DNS server. Not a single packet left the device in the process."
      ],
      src: ["core:route/dns.go#writeDNSPacketResponse"],
      wire: [["IP", "172.19.0.2 → 172.19.0.1"], ["UDP", ":53 → :38110"], ["DNS", "example.com A 198.18.0.5"]]
    },
    {
      node: "world.app",
      title: "A connection to the fake address",
      text: [
        "The browser opens a connection to 198.18.0.5, port 443. No such server exists, but the packet reaches TUN, and the stack assembles a connection as in the TCP scenario."
      ],
      wire: [["IP", "172.19.0.1 → 198.18.0.5"], ["TCP", "SYN :51240 → :443"]],
      set: { "Destination": "198.18.0.5:443" }
    },
    {
      node: "route.prepare",
      title: "The router restores the domain",
      text: [
        "Before rule matching the router looks up the destination address in the fakeip table. The address is found: the destination in the metadata is replaced with the domain, and the fake address is kept separately.",
        "The domain is known before sniffing and does not depend on whether the app encrypts the server name."
      ],
      src: ["core:route/route.go#prepareMatchMetadata", "core:dns/transport/fakeip/store.go#Lookup"],
      set: { "Destination": "example.com:443", "FakeIP": "yes, original address 198.18.0.5" }
    },
    {
      node: "outbound.proxy",
      title: "The domain goes to the node's server",
      text: [
        "The domain rule selects the proxy group. The node passes its server the domain, not an address, and the server resolves it. No DNS query about example.com left the device."
      ],
      src: ["core:route/route.go#matchRule"],
      wire: [["IP", "device → node-a server"], ["TCP", ":443"], ["TLS", "to the node-a server"], ["VLESS", "→ example.com:443"]]
    },
    {
      node: "dialer.resolve",
      title: "If the outbound is direct",
      text: [
        "A domain does not suit the direct outbound: a socket needs an address. Then the core resolves the domain itself, with an internal query to the DNS router.",
        "The DNS server for such queries is named by default_domain_resolver, here it is remote, and the DNS rules are not asked. If a query of the core does go through the rules, those that lead to fakeip are skipped: the core needs a real address."
      ],
      src: ["core:common/dialer/resolve.go#NewResolveDialer", "core:dns/router.go#Lookup", "core:common/dialer/dialer.go#NewDNSQueryOptions", "core:dns/router.go#resolveDNSRoute"],
      set: { "Server": "remote (https)" }
    },
    {
      node: "dns.transports",
      title: "The real query",
      text: [
        "The https transport opens a connection to the DNS server through its dialer and sends the query. In this config the connection goes through the outbound proxy. The answer goes into the cache."
      ],
      src: ["core:dns/transport/https.go", "core:dns/client.go#Exchange"],
      wire: [["IP", "device → node-a server"], ["TLS", "to the node-a server"], ["VLESS", "→ DNS server :443"], ["HTTPS", "DNS query A example.com"]]
    },
    {
      node: "net.dns",
      title: "The DNS server answers",
      text: [
        "The external server returns the real addresses. The core connects to one of them directly."
      ],
      set: { "Answer": "93.184.215.14" }
    }
  ]
});
