# SPEC: 066 — LXD_CLIENT_IDENTITY

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [LXD_DAEMON](../../FEATURES/014-LXD_DAEMON/FEATURE.md)

| Field | Value |
|------|----------|
| Type | F (feature) — an "IP → device" directory for the network inspector: a connection is labelled with the client name and the network segment, not a bare address |
| Status | D (done) — **DEVICE-VERIFIED**: the field run on a live OpenWrt router (MT7981) was confirmed by the owner 2026-08-13, including ubus/SSID and `/proc/net/arp`. Unit tests green, live run on macOS (leases + labels). Only wired clients (`bridge fdb`, `port`) were not checked in the field — the owner's stand has none, they are covered by unit tests |
| Branch | `lx` |
| Base | `35fb01454` |
| Related | [SPEC 065](../065-LXD_OBSERVABILITY_PLANE/SPEC.md) (the observability plane — the same mux, the same pin, the same cache pattern), [SPEC 063](../063-LXD_RESOURCE_STORE/SPEC.md) (atomic write, key sanitization), [FEATURE 014](../../FEATURES/014-LXD_DAEMON/FEATURE.md) |

**Touches:** only the `lxd/` package — new files `clientinfo.go` (building the map,
cache, labels), `clientinfo_linux.go` + `clientinfo_stub.go` (platform
providers: ARP, bridge, ubus) and routes in
[lxd/admin.go](../../../lxd/admin.go).
The only borrowing from the core is a call to **`route.ReloadLeaseFiles`**
([route/neighbor_resolver_lease.go:39](../../../route/neighbor_resolver_lease.go))
as a library function. **The core is not edited**: not `route/`, not `adapter/`,
not proto, not `InboundContext`.

## Why

The connection inspector shows `Client: 192.168.20.238:50558`. For one
device this is readable, for a home network of fifteen it is not: to understand
who exactly is downloading 4.9 MB from `81.27.242.141`, the operator keeps the address map
in their head or goes to the router's web UI.

`processInfo` does not work here by construction: it looks for the process in the **local**
socket table, but a Wi-Fi client's connection was opened by another host — there is no process
on the machine with the core. For traffic from the network another source of the name is needed.

