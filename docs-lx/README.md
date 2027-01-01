# sing-box-lx documentation

> 🌐 Русская версия: **[README.ru.md](README.ru.md)**.

This folder holds the documents for those who use the core: write a config, pick a node, run the daemon, look
for the cause of a failure. Each document answers one question; the table below says which one. What the fork
adds on top of upstream sing-box, feature by feature, is in the [root README](../README.md); how a feature is
designed inside is in [SPECS/FEATURES](../SPECS/FEATURES/README.md).

## Where to start

| The question | The document |
|---|---|
| Which fields does the fork add and what are their defaults | [lx-config.md](lx-config.md) |
| I need a ready config with every field | [lx-config-example.md](lx-config-example.md) |
| A node works in another client and does not work here | [protocols-transports.md](protocols-transports.md), then [lx-reference-cores.md](lx-reference-cores.md) |
| A rule in `route.rules` does not fire, or the program waits instead of getting a refusal | [lx-connection-path.md](lx-connection-path.md) |
| The group picks the wrong node or jumps between nodes | [lx-urltest.md](lx-urltest.md) |
| The node is connected, but sites open with a delay or hang | [mtu-ipv6-quic.md](mtu-ipv6-quic.md) |
| Connections wait or get `endpoint is not ready yet` right after the VPN is switched on | [lx-connection-path.md](lx-connection-path.md#while-a-tunnel-is-coming-up-a-connection-waits); the log lines of WARP: [masque-explained.md](masque-explained.md#34-what-the-log-shows) |
| The battery drains with many WireGuard nodes in the profile | [lx-energy.md](lx-energy.md) |
| I want the core as a service on a computer or a router | [lxd-daemon.md](lxd-daemon.md) |
| How to see the connections, groups and nodes of a running core | [lx-cli.md](lx-cli.md) |

## Configuration

| Document | What it is about |
|---|---|
| [lx-config.md](lx-config.md) | Every feature of the fork: the build tag, the fields, the defaults, an example for each. |
| [lx-config-example.md](lx-config-example.md) | One config that carries all the fields at once. |
| [lx-block.md](lx-block.md) | The root `lx` block: the fork's global settings by subsystem. |
| [protocols-transports.md](protocols-transports.md) | The full reference of protocol and transport parameters, with troubleshooting. |

## How the protocols work

Read these when the question is "why" rather than "which field": what the protocol does on the wire and how the
core supports it.

| Document | What it is about |
|---|---|
| [amneziawg-explained.md](amneziawg-explained.md) | AmneziaWG: WireGuard with a changed packet shape; padding, decoys, the price in MTU. |
| [masque-explained.md](masque-explained.md) | MASQUE and Cloudflare WARP: IP packets inside HTTP/3 or HTTP/2, the packet size. |
| [warp-servers-2027-01.md](warp-servers-2027-01.md) | WARP servers: which addresses and ports answer over WireGuard, HTTP/3 and HTTP/2, measured from three networks. |
| [mtu-ipv6-quic.md](mtu-ipv6-quic.md) | Packet size in a tunnel: MTU, the IPv6 and QUIC floors, every node type, an index of symptoms. |
| [xray-protocols-explained.md](xray-protocols-explained.md) | REALITY, Vision, XHTTP and VLESS `encryption`. |
| [trusttunnel-protocols-explained.md](trusttunnel-protocols-explained.md) | TrustTunnel, the AdGuard VPN protocol. |

## Routing, groups and traffic

| Document | What it is about |
|---|---|
| [lx-connection-path.md](lx-connection-path.md) | The path of a connection through the core: two passes over the rules, sniffing, `lx.fast_fail`. |
| [lx-urltest.md](lx-urltest.md) | The modes of `urltest`: the fastest node, a pool for balancing, failover in list order. |
| [lx-chain.md](lx-chain.md) | The `chain` outbound: a multi-hop path out of existing nodes and groups. |
| [lx-dns-group.md](lx-dns-group.md) | A group of DNS servers under one tag: another server answers when one is silent. |
| [lx-sniff.md](lx-sniff.md) | Protocol sniffers for traffic from the LAN. |
| [mtu-ipv6-quic.md](mtu-ipv6-quic.md) | Packet size in a tunnel: MTU, IPv6 and QUIC; what the core adjusts itself and what is set by hand. |
| [lx-energy.md](lx-energy.md) | Saving battery and memory: idle WireGuard and AmneziaWG nodes go to sleep. |
| [lx-impair.md](lx-impair.md) | The `impair` test outbound: a deliberately bad line for trying balancing out. |

## The lxd daemon and observability

| Document | What it is about |
|---|---|
| [lxd-daemon.md](lxd-daemon.md) | The operator's guide: what `sing-box lxd` is, installing and configuring it. |
| [lxd-grpc-api.md](lxd-grpc-api.md) | How a client reads the live state of the daemon over gRPC. |
| [lx-observability.md](lx-observability.md) | The additions to the client API that L×Box calls. |
| [lx-cli.md](lx-cli.md) | The `sing-box api` and `sing-box tools` commands: ask a running core and check a node without one. |
| [openwrt-vpn-ssid.md](openwrt-vpn-ssid.md) | A separate Wi-Fi on OpenWrt whose traffic goes through the core. |

## The project

| Document | What it is about |
|---|---|
| [consumers.md](consumers.md) | Who ships or embeds sing-box-lx; what authors of clients change on 1.15 and between its pre-releases. |
| [lx-reference-cores.md](lx-reference-cores.md) | Which neighbouring project answers which wire-protocol question. |
| [arch-map/](arch-map/README.md) | An interactive map of the core by layers: <https://leadaxe.github.io/sing-box-lx/>. |
| [lx-release-runbook.md](lx-release-runbook.md) | How an upstream merge and a release are done. |
| [releases/](releases/) | The notes of every release. |
| [lx-changelog.md](lx-changelog.md) | The engineering log of changes. |
| [donate.md](donate.md) | How to support the project. |
