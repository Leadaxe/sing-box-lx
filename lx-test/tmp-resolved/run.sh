#!/bin/bash
# usage: run.sh <docker image>; cores are in $PWD/cores
set -ex
IMG=$1; K=$(echo $IMG | tr -dc a-z0-9); D=$(cd "$(dirname "$0")" && pwd); W=$PWD; SH=$W/share; R=$W/root
sudo mkdir -p $SH $R; sudo chmod 777 $SH; cp -r $D/*.py $SH/; cp -r $W/cores $SH/cores
mkdir -p $W/ca; cd $W/ca
openssl req -x509 -newkey rsa:2048 -nodes -keyout ca.key -out ca.crt -days 30 -subj /CN=StandCA -addext basicConstraints=critical,CA:TRUE
openssl req -newkey rsa:2048 -nodes -keyout srv.key -out srv.csr -subj /CN=dns.stand
printf 'subjectAltName=DNS:dns.stand,IP:8.8.8.8,IP:192.168.50.1,IP:203.0.113.53,IP:10.50.0.53,IP:2001:db8::53,IP:fd00:50::1,IP:172.19.0.2\nbasicConstraints=CA:FALSE\n' > ext
openssl x509 -req -in srv.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out srv.pem -days 20 -extfile ext; chmod 644 *; cd $W
mkdir -p ctx; cp ca/ca.crt ctx/stand.crt
cat > ctx/Dockerfile <<EOF
FROM $IMG
COPY stand.crt /tmp/stand.crt
RUN if command -v apt-get; then export DEBIAN_FRONTEND=noninteractive; apt-get update; for p in systemd systemd-sysv dbus dbus-user-session libpam-systemd libcap2-bin python3 python3-gi bind9-dnsutils iproute2 nftables iptables curl ca-certificates procps libc-bin; do apt-get install -y --no-install-recommends \$p; done; apt-get install -y --no-install-recommends systemd-resolved || true; apt-get install -y --no-install-recommends polkitd pkexec || apt-get install -y policykit-1; cp /tmp/stand.crt /usr/local/share/ca-certificates/; update-ca-certificates; \
 elif command -v dnf; then dnf -y install systemd systemd-pam systemd-resolved systemd-udev dbus-daemon polkit libcap python3 python3-gobject-base bind-utils iproute nftables iptables-nft curl ca-certificates procps-ng glibc-common; cp /tmp/stand.crt /etc/pki/ca-trust/source/anchors/; update-ca-trust; \
 else pacman -Syu --noconfirm systemd polkit libcap python python-gobject bind iproute2 nftables iptables curl ca-certificates procps-ng; cp /tmp/stand.crt /etc/ca-certificates/trust-source/anchors/; update-ca-trust; fi; useradd -m joe || true
EOF
docker build -t $K ctx > build.txt 2>&1 || { tail -40 build.txt; exit 1; }; docker create --name $K $K; docker export $K | sudo tar -C $R -xpf - --xattrs --xattrs-include='*'
sudo rm -f $R/etc/resolv.conf $R/.dockerenv; sudo ln -s ../run/systemd/resolve/stub-resolv.conf $R/etc/resolv.conf
printf '127.0.0.1 localhost\n' | sudo tee $R/etc/hosts; echo stand | sudo tee $R/etc/hostname; case $IMG in fedora*|arch*) sudo rm -f $R/etc/nsswitch.conf; printf 'passwd: files systemd\ngroup: files systemd\nshadow: files\nhosts: files myhostname resolve [!UNAVAIL=return] dns\n' | sudo tee $R/etc/nsswitch.conf;; esac
printf "auth required pam_permit.so\naccount required pam_permit.so\nsession required pam_permit.so\nsession required pam_systemd.so\n" | sudo tee $R/etc/pam.d/stand
sudo tee $R/etc/systemd/system/stand-session.service <<EOF
[Service]
User=joe
PAMName=stand
ExecStart=/usr/bin/python3 -u /share/session.py
EOF
sudo tee $R/etc/systemd/system/stand.service <<EOF
[Unit]
After=multi-user.target dbus.service
[Service]
WorkingDirectory=/share
ExecStart=/usr/bin/python3 -u /share/stand.py
ExecStopPost=/bin/sh -c 'journalctl --no-pager > /share/journal.txt; systemctl poweroff'
StandardOutput=journal+console
EOF
sudo mkdir -p $R/etc/systemd/system/multi-user.target.wants; sudo ln -sf ../stand.service $R/etc/systemd/system/multi-user.target.wants/stand.service
sudo ln -sf /lib/systemd/system/systemd-resolved.service $R/etc/systemd/system/multi-user.target.wants/systemd-resolved.service
for u in systemd-networkd.service systemd-networkd.socket systemd-networkd-wait-online.service NetworkManager.service systemd-firstboot.service nftables.service; do sudo ln -sf /dev/null $R/etc/systemd/system/$u; done
for m in tun nf_tables nft_chain_nat nft_ct nft_fib nft_fib_inet nft_fib_ipv4 nft_fib_ipv6 nft_queue nfnetlink_queue nft_redir nft_reject_inet nf_nat iptable_nat ip6table_nat iptable_filter ip6table_filter nft_compat xt_REDIRECT xt_conntrack; do sudo modprobe $m || true; done
sudo ip netns add h$K; sudo ip netns add i$K; H="sudo ip netns exec h$K"; I="sudo ip netns exec i$K"
$H ip link add ext0 type veth peer name srv0 netns i$K; $H ip link add corp0 type veth peer name srv1 netns i$K
$I sh -c 'ip link set lo up; sysctl -qw net.ipv6.conf.default.accept_dad=0 net.ipv6.conf.all.accept_dad=0; ip link set srv0 up; ip link set srv1 up; sysctl -qw net.ipv4.conf.all.rp_filter=0 net.ipv4.conf.srv0.rp_filter=0 net.ipv4.conf.srv1.rp_filter=0 net.ipv6.conf.all.forwarding=1
ip addr add 192.168.50.1/24 dev srv0; ip addr add 192.168.60.1/24 dev srv0; ip addr add 10.50.0.53/24 dev srv1; ip -6 addr add fd00:50::1/64 dev srv0 nodad; ip -6 addr add fe80::1/64 dev srv0 nodad; for a in 2001:db8::53 fdfe:dcba:9876::2; do ip -6 addr add $a/128 dev lo nodad; done; ip -6 route add 2001:db8:1::/64 dev srv0; ip route add local default dev lo; ip -6 route add fd00:50::/64 dev srv0 || true'
touch $SH/outside.log $SH/tcpdump.log; chmod 666 $SH/*.log
$I python3 -u $SH/outside.py $SH/outside.log $W/ca > $SH/outside.err 2>&1 &
$I tcpdump -l -n -i any 'inbound and (port 53 or port 853 or port 5353 or port 5355)' > $SH/tcpdump.log 2> $SH/tcpdump.err &
sleep 2
$H sh -c 'mount -t cgroup2 cgroup2 /sys/fs/cgroup; exec "$@"' x timeout 4200 systemd-nspawn -D $R -M $K --boot --console=pipe --resolv-conf=off --timezone=off --link-journal=no --network-interface=ext0 --network-interface=corp0 --capability=CAP_NET_ADMIN,CAP_NET_RAW,CAP_NET_BIND_SERVICE --bind=/dev/net/tun --property='DeviceAllow=/dev/net/tun rwm' --bind=$SH:/share < /dev/null > $SH/console.txt 2>&1 || true
sudo chmod -R a+rX $SH; cat $SH/result.txt; grep -q '^DONE' $SH/result.txt
