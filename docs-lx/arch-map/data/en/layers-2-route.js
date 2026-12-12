// Layers 4-6: routing, DNS, groups.
ARCHMAP.layers.push(
  {
    id: "route",
    hero: "Router",
    title: "Routing",
    lead: "Decides which outbound a connection goes through.",
    nodes: [
      {
        id: "route.entry", title: "Router entry point",
        brief: "One entry point for connections from all inbounds.",
        what: [
          "Any inbound that receives a connection calls one of two router methods: one for a byte stream (TCP), one for packets (UDP). From there the path does not depend on where the connection came from.",
          "The router does not forward data. It makes a decision, writes it into the metadata and hands the connection to whoever will serve it."
        ],
        iface: "adapter.ConnectionRouterEx: RouteConnectionEx, RoutePacketConnectionEx",
        src: ["core:route/route.go#routeConnection", "core:route/route.go#routePacketConnection"],
        inside: [
          { t: "DNS from TUN: no rules", d: "A connection to the DNS hijack address goes straight to the built-in DNS and skips rule matching.", src: "core:route/dns.go#hijackDNSStream" },
          { t: "Rule matching", d: "Returns a rule with a final action, or nothing.", src: "core:route/route.go#matchRule" },
          { t: "Outbound selection", d: "With a rule: the outbound it names. Without a rule: the default outbound (route.final).", src: "core:route/route.go#routeConnection" },
          { t: "Group resolution", d: "If the outbound is a group, the router builds the chain down to the final node.", src: "core:route/group_resolve_lx.go#resolveOutboundLx", lx: true },
          { t: "Accounting", d: "Trackers wrap the connection to count traffic and show it in the connection list.", src: "core:common/trafficcontrol/tracker.go#RoutedConnection" },
          { t: "Handoff", d: "The connection goes to the connection manager together with the selected outbound.", src: "core:route/conn.go#NewConnection" }
        ]
      },
      {
        id: "route.prepare", title: "Metadata enrichment",
        brief: "Process, network neighbor, domain by fakeip: before the first rule.",
        what: [
          "Before rule matching the router adds to the metadata what it can learn without reading data: which process opened the connection, and the MAC address and name of the device on the local network.",
          "fakeip is also resolved here: if the destination address is a fake address issued by the core, it is replaced with the domain it was issued for. If the address is real, dns.reverse_mapping is enabled and the core recently answered an app's DNS query with this address, the domain is taken from the reverse mapping table."
        ],
        iface: "prepareMatchMetadata",
        src: ["core:route/route.go#prepareMatchMetadata", "core:route/process_cache.go#searchProcessInfo"]
      },
      {
        id: "route.rules", title: "Rule matching", lx: "part",
        brief: "Rules are checked in order. Some actions add to the metadata, others end the matching.",
        what: [
          "A rule is a condition and an action. The router goes down the list from top to bottom and runs the action of every rule whose condition matches the metadata.",
          "There are two kinds of actions. Non-final actions (sniff, resolve, route-options) change the metadata, and matching continues: the following rules see the updated metadata. Final actions (route, reject, hijack-dns) stop the matching.",
          "So the order of rules matters: a domain rule matches only after a rule with the sniff action."
        ],
        iface: "matchRule → (selectedRule, buffers)",
        src: ["core:route/route.go#matchRule", "core:route/rule/rule_action.go"],
        inside: [
          { t: "Does the condition match", d: "The rule compares its fields with the metadata.", src: "core:route/rule/rule_default.go" },
          { t: "Hit counter", d: "Our addition: the core counts how many times each rule matched.", src: "core:route/rule_hits_lx.go#countRuleHit", lx: true },
          { t: "Route options", d: "override_address and override_port change the destination address in the metadata. The previous address is kept.", src: "core:route/route.go#applyRouteOptionsOverride" },
          { t: "sniff", d: "Read the first bytes, write the protocol and domain into the metadata. Matching continues.", src: "core:route/route.go#actionSniff" },
          { t: "resolve", d: "Resolve the domain to addresses through DNS. Matching continues.", src: "core:route/route.go#actionResolve" },
          { t: "route, reject, hijack-dns", d: "Final actions. Matching stops and the rule is returned to the caller.", src: "core:route/route.go#matchRule" },
          { t: "bypass", d: "With a named outbound it is final. Without an outbound, matching continues.", src: "core:route/route.go#matchRule" }
        ]
      },
      {
        id: "route.ruleset", title: "Conditions and rule sets", lx: "part",
        brief: "Domain, address, port, process, protocol, network, and ready-made sets.",
        what: [
          "Each condition field is a separate item with its own check. A rule set (rule-set) is an external list of conditions, a local file or one downloaded from a URL, that a rule refers to by name."
        ],
        iface: "adapter.Rule, adapter.RuleSet",
        src: ["core:route/rule/rule_default.go", "core:route/rule/rule_set.go", "core:route/rule/rule_set_local_lx.go"]
      },
      {
        id: "route.prematch", title: "Verdict on the first packet",
        brief: "The same rule matching, but for a packet, before the connection is assembled.",
        what: [
          "The TUN stack asks the router about a new flow before the connection is assembled. The router goes through the same rules with metadata built from one packet and answers whether the fate of the flow can be decided right now.",
          "If a rule leads to an outbound that accepts IP packets, the router answers 'forward as packets' and passes the new destination if the rule changed it. If there is not enough data for a decision (for example, a domain is needed and the first TCP packet carries no data), the answer is 'continue', and the stack assembles the connection the usual way.",
          "A reject rule also takes effect here: the flow is rejected before a connection is assembled.",
          "For TCP the sniff action cannot run at this stage: the first packet carries no data. So when the router meets a matching sniff rule, it answers 'continue' right away. A rule that must send TCP into a tunnel as packets is placed above sniff."
        ],
        iface: "Router.PreMatch(metadata, firstPacket) → PreMatchResult",
        src: ["core:route/route.go#PreMatch", "core:route/route.go#preMatchFlow", "core:adapter/router.go#JudgeFlow"]
      },
      {
        id: "route.resolve", title: "Group resolution", lx: "part",
        brief: "The outbound in a rule can be a group. Who selects the node?",
        what: [
          "Upstream resolves the chain of groups right in the router: it asks each group for its current node and hands the connection to the final node.",
          "Our urltest group selects a node for each connection separately and can retry on another node. So we stop the resolution at it: the router hands the connection to the group itself, and the group selects a node at the moment the connection is opened."
        ],
        iface: "resolveOutbound, resolveOutboundLx",
        src: ["core:route/route.go#resolveOutbound", "core:route/group_resolve_lx.go#resolveOutboundLx"]
      },
      {
        id: "route.trackers", title: "Trackers", lx: "part",
        brief: "Traffic accounting and the list of live connections.",
        what: [
          "After the decision the router wraps the connection in trackers. A tracker counts bytes in both directions and keeps a record of the connection: from where, to where, by which rule, through which outbound. The client shows these records."
        ],
        iface: "adapter.ConnectionTracker: RoutedConnection, RoutedFlow",
        src: ["core:common/trafficcontrol/tracker.go#RoutedConnection", "core:common/trafficcontrol/tracker_lx.go"]
      }
    ]
  },
  {
    id: "dns",
    title: "DNS",
    lead: "The core's own DNS: its own rules, its own servers, its own cache.",
    nodes: [
      {
        id: "dns.router", title: "DNS router",
        brief: "Selects a server for each query by its own rules.",
        what: [
          "DNS has its own list of rules, separate from the routing rules. A query is matched against them the same way, in order, and goes to the server named in the matching rule or to the default server.",
          "The DNS router serves two kinds of queries: external ones, hijacked from apps, and internal ones, when the core itself needs to resolve a domain, for example the address of a proxy server."
        ],
        iface: "adapter.DNSRouter: Exchange, Lookup",
        src: ["core:dns/router.go#Exchange", "core:dns/router.go#Lookup", "core:dns/router.go#matchDNS"]
      },
      {
        id: "dns.hijack", title: "DNS hijack", lx: "part",
        brief: "DNS queries from apps do not leave the device. The core answers them.",
        what: [
          "An app's query to any DNS server arrives in the core as ordinary traffic. The hijack-dns action in the routing rules takes it and hands it to the DNS router. The app gets an answer and does not notice the substitution.",
          "A query to the DNS address of the tunnel itself (the one after the TUN address) is hijacked by the TUN inbound itself when auto_route is on, without consulting the rules.",
          "Our insert: the query is handled in a separate goroutine. In upstream a slow DNS server stopped the packet read loop, and all traffic froze for the duration of the wait."
        ],
        iface: "hijackDNSStream, HijackDNSPacket",
        src: ["core:route/dns.go#hijackDNSStream", "core:route/dns.go#HijackDNSPacket"]
      },
      {
        id: "dns.client", title: "Client and cache",
        brief: "Sends the query through a transport and remembers the answer.",
        what: [
          "A layer shared by all servers: it checks the cache, sends the query to the selected transport and stores the answer for its lifetime."
        ],
        iface: "adapter.DNSClient",
        src: ["core:dns/client.go"]
      },
      {
        id: "dns.transports", title: "DNS transports",
        brief: "UDP, TCP, TLS, HTTPS, QUIC, system, hosts, DHCP.",
        what: [
          "A transport is a way to deliver a query to a server. Each server in the config is a transport instance. A transport opens connections through the core's regular dialer, so a DNS query can be sent through any outbound."
        ],
        iface: "adapter.DNSTransport: Exchange",
        src: ["core:dns/transport/udp.go", "core:dns/transport/https.go", "core:dns/transport_manager.go"]
      },
      {
        id: "dns.fakeip", title: "fakeip",
        brief: "The app gets a fake address instead of the real one, and the core remembers the domain.",
        what: [
          "The fakeip server answers a query instantly: it issues an address from a reserved range and remembers the 'address, domain' pair. When the app opens a connection to this address, the router restores the domain from the table and works with it.",
          "This way the core learns the domain without sniffing and does not wait for a real DNS answer before the connection starts."
        ],
        iface: "adapter.FakeIPTransport, adapter.FakeIPStore",
        src: ["core:dns/transport/fakeip/fakeip.go", "core:dns/transport/fakeip/store.go", "core:route/route.go#prepareMatchMetadata"]
      },
      {
        id: "dns.group", title: "DNS server group", lx: true,
        brief: "Several servers under one name: if one does not answer, another does.",
        what: [
          "In upstream a query that a rule sent to a server fails without a retry on a network error or timeout. The group type combines several servers under one tag: if one does not answer, the query goes to the others."
        ],
        iface: "dns.servers[].type = group",
        src: ["core:dns/transport/group/group.go", "core:dns/transport/group/fan.go"]
      }
    ]
  },
  {
    id: "group",
    title: "Groups and node selection",
    lead: "An outbound that does not connect itself but selects another outbound.",
    nodes: [
      {
        id: "group.selector", title: "selector",
        brief: "A person selects the node.",
        what: [
          "A group with manual selection: the client shows the list and switches the current node through the API."
        ],
        iface: "adapter.OutboundGroup: Selected, AttachConnection",
        src: ["core:protocol/group/selector.go"]
      },
      {
        id: "group.urltest", title: "urltest",
        brief: "The core selects the node by test results.",
        what: [
          "The group periodically opens a test URL through each node and measures the delay. In upstream the node with the lowest delay is selected."
        ],
        iface: "adapter.OutboundGroup",
        src: ["core:protocol/group/urltest.go#URLTest"]
      },
      {
        id: "group.modes", title: "urltest modes", lx: true,
        brief: "Node hold, a pool for spreading connections, ordered failover.",
        what: [
          "We added three things to selection by delay. Hold: the group keeps the selected node while it answers, even if others became faster. A pool of nodes that connections are spread across. Ordered failover: the first live node of the list does the work, on failure the group moves down the list, and it returns to the top when the upper node answers again."
        ],
        iface: "urltest.mode: fastest, balancer, failover",
        src: ["core:protocol/group/urltest_policy_lx.go", "core:protocol/group/urltest_hold_lx.go", "core:protocol/group/urltest_pool_lx.go", "core:protocol/group/urltest_ordered_lx.go"]
      },
      {
        id: "group.pick", title: "Per-connection selection", lx: true,
        brief: "The node is selected at the moment each connection is opened.",
        what: [
          "The group receives the whole connection and selects the node itself when it opens it. If the node fails to open the connection, the group makes one second attempt on another node. If that attempt succeeds, the app does not see the failure."
        ],
        iface: "URLTest.DialContext",
        src: ["core:protocol/group/urltest.go#DialContext", "core:protocol/group/urltest_selected_lx.go#SelectsPerConnectionLx"]
      },
      {
        id: "group.interrupt", title: "Interrupt on node change",
        brief: "A group remembers its connections and can close them when the selection changes.",
        what: [
          "The router attaches the connection to every group in the chain. When a group changes its node and interrupt_exist_connections is enabled in the config, it closes the attached connections, and apps reconnect through the new node."
        ],
        iface: "OutboundGroup.AttachConnection",
        src: ["core:route/route.go#registerInterrupt"]
      },
      {
        id: "group.chain", title: "chain", lx: true,
        brief: "A multi-hop path built from existing nodes and groups.",
        what: [
          "The chain outbound builds a path through several servers. Each position holds a node or a group. When the config is loaded, the core sets detour on the nodes of each next position to point at the previous one. Nodes are not copied, and a group at a position selects as usual."
        ],
        iface: "type: chain",
        src: ["core:protocol/chain/chain.go", "core:protocol/chain/hop.go"]
      }
    ]
  }
);
