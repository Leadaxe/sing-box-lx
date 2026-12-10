# SPEC: 048 — GVISOR_HANDSHAKE_NIL_CRASH

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|------|----------|
| Type | B (bug) — a race in gvisor, root cause proven by a crash dump from a device and reproduced by a run |
| Status | C (complete) — root cause proven by a crash dump and reproduced by a run; the guard is in the fork submodule, a permanent red/green test. Remaining: stand and field. **Line 1.15 (SPEC 155): gVisor is removed by upstream together with the submodule; the defect class in `tun.Go` was checked in code on 2026-11-05 — absent: the engine (`goEngine`) handles incoming segments on a single goroutine (`postMessage`/`run`), the handshake state is fields of `GoConn` (`handshakeImage`, `handshakeDeadline`), not a separate object that could be zeroed; `GoConn.Close` only posts a message to the engine; `inputSynSent` is protected by the check `conn.dead \|\| conn.state != goTCPSynSent`. Nothing to port** |

A TCP connection that has not reached established crashes the **whole process**
with a nil-pointer panic: `handleConnecting` calls `ep.h.processSegments()` on
an endpoint whose `h` was already zeroed by the closing side. The method gate
checks only the endpoint state, and the state at this moment is still
`connecting`.

The fix is a nil guard on `ep.h` in `handleConnecting`, modeled on the state
check already there. The patch goes into gvisor, that is, the third fork
submodule.

Build tag: none (the fix is unconditional). Scope: **client-only**.

---

## 1. Problem

Report (Telegram, 2026-08-03): a core crash. Crash bundle from a device, core
`1.14.0-lx.19-rc.3`, `go1.26.5, android/arm64`:

```
panic: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation code=0x1 addr=0x0 pc=0x6e9a22279c]

goroutine 287 [running]:
tcp.(*handshake).processSegments(0x0)          ← receiver == nil
    gvisor/pkg/tcpip/transport/tcp/connect.go:534
tcp.handleConnecting(0x6d7422c708)             ← endpoint is NOT nil
    gvisor/pkg/tcpip/transport/tcp/dispatcher.go:152
tcp.(*processor).start(0x6e8db4dbd8, 0x0?)
    gvisor/pkg/tcpip/transport/tcp/dispatcher.go:314
```

The receiver of `processSegments` is nil, the argument of `handleConnecting`
is not. That is, `ep != nil`, but `ep.h == nil`; the panic is on the
dereference of `h.ep.segmentQueue` (`connect.go:534`).

### 1.1 Root cause: the window between `ep.h = nil` and the mutex acquisition in `Close`

`listenContext.performHandshake`, the failed-handshake branch
(`accept.go:317-323`):

```go
ep.mu.Lock()
if !ep.EndpointState().connected() {
    ep.stack.Stats().TCP.FailedConnectionAttempts.Increment()
    ep.stats.FailedConnectionAttempts.Increment()
    ep.h = nil        // ← handshake zeroed
    ep.mu.Unlock()    // ← mutex released
    ep.Close()        // ← Close takes LockUser again
```

Between `ep.mu.Unlock()` and the mutex acquisition inside `Close()` the
endpoint stays in `StateSynSent`/`StateSynRecv`, that is,
`EndpointState().connecting() == true`. In this window the next segment of the
same connection arrives, the dispatcher wakes `handleConnecting` — and it
passes its gate (`dispatcher.go:150`):

```go
if !ep.EndpointState().connecting() {
    ep.mu.Unlock()
    return
}
if err := ep.h.processSegments(); err != nil {   // ← h is already nil
```

The gate checks the **state** but does not check that `h` is still alive. Both
conditions used to coincide; after the zeroing of `h` was moved ahead of
`Close()`, they stopped coinciding.

### 1.2 Both sides of the race are visible in one dump

Goroutine 103038 holds the **same** endpoint `0x6d7422c708` as the panicking
one:

```
goroutine 103038 [sync.Mutex.Lock]:
tcp.(*Endpoint).LockUser(0x6d7422c708)         endpoint.go:689
tcp.(*Endpoint).Close(0x6d7422c708)            endpoint.go:1054
tcp.(*listenContext).performHandshake(...)     accept.go:323
tcp.(*ForwarderRequest).CreateEndpoint(...)    forwarder.go:161
sing-tun.(*gLazyConn).HandshakeContext(...)    stack_gvisor_lazy.go:57
sing-tun.(*gLazyConn).SetReadDeadline(...)     stack_gvisor_lazy.go:137
sing-box/common/sniff.PeekStream(...)          common/sniff/sniff.go:48
route.(*Router).actionSniff(...)               route/route.go:731
route.(*Router).matchRule(...)                 route/route.go:662
protocol/tun.(*Inbound).NewConnectionEx(...)   protocol/tun/inbound.go:564
created by sing-tun.(*TCPForwarder).Forward    stack_gvisor_tcp.go:95
```

The endpoint address matches the argument of `handleConnecting` in the
panicking goroutine 287 — that is, the closing side stands exactly on
`accept.go:323` (`ep.Close()`, the line right after `ep.h = nil`) while the
dispatcher handles a segment of the same connection. The race is not
reconstructed but captured whole.

### 1.3 Why it fires for us specifically

The bug is upstream and does not depend on our delta, but our path widens the
window:

- **The sing-tun lazy mode.** `CreateEndpoint` is called not at the moment of
  SYN but deferred — from `gLazyConn.SetReadDeadline`
  (`stack_gvisor_lazy.go:137`), that is, already from the routing pipeline.
  `performHandshake` blocks on `<-notifyCh` in the sniffer goroutine, not in
  the stack one.
- **Sniffing.** `actionSniff` → `PeekStream` pulls the handshake for the sake of
  the read deadline; the path to `Close()` is longer by the whole router stack.
- **The trigger condition** is TCP that does not reach established (the server
  is silent, RST, timeout) while SYN retransmits continue. After that it is
  timing.

The circumstances at the moment of the crash, from the rest of the dump: 336
goroutines, 156 in `chan receive`, active `LocalDNSTransport.Exchange` and
`URLTestGroup.loopCheck` — checks/reconnects were running, that is, there were
many failed dials.

### 1.4 Blast radius

`ep.h` is dereferenced in `dispatcher.go` five times:

| Line | Context | Under the state gate |
|---|---|---|
| 105 | `ep.h.listenEP` (`deliverAccepted`) | called from `handleConnecting` after `processSegments` |
| 129 | `ep.h.listenEP.waiterQueue.Notify` | the same |
| 152 | `ep.h.processSegments()` | **the crash is here** |
| 155 | `lEP := ep.h.listenEP` | the error branch of the same call |
| 165 | `ep.h.listenEP != nil` | after a successful `processSegments` |

All five are inside one `handleConnecting`, so a single early guard closes them
all at once; separate checks on each line are not needed.

## 2. Evidence

- The crash dump from a device (`1.14.0-lx.19-rc.3`): `processSegments` with a
  nil receiver and a non-nil endpoint.
- In the same dump goroutine 103038 stands on `accept.go:323` with the same
  endpoint address — both sides of the race at the same time.
- The source of the zeroing is single: `grep -n "\.h = " pkg/tcpip/transport/tcp/*.go`
  → `accept.go:321`, `accept.go:346`, `connect.go:175`. The first is the failure
  branch (without synchronously closing the window), the second is success
  (after it the state is already `connected`, the `connecting()` gate does not
  let it in), the third is creation.
- The `handleConnecting` gate (`dispatcher.go:150`) checks only the state; there
  is no `ep.h != nil` check in the file.

### 2.1 Reproduction by a run

The mechanism is not only read off the dump but reproduced on the dependency
itself (`sagernet/gvisor v0.0.0-20250811.0-sing-box-mod.1`, the pin of our
`go.mod`). The test puts the endpoint exactly into the window state —
`StateSynRecv` with `ep.h == nil`, that is, what `performHandshake` leaves
behind between `ep.mu.Unlock()` and the state change inside `Close()` — and
calls `handleConnecting` the way `processor.start` does on an arrived segment:

```go
ep := &Endpoint{}
ep.state.Store(uint32(StateSynRecv))
ep.h = nil
// precondition: EndpointState().connecting() == true
handleConnecting(ep)
```