The daemon runs **on the router itself** (the owner's decision), and the router is the side
that hands out the names: the DHCP server knows `IP → MAC → hostname` (the device
introduced itself in DHCP option 12), and hostapd knows which SSID the client
is connected through. Both tables lie on the same host. What remains is to give them out.

## Design

### The boundary: wiring, not the core

The core is not touched at all — the owner's decision. Technically one could have exposed in
proto the already computed `SourceMACAddress`/`SourceHostname`
([route.go:537-553](../../../route/route.go)) and taught the neighbor resolver not to
drop the ifindex, but those are edits in upstream hot-path files, for
data that the directory serves from outside.

The price of the decision — **a client with a static IP will have no `name`**: the DHCP name is taken
from the leases, and it is not there. Everything else is obtained from outside: `mac` and `iface` from
`/proc/net/arp`, `port` from `bridge fdb`, `ssid` from ubus. That is, such a
client is identified by MAC and segment, and the operator's manual label gives it a human name.

### Endpoint

```
GET /admin/clients-info
```

```json
{
  "clients": {
    "192.168.20.238": {
      "name": "iPhone-Vasya",
      "mac": "be:ab:bd:ec:70:40",
      "ssid": "LexVPN2G",
      "iface": "phy0-ap1",
      "port": "",
      "source": "lease+arp+wireless"
    },
    "192.168.20.51": {
      "name": "NAS", "mac": "dc:a6:32:de:ad:be", "ssid": "",
      "iface": "br-lan", "port": "lan2",
      "source": "lease+arp+bridge"
    },
    "192.168.20.77": {
      "name": "TV", "mac": "", "ssid": "", "iface": "", "port": "",
      "source": "label"
    }
  },
  "sources": ["/tmp/dhcp.leases", "arp", "bridge", "ubus"],
  "updated_unix": 1755087234
}
```

**A directory, not a field in the event.** The name does not fly in every connection: this
is the hot path, and the name changes once in hours. The UI pulls the map once a minute, caches it
and substitutes it itself by the connection's `source` address. `SubscribeConnections` is
not touched.

**Fields.** `name` and `mac` — whose device it is. `iface` — the connection
interface (`phy0-ap1` for Wi-Fi, `br-lan` for wired): for a router with
VLAN/guest network this is the answer to "which segment did it come from". `ssid` — only
for Wi-Fi. `port` — the physical bridge port (`lan2`) for a wired client:
`iface` says "in which segment", `port` — "which socket it is plugged into".

**`source` is a mandatory field.** The operator must see which source
worked: when a device "was renamed" or lost its name, the question is always
the same. Example: the client was `iPhone-Vasya` from the leases, the lease expired — with
`source: "label"` it is visible that only the manual label remains and the DHCP entry
has gone stale. It is also a hint of what to fix: an empty `ssid` with `source: "lease"`
means ubus did not answer or the interface is not Wi-Fi.

**An empty field is a valid state, not an error.** An empty string = "this
source said nothing about the client".

### Providers: one contract, platform implementations

The response shape is platform-independent; only what fills the fields changes.

| Provider | Platform | Provides | Mechanism |
|---|---|---|---|
| lease | any | `name`, `mac` | `route.ReloadLeaseFiles` — a ready function |
| arp | linux | `mac`, `iface` (bridge) | reading `/proc/net/arp` |
| bridge | linux | `port` (physical port) | `bridge fdb show`, an external process |
| wireless | linux (OpenWrt) | `ssid`, `iface` (AP) | `ubus call`, an external process |
| label | any | `name` | a file in state-dir |

Call order = priority: `lease` → `arp` → `bridge` → `wireless` → `label`.
`wireless` comes after `arp` on purpose: for a Wi-Fi client ARP gives the bridge
(`br-lan`), and ubus refines it to the concrete AP interface (`phy0-ap1`) — the more
precise source overwrites the less precise one.

A `mac` conflict between lease and ARP is resolved in favor of ARP: a lease may not have expired
after the device changed its MAC, while the neighbor table reflects who
answers on this IP now. With randomized MACs the case is not hypothetical.

**Form — the same pattern already accepted in `lxd/`**: same-named
package-private functions + build tags, **no interface** (interfaces in this
package exist for testability — `reloader`, `statsSource` — not for the platform).
That is, literally like `currentRSS()` / `peakRSS()` from SPEC 065:

```go
// clientinfo_linux.go   //go:build with_lxd && linux
func enrichARP(clients map[string]*clientEntry) bool
func enrichBridge(clients map[string]*clientEntry) bool
func enrichWireless(clients map[string]*clientEntry) bool

// clientinfo_stub.go    //go:build with_lxd && !linux
func enrichARP(_ map[string]*clientEntry) bool      { return false }
func enrichBridge(_ map[string]*clientEntry) bool   { return false }
func enrichWireless(_ map[string]*clientEntry) bool { return false }
```

The `bool` return = "the source worked" — it goes into `sources` of the response. The stub
returns `false` silently: outside Linux these tables do not exist, and this is a state, not a failure
(the same principle as `rssUnsupported` — "there is no value", not "wrong
platform"). The Linux implementation also returns `false` when the source is unavailable on this
host (no `/proc/net/arp`, no `bridge`/`ubus` binary) — one branch on the client
covers both cases, exactly as with `currentRSS()`.

Merging follows the model of `ReloadLeaseFiles`: the map is passed to the providers as an
**accumulator**, each appends its own fields, a missing source is silently
skipped. Priority is set by the call order, labels go last and
override everything.

### ARP provider: `/proc/net/arp`

The same class of operation as reading leases — a file, not a process:

```
IP address     HW type  Flags  HW address         Mask  Device
192.168.20.51  0x1      0x2    dc:a6:32:de:ad:be  *     br-lan
```

Gives `IP → MAC + iface`. The `Device` column is the bridge (`br-lan`), not the physical
port; for "which segment did it come from" this is enough, the port is refined by the
bridge provider.

**As a side effect it fixes the hole with static IPs.** A client missing from the leases will
appear here: it gets `mac` and `iface`, and `mac` is the key to the operator's label. That
is, a device with a static IP stops being a bare address, although it still has no `name` from DHCP.

The limitation is objective: an ARP entry lives while traffic flows, and only for neighbors in
the same L2 segment. A device silent for a few minutes — the entry goes stale, and the
client drops out of this source (remaining in lease/label).

We filter by `Flags`: `0x0` is an incomplete entry (an ARP request with no answer), the MAC there
is `00:00:00:00:00:00`. Such entries do not go into the map.

### Bridge provider: `bridge fdb show`

Refines `MAC → physical port` for wired clients:

```
dc:a6:32:de:ad:be dev lan2 master br-lan
```

An external process, the same discipline as ubus (see below): `LookPath`, timeout,
a missing binary = the provider returned `false`, not an error.

Entries with the `permanent`/`self` flags are skipped — these are addresses of the bridge itself, not
of clients. The port is written to a separate `port` field, and `iface` from ARP is not
overwritten: these are different levels (segment vs socket), and both are useful.

For a Wi-Fi client fdb will show the AP interface (`phy0-ap1`) — the same as ubus
gives, but less informative, so `wireless` goes last and refines.

### Wireless provider: ubus

The owner's field measurement on a live router (10 runs fit into an interval
smaller than the busybox timer resolution) removed the cost question: at a rate of once a
minute the overhead is unmeasurable. Of the three sources tried, **ubus** was chosen,
and not for speed but for the composition of the data:

```
ubus list                          → the list of hostapd.* objects  (we do not hardcode interfaces)
ubus call hostapd.phy0-ap1 get_status  → {"ssid": "LexVPN2G"}
ubus call hostapd.phy0-ap1 get_clients → {"clients": {"be:ab:bd:ec:70:40": {...}}}
```

Two calls per interface give a ready `MAC → {ssid, iface}` link;
`iw station dump` is not needed. Rejected: `iwinfo` (gives only the SSID, clients
still have to be fetched elsewhere, and it is text parsing instead of JSON) and
UCI `/etc/config/wireless` (the section is called `wireless.vpn_2g`, and the interface is
`phy0-ap1`; the link appears when hostapd starts and is not in the file, plus UCI
shows what is desired, not what is up).

**Through `ubus call`, not through the socket directly.** The binary ubus protocol
would need its own implementation or a new dependency for two calls once a
minute. `ubus call` returns JSON — parsed by the standard `encoding/json`. The daemon
already can `exec` with the same pattern: config validation goes through
`exec.CommandContext` with a timeout ([lxd/apply.go:44-73](../../../lxd/apply.go)).
If we ever hit a performance problem or a missing binary, replacing the
source is local, the response format will not change.

The call discipline follows `execSelfCheck`: `exec.CommandContext` with a
timeout (2 s per call), a missing binary through `exec.LookPath` (no `ubus` —
the provider returns `false`, not an error), error parsing of `CombinedOutput` +
`strings.TrimSpace`.

### Operator labels

The file `<state_dir>/client-labels.json`:

```json
{"192.168.20.77": "TV", "be:ab:bd:ec:70:40": "Work laptop"}
```

The key is an IP **or** a MAC. A MAC is more stable: the device moves to another address and
the label moves with it; when both match, the MAC wins.

⚠️ **A caveat about MAC randomization.** iOS and Android by default use a
private MAC per network and change it on forget/re-join — on the owner's
stand all clients are exactly like that (`be:ab:…`, `6a:b8:…`, `ae:c4:…`).
A label by MAC for such devices detaches exactly when the operator does not
expect it. For them a label by IP with a fixed DHCP reservation is more reliable.

```
PUT    /admin/clients-info/labels/{key}   body = {"name": "..."}
DELETE /admin/clients-info/labels/{key}
```

The write is atomic (tmp + fsync + rename, like `resourceStore.writeAtomic`).
The key must parse as an IP or a MAC, otherwise 400 — it never gets into the file path,
but garbage keys clutter the map.

### Lease paths and cache

The default is the same list as upstream's (`defaultLeaseFiles`,
[route/neighbor_resolver_linux.go:23](../../../route/neighbor_resolver_linux.go)):
`/tmp/dhcp.leases` (OpenWrt, first), `/var/lib/dhcp/dhcpd.leases`,
`/var/lib/dhcpd/dhcpd.leases`, `/var/lib/kea/kea-leases4.csv`,
`/var/lib/kea/kea-leases6.csv`. Existing non-empty ones are taken. The format
is determined by the file name inside `parseLeaseFile`; an unknown suffix is
dnsmasq/odhcpd.

