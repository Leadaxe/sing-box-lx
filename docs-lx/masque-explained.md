# MASQUE: how it works and how sing-box-lx supports it

> 🌐 Русская версия: **[masque-explained.ru.md](masque-explained.ru.md)**.

> 🧭 **Where to look.** The fork's documentation has three levels, by the reader's question:
> [lx-config](lx-config.md): what the fork has and how to enable it;
> [protocols-transports](protocols-transports.md): every field, type, default, error text;
> the explained documents: how it works, why, how the fork does it and how it differs from vanilla.

MASQUE in its CONNECT-IP form ([RFC 9484](https://www.rfc-editor.org/rfc/rfc9484)) carries whole IP packets inside an HTTP connection. Cloudflare WARP works this way. In sing-box-lx the `masque-client` endpoint connects to it. The endpoint itself is upstream; the fork adds a WARP profile and idle sleep. This document explains what happens on the wire, why the defaults are what they are, and how the node behaves behind a relay, on a bad network and after idle.

The `masque` outbound from earlier fork versions is not in the core: a config with `"type": "masque"` does not load (`unknown outbound type: masque`). How to rewrite such a node: [protocols-transports §3.10](protocols-transports.md#310-migrating-from-the-masque-outbound).

Node keys and config examples are in [§7](#7-keys-and-examples). Error texts at load time are in the reference [protocols-transports §3](protocols-transports.md#3-masque-connect-ip--warp).

## Contents

- [1. CONNECT-IP: IP packets inside HTTP](#1-connect-ip-ip-packets-inside-http)
  - [1.1 The tunnel comes up with one request](#11-the-tunnel-comes-up-with-one-request)
  - [1.2 CONNECT-IP, not CONNECT-UDP](#12-connect-ip-not-connect-udp)
  - [1.3 The core does not register the device](#13-the-core-does-not-register-the-device)
  - [1.4 With a profile it is WARP, without a profile it is an RFC server](#14-with-a-profile-it-is-warp-without-a-profile-it-is-an-rfc-server)
  - [1.5 The exit country is the one the tunnel was opened from](#15-the-exit-country-is-the-one-the-tunnel-was-opened-from)
- [2. What an intermediary sees](#2-what-an-intermediary-sees)
  - [2.1 SNI is a neutral popular host](#21-sni-is-a-neutral-popular-host)
  - [2.2 A relay with sniffing sends the tunnel to a foreign host](#22-a-relay-with-sniffing-sends-the-tunnel-to-a-foreign-host)
- [3. HTTP/3 or HTTP/2](#3-http3-or-http2)
  - [3.1 Why fall back to HTTP/2](#31-why-fall-back-to-http2)
  - [3.2 The client remembers an HTTP/3 failure](#32-the-client-remembers-an-http3-failure)
  - [3.3 When to set the version explicitly](#33-when-to-set-the-version-explicitly)
  - [3.4 What the log shows](#34-what-the-log-shows)
- [4. Packet size](#4-packet-size)
  - [4.1 WARP drops inner IPv6 fragments](#41-warp-drops-inner-ipv6-fragments)
  - [4.2 The outer QUIC starts with a `mtu + 51` packet](#42-the-outer-quic-starts-with-a-mtu--51-packet)
  - [4.3 The tunnel survives a stream-based `detour`](#43-the-tunnel-survives-a-stream-based-detour)
  - [4.4 UDP fragmentation is allowed](#44-udp-fragmentation-is-allowed)
  - [4.5 Over HTTP/3 a packet carries at most 1408 bytes](#45-over-http3-a-packet-carries-at-most-1408-bytes)
  - [4.6 Over IPv6 a packet must pass through WARP whole](#46-over-ipv6-a-packet-must-pass-through-warp-whole)
  - [4.7 A burst of received packets needs a queue](#47-a-burst-of-received-packets-needs-a-queue)
- [5. Idle and wake-up](#5-idle-and-wake-up)
  - [5.1 `lx.masque.idle_timeout` puts the tunnel to sleep](#51-lxmasqueidle_timeout-puts-the-tunnel-to-sleep)
  - [5.2 Keepalive keeps the tunnel alive](#52-keepalive-keeps-the-tunnel-alive)
  - [5.3 `on_demand` pauses a node with no references](#53-on_demand-pauses-a-node-with-no-references)
  - [5.4 WARP cuts a download that stalls for about 55 s](#54-warp-cuts-a-download-that-stalls-for-about-55-s)
- [6. What comes from upstream and what from the fork](#6-what-comes-from-upstream-and-what-from-the-fork)
- [7. Keys and examples](#7-keys-and-examples)
  - [7.1 Node keys](#71-node-keys)
  - [7.2 WARP with default settings](#72-warp-with-default-settings)
  - [7.3 HTTP/2 only and sleep on a phone](#73-http2-only-and-sleep-on-a-phone)
  - [7.4 WARP through a relay](#74-warp-through-a-relay)
  - [7.5 A QUIC proxy over WARP](#75-a-quic-proxy-over-warp)
  - [7.6 Your own RFC 9484 server](#76-your-own-rfc-9484-server)
- [8. Verification](#8-verification)
- [9. Common failures](#9-common-failures)

---

## 1. CONNECT-IP: IP packets inside HTTP

### 1.1 The tunnel comes up with one request

The client opens an HTTP/3 connection over QUIC or an HTTP/2 connection over TLS to port 443 and sends one CONNECT request in it. Over HTTP/3 this is an Extended CONNECT: with `:protocol` `cf-connect-ip` for WARP and `connect-ip` for RFC servers. Over HTTP/2, WARP accepts a plain CONNECT with the header `Cf-Connect-Proto: cf-connect-ip`. The server answers and the tunnel is ready. From then on every client IP packet goes inside this connection: as a datagram over HTTP/3, in the request stream over HTTP/2.

On the client side the core runs its own userspace stack on the tunnel, like a WireGuard endpoint. An application opens an ordinary TCP or UDP connection, the stack turns it into IP packets, and the packets go into the tunnel. So TCP, UDP and ICMP all go through `masque-client`. The stack works with IP addresses, so the endpoint first resolves a domain through the core's DNS and only then opens the connection.

The endpoint opens the tunnel itself when the core starts and keeps it in a loop: connect, run the session, and after a drop connect again with a pause from 1 s to 1 minute. An application connection does not bring the tunnel up, but it waits for a tunnel that is coming up — after the start, a network change or a drop of a working tunnel — for up to 15 s. A connection made between two attempts gets `endpoint is not ready yet` at once, with the error of the last one, if that failed less than 5 s ago; later it starts the next attempt without waiting for the end of the pause and waits for the tunnel ([a node after the sleep of a phone](../SPECS/TASKS/221-MASQUE_PAUSE_CUT/SPEC.md)). If the device has slept and the server does not answer the first connection for 3 s, the endpoint opens an HTTP/3 tunnel again without waiting for the idle timeout. A check of a `urltest` group is refused at once while the tunnel is not ready, so that the wait does not end up in the measured delay. A manual measurement of the node waits for the tunnel and then starts the clock. After idle sleep ([§5](#5-idle-and-wake-up)) a connection wakes the tunnel and waits for it. With HTTP/3 and HTTP/2 both allowed, the opening waits 3 s for HTTP/3, then starts HTTP/2 next to it, and the first answer opens the tunnel ([§3](#3-http3-or-http2)).

### 1.2 CONNECT-IP, not CONNECT-UDP

MASQUE also has a CONNECT-UDP form ([RFC 9298](https://www.rfc-editor.org/rfc/rfc9298)): it carries UDP datagrams to one destination address. WARP works with whole IP packets, and `masque-client` is CONNECT-IP. MASQUE has only the word in common with the `id`/`ip`/`ib` fields of AmneziaWG ("masquerade sugar").

### 1.3 The core does not register the device

To connect to WARP, a device registers with Cloudflare and gets a key pair and addresses inside the WARP network. The application does this (LxBox, the launcher), and the core takes the ready values from the config: `private_key`, `public_key`, `address`. `address` holds the client's addresses inside the tunnel; they do not change. WARP does not send them at connect time, so with the `cloudflare` profile the `address` key is required. The exit address on the internet is different and changes on every new connection: WARP gives the address of the node of its anycast network that the client reached.

### 1.4 With a profile it is WARP, without a profile it is an RFC server

Without the `profile` key the endpoint behaves as upstream and expects a server per [RFC 9484](https://www.rfc-editor.org/rfc/rfc9484), for example the `masque-server` of the same sing-box: the `connect-ip` token, addresses assigned by the server, the certificate checked against the normal chain. Such a node does not connect to WARP.

`profile: cloudflare` adapts the endpoint to WARP. It sets the `cf-connect-ip` token, plain CONNECT on HTTP/2, the request headers, a neutral SNI and a 30 s keepalive, and from the two registration keys it makes a client certificate and a server key pin. All of this uses ordinary upstream keys: the same node can be written with them in full, without the profile, and a key written in the config wins over the profile value. The full table of substitutions is in [lx-config §4](lx-config.md#what-the-cloudflare-profile-fills-in).

### 1.5 The exit country is the one the tunnel was opened from

WARP lets traffic out in the country you connected to it from. Turn WARP on at home, and sites see you in your own country. A `detour` through a server abroad helps, but then all the traffic goes through that server, at its speed and within its limits.

WARP picks the country once, when the tunnel opens. The key `handshake.detour` builds on that: the node opens the tunnel through another node and then moves the ready connection to your direct line. The exit country stays that of the other node, and the traffic no longer goes through it.

```jsonc
{
  "outbounds": [
    { "type": "vless", "tag": "de-node", /* … */ }
  ],
  "endpoints": [
    {
      "type": "masque-client",
      "tag": "warp",
      "server": "162.159.198.2",
      "server_port": 443,
      "profile": "cloudflare",
      "private_key": "<…>", "public_key": "<…>",
      "address": ["172.16.0.2/32", "2606:4700:110:...::/128"],
      "handshake": { "detour": "de-node" }   // the tunnel is only opened through this node
    }
  ]
}
```

The node the tunnel is opened through is called the jump server. `handshake.detour` takes the tag of any node or group of the same config. A node that carries TCP is enough; if it carries UDP as well, an address of WARP that accepts HTTP/3 alone will do too. With a jump server in Germany, sites see you in Germany.

**How the connection goes:**

1. The node opens a connection to WARP through the jump server. WARP sees a German address and gives this connection an exit in Germany.
2. On your direct line the node makes a second, ordinary handshake with WARP and drops it. It carries no traffic; it is there for the network, which sees a normal beginning of a connection.
3. The first connection moves to the same direct line. WARP knows it by a number inside the packets, not by the address, so it does not break and the country stays.
4. From then on all traffic goes directly, and the jump server is needed only for the next opening.

**How the node goes through the jump server.** First it opens the connection to WARP over the UDP the jump server carries. If the jump server carries no UDP, if UDP has not opened in 5 s, if there is no answer for 2 s or the server that answered is not WARP, the node takes the fallback at once: it opens a temporary tunnel to the same address over HTTP/2 through the jump server, and its own connection inside it. It remembers for an hour, or until the network changes, that UDP did not work, and begins with the temporary tunnel all that time.

It does the same when the connection over UDP has opened and there was no answer for 5 s after the move to the direct line. Many servers stand behind one address of WARP, and some of them get no packets from the direct line when the connection was opened over UDP from another place; a connection opened inside the temporary tunnel comes to those that do. With a distant jump server up to a third of the openings over UDP end so, with a near one it did not happen once on the stand. If there is no answer after the temporary tunnel either, the direct line does not pass UDP to WARP: the opening fails, the error names both ways, and the next attempt begins with UDP again. The status field `handshakeDetourStage` shows the step the opening is at: `udp`, `tunnel` or `moving`. The key `mode` in the block `handshake` sets the way:

| `mode` | How the tunnel is opened |
|---|---|
| `"auto"` or no key | over the UDP of the jump server first, through the temporary tunnel if that fails |
| `"h3"` | over UDP only; if it does not work, there is no tunnel |
| `"h2"` | through the temporary tunnel at once, UDP is not tried |

**Why step 2.** Some networks, mobile and wired, cut a flow they have not seen begin. Without this step the connection comes to your line already open, and in such a network the tunnel is up but sites do not open. The step adds about 0.1 s to an opening, 0.4 s at most. If the handshake fails, the connection moves to the direct line all the same.

**When step 2 is in the way.** Other networks, on the contrary, do not let the beginning of such a connection through, and the tunnel does not open. The node sorts it out by itself: after an attempt that has not held the next one goes the other way, without step 2, then with it again, and so by turns. An attempt has held when the tunnel has worked for 30 seconds; the next opening begins the same way, until the network changes, the phone sleeps or the core restarts: then the node begins with step 2 again. If WARP does not accept your new address after the move, the node does not keep such a tunnel and opens it again at once the other way. `"warmup": false` in the block `handshake` turns step 2 off for good. `true` makes it every time: set it if the tunnel now and then opens and goes silent within a minute.

**What the network sees.** The address of WARP and the name from `tls.server_name`, as with an ordinary WARP node. With `false` there is no name on the direct line: it went inside the connection to the jump server.

What to know:

- **The jump server is needed at every opening of the tunnel:** at start, after a break, after a network change and after sleep. Between openings it may be off.
- **If the jump server is unavailable, there is no tunnel.** The core does not connect directly instead: you would exit in your own country without noticing. It retries by itself, with a pause from 1 s to 1 minute.
- **The tunnel takes longer to open:** usually about 1 s instead of 0.3 s, 2–3 s through a server in the US. On a line that does not carry large packets it is about 3 s, about 10 s at worst.
- **The server address has to accept HTTP/3.** Only the temporary tunnel needs HTTP/2: an address without it works with a jump server that carries UDP ([which addresses accept what](warp-servers-2027-01.md#addresses)).
- **Only HTTP/3 works.** The direct line has to let UDP through to WARP: such a node does not fall back to HTTP/2.
- **`detour` and `handshake.detour` do not go together:** the core does not load such a config. `detour` takes all the traffic through another node, `handshake.detour` only the opening.
- **The farther the country, the slower:** inside Cloudflare the traffic goes there and back.
- **Cloudflare chooses the exit country** and may change this rule. The core does not check the country.

**What is seen from outside.** The status of the node (`sing-box api masque`, `GetMasqueStatus`) shows which way the tunnel was last opened, whether the connection has moved to the direct line and why an opening failed ([fields](lxd-grpc-api.md#message-field-reference)). The log has an INFO line with the chosen way for every opening.

**If WARP with `handshake.detour` does not work,** go in this order:

1. Remove `handshake.detour` and find a name in `tls.server_name` with which ordinary WARP opens in this network, for example `"tls": { "server_name": "2gis.com" }`. The default is `www.cloudflare.com`; if the network does not let it through, another one is needed.
2. If you need another country, put `handshake.detour` back and keep the name. The node finds out by itself whether step 2 is needed.
3. If the tunnel opens only at the second try after every start of the core, every change of the network and every sleep, set `"warmup": false` in the block `handshake`: the first try will not be lost.

The opening step by step, the requirements for the server address and the error texts are in [protocols-transports §3.13](protocols-transports.md#313-opening-through-another-node--handshakedetour).

## 2. What an intermediary sees

### 2.1 SNI is a neutral popular host

From outside, the tunnel looks like TLS or QUIC to Cloudflare. The name in the ClientHello with the `cloudflare` profile is `www.cloudflare.com`, not the name of the MASQUE endpoint. A connection with the endpoint name (`consumer-masque.cloudflareclient.com`) is easy to tell apart and cut off: in measurements with it, CONNECT-IP on some uplinks silently timed out, while with `www.cloudflare.com`, `www.google.com` and other neutral names the same endpoint connected. A different name is set by `tls.server_name`.

Replacing the name is safe because the server is checked by key: the profile turns `public_key` into a certificate key pin. Some endpoints serve their certificate only to a ClientHello without a name; for them there is `tls.disable_sni: true`. The server key is still checked against `public_key`. Cores before rc.19 and a node with `tls.utls` need `tls.insecure: true` next to it: there the certificate chain is checked as well, and WARP does not pass it.

### 2.2 A relay with sniffing sends the tunnel to a foreign host

If `masque-client` goes through `detour` to an Xray relay with sniffing (`destOverride` without `routeOnly`), the relay reads the name from the first packet and sends the connection to that name. For WARP this is `www.cloudflare.com` or another neutral name, a foreign host. The tunnel does not come up: the key of the foreign server does not match the pin.

It is fixed on the relay with `routeOnly: true`. On the client side, [`lx.sniff_guard`](lx-block.md#lxsniff_guard--guard-against-rerouting-by-sni) hides the first packet from the sniffer: over HTTP/2 it splits the ClientHello, over HTTP/3 it puts a decoy byte before the QUIC Initial.

## 3. HTTP/3 or HTTP/2

### 3.1 Why fall back to HTTP/2

HTTP/3 is faster, and without the `version` key it is tried first. But on some paths QUIC does not pass, and there is no refusal, only silence:

- the endpoint silently ignores QUIC from a particular exit address;
- `detour` contains a hop that carries only TCP: HTTP CONNECT, or a VLESS or Trojan position lower in the chain;
- the network drops incoming UDP:443.

So fallback is allowed by default: if HTTP/3 has not opened the tunnel in 3 s, the client starts HTTP/2 through TCP:443 next to it. HTTP/3 goes on, and the tunnel comes up over the version that answers first; the other one is closed. On a lossy network HTTP/3 often answers in the fourth to sixth second, and that answer is not lost. On a working network HTTP/3 answers earlier and HTTP/2 is not started at all. The 3 s cover the server's answer to the tunnel request too: on a path where QUIC completes the handshake and then goes silent, the tunnel comes up over HTTP/2. The log names the version of each session ([§3.4](#34-what-the-log-shows)).

Both versions together have 15 s. That is the price: if the server rejects HTTP/2 quickly and HTTP/3 stays silent, the attempt lasts until HTTP/3 fails too, up to 15 s, and connections wait for the tunnel all that time. On a lossy network two handshakes run at once from the third second on.

A network change ends the opening that is running, whatever its version. A new one starts at once, with HTTP/3 again (unless `version` turns it off), and the interrupted attempt does not count as an error.

Upstream has a longer fallback chain: HTTP/3 → HTTP/2 → HTTP/1.1. WARP has no tunnel over HTTP/1.1, so with the `cloudflare` profile the descent stops at HTTP/2, and `version: 1` is a load error.

### 3.2 The client remembers an HTTP/3 failure

After an HTTP/3 failure (no answer in 3 s is one, if HTTP/2 has won) the client does not try it for a while and opens the tunnel over HTTP/2 at once. The pause starts at 5 s and doubles with each further failure, up to 5 minutes. A successful HTTP/3 resets it. One random failure costs one session on HTTP/2, and a path where QUIC is always closed settles at one HTTP/3 probe every 5 minutes. This is the behavior of the upstream client. A network change forgets the failure: in the new network the tunnel starts with HTTP/3 again.

An answer of WARP is not such a failure. If WARP answers over HTTP/3 but does not open the tunnel (status 403, a server error, a closed connection), the client goes to HTTP/2 at once, without the 3 s and without the pause: the path of HTTP/3 works, and the next opening starts with it. The exception is a refused registration: HTTP/2 would hear the same, so it is not tried ([§9](#9-common-failures)). This holds for a node with `profile: cloudflare`.

There is also a path on which HTTP/3 opens and small packets pass, but large ones are lost: under the tunnel there is another VPN, PPPoE or a mobile network with a smaller packet size. TCP works there: WARP asks the servers for smaller packets over IPv4, and the core does it over IPv6, where WARP does not go below 1280 bytes ([§4.6](#46-over-ipv6-a-packet-must-pass-through-warp-whole)). UDP and QUIC inside the tunnel cannot be made smaller this way. HTTP/2 passes them too, since TCP splits the stream to fit the path by itself: if they matter in such a network, set `version: 2`.

### 3.3 When to set the version explicitly

- The network drops UDP:443, or the node is always behind a TCP-only hop: `version: 2`. HTTP/3 is not tried at all.
- Fallback gets in the way, for example when testing the QUIC path itself: `version: 3` together with `disable_version_fallback: true`. The tunnel comes up only over HTTP/3. HTTP/2 does not start next to it, and where QUIC does not pass the node does not work.

### 3.4 What the log shows

The endpoint itself writes the lines, with the tag of the node: `endpoint/masque-client[warp]: …`.

| Line | Level | What it means |
|---|---|---|
| `tunnel established over h3` | INFO | the tunnel is up over HTTP/3: it answered within 3 s, or later but before HTTP/2 |
| `tunnel established over h2 (h3 failed: HTTP/3 unavailable: no answer in 3s)` | INFO | HTTP/3 was silent for 3 s, HTTP/2 started next to it and answered first |
| `tunnel established over h2 (h3 failed: HTTP/3 unavailable: <error>)` | INFO | HTTP/3 failed by itself; `<error>` is the reason from QUIC or from a `detour` node that carries no UDP |
| `tunnel established over h2 (h3 failed: unexpected status: 403 Forbidden)` | INFO | WARP answered over HTTP/3 and did not open the tunnel, HTTP/2 opened it; instead of the status there may be the reason the server closed the connection with |
| `tunnel established over h2` | INFO | HTTP/3 was not tried: the node has `version: 2`, or the core is built without `with_quic` |
| `connection closed: <error>` | ERROR | the attempt failed on every version, or a working tunnel dropped; the next attempt comes after a pause of 1 s to 1 minute |
| `connection closed: WARP refused the registration: it is deleted, or the key is not its own: <error>` | ERROR | WARP did not accept the registration of the node ([§9](#9-common-failures)) |

While the client remembers an HTTP/3 failure ([§3.2](#32-the-client-remembers-an-http3-failure)), the tunnel comes up over HTTP/2 at once, and the brackets hold the reason of the earlier failure. An attempt interrupted by a network change writes no `connection closed` line.

A refused connection writes a line of its own: `open connection to <address> using outbound/masque-client[warp]: endpoint is not ready yet: <error>`, where `<error>` is the reason of the last failed attempt. Waiting for the tunnel has no line. The same state without the log: [`sing-box api masque`](lx-cli.md#api-masque), and for apps the call [`GetMasqueStatus`](lx-observability.md#nodes-and-groups).

## 4. Packet size

The rule common to every node type and an index of symptoms are in
[Packet size in a tunnel](mtu-ipv6-quic.md). Below is what concerns MASQUE only.

### 4.1 WARP drops inner IPv6 fragments

The tunnel splits an inner packet larger than `mtu` into fragments. WARP passes IPv4 fragments and drops IPv6 fragments. So a node on top of `masque-client` (through `detour`, in a group or at a `chain` position) whose packet does not fit in `mtu` is silent over IPv6 and works over IPv4. A typical case is a QUIC proxy (TUIC) with a 1280-byte packet: over IPv6 that is 1328 bytes. Hysteria2 imitates Chrome by default, and its packet, 1278 bytes with the headers (1286 with `obfs`), passes with `mtu` 1300. Measurement on a clean channel, 2026-10-09: with `mtu` 1280, no more than 1232 bytes of UDP payload pass over IPv6; with `mtu` 1340, no more than 1280.

A node on top of `masque-client` gets a packet size that fits `mtu` automatically: [`lx.detour.mtu_align`](lx-block.md#lxdetourmtu_align--path-mtu--packet-size-alignment) does this. By hand: `initial_packet_size: 1252` on the QUIC node (for `mtu` 1300) or `mtu: 1340` on `masque-client`; the second needs an outer path of about 1440 bytes to WARP. The same happens to programs that send large packets themselves: [§4.6](#46-over-ipv6-a-packet-must-pass-through-warp-whole).

### 4.2 The outer QUIC starts with a `mtu + 51` packet

The connection to the WARP server is itself QUIC and itself searches for the allowed packet size. The core starts straight at `mtu + 51` bytes (1351 at `mtu` 1300), so that an inner packet of size `mtu` fits in one datagram from the first packet and not after the first probe.

The datagram has a ceiling: over HTTP/3 the tunnel MTU is at most 1408, see [§4.5](#45-over-http3-a-packet-carries-at-most-1408-bytes).

### 4.3 The tunnel survives a stream-based `detour`

WARP sends probe packets of 1453–1462 bytes into every HTTP/3 session, larger than the client announces. An ordinary UDP socket truncates such a packet, and QUIC discards it. Through a stream-based `detour` (VLESS UDP over WebSocket, gRPC, XHTTP) the same packet caused a read error, and the tunnel died 1–5 s after coming up. The core truncates such packets the same way a socket does, so HTTP/3 works through such a `detour`. The same applies to Hysteria2 and TUIC.

Such a `detour` has a second quirk: its connection cannot set a read deadline, and QUIC relies on one when it closes a failed attempt. The core adds this deadline itself. Without it a failed HTTP/3 connect would not return and the fallback to HTTP/2 would not start.

### 4.4 UDP fragmentation is allowed

An ordinary node marks a datagram "do not fragment". For `masque-client` fragmentation is allowed by default: the tunnel adds headers to the packet, and when it is nested in another tunnel the outer datagram grows past the MTU. With the ban it would vanish silently: on a stand with an outer MTU of 1300 the upstream client without this fix lost HTTP/3 completely. An explicit `udp_fragment: false` brings the ban back.

### 4.5 Over HTTP/3 a packet carries at most 1408 bytes

Over HTTP/3 one packet of the tunnel travels whole inside one QUIC packet, and the client sends no QUIC packets larger than 1452 bytes. Part of them goes to the headers:

```
 bytes
      ┌────────────────────────────────────┐
   40 │ IPv6 header (IPv4 has 20)          │
    8 │ UDP header                         │
      ╞════════════════════════════════════╡ ◄─ the QUIC packet starts here,
    1 │ first byte of the header           │    at most 1452
 ≤ 20 │ connection ID                      │
  ≤ 3 │ packet number                      │
      ├────────────────────────────────────┤ ◄─ encrypted from here
    1 │ type of the content                │
  ≤ 2 │ request number                     │
    1 │ MASQUE mark                        │
      │ ┌────────────────────────────────┐ │
 1408 │ │ the whole packet of the tunnel │ │ ◄─ this is the mtu
      │ └────────────────────────────────┘ │
   16 │ encryption tag                     │
      └────────────────────────────────────┘

 1 + 20 + 3 + 1 + 2 + 1 + 1408 + 16 = 1452
 1452 + 8 + 40 = 1500 — the usual packet size of a network
```

"≤" marks a field of variable length. The largest length it can have in our node is taken, so a packet of 1408 bytes always fits.

| What takes the room | Bytes | Left |
|---|---|---|
| first byte of the header | 1 | 1451 |
| connection ID | 20 | 1431 |
| packet number | 3 | 1428 |
| encryption tag | 16 | 1412 |
| type of the content | 1 | 1411 |
| request number | 2 | 1409 |
| MASQUE mark | 1 | 1408 |

If `mtu` in the config is higher, over HTTP/3 the tunnel works with 1408, and the log has the WARN `mtu 1440 exceeds the HTTP/3 limit, using 1408`. Over HTTP/2 there is no such limit, packets travel in a stream, and the default `mtu` is below it anyway. The proof of every byte is in [the calculation of the limit](../SPECS/TASKS/196-MASQUE_H3_MTU_LIMIT/SPEC.md#limit-calculation).

### 4.6 Over IPv6 a packet must pass through WARP whole

WARP drops IPv6 packets that are split into parts. The same requests to nine addresses, measured on 2026-12-22:

| How the IPv6 request was sent | Answers |
|---|---|
| in two parts, without WARP | 20 of 20 |
| in two parts, through WARP over HTTP/3 | 0 of 20 |
| in two parts, through WARP over HTTP/2 | 0 of 20 |
| as a whole packet of 1280 bytes, through WARP | 10 of 10 over HTTP/3 and 10 of 10 over HTTP/2 |

Split IPv4 packets pass through WARP.

It shows on QUIC. With `mtu` 1280, no more than 1232 bytes of UDP data pass whole over IPv6, and the first QUIC packet of some programs is larger: Chrome has 1250 bytes of data, a packet of 1298 bytes; programs built on quic-go have 1280 and 1328. Such a connection does not come up over IPv6 and ends with a timeout. QUIC over IPv4 works, and so does TCP over IPv6, so a site available over TCP opens.

So with the `cloudflare` profile a node without the `mtu` key works with 1300: the packet of Chrome fits. Without the profile, for your own server, the default stays 1280. An `mtu` set in the node applies as written.

Programs with a packet larger than 1300 need a larger node `mtu`. With `mtu` 1360, QUIC over IPv6 comes up with both sizes of the first packet; a packet of 1328 bytes already passes with `mtu` 1328.

The `mtu` of the `tun` inbound must not be smaller than the packet either. With `mtu` 1280 on `tun` the program gets the error `message too long` from the system at once, and a larger node `mtu` does not help. A `tun` without the `mtu` key or with `mtu` 1500 is fine.

The price is room on the path to WARP. For an outer HTTP/3 packet to pass unsplit, the path must carry `mtu` + 79 bytes when the server address is IPv4 and `mtu` + 99 when it is IPv6:

| Node `mtu` | Server over IPv4 | Server over IPv6 |
|---|---|---|
| 1280 | 1359 | 1379 |
| 1300 | 1379 | 1399 |
| 1360 | 1439 | 1459 |

An ordinary path of 1500 bytes has the room. A narrower one (PPPoE, a mobile network, another VPN) may not. If the network there also drops the fragments of outer packets, a node with 1300 goes over to HTTP/2 on a path narrower than in the table, and `mtu: 1280` keeps HTTP/3 there, but then QUIC from Chrome does not come up over IPv6.

Downloads over TCP need less room. Over IPv4 WARP makes their packets smaller to fit the path. Over IPv6 it does not go below 1280 bytes and itself drops what does not fit: this happens on a path narrower than 1361 bytes (1381 for an IPv6 server), with any `mtu`. So over HTTP/3 the core asks the servers for smaller packets itself: when a TCP connection over IPv6 opens, it announces that it takes at most 1087 bytes of data per packet. On a path of 1500 bytes the large packets with which WARP measures the path arrive about a second after the tunnel opens. After two of them new connections use the full size, and those already open stay as they are. The price of the smaller size is about 12% more packets; a download of 10 MB on a path of 1500 took about 13% longer with it.

### 4.7 A burst of received packets needs a queue

Over HTTP/3 the tunnel's packets come from the network in bursts, and the core hands them to the device one by one: with a `tun` inbound every packet is a system call. While it is busy, the packets wait in the QUIC library. Up to rc.15 it kept 32 and dropped the rest; the measurements below are of that library. Nothing breaks: the TCP connections inside the tunnel send the lost packets again, and the download slows down. Over HTTP/2 the tunnel is a TCP stream, it waits for the reader and loses nothing.

`lx.masque.receive_queue` adds a queue of the core's own: one goroutine only takes packets from the library, another hands them to the device in the same order. When the queue is full, new packets are dropped, as before. Since `v1.15.0-lx.1-rc.16` the QUIC library itself keeps up to 1024 received packets, with the key or without it, so the key is no longer needed; it works as before.

Measured on 2026-12-22 on a router board (NanoPi, 4 × Cortex-A55) with live WARP, over IPv4:

| Through `tun` | Without the key | `512` | HTTP/2 |
|---|---|---|---|
| One download, 20 MB | 9.0 MB/s | 10.4 MB/s | 10.4 MB/s |
| Four downloads at once | 6.9 MB/s | 9.0 MB/s | 10.5 MB/s |
| 1 MB | 0.60 s | 0.56 s | 0.54 s |
| Ping during a download, median / slowest tenth | 42 / 47 ms | 47 / 64 ms | 47 / 88 ms |

Through a `mixed` inbound one download was not faster (9.1 and 9.2 MB/s): there a packet goes to the device without a system call. On a fast processor the gain is probably smaller too.

Do not set the key where memory is short: a loaded tunnel takes up to 0.7 MB with `512` and up to 1.5 MB with `1024`. Only waiting packets take it. The empty queue is 14 KB per tunnel open over HTTP/3; a sleeping tunnel and a tunnel over HTTP/2 have none.

## 5. Idle and wake-up

### 5.1 `lx.masque.idle_timeout` puts the tunnel to sleep

Sleep is set by one key in the root `lx` block, `lx.masque.idle_timeout`. It applies to all `masque-client` endpoints of the config; the node has no key of its own. After this period without packets and connections, the tunnel closes and stops sending keepalive. The next packet or connection brings it up again: this is a full handshake and a new CONNECT. The connection that woke the tunnel waits for it up to 15 s; packets that arrive in that time wait in a queue and go out when the tunnel is ready. On a phone, sleep saves battery; on a router and a desktop, wake-up costs more, so there is no sleep by default.

What keeps it awake: any IP packet into or out of the tunnel and any new connection. A `urltest` group that checks nodes more often than the sleep period keeps the tunnel up. The tunnel's own keepalive does not count as activity.

Through WARP an open connection keeps the tunnel awake even when the program is silent: a packet arrives from the far side about every 16 s. The sleep period counts from the moment the last connection closes.

Connections open at the moment of falling asleep do not continue after wake-up. The core's stack is not touched by sleep, but WARP does not remember connections from the previous session and resets them. Checked on WARP on 2026-12-20, two connections out of two.

### 5.2 Keepalive keeps the tunnel alive

While the tunnel is not asleep, keepalive holds it: otherwise the server and the provider's NAT drop a quiet connection. With the `cloudflare` profile the period is 30 s, without a profile it is the upstream 10 s; `keep_alive_period` sets your own. On HTTP/3 the actual period is at most half of the QUIC idle timeout: with the 30 s timeout that applies when the config sets no other, that is 15 s.

### 5.3 `on_demand` pauses a node with no references

The upstream key `on_demand: true` solves a different problem: "many nodes, one works". The tunnel of such an endpoint is paused while nothing in routing refers to it or while the device is paused, and comes up when a reference appears. A connection does not wake it: it is refused at once. The members of a `urltest` group in use stay up. The `cloudflare` profile does not enable it. The two mechanisms work side by side: sleep watches traffic, `on_demand` watches references. The exact rules are in the [sleep algorithm](../SPECS/TASKS/110-MASQUE_ON_UPSTREAM_TRANSPORT/ALGORITHM.md).

### 5.4 WARP cuts a download that stalls for about 55 s

If an application starts a download and stops reading entirely, for example a video or a file on pause, the buffers fill and the transfer stops. About 55–58 s after the full stop, WARP forgets the connection: when the application reads again, it gets the rest of the buffer and then a reset. The time counts from the moment the buffers filled, so the pause in the application can be a few seconds longer.

This happens on HTTP/2 and HTTP/3, including with sleep turned off. It does not affect:

- an application that reads slowly: 256 KB every 20 s kept a download alive for 100 s;
- a connection with nothing to deliver: 100 s of silence passed;
- WARP over WireGuard: a 90 s pause passed.

The limit is on the Cloudflare side. This is a conclusion from a packet capture inside the tunnel: the core answers window probes from the far side, then the probes stop, and the first packet after the pause gets a reset. We did not find a description of this limit in Cloudflare documentation. Some sites also have their own limit: they cut off such a download even without WARP. Measured on 2026-12-20 on a desktop.

## 6. What comes from upstream and what from the fork

The `masque-client` and `masque-server` endpoints appeared in upstream sing-box 1.15. The client, the server, the userspace stack, the HTTP version fallback and `on_demand` are upstream. The upstream client connects to WARP only if the config spells out about ten keys and you issue the client certificate yourself from the registration key.

The fork adds:

- a short form for WARP: `profile: cloudflare` with `private_key` and `public_key` (§1.4);
- a ban on HTTP/1.1 with this profile: WARP has no such tunnel, and the descent to it hid the real cause of the failure (§3.1);
- idle sleep (§5.1);
- opening the tunnel through another node for the exit country of that node, `handshake.detour` (§1.5);
- the receive queue over HTTP/3, off without its key (§4.7);
- smaller TCP packets over IPv6 on narrow paths (§4.6), forgetting the failure on a network change (§3.2) and the MTU limit over HTTP/3 (§4.5);
- protection from sniffing on the relay (§2.2), truncation of long packets and a read deadline for a stream-based `detour` (§4.3), allowed UDP fragmentation (§4.4);
- the HTTP version in the log and a stage in the connection test.

The former `masque` outbound, the fork's own implementation from before the upstream one, is removed. The core does not understand it and does not convert an old entry into the new form.

## 7. Keys and examples

### 7.1 Node keys

The node is written in `endpoints`, not in `outbounds`. In routes, groups and `detour` its tag works like the tag of an ordinary node.

| Key | Required | Default | What it sets |
|-----|----------|---------|--------------|
| `type` | yes | — | `"masque-client"` |
| `tag` | yes | — | node name for routes and groups |
| `server`, `server_port` | yes | — | endpoint address and port, usually `443` |
| `profile` | — | none | `cloudflare` is WARP; without the key, a server per [RFC 9484](https://www.rfc-editor.org/rfc/rfc9484) (§1.4) |
| `private_key`, `public_key` | with `cloudflare` | — | keys from the WARP registration, base64 of DER (§1.3) |
| `address` | with `cloudflare` | assigned by the server | client addresses inside the tunnel, a string or a list |
| `version` | — | `3` with fallback | `3` is HTTP/3, `2` is HTTP/2 (§3) |
| `disable_version_fallback` | — | `false` | `true` forbids falling back to a lower version |
| `tls` | — | with `cloudflare`: on, `server_name` `www.cloudflare.com` | an ordinary TLS block (§2.1) |
| `mtu` | — | `1300` with `cloudflare`, `1280` without the profile | inner packet size (§4.6) |
| `keep_alive_period` | — | `30s` with `cloudflare`, otherwise `10s` | keepalive period (§5.2) |
| `on_demand` | — | `false` | pause for a node nothing refers to (§5.3) |
| `detour` | — | — | which node or group to use to reach the endpoint (§2.2) |
| `handshake.detour` | — | — | which node or group opens the tunnel; the traffic then goes directly, the exit country is that node's. The tunnel then opens in about 1 s instead of 0.3 s, on a line that does not pass large packets in about 3 s, about 10 s at worst (§1.5, [protocols-transports §3.13](protocols-transports.md#313-opening-through-another-node--handshakedetour)) |
| `handshake.mode` | — | `"auto"` | the way through that node: `"auto"` is its UDP first, then a temporary tunnel over HTTP/2; `"h3"` is UDP only; `"h2"` is the temporary tunnel at once (§1.5) |
| `handshake.warmup` | — | `"auto"` | a full handshake with WARP on your line before the connection moves there. If it does not help, the node tries without it by itself, that is `"auto"`; `true` makes it every time, `false` never (§1.5) |
| `udp_fragment` | — | fragmentation allowed | `false` forbids fragmentation of outer datagrams (§4.4) |

The other connection fields (`bind_interface`, `routing_mark`, `connect_timeout`, `domain_resolver` and others) work as on any node. The full list of keys is in [protocols-transports §3](protocols-transports.md#3-masque-connect-ip--warp).

Outside the node: `lx.masque.idle_timeout` is the sleep period for all `masque-client` endpoints (§5.1), `lx.masque.receive_queue` is the size of their receive queue, not needed since rc.16 (§4.7).

### 7.2 WARP with default settings

```jsonc
{
  "endpoints": [
    {
      "type": "masque-client",
      "tag": "warp",
      "server": "162.159.198.2",
      "server_port": 443,
      "profile": "cloudflare",
      "private_key": "<base64 DER EC private key>",
      "public_key":  "<base64 DER PKIX public key>",
      "address": ["172.16.0.2/32", "2606:4700:110:...::/128"]
    }
  ],
  "route": { "final": "warp" }
}
```

Everything else is the default: HTTP/3 with fallback to HTTP/2, SNI `www.cloudflare.com`, `mtu` 1300, no sleep, keepalive every 30 s.

### 7.3 HTTP/2 only and sleep on a phone

```jsonc
{
  "endpoints": [
    {
      "type": "masque-client",
      "tag": "warp-h2",
      "server": "162.159.198.2",
      "server_port": 443,
      "profile": "cloudflare",
      "version": 2,             // the network drops UDP:443
      "private_key": "<…>", "public_key": "<…>",
      "address": ["172.16.0.2/32", "2606:4700:110:...::/128"]
    }
  ],
  "lx": { "masque": { "idle_timeout": "5m" } }   // the tunnel sleeps after 5 minutes of silence
}
```

### 7.4 WARP through a relay

```jsonc
{
  "outbounds": [
    { "type": "vless", "tag": "relay", /* … */ }
  ],
  "endpoints": [
    {
      "type": "masque-client",
      "tag": "warp",
      "detour": "relay",
      "server": "162.159.198.2",
      "server_port": 443,
      "profile": "cloudflare",
      "private_key": "<…>", "public_key": "<…>",
      "address": ["172.16.0.2/32", "2606:4700:110:...::/128"]
    }
  ],
  "lx": {
    "sniff_guard": {
      "tls":  { "method": "record_fragment" },   // h2: the ClientHello is cut into parts
      "quic": { "method": "decoy_first_byte" }   // h3: a decoy byte before the QUIC Initial
    }
  }
}
```

`lx.sniff_guard` is needed if the relay sniffs SNI (§2.2). If the relay carries only TCP, the client falls back to HTTP/2 by itself (§3.1).

### 7.5 A QUIC proxy over WARP

```jsonc
{ "type": "hysteria2", "tag": "hy2", "server": "2001:db8::1", "detour": "warp", /* … */ }
```

The packet of `hy2` has the size Chrome uses, 1278 bytes with the headers, and fits the `mtu` of the `warp` node (§4.1). For TUIC and for Hysteria2 with `disable_chrome_parrot: true` the core works the size out itself; if alignment is turned off (`"lx": { "detour": { "mtu_align": "off" } }`), set it by hand: `"initial_packet_size": 1252`.

### 7.6 Your own RFC 9484 server

```jsonc
{
  "type": "masque-client",
  "tag": "my-masque",
  "server": "masque.example.com",
  "server_port": 443,
  "username": "user",
  "password": "secret",
  "tls": { "enabled": true, "server_name": "masque.example.com" }
}
```

There is no profile: the `connect-ip` token, addresses assigned by the server, the certificate checked against the normal chain. The default request path is `/.well-known/masque/ip/{target}/{ipproto}/`; another one is set by `path`. The server side is the upstream `masque-server` endpoint.

## 8. Verification

The `cloudflare` profile was checked on real WARP over HTTP/3 and over HTTP/2 on a router (OpenWrt, arm64): traffic flows, the tunnel sleeps and comes up again, and nested WireGuard and AmneziaWG with `detour` to it work. A synthetic stand does not reproduce WARP behavior, so the profile is checked only this way.

## 9. Common failures

**The config does not load: `unknown outbound type: masque`.** The config has a node of the old type. Rewrite it as a `masque-client` endpoint ([migration table](protocols-transports.md#310-migrating-from-the-masque-outbound)).

**The config does not load: `profile cloudflare requires address`.** WARP does not send addresses. Put the addresses from the registration into `address`: the ones that used to be in `ip` and `ipv6`.

**Connections fail at once with `endpoint is not ready yet`.** The tunnel cannot come up: the last connect attempt failed and the next one has not begun. The cause follows the colon in the same message and is in the endpoint's log. A connection made while an attempt is running waits for it, up to 15 s.

**The log has `WARP refused the registration: it is deleted, or the key is not its own`.** WARP knows no registration with the `private_key` of the node: it was deleted, or the key is from another one. WARP does not tell the two apart. Register the device again and put the new `private_key`, `public_key` and `address` into the node. The core repeats the attempts at the usual pace: just after a registration is deleted the tunnel can still open for up to 40 s.

**The first page after switching on opens in 3–4 s, the log has `no answer in 3s`.** QUIC does not reach WARP in this network: the 3 s are the wait for HTTP/3. If it is always so, set `version: 2`, and HTTP/2 starts at once.

**The tunnel comes up over HTTP/2 every time, the log has `h3 failed`.** `detour` has a hop that carries only TCP, or the network drops UDP:443. This is the normal fallback; to avoid spending time on the HTTP/3 probe, set `version: 2`.

**The tunnel does not come up through a relay.** The relay sniffs SNI and sends the connection to a neutral name. Set `routeOnly: true` on the relay and `lx.sniff_guard` on the client (§2.2).

**A QUIC node on top of `masque-client` works over IPv4 and is silent over IPv6.** Its packet does not fit in `mtu`, and WARP drops fragments. Check that `lx.detour.mtu_align` is not turned off; by hand, set `initial_packet_size: 1252` on the node (§4.1).

**QUIC over IPv6 through WARP does not come up, while TCP works.** The first QUIC packet is larger than `mtu`, and WARP drops split IPv6 packets. If the node has `mtu` 1280, remove it: the default is 1300, and the packet of Chrome passes. Programs built on quic-go need `mtu: 1360`. Check that the `mtu` of the `tun` inbound is not smaller (§4.6).

**Downloads through `tun` over HTTP/3 are slower than over HTTP/2.** Update to rc.16 or later, or set `"lx": { "masque": { "receive_queue": 512 } }` (§4.7).

**The exit address changed after idle.** This is how WARP anycast works: a new connection means a new node of the network. The addresses inside the tunnel (`address`) are the same.