There are no props: the state passes the regular `connecting()` gate, control
reaches the dereference by itself. The resulting stack matches the crash dump
from the device line by line:

```
tcp.(*handshake).processSegments(0x0)      ← nil receiver
    connect.go:534
tcp.handleConnecting(0xc0000b9c08)         ← endpoint is not nil
    dispatcher.go:152
```

With the guard from §3 (inserted right after the existing state check) the test
is green, `pkg/tcpip/...` builds, `go vet` has no new findings — both existing
ones (`fdbased` under build constraints on darwin, unkeyed fields in
`sack_scoreboard.go`) are pre-existing, checked against an untouched copy.

The run also confirmed the conclusion of table 1.4: one early guard closes all
five dereferences, separate checks on each line are not needed.

## 3. Requirements

- A segment that arrived at an endpoint with an already zeroed `h` is a silent
  no-op with the mutex unlocked, not a panic.
- The guard stands **before** the first dereference of `ep.h` in
  `handleConnecting` and closes all five points from table 1.4.
- Behavior with a live `h` does not change: the handshake is processed as now.
- The patch is set up as a gvisor fork submodule on the `wireguard-go`/`sing-tun`
  scheme (§3.4 of the constitution): a `replace` in `go.mod`, the delta is one
  file, a counter upstream bump of the dependency on a merge is not accepted
  blindly.
- The fork is kept as a **snapshot of the pin, without history** (see §6): the
  full history of `SagerNet/gvisor` is 1.45 GB, it is needed neither for the
  delta nor for porting, and in CI it is cloned on every job.

## 4. Acceptance criteria

- ✅ Unit test: `handleConnecting` on an endpoint with `h == nil` and state
  `StateSynRecv` does not panic. Red/green passed (§2.1); the test lives in the
  fork permanently — `handshake_nil_guard_lx_test.go`, next to the guard.
- ✅ The guard releases `ep.mu`: the test checks `TryLock` after the return,
  otherwise the fix would turn the panic into a deadlock with the closing side
  standing on `LockUser` inside `Close()`.
- ✅ A build of the superproject with the full tag set and the patch in the
  build path; `route`/`daemon`/`libbox` green; `go mod verify` clean, `tidy`
  idempotent.
- Race test under `-race`: a forwarder plus a stream of TCP connects to a
  silent address, closing in parallel — clean.
- Stand: a "black hole" node (accepts SYN, does not answer) plus a stream of
  short TCP connects through TUN with sniffing on; before the fix — a panic,
  after — connections drop normally by timeout. The stand scheme is as in
  [046](../046-DNS_HIJACK_PACKET_LOOP_STALL/SPEC.md).
- Field: confirmation from the reporter on a build with the fix.

## 5. Boundaries

- The cause of the node being unreachable (DPI silent drop, a dead node) is out
  of scope: the core must survive any failed dial without a panic.
- We do not change the sing-tun lazy mode and the sniffing order — they only
  widen the window, they do not create the bug. Turning lazy off would narrow
  the window but not close it.
- An issue to upstream is not promised — the policy of feature 004 (passive
  removal conditions). The addressee is **google/gvisor**, not SagerNet.
  `go.mod` pulls `github.com/sagernet/gvisor`, but that is pure repackaging:
  `rename-module.sh` renames `gvisor.dev/gvisor`, `remove-unused.sh` cuts out
  the unneeded, there are no code changes (the copyright in the files is
  `The gVisor Authors`, Apache 2.0). The race is checked directly in
  `google/gvisor@master`: `dispatcher.go:148-155` and `accept.go:320-326` — both
  sides are in place, line by line as in ours.
  Removal condition: upstream adds a nil guard in `handleConnecting` or closes
  the window on the `performHandshake` side (zeroing `h` under the same mutex
  hold as the state change).
- Connecting gvisor as a submodule is new infrastructure work (the dependency is
  currently pulled by the module directly); the cost of a rebase is estimated in
  PLAN.

## 6. Fork shape and patch porting

