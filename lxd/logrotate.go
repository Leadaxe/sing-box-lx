//go:build with_lxd

package lxd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
)

// Rotation defaults: "about a day of history" — rotate by age every 24 hours,
// keep the current file plus one backup. The size ceiling is a safety net for
// a log gone wild in an error loop (a bounded file cannot eat the disk
// overnight, which is exactly what launchd's plain append redirect would do).
const (
	defaultLogMaxSizeMB    = 1
	defaultLogMaxBackups   = 1
	defaultLogMaxAgeHours  = 24
	logRotateCheckInterval = time.Minute
)

// DefaultLogPath returns the daemon's default log file for a given state dir:
// in the support directory beside it (…/sing-box-lxd/lxd.log next to
// …/sing-box-lxd/state). daemon.json's log_file overrides it; GET /admin/info
// advertises the ACTUAL path either way, so the launcher never hard-codes it.
func DefaultLogPath(stateDir string) string {
	abs := stateDir
	if a, err := filepath.Abs(stateDir); err == nil {
		abs = a
	}
	return filepath.Join(filepath.Dir(abs), "lxd.log")
}

// logRotator makes the daemon own its log file instead of launchd: it re-opens
// the file onto the process's stdout/stderr (dup2), so EVERYTHING the process
// emits — daemon log, core log, runtime panics — lands in one rotated file.
// The plist's StandardOutPath keeps pointing at the same path purely as the
// crash channel for output produced before this takes over (early flag/config
// errors); after the dup2 the launchd-opened descriptor is gone from the
// process.
type logRotator struct {
	path       string
	maxSize    int64
	maxBackups int
	maxAge     time.Duration

	// Test seams: the clock and the redirect mechanism.
	now      func() time.Time
	redirect func(*os.File) error

	// copyTruncate is the Windows strategy (SPEC 103 §2.12): one descriptor
	// for the life of the process, rotated by copying the file aside and
	// truncating it. A live file cannot be renamed there (writers hold it
	// without FILE_SHARE_DELETE), and the writers would stay on the old one.
	copyTruncate bool
	held         *os.File
	// releaseHeld closes the held descriptor on Stop — tests only; in the
	// daemon it is the process's stdout/stderr until exit.
	releaseHeld bool

	openedAt time.Time
	// warned: the file failed its check; the WARN was written once.
	warned bool
	stop   chan struct{}
	done   chan struct{}
}

// newLogRotator applies the defaults: zero or negative limits mean "default",
// there is deliberately no "unlimited" knob (an unbounded service log is the
// exact failure mode this exists to prevent).
func newLogRotator(path string, maxSizeMB, maxBackups, maxAgeHours int) *logRotator {
	if maxSizeMB <= 0 {
		maxSizeMB = defaultLogMaxSizeMB
	}
	if maxBackups <= 0 {
		maxBackups = defaultLogMaxBackups
	}
	if maxAgeHours <= 0 {
		maxAgeHours = defaultLogMaxAgeHours
	}
	return &logRotator{
		path:         path,
		maxSize:      int64(maxSizeMB) << 20,
		maxBackups:   maxBackups,
		maxAge:       time.Duration(maxAgeHours) * time.Hour,
		now:          time.Now,
		redirect:     redirectStdIO,
		copyTruncate: logRotateByCopy,
	}
}

// logRotateByCopy selects the copy-and-truncate strategy; Windows sets it
// (logredirect_windows.go), every other platform renames.
var logRotateByCopy bool

// Start rotates a stale leftover, opens and redirects, then begins the
// background age/size watch.
func (r *logRotator) Start() error {
	// The walk of SPEC 183 §2.2 creates the missing folders, 0700.
	if _, problem := checkLogFile(r.path, false); problem != nil {
		return problem
	}
	if _, err := os.Lstat(filepath.Dir(r.path)); err != nil {
		if _, problem := makeTrustedDir(filepath.Dir(r.path), daemonTrustRule(), 0o700, -1, -1); problem != nil {
			return problem
		}
	}
	// A file last written longer than maxAge ago is a previous life's history:
	// back it up so the fresh tail starts clean. (mtime, not birth time —
	// portable, and for an idle file they agree.)
	if info, err := os.Stat(r.path); err == nil && info.Size() > 0 && r.now().Sub(info.ModTime()) >= r.maxAge {
		if r.copyTruncate {
			r.rotateByCopy()
		} else {
			r.shiftBackups()
		}
	}
	if err := r.openAndRedirect(); err != nil {
		return err
	}
	r.stop = make(chan struct{})
	r.done = make(chan struct{})
	go r.loop()
	return nil
}

func (r *logRotator) Stop() {
	close(r.stop)
	<-r.done
	if r.releaseHeld && r.held != nil {
		_ = r.held.Close()
		r.held = nil
	}
}

func (r *logRotator) loop() {
	defer close(r.done)
	ticker := time.NewTicker(logRotateCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-ticker.C:
			r.checkOnce()
		}
	}
}

