package wireguard

// lx: SPEC 020, 030, 070, 097, 106 — the state of the endpoint's life cycle, its
// Start against Close, and Close.

import (
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/control"
	E "github.com/sagernet/sing/common/exceptions"
)

type lifecycleLx struct {
	tunnel tunnelOpsLx
	flows  flowsLx
	// detourNodes are the nodes the detour may lead through, by tag (SPEC 212,
	// 223). prefersIPv6 is set before them: IPv4 has no precedence.
	detourNodes atomic.Pointer[map[string]adapter.Outbound]
	prefersIPv6 bool
	// resumeErrHook stands in for a socket that cannot be reopened. Tests only.
	resumeErrHook func() error
	// networkLosses counts the events after which the sessions made before are of
	// no use: a pause of the network, and a change of the interface under a
	// sleeping endpoint. It is counted in the callback itself; openLinkLx acts
	// on it. lossesSeen is written under stateAccess.
	networkLosses atomic.Uint64
	lossesSeen    atomic.Uint64
	// openedAt is the moment of the last opening after a loss, openedOn the default
	// interface of that and of every reopening. Guarded by stateAccess.
	openedAt time.Time
	openedOn *control.Interface
	// startedPaused: the tunnel was started while the network was paused, and the
	// pause goes on (SPEC 226, endpoint_no_route_lx.go).
	startedPaused atomic.Bool
	// lossCheckPending keeps a series of events at one goroutine.
	lossCheckPending atomic.Bool
	// SPEC 020 idle-suspend state. lastActivity is the unix-nano timestamp of the
	// last dial through this endpoint, stamped at PostStart and on every dial entry.
	// idleAsleep is true while the endpoint is Down due to idle-suspend (distinct
	// from a deliberately-stopped endpoint, which has started=false and
	// idleAsleep=false, so it fast-paths out of resumeOnDial and is never
	// idle-woken). resumeMu serialises the idle tick's suspend decision against a
	// dial's wake.
	lastActivity atomic.Int64
	idleAsleep   atomic.Bool
	// lx: SPEC 020 — asleep because upstream's on_demand asked (endpoint_ondemand_lx.go)
	onDemandAsleep   atomic.Bool
	onDemandWanted   atomic.Bool // on_demand wants it asleep, see suspendOnDemand
	onDemandRetrying atomic.Bool
	resumeMu         sync.Mutex
	// listenMode marks an endpoint with listen_port (inbound peers may connect at
	// any time). It has no dial path to wake it, so idle-suspend must skip it —
	// suspending would silently drop remote peers with no recovery.
	listenMode bool
	// torndown is true while the endpoint is at SPEC 020 level 3: asleep AND its
	// device + gVisor netstack released. It coexists with idleAsleep (a torn-down
	// endpoint is still "asleep by idle"); the difference is the wake path —
	// rebuild instead of Up. sleepSince is the unix-nano moment it fell asleep,
	// the clock lx.wg.idle.teardown counts from (NOT the dial clock: the teardown
	// window is "how long it has been sleeping", independent of which threshold
	// put it to sleep). Both guarded by resumeMu.
	torndown   atomic.Bool
	sleepSince atomic.Int64
	// lastTransferSum is the device rx+tx total seen by the previous suspend
	// decision. Established flows never re-enter the dial path (traffic goes
	// app→conn→netstack→device), so the dial-based activity clock alone would
	// suspend an endpoint mid-transfer; any movement of this counter refreshes
	// the clock instead. Guarded by resumeMu (only the tick reads/writes it).
	lastTransferSum uint64
	// SPEC 097 lazy build. lazy: the device is not built at start but by the
	// first dial (lx.wg.idle.lazy_build, never for listen-mode). neverBuilt marks a
	// lazy endpoint whose device has never existed; building is set while a
	// rebuild (budget wait included) runs under resumeMu. budget is the per-box
	// build budget, nil when neither lx.wg.idle.lazy_build nor lx.wg.idle.build_max is
	// set. dialsInFlight counts dial entries (DialContext, ListenPacket,
	// WritePackets) still running, so a budget eviction never tears a device out
	// from under a dial that already passed the wake. budgetTransferSum is the
	// rx+tx total at the budget's previous liveness sample (guarded by resumeMu).
	lazy              bool
	neverBuilt        atomic.Bool
	building          atomic.Bool
	budget            *BuildBudget
	dialsInFlight     atomic.Int32
	budgetTransferSum uint64
	// SPEC 106 manual switch: while set, the endpoint is held asleep and every
	// dial is refused. Written under resumeMu, read lock-free on the dial path.
	disabled atomic.Bool
	// nodeSockets counts the sockets other WG/AWG endpoints keep open through this
	// one (SPEC 210). It does not fall asleep under them.
	nodeSockets atomic.Int32
	// socketDials are the dials of this endpoint's own socket through a detour
	// (SPEC 210), see TeardownForBudget.
	socketDials adapter.SocketDialGate
	// closing is set at the top of Close (before resumeMu) so an in-flight
	// resumeOnDial wake aborts instead of starting a fresh device rebuild that
	// Close would then have to wait out. SPEC 030 fast shutdown.
	closing atomic.Bool
}