The dependency `github.com/sagernet/gvisor` is already a SagerNet fork on top of
Google gvisor, and weighs 1.45 GB against a few megabytes for our current
submodules. A full fork would make every CI clone heavier, so the fork is kept
as a **snapshot**: the repository [Leadaxe/gvisor-lx](https://github.com/Leadaxe/gvisor-lx)
(public, branch `lx`) holds the contents of the pin in one commit without
history, with our patch on top as a separate commit.

All the weight of upstream turned out to be in the history, not in the tree: the
working copy of the pin is **7.3 MB / 712 files**, the snapshot's `.git` is
4.1 MB, that is, the order of our existing submodules. The patch delta is
12 lines of guard + 45 lines of test.

Snapshot invariants:

- **`module github.com/sagernet/gvisor` in `go.mod` is not renamed** —
  otherwise the `replace` would not work and all imports would have to be
  fixed.
- **The pin commit is separate from the patch commit.** The delta is always read
  with one `git show` and ported by copying, not by parsing history.
- **The test travels with the guard** (§2.1) — if the patch is lost in porting,
  the test turns red instead of staying silent.

### 6.1 Porting to a new upstream pin

When upstream raises `sagernet/gvisor` in its `go.mod`:

1. Merge the contents of the new pin into the fork as a new snapshot commit.
2. Apply the patch (one insertion in one function) on top.
3. Run the ported red/green: red before the guard, green after.
4. Move the gitlink in the superproject.

The main risk is not "the patch will not apply" but a **silent rollback**: a
counter upstream bump of the dependency on a merge moves the `replace` away from
our fork, and the patch silently disappears (it builds, the package tests are
green, the crash returns in the field). This is exactly what §3.4 of the
constitution forbids accepting blindly; the third submodule goes into the same
list as `wireguard-go`/`sing-tun`.

### 6.2 Publication order

**The submodule branch is pushed BEFORE the gitlink in the superproject.** The
superproject stores only a SHA; if the commit exists only locally, the checkout
in CI fails with `upload-pack: not our ref` — and all jobs fail at once, with an
apparently healthy superproject. It is fixed by pushing the submodule branch and
`gh run rerun`, not by reissuing commits.

An adjacent pitfall of the same class: **the release tag is cut from the
superproject**, not from the submodule directory — otherwise the tag goes to the
gvisor repository and the release workflow silently does not start. Check:
`git rev-parse <tag>^{}` matches the superproject HEAD.

### 6.3 The token is not embedded in the submodule URL

Bare HTTPS to GitHub in this environment periodically breaks (`Recv failure:
Connection reset by peer`), and a workaround suggests itself — put the token
right into the URL (`https://x-access-token:$(gh auth token)@github.com/...`).
**This should not be done:** one such call leaves a live token in plain text in
three places at once, and two of them are not obvious.

| File | How it gets there |
|---|---|
| `.gitmodules` | `git submodule add` writes the used URL there — **and the file is committed** and goes to the public repository |
| `.git/config` | the submodule record in the superproject |
| `.git/modules/submodules/<name>/config` | git copies the URL into the submodule's nested config |

The first is a direct leak of a secret into history. The second and third are
not versioned, but the token stays on disk in the open and is substituted into
every fetch/push. The third is especially easy to miss: the submodules sit one
level deeper than `.git/modules/*/config`, so a scan with that pattern does not
see them.

**The right way** is to set up access once, outside the URL: a credential helper
(`gh auth setup-git`) or an SSH remote. Then `git submodule add` gets a clean
`https://github.com/...`, and there is nothing to clean afterwards.

If an inline token was used anyway, clean **all three** places:

```bash
git config -f .gitmodules submodule.submodules/<name>.url https://github.com/<owner>/<repo>
git add .gitmodules   # submodule add manages to stage the dirty version before the fix
git config submodule.submodules/<name>.url https://github.com/<owner>/<repo>.git
git -C submodules/<name> remote set-url origin https://github.com/<owner>/<repo>.git
```

Check (the pattern covers both levels of `modules`):

```bash
grep -n "x-access-token\|gho_\|ghp_" .git/config .git/modules/*/config .git/modules/submodules/*/config
```

A token that was exposed is considered compromised and is revoked on the GitHub
side — cleaning the files does not replace this.