The override is in `daemon.json`, next to `log_max_size_mb` (the only
source of daemon settings, the command has no flags by construction):

```json
{"dhcp_lease_files": ["/etc/custom/leases"]}
```

**A 60-second cache.** Leases are read from disk, ubus starts a process — both operations
are cheap but not free, and a client may poll often. The same technique as
`/admin/memory` in SPEC 065, only the TTL is longer: the data changes once in hours.
We do not add `fswatch` — the map is built on request, not kept permanently.

## Out of scope

- **Core edits** — exposing `SourceMACAddress`/`SourceHostname` in proto,
  keeping the ifindex in the neighbor resolver, `IP_PKTINFO` on the listener. The owner's
  decision: everything at the level of external wiring.
- **The core's neighbor resolver** as a source — it would require edits to
  `route/neighbor_resolver_*`. Its practical use (a MAC for static IPs)
  is covered by the ARP provider, which reads the same table from `/proc/net/arp` from outside.
- **Vendor by OUI** — the table weighs megabytes and needs updating; the MAC
  is given raw, vendor resolution is left to the client.
- **mDNS / reverse DNS** — a second network poll with its own timeouts for a
  case that on a router is covered by leases.
- **Signal/RSSI from `get_clients`** — lives seconds, while the map is cached for a
  minute: the number would be stale and misleading. Not needed for "who
  came from where".
