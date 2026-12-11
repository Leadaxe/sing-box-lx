//go:build with_lxd

package lxd

// The core's own log file (SPEC 180 §5). When the config the core gets sets
// log.output to a file, the daemon keeps that file within core.log's limits
// by copy-and-truncate: the core opens it with O_APPEND (log/observable.go)
// and keeps writing at the new end. The daemon holds no descriptor of it
// between rotations.

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing-box/log"
)

const defaultCoreLogMaxSizeMB = 3

type coreLogRotator struct {
	daemonLog  string
	maxSize    int64
	maxBackups int
	maxAge     time.Duration
	now        func() time.Time

	access sync.Mutex
	path   string
	since  time.Time
	// warned: the file failed its check; the WARN was written once.
	warned bool
}

// newCoreLogRotator: 0 limits take the defaults (3 MB, 1 backup, 24 h).
// daemonLog is the daemon's own log, which its own rotation owns.
func newCoreLogRotator(daemonLog string, sizeMB, backups, ageHours int) *coreLogRotator {
	if sizeMB <= 0 {
		sizeMB = defaultCoreLogMaxSizeMB
	}
	if backups <= 0 {
		backups = defaultLogMaxBackups
	}
	if ageHours <= 0 {
		ageHours = defaultLogMaxAgeHours
	}
	return &coreLogRotator{
		daemonLog:  daemonLog,
		maxSize:    int64(sizeMB) << 20,
		maxBackups: backups,
		maxAge:     time.Duration(ageHours) * time.Hour,
		now:        time.Now,
	}
}

// follow sets the file of the config the core runs now; "" = none (the core
// stopped, or its config has no log file). Called on every apply.
func (r *coreLogRotator) follow(path string) {
	r.access.Lock()
	defer r.access.Unlock()
	if path != "" && r.daemonLog != "" && sameDirectory(path, r.daemonLog) {
		log.Warn("lxd: core log ", path, " is the daemon's log; rotated by daemon.log")
		path = ""
	}
	if path != "" {
		if _, problem := checkLogFile(path, false); problem != nil {
			// The core's copy already lost this file (SPEC 183 §4.1).
			path = ""
		}
	}
	if path != r.path {
		r.path = path
		r.since = r.now()
	}
}

func (r *coreLogRotator) run(ctx context.Context) {
	ticker := time.NewTicker(logRotateCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.checkOnce()
		}
	}
}

// checkOnce rotates the file when it reached the size limit or the age
// limit since it was followed or last rotated.
func (r *coreLogRotator) checkOnce() {
	r.access.Lock()
	defer r.access.Unlock()
	if r.path == "" {
		return
	}
	// A file that stopped passing SPEC 183 §2.3 is not rotated: WARN once.
	if _, problem := checkLogFile(r.path, false); problem != nil {
		if !r.warned {
			r.warned = true
			log.Warn(gateWarning(gateCoreLog, r.path, problem, "it is not rotated"))
		}
		return
	}
	r.warned = false
	info, err := os.Lstat(r.path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	bySize := info.Size() >= r.maxSize
	byAge := info.Size() > 0 && r.now().Sub(r.since) >= r.maxAge
	if !bySize && !byAge {
		return
	}
	if err = copyAndTruncate(r.path, r.maxBackups); err != nil {
		log.Warn("lxd: rotate core log ", r.path, ": ", err)
	}
	r.since = r.now()
}

// coreLogPath is the file log.output names in the config the core gets for
// content, a relative one from the core's working directory; "" when the
// core logs to stderr or stdout, has no log, or the config cannot be read.
func (c *controller) coreLogPath(content string) string {
	coreText, _, _, err := tailscaleCoreConfig(content, c.tailscalePaths())
	if err != nil {
		return ""
	}
	// The final copy: a file that fails SPEC 183 §2.3 was removed from it.
	_, path, problem := editCoreLog(coreText, c.workDir, false)
	if problem != nil {
		return ""
	}
	return path
}

func coreLogOutput(content string, workDir string) string {
	blanked, err := blankJSONComments([]byte(content))
	if err != nil {
		return ""
	}
	logText, exists, err := findCoreLog(blanked)
	if err != nil || !exists {
		return ""
	}
	return logText.file(workDir)
}