// checkOnce rotates when the current file reached the size or age limit, and
// heals a log file deleted out from under the daemon (re-created on the next
// tick instead of writing into an unlinked inode forever). The held file of
// the copy strategy cannot be deleted while the daemon lives.
func (r *logRotator) checkOnce() {
	// A folder or file that stopped passing (SPEC 183 §4.2): the daemon
	// keeps writing into the descriptor it holds, no rotation, no re-open.
	if _, problem := checkLogFile(r.path, false); problem != nil {
		if !r.warned {
			r.warned = true
			log.Warn(gateWarning(gateDaemonLog, r.path, problem, "the log is not rotated, the daemon keeps writing into the file it holds"))
		}
		return
	}
	r.warned = false
	info, err := os.Stat(r.path)
	if os.IsNotExist(err) && !r.copyTruncate {
		_ = r.openAndRedirect()
		return
	}
	rotateBySize := err == nil && info.Size() >= r.maxSize
	rotateByAge := r.now().Sub(r.openedAt) >= r.maxAge
	if !rotateBySize && !rotateByAge {
		return
	}
	if r.copyTruncate {
		r.rotateByCopy()
		r.openedAt = r.now()
		return
	}
	r.shiftBackups()
	// A failed re-open is not reportable — the log IS the reporting channel.
	// Writers still hold the old descriptor (renames follow open files), so
	// output keeps landing in the .1 backup rather than vanishing.
	_ = r.openAndRedirect()
}

// openAndRedirect opens the log for append and points fd 1/2 at it. The local
// descriptor is closed afterwards: after dup2 the process's stdout/stderr ARE
// the file, a private copy would only leak.
func (r *logRotator) openAndRedirect() error {
	if r.copyTruncate && r.held != nil {
		return nil
	}
	file, err := os.OpenFile(r.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|fileNoFollow, 0o600)
	if err != nil {
		return E.Cause(err, "open log file")
	}
	// The descriptor, not the name: a regular file of root or the daemon's
	// user with one link (SPEC 183 §2.3).
	if info, statErr := statFile(file); statErr != nil {
		_ = file.Close()
		return E.Cause(statErr, "open log file")
	} else if problem := checkLogFileStat(r.path, info, daemonTrustRule()); problem != nil {
		_ = file.Close()
		return problem
	}
	err = r.redirect(file)
	if r.copyTruncate && err == nil {
		// The descriptor IS the process's stdout/stderr from now on.
		r.held = file
	} else {
		_ = file.Close()
	}
	if err != nil {
		return E.Cause(err, "redirect stdio to log file")
	}
	r.openedAt = r.now()
	return nil
}

// rotateByCopy is the rotation of the copy strategy: the content goes to a
// temporary file, the backups shift, the temporary file becomes .1 and the
// live file is truncated through a second descriptor. The writer appends,
// so it continues at the new end. Lines written between the copy and the
// truncation are lost — the accepted price (SPEC 103 §2.12).
func (r *logRotator) rotateByCopy() {
	_ = copyAndTruncate(r.path, r.maxBackups)
}

// copyAndTruncate copies the file to <file>.1 (0600), shifting older copies
// and dropping the one past maxBackups, then truncates the file in place.
// Lines written between the copy and the truncation are lost.
// The file is opened once, without following a link, checked by its
// descriptor (a regular file of root or the daemon's user with one link,
// SPEC 183 §4.1), copied from it and truncated by it, not by name.
func copyAndTruncate(path string, maxBackups int) error {
	source, err := os.OpenFile(path, os.O_RDWR|fileNoFollow, 0)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := statFile(source)
	if err != nil {
		return err
	}
	if problem := checkLogFileStat(path, info, daemonTrustRule()); problem != nil {
		return problem
	}
	temp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".rotate-*")
	if err != nil {
		return err
	}
	err = temp.Chmod(0o600)
	if err == nil {
		_, err = io.Copy(temp, source)
	}
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(temp.Name())
		return err
	}
	_ = os.Remove(fmt.Sprintf("%s.%d", path, maxBackups))
	for i := maxBackups - 1; i >= 1; i-- {
		_ = os.Rename(fmt.Sprintf("%s.%d", path, i), fmt.Sprintf("%s.%d", path, i+1))
	}
	if err = os.Rename(temp.Name(), path+".1"); err != nil {
		_ = os.Remove(temp.Name())
		return err
	}
	return source.Truncate(0)
}

// shiftBackups sends the current file to .1, shifting older backups up and
// dropping the one past maxBackups. Concurrent writers lose nothing: renames
// follow open descriptors, their lines land in the rotated backup.
func (r *logRotator) shiftBackups() {
	_ = os.Remove(fmt.Sprintf("%s.%d", r.path, r.maxBackups))
	for i := r.maxBackups - 1; i >= 1; i-- {
		_ = os.Rename(fmt.Sprintf("%s.%d", r.path, i), fmt.Sprintf("%s.%d", r.path, i+1))
	}
	_ = os.Rename(r.path, r.path+".1")
	// The copy keeps the mode the file was created with (launchd opens it
	// 0644); a rotated copy is 0600 like everything the daemon writes
	// (SPEC 180 §7.4).
	_ = os.Chmod(r.path+".1", 0o600)
}
