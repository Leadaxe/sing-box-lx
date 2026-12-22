# SPEC 021 — MASQUE outbound: configuration reference

> 🌐 Русская версия: **[CONFIG.ru.md](CONFIG.ru.md)**.

> ⚠️ **Superseded.** This reference describes the first version of the config. Since then the HTTP version moved from `network` to `vhttp`, and `sni` / `skip_cert_verify` moved into the `tls` block ([task 062](../062-MASQUE_CONFIG_SCHEMA/SPEC.md)). The current reference is [lx-config.md](../../../docs-lx/lx-config.md#4-masque-outbound--cloudflare-warp).

Full template and a table of all parameters of the MASQUE outbound (`type: masque`).
Checked against the code on the `lx-spec021-masque` branch (`option/masque_lx.go`, `protocol/masque/outbound.go`,
`transport/masque/profile.go`). The format is sing-box JSON (NOT Clash YAML).

## Contents

- [Full template (all parameters)](#full-template-all-parameters)
- [Parameter table](#parameter-table)
- [Profiles — what `profile` switches](#profiles--what-profile-switches)
- [Value formats](#value-formats)
- [Validation at start (fail-fast)](#validation-at-start-fail-fast)
- [Common pitfalls](#common-pitfalls)

---

## Full template (all parameters)

```jsonc
{
  "type": "masque",
  "tag": "warp",

  // ── server (ServerOptions) ──────────────────────────────────────────────
  "server": "162.159.198.2",      // IP or host of the WARP endpoint (required)
  "server_port": 443,             // port (required)

  // ── profile and transport ───────────────────────────────────────────────
  "profile": "cloudflare",        // "cloudflare" (default) | "standard"
  "network": "h3",                // TRANSPORT: "h3" (default) | "h2"  ⚠️ NOT tcp/udp

  // ── key material (required for profile=cloudflare) ──────────────────────
  "private_key": "<base64 DER>",  // x509 EC private key
  "public_key":  "<base64 DER>",  // PKIX public key of the endpoint
  "ip":   "172.16.0.2",           // local IPv4 inside the tunnel
  "ipv6": "2606:4700:110:...:c7a6", // local IPv6 (at least one of ip/ipv6 is required)

  // ── TLS / masquerade ────────────────────────────────────────────────────
  "sni": "4pda.to",               // TLS ServerName; default — by profile
  "uri": "https://cloudflareaccess.com", // CONNECT-IP URI; default — by profile
  "skip_cert_verify": false,      // disable pubkey pinning (debug ONLY)

  // ── tunnel / resources ──────────────────────────────────────────────────
  "mtu": 1280,                    // MTU of the userspace stack; default 1280 (h2: ≤ 16000)
  "idle_timeout": "5m",           // suspend after idle; default off (since lx.31); ""/0/negative = off, only a positive value enables it
  "keep_alive_period": "30s",     // QUIC keepalive (h3); default 30s; negative = off
  "network_list": ["tcp", "udp"], // L4 protocols through the tunnel; default — both

  // ── common DialerOptions (as for any outbound; all optional) ────────────
  "detour": "",                   // chain through another outbound
  "bind_interface": "",           // bind to an interface
  "connect_timeout": "",          // connection setup timeout
  "domain_resolver": "",          // resolver for server if it is a domain
  "domain_strategy": ""           // prefer_ipv4 / prefer_ipv6 / ipv4_only / ipv6_only
  // (the full list of DialerOptions is common to all sing-box outbounds)
}
```

Minimal working config (only the required fields, the rest are defaults):

```jsonc
{
  "type": "masque",
  "tag": "warp",
  "server": "162.159.198.2",
  "server_port": 443,
  "private_key": "<base64 DER>",
  "public_key":  "<base64 DER>",
  "ip":   "172.16.0.2",
  "ipv6": "2606:4700:110:...:c7a6"
}
```
(profile=cloudflare, network=h3, sni=`www.cloudflare.com`, uri=`https://cloudflareaccess.com`,
mtu=1280, idle_timeout=off, keep_alive_period=30s, network_list=tcp+udp — all by default.)

> ⚠️ A top-level `"dns"` block is required (for example `{"servers":[{"type":"udp","server":"1.1.1.1"}]}`):
> the userspace stack works at L3 and does not resolve domains itself — the outbound resolves them through DNS before dial.

---

## Parameter table

### MASQUE-specific

| Field | Type | Required | Default | Values / meaning |
|---|---|---|---|---|
| `type` | string | ✅ | — | always `"masque"` |
| `tag` | string | ✅ | — | outbound name (for route/groups) |
| `server` | string | ✅ | — | IP/host of the WARP endpoint |
| `server_port` | uint16 | ✅ | — | port (usually 443) |
| `profile` | string | — | `cloudflare` | `cloudflare` \| `standard`. A set of quirks (see below) |
| `network` | string | — | `h3` | **transport**: `h3` (QUIC) \| `h2` (HTTP/2). ⚠️ NOT tcp/udp |
| `private_key` | string (base64) | ✅¹ | — | EC private key, DER → `x509.ParseECPrivateKey` |
| `public_key` | string (base64) | ✅¹ | — | endpoint PKIX pubkey, DER → `x509.ParsePKIXPublicKey` (ECDSA) |
| `ip` | string | ✅² | — | local IPv4 of the tunnel; without a mask → `/32` |
| `ipv6` | string | ✅² | — | local IPv6 of the tunnel; without a mask → `/128` |
| `sni` | string | — | by profile³ | TLS ServerName (for WARP ≠ endpoint host — masquerade) |
| `uri` | string | — | by profile³ | CONNECT-IP URI template |
| `skip_cert_verify` | bool | — | `false` | `true` = disable pubkey pinning (unsafe, debugging only) |
| `mtu` | uint32 | — | `1280` | MTU of the userspace stack; on `h2` the maximum is `16000` |
| `idle_timeout` | duration | — | off | suspend the tunnel after idle; **only a positive value enables it**; `""`/`0`/negative = off (default since lx.31, previously 5m) |
| `keep_alive_period` | duration | — | `30s` | QUIC keepalive (h3 only); `""`=30s; **negative = off** |
| `network_list` | list | — | `["tcp","udp"]` | L4 protocols that pass through the tunnel |

¹ Required with `profile=cloudflare`. With `profile=standard` they are optional.
² **At least one** of `ip`/`ipv6` is required.
³ Defaults by profile — see the profile table below.

### Common DialerOptions (inherited, all optional)

The standard sing-box set, applied to the outgoing dial to the WARP endpoint:

| Field | Type | Meaning |
|---|---|---|
| `detour` | string | send the connection to the endpoint through another outbound |
| `bind_interface` | string | bind to a network interface |
| `inet4_bind_address` / `inet6_bind_address` | addr | outgoing bind address |
| `routing_mark` | int | fwmark (Linux) |
| `reuse_addr` | bool | SO_REUSEADDR |
| `connect_timeout` | duration | connection setup timeout |
| `tcp_fast_open` | bool | TFO (relevant for h2) |
| `domain_resolver` | object | which DNS resolves `server` if it is a domain |
| `domain_strategy` | string | `prefer_ipv4` \| `prefer_ipv6` \| `ipv4_only` \| `ipv6_only` |
| `fallback_delay` | duration | happy-eyeballs delay |
| `network_strategy`, `network_type`, `fallback_network_type` | | multi-network strategies |

(The full list is the common `DialerOptions` in `option/outbound.go`.)

---

## Profiles — what `profile` switches

The profile touches 4 points; everything else (QUIC/HTTP2, capsule, stack, pumps) is common.

| Aspect | `cloudflare` (default) | `standard` (RFC 9484) |
|---|---|---|
| `:protocol` (h3) / cf-connect-proto (h2) | `cf-connect-ip` | `connect-ip` |
| Extended CONNECT settings | ignore their absence (WARP does not send them) | require |
| default `sni` | `www.cloudflare.com` | = `server` |
| default `uri` | `https://cloudflareaccess.com` | none (required) |
| TLS verification | pinning on `public_key` (ECDSA) | normal chain check by `sni` |
| `private_key`/`public_key` | required | optional |

`standard` is a groundwork for our own RFC-compliant CONNECT-IP server; it will **not connect** to Cloudflare WARP.
For WARP always use `cloudflare` (this is also the default).

---

## Value formats

**Duration** (`idle_timeout`, `keep_alive_period`, `connect_timeout`, …):
a Go duration string — `"30s"`, `"5m"`, `"1h30m"`. An empty string = default. Negative (`"-1s"`) = "turn off"
(for `idle_timeout` "off" is the default, so `""`, `"0s"` and `"-1s"` are equivalent there).

**Keys** (`private_key` / `public_key`):
base64 of DER. `private_key` = `x509.MarshalECPrivateKey` (SEC1 EC), `public_key` = `x509.MarshalPKIXPublicKey`
of `*ecdsa.PublicKey` (P-256). Exactly the format that the WARP registration on the Dart side returns —
the core parses it without conversion.

**`ip` / `ipv6`**: an address or CIDR. `"172.16.0.2"` → `172.16.0.2/32`, `"2606:...::"` → `/128`.
These are local addresses **inside** the tunnel (your address in the WARP network), NOT the exit IP.

---

## Validation at start (fail-fast)

The config is rejected at load if:
- `profile=cloudflare`, but `private_key` or `public_key` is missing or does not parse;
- neither `ip` nor `ipv6` is set (or it does not parse as a CIDR);
- `network` ∉ {`h3`, `h2`} (for example the familiar `"tcp"` → error "invalid network");
- `network=h2` and `mtu > 16000`;
- `network=h2` and `profile=standard` (h2 is not implemented for standard).

---

## Common pitfalls

1. **`network` ≠ tcp/udp.** For masque `network` is the transport (h3/h2). The tcp/udp list is `network_list`.
   `"network": "tcp"` gives a fail-fast error. For all other outbounds it is the opposite — here it is inverted by design.
2. **A `dns` block is required** at the top level — otherwise domain traffic through the tunnel is not resolved.
3. **The exit IP changes** after idle suspend/reconnect — WARP anycast hands out different edge addresses
   on every new connection. The inner `ip`/`ipv6` stays stable.
4. **`skip_cert_verify: true`** removes pubkey pinning entirely — the only protection when WARP masquerades
   the SNI. For debugging only.
5. **`keep_alive_period` vs `idle_timeout`**: suspend is off by default, and what holds the tunnel through the server's idle
   and the provider's NAT mapping is the keepalive — do not turn it off (`-1s`), unless `idle_timeout`
   is so short that the tunnel is torn down before the keepalive is needed; otherwise the server
   drops the tunnel on its own idle, and the next dial silently pays for the rebuild.
