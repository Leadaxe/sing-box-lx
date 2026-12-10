# 012 — PROBE: instrumentation of the download copy (`LX_CONN_TRACE`)

> 🌐 Русская версия: **[PROBE.ru.md](PROBE.ru.md)**.

The goal of the probe is to tell apart, **from inside the core**, the place where download gets stuck for a zombie connection,
which a synchronized pcap localized but could not break down (see [SPEC.md](SPEC.md),
section "Caveats on rigor"). The pcap showed: 777B arrived in the kernel on `wlan0` and did not
reach the application on `tun0`. The probe answers the question **where exactly** on the path
`remoteConn → conn`.

The whole artifact: [instrumentation.patch](instrumentation.patch).

---

## What we probe

`route/conn.go` → `connectionCopy(ctx, source, destination, direction, …)`:

- the download goroutine is started by the line `go m.connectionCopy(ctx, remoteConn, conn, true, …)`
  → `source = remoteConn` (upstream, already **decrypted** reality/vless),
  `destination = conn` (the application's gVisor tun socket), `direction = true`.
- the body: `bufio.CopyWithIncreateBuffer(destination, source, …)` (sing v0.8.10) —
  a bare Read→Write without a read deadline.

The probe counts **separately**:
- `read`  — bytes returned by `source.Read` (for download: the plaintext the proxy managed to decrypt and hand out);
- `write` — bytes accepted by `destination.Write` (for download: what actually went into the application's tun socket).

---

## How to read the output

The log is at **INFO** level (visible at any production log.level). Two forms:

```
lx-trace download tick#<k>: read=<N> write=<M>                       ← periodically, WHILE copy is alive
lx-trace download final:    read=<N> write=<M> err=<...> timeout=<bool>   ← once, when copy returns
```

`tick#k` is printed once per period (see below) — it is a snapshot DURING the hang, made
for the hanging zombie. `final` is the result on close/unstick. Both lines are read with one
table. The `upload` direction is logged symmetrically.

Reading for a zombie connection (download, ↓0 on tun0):

| Snapshot | Where it is stuck | Interpretation |
|---|---|---|
| `read=0 write=0` | **above** copy | the proxy (reality/vless) did not hand out A SINGLE decrypted byte, although the pcap showed encrypted 777B → a decryption/framing defect, NOT in `connectionCopy` |
| `read>0 write=0` | **the write into tun** | bytes from upstream were read, but not written/not flushed into the gVisor tun socket → confirms the SPEC hypothesis "stuck in `remoteConn→conn`" |
| `read>0 write>0` | copy was moving | look at `err`/`timeout` — copying was progressing, the cause is in the completion/lag, not in the stuck itself |

The key to the pcap fork: the wrapper sits on the **decrypted** `remoteConn`, so
`read` is plaintext. `read=0` with encrypted traffic present in the pcap removes the suspicion
from `connectionCopy` and moves the investigation up the stack (the proxy layer).

---

## Mechanics (why the wrapper intercepts and is not bypassed)

The wrapper `lxTraceConn` (`route/conn_trace_lx.go`) embeds `net.Conn`, counts bytes
in `Read`/`Write`, and **deliberately does NOT implement** `Upstream()` / `ReaderReplaceable()` /
`WriterReplaceable()` / `SyscallConn()`. This is critical — otherwise it would be bypassed:

1. **`N.UnwrapCountReader`** (sing `common/network/counter.go`) unwraps a wrapper
   only if it implements `ReaderWithUpstream` **and** `ReaderReplaceable()==true`.
   Without them the unwrapping stops at `lxTraceConn` → its `Read` stays in the chain.
2. **`copyDirect`** (sing `common/bufio/copy_direct.go`) enables zero-copy `splice`
   only with `SyscallAvailableForRead/Write` (needs `syscall.Conn`). Go's forwarding of an
   embedded `net.Conn` does NOT give the wrapper `SyscallConn()` → `copyDirect` returns
   `handed=false` → copying goes the buffered way through the wrapper's `Read`/`Write`.

Result: under the trace the counters **are guaranteed** to see the whole stream. The price — for the duration of
diagnostics zero-copy splice is lost (copying is forced to be buffered). That is why the
probe sits behind an env gate and is NOT for permanent use.

---

## Gate and overhead

`LX_CONN_TRACE` (`route/conn_trace_lx.go`, `sync.OnceValue` → `time.Duration` = tick period):
- `""`, `"0"`, `"false"` → off: wrappers are **not put** into the copy chain at all,
  the ticker is not started, the copy path and the close behavior do not change, overhead is zero;
- `"1"`, `"true"` → on with the default tick period of **5s** (`lxConnTraceDefaultTick`);
- a duration (`"3s"`, `"500ms"`, `"10s"`) → on with that tick period;
- an unrecognized non-empty value → on with the default period (fail-open).

The tick runs in a separate goroutine per copy direction; it stops
through `defer close(stop)` when `connectionCopy` returns. The counters are atomic
(checked with `go test -race`).

---

## How to build and run

1. Apply the artifact to a clean release tree (`route/conn.go` + a new file):
   ```
   git apply SPECS/TASKS/012-TCP_DOWNLINK_STALL_ZOMBIE_CONNS/instrumentation.patch
   # or by hand: the diff for conn.go + create route/conn_trace_lx.go from the tail of the patch
   ```
   (at the time of writing the probe already lies in the working tree: `M route/conn.go`,
   `?? route/conn_trace_lx.go`.)
2. `gofmt -l route/conn.go route/conn_trace_lx.go` → must be empty (the lx rule).
   `go build ./...` and `go vet ./route/` → pass.
3. Build the lx core for the device (the usual LxBox/gomobile build flow).
4. On the CPH2411 set the core env `LX_CONN_TRACE=1`, run the WhatsApp/Telegram repro.
5. Take the core log via `/logs?source=core` (on the CPH2411 stderr→/dev/null), look for
   the lines `lx-trace download:` for the zombie connection.

---

## Caveats

1. The probe changes timings (the buffered path instead of splice) — it is diagnostic, not for
   permanent use. Outside the gate the code is untouched.
2. `lxTraceConn` (as a `net.Conn` wrapper) does not forward `N.WriteCloser.CloseWrite()`
   → under the trace half-close degrades into a full `Close()`. It does not affect diagnostics;
   one more reason not to keep `LX_CONN_TRACE` on in production.
3. **The moment of logging — two forms, and why both are needed.** The `final` log sits at the tail
   of `connectionCopy`, AFTER `CopyWithIncreateBuffer` returns. And for a hanging zombie
   copy does NOT return — it is blocked on `Read` (that is the point of the bug). Therefore:
   - `final` for a hanging zombie **will not come out** until the connection unsticks (observed
     ↓0→↓2820) or is torn down (manual close / `DELETE /connections` / reopening).
   - to see the stuck AT THE MOMENT of the hang, a **periodic `tick#k`** was added (once per
     `LX_CONN_TRACE` period, default 5s): it prints the current `read`/`write` while copy
     is alive. For a hanging zombie we will see a series `tick#1 read=… write=0`, `tick#2 …` — this is
     direct evidence of being stuck over time, without having to break the connection.
   - on the fork `read=0` vs `read>0,write=0` both forms answer the same; `tick`
     just shows it earlier and without manual intervention.
