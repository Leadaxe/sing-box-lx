//go:build with_lxd && windows

package lxd

import (
	"context"
	"os"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"

	"golang.org/x/sys/windows/svc"
)

// ServiceBody is the daemon as the SCM handler runs it: until ctx is
// cancelled or it fails on its own.
type ServiceBody func(ctx context.Context) error

// IsWindowsService reports whether the SCM started this process.
func IsWindowsService() bool {
	service, err := svc.IsWindowsService()
	return err == nil && service
}

// RunService hands the process to the SCM (SPEC 103 §2.10). Without it the
// SCM gives up on the start after its timeout (error 1053). prepare runs
// inside the handler — daemon.json, the log, the self-check, the working
// directory — and returns the body; a prepare error stops the service with
// exit code 1, which the SCM records and the recovery actions act on.
func RunService(prepare func() (ServiceBody, error)) error {
	return svc.Run(windowsServiceName, &serviceHandler{
		prepare:  prepare,
		limit:    serviceStopLimit,
		interval: serviceStopInterval,
	})
}

const (
	// serviceStopLimit bounds a stop. A close of the core is bounded by its
	// own deadline (SPEC 182); a stop may first wait for an apply that closes
	// a core of its own, so two of them fit.
	serviceStopLimit = 2*coreCloseHardLimit + 5*time.Second
	// serviceStopInterval is how often a stop in progress is reported again;
	// each report allows the SCM to wait for serviceStopHint more.
	serviceStopInterval = 3 * time.Second
	serviceStopHint     = 15 * time.Second
	// serviceExitWait is how long exitDaemon leaves the handler to report
	// Stopped and end the process.
	serviceExitWait = 5 * time.Second
)

// serviceStopping is set once the SCM asked for a stop; serviceStopForced
// then carries exitDaemon's exit to the handler.
var (
	serviceStopping   atomic.Bool
	serviceStopForced = make(chan struct{}, 1)
)

// exitDaemon ends the process when a core did not close in time (SPEC 182).
// While the service is being stopped the exit goes through the handler, which
// reports Stopped: a process that ends without it is a failure to the SCM, and
// the recovery actions would start again the service somebody has just stopped.
func exitDaemon(code int) {
	if serviceStopping.Load() {
		select {
		case serviceStopForced <- struct{}{}:
		default:
		}
		time.Sleep(serviceExitWait)
	}
	os.Exit(code)
}

type serviceHandler struct {
	prepare  func() (ServiceBody, error)
	limit    time.Duration
	interval time.Duration
}

// Execute reports StartPending, prepares, starts the body and reports
// Running at once — the core's bootstrap may take longer than the SCM's
// start timeout, and the control channel comes up first anyway. Stop and
// Shutdown cancel the body and wait for it (stop).
func (h *serviceHandler) Execute(args []string, requests <-chan svc.ChangeRequest, statuses chan<- svc.Status) (bool, uint32) {
	statuses <- svc.Status{State: svc.StartPending, WaitHint: 30000}
	body, err := h.prepare()
	if err != nil {
		log.Error(err)
		return false, 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		done <- body(ctx)
	}()
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	statuses <- running
	for {
		select {
		case err = <-done:
			// The daemon ended on its own: a failure is exit code 1, a stop
			// with an error to the SCM, which the recovery restarts.
			if err != nil {
				log.Error(E.Cause(err, "lxd"))
				return false, 1
			}
			return false, 0
		case request := <-requests:
			switch request.Cmd {
			case svc.Interrogate:
				statuses <- request.CurrentStatus
			case svc.Stop, svc.Shutdown:
				h.stop(cancel, done, requests, statuses)
				statuses <- svc.Status{State: svc.Stopped}
				return false, 0
			default:
				statuses <- running
			}
		}
	}
}

// stop cancels the body and waits for it, telling the SCM again and again that
// the stop goes on: a core may take up to its deadline to close, and an SCM
// that hears nothing takes the service for a hung one. It returns when the
// body has, when the core close deadline ends the process (exitDaemon), or at
// the limit. In every case the stop was asked for, so the service then reports
// Stopped with exit code 0, and the process ends with its handler: a body
// still running does not outlive it.
func (h *serviceHandler) stop(cancel context.CancelFunc, done <-chan error, requests <-chan svc.ChangeRequest, statuses chan<- svc.Status) {
	serviceStopping.Store(true)
	pending := svc.Status{State: svc.StopPending, CheckPoint: 1, WaitHint: uint32(serviceStopHint / time.Millisecond)}
	statuses <- pending
	cancel()
	limit := time.NewTimer(h.limit)
	defer limit.Stop()
	ticker := time.NewTicker(h.interval)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			if err != nil {
				log.Error(E.Cause(err, "lxd: stop"))
			}
			return
		case <-serviceStopForced:
			return
		case <-limit.C:
			log.Error("lxd: the daemon did not stop within ", h.limit, ", exiting")
			return
		case <-ticker.C:
			pending.CheckPoint++
			statuses <- pending
		case request := <-requests:
			if request.Cmd == svc.Interrogate {
				statuses <- pending
			}
		}
	}
}
