#!/bin/sh
# stand.sh up|reload|req NAME|down|status
# env: BIN (sing-box binary, default $DIR/bin/sing-box), WORK (configs and logs, default $DIR/.stand)
# Everything runs inside the network namespace "stick" on its own loopback; the host network is not
# touched. Needs root (ip netns), lua, curl and uhttpd or busybox httpd.
DIR=$(cd "$(dirname "$0")" && pwd)
BIN=${BIN:-$DIR/bin/sing-box}
NS=stick
W=${WORK:-$DIR/.stand}
nsx() { ip netns exec $NS "$@"; }
spawn() { # name cmd... : run inside the namespace, pid in $W/NAME.pid
  n=$1; shift
  setsid nohup sh -c 'echo $$ > "$0"; exec ip netns exec '$NS' "$@"' "$W/$n.pid" "$@" >"$W/$n.log" 2>&1 </dev/null &
}
case "$1" in
up)
  mkdir -p $W/www
  ip netns list | grep -q "^$NS" || ip netns add $NS
  nsx ip link set lo up
  # without a default route the core sees no network and stops the group's timer (no scheduled checks)
  nsx ip route add default dev lo 2>/dev/null
  echo ok > $W/www/index.html
  lua $DIR/gen.lua $W || exit 1
  nsx $BIN check -c $W/server.json && nsx $BIN check -c $W/client.json || exit 1
  if command -v uhttpd >/dev/null 2>&1; then spawn httpd uhttpd -f -p 127.0.0.1:8080 -h $W/www
  else spawn httpd busybox httpd -f -p 127.0.0.1:8080 -h $W/www; fi
  spawn server $BIN run -c $W/server.json
  sleep 1
  spawn client $BIN run -c $W/client.json
  i=0
  while [ $i -lt 40 ]; do
    grep -q "probe.test" $W/server.log && break
    sleep 1; i=$((i+1))
  done
  sleep 2
  ;;
reload) # regenerate the server config from $W/matrix and make the server reread it
  lua $DIR/gen.lua $W || exit 1
  nsx $BIN check -c $W/server.json || exit 1
  kill -HUP $(cat $W/server.pid)
  sleep 1
  ;;
req)
  nsx curl -s -o /dev/null -m "${CURL_MAX:-12}" -w '%{http_code}' -x http://127.0.0.1:7890 "http://$2:8080/"
  ;;
down)
  for p in $(ip netns pids $NS 2>/dev/null); do kill $p 2>/dev/null; done
  sleep 1
  for p in $(ip netns pids $NS 2>/dev/null); do kill -9 $p 2>/dev/null; done
  ip netns del $NS 2>/dev/null
  ;;
api) # stand.sh api ARGS : sing-box api ... against the client
  shift; BOX_API_URL=127.0.0.1:9090 nsx $BIN api "$@"
  ;;
status)
  ip netns list; echo "pids in ns: $(ip netns pids $NS 2>/dev/null)"
  ;;
esac
