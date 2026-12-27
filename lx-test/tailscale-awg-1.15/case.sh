#!/bin/bash
set -euo pipefail
umask 077
unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY all_proxy
lab=$1
core=$2
mode=$3
path=$4
scripts=$(dirname "$(readlink -f "$0")")
run=$(mktemp -d "$lab/$mode-$path.XXXXXX")
printf 'case %s %s %s\n' "$mode" "$path" "$run"
cd "$run"
children=()
cleanup() {
    if ((${#children[@]})); then
        kill "${children[@]}" 2>/dev/null || true
        wait "${children[@]}" 2>/dev/null || true
    fi
}
trap cleanup EXIT

ip link set lo up
ip link add labhost type veth peer name labpeer
ip address add 10.161.15.1/24 dev labhost
ip link set labhost up
python3 "$scripts/observe.py" > udp-trace.jsonl &
children+=("$!")
unshare --net sleep infinity &
peer_pid=$!
children+=("$peer_pid")
for attempt in $(seq 1 50); do
    if [[ $(readlink "/proc/$peer_pid/ns/net") != $(readlink /proc/self/ns/net) ]]; then break; fi
    sleep .05
done
ip link set labpeer netns "$peer_pid"
peer() { nsenter --net="/proc/$peer_pid/ns/net" -- "$@"; }
peer ip link set lo up
peer ip address add 10.161.15.2/24 dev labpeer
peer ip link set labpeer up

mkdir -p headscale-state ref-state core-state
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj '/CN=LX test CA' -keyout ca.key -out ca.crt >/dev/null 2>&1
openssl req -new -newkey rsa:2048 -nodes -subj '/CN=10.161.15.1' -keyout server.key -out server.csr >/dev/null 2>&1
printf 'subjectAltName=IP:10.161.15.1\nextendedKeyUsage=serverAuth\n' > server.ext
openssl x509 -req -days 2 -in server.csr -CA ca.crt -CAkey ca.key -CAcreateserial -out server.crt -extfile server.ext >/dev/null 2>&1
export SSL_CERT_FILE="$run/ca.crt"
export TS_NO_LOGS_NO_SUPPORT=true
export TS_DISABLE_PORTMAPPER=true
export TS_DEBUG_USE_DERP_ROUTE=true
python3 - "$run" "$mode" "$path" <<'PY'
import base64
import hashlib
import json
import pathlib
import sys

run, mode, path = sys.argv[1:]
root = pathlib.Path(run)
control = 'https://10.161.15.1'
headscale = {
    'server_url': control,
    'listen_addr': '10.161.15.1:443',
    'noise': {'private_key_path': f'{run}/headscale-state/noise.key'},
    'prefixes': {'v4': '100.111.206.0/24', 'v6': 'fd7a:115c:a1e0:206::/64', 'allocation': 'sequential'},
    'database': {'type': 'sqlite', 'sqlite': {'path': f'{run}/headscale-state/db.sqlite'}},
    'tls_cert_path': f'{run}/server.crt',
    'tls_key_path': f'{run}/server.key',
    'unix_socket': f'{run}/headscale.sock',
    'disable_check_updates': True,
    'log': {'level': 'info'},
    'policy': {'mode': 'file', 'path': f'{run}/policy.json'},
    'dns': {'magic_dns': False, 'override_local_dns': False},
    'derp': {'server': {'enabled': True, 'region_id': 999, 'region_code': 'lx206', 'region_name': 'LX lab', 'verify_clients': True, 'stun_listen_addr': '10.161.15.1:3478', 'private_key_path': f'{run}/headscale-state/derp.key', 'automatically_add_embedded_derp_region': True, 'ipv4': '10.161.15.1'}, 'urls': [], 'paths': [], 'auto_update_enabled': False},
}
(root / 'headscale.json').write_text(json.dumps(headscale))
(root / 'policy.json').write_text(json.dumps({'acls': [{'action': 'accept', 'src': ['*'], 'dst': ['*:*']}]}))
params = {'jc': 3, 'jmin': 24, 'jmax': 48, 's1': 21, 's2': 24, 's3': 16, 's4': 18,
          'h1': '34001-34100', 'h2': '35001-35100', 'h3': '36001-36100', 'h4': '37001-37100', 'i1': '<b 0xaaff><r 16>'}
if mode == 'awg3':
    key = hashlib.sha256(b'LX task 206 disposable profile').digest()
    params.update(header_protection_key=key.hex(), content_padding_addition='8-22', random_trailers=True)
if mode == 'plain':
    params.clear()
ref_names = {'header_protection_key': 'HeaderProtectionKey', 'content_padding_addition': 'ContentPaddingAddition', 'random_trailers': 'RandomTrailers'}
(root / 'reference.awg').write_text(json.dumps({ref_names.get(k, k.upper()): v for k, v in params.items()}) if params else '')
if mode == 'awg3':
    params['header_protection_key'] = base64.b64encode(key).decode()
endpoint = {'type': 'tailscale', 'tag': 'tailnet', 'control_url': control, 'state_directory': f'{run}/core-state', 'hostname': f'candidate-{mode}', 'system_interface': True, 'system_interface_name': 'ts-lab', 'disable_taildrop': True, 'listen_port': 41642}
if mode != 'plain':
    endpoint['awg'] = {'version': 3 if mode == 'awg3' else 2, 'profile_id': 'lab', 'parameters': params}
if path in ('derp', 'vless-derp'):
    endpoint.pop('listen_port')
    endpoint['underlay_mode'] = 'derp'
if path.startswith('vless-'):
    import uuid
    credential = str(uuid.uuid4())
    server = {'log': {'level': 'debug'}, 'inbounds': [{'type': 'vless', 'tag': 'peer-carrier', 'listen': '10.161.15.2', 'listen_port': 24443, 'users': [{'uuid': credential}]}]}
    (root / 'vless.json').write_text(json.dumps(server))
    endpoint['derp_region'] = 999
    endpoint['derp_dialer'] = {'detour': 'vless'}
    if path == 'vless-udp':
        endpoint.pop('listen_port')
        endpoint['wireguard_dialer'] = {'detour': 'vless'}
config = {'log': {'level': 'trace', 'timestamp': True}, 'endpoints': [endpoint], 'outbounds': [{'type': 'direct', 'tag': 'direct'}]}
if path.startswith('vless-'):
    config['outbounds'].append({'type': 'vless', 'tag': 'vless', 'server': '10.161.15.2', 'server_port': 24443, 'uuid': credential, 'packet_encoding': 'xudp'})
(root / 'candidate.json').write_text(json.dumps(config))
PY

hs() { "$lab/headscale" --config "$run/headscale.json" "$@"; }
hs serve > headscale.log 2>&1 &
children+=("$!")
ready=0
for attempt in $(seq 1 60); do
    if curl --silent --fail --cacert ca.crt https://10.161.15.1/health >/dev/null; then ready=1; break; fi
    sleep .2
done
if [[ "$ready" != 1 ]]; then tail -20 headscale.log; exit 1; fi
hs users create lab > /dev/null
user=$(hs users list -o json | python3 -c 'import json,sys; print(json.load(sys.stdin)[0]["id"])')
for node in reference candidate; do
    hs preauthkeys create --user "$user" --expiration 1h -o json | python3 -c 'import json,sys; print(json.load(sys.stdin)["key"])' > "$node.auth"
done
expected=$path
if [[ "$path" == *derp ]]; then
    export TS_DEBUG_ALWAYS_USE_DERP=true
    expected=derp
elif [[ "$path" == vless-udp ]]; then
    expected=direct
fi
if [[ "$path" == vless-* ]]; then
    nsenter --net="/proc/$peer_pid/ns/net" -- "$core" run -c "$run/vless.json" > vless.log 2>&1 &
    proxy_pid=$!
    children+=("$proxy_pid")
fi
nsenter --net="/proc/$peer_pid/ns/net" -- "$lab/reference" -control https://10.161.15.1 -auth-file "$run/reference.auth" -state "$run/ref-state" -profile "$run/reference.awg" -hostname "reference-$mode" > reference.log 2>&1 &
children+=("$!")
python3 - <<'PY'
import json
import pathlib
p = pathlib.Path('candidate.json')
c = json.loads(p.read_text())
c['endpoints'][0]['auth_key'] = pathlib.Path('candidate.auth').read_text().strip()
p.write_text(json.dumps(c))
PY
"$core" run -c candidate.json > candidate.log 2>&1 &
core_pid=$!
children+=("$core_pid")
python3 "$scripts/echo.py" > echo.log 2>&1 &
children+=("$!")
ready=0
for attempt in $(seq 1 150); do
    if ip -4 addr show dev ts-lab 2>/dev/null | grep -q '100.111.206' && curl --silent --fail http://10.161.15.2:9080/status > status.json; then
        if python3 -c 'import json; d=json.load(open("status.json")); assert d["Self"]["TailscaleIPs"] and d.get("Peer")' 2>/dev/null; then ready=1; break; fi
    fi
    sleep .3
done
if [[ "$ready" != 1 ]]; then tail -25 candidate.log; tail -10 reference.log; exit 1; fi
mapfile -t ref_ips < <(python3 -c 'import json; print(*json.load(open("status.json"))["Self"]["TailscaleIPs"], sep="\n")')
mapfile -t core_ips < <(python3 -c 'import json; d=json.load(open("status.json")); print(*next(iter(d["Peer"].values()))["TailscaleIPs"], sep="\n")')
for idx in 0 1; do
    target=${core_ips[idx]}
    curl --silent --show-error --get --data-urlencode "peer=$target" --max-time 85 http://10.161.15.2:9080/probe > "reference-to-core-$idx.json"
    python3 - "$expected" "reference-to-core-$idx.json" <<'PY'
import json, sys
result = json.load(open(sys.argv[2]))
print(result, flush=True)
assert 'error' not in result, result
assert result['path'] == sys.argv[1], result
assert result['tcp_bytes_each_direction'] == 16 * 1024 * 1024 and result['udp_payloads'] == [64, 512, 1200], result
PY
    python3 "$scripts/probe.py" "${ref_ips[idx]}" | tee "core-to-reference-$idx.json"
done

if [[ "$path" == derp && "$mode" == awg3 ]]; then
    hs nodes list -o json > nodes-before.json
    kill "$core_pid"
    wait "$core_pid" 2>/dev/null || true
    "$core" run -c candidate.json > candidate-restart.log 2>&1 &
    children+=("$!")
    for attempt in $(seq 1 80); do
        if ip -4 addr show dev ts-lab 2>/dev/null | grep -qw "${core_ips[0]}"; then break; fi
        sleep .25
    done
    python3 "$scripts/probe.py" "${ref_ips[0]}" > core-after-restart.json
    hs nodes list -o json > nodes-after.json
    python3 - <<'PYRESTART'
import json
from pathlib import Path

def nodes(path):
    return sorted((entry['id'], entry['name']) for entry in json.loads(Path(path).read_text()))

assert nodes('nodes-before.json') == nodes('nodes-after.json')
PYRESTART
    echo 'Node identity and payload transfer survived restart'
fi

if [[ "$path" == vless-* ]]; then
    test ! -s udp-trace.jsonl
    if [[ "$path" == vless-udp ]]; then
        curl --silent --fail http://10.161.15.2:9080/status > vless-status.json
        python3 -c 'import json; d=json.load(open("vless-status.json")); assert next(iter(d["Peer"].values()))["CurAddr"].startswith("10.161.15.2:")'
        grep -q 'inbound packet connection' vless.log
    else
        grep -q 'outbound connection to 10.161.15.1:443' vless.log
    fi
    grep -q 'method=POST.*path=/machine/map.*remote=10.161.15.1:' headscale.log
    kill "$proxy_pid"
    wait "$proxy_pid" 2>/dev/null || true
    if curl --silent --fail --max-time 7 "http://${ref_ips[0]}:8080/blob" >/dev/null; then
        echo "peer data unexpectedly worked after the VLESS carrier stopped" >&2
        exit 1
    fi
    test ! -s udp-trace.jsonl
    echo 'VLESS peer-data path and fail-closed outage verified'
fi
