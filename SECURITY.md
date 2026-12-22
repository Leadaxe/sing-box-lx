# Security policy

> 🌐 Русская версия: **[SECURITY.ru.md](SECURITY.ru.md)**.

## Reporting a vulnerability

Report a vulnerability in private, through GitHub's form:
**[Report a vulnerability](https://github.com/Leadaxe/sing-box-lx/security/advisories/new)**.
Until a fix is released, only you and the maintainer see the report. Do not open a public
issue: it discloses the problem before users can update.

Include what you can:

- affected version (`sing-box version`, such as `1.14.10-lx.59`) and platform;
- the feature involved (XHTTP, AmneziaWG, MASQUE, TrustTunnel, `lxd` daemon, gRPC/REST API, …);
- steps to reproduce, a minimal config, or a proof of concept;
- impact as you understand it.

You will get a reply within a few days. The fix ships as a new tag on the current
`v1.14.x-lx.N` line; the advisory is published after it and credits you unless you ask
otherwise.

## Scope

This repository is a downstream of [SagerNet/sing-box](https://github.com/SagerNet/sing-box).
Report here anything in the fork's code:

- protocols and transports: XHTTP, AmneziaWG, MASQUE, TrustTunnel (outbound and inbound),
  VLESS `encryption`, the REALITY client;
- the `lxd` daemon: the admin API, pairing, hooks, commands, self-update;
- the rest of the fork's features: the DNS group, `chain`, `urltest` modes, sniffers, `impair`,
  the `CommandClient` extensions used by the launcher and LxBox;
- the fork submodules: wireguard-go, sing-tun, gvisor, utls, sing-quic.

A problem in upstream sing-box code can be reported here too: we confirm it, patch our line and
tell you how to reach upstream. We cannot file upstream issues on your behalf.

## Supported versions

Security fixes go to the latest stable `-lx` tag only
(see [Releases](https://github.com/Leadaxe/sing-box-lx/releases)). Older tags and pre-releases
are not patched.
