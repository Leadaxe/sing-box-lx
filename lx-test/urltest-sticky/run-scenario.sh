#!/bin/sh
# run-scenario.sh SCENARIO_FILE   (env: BIN, WORK, STICKY_OVERRIDE; see stand.sh)
# Scenario language, one command per line:
#   nodes N                  pool of N nodes (2 or 3)
#   proto socks vless ...    protocol per node: socks = explicit refusal, vless = close without a byte
#   sticky domain            sticky_hash elements (space separated)
#   row NAME s1 s2 s3        matrix row: ok = served, X = refused through that node
#   start                    bring the stand up (after nodes/proto/sticky/row)
#   req NAME [N]             N requests (default 1) of NAME through the proxy, one result line each
#   home NAME                send one request with the current matrix and remember the node it went through as the home of NAME
#   rowh NAME home=ok|X other=ok|X [nK=ok|X ...] [site=HOST]
#                            matrix row relative to the home node of HOST (default NAME; needs "home HOST" before); hN=ok|X is the node N slots after the home one (h1 = next slot), nK overrides node K
#   interval 30s             group check interval (default 1h)
#   clientlog                print the client's log lines with 'moved'
#   check                    a manual run of the group (stands for the scheduled check: it zeroes K7 counters and K5 marks)
#   pause S
#   note TEXT
# After "start" a "row" changes the matrix and reloads the server without touching the client.
DIR=$(cd "$(dirname "$0")" && pwd)
W=${WORK:-$DIR/.stand}
SC=$1
export WORK=$W
[ -n "$BIN" ] && export BIN
sh $DIR/stand.sh down >/dev/null 2>&1
rm -rf $W; mkdir -p $W
printf 'probe.test ok ok ok\n' > $W/matrix
NODES=3; PROTO="socks socks socks"; STICKY="domain"; started=0; seq=0
writestate() { printf 'nodes=%s\nproto=%s\nsticky=%s\ninterval=%s\n' "$NODES" "$PROTO" "$STICKY" "${INTERVAL:-1h}" > $W/state; }
setrow() { # name cells...
  name=$1; shift
  grep -v "^$name " $W/matrix > $W/matrix.new; echo "$name $*" >> $W/matrix.new; mv $W/matrix.new $W/matrix
}
trap 'sh $DIR/stand.sh down >/dev/null 2>&1' EXIT INT TERM
echo "# scenario: $SC   binary: ${BIN:-$DIR/bin/sing-box}"
while IFS= read -r line; do
  case "$line" in ''|'#'*) continue;; esac
  set -- $line; cmd=$1; shift
  case "$cmd" in
  nodes) NODES=$1;;
  proto) PROTO="$*";;
  sticky) STICKY="${STICKY_OVERRIDE:-$*}";;
  interval) INTERVAL=$1;;
  row) name=$1; shift; setrow $name "$@"
       if [ $started = 1 ]; then sh $DIR/stand.sh reload || echo "RELOAD FAILED"; echo "-- matrix: $name $*"; fi;;
  start) writestate; sh $DIR/stand.sh up || { echo "STAND DID NOT START"; exit 1; }; started=1
       echo "-- stand up: nodes=$NODES proto=[$PROTO] sticky=[$STICKY]"
       echo "-- matrix:"; sed 's/^/--   /' $W/matrix | grep -v probe.test;;
  pause) sleep $1;;
  home) name=$1
       before=$(wc -l < $W/server.log); sh $DIR/stand.sh req $name >/dev/null; sleep 0.4
       h=$(tail -n +$((before+1)) $W/server.log | grep "inbound connection to $name:" | head -1 | sed 's/.*inbound\/[a-z]*\[[sv]\([0-9]\)\].*/\1/')
       echo "$h" > $W/home.$name; echo "-- home of $name: n$h";;
  rowh) name=$1; shift; site=$name; for a in "$@"; do case "$a" in site=*) site=${a#site=};; esac; done
       h=0; [ -f $W/home.$site ] && h=$(cat $W/home.$site); hv=ok; ov=ok; ov_k=""
       for a in "$@"; do case "$a" in home=*) hv=${a#home=};; other=*) ov=${a#other=};; esac; done
       cells=""; k=1
       while [ $k -le $NODES ]; do
         c=$ov; [ $k = $h ] && c=$hv
         if [ $h -gt 0 ]; then rel=$(( (k - h + NODES) % NODES ))
           for a in "$@"; do case "$a" in h$rel=*) [ $rel -gt 0 ] && c=${a#h$rel=};; esac; done; fi
         for a in "$@"; do case "$a" in n$k=*) c=${a#n$k=};; esac; done
         cells="$cells $c"; k=$((k+1))
       done
       setrow $name $cells; sh $DIR/stand.sh reload || echo "RELOAD FAILED"; echo "-- matrix: $name$cells   (home n$h of $site)";;
  clientlog) echo "-- client log, lines with moved:"; grep -E "moved" $W/client.log | sed 's/\x1b\[[0-9;]*m//g' | sed 's/^/--   /';;
  grouplog) grep -E "urltest|round_robin|check" $W/client.log | grep -v "connection" | sed 's/\x1b\[[0-9;]*m//g' | sed 's/^/--   /';;
  check) echo "-- manual run of the group (api group urltest bal)"; sh $DIR/stand.sh api group urltest bal 2>&1 | tail -3 | sed 's/^/--   /'; sleep 2;;
  note) echo "-- $*";;
  req) name=$1; n=${2:-1}; i=0
       while [ $i -lt $n ]; do
         i=$((i+1)); seq=$((seq+1))
         before=$(wc -l < $W/server.log)
         code=$(sh $DIR/stand.sh req $name)
         sleep 0.4
         # nodes visited, in order, from the server's inbound log (tag s1/v1 = node 1)
         via=$(tail -n +$((before+1)) $W/server.log | grep "inbound connection to $name:" \
               | sed 's/.*inbound\/[a-z]*\[[sv]\([0-9]\)\].*/n\1/' | tr '\n' ' ')
         # outcome of each visit, from the matrix as it stood for this request
         row=$(grep "^$name " $W/matrix)
         out=""
         for v in $via; do
           k=${v#n}; cell=$(echo "$row" | awk -v k=$k '{print $(k+1)}')
           [ "$cell" = ok ] && out="$out $v:ok" || out="$out $v:refused"
         done
         printf '%3d  %-18s via:%-34s -> %s\n' $seq $name "${out:- (none)}" "$([ "$code" = 200 ] && echo ANSWER || echo "FAIL($code)")"
       done;;
  esac
done < "$SC"
