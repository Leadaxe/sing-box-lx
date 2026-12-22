# PLAN: 060 — TLS_FRAGMENT_AUTO_ON_DETOUR (`lx.sniff_guard`)

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

**Feature:** [019-SNIFF_GUARD](../../FEATURES/019-SNIFF_GUARD/FEATURE.md) · spec — [SPEC.md](SPEC.md) · steps — [TASKS.md](TASKS.md)

How the SPEC maps onto code: packages, contracts between them, order of waves. The behavior is
described in the SPEC and the FEATURE; this file holds only what several executors need so that
their types do not diverge.

## Contents

- [1. Package layout](#1-package-layout)
- [2. `option` contract (fixed; wave 1 implements it letter for letter)](#2-option-contract-fixed-wave-1-implements-it-letter-for-letter)
- [3. `common/lxsniffguard` contract (names are fixed, internals belong to wave 1)](#3-commonlxsniffguard-contract-names-are-fixed-internals-belong-to-wave-1)
- [4. Waves](#4-waves)
- [5. General rules for executors](#5-general-rules-for-executors)

## 1. Package layout

| What | Where | Kind |
|---|---|---|
| `lx.sniff_guard` config: parsing, validation, canonicalization, resolved types | `option/lx_sniff_guard.go` (+ test), one field in `LXOptions` and one in `LXResolved` in `option/lx.go` | new file + `// lx:` insertion |
| Label store, pending pairs, personal refusal, windows, decision, handshake mark | new package `common/lxsniffguard` | new package |
| Facts about nodes and carriers from the config (SNI match, support, fingerprint, encryption) | `box_lx.go` + `common/lxsniffguard` | lx file |
| Outbound wrapper: dial retry | `adapter/outbound` (lx file + one line in `registry.go`) | new file + insertion |
| TLS hook: ClientHello shape by decision | `common/tls` (lx file + insertion in `ClientHandshake`) | new file + insertion |
| Writer of the `tls.delay` method | `common/tls` or `common/lxsniffguard` | new file |
| QUIC seams | existing: `common/lxdatagram`, `protocol/masque`, `protocol/trusttunnel`, `transport/v2rayxhttp`, `transport/wireguard` | edit of lx code |
| `persist` | bucket in `experimental/cachefile` | insertion |

Dependencies: `common/lxsniffguard` imports `option`, `adapter`, `log`; it does **not** import
`common/tls` or `common/lxdatagram` (both import it). The "core socket" flag is passed ready-made
by the caller in `Path`.

## 2. `option` contract (fixed; wave 1 implements it letter for letter)

```go
// option/lx_sniff_guard.go
const (
    LXSniffGuardNever   = "never"
    LXSniffGuardClean   = "clean"
    LXSniffGuardSuspect = "suspect"

    LXSniffGuardTLSRecordFragment = "record_fragment"
    LXSniffGuardTLSFragment       = "fragment"
    LXSniffGuardQUICDecoy         = "decoy_first_byte"
    LXSniffGuardDelay             = "delay" // shared by tls and quic
    LXSniffGuardOff               = "off"

    LXSniffGuardDirect   = "direct" // map key for the direct path
    LXSniffGuardWildcard = "*"
)

// LXSniffGuardResolved is lx.sniff_guard with defaults applied.
// Zero value = no block = feature off.
type LXSniffGuardResolved struct {
    SNIMismatchOnly bool     // true unless nodes.sni_mismatch: false
    OutboundTypes   []string // nil = no filter
    Override        bool
    TLS             LXSniffGuardSectionResolved
    QUIC            LXSniffGuardSectionResolved
}

type LXSniffGuardSectionResolved struct {
    Method  string        // "" = off
    Delay   time.Duration // 300ms if the key is absent
    Persist bool
    // DetourTypes is the final map: the default (direct, ssh, socks = clean; "*" = suspect),
    // overlaid by the block's shared map, overlaid by the section's map.
    DetourTypes map[string]string
}

func (r LXSniffGuardResolved) Enabled() bool                    // at least one section has a method
func (r LXSniffGuardResolved) CoversType(outboundType string) bool // outbound_type filter
func (s LXSniffGuardSectionResolved) Enabled() bool
func (s LXSniffGuardSectionResolved) StartState(carrierType string) string // never|clean|suspect; "direct" is the direct path
```

`LXResolved` gets the field `SniffGuard LXSniffGuardResolved`, and `LXOptions` gets the field
`SniffGuard *LXSniffGuardOptions` with the tag `sniff_guard`. The old `QUICSniffDecoy` is not
touched in wave 1: wave 3 removes it, leaving a guard for the removed key modeled on
`LXRemovedAWGMasquerade` with a hint pointing to `lx.sniff_guard.quic`.

Checks that need the build registries or neighboring sections (unknown type in a map, `persist`
without `cache_file`) do not live in `option`; they live in `box_lx.go` (wave 2), in the place of
`checkSniffDecoyDetourTypes`.

## 3. `common/lxsniffguard` contract (names are fixed, internals belong to wave 1)

```go
type Proto uint8 // ProtoTLS, ProtoQUIC

// Path is where the dial went. Direct means a core socket under conn. Otherwise the carrier
// by the adapter.CarrierRecord entry; an empty CarrierTag with !Direct = unknown path (no
// protection, no label).
type Path struct {
    Direct      bool
    CarrierType string
    CarrierTag  string
}

// NodeInfo and CarrierInfo are computed once at load from the typed options.
type NodeInfo struct {
    Type        string
    SNIMismatch bool // right to move the label; otherwise only a personal refusal
}
type CarrierInfo struct {
    Type        string
    Fingerprint string // type|address|port, for persist
    Encrypted   bool   // false: socks, http without TLS — reset on network change, not written to the cache
}

type Config struct {
    Policy   option.LXSniffGuardResolved
    Nodes    map[string]NodeInfo    // only nodes that passed nodes; others are not in the map
    Carriers map[string]CarrierInfo // by tag
    Cache    Cache                  // nil = persist off
    Logger   logger.Logger
    Now      func() time.Time       // for tests
}

type Cache interface {
    LoadSniffGuard() map[string]CacheEntry        // key "tag|proto"
    StoreSniffGuard(key string, entry CacheEntry) error
}
type CacheEntry struct{ Fingerprint, State string }

func New(config Config) *Guard          // nil if Policy is not Enabled
func FromContext(ctx context.Context) *Guard // service.FromContext; nil-safe in all methods
func (g *Guard) Node(tag string) *Node  // nil for a node outside nodes
func (g *Guard) NetworkChanged()        // reset of local keys, pairs and refusals on them

// Dial is a retry around one dial of a node. do is called once or twice with a ctx that
// carries the Attempt; the second time with the opposite decision, if the SPEC allows it.
func (n *Node) Dial(ctx context.Context, do func(ctx context.Context) error) error

// Handshake side.
func AttemptFromContext(ctx context.Context) *Attempt // nil = the hook does not intervene
type Decision struct {
    Protect  bool
    Method   string
    Delay    time.Duration
    Override bool
}
// Decide is called by the layer that performs the handshake, once per handshake.
// applicable=false means the method does not apply to this node, or the node made an explicit
// choice with override=false: the decision is "not applied" and the outcome does not go to the pair.
func (a *Attempt) Decide(proto Proto, path Path, applicable bool) Decision

// For seams without a shared dial.
func (n *Node) Peek(proto Proto, path Path) Decision                 // AmneziaWG: no mark
func (n *Node) Report(proto Proto, path Path, protected, ok bool)    // hysteria2/tuic: 30 s window
```

`Node.Dial` judges the outcome of an attempt by the error returned from `do`, but only if
`Decide` was called with `applicable=true` during that call. The outcome cannot be judged by the
error of the handshake itself: a TLS connection redirected to a live host with `insecure`
completes the handshake and fails later, on the first protocol request.

The relay fingerprint is checked when the cache is loaded: within one box the config does not
change, and a new config is a new box (the wave 2 executor confirms this in the apply code and
reports if it is not so).

## 4. Waves

| Wave | Executors | What | Owned files |
|---|---|---|---|
| 1 | A ‖ B ‖ D | A: `option`; B: `common/lxsniffguard`; D: documentation draft | A: `option/lx_sniff_guard*.go`, `option/lx.go`, `option/lx_test.go`; B: `common/lxsniffguard/**`; D: `docs-lx/lx-config*.md`, `docs-lx/lx-changelog.md` |
| 2 | C | wrapper, wiring into box, `persist`, network change, TLS hook, `delay` writer, removal of `DialedThroughDetour` from eight protocols | `adapter/outbound`, `box_lx.go`, `common/tls`, `experimental/cachefile`, `protocol/*/outbound.go` (TLS field) |
| 3 | E | QUIC seams onto the store, `quic.delay`, removal of the decoy policy and the `quic_sniff_decoy` key | `common/lxdatagram`, `protocol/masque`, `protocol/trusttunnel`, `transport/v2rayxhttp`, `transport/wireguard`, `option/lx.go` |
| 4 | review | diff review, build with `LX_TAGS` and without tags, tests of the affected packages, `sing-box check` | — |

Waves 2 and 3 run one after the other: both touch `protocol/masque/outbound.go` and
`protocol/trusttunnel/outbound.go`, and the tree is shared. The stands from SPEC §6 (loopback
Xray, direct path) run after wave 4, separately and with the owner's word: these are network runs.

## 5. General rules for executors

- The tree is shared and holds other people's uncommitted edits (renaming of SPEC 151 → 060 links
  in comments and documents). Do not commit, do not `stash`, `checkout`, `reset`, or use
  worktrees. Edit only your owned files; if an edit in someone else's file is needed, write it in
  the report.
- New code goes in new files; insertions into upstream files use `// lx:begin SPEC 060` /
  `// lx:end SPEC 060` blocks or a one-line `// lx: SPEC 060`. Do not copy foreign code.
- Code and comments are in English, in upstream style; run `gofmt` on your files.
- All the logic first, tests last; run only the tests of your packages, with output piped to
  `| tail`. Go comes from `go.version` (`GOTOOLCHAIN`), ldflags `-checklinkname=0`, tags from
  `make -f Makefile.lx lx-print-tags`. Do not run full runs or linters. Do not touch the network.
- Report: changed files by kind (new package / `// lx:` insertion / wiring), what was checked and
  how, deviations from the SPEC and PLAN with the reason, open questions.
