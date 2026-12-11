//go:build with_lxd

package lxd

// Waiting instead of exiting (SPEC 183 §4.9, §4.10). Under a service manager
// a start error that a restart cannot fix, and a control address that does
// not exist yet, keep the process waiting up to an hour: the service manager
// would only restart it into the same error and, after ten quick exits,
// give up (§4.11). A stop ends the waiting at once.

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
)

// The intervals and the limits; tests shorten them.
var (
	startRetryInterval  = time.Minute
	startRetryLimit     = time.Hour
	listenRetryInterval = 2 * time.Second
	listenRetryLimit    = time.Hour
)

// startRetrying is set while WaitStart runs the start checks again: the
// lines they write on the way (the self-check's INFO and WARN) are written
// once per waiting, on the first try.
var startRetrying atomic.Bool

// ErrStartStopped: the service was stopped while the start waited; the
// process exits with code 0.
var ErrStartStopped = errors.New("lxd: stopped while waiting to start")

// WaitStart runs attempt; an error under a service manager is written once
// and attempt runs again every minute until it passes, ctx ends
// (ErrStartStopped) or an hour has passed (the last error). In a terminal
// the error is returned at once.
func WaitStart(ctx context.Context, attempt func() error) error {
	err := attempt()
	if err == nil || stdoutIsTerminal() {
		return err
	}
	return waitStart(ctx, attempt, err)
}

func waitStart(ctx context.Context, attempt func() error, err error) error {
	deadline := time.Now().Add(startRetryLimit)
	reported := err.Error()
	log.Error(reported, "; checking again every minute, exiting after an hour")
	ticker := time.NewTicker(startRetryInterval)
	defer ticker.Stop()
	startRetrying.Store(true)
	defer startRetrying.Store(false)
	for {
		select {
		case <-ctx.Done():
			return ErrStartStopped
		case <-ticker.C:
		}
		if err = attempt(); err == nil {
			log.Info("lxd: the start error is fixed, starting")
			return nil
		}
		if err.Error() != reported {
			reported = err.Error()
			log.Error(reported, "; checking again every minute, exiting after an hour")
		}
		if !time.Now().Before(deadline) {
			return err
		}
	}
}

// listenAll binds every address or none: the listeners opened before a
// failure are closed.
func listenAll(addresses []string) ([]net.Listener, error) {
	var listeners []net.Listener
	for _, address := range addresses {
		listener, err := net.Listen("tcp", address)
		if err != nil {
			for _, opened := range listeners {
				_ = opened.Close()
			}
			return nil, E.Cause(err, "listen control channel at ", address)
		}
		listeners = append(listeners, listener)
	}
	return listeners, nil
}

// listenWaiting is listenAll that, with wait set, waits for an address that
// does not exist yet or a port still held (§4.10): one WARN, a try every
// 2 s, the error after an hour. stop ends the waiting at once with
// ErrStartStopped.
func listenWaiting(addresses []string, wait bool, stop <-chan struct{}) ([]net.Listener, error) {
	listeners, err := listenAll(addresses)
	if err == nil || !wait || !listenErrorWaits(err) {
		return listeners, err
	}
	log.Warn("lxd: ", err, "; trying every 2 s, exiting after an hour")
	deadline := time.Now().Add(listenRetryLimit)
	ticker := time.NewTicker(listenRetryInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return nil, ErrStartStopped
		case <-ticker.C:
		}
		listeners, err = listenAll(addresses)
		if err == nil || !listenErrorWaits(err) || !time.Now().Before(deadline) {
			return listeners, err
		}
	}
}

// CheckStateDir walks the state directory by SPEC 183 §2.1 and creates what
// is missing, 0700 (§4.8): without it the daemon cannot work at all, so a
// failure refuses the start. path must be absolute.
func CheckStateDir(path string) error {
	if _, problem := makeTrustedDir(path, daemonTrustRule(), 0o700, -1, -1); problem != nil {
		return E.New("lxd: state directory ", path, ": ", problem.text, ". ", problem.advice("start with another --state-dir"))
	}
	return nil
}
