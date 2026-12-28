# sing-box-lx — a connection's path through the core: two rule passes, sniffing and `lx.fast_fail`

> 🌐 Русская версия: **[lx-connection-path.ru.md](lx-connection-path.ru.md)**.

The core replaces an app's one connection with two and runs `route.rules` twice: on the first
packet and on the accepted connection. Which pass a rule fires in decides what the app gets: a
refusal, or a connection that breaks later.

This document is for people who write `route.rules` by hand or with a generator. Sections 1–7
follow a connection: the packet in `tun`, the two rule passes, sniffing, the answer to the app.
Section 8 describes the fork's keys `lx.fast_fail` and `tcp_lookahead`: they give the app a refusal
where it would otherwise get a break. Section 9 is what the core cannot do. The feature spec is
[FAST_FAIL](../SPECS/FEATURES/023-FAST_FAIL/FEATURE.md).

Two words in the document stand for two outcomes:

- **refusal** — the app got "connection refused" (a TCP RST in reply to its SYN, or an ICMP
  "unreachable" for UDP) and moves on to the site's next address by itself;
- **break** — the app got "connected", and then the connection was closed or reset; for the app
  the connection happened, and it does not move on to another address.

The running example is a site with both an IPv6 and an IPv4 address and a WireGuard tunnel that has
an IPv4 address only. The app tries IPv6 first. After a refusal it goes to IPv4 and the site opens;
after a break it stays on IPv6 and the site does not open.

## Contents