// beginStartLx opens a stage of Start; done means that the stage has nothing
// for upstream's body. release is to be deferred while the body runs.
//
// SPEC 070 — the stages are serialised against Close. The daemon waits for the
// start to end before it closes the box, but a program that embeds the box may
// still call Box.Close during Box.Start. resumeMu makes each stage atomic with
// respect to Close, the same discipline every runtime transition follows, and
// the closing gate refuses to start a tunnel the pending Close would tear down
// at once. A stage is bounded work, so a Close waiting here is waiting
// microseconds, not on the network.
//
// SPEC 097 — the Started stage has no work here, so it takes no lock. By
// then a lazy endpoint may be waiting on the build budget under resumeMu, and
// the start of the box would wait with it. With a manager that ran the stage
// under its own lock it was a deadlock (field: 50 lazy endpoints, build_max 5).
func (w *Endpoint) beginStartLx(stage adapter.StartStage, scope *adapter.Scope) (release func(), done bool, err error) {
	if stage == adapter.StartStateStarted {
		if w.closing.Load() {
			return nil, true, os.ErrClosed
		}
		return nil, true, nil
	}
	w.resumeMu.Lock()
	if w.closing.Load() {
		w.resumeMu.Unlock()
		return nil, true, os.ErrClosed
	}
	// Before the lazy branch, so that an endpoint never built is closed as well.
	if stage == adapter.StartStateInitialize {
		scope.Add(w.Close)
	}
	if stage == adapter.StartStateStart { // the network namespaces are up
		err = w.watchBindUpdates(scope)
		if err != nil {
			w.resumeMu.Unlock()
			return nil, true, err
		}
	}
	if w.lazy {
		defer w.resumeMu.Unlock()
		return nil, true, w.startLazy(stage)
	}
	return w.resumeMu.Unlock, false, nil
}

// Close releases the tunnel. Idempotent.
func (w *Endpoint) Close() error {
	// SPEC 030 — signal a pending close BEFORE contending for resumeMu, so an
	// in-flight resumeOnDial wake sees it and gives up instead of starting a full
	// rebuild that this Close would then block on.
	w.closing.Store(true)
	w.budget.Notify() // SPEC 097 — a build of ours waiting on the budget sees closing and gives up
	// SPEC 020 — box.Close tears endpoints down BEFORE the router stops the idle
	// tick. Take resumeMu so an in-flight tick decision finishes first, and clear
	// the flags under it so any later tick short-circuits on !started.
	w.bindAccess.Lock() // upstream: serialize with updateBind (InterfaceUpdated)
	w.resumeMu.Lock()
	w.started.Store(false)
	w.idleAsleep.Store(false)
	w.torndown.Store(false)
	w.budget.Release(w) // SPEC 097
	w.resumeMu.Unlock()
	w.bindAccess.Unlock()
	return E.Errors(w.tunnel.Close())
}
