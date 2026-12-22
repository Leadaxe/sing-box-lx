# Stand for balancer stickiness

> 🌐 Русская версия: **[README.ru.md](README.ru.md)**.

The stand checks a `urltest` group with `mode: balancer` on live connections: which node it takes each
name through and how it shifts the sticky choice after refusals. The scenarios come from the table in
[ALGORITHM_BALANCER §7](../../SPECS/TASKS/019-URLTEST/ALGORITHM_BALANCER.md#7-scenario-checks),
including the move of a whole site (`base_domain`, scenarios 39–44).

Everything runs in a separate network (network namespace `stick`) on its own loopback. The internet is
not needed; the stand does not touch the host's network, firewall or DNS. It needs Linux, root
(`ip netns`), `lua`, `curl` and `uhttpd` or `busybox httpd`.

```bash
export BIN=/path/to/sing-box     # built with LX_TAGS; default bin/sing-box next to the scripts
export WORK=/path/to/workdir     # configs and logs; default .stand/ (gitignored)
cd lx-test/urltest-sticky
sh run-scenario.sh scenarios/39-site-one-host-moves.sc
STICKY_OVERRIDE='base_domain|dest_ip' sh run-scenario.sh scenarios/41-site-two-hosts-conflict.sc
STICKY_OVERRIDE=default sh run-scenario.sh scenarios/40-site-host-dead-everywhere.sc   # no sticky_hash in the config
sh stand.sh down    # clean up after an interrupted run; run-scenario.sh cleans up after itself
```

> ⚠️ `run-scenario.sh` deletes the whole `WORK` directory at the start of a run. Give it a directory of
> its own.

The expected result is not wired into a scenario: compare the output with the scenario's trace in the
algorithm by eye. An output line is the request number, the name, the nodes in order with their outcome,
and the total:

```
  3  auth.example.com   via: n3:refused n1:ok                -> ANSWER
```

## Layout

- **Nodes** are one server core process. Each node has two inbounds on loopback: `socks` (`s1..s3`, ports
  11001..11003) and `vless` without TLS (`v1..v3`, 12001..12003).
- **The client** is a second core process: `mixed` on `127.0.0.1:7890`, the group `bal` (`urltest`,
  `mode: balancer`), the probe `http://probe.test:8080/`, the `api` service on `127.0.0.1:9090`. The group
  is checked once an hour, so that scheduled checks do not interfere with a scenario.
- **The destination** is an HTTP server in the same network on `127.0.0.1:8080`. The name reaches the core
  as a domain (`curl -x http://127.0.0.1:7890 http://NAME:8080/`); the server replaces the address with a
  `route-options` rule, DNS is not needed.
- **A name refused on a node**: for a "name × node" pair the server sets destination port 9 (closed)
  instead of 8080, so the node's own server refuses. The kind of refusal depends on the protocol, see the
  table below.
- **The node of a connection** is visible in the server log: `inbound connection to NAME:` with the
  inbound tag `sK`/`vK`. The script counts the log lines before and after a request, so it sees both the
  refusals and the retry.

| Node protocol | What the client gets | What the group does |
|---|---|---|
| `socks` | the "connection refused" code — an explicit refusal | retries on the neighbouring node within the same request (`n1:refused n2:ok`) |
| `vless` | the stream closed without a byte — an implicit refusal | does not retry; the shift comes after a second close and an answer through this node to another key (scenarios 05, 43) |

## Scenarios

A scenario is a text file with one command per line; the header of `run-scenario.sh` describes the
language. Lines `row NAME s1 s2 s3` set the matrix "name × node → `ok`/`X`". It can change between
requests: the server rereads its config on SIGHUP, the client and its memory stay as they were.

`rowh NAME home=X other=ok site=HOST` sets a row relative to the node HOST landed on after `home HOST`:
the number of that node depends on the hash of the key.

| File | What it checks |
|---|---|
| `00-probe` | every name answers through every node |
| `01` | key `domain`: the shift of one name |
| `02` | key `domain`: a name with no answer on any node |
| `03` | key `domain`: the other names are not affected |
| `05` | key `domain`: a close without a byte on `vless` |
| `39` | scenario 39: one host is refused, the site moves |
| `40` | scenario 40: a host with no answer on any node, the site stays |
| `41` | scenario 41: a conflict of two names and the cap on moves |
| `42` | scenario 42: a name's own shift, then the site moves |
| `43` | scenario 43: a close without a byte on `vless` |
| `44a`, `44b` | scenario 44: pools of one and of two nodes |
| `90-tick-probe` | whether the scheduled check of the group runs: `interval` 1 minute, 150 s of silence |

## Pitfalls

> ⚠️ Without a default route in the separate network the core logs `missing default interface`, decides
> there is no network and stops its timers. The scheduled check of the group does not run while the manual
> one (`sing-box api group urltest bal`) does, and the stand shows a fault the core does not have.
> `stand.sh up` sets `ip route add default dev lo` itself; when you build the network by hand, add it right
> after `ip link set lo up`.

- The hash of a key is stable between runs, so a name starts from the same node every time.
- For a static linux/arm64 build drop `with_naive_outbound` and `with_purego` from `LX_TAGS`.
- `stand.sh down` stops the processes of the stand and removes its network.
