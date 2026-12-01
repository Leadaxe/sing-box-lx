//go:build with_lxd && linux

package lxd

import (
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
)

// nofileSyscalls is what raiseNofile needs from the host; tests replace it.
type nofileSyscalls struct {
	get    func() (syscall.Rlimit, error)
	set    func(syscall.Rlimit) error
	nrOpen func() uint64
}

var hostNofile = nofileSyscalls{
	get: func() (limit syscall.Rlimit, err error) {
		err = syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limit)
		return limit, err
	},
	// syscall.Setrlimit, not x/sys: it also drops the soft limit the Go
	// runtime saved at startup, so children inherit the new one.
	set: func(limit syscall.Rlimit) error {
		return syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limit)
	},
	nrOpen: func() uint64 {
		content, err := os.ReadFile("/proc/sys/fs/nr_open")
		if err != nil {
			return 0
		}
		value, _ := strconv.ParseUint(strings.TrimSpace(string(content)), 10, 64)
		return value
	},
}

// raiseServiceNofile lifts the daemon's descriptor ceiling to serviceNofile
// (SPEC 057). The service recipes of older releases did not set it, and on
// Linux the recipe is applied by hand once, so an installed service keeps
// the system default — 4096 on OpenWrt — through every update of the binary.
// At that ceiling a burst of TCP connections through the tun exhausts the
// descriptors of the whole core (lex router, 2026-12-01).
//
// A limit already at or above the target is left alone. A daemon without
// CAP_SYS_RESOURCE (a user service) cannot raise the hard limit: the soft one
// is still lifted to it, and the shortfall is logged once.
func raiseServiceNofile() {
	before, after, err := raiseNofile(hostNofile, serviceNofile)
	switch {
	case err != nil:
		log.Warn(E.Cause(err, "lxd: open files limit stays at ", after.Cur, ", wanted ", serviceNofile))
	case after.Cur != before.Cur:
		log.Info("lxd: open files limit raised from ", before.Cur, " to ", after.Cur)
	}
}

// raiseNofile returns the limit before and after. The error is set when the
// result is below target.
func raiseNofile(host nofileSyscalls, target uint64) (before, after syscall.Rlimit, err error) {
	before, err = host.get()
	if err != nil {
		return before, before, err
	}
	after = before
	if before.Cur >= target {
		return before, after, nil
	}
	// The kernel refuses a hard limit above fs.nr_open even to root.
	if ceiling := host.nrOpen(); ceiling > 0 && target > ceiling {
		target = ceiling
	}
	var raiseErr error
	if before.Max < target {
		raiseErr = host.set(syscall.Rlimit{Cur: target, Max: target})
		if raiseErr == nil {
			after = syscall.Rlimit{Cur: target, Max: target}
			return before, after, nil
		}
		// No privilege for the hard limit: take what it allows.
		target = before.Max
	}
	if before.Cur < target {
		if setErr := host.set(syscall.Rlimit{Cur: target, Max: before.Max}); setErr != nil {
			return before, after, setErr
		}
		after.Cur = target
	}
	if raiseErr != nil {
		return before, after, raiseErr
	}
	return before, after, nil
}
