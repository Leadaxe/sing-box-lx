//go:build with_lxd && unix

package lxd

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/sagernet/sing-box/log"

	"golang.org/x/sys/unix"
)

const commandsSupported = true

// spawnDetached starts the wrapper shell in its own session: a service restart
// kills the daemon's process group, not the command. The wrapper redirects the
// command's output to the log and records the exit code itself, so the outcome
// lands on disk whether or not the daemon survives the run. The command line
// travels in the environment, not in the argument list — no quoting layer.
//
// Under systemd the session is not enough: a stop of the service kills its
// whole cgroup, the command in it included. The wrapper then runs in a scope
// of its own (systemdScope).
func spawnDetached(dir, name, command string, env []string) (int, string, error) {
	logPath := filepath.Join(dir, name+".log")
	// 0600 whatever the umask, which stays the command's own (SPEC 180 §7.4);
	// the wrapper below truncates this file.
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY|fileNoFollow, 0o600)
	if err != nil {
		return 0, "", err
	}
	err = logFile.Chmod(0o600)
	_ = logFile.Close()
	if err != nil {
		return 0, "", err
	}
	markInheritableCloseOnExec()
	// The wrapper moves its own variables into shell locals and unsets them,
	// so the command sees only the daemon's LXD_* facts.
	arguments := append(systemdScope(name, env), "/bin/sh", "-c",
		`exec >"$LXD_CMD_LOG" 2>&1; cmd=$LXD_CMD; exit_file=$LXD_CMD_EXIT; unset LXD_CMD LXD_CMD_LOG LXD_CMD_EXIT; /bin/sh -c "$cmd"; code=$?; umask 077; echo $code >"$exit_file"`)
	wrapper := exec.Command(arguments[0], arguments[1:]...)
	wrapper.Dir = "/"
	wrapper.Env = append(append(os.Environ(), env...),
		"LXD_CMD="+command,
		"LXD_CMD_LOG="+logPath,
		"LXD_CMD_EXIT="+filepath.Join(dir, name+".exit"),
	)
	wrapper.Stdin = nil
	wrapper.Stdout = nil
	wrapper.Stderr = nil
	wrapper.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := wrapper.Start(); err != nil {
		return 0, "", err
	}
	pid := wrapper.Process.Pid
	// Before the wait below reaps it: a command may be done by now.
	process := processStamp(pid)
	// Reap the wrapper when it exits so it does not linger as a zombie; the
	// outcome is read from the files, not from this wait.
	go func() { _ = wrapper.Wait() }()
	return pid, process, nil
}

// systemdScopeProbeTimeout bounds the probe of systemd-run, which talks to
// the manager over D-Bus.
const systemdScopeProbeTimeout = 5 * time.Second

// systemdScope is the head of a command line that runs the rest in a systemd
// scope of its own, outside the daemon's service: `systemctl restart` from
// inside the service would otherwise kill `lxd update` before its health
// check and rollback. systemd-run --scope registers the scope for itself and
// then becomes the command, so the pid, the environment and the session stay.
// nil when the host's init is not systemd, or when systemd-run does not work
// here: the command then runs inside the service, as before.
func systemdScope(name string, env []string) []string {
	if !slices.Contains(env, "LXD_INIT_SYSTEM="+initNameSystemd) {
		return nil
	}
	scope := []string{"systemd-run", "--scope", "--quiet", "--collect", "--description=sing-box-lxd command " + name}
	if os.Geteuid() != 0 {
		scope = append(scope, "--user")
	}
	scope = append(scope, "--")
	ctx, cancel := context.WithTimeout(context.Background(), systemdScopeProbeTimeout)
	defer cancel()
	// A failed systemd-run exits before it runs anything, with a code the
	// command could have returned too, so it is tried on an empty one first.
	if output, err := exec.CommandContext(ctx, scope[0], append(scope[1:len(scope):len(scope)], "/bin/sh", "-c", ":")...).CombinedOutput(); err != nil {
		log.Warn("lxd: command ", name, ": systemd-run cannot make a scope (", strings.TrimSpace(string(output)+" "+err.Error()),
			"); the command runs inside the service and dies when the service stops")
		return nil
	}
	return scope
}

// markInheritableCloseOnExec sets FD_CLOEXEC on every descriptor above stderr
// that lacks it, so a child the daemon spawns does not inherit the core's
// resources. Go opens everything close-on-exec; sing-tun does not — its
// /dev/net/tun fd and the monitor's netlink socket come without the flag,
// and a forked child keeps its own copy of the TUN fd. The kernel holds the
// interface until the last copy closes: a detached `lxd update` spawned
// through `commands` kept lxd-tun0 alive across the service restart, the new
// core got TUNSETIFF EBUSY for longer than its boot retry, went fatal and
// was rolled back (RouteRich, lx.17 → lx.18, 2026-10-13). The flag changes
// nothing in this process — it only closes the descriptor in the child at
// exec — so marking everything is safe; it is done right before each spawn
// because the core may have opened a new TUN since the last one.
func markInheritableCloseOnExec() {
	// Linux lists the open descriptors exactly; without /proc (darwin, where
	// reading /dev/fd stops at the directory's own fd) walk the descriptor
	// space up to the soft limit, capped — Go raises the soft limit to the
	// hard one at startup, which can be millions. Cur is int64 on freebsd and
	// uint64 elsewhere, hence the conversion.
	if entries, err := os.ReadDir("/proc/self/fd"); err == nil {
		for _, entry := range entries {
			if fd, err := strconv.Atoi(entry.Name()); err == nil {
				markCloseOnExec(fd)
			}
		}
		return
	}
	limit := 65536
	var rlimit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &rlimit); err == nil && uint64(rlimit.Cur) < uint64(limit) {
		limit = int(rlimit.Cur)
	}
	for fd := 3; fd < limit; fd++ {
		markCloseOnExec(fd)
	}
}

// markCloseOnExec adds FD_CLOEXEC to one descriptor; stdio and descriptors
// that are closed or already marked are left alone.
func markCloseOnExec(fd int) {
	if fd <= 2 {
		return
	}
	flags, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0)
	if err != nil || flags&unix.FD_CLOEXEC != 0 {
		return
	}
	_, _ = unix.FcntlInt(uintptr(fd), unix.F_SETFD, flags|unix.FD_CLOEXEC)
}
