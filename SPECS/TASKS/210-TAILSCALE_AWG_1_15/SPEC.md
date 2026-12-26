# Tailscale AWG on the 1.15 core

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [AWG](../../FEATURES/003-AWG/FEATURE.md)

**Status:** In progress

## Profile

A Tailscale endpoint accepts `awg` with integer `version` (2 or 3), optional `profile_id`, and typed `parameters`. Version 3 covers AWG 3.1. The endpoint validates a profile before starting and rejects a profile when the build lacks `with_tailscale_awg`. Without `awg`, it starts as ordinary Tailscale. Headscale registration, saved identity, and route acceptance use the 1.15 runtime.

## Data transport

A profile applies to direct UDP and DERP peer traffic including handshake replies, cookie replies, and keepalives. Tailscale discovery and control traffic retain their existing formats. The endpoint owns its profile for its entire lifetime, including rebind and rekey.

`detour` dials the control server. `wireguard_dialer.detour` carries peer UDP through a UDP-capable outbound, and `derp_dialer.detour` carries relayed peer data through an outbound such as VLESS. The data dialers can be configured independently of the control dialer. `underlay_mode: "derp"` disables native peer UDP and peer relay, including during reconnect. For existing AWG profiles, `detour` also supplies defaults for peer UDP in auto mode and for DERP when their dedicated dialers are absent. An unavailable configured carrier never opens a native socket in its place.

## Acceptance

On Linux, use a separate Headscale instance and an independent AWG-capable peer to verify TCP and UDP over direct and forced DERP paths with AWG2 and AWG 3.1. Verify the VLESS data carrier separately. Check profiles, isolation, fail-closed routing, and stock Tailscale before client integration. Production and existing connections stay outside the test environment.
