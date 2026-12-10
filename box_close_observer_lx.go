package box

import "sync/atomic"

// lx: SPEC 182 — an observer of Box.Close.
//
// The lxd daemon bounds a close of the core that does not return: it needs
// to know when one begins and when it ends. Box.Close reports both to the
// observer installed here — the close from Instance.Close and the one Start
// makes itself when the start fails. Nobody else installs one (libbox,
// boxdd, sing-box run), and with none installed the close runs exactly as
// upstream's: one atomic load.

// CloseObserver is called when Box.Close begins; the returned function is
// called when it returns.
type CloseObserver func() (closed func())

var closeObserver atomic.Pointer[CloseObserver]

// SetCloseObserver installs the process-wide observer of Box.Close; nil
// removes it.
func SetCloseObserver(observer CloseObserver) {
	if observer == nil {
		closeObserver.Store(nil)
		return
	}
	closeObserver.Store(&observer)
}

func closeNotObserved() {}

// observeCloseLx reports the begin of a close and returns the report of its
// end, for a defer in Box.Close.
func (s *Box) observeCloseLx() func() {
	observer := closeObserver.Load()
	if observer == nil {
		return closeNotObserved
	}
	if closed := (*observer)(); closed != nil {
		return closed
	}
	return closeNotObserved
}