- [Questions this document answers](#questions-this-document-answers)
- [1. The app hands tun an IP packet: address and port, no name](#1-the-app-hands-tun-an-ip-packet-address-and-port-no-name)
- [2. The core makes two connections instead of forwarding packets](#2-the-core-makes-two-connections-instead-of-forwarding-packets)
  - [Packet mode exists only for tunnel outbounds](#packet-mode-exists-only-for-tunnel-outbounds)
  - [While a tunnel is coming up, a connection waits](#while-a-tunnel-is-coming-up-a-connection-waits)
- [3. The rules run twice](#3-the-rules-run-twice)
  - [What each action does in the two passes](#what-each-action-does-in-the-two-passes)
  - [When the app gets "connected"](#when-the-app-gets-connected)
- [4. Sniffing adds a name to the connection and keeps the address](#4-sniffing-adds-a-name-to-the-connection-and-keeps-the-address)
  - [The cost of sniffing for TCP: the connection is already accepted](#the-cost-of-sniffing-for-tcp-the-connection-is-already-accepted)
  - [Two `sniff` lines in one rule list](#two-sniff-lines-in-one-rule-list)
- [5. `resolve` works only on a destination that is a name](#5-resolve-works-only-on-a-destination-that-is-a-name)
- [6. Refusals that need no name go above `sniff`](#6-refusals-that-need-no-name-go-above-sniff)
- [7. A UDP refusal is sent only by whoever knows about the failure](#7-a-udp-refusal-is-sent-only-by-whoever-knows-about-the-failure)
- [8. `lx.fast_fail`: a refusal from an outbound that cannot deliver the connection](#8-lxfast_fail-a-refusal-from-an-outbound-that-cannot-deliver-the-connection)
  - [Key forms](#key-forms)
  - [Which outbounds refuse, and on what grounds](#which-outbounds-refuse-and-on-what-grounds)
  - [How the IPv6 probe works](#how-the-ipv6-probe-works)
  - [How the early pass runs with `lx.fast_fail`](#how-the-early-pass-runs-with-lxfast_fail)
  - [What the app gets](#what-the-app-gets)
  - [Recommended form: `fast_fail: true` and the nameless pass for IPv6 only](#recommended-form-fast_fail-true-and-the-nameless-pass-for-ipv6-only)
  - [Examples: a connection and what happens to it](#examples-a-connection-and-what-happens-to-it)
  - [The boundary: a second `sniff` line stops the nameless pass](#the-boundary-a-second-sniff-line-stops-the-nameless-pass)
  - [Load errors](#load-errors)
  - [Diagnostics](#diagnostics)
  - [Limitations](#limitations)
- [9. What the core cannot do](#9-what-the-core-cannot-do)

---

## Questions this document answers

| Question | Section |
|---|---|
| What does the packet carry — a domain or an IP? | [1](#1-the-app-hands-tun-an-ip-packet-address-and-port-no-name) |
| Why does the core make two connections instead of moving packets like a router? | [2](#2-the-core-makes-two-connections-instead-of-forwarding-packets) |
| Where does the first packet go if a lower rule changes the address? | [2](#2-the-core-makes-two-connections-instead-of-forwarding-packets) |
| Why does a connection wait, or get `endpoint is not ready yet`, right after the VPN is switched on? | [2](#while-a-tunnel-is-coming-up-a-connection-waits) |
| Why does a refusal below sniffing turn into a break? | [3](#when-the-app-gets-connected), [4](#the-cost-of-sniffing-for-tcp-the-connection-is-already-accepted) |
| Does sniffing replace the IP with a domain, or add to it? | [4](#4-sniffing-adds-a-name-to-the-connection-and-keeps-the-address) |
| Can there be two `sniff` lines? | [4](#two-sniff-lines-in-one-rule-list) |
| Which address does `resolve` work on? | [5](#5-resolve-works-only-on-a-destination-that-is-a-name) |
| Why does a UDP refusal not arrive by itself? | [7](#7-a-udp-refusal-is-sent-only-by-whoever-knows-about-the-failure) |
| How to get a refusal when `sniff` is the first rule? | [8](#8-lxfast_fail-a-refusal-from-an-outbound-that-cannot-deliver-the-connection) |
| Can the core give a different error after the connection is up? Do sniffing and packet mode mix? | [9](#9-what-the-core-cannot-do) |

## 1. The app hands tun an IP packet: address and port, no name

The app first asks DNS for the site's address, then connects to that address. What reaches
`tun` is an IP packet: source address and port, destination address and port, IP version. The
site's name is not in it. For TCP the first packet is a SYN and carries no data. For UDP the
first datagram already carries data: a DNS query, a QUIC Initial with the site's name.

The core gets a name in three ways:

- from FakeIP: the core's DNS server handed out the destination address and the core remembers
  which name stands behind it;
- from reverse mapping (`dns.reverse_mapping: true`): the core answered the DNS query itself
  and remembers the "address → name" pair;
- from sniffing: the core reads the first data of the connection and finds the name in the TLS
  ClientHello, the HTTP `Host` header or the QUIC Initial
  ([section 4](#4-sniffing-adds-a-name-to-the-connection-and-keeps-the-address)).

The `mixed`, `socks` and `http` inbounds work differently: the app passes the destination over
the proxy protocol, usually as a name, and the destination is a name from the start.

## 2. The core makes two connections instead of forwarding packets

The core does not pass the app's packets on. It terminates the app's connection on itself: to
the app, the core is the server. That is the first connection — between the app and the core.
Then the core opens its own connection to the destination through an outbound: a proxy node, a
tunnel or `direct`. That is the second connection. The core copies data between the two. The
exception is the [packet mode](#packet-mode-exists-only-for-tunnel-outbounds) of tunnel outbounds.

It works this way because most outbounds do not carry IP packets. VLESS, Trojan, Shadowsocks
and HTTP proxies hand the server a destination address and a byte stream; `direct` opens an
ordinary OS socket. To pick an outbound by name, the core first reads the data of the first
connection — and that is possible only after the app has been told "connected".

Three things follow:

- Nothing leaves the device before an outbound is chosen: neither the SYN nor the data. The
  reply to the SYN comes from the core, not from the site.
- A rule lower in the list changes the destination (`route-options` with `override_address` or
  `override_port`) before the core opens the second connection. The first packet has not gone
  anywhere under the old address, and the stream does not break.
- The bytes the core read for sniffing stay with the core and go into the second connection
  first. The same holds for UDP: the first datagram leaves after the outbound is chosen.

### Packet mode exists only for tunnel outbounds

An outbound that carries IP packets itself can take the app's packets as they are, without a
second connection. The core calls this flow: packets go straight into the tunnel, as through a
router. The tunnel endpoints support it — `wireguard` (WireGuard, AmneziaWG), `tailscale`,
`masque-client`, `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client` and the server
endpoints `masque-server`, `openvpn-server`, `ikev2-server`, `sstp-server` — and so does the
`bridge` outbound; `direct` supports it for ICMP only. The decision
is made in the early pass ([section 3](#3-the-rules-run-twice)): a rule names the outbound, and
the outbound answers whether to carry the flow as packets.

Packet mode is used only if the early pass reaches the outbound. For TCP behind a `sniff` line it
is never used: the line stops the early pass first. For UDP, sniffing and packet mode work
together: the name is read from the first datagram and the pass goes on.

A tunnel that has no address of the destination's IP version (WireGuard with an IPv4 address
only, given a flow to an IPv6 address) cannot send that flow's packets. The core then does not
refuse; it accepts the flow the ordinary way: the first connection with the app, then an attempt
at the second one through the same tunnel, which fails. What the app gets depends on the stack:
TCP on the own stack without sniffing — a refusal, on `system` — a break; UDP on `system` — silence
([section 3](#when-the-app-gets-connected), [section 7](#7-a-udp-refusal-is-sent-only-by-whoever-knows-about-the-failure)).
[`lx.fast_fail`](#8-lxfast_fail-a-refusal-from-an-outbound-that-cannot-deliver-the-connection) covers
this case, and with its IPv6 probe also a proxy node whose server has no IPv6.

### While a tunnel is coming up, a connection waits

Client tunnel endpoints without `on_demand` bring their tunnel up in the background: after the core starts, after a
network change and after a drop. A connection (TCP or UDP) that the core opens through such an endpoint meanwhile waits
for the tunnel:

| Endpoint | How long it waits | When the refusal is immediate |
|---|---|---|
| `masque-client` (WARP) | every connection up to 15 s while an attempt to connect is running; after a working tunnel dropped, the first pause of 1 s too | an attempt failed and the next one has not begun: `endpoint is not ready yet: <error of the attempt>` |
| `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client` | one window of 15 s for the whole node. The first connection that finds the tunnel down opens it; one that comes at the 10th second of the window waits 5 s | the window is over and there is no tunnel: `endpoint is not ready yet` until it works again; the server rejected the login or the password |

- **The price.** If the server is unreachable, the app does not learn of the refusal at once. With `openvpn-client`,
  `openconnect`, `ikev2-client` and `sstp-client` only the connections of the first 15 s wait, later ones are refused immediately.
- **The reason of the refusal.** `masque-client`, `ikev2-client` and `sstp-client` add it after the colon. For
  `openvpn-client` and `openconnect` it is only in the log of the endpoint.
- **A check of a `urltest` group does not wait**: the wait would end up in the measured number. The group checks such a
  node again 5, 15 and 30 seconds later ([lx-urltest §5](lx-urltest.md#5-how-a-group-checks-its-nodes)).
- **A manual measurement of one node** wakes the node, waits for its tunnel and only then starts the clock. If the tunnel does not
  come up in the time given, the answer names the reason; without a time of its own the wait is 15 s at most.
- **With `on_demand: true`** the node sleeps while nothing in routing refers to it and refuses a connection at once then. While
  something does, the tunnel is up or coming up, and the connection waits for it up to 15 s. A WireGuard node wakes for a connection in either case.
- **In packet mode** nothing waits: packets that come before the tunnel is up are dropped, and the app sends them again.
- The times are not configurable.

What `masque-client` does while a connection waits: [masque-explained §3](masque-explained.md#3-http3-or-http2).

## 3. The rules run twice

The core walks `route.rules` twice, and each pass has different data: the early pass has the first
packet, the main pass has a flow that is already accepted.

```
first packet: TCP SYN or UDP datagram
      │
      ▼
early pass ───► refusal: RST or ICMP
      │   └───► as packets into a tunnel
      ▼ accept
main pass: sniffing, rules, dial ───► outbound
          └───► refusal or break
```

The **early pass** (pre-match in the sing-box documentation) runs on the first packet of a new
flow: a TCP SYN or the first UDP datagram, before the app has been answered. It runs on the `tun`
inbound, in the `auto_redirect` queue on Linux, and for L3 traffic that comes from the peers of
tunnel endpoints. Here a refusal is always possible: the SYN has not been answered yet.
The early pass ends in one of these outcomes: accept the flow, carry it as packets, let it past
the core (`bypass`), refuse, drop silently, or hand it to the core's DNS server.

The **main pass** runs on an accepted flow. For TCP, the first connection is up or coming up by
now ([below](#when-the-app-gets-connected)). Here the core sniffs the data, chooses the outbound
and dials. A refusal is possible here only while the app has not been told "connected": on the
own stack without sniffing. On `system` and after a `sniff` line the core can only close or
reset the connection.

Proxy inbounds (`mixed`, `socks`, `http`) get only the main pass: the app has already connected
to the core over the proxy protocol, and a failed dial reaches it as a proxy error.

A connection from a tunnel peer to the device's own tunnel address goes through the rules too, as
a connection with the endpoint's tag as `inbound` and `127.0.0.1` or `::1` as the destination. A
`reject` refuses it; `direct` or no matching rule delivers it, and on the own stack the program on the device
sees the peer's real address
([connections from a peer to the device](../SPECS/TASKS/188-HOST_INGRESS_RULES/SPEC.md)).

### What each action does in the two passes

The table is without `lx.fast_fail`.

| Action | Early pass, TCP | Early pass, UDP | Main pass |
|---|---|---|---|
| `sniff` | stop: accept — for everything that matched the line's conditions | reads the name and protocol from the first datagram, the pass goes on; a QUIC ClientHello in two packets — stop: accept | reads data up to `timeout` (300 ms by default) and adds the name, protocol, client. Connections to ports where the server speaks first (25, 465, 587, 110, 995, 143, 993) are not sniffed |
| `route-options` | changes the destination address or port, the pass goes on | same | same |
| `resolve` | destination is a name (FakeIP): a DNS query, an error is a refusal; destination is an address — nothing | same | destination is a name: a DNS query, an error closes the connection; destination is an address — nothing |
| `route`, end of rules (`route.final`) | asks the outbound: a tunnel answers "packets", the rest "accept" | same | chooses the outbound, the core opens the second connection |
| `reject` | refusal; `method: drop` drops silently | refusal (ICMP); `drop` — silently | closes or resets the accepted connection |
| `hijack-dns` | stop: accept | the datagram goes to the core's DNS server | the core's DNS server answers inside the connection |
| `bypass` | in the `auto_redirect` queue (Linux) — past the core, with or without `outbound`; elsewhere with `outbound` — like `route`, without it — stop: accept | same | with `outbound` — like `route`; without it the line is skipped |

For a FakeIP destination, the early pass needs `resolve` above the rule that carries the flow as
packets into a tunnel: the tunnel needs an address, not a name. Without `resolve` the flow is
refused, and the log gets a `warn` line with the text `a resolve action is required`.

> ⚠️ `reject` without `no_drop: true` drops silently after 50 hits of the line within 30 seconds:
> instead of a refusal, the app waits for its own timeout. For lines that fire on every connection
> (`reject` by `ip_version`), set `"no_drop": true`.

An outbound refusal by
[`lx.fast_fail`](#8-lxfast_fail-a-refusal-from-an-outbound-that-cannot-deliver-the-connection) is not
subject to this counter and stays a refusal however often it comes.

> 📖 The early pass in the sing-box documentation —
> [Pre-match](https://sing-box.sagernet.org/en/docs/configuration/shared/pre-match/); the actions —
> [Rule Action](https://sing-box.sagernet.org/en/docs/configuration/route/rule_action/).

### When the app gets "connected"

This depends on the `tun` stack and on whether a `sniff` line matched above. There are two stacks.
The core's own one works when `stack` is not set; `go`, `gvisor` and `mixed` give the same stack.
`system` hands TCP to the OS. The `stack` key is deprecated: any value of it writes a warning to
the log.

| Stack | `sniff` line matched | App gets "connected" | Failed dial in the main pass |
|---|---|---|---|
| `system` | either way | right after the flow is accepted: the OS completes the handshake | break |
| own | no | after the outbound dials successfully | refusal |
| own | yes | before sniffing: there is no data without a handshake. On ports where the server speaks first — after the dial: there is no sniffing there | break; on such ports — refusal |

Through a proxy node the dial succeeds even when the node's server cannot reach the address: on
the stand below, a VLESS node whose server had no IPv6 gave a break on every stack, also where
the core holds the answer until the dial.

Measured on the 2026-12-19 stand of the 1.14 line, whose `gvisor` stack holds the answer until the
dial as the own stack does here (Linux, network namespaces, network latency under a millisecond;
`curl` to an IPv6 address with no route; "dual-stack" is `curl` to a name with both an IPv6 and an
IPv4 address):

| Config | `system` | `gvisor` | `mixed` |
|---|---|---|---|
| end of rules — WireGuard without IPv6, no `sniff` line | break: connected in 3 ms | refusal; dual-stack got an answer over IPv4 in 28 ms | break |
| same, `sniff` first | break | break | break |
| end of rules — a VLESS node, the server has no IPv6 | break | break | break |
| `reject` by `ip_version: 6` below `sniff` | break | break | break |
| `reject` by `ip_version: 6` above `sniff` | refusal in 3–4 ms; dual-stack got an answer over IPv4 in 21–22 ms | same | same |

On a break, the dual-stack `curl` stayed on IPv6 and got no answer.

## 4. Sniffing adds a name to the connection and keeps the address

A `sniff` line reads the first data of the connection and finds the protocol, the site's name and
the client in it. The core adds them to the connection, and the rules below see `domain`,
`protocol`, `client`. The destination address stays the one the app sent: the outbound dials that
same address. A proxy node receives the address, not the name.

The core has no way to replace the destination with the sniffed name: the inbound key
`sniff_override_destination` fails to load. For the outbound to receive a name, the destination
has to be a name from the start: FakeIP or a proxy inbound.

The fork's protocols and sniffer order — in [lx-sniff.md](lx-sniff.md).

### The cost of sniffing for TCP: the connection is already accepted

The app sends TCP data only after the handshake. So a `sniff` line on any stack first completes
the handshake with the app — the app gets "connected" — then waits for data, and only then do the
rules below run. The exception is ports where the server speaks first (mail: 25, 465, 587, 110,
995, 143, 993): there the `sniff` line does not wait for data. Everything that happens below a
`sniff` line reaches the app as a break: `reject` closes a connection that is already up, and an
outbound that cannot deliver the connection breaks it after "connected".

To the app, a break is a connection that happened. An app that walks through addresses (Happy
Eyeballs, RFC 8305, or a plain walk over the addresses from DNS) does not move on to the next
address after a break. A site with IPv6 and IPv4 becomes unreachable, though it works over IPv4.

### Two `sniff` lines in one rule list

Two or more `sniff` lines are allowed. The second line is skipped if the protocol is already
known, or if an earlier line with the same `sniffer` list did not find the protocol. If the lines
have different `sniffer` lists, the second line reads the data again after the first one failed
and waits up to its own `timeout` more. So `sniff` lines with different conditions (`inbound`,
`network`, `port`) and the same `sniffer` list cost nothing beyond the first. One exception: the
app sent part of a protocol message, and the first line timed out waiting for the rest — then the
second line waits again even with the same list.

## 5. `resolve` works only on a destination that is a name

`resolve` asks DNS about the destination if the destination is a name, and hands the addresses it
found to the outbound. The destination is a name when the connection came through FakeIP or a
proxy inbound. For plain `tun` the destination is the address from the packet, and `resolve` does
nothing. `resolve` does not take the sniffed name: it was added to the connection, and the
destination stayed an address.

So `resolve` cannot move an app from IPv6 to IPv4. The app chose the site's IPv6 address itself and
sent it into `tun`. `resolve` with `strategy: ipv4_only` does not change that address, and a tunnel
without IPv6 still cannot deliver it. For the app to move to IPv4, it needs a refusal on IPv6
([section 6](#6-refusals-that-need-no-name-go-above-sniff),
[section 8](#8-lxfast_fail-a-refusal-from-an-outbound-that-cannot-deliver-the-connection)) or a DNS
answer without IPv6 addresses (`strategy: ipv4_only` in `dns` or in a DNS rule).

## 6. Refusals that need no name go above `sniff`

A rule that decides by address, port, IP version or process works in the early pass too. Above
the `sniff` line it gives a refusal, below it a break. Put such rules above `sniff`:

```jsonc
"rules": [
  { "ip_version": 6, "action": "reject", "no_drop": true },   // tunnel without IPv6: refusal, the app moves to IPv4
  { "port": 25, "action": "reject" },                         // outgoing mail: refusal
  { "action": "sniff" },
  { "rule_set": ["ads"], "action": "reject" }                 // needs a name: only as a break
]
```

On the stand from [section 3](#when-the-app-gets-connected), a `reject` by `ip_version: 6` above
`sniff` gave a refusal in 3–4 ms and an answer over IPv4 in 21–22 ms on all three stacks; below
`sniff` — a break on all three.

A rule that needs a name (`domain`, a `rule_set` with domains, `protocol`) cannot go above
`sniff`: there is no name there yet. It works only as a break. In the nameless pass
([section 8](#how-the-early-pass-runs-with-lxfast_fail)) it does not match, and a rule below
decides.

## 7. A UDP refusal is sent only by whoever knows about the failure

UDP has no handshake, and a refusal does not arise on its own. Someone who knows the datagram
will not arrive has to send the app an ICMP "unreachable":

- the core in the early pass — by a `reject` rule (on the 2026-12-19 stand, ICMP in 3–5 ms on
  every stack) or by `lx.fast_fail` (ICMP in 4 ms);
- the own stack, when the outbound could not open the second connection (on the stand, `gvisor` of
  the 1.14 line: UDP over IPv6 through WireGuard without IPv6 got ICMP in 5–9 ms);
- nobody: the `system` stack stays silent in the same case, and the app waits for its timeout (3 s
  on the stand).

Proxy protocols carry no "not delivered" back. UDP through a VLESS node whose server had no IPv6
was silent on every stack on the stand. The IPv6 probe of `lx.fast_fail` refuses such a flow in
the early pass once it has found that IPv6 does not go through the node.

Only an app with a connected UDP socket (`connect()`) gets the ICMP: the error arrives on the next
call. An app that sends datagrams from an unconnected socket does not see the refusal.

The core remembers a refused QUIC connection. If a `reject` rule refused a connection in which the
core recognised QUIC, repeats from the same address and port to the same address and port are
refused at once, without sniffing, until the app stays silent for 30 seconds. Without this memory a
ban by domain would not hold: the browser repeats only a part of its ClientHello, and the name
cannot be read from that part. There is no setting. If the rules, the mode or the network have
changed and the connection is now allowed, an attempt already refused stays refused until the same
30 seconds of silence
([memory of a refused QUIC connection](../SPECS/TASKS/191-QUIC_REFUSAL_MEMORY/SPEC.md)).

## 8. `lx.fast_fail`: a refusal from an outbound that cannot deliver the connection

`lx.fast_fail` in the root `lx` block turns on an outbound check in the early pass: if the
outbound cannot deliver the flow, the app gets a refusal. The check has two filters, one after
the other. `auto` judges by the outbound's settings and the state of the host, without network:
no address of the destination's IP version, a destination outside `allowed_ips` or the tailnet's
routes, a network (TCP or UDP) the outbound does not carry. `ipv6_probe` checks whether IPv6
really goes through the node, by a TLS handshake through it. For UDP that is enough. For TCP
behind a `sniff` line, the line also needs the `tcp_lookahead` key: it takes TCP further down the
rules without a name, to the outbound.

By default the keys are absent and the core behaves like upstream sing-box. The keys work in any
build, with no build tag. Upstream sing-box does not load a config that has them.

The cost: rules by name are not visible in the nameless pass, and a flow that the main pass would
send elsewhere by name may be refused. That is why the recommended form sends only IPv6 through
the nameless pass ([below](#recommended-form-fast_fail-true-and-the-nameless-pass-for-ipv6-only)).

### Key forms

`lx.fast_fail` — which checks are on:

| Value | Checks |
|---|---|
| no key, `false` | off |
| `true` | everything by default: the three `auto` checks and the probe with its defaults |
| an object | `auto` and `ipv6_probe`; a key not named takes its default, at every level |
| `{ "auto": false, "ipv6_probe": false }` | off |

`true` is exactly this object:

```json
"fast_fail": {
  "auto": { "ip_version": true, "allowed_ips": true, "network": true },
  "ipv6_probe": {
    "exclude": ["wireguard", "openvpn-client", "openconnect", "masque-client"],
    "addresses": ["2606:4700:4700::1111", "2001:4860:4860::8888", "2400:3200::1",
                  "1.1.1.1", "8.8.8.8", "223.5.5.5"],
    "ttl": "30m", "timeout": "5s"
  }
}
```

- `auto` — `true`, `false` or an object of three booleans; a key not named in the object is
  `true`:
  - `ip_version` — the outbound has no address of the destination's IP version;
  - `allowed_ips` — the destination is outside the WireGuard peers' `allowed_ips` or outside the
    routes of the `tailscale` tailnet;
  - `network` — the outbound does not carry the flow's network.
- `ipv6_probe` — `true`, `false` or an object; a key not named takes its default:
  - `exclude` — the outbound types that are not probed; `wireguard` covers WireGuard, AmneziaWG
    and WARP over WireGuard; `[]` probes every type, tunnels included;
  - `addresses` — IP addresses written as numbers, port 443; the IPv6 ones are the probe, the
    IPv4 ones are the control; at least one of each. Every server has to support TLS 1.3 with
    X25519MLKEM768, otherwise the node is taken for one that does not answer;
  - `ttl` — after this time the mark is aged;
  - `timeout` — how long the probe waits for answers.

So `{}` and `{"auto": true}` turn the probe on too. The probe is turned off only explicitly:
`"ipv6_probe": false`. A list in `exclude` or `addresses` replaces the default list; it is not
merged with it.

The flat form `{"ip_version": true, "allowed_ips": true}` of the 1.14 line is a load error here:
`lx.fast_fail.allowed_ips is the form of the 1.14 line; here it is lx.fast_fail.auto.allowed_ips`.
The keys are checked in sorted order, so with both keys the error names `allowed_ips`; with
`ip_version` alone it names `ip_version`.

`tcp_lookahead` — a key of the `sniff` action in `route.rules`: which TCP flows go past the line
further without a name. Unlike `lx.fast_fail`, a key not named in its object is off:

| Value | Which TCP flows go on | Outbound checks |
|---|---|---|
| no key, `false`, an object with no checks | none: stop at the line | — |
| `true` | IPv4 and IPv6 | all of those in `lx.fast_fail`, the probe included |
| `{ "ip_version": [6] }` | IPv6 only; IPv4 stops at the line | `auto.ip_version` and the probe |
| `{ "ip_version": [4, 6], "allowed_ips": true }` | IPv4 and IPv6 | `auto.ip_version`, `auto.allowed_ips`, the probe for IPv6 |
| `{ "allowed_ips": true }` | IPv4 and IPv6 | `auto.allowed_ips` only |
| `{ "network": true }` | IPv4 and IPv6 | `auto.network` only |

The `ip_version` list does two things: it picks the IP versions that go on, and it turns on for
them the `auto.ip_version` check and, for IPv6, the probe. The probe has no key of its own in
`tcp_lookahead`. `tcp_lookahead` only narrows `lx.fast_fail`: a check that is not in
`lx.fast_fail` is a load error; an enabled `tcp_lookahead` without `lx.fast_fail` is one too. The
off forms (`false`, `{}`) are never an error, even with `lx.fast_fail` off; an empty list
`ip_version: []` is an error. On a line that does not let TCP in (`network: udp`), the key does
nothing. The canonical form of the config (`GetRunningConfig`) keeps `true` as `true` and an
object with the keys as written, and drops the off forms of `lx.fast_fail` and `tcp_lookahead`.

```jsonc
"lx": { "fast_fail": true },
"route": {
  "rules": [
    { "action": "sniff", "tcp_lookahead": { "ip_version": [6] } }
  ]
}
```

### Which outbounds refuse, and on what grounds

`auto` reads the outbound's settings and the host's interfaces. It does not dial and does not
wake the tunnel. The checks go in the order `network`, `ip_version`, `allowed_ips`; the probe
comes after them.

| Outbound | `ip_version` | `allowed_ips` |
|---|---|---|
| `wireguard` endpoint: WireGuard, AmneziaWG, WARP over WireGuard | by `address` in the config; in any endpoint state: asleep, built lazily, torn down (`lx.wg.idle`) | by `peers[].allowed_ips` in the config |
| `openvpn-client` endpoint | by the current session's addresses; `block-ipv6` in the config or from the server means no IPv6 | — |
| `openconnect`, `ikev2-client`, `sstp-client` endpoints | by the current session's addresses | — |
| `masque-client` endpoint (WARP over MASQUE included) | by `address` in the config, in any endpoint state, asleep by `on_demand` or `lx.masque.idle_timeout` too; without `address`, by the addresses the server gave the current session | — |
| `direct` | by the addresses of its interface: `bind_interface`, or the default interface | — |
| `socks` with `version` 4 or 4a | refuses every IPv6 destination: the protocol has no IPv6 | — |
| `tailscale` endpoint | — | by the routes of the tailnet: device addresses, subnets behind subnet routers, `0.0.0.0/0` and `::/0` with an exit node |

- A tunnel with an MTU below 1280 counts as a tunnel without IPv6: IPv6 needs an MTU of at least
  1280.
- `openvpn-client`, `openconnect`, `ikev2-client`, `sstp-client` and a `masque-client` without `address` have no addresses
  without a session (still connecting, reconnecting), and there is no refusal. The routes these
  sessions announce are not checked by `allowed_ips`.
- `direct` reads the interface addresses again at every check. A loopback destination (`::1`)
  always passes. A link-local destination needs any IPv6 address on the interface, `fe80::` too;
  a ULA destination needs a ULA or a global address; any other IPv6 destination needs a global
  one; an IPv4 destination needs an IPv4 address. Without a known interface there is no refusal.
- `tailscale` before its network map arrives has no routes, and there is no refusal.
- `network`: UDP is refused by `shadowtls`, `ssh`, `tor`, `naive` without `udp_over_tcp`,
  `socks` 4 always, `socks` 4a without `udp_over_tcp`, and any protocol with `network: tcp`; TCP
  is refused by a protocol with `network: udp`. `http` declares UDP and does not refuse.
- A `selector` is checked by its current choice. A `urltest` picks a node per connection, so it
  refuses only if every one of its nodes refuses; one node that lets the flow through is enough
  for no refusal.
- A node with `detour` is checked itself: the `detour` under it carries the tunnel, not the app's
  connection.
- Never refuse: `bridge`, `masque-server`, `openvpn-server`, `chain`, `block`. Proxy
  protocols (VLESS, Trojan, Shadowsocks and the rest) refuse only by `network` and by the probe.
- WireGuard without `allowed_ips` carries every address, and the `allowed_ips` check refuses
  nothing.
- A destination that `route-options` replaced with a name (`override_address` with a domain) is
  not checked: its IP version is decided by DNS in the main pass.
- ICMP flows (ping) are not checked.

What `auto` passes, the probe still judges. A WireGuard server may give the client an `fd00::`
address and have no NAT66: `auto` sees an IPv6 address, and IPv6 does not go through. With the
default `exclude` the probe does not test WireGuard; such a tunnel is caught only with
`exclude: []`.

### How the IPv6 probe works

**Whom it probes.** Every outbound whose type is not in `exclude`, `direct` and `tailscale`
included. A group is not probed itself: the node the group resolves to is. `block` and `dns` are
never probed, and neither is a node that carries no TCP (`network: udp`): the probe is TCP, so it does
not judge IPv6 through such a node. Each outbound keeps a mark: unknown, works, or does not work, with the time it was
set.

**Which flows it judges.** Only flows to global IPv6 addresses, and only after `auto` has let them
through. `::1`, `fe80::/10`, `fc00::/7`, multicast, `::` and IPv4-mapped addresses are not judged
by the probe. By the node's mark:

| Mark | What happens |
|---|---|
| works | the flow passes |
| does not work | refusal: `does not carry IPv6: no TLS answer through it` |
| unknown | refusal: `IPv6 is not probed yet`; the probe starts in the background, and the app moves to IPv4 at once |

**When it runs.** Only after real traffic through the node: the first bytes received through it
on a connection whose destination is not an IPv6 address, or the first IPv6 flow to it while the
mark is unknown or aged. One probe per node at a time. A node with no traffic is not probed. In a
`urltest` group only the node it selects now is probed.

**What it sends.** TCP to port 443 of every address in `addresses` at once, through the outbound
itself (with its `detour`), then a TLS 1.3 handshake with X25519MLKEM768. The ClientHello is about
1.6 KB and the answer 4.8–5.7 KB, so full-size packets go both ways and the 1280-byte IPv6 floor
is checked too. The certificate is not checked, and no data is sent. Only a completed handshake is
an answer. A server from your own `addresses` that lacks TLS 1.3 or X25519MLKEM768 refuses the
handshake and counts as silent.

**How it reads the answer.**

- Any IPv6 address answered — works.
- An IPv4 address answered and no IPv6 one within `timeout` — does not work.
- Nobody answered — no mark is set. A proxy node stays unknown and keeps refusing IPv6. Through
  `direct` and through a tunnel taken out of `exclude`, IPv6 passes as if there were no probe:
  the probe leaves from the user's own network, and silence there says nothing about IPv6.

**A retry after silence.** After a probe that got no answer at all, traffic repeats the probe at
most once in 5 minutes, over one pair: the k-th IPv6 and the k-th IPv4 address, the next pair
each time (with the defaults: Cloudflare, Google, Alibaba DNS, and round again). A pair that
answers over either family starts the full probe at once; only the full probe sets the mark.

**`ttl`.** It only ages the mark. An aged mark keeps acting until a new probe, started by
traffic, confirms or changes it.

**When the mark is reset.**

- A proxy node: only when the outbound is created again, at a config reload. Its IPv6 leaves on
  its server, so a change of the client's network or of `detour` does not reset it.
- `direct` and a tunnel taken out of `exclude`: at a change of the interface or its addresses,
  and at a change of the path to the node (`detour`, resolved through groups). The reset also
  clears the 5-minute pause and the pair queue.

**The cost in traffic.** A full probe is six handshakes of about 7 KB, about 42 KB. With
`ttl: 30m` that is under 90 KB per hour per node with live traffic. A node or a network that
answers nothing costs about 14 KB once in 5 minutes, no more than about 170 KB per hour.

**Why the third pair is Alibaba DNS.** The probe of a proxy node leaves from its server, but the
probe of `direct` leaves from the user's own network. In China Cloudflare and Google are blocked;
without any answer `direct` would stay unknown and refuse IPv6 for good. Alibaba DNS works in
China and is not blocked in Russia or Iran.

### How the early pass runs with `lx.fast_fail`

**UDP.** The pass walks the rules as without the key. Where it asks an outbound — at `route` and
at the end of the rules — the outbound is checked first. A failed check is a refusal to the app.
Otherwise the outbound answers itself, as without the key: packets, "accept" or its own refusal.
A `bypass` line with an outbound is not checked. Where the pass stops before the outbound — a QUIC
ClientHello in two packets, an empty datagram — the flow is accepted without a check.

**TCP before the first `sniff` line.** The same as UDP: `route` or the end of the rules above any
`sniff` line checks the outbound.

**TCP at a `sniff` line without `tcp_lookahead`.** Stop: accept, as without the key.

**TCP at a `sniff` line with `tcp_lookahead`.** If the line lets the flow's IP version through,
TCP goes further down the rules without a name: there is no sniffing, `domain` and `protocol` are
empty. A name exists only if it came from FakeIP or reverse mapping. Then by the first rule that
matches:

| Matched | What happens |
|---|---|
| `route` | outbound check: a refusal is a refusal to the app. Otherwise the outbound answers itself: its refusal or silent drop is carried out, "packets" and "accept" become "accept" |
| end of rules | check of `route.final`: a refusal is a refusal to the app, otherwise "accept" |
| `reject` | refusal (`method: drop` drops silently). The rule matched without a name, and the app acts on its own from there. The line's counter works as everywhere: after 50 hits in 30 s without `no_drop` — silent dropping |
| `route-options` | changes the address or port, the pass goes on; the check looks at the new address |
| `sniff` with `tcp_lookahead` | if the line lets the IP version through — the pass goes on with the intersection of both lines' checks; if not — stop: accept |
| `sniff` without `tcp_lookahead` | stop: accept |
| `resolve` | not carried out: no DNS query per SYN; the pass goes on |
| `hijack-dns`, `bypass` and everything else | stop: accept |

The nameless pass never carries TCP as packets and never lets it past the core. It ends in a
refusal, a silent drop or "accept". An accepted flow goes to the main pass unchanged: sniffing,
rules by name, dialing.

### What the app gets

- TCP: an RST in reply to the SYN, from the destination address, before the handshake. The app
  gets "connection refused" and moves on to the next address.
- UDP: ICMP port unreachable from the destination address. A connected UDP socket gets
  "connection refused" on the next call.
- The same on the own stack, on `system` and in the `auto_redirect` queue. In the
  `auto_redirect` queue the Linux kernel sends the TCP RST.
- A repeated SYN or datagram of the same flow (same addresses and ports) gets the same answer
  without a new check while the flow keeps sending: TCP — a short term for an unfinished
  handshake, UDP — `udp_timeout`. A flow refused while the OpenVPN session had no IPv6 stays
  refused while it keeps sending, even if the session has since received IPv6.

### Recommended form: `fast_fail: true` and the nameless pass for IPv6 only

The recommended form for config generators (L×Box, the launcher):

```jsonc
"lx": { "fast_fail": true },
"route": {
  "rules": [
    { "action": "sniff", "tcp_lookahead": { "ip_version": [6] } },
    // rules by name, rules by address
  ]
}
```

Only TCP over IPv6 goes without a name, because over IPv6 the app has somewhere to go after a
refusal: the same site's IPv4 address, which takes the ordinary path, with sniffing and rules by
name. IPv4 usually has no fallback address. A refusal that arrives over IPv4 before the name
leaves the app without the site.

`fast_fail: true` brings the probe too, and the `ip_version` list brings it for IPv6, so this form
gets the probe with no change.

Refusals that need no name (`reject` by `ip_version`, by port) are still best placed above `sniff`
([section 6](#6-refusals-that-need-no-name-go-above-sniff)): they work without `lx.fast_fail` and
with any outbound.

> ⚠️ The nameless pass for IPv4 (`true` or a list with `4`) with an unconditional `reject` below
> refuses every IPv4 site the main pass would let through by name. The core loads such a config
> without an error. Keep `{"ip_version": [6]}`, or put
> [the boundary](#the-boundary-a-second-sniff-line-stops-the-nameless-pass) before the `reject`.

### Examples: a connection and what happens to it

All examples have `"lx": {"fast_fail": true}` and the `system` stack. `wg-v4` is a WireGuard
endpoint with an IPv4 address only and without `allowed_ips`. WireGuard is in the
default `exclude`, so the probe does not test `wg-v4`.

**A tunnel without IPv6 at the end of the rules.**

```jsonc
{ "action": "sniff", "tcp_lookahead": true }
// route.final: "wg-v4"
```

| Connection | What happens |
|---|---|
| TCP to an IPv6 address | the nameless pass reaches the end of the rules, `wg-v4` has no IPv6 — refusal; a dual-stack app moves to IPv4 |
| TCP to an IPv6 address, `tcp_lookahead: {"ip_version": [6]}` | the same |
| TCP to an IPv4 address, `tcp_lookahead: {"ip_version": [6]}` | IPv4 stops at the `sniff` line: accept, then the ordinary path through `wg-v4` |
| TCP to an IPv6 address, the `sniff` line without `tcp_lookahead` | stop at `sniff`: accept, then a break — as without `lx.fast_fail` |
| UDP to an IPv6 address (a DNS query) | the `wg-v4` check refuses, ICMP on every stack; without `lx.fast_fail` the `system` stack is silent for 3 s |

**Sites from a list go direct, the rest are refused.** The domain list is a `rule_set` tagged
`local-domains`, for example `russian:ru-domains` or `geosite-cn`.

```jsonc
{ "action": "sniff", "tcp_lookahead": { "ip_version": [6] } },
{ "rule_set": ["local-domains"], "outbound": "direct-out" },
{ "action": "reject" }
```

| Connection | What happens |
|---|---|
| TCP over IPv6 to a site from the list | without a name the list does not match, `reject` matches — refusal. The app moves to IPv4; IPv4 stops at `sniff`, the main pass finds the name and sends it to `direct-out`. IPv6 is not used for sites from the list |
| TCP over IPv6 to a site not on the list | a refusal instead of a break |
| TCP over IPv4 to a site not on the list | stop at `sniff`: accept, the main pass hits `reject`, a break |
| the same with `tcp_lookahead: true` and TCP over IPv4 to a site from the list | a refusal before the name: the site is unreachable over IPv4, though without `tcp_lookahead` it works |

**The list goes direct, the rest into a tunnel without IPv6.**

```jsonc
{ "action": "sniff", "tcp_lookahead": true },
{ "rule_set": ["local-domains"], "outbound": "direct-out" }
// route.final: "wg-v4"
```

| Connection | What happens |
|---|---|
| TCP over IPv6 to a site from the list | without a name the list does not match, the end of the rules is `wg-v4` without IPv6 — refusal, though by name the flow would go to `direct-out`. The app moves to IPv4 |
| TCP over IPv4 to a site from the list that has no IPv6 | goes without a name, `wg-v4` lets IPv4 through — accept; the main pass sends it to `direct-out`. If `wg-v4`'s `allowed_ips` does not cover the address — refusal, and the app has no other address. `{"ip_version": [6]}` rules this out: IPv4 goes by name |

**Measured on the 2026-12-19 stand of the 1.14 line.** A NanoPi board, network namespaces, network latency under a
millisecond; rules as in the L×Box template: `sniff` first, the end of the rules is WireGuard with an
IPv4 address only. "Dual-stack" is `curl` to a name with both an IPv6 and an IPv4 address, IPv6
first.

| Probe | Without `lx.fast_fail` | With `"lx": {"fast_fail": true}` |
|---|---|---|
| TCP to an IPv6 address, `tcp_lookahead: {"ip_version": [6]}` | connected in 3–6 ms, then a break; dual-stack got no answer over IPv4 | refusal in 3–4 ms; dual-stack got an answer over IPv4 in 31–40 ms |
| UDP to an IPv6 address | `system` — 3 s of silence; `gvisor`, `mixed` — ICMP in 7–8 ms | ICMP in 4 ms on every stack |
| TCP to an IPv4 address outside `allowed_ips`, `tcp_lookahead: true` | connected, no answer until the `curl` timeout (10 s) | refusal in 3 ms |

The result is the same on the `system`, `gvisor` and `mixed` stacks. The boundary trick on the same
stand behaved as described [below](#the-boundary-a-second-sniff-line-stops-the-nameless-pass).

**A node group and `allowed_ips`.**

| End of the rules | Connection | What happens |
|---|---|---|
| `urltest` of `wg-v4` and a VLESS node | TCP to an IPv6 address, `tcp_lookahead: true` | the VLESS node's probe mark decides: works — accept; unknown or does not work — refusal |
| `urltest` of `wg-v4` and an AmneziaWG node also without IPv6 | TCP to an IPv6 address, `tcp_lookahead: true` | both refuse — refusal |
| WireGuard with `allowed_ips: ["10.0.0.0/8"]` | TCP to 8.8.8.8, `tcp_lookahead: true` | outside `allowed_ips` — refusal |
| the same | TCP to 8.8.8.8, `tcp_lookahead: {"ip_version": [6]}` | IPv4 does not go without a name — accept |

### The boundary: a second `sniff` line stops the nameless pass

A `sniff` line without `tcp_lookahead` below the first one stops the nameless pass. Rules between
the two lines work both in the nameless pass and in the main pass; rules below the second line
work only in the main pass, by name. This is the recommended form for a config where `reject` is
avoided only by a rule by name ("allowed by a domain list, the rest `reject`"): rules that need no
name sit between the lines and give a refusal, the main pass decides the rest.

```jsonc
{ "action": "sniff", "tcp_lookahead": { "ip_version": [6] } },
{ "rule_set": ["local-domains"], "outbound": "direct-out" },
{ "action": "reject", "port": 25 },
{ "action": "sniff" },
{ "action": "reject" }
```

| Connection over IPv6 | What happens |
|---|---|
| to port 25 | nameless pass, `reject` by port — refusal |
| to a site from the list | the nameless pass stops at the second `sniff`: accept. The main pass finds the name, the flow goes to `direct-out` over IPv6 |
| to other sites | accept at the second `sniff`; the main pass hits the last `reject`, a break |

Both `sniff` lines must have the same `sniffer` list (here — both without one). Then the second
line costs nothing in the main pass: the first line has already found the protocol, or failed to
find it with the same list ([section 4](#two-sniff-lines-in-one-rule-list)).

### Load errors

A config with a malformed key does not load. The error texts:

| Text | Cause |
|---|---|
| `lx.fast_fail must be true, false or an object` | wrong form |
| `lx.fast_fail: unknown key <key>` | typo in an object key |
| `lx.fast_fail.ip_version is the form of the 1.14 line; here it is lx.fast_fail.auto.ip_version` | the flat form of the 1.14 line; the same for `allowed_ips` |
| `lx.fast_fail.auto must be true, false or an object` | wrong form |
| `lx.fast_fail.auto: unknown key <key>` | typo in an `auto` key |
| `lx.fast_fail.auto.ip_version must be true or false` | the same for `allowed_ips` and `network` |
| `lx.fast_fail.ipv6_probe must be true, false or an object` | wrong form |
| `lx.fast_fail.ipv6_probe: unknown key <key>` | typo in an `ipv6_probe` key |
| `lx.fast_fail.ipv6_probe.exclude must be a list of outbound types` | not a list of strings |
| `lx.fast_fail.ipv6_probe.exclude: unknown outbound type <type>` | a type the core does not know |
| `lx.fast_fail.ipv6_probe.addresses must be a list of IP addresses` | not a list, a name instead of an address, an address with a zone, an IPv4-mapped address |
| `lx.fast_fail.ipv6_probe.addresses needs at least one IPv6 address (the probe) and one IPv4 address (the control)` | addresses of one version only |
| `lx.fast_fail.ipv6_probe.addresses: empty list; list the addresses, or leave the key out` | empty list |
| `lx.fast_fail.ipv6_probe.ttl must be a positive duration` | zero, negative or not a duration; the same for `timeout` |
| `tcp_lookahead must be true, false or an object` | wrong form |
| `tcp_lookahead: unknown key <key>` | typo in an object key |
| `tcp_lookahead.ip_version must be a list of IP versions: 4, 6` | a value other than 4 or 6, or not a list |
| `tcp_lookahead.ip_version: empty list; list the versions, or leave the key out` | empty list |
| `tcp_lookahead.allowed_ips must be true or false` | wrong form; the same for `network` |
| `route.rules[<i>]: tcp_lookahead requires lx.fast_fail` | `tcp_lookahead` with `lx.fast_fail` off |
| `route.rules[<i>]: tcp_lookahead.ip_version requires lx.fast_fail.auto.ip_version or lx.fast_fail.ipv6_probe` | an `ip_version` list while `lx.fast_fail` has neither `auto.ip_version` nor the probe |
| `route.rules[<i>]: tcp_lookahead.allowed_ips requires lx.fast_fail.auto.allowed_ips` | `allowed_ips: true` while `auto.allowed_ips` is off |
| `route.rules[<i>]: tcp_lookahead.network requires lx.fast_fail.auto.network` | `network: true` while `auto.network` is off |

`tcp_lookahead: true` with `lx.fast_fail` on is never an error: it takes the checks that are on.

### Diagnostics

With `log.level: debug` every refusal writes one line with the cause:

```text
DEBUG [3354371646 0ms] router: pre-match: fast-fail reject tcp connection from [2001:db8:ff::1]:35864 to [2001:db8::1]:80: outbound/wireguard[wg] has no IPv6 address
DEBUG [60158485 0ms] router: pre-match: fast-fail reject tcp connection from 172.19.0.1:43792 to 10.99.0.200:80: outside allowed_ips of outbound/wireguard[wg]
DEBUG [2982054310 0ms] router: pre-match: fast-fail reject tcp connection from [2001:db8:ff::1]:33454 to [2001:db8::1]:25: rule[3] matched without a name
```

For UDP the line says `udp connection`. The lines above are from the 2026-12-19 stand log, the
1.14 line; the format of the line is the same here.

| Line ending | Cause |
|---|---|
| `outbound/<type>[<tag>] has no IPv<v> address` | the tunnel has no address of this version |
| `outbound/<type>[<tag>] has MTU <mtu>, below the IPv6 minimum 1280` | the tunnel's MTU is below 1280 |
| `outbound/direct[<tag>] has no IPv6 address for <link-local\|ULA\|global> destinations on <interface>` | the interface of `direct` has no IPv6 address of the kind the destination needs |
| `outbound/<type>[<tag>] has no IPv4 address on <interface>` | the interface of `direct` has no IPv4 address |
| `outbound/socks[<tag>] is SOCKS4, without IPv6` | IPv6 through `socks` 4 or 4a |
| `outbound/<type>[<tag>] does not carry UDP` | the outbound has no UDP; `TCP` — for a protocol with `network: udp` |
| `outside allowed_ips of outbound/<type>[<tag>]` | the address is outside the WireGuard `allowed_ips` |
| `outside the routes of outbound/<type>[<tag>]` | the address is outside the tailnet's routes |
| `outbound/<type>[<tag>] does not carry IPv6: no TLS answer through it` | the probe found that IPv6 does not go through the node |
| `outbound/<type>[<tag>] IPv6 is not probed yet` | the node's mark is unknown; the probe starts in the background |
| `no member of outbound/urltest[<tag>] can deliver it` | every node of the group refused |
| `rule[<i>] matched without a name` | a `reject` matched in the nameless pass |

The probe writes its result at the `debug` level too:

| Line | Meaning |
|---|---|
| `fast-fail: ipv6 probe through outbound/<type>[<tag>]: works (<address>, <ms> ms)` | an IPv6 address answered; the address and the time of the first answer |
| `fast-fail: ipv6 probe through outbound/<type>[<tag>]: fails, no TLS answer in <timeout>` | IPv4 answered, IPv6 did not |
| `fast-fail: ipv6 probe through outbound/<type>[<tag>]: node does not answer over IPv4 or IPv6 in <timeout>, no mark` | nobody answered |
| `fast-fail: ipv6 probe through outbound/<type>[<tag>]: pair <IPv6>, <IPv4> does not answer, next in 5m` | a retry pair after silence got no answer |
| `fast-fail: ipv6 probe through outbound/<type>[<tag>]: no TLS answer over IPv4 or IPv6 in <timeout>, no mark; <address> refused the handshake: <error>` | nobody completed the handshake, but the server at `<address>` did answer with a TLS refusal: replace it in `addresses` with one that supports TLS 1.3 with X25519MLKEM768 |

The same ending `; <address> refused the handshake: <error>` is added to the `fails` and `pair`
lines when a server refused.

The rules a flow went through in the early pass are logged as `pre-match[<i>]` lines. The hit
counter records a refusal on the rule whose `route` led to the outbound, on the end of the rules,
or on the `reject` rule.

### Limitations

- Rules by name are not visible in the nameless pass: a `reject` rule, `route.final` or the
  outbound of a rule by address can refuse a flow that the main pass would send elsewhere by
  name. With `{"ip_version": [6]}` this affects IPv6 only, and the app moves to IPv4.
- It works only where the early pass runs: `tun`, the `auto_redirect` queue, tunnel peers. The
  `mixed`, `socks`, `http` inbounds do not change.
- The first IPv6 flows through a node that has not been probed yet are refused, even if IPv6
  works there; the app moves to IPv4, and IPv6 through the node starts working once the probe
  says so.
- A proxy node whose server answers nothing over either family stays unknown and keeps refusing
  IPv6.
- A UDP flow whose sniffing needs more than the first datagram (a QUIC ClientHello in two
  packets) is accepted without a check.
- Only apps with a connected socket see a UDP refusal.
- An app that does not move on to another address after a refusal (one address, no retry) sees a
  refusal instead of a break; the outcome for it is the same.

## 9. What the core cannot do

**Give a different error after "connected".** An established TCP connection has three outcomes
for the app: data, a close (FIN) or a reset (RST). After accepting, the core can only close, reset
or stay silent. The app gets "connection refused" only on a SYN that has not been answered yet.

**Hold the app's answer until the dial when `sniff` is in place.** For TCP with sniffing the order
is set by the protocol: handshake, data, name, rules, dial. The name arrives in the data, and the
data arrives after the handshake. The own stack holds the answer until the dial only without
sniffing ([section 3](#when-the-app-gets-connected)).

**Carry TCP as packets and sniff it.** Packet mode is chosen in the early pass, on the SYN, and
the name appears after "connected". For UDP both work together: the name is in the first
datagram.

**Pass a UDP refusal through a proxy node.** Proxy protocols carry no such feedback: if the node's
server cannot deliver a datagram, the app sees silence.