- **Cumulative traffic accounting per client** — a separate task: it needs
  counters that survive connection closing, and a decision on storing/resetting.
  Here only identification.
- **Windows** — a stub (`ssid`/`iface` empty). lxd on Windows is a stub anyway:
  the service is not implemented, nor is log rotation.

## Acceptance

- [x] `GET /admin/clients-info` on OpenWrt with a non-empty `/tmp/dhcp.leases`
  returns entries with `name`, `mac`, `source: "lease"`; the names match
  `cat /tmp/dhcp.leases`.
- [x] A Wi-Fi client gets `ssid` and `iface: "phy0-ap1"`; the SSID matches
  `ubus call hostapd.<iface> get_status`. Priority is respected: `iface` from ubus
  overwrote the bridge given by ARP.
- [x] ARP provider: a client actively using the network gets `mac` and `iface`;
  the values match the line from `cat /proc/net/arp`. Entries with `Flags 0x0`
  (incomplete, MAC `00:00:00:00:00:00`) do not get into the map.
- [x] A client missing from the leases (static IP) → `name` is empty, but `mac`/`iface` from
  ARP are filled; a manual label by this MAC gives it a name.
- [x] Bridge provider: a wired client gets `port` (`lan2`) matching
  `bridge fdb show`; `permanent`/`self` entries (addresses of the bridge itself)
  are filtered out. **A field check is impossible on the owner's stand — there are no wired
  clients; covered by a unit test on fake output.**
- [x] A wired client: `ssid` is empty, the other fields are filled — an empty field does not
  break the response and does not hinder other sources. **Same: no field check.**
- [x] No `ubus`/`bridge` in the system (`LookPath` found nothing) → the knob answers 200
  with what the other sources gave; the missing one is not listed in `sources`;
  no error spam in the log.
- [x] No lease files → empty `clients`, empty `sources`, status **200**
  (not 404, not 500) — the daemon may run not on a router.
- [x] A manual label overrides the name from the lease; a label by MAC survives a change of the
  device's IP; when an IP label and a MAC label match, the MAC wins.
- [x] `PUT`/`DELETE` of labels write atomically; a garbage key (neither IP nor MAC) →
  400, the file is untouched.
- [x] A repeated request within 60 s does not re-read files and does not start `ubus`
  (cache) — checked through a test seam, not by time.
- [x] Expired leases do not get into the map (a test on a fake file with a past
  `expiry` — the upstream parser does the work).
- [x] The routes are behind the mTLS pin (without a certificate → 401) and **not** on the operator's
  loopback-only path — like the whole observability plane.
- [x] The core is not up (`idle`/`fatal`) → the knob keeps answering: it does not
  depend on the instance at all.
- [x] The build without the `with_lxd` tag and on non-Linux (stubs `enrichARP`,
  `enrichBridge`, `enrichWireless`) does not break; `gofmt` clean; unit tests green.
- [x] A field check on a live OpenWrt router with real Wi-Fi clients.
