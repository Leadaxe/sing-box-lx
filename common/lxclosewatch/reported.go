package lxclosewatch

import "sync"

// The lxd daemon ends its process when a core close does not return
// (SPEC 182), but not before the watchdogs have written what
// they know: the goroutine dump is the only trace of the hang. Reported tells
// it when that has happened.
//
// The box-level and the endpoint-level watchdog are nested, and the inner
// one is armed later, so it fires later: the first report alone is not
// enough. The condition is that a watchdog has fired and none of those still
// armed is unreported.

var reports struct {
	access sync.Mutex
	// armed maps every armed watchdog to whether its fire has finished.
	armed   map[*Watchdog]bool
	waiters map[*reportWaiter]struct{}
}

type reportWaiter struct {
	fired bool
	done  chan struct{}
}

// Reported returns a channel that is closed once, after this call, a
// watchdog has fired and every watchdog armed at that moment has finished
// writing its report. cancel releases the subscription; the channel is never
// closed after it.
func Reported() (reported <-chan struct{}, cancel func()) {
	waiter := &reportWaiter{done: make(chan struct{})}
	reports.access.Lock()
	if reports.waiters == nil {
		reports.waiters = make(map[*reportWaiter]struct{})
	}
	reports.waiters[waiter] = struct{}{}
	reports.access.Unlock()
	return waiter.done, func() {
		reports.access.Lock()
		delete(reports.waiters, waiter)
		reports.access.Unlock()
	}
}

func trackArmed(w *Watchdog) {
	reports.access.Lock()
	defer reports.access.Unlock()
	if reports.armed == nil {
		reports.armed = make(map[*Watchdog]bool)
	}
	reports.armed[w] = false
}

// trackStopped removes a watchdog whose pass has returned. A report already
// written by another watchdog may now be the last one outstanding.
func trackStopped(w *Watchdog) {
	reports.access.Lock()
	defer reports.access.Unlock()
	delete(reports.armed, w)
	notifyReportedLocked()
}

// trackFired marks the fire of w finished; wrote says it wrote a report (a
// fire that found nothing pending writes none).
func trackFired(w *Watchdog, wrote bool) {
	reports.access.Lock()
	defer reports.access.Unlock()
	if _, armed := reports.armed[w]; !armed {
		// Stopped while the fire ran: its pass has returned.
		return
	}
	reports.armed[w] = true
	if wrote {
		for waiter := range reports.waiters {
			waiter.fired = true
		}
	}
	notifyReportedLocked()
}

func notifyReportedLocked() {
	if len(reports.armed) == 0 {
		// Every watched pass has returned: the close is returning, not hung.
		return
	}
	for _, finished := range reports.armed {
		if !finished {
			return
		}
	}
	for waiter := range reports.waiters {
		if waiter.fired {
			close(waiter.done)
			delete(reports.waiters, waiter)
		}
	}
}
