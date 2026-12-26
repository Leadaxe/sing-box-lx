# VPN-SSID on OpenWrt — installer

> 🌐 Русская версия: **[README.ru.md](README.ru.md)**.

The installer adds a separate Wi-Fi network to an OpenWrt router; all its traffic goes through the sing-box-lx core on the router. The main network does not depend on the core: a broken config cannot cut off SSH or LAN.

> 📖 The manual build of the same segment, step by step: [A VPN SSID over the lxd daemon](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/openwrt-vpn-ssid.md).
> The daemon, `daemon.json`, pairing, telemetry: [The lxd daemon](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md).

```
SSID → bridge → tun (auto_route + include_interface) → sing-box core → upstream
```

Verified on a RouteRich AX3000 (OpenWrt 24.10 fork, mediatek/filogic, aarch64).

## Contents

- [Requirements](#requirements)
- [Install](#install)
- [Right after the install](#right-after-the-install)
- [Recipes](#recipes)
  - [Add/revoke a client](#addrevoke-a-client)
  - [Test the segment without a real client](#test-the-segment-without-a-real-client)
  - [Test fail-closed](#test-fail-closed)
  - [Confirm the main network is untouched](#confirm-the-main-network-is-untouched)
  - [Who is in the segment and on which SSID](#who-is-in-the-segment-and-on-which-ssid)
  - [Measure load and the speed ceiling](#measure-load-and-the-speed-ceiling)
  - [Service and logs](#service-and-logs)
  - [Memory on a small router](#memory-on-a-small-router)
  - [Take and restore a backup](#take-and-restore-a-backup)
  - [Remove everything](#remove-everything)
- [The tunnel name and address must match the firewall rules](#the-tunnel-name-and-address-must-match-the-firewall-rules)
- [OpenWrt specifics the script handles](#openwrt-specifics-the-script-handles)
- [Performance](#performance)

## Requirements

- OpenWrt 22.03+ with fw4/nftables (forks that keep `ID="openwrt"` in `/etc/os-release` qualify) and dnsmasq;
- ~100 MB free space (the binary is 75–90 MB). On aarch64 and mipsel, when the overlay is short, the installer offers a UPX-packed copy instead (~17 MB on flash, more RAM, a 15–20 s start on mipsel); elsewhere a small overlay needs extroot;
- an architecture the fork releases cover: aarch64, x86_64, armv7l, mips, mipsel, i686 (SSE2, Pentium 4 and later), riscv64.

## Install

The first thing the installer does is take a full router backup into `/root/backup-pre-lxd-<date>.tar.gz`. It does so once, before any changes; re-runs keep that copy. The [teardown script](#remove-everything) can roll the router back from this file (`--restore`). After the install pull a copy to your computer in case the router becomes unreachable; the router has no sftp, so stream it:

```bash
ssh root@ROUTER 'cat /root/backup-pre-lxd-*.tar.gz' > backup-pre-lxd.tar.gz
```

SSH into the router (`ssh root@ROUTER`) and run:

```bash
wget -O /tmp/lxd-setup.sh https://raw.githubusercontent.com/Leadaxe/sing-box-lx/lx/scripts-lx/openwrt/lxd-openwrt-setup.sh && sh /tmp/lxd-setup.sh
```

The script prints `=== System check ===` and asks its questions. If `wget` reports an SSL error, run `opkg install ca-bundle libustream-mbedtls` and retry.

If the router has no direct GitHub access, deliver the file from your computer and run it via `ssh -t`. The script needs a terminal: without one it stops with `no terminal (/dev/tty)`.

```bash
curl -fsSL https://raw.githubusercontent.com/Leadaxe/sing-box-lx/lx/scripts-lx/openwrt/lxd-openwrt-setup.sh | ssh root@ROUTER 'cat > /tmp/lxd-setup.sh'
```

```bash
ssh -t root@ROUTER 'sh /tmp/lxd-setup.sh'
```

From a local repo checkout the first command is `ssh root@ROUTER 'cat > /tmp/lxd-setup.sh' < lxd-openwrt-setup.sh`.

The script asks for:

1. the Wi-Fi password (it offers the one found in existing networks);
2. the 5 GHz SSID;
3. a second network on 2.4 GHz, yes or no;
4. the segment network (it offers a free /24);
5. the tun interface name;
6. the tunnel address;
7. the DNS server for clients (it offers `8.8.8.8`);
8. the bridge name;
9. access to management from WAN (no by default).

It also asks about an installed binary, about the UPX-packed copy when space is short, and about listening on the router's other addresses, such as WireGuard. The rest it does itself: downloads the binary with an sha256 check, brings up the bridge, DHCP, firewall and a procd service, and mints an invite.

The radio comes up as the last step, on Enter: by then the invite is printed, and a Wi-Fi drop cannot cut the script short.

The summary is printed and saved to `/root/lxd-setup-summary.txt` (chmod 600: it contains the pairing code and the Wi-Fi password). There is one invite line per listen address. The lines you need for the launcher:

```
Pair invite:     <router-LAN-address>:19091#<server-fingerprint>#<CODE>
tun name:            lxd-tun0
tun address:         172.16.0.1/30
include_interface:   br-lxdvpn              (the "LAN interfaces" field in the launcher UI)
```

After the install the core runs a skeleton config: the segment works but exits directly via WAN. You upload the production upstream from the launcher in a single apply; network, firewall and Wi-Fi stay untouched.

All recipes below use the default names (`br-lxdvpn`, `lxd-tun0`, service `sing-box-lxd`). If you picked your own during the install, substitute the values from the summary.

---

## Right after the install

### 1. Pair the launcher

The launcher is [singbox-launcher](https://github.com/Leadaxe/singbox-launcher), download it from that page's releases. In it open the **Remote** tab → the **+ Add** button → the "Add remote machine" dialog:

- **Name** — anything you like (empty = the address);
- **Invite** — the full line from the summary (`address#fingerprint#code`). The address in it is the router's LAN address; the launcher pins the daemon's TLS certificate by the fingerprint;
- **Platform** — `linux`, **Architecture** — the router's (aarch64 → `arm64`);
- **Add**.

The code registers one client and burns once it is redeemed. A new invite replaces the unused one. If pairing fails, mint a fresh invite (`sing-box lxd client add`, [recipe](#addrevoke-a-client)) and paste the new line.

![The Add remote machine dialog](img/launcher-add-remote.png)

> ⚠️ The code lives in process memory. If the daemon restarts before the code is entered, pairing answers
> `enroll: no active enrollment code`. Mint the invite again and do not restart the daemon until it is used.

### 2. Upload the production config

From the launcher, via the Config Wizard.

The **Target** tab:

- **Config target** — `Remote machine`;
- **Target OS** — `linux`, **Target architecture** — the router's (aarch64 → `arm64`);
- tick **Gateway mode (share to LAN)**;
- **LAN interfaces (include_interface)** — the bridge from the summary (`br-lxdvpn`).

![Config Wizard, the Target tab](img/wizard-target.png)

The **Settings** tab, TUN block:

- **Enable TUN** — on;
- **TUN interface name** — the name from the summary (`lxd-tun0`): the firewall on the router is bound to that name;
- **TUN interface addresses** — the address from the summary (`172.16.0.1/30`): the `sbtun_tcp` firewall rule is bound to it;
- **TUN strict route** — off; **TUN stack** — `system`; the MTU — the suggested one is fine.

![Config Wizard, the Settings tab — TUN block](img/wizard-settings-tun.png)

The resulting tun inbound must carry the values from the summary:

```json
{
  "type": "tun",
  "interface_name": "lxd-tun0",
  "address": ["172.16.0.1/30"],
  "auto_route": true,
  "include_interface": ["br-lxdvpn"],
  "stack": "system"
}
```

> ⚠️ `include_interface` limits the capture to one bridge. Without it `auto_route` takes the whole router into
> the tunnel, with `br-lan` in it the whole home network. Enter the VPN segment bridge there.

### 3. Check the segment routes

Join the new SSID with a phone and open any site: the page opens. With no real client at hand, use a [virtual one](#test-the-segment-without-a-real-client) on the router.

---

## Recipes

### Add/revoke a client

```bash
sing-box lxd client add --name <name>
sing-box lxd client list
sing-box lxd client remove <name>
```

`--state-dir` is not needed: the `client` subcommands find the installed service's state on their own (via `daemon.json` at the platform default; on OpenWrt that is `/etc/sing-box-lxd/state`). The flag only matters for a non-standard path.

The commands work only over loopback; over the network the daemon answers `403 operator routes are loopback-only`. So `127.0.0.1` has to stand first in `listen.address`, or the address has to be `0.0.0.0`; the script sets it up that way. Do not restart the daemon between `add` and entering the code.

### Test the segment without a real client

A virtual client inside the segment bridge tests everything, fail-closed included, without touching live users:

```bash
opkg install kmod-veth        # not in the stock firmware
cat > /tmp/dc.sh <<'EOF'
#!/bin/sh
case "$1" in bound) ip addr add $ip/$subnet dev $interface; ip route add default via $router;; esac
exit 0
EOF
chmod +x /tmp/dc.sh

ip link add v0 type veth peer name v1
ip netns add t && ip link set v1 netns t
ip link set v0 master br-lxdvpn && ip link set v0 up
ip netns exec t ip link set v1 up
mkdir -p /etc/netns/t && echo "nameserver 8.8.8.8" > /etc/netns/t/resolv.conf
ip netns exec t udhcpc -i v1 -n -q -f -s /tmp/dc.sh     # got an address?
ip netns exec t wget -qO- http://api.ipify.org           # external IP = upstream?

# clean up after yourself
ip netns del t; ip link del v0; rm -rf /etc/netns/t /tmp/dc.sh
```

A dedicated `resolv.conf` for the netns is mandatory: otherwise it inherits the router's `127.0.0.1`, which does not exist inside the netns.

### Test fail-closed

```bash
/etc/init.d/sing-box-lxd stop
# from the segment: ping and TCP do not work, nothing goes out through WAN
/etc/init.d/sing-box-lxd start
# the core comes back from last_good, the client is online again
```

### Confirm the main network is untouched

```bash
ip rule | head -3
# 9000: from all iif br-lxdvpn goto 9002   ← only the segment goes into the tunnel
# 9001: from all goto 9010                 ← everything else bypasses it, into main

ip route get 8.8.8.8 from <LAN-client-address> iif br-lan    # → via WAN, as before
```

### Who is in the segment and on which SSID

```bash
cat /tmp/dhcp.leases                                   # IP → MAC → device name
for i in $(iw dev | awk '$1=="Interface"{print $2}'); do
  echo "$i ($(iwinfo $i info | grep -o 'ESSID: ".*"'))"
  iw dev $i station dump | grep Station
done
```

The join key is the MAC: the lease gives the name, `station dump` — which AP, `iwinfo` — which SSID that AP serves.

### Measure load and the speed ceiling

```bash
TUN=lxd-tun0                  # name from the summary
P=$(pgrep -f "^/usr/bin/sing-box lxd" | head -1)
read _ u1 n1 s1 i1 w1 q1 sq1 _ < /proc/stat; A=$(awk '{print $14+$15}' /proc/$P/stat)
R1=$(cat /sys/class/net/$TUN/statistics/rx_bytes)
sleep 10
read _ u2 n2 s2 i2 w2 q2 sq2 _ < /proc/stat; B=$(awk '{print $14+$15}' /proc/$P/stat)
R2=$(cat /sys/class/net/$TUN/statistics/rx_bytes)
T=$(( (u2+n2+s2+i2+w2+q2+sq2)-(u1+n1+s1+i1+w1+q1+sq1) ))
awk -v d=$((B-A)) -v t=$T -v c=$(grep -c ^processor /proc/cpuinfo) \
    -v r=$((R2-R1)) 'BEGIN{printf "sing-box: %.1f%% of a core at %.1f Mbit/s\n", d*100/t*c, r*8/10/1e6}'
```

### Service and logs

```bash
/etc/init.d/sing-box-lxd status | restart | stop | start
logread | grep sing-box | tail -20        # system log
tail -f /tmp/lxd.log                      # the daemon's own log, self-rotated, lost on reboot
sing-box lxd update --dry-run             # installed vs available release
sing-box lxd update                       # update the core and restart (also the launcher's Update button)
```

**Lifecycle hooks.** The daemon creates `/etc/sing-box-lxd/state/hooks/` with four stub
scripts — `pre_start`, `post_start`, `post_reload`, `post_stop` — and runs them when the
core starts, reloads and stops, once `"hooks": {"enabled": true}` is in `daemon.json`
(a stub that is left untouched is skipped as "not configured"). The script gets the facts
in the environment (`LXD_EVENT`, `LXD_REASON`, `LXD_TUN_ADDRESS`, `LXD_TUN_INTERFACE`, …);
the typical job is pointing the router's resolver at the tun and restoring it afterwards.
The directory must stay root-owned and not group/world-writable, as the daemon checks it
before every run. The init script sets `term_timeout 50` so procd's
default 5 s stop budget kills neither the closing core nor `post_stop`. Details are in the
[daemon guide](https://github.com/Leadaxe/sing-box-lx/blob/lx/docs-lx/lxd-daemon.md#6a-hooks-the-daemon-runs-the-admins-scripts-when-the-core-changes-state).

### Memory on a small router

The service runs with `GOMEMLIMIT` (RAM/3, clamped to 64..512 MiB, computed at install) and `GOGC=50`: the Go GC keeps the heap below the limit instead of growing until the kernel OOM-killer hangs the router. Both live in `/etc/init.d/sing-box-lxd` (`procd_set_param env`); to change them, edit the file and run `restart`.

The core's `oom-killer` service is a second line: it measures the process RSS and resets connections once RSS is near `memory_limit`. On a 256 MB router set `memory_limit` to about 120 MB: a limit of 260 MB never fires there. Before tuning, check that memory is the cause: `logread | grep -i "out of memory"`.

Apply and rollback of the config go from the launcher: they need a paired client certificate, and a `curl` without one answers `client certificate not trusted`.

### Take and restore a backup

```bash
# take one (no sftp-server on the router, so stream it)
ssh root@ROUTER 'sysupgrade -b /tmp/bk.tar.gz >/dev/null 2>&1; cat /tmp/bk.tar.gz' > backup.tar.gz
ssh root@ROUTER 'rm /tmp/bk.tar.gz'

# restore: the archive check, restore, and reboot are detached from the terminal —
# the reboot kills the SSH session and the chain must not die with it
ssh root@ROUTER 'cat > /tmp/bk.tar.gz' < backup.tar.gz
ssh root@ROUTER 'tar -tzf /tmp/bk.tar.gz >/dev/null && ( sysupgrade -r /tmp/bk.tar.gz && sleep 2 && reboot ) >/dev/null 2>&1 </dev/null &'
```

The binary and state land in the backup because the script added them to `/etc/sysupgrade.conf`.

> ⚠️ Restoring a backup taken before the install is not a full cleanup. The binary, the init script and the
> state stay, and so do the lines in `/etc/sysupgrade.conf`: a file unchanged from the firmware is not in the
> backup. Run the [teardown script](#remove-everything) first, it removes both.

### Remove everything

```bash
wget -O /tmp/lxd-uninstall.sh https://raw.githubusercontent.com/Leadaxe/sing-box-lx/lx/scripts-lx/openwrt/lxd-openwrt-uninstall.sh && sh /tmp/lxd-uninstall.sh
```

The [lxd-openwrt-uninstall.sh](lxd-openwrt-uninstall.sh) script finds the segment name by the forwarding into the `sbtun` zone, stops and removes the service, the state and the uci sections, reloads network/firewall/dnsmasq and restarts the radio at the end. It prints `done: the segment is removed, the main network untouched.` It also cleans up after an install that broke at any step.

Two flags:

- `--yes` asks no questions, for runs without a tty;
- `--restore` restores the configs from the backup the installer took (`/root/backup-pre-lxd-*.tar.gz`) instead of the uci teardown and reboots the router.

The daemon files and the `sysupgrade.conf` lines are removed in both modes.

Section names derive from the bridge: `br-lxdvpn` → `lxdvpn`. When tearing down by hand, run `ifdown` before deleting the uci sections and `/etc/init.d/network reload` after. Without this netifd does not learn about the deletion, the bridge stays, and a re-install stops with `interface br-lxdvpn already exists`.

---

## The tunnel name and address must match the firewall rules

The firewall rules are bound to two fields of the core config. Any uploaded config, including one from the launcher, can change them; the rules bound to the old values then stop matching, and the core reports no error.

| Core config field | Tied to | Drift symptom |
|---|---|---|
| `interface_name` | `firewall.sbtun.device` | segment has no internet at all (empty zone) |
| `address` | `firewall.sbtun_tcp.dest_ip` | `connection refused` on TCP while ICMP and DNS work: pings pass, no page opens |

Compare both sides and fix the rule:

```bash
ip addr show lxd-tun0 | grep inet                          # tunnel address right now
uci show firewall.sbtun.device firewall.sbtun_tcp.dest_ip  # what the firewall has
nft list ruleset | grep Allow-sbtun-systemstack-tcp        # packets 0 under live traffic = miss

uci set firewall.sbtun_tcp.dest_ip='<new address>'
uci commit firewall && fw4 reload
```

The address rule is needed because the installer writes `"stack": "system"`. On the 1.15 line, remove the `stack` key from the tun inbound: the core then uses sing-tun's own TCP/IP stack and handles TCP itself, and the `sbtun_tcp` rule is not needed. `"stack": "gvisor"` and `"mixed"` give the same there: gVisor is not in the build. On the 1.14 line `"stack": "gvisor"` does it, at the price of higher CPU load. The name binding stays with any stack.

On the 1.15 line the `stack` key itself is deprecated: `"system"` works as before and the core logs a warning at start; upstream removes the key in 1.17.

## OpenWrt specifics the script handles

- **`bridge_empty=1`** is mandatory for a bridge with no ethernet ports: Wi-Fi APs attach to it later, when hostapd starts. Without the flag netifd does not bring the bridge up.
- **busybox has no `nohup`.** A background run is `cmd >/log 2>&1 </dev/null &`.
- **busybox has no `xxd` or `od`.** The secret comes from `openssl rand -hex 32`, without openssl from `hexdump`.
- **`ID` from `/etc/os-release`, not `DISTRIB_ID`.** Forks write their own name into `DISTRIB_ID` (RouteRich puts `RouteRich` there) while keeping `ID="openwrt"`.
- **`127.0.0.1` next to `0.0.0.0` in `listen.address` stops the daemon** with `bind: address already in use`. `0.0.0.0` goes alone, it covers loopback.
- **The installer takes the latest stable release**, as `sing-box lxd update` does. A pre-release is installed later with `sing-box lxd update --prerelease`; the update does not go back to an older version.
- **`/tmp` is RAM.** The installer keeps only the 20–30 MB archive there and unpacks the binary straight onto flash. When the old and the new binary do not fit on flash together, it removes the old one first.
- **`wget` on OpenWrt is `uclient-fetch`.** Without `-O` it saves a redirected GitHub asset under the name from the final URL.
- **`wifi reload` tears down an SSH session over Wi-Fi.** So it is the last step, after the invite is minted and the summary saved.
- **A dnsmasq restart drops DNS for the whole LAN** for a second.

## Performance

Measured on a RouteRich AX3000 (Cortex-A53, 2 cores, no hardware AES), exiting via VLESS+Reality:

| Load | Traffic | sing-box CPU |
|---|---|---|
| idle | 0 | ~1% of a core |
| medium | 45 Mbit/s | ~33% of a core |
| ceiling | ~70 Mbit/s | 94% of a core |

The limit is encryption on the CPU. The main Wi-Fi keeps full speed: its traffic bypasses the core through hardware offload.
