// Layers 4-6: routing, DNS, groups.
ARCHMAP.layers.push(
  {
    id: "route",
    hero: "Router",
    title: "Routing",
    lead: "Decides which outbound a connection goes through.",
    nodes: [
      {
        id: "route.entry", title: "Router entry point", lx: "part",
        brief: "One entry point for connections from all inbounds.",
        what: [
          "Any inbound that receives a connection calls one of two router methods: one for a byte stream (TCP), one for packets (UDP). From there the path does not depend on where the connection came from.",
          "The router does not forward data. It makes a decision, writes it into the metadata and hands the connection to whoever will serve it."
        ],
        iface: "adapter.ConnectionRouterEx: RouteConnectionEx, RoutePacketConnectionEx",
        src: ["core:route/route.go#routeConnection", "core:route/route.go#routePacketConnection"],
        inside: [
          { t: "DNS from TUN: no rules", d: "A connection to the DNS hijack address goes straight to the built-in DNS and skips rule matching.", src: "core:route/dns.go#hijackDNSStream" },
          { t: "Repeat of a refused QUIC", d: "The router remembers a QUIC flow that a rule refused for 30 seconds after the last attempt. When the client sends the same flow again, the same rule refuses it at once, even if this packet no longer carries a server name.", src: "core:route/udp_refusal_lx.go#refuseRepeatLx", lx: true },
          { t: "Rule matching", d: "Returns a rule with a final action, or nothing.", src: "core:route/route.go#matchRule" },
          { t: "Outbound selection", d: "With a rule: the outbound it names. Without a rule: the default outbound (route.final).", src: "core:route/route.go#routeConnection" },
          { t: "Group resolution", d: "If the outbound is a group, the router builds the chain down to the node. At a urltest group the chain stops: the group selects the node itself.", src: "core:route/group_resolve_lx.go#resolveOutboundLx", lx: true },
          { t: "Accounting", d: "Trackers wrap the connection to count traffic and show it in the connection list.", src: "core:common/trafficcontrol/tracker.go#RoutedConnection" },
          { t: "Handoff", d: "The connection goes to the connection manager together with the selected outbound.", src: "core:route/conn.go#NewConnection" },
          { t: "Outbound without the manager", d: "An outbound that serves a connection itself (chain is one) gets it directly, past the connection manager.", src: "core:route/route.go#ConnectionHandler" }
        ]
      },
      {
        id: "route.prepare", title: "Metadata enrichment",
        brief: "Process, network neighbor, domain by fakeip: before the first rule.",
        what: [
          "Before rule matching the router adds to the metadata what it can learn without reading data: which process opened the connection, and the MAC address and name of the device on the local network.",
          "fakeip is also resolved here: if the destination address is a fake address issued by the core, it is replaced with the domain it was issued for. If the address is real, dns.reverse_mapping is enabled and the core recently answered an app's DNS query with this address, the domain is taken from the reverse mapping table. If a fake address has no record, the connection is closed with an error.",
          "Finding the process is expensive. The router looks for it only when a rule asks about the process or the search is enabled in the config, and caches the result. On Android the app that owns the connection is always found."
        ],
        iface: "prepareMatchMetadata",
        src: ["core:route/route.go#prepareMatchMetadata", "core:route/process_cache.go#searchProcessInfo", "core:route/router.go#findProcessLevel"]
      },
      {
        id: "route.rules", title: "Rule matching", lx: "part",
        brief: "Rules are checked in order. Some actions add to the metadata, others end the matching.",
        what: [
          "A rule is a condition and an action. The router goes down the list from top to bottom and runs the action of every rule whose condition matches the metadata.",
          "There are two kinds of actions. Non-final actions (sniff, resolve, route-options) change the metadata, and matching continues: the following rules see the updated metadata. Final actions (route, reject, hijack-dns) stop the matching.",
          "So the result depends on the order of rules: if only the sniffer can learn the domain, a domain rule is placed below the rule with the sniff action."
        ],
        iface: "matchRule → (selectedRule, buffers)",
        src: ["core:route/route.go#matchRule", "core:route/rule/rule_action.go"],
        inside: [
          { t: "Condition check", d: "The rule compares its fields with the metadata.", src: "core:route/rule/rule_default.go" },
          { t: "Hit counter", d: "Our addition: the core counts how many times each rule matched.", src: "core:route/rule_hits_lx.go#countRuleHit", lx: true },
          { t: "Route options", d: "override_address and override_port change the destination address in the metadata. The previous address is kept.", src: "core:route/route.go#applyRouteOptionsOverride" },
          { t: "sniff", d: "Read the first bytes, write the protocol and domain into the metadata. Matching continues.", src: "core:route/route.go#actionSniff" },
          { t: "resolve", d: "Resolve the domain to addresses through DNS. Matching continues. With route_only the addresses are used for the rules, and the outbound gets the domain if it can take one.", src: "core:route/route.go#actionResolve" },
          { t: "route, reject, hijack-dns", d: "Final actions. Matching stops and the rule is returned to the caller.", src: "core:route/route.go#matchRule" },
          { t: "bypass", d: "With a named outbound it is final. Without an outbound, matching continues.", src: "core:route/route.go#matchRule" },
          { t: "Refusal record", d: "Our addition: a reject match is remembered so that a client can show what was refused and by which rule.", src: "core:route/refusal_lx.go#recordRefusalLx", lx: true }
        ]
      },
      {
        id: "route.ruleset", title: "Conditions and rule sets", lx: "part",
        brief: "Domain, address, port, process, protocol, network, and ready-made sets.",
        what: [
          "Each condition field is a separate item with its own check. A rule set (rule-set) is an external list of conditions, a local file or one downloaded from a URL, that a rule refers to by name.",
          "A condition can also look at the network the device is in: gateway_mac_address checks the MAC address of the gateway, dns_server_address and dns_search_domain check the DNS server addresses and search domains that a system, DHCP or VPN DNS server received."
        ],
        iface: "adapter.Rule, adapter.RuleSet",
        src: ["core:route/rule/rule_default.go", "core:route/rule/rule_set.go", "core:route/rule/rule_set_local_lx.go", "core:route/rule/rule_item_gateway_mac_address.go#Match", "core:route/rule/rule_item_dns_server_address.go#Match", "core:route/rule/rule_item_dns_search_domain.go#Match"]
      },
      {
        id: "route.prematch", title: "Verdict on the first packet", lx: "part",
        brief: "The same rule matching, but for a packet, before the connection is assembled.",
        what: [
          "The TUN stack asks the router about a new flow before the connection is assembled. The router goes through the same rules with metadata built from one packet and answers whether it can already be decided what to do with the flow.",
          "If a rule leads to an outbound that accepts IP packets, the router answers “forward as packets” and passes the new destination if the rule changed it. If there is not enough data for a decision (a domain is needed, and the first TCP packet carries no data), the answer is “continue”, and the stack assembles the connection the usual way.",
          "A reject rule also takes effect here: the flow is refused before a connection is assembled.",
          "For TCP the sniff action cannot run at this stage: the first packet carries no data. So when the router meets a matching sniff rule, it answers “continue” right away. A rule that must send TCP into a tunnel as packets is placed above sniff. Our tcp_lookahead option on the sniff rule lets the router look at the rules below it, but only to refuse early."
        ],
        iface: "Router.PreMatch(metadata, firstPacket) → PreMatchResult",
        src: ["core:route/route.go#PreMatch", "core:route/route.go#preMatchFlow", "core:adapter/router.go#JudgeFlow"],
        inside: [
          { t: "Repeat of a refused QUIC", d: "The answer is “continue”: the full rule matching refuses the flow by the same rule.", src: "core:route/udp_refusal_lx.go#refusedBeforeLx", lx: true },
          { t: "Metadata", d: "The metadata is enriched the same way as before the full matching: process, neighbor, fakeip.", src: "core:route/route.go#prepareMatchMetadata" },
          { t: "sniff", d: "UDP: the sniffer reads the first packet. If one packet is not enough, the answer is “continue”. TCP: the answer is “continue” at once. ICMP: the rule is skipped.", src: "core:route/route.go#PreMatch" },
          { t: "resolve", d: "The domain is resolved right here. If DNS returned an error, the flow is refused.", src: "core:route/route.go#actionResolve" },
          { t: "reject, hijack-dns", d: "reject refuses the flow or silently drops it. hijack-dns takes UDP queries as packets; TCP continues to the full matching.", src: "core:route/route.go#PreMatchHijackDNS" },
          { t: "bypass", d: "Without a named outbound the flow goes past the core with auto_redirect, while the TUN stack assembles a connection. If the destination is a domain or a rule changed it, the answer is “continue”.", src: "core:route/route.go#PreMatchBypass" },
          { t: "Can the outbound deliver it", d: "With lx.fast_fail enabled, a flow that the outbound cannot deliver is refused before it is forwarded or assembled.", src: "core:route/fast_fail_lx.go#preMatchFlowLx", lx: true },
          { t: "Does the outbound take packets", d: "A group is resolved down to its current node. If the node does not carry IP packets, the answer is “continue”.", src: "core:route/route.go#preMatchFlow" },
          { t: "fakeip needs an address", d: "Packets cannot be sent to a fake address. If no resolve rule gave a real address of the same IP version, the flow is refused.", src: "core:route/route.go#preMatchFlow" }
        ]
      },
      {
        id: "route.fastfail", title: "Fast refusal", lx: true,
        brief: "The core refuses at once a connection that the chosen outbound cannot deliver.",
        what: [
          "With a fast refusal the app gets “connection refused” at once and moves on to the next address, for example to IPv4. An example: the app calls an IPv6 address, and the tunnel has no IPv6. Without the fast refusal TUN accepts the connection, the core tries to open it, and the app waits for a timeout.",
          "The check runs in the verdict on the first packet and is enabled by the lx.fast_fail setting. It relies on two sources: what the outbound knows about itself from its config, and a probe that shows whether IPv6 passes through the node.",
          "The router checks the address from the packet. A destination that is known only as a domain is not judged, except for fakeip: there the IP version of the packet is checked.",
          "The refusal is not counted as a match of a reject rule. A reject rule silently drops packets after 50 refusals in 30 seconds; a fast refusal always stays a refusal."
        ],
        iface: "lx.fast_fail: auto, ipv6_probe; tcp_lookahead on a sniff rule",
        src: ["core:route/fast_fail_lx.go#preMatchFlowLx", "core:route/fast_fail_lx.go#fastFailAutoLx", "core:route/fast_fail_probe_lx.go", "core:option/lx_fast_fail.go#LXFastFail"],
        inside: [
          { t: "TCP or UDP", d: "An outbound that carries only TCP refuses UDP. SOCKS4 is such an outbound unless udp_over_tcp is enabled.", src: "core:route/fast_fail_auto_lx.go#FastFailNetworksLx", lx: true },
          { t: "IP version", d: "A tunnel (wireguard, openvpn, openconnect, masque-client) takes only the versions it has an address for. IPv6 also needs an MTU of at least 1280. SOCKS4 has no IPv6. For direct the addresses of its network interface are checked.", src: "core:protocol/wireguard/fast_fail_lx.go#FastFailAddressesLx", lx: true },
          { t: "Allowed addresses", d: "An address outside the allowed_ips of a WireGuard tunnel or the routes of Tailscale is refused.", src: "core:protocol/wireguard/fast_fail_lx.go#FastFailAllowedLx", lx: true },
          { t: "IPv6 probe", d: "The probe is needed because an address in the config does not mean that IPv6 works. Through the node the core opens TLS to the addresses of public DNS servers (Cloudflare, Google, Alibaba), over IPv6 and over IPv4 for control. IPv6 answered: it passes. Only IPv4 answered: IPv6 is refused. The connection does not wait for the probe, it reads the last result. By default wireguard, openvpn, openconnect and masque-client are not probed (exclude).", src: "core:route/fast_fail_probe_lx.go#judge", lx: true },
          { t: "Nobody answered the probe", d: "Until the first probe ends, IPv6 is refused. If neither IPv6 nor IPv4 answered, a proxy node goes on refusing, while direct and tunnels let IPv6 pass: there silence proves nothing. The core then repeats the probe with one pair of addresses in turn, at most every 5 minutes; any answer starts the full probe.", src: "core:route/fast_fail_probe_lx.go#fastFailRetryLx", lx: true },
          { t: "Groups", d: "urltest refuses only if every member would refuse. selector is judged by its current node.", src: "core:route/fast_fail_lx.go#fastFailJudgeLx", lx: true },
          { t: "TCP behind sniff", d: "The first TCP packet has no domain, and matching normally stops at sniff. With tcp_lookahead the router goes on without the domain and can do only one of two things: refuse or answer “continue”.", src: "core:route/fast_fail_lx.go#fastFailStepLx", lx: true }
        ]
      },
      {
        id: "route.refusals", title: "Refusals", lx: true,
        brief: "The core remembers what the rules refused and shows it to the client.",
        what: [
          "The core keeps refused connections separately from the live ones: up to 1000 records, identical ones are merged into one with a counter. They do not get into the ordinary connection list: such a connection never gets an outbound, and trackers do not see it.",
          "Refusals by routing rules, on the first packet and in the full matching, and refusals by DNS rules get there. A client that asked for refusals receives them in the same stream as connections, at most once a second."
        ],
        iface: "SubscribeConnections",
        src: ["core:common/refusal/store.go#Record", "core:route/refusal_lx.go#recordRefusalLx", "core:dns/refusal_lx.go#recordRefusalLx", "core:daemon/started_service_refused_lx.go#refusedEventsLx"]
      },
      {
        id: "route.hostingress", title: "Tunnel peer to the device", lx: true,
        brief: "The routing rules decide whether a tunnel peer reaches the device itself.",
        what: [
          "A peer of a tunnel can open a connection to the tunnel address of the device, that is, to a program on the device. Before letting it in, the core goes through the same list of rules.",
          "A reject rule refuses the peer. A rule that leads to direct, or no matching rule at all, lets the packets through to the device as they are. The default outbound matters only if it is block. A rule that leads to another outbound or needs the data of the connection sends it to the full matching."
        ],
        iface: "JudgeHostIngressLx → accept, reject, hijack-dns, flow",
        src: ["core:route/host_ingress_lx.go#JudgeHostIngressLx", "core:adapter/host_ingress_lx.go#HostIngressRouterLx"]
      },
      {
        id: "route.resolve", title: "Group resolution", lx: "part",
        brief: "The router brings the connection to a node or to a urltest group, which selects the node itself.",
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
          "After the decision the router wraps the connection in trackers. A tracker counts bytes in both directions and keeps a record of the connection: from where, to where, by which rule, through which outbound. The client shows these records.",
          "Our addition: the record shows the whole path. The chain goes through the groups down to the node that opened the connection, and further along its detour."
        ],
        iface: "adapter.ConnectionTracker: RoutedConnection, RoutedFlow",
        src: ["core:common/trafficcontrol/tracker.go#RoutedConnection", "core:common/trafficcontrol/tracker_lx.go", "core:common/trafficcontrol/tracker_lx.go#displayChainLx"]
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
          "A DNS rule can do more than name a server: refuse the query, give a ready answer, or ask a server first and let the following rules check its answer (evaluate, respond). Rules that lead to fakeip are skipped for internal queries.",
          "The DNS router serves two kinds of queries: external ones, hijacked from apps, and internal ones, when the core itself needs to resolve a domain, for example the address of a proxy server.",
          "With dns.reverse_mapping enabled the router remembers the addresses from A and AAAA answers and the domain they belong to. The routing router later finds the domain of a connection by its address."
        ],
        iface: "adapter.DNSRouter: Exchange, ExchangeAsync, Lookup",
        src: ["core:dns/router.go#ExchangeAsync", "core:dns/router.go#Lookup", "core:dns/router.go#walkDNSRules", "core:dns/router.go#resolveDNSRoute", "core:dns/router.go#recordReverseMapping"]
      },
      {
        id: "dns.hijack", title: "DNS hijack", lx: "part",
        brief: "DNS queries from apps do not leave the device. The core answers them.",
        what: [
          "An app's query to any DNS server arrives in the core as ordinary traffic. The hijack-dns action in the routing rules takes it and hands it to the DNS router. The app gets an answer and does not notice the substitution.",
          "A query to the DNS address of the tunnel itself (the one after the TUN address) is hijacked by the TUN inbound itself when auto_route is on, without consulting the rules.",
          "Our insert: the query is handled in a separate goroutine. In upstream a slow DNS server stops the packet read loop, and all traffic freezes for the duration of the wait."
        ],
        iface: "hijackDNSStream, HijackDNSPacket",
        src: ["core:route/dns.go#hijackDNSStream", "core:route/dns.go#HijackDNSPacket"]
      },
      {
        id: "dns.client", title: "Client and cache",
        brief: "Sends the query through a transport and remembers the answer.",
        what: [
          "A layer shared by all servers: it checks the cache, sends the query to the selected transport and stores the answer for its lifetime.",
          "The cache is separate for each server, and for a server whose answers depend on the network, for each network. If the same query is already on its way, the second one waits for its answer. With the optimistic cache enabled an outdated answer is returned at once and refreshed in the background."
        ],
        iface: "adapter.DNSClient",
        src: ["core:dns/client.go", "core:dns/client.go#environmentHash", "core:dns/client.go#cacheLock", "core:dns/client.go#backgroundRefreshDNS"]
      },
      {
        id: "dns.transports", title: "DNS transports",
        brief: "UDP, TCP, TLS, HTTPS, QUIC, system, hosts, DHCP, the DNS of a VPN.",
        what: [
          "A transport is a way to deliver a query to a server. Each server in the config is a transport instance. A transport opens connections through a dialer, as any outbound does, so a DNS query can be sent through any outbound.",
          "The address of a server is not always set in the config. A dhcp server takes it from the network, and the tailscale, openvpn, openconnect, sstp and ikev2 servers take it from their tunnel. The tunnel can also give search domains: a name without a dot is tried with each of them first.",
          "Queries share one connection to the server. A query that timed out ends alone, the others on the same connection go on."
        ],
        iface: "adapter.DNSTransport: Exchange",
        src: ["core:dns/transport/udp.go", "core:dns/transport/https.go", "core:dns/transport_manager.go", "core:dns/transport/dhcp/dhcp.go", "core:protocol/openvpn/dns_transport.go#NewDNSTransport", "core:protocol/ikev2/dns_transport.go#NewDNSTransport", "core:dns/transport/exchange_strategy.go#ExchangeWithSearchDomains", "core:dns/transport/multiplexer.go#completeContextDone"]
      },
      {
        id: "dns.fakeip", title: "fakeip",
        brief: "The app gets a fake address instead of the real one, and the core remembers the domain.",
        what: [
          "The fakeip server answers a query itself, without contacting anyone: it issues an address from a reserved range and remembers the “address, domain” pair. When the app opens a connection to this address, the router restores the domain from the table and works with it.",
          "This way the core learns the domain without sniffing and does not wait for a real DNS answer before the connection starts.",
          "A domain keeps its address: a repeated query gets the same one. With store_fakeip enabled the pair is written to the cache file before the answer goes to the app, so after a restart the addresses that apps remember still work. When the range runs out, the oldest addresses are issued again."
        ],
        iface: "adapter.FakeIPTransport, adapter.FakeIPStore",
        src: ["core:dns/transport/fakeip/fakeip.go", "core:dns/transport/fakeip/store.go", "core:route/route.go#prepareMatchMetadata", "core:dns/transport/fakeip/store.go#createNew"]
      },
      {
        id: "dns.group", title: "DNS server group", lx: true,
        brief: "Several servers under one name: if one does not answer, another does.",
        what: [
          "A server of the group type combines several servers under one tag: if one does not answer, the query goes to the others. In upstream a query fails without a retry on a network error or timeout. Servers of the hosts type are listed separately, in the hosts field: the group answers the names they know from them, without going to the network.",
          "The mode decides whom to ask. stable (the default) keeps one server while it answers. fastest asks everyone from time to time and stays with the one that wins more often. parallel sends every query to all and takes the first answer.",
          "A server that failed is set aside for error_ttl, 2 minutes by default, and the failed query goes to the others at once. If all servers are set aside, the query makes one attempt through the one with the fewest errors. A change of network clears these marks."
        ],
        iface: "dns.servers[].type = group",
        src: ["core:dns/transport/group/group.go", "core:dns/transport/group/fan.go", "core:dns/transport/group/hosts.go", "core:dns/transport/group/group.go#selectTarget"]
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
        brief: "The user selects the node.",
        what: [
          "A group with manual selection: the client shows the list and switches the current node through the API. With the cache file enabled (cache_file) the choice survives a restart. Without a stored choice the default node works, and without it the first one in the list."
        ],
        iface: "adapter.OutboundGroup: Selected, AttachConnection",
        src: ["core:protocol/group/selector.go", "core:protocol/group/selector.go#SelectOutbound"]
      },
      {
        id: "group.urltest", title: "urltest",
        brief: "The core selects the node by test results.",
        what: [
          "The group periodically opens a test URL through each node and measures the delay. In upstream the node with the lowest delay is selected.",
          "The tests run while the group is in use: the first connection starts them, and after idle_timeout without connections they stop. When the device moves to another network, the group tests its nodes out of turn.",
          "A client can ask for a delay test through the API. It trusts the same root certificates as the core, so its result does not differ from the group's own test because of certificates."
        ],
        iface: "adapter.OutboundGroup",
        src: ["core:protocol/group/urltest.go#URLTest", "core:protocol/group/urltest.go#Touch", "core:protocol/group/urltest.go#InterfaceUpdated", "core:common/urltest/urltest.go#URLTest"]
      },
      {
        id: "group.modes", title: "urltest modes", lx: true,
        brief: "By delay, a pool for spreading connections, ordered failover.",
        what: [
          "The urltest.mode setting decides how the group uses the test results. The same nodes can work one at a time, by delay or in a given order, or several at once."
        ],
        iface: "urltest.mode: fastest, balancer, failover",
        src: ["core:protocol/group/urltest_policy_lx.go", "core:protocol/group/urltest_hold_lx.go", "core:protocol/group/urltest_pool_lx.go", "core:protocol/group/urltest_ordered_lx.go"],
        inside: [
          { t: "fastest", d: "The default. The node with the lowest delay works; a node that is faster by less than tolerance does not displace it. A node that refused connections others opened gets penalties and falls behind good ones.", src: "core:protocol/group/urltest_policy_lx.go#fastestPolicy", lx: true },
          { t: "fastest with tolerance: false", d: "Hold: the group keeps the selected node while it answers, even if others became faster.", src: "core:protocol/group/urltest_policy_lx.go#holdPolicy", lx: true },
          { t: "balancer", d: "Several nodes work at once: connections are spread over the slots of a pool. A node that went silent is replaced by a reserve one.", src: "core:protocol/group/urltest_policy_lx.go#balancerPolicy", lx: true },
          { t: "failover", d: "The first live node of the list works. On failure the group moves down the list and returns to the top when the upper node answers twice in a row.", src: "core:protocol/group/urltest_ordered_lx.go#orderedPolicy", lx: true }
        ]
      },
      {
        id: "group.pick", title: "Per-connection selection", lx: true,
        brief: "The node is selected at the moment each connection is opened.",
        what: [
          "The group receives the whole connection and selects the node itself when it opens it. If the node fails to open the connection, the group makes one second attempt on another node. If that attempt succeeds, the app does not see the failure.",
          "In failover mode the second attempt is made only for TCP. A connection that opened and then failed is not moved: the app opens a new one."
        ],
        iface: "URLTest.DialContext",
        src: ["core:protocol/group/urltest.go#DialContext", "core:protocol/group/urltest_selected_lx.go#SelectsPerConnectionLx", "core:protocol/group/urltest_ordered_lx.go#dialFailed", "core:protocol/group/urltest_penalty_lx.go"]
      },
      {
        id: "group.sticky", title: "Which slot a connection takes", lx: true,
        brief: "In balancer mode one site keeps going through one node.",
        what: [
          "The core computes a key of the connection, and one key always leads to the same slot of the pool. So requests of one session reach the site from one address. If nodes are handed out in a circle, the address changes, and the site may end the session.",
          "The key is set by sticky_hash. An entry can be a chain through “|”: the first part that is known is taken. By default the key is the app or the device address, plus the base domain. The base domain is the part of the name registered by the owner of the site: www.example.com and api.example.com have the same one. With the value none there is no key, and the pool hands out live nodes in a circle.",
          "If a site does not open through its node but answers through another one, the whole site moves there: all names with this base domain follow. Between two tests a site moves no more times than there are slots in the pool."
        ],
        iface: "balancer.sticky_hash: base_domain, process, source_ip, dest_ip…",
        src: ["core:protocol/group/urltest_balance_lx.go#pickKeyed", "core:protocol/group/urltest_balance_lx.go#defaultStickyHash", "core:protocol/group/urltest_base_domain_lx.go#stickyBaseDomain", "core:protocol/group/urltest_rr_shift_lx.go#moveBase"],
        inside: [
          { t: "Key", d: "The known parts of the connection are folded into one number.", src: "core:protocol/group/urltest_rr_shift_lx.go#stickyHashOf", lx: true },
          { t: "Slot", d: "The number gives the slot, taking into account the move of the site if there was one.", src: "core:protocol/group/urltest_rr_shift_lx.go#slotShift", lx: true },
          { t: "Dead slot", d: "If the node of the slot does not answer, its connections are spread by the same key over the live slots. The others stay where they were.", src: "core:protocol/group/urltest_balance_lx.go#liveSlot", lx: true },
          { t: "Replacement", d: "A node that went silent is tested out of turn. If it does not answer while others do, a reserve node takes its slot.", src: "core:protocol/group/urltest_rr_heal_lx.go#rrWriteSlot", lx: true }
        ]
      },
      {
        id: "group.interrupt", title: "Interrupt on node change",
        brief: "A group remembers its connections and can close them when the selection changes.",
        what: [
          "The router attaches the connection to every group in the chain. When a group changes its node and interrupt_exist_connections is enabled in the config, it closes the attached connections, and apps reconnect through the new node. Connections that the core opened for itself are closed on any change of the node."
        ],
        iface: "OutboundGroup.AttachConnection",
        src: ["core:route/route.go#registerInterrupt", "core:common/interrupt/group.go#Interrupt"]
      },
      {
        id: "group.chain", title: "chain", lx: true,
        brief: "A multi-hop path built from existing nodes and groups.",
        what: [
          "The chain outbound builds a path through several servers. Each position holds a node or a group. When the config is loaded, the core sets detour on the nodes of each next position to point at the previous one. Nodes are not copied, and a group at a position selects as usual.",
          "A client can turn a position off without changing the config: the path then goes past it. The choice survives a restart."
        ],
        iface: "type: chain",
        src: ["core:protocol/chain/chain.go", "core:protocol/chain/hop.go", "core:protocol/chain/chain.go#SetPositionEnabled", "core:protocol/chain/rewrite.go"]
      }
    ]
  }
);
