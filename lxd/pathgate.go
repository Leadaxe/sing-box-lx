//go:build with_lxd

package lxd

// Functions skipped for an untrusted folder (SPEC 183). A function of the
// daemon whose folder another user could change — the core's log, the
// daemon's log, the cleanup of Tailscale state, the resources, the core's
// working directory — is off while the folder fails the walk of trustdir.go,
// with one WARN when it turns off, an entry of /admin/info.path_problems and
// 503 to the requests that need it. It is on again by itself once the folder
// passes, without a restart.

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/log"
)

// The keys of the functions, as in daemon.json; "core log" is log.output.
const (
	gateCoreDir      = "core.dir"
	gateResources    = "resources.dir"
	gateTailscaleDir = "tailscale.dir"
	gateDaemonLog    = "daemon.log.file"
	gateCoreLog      = "core log"
	gateCommands     = "commands"
	gateHookLog      = "hooks log"
)

// What each function loses (SPEC 183 §4).
var gateOffText = map[string]string{
	gateCoreDir:      "the core does not start",
	gateResources:    "rule sets cannot be uploaded, read or deleted through the API",
	gateTailscaleDir: "unused Tailscale state is not cleaned up",
	gateDaemonLog:    "the daemon writes no log file, its lines go to the system log",
	gateCoreLog:      "the core's log goes to the daemon's log",
	gateCommands:     "the named commands do not run",
	gateHookLog:      "the output of the hooks is not kept",
}

// gateSetAnother is the end of the advice per function.
var gateSetAnother = map[string]string{
	gateCoreDir:      "set another core.dir",
	gateResources:    "set another resources.dir",
	gateTailscaleDir: "set another tailscale.dir",
	gateDaemonLog:    "set another daemon.log.file",
	gateCoreLog:      "set log.output elsewhere",
	gateCommands:     "set another daemon.log.file",
	gateHookLog:      "set another daemon.log.file",
}

// pathGateEntry is one function that is off.
type pathGateEntry struct {
	key     string
	path    string
	problem string
	off     string
}

// pathGate holds the functions that are off now.
type pathGate struct {
	access   sync.Mutex
	problems map[string]pathGateEntry
}

// record stores the result of a check of key's path: nil problem = the
// function is on. The WARN is written when the function turns off, and again
// only after it was on in between. offText overrides the function's default.
func (g *pathGate) record(key string, path string, problem *pathProblem, offText string) {
	if g == nil {
		return
	}
	g.access.Lock()
	defer g.access.Unlock()
	if problem == nil {
		delete(g.problems, key)
		return
	}
	if offText == "" {
		offText = gateOffText[key]
	}
	entry := pathGateEntry{key: key, path: path, problem: problem.text, off: offText}
	if previous, wasOff := g.problems[key]; wasOff && previous == entry {
		return
	}
	if g.problems == nil {
		g.problems = make(map[string]pathGateEntry)
	}
	g.problems[key] = entry
	log.Warn(gateWarning(key, path, problem, offText))
}

// gateWarning is the WARN of SPEC 183 §3.1.
func gateWarning(key string, path string, problem *pathProblem, offText string) string {
	return "lxd: " + key + " " + path + ": " + problem.text + "; " + offText + ". " + problem.advice(gateSetAnother[key])
}

// unavailable is the 503 body of a request that needs key, "" when the
// function is on (SPEC 183 §3.3).
func (g *pathGate) unavailable(key string) string {
	if g == nil {
		return ""
	}
	g.access.Lock()
	defer g.access.Unlock()
	entry, off := g.problems[key]
	if !off {
		return ""
	}
	return entry.key + " " + entry.path + ": " + entry.problem + "; " + entry.off
}

// list is /admin/info.path_problems, by key.
func (g *pathGate) list() []map[string]string {
	result := []map[string]string{}
	if g == nil {
		return result
	}
	g.access.Lock()
	defer g.access.Unlock()
	keys := make([]string, 0, len(g.problems))
	for key := range g.problems {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		entry := g.problems[key]
		result = append(result, map[string]string{"key": entry.key, "path": entry.path, "problem": entry.problem, "off": entry.off})
	}
	return result
}

// pathUnavailable is the error of a request whose function is off: 503.
type pathUnavailable struct {
	text string
}

func (e *pathUnavailable) Error() string {
	return e.text
}

// checkDaemonFolder walks a folder of the daemon with root and the daemon's
// user trusted (SPEC 183 §2.1) and creates what is missing, 0700.
func checkDaemonFolder(path string) *pathProblem {
	_, problem := makeTrustedDir(path, daemonTrustRule(), 0o700, -1, -1)
	return problem
}

// checkLogFile checks a log file by SPEC 183 §2.3: its folder is trusted (it
// may be sticky, like /tmp), an existing file is a regular file of root or
// the daemon's user with one link. A missing file passes; with create it is
// made first, 0600, O_EXCL|O_NOFOLLOW, its missing folders 0700, and checked
// as an existing one. The result is the path with links resolved.
func checkLogFile(path string, create bool) (string, *pathProblem) {
	path = filepath.Clean(path)
	rule := daemonTrustRule()
	rule.file = true
	result, problem := trustedDir(path, rule)
	if problem != nil {
		return "", problem
	}
	if len(result.missing) == 0 {
		return result.resolved, checkLogFileStat(result.resolved, result.final, rule)
	}
	if !create {
		return result.resolved, nil
	}
	if len(result.missing) > 1 {
		if _, problem = makeTrustedDir(filepath.Dir(result.resolved), daemonTrustRule(), 0o700, -1, -1); problem != nil {
			return "", problem
		}
	}
	file, err := os.OpenFile(result.resolved, os.O_CREATE|os.O_EXCL|os.O_WRONLY|fileNoFollow, 0o600)
	if err == nil {
		_ = file.Close()
	} else if !errors.Is(err, fs.ErrExist) {
		return "", &pathProblem{kind: problemUnreadable, path: result.resolved, text: result.resolved + " cannot be created: " + err.Error()}
	}
	result, problem = trustedDir(path, rule)
	if problem != nil {
		return "", problem
	}
	if len(result.missing) > 0 {
		return "", &pathProblem{kind: problemUnreadable, path: result.missing[0], text: result.missing[0] + " cannot be created"}
	}
	return result.resolved, checkLogFileStat(result.resolved, result.final, rule)
}

// checkLogFileStat checks an existing log file: a regular file of an
// accepted owner with one link. A hard link to a root's file in a sticky
// folder looks like a root's regular file; its link count gives it away.
func checkLogFileStat(path string, info trustStat, rule trustRule) *pathProblem {
	if !info.mode.IsRegular() {
		if !info.known && info.mode&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
			return &pathProblem{kind: problemReparse, path: path, text: path + " is a reparse point"}
		}
		return &pathProblem{kind: problemNotRegular, path: path, text: path + " is not a regular file"}
	}
	if !info.known {
		return nil
	}
	if !rule.accepts(info.uid) {
		return &pathProblem{kind: problemNotRegular, path: path, text: path + " belongs to " + userLabel(info.uid)}
	}
	if info.nlink > 1 {
		return &pathProblem{kind: problemHardLinks, path: path, text: path + " has " + strconv.FormatUint(info.nlink, 10) + " links"}
	}
	return nil
}

// gateUnavailableText is the 503 text of a check that just failed.
func gateUnavailableText(key string, path string, problem *pathProblem) string {
	return key + " " + path + ": " + problem.text + "; " + gateOffText[key]
}

// daemonFolderProblem is a folder of daemon.json that failed its walk at
// start (SPEC 183 §4.3, §4.4, §4.6); Run records it in the gate.
type daemonFolderProblem struct {
	key     string
	path    string
	problem *pathProblem
}

// EnterCoreDir moves the process into core.dir when the folder passed its
// walk in PrepareDaemonDirs (SPEC 183 §4.6). A folder that failed is not
// entered and the process stays in its start directory; a Chdir that fails
// is recorded the same way. Neither refuses the start: the daemon comes up,
// its core does not, and every start of the core checks again.
func EnterCoreDir(options *Options) {
	options.coreDirChecked = true
	for _, folder := range options.folderProblems {
		if folder.key == gateCoreDir {
			return
		}
	}
	if err := os.Chdir(options.CoreDir); err != nil {
		options.folderProblems = append(options.folderProblems, daemonFolderProblem{
			key: gateCoreDir, path: options.CoreDir,
			problem: &pathProblem{kind: problemUnreadable, path: options.CoreDir, text: options.CoreDir + " cannot be entered: " + err.Error()},
		})
		return
	}
	options.coreDirEntered = true
}

// coreDirReady is the check of core.dir before every start of the core:
// apply, rollback, start, boot (SPEC 183 §4.6). It creates what is missing,
// enters the folder once it passes when the start could not, and answers
// with the reason (503) while it fails. Caller holds applyAccess.
func (c *controller) coreDirReady() error {
	if c.infoCoreDir == "" {
		return nil
	}
	problem := checkDaemonFolder(c.infoCoreDir)
	if problem == nil && c.coreDirPending {
		if err := os.Chdir(c.infoCoreDir); err != nil {
			problem = &pathProblem{kind: problemUnreadable, path: c.infoCoreDir, text: c.infoCoreDir + " cannot be entered: " + err.Error()}
		} else {
			c.coreDirPending = false
		}
	}
	c.paths.record(gateCoreDir, c.infoCoreDir, problem, "")
	if problem != nil {
		return &pathUnavailable{text: gateUnavailableText(gateCoreDir, c.infoCoreDir, problem)}
	}
	return nil
}

// folderFailed: key's folder failed its walk at start.
func (o *Options) folderFailed(key string) bool {
	for _, folder := range o.folderProblems {
		if folder.key == key {
			return true
		}
	}
	return false
}

// resourcesUnavailable checks resources.dir before the API or the kept
// copies touch it (SPEC 183 §4.4): the 503 text, "" when it passes.
func (c *controller) resourcesUnavailable() string {
	if c.resources == nil {
		return ""
	}
	problem := checkDaemonFolder(c.resources.dir)
	c.paths.record(gateResources, c.resources.dir, problem, "")
	if problem != nil {
		return gateUnavailableText(gateResources, c.resources.dir, problem)
	}
	return ""
}

// resourcesGated answers 503 to a resource route while resources.dir is
// not trusted: reading too, since the store reads files by name.
func (c *controller) resourcesGated(handler http.HandlerFunc) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if text := c.resourcesUnavailable(); text != "" {
			writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": text})
			return
		}
		handler(writer, request)
	}
}

// tailscaleZoneUnavailable checks tailscale.dir before the daemon deletes
// or creates anything in it (SPEC 183 §4.3): the 503 text, "" when it
// passes. A zone that does not exist yet passes: nothing to delete.
func (c *controller) tailscaleZoneUnavailable() string {
	if c.infoTailscaleDir == "" {
		return ""
	}
	_, problem := trustedDir(c.infoTailscaleDir, daemonTrustRule())
	c.paths.record(gateTailscaleDir, c.infoTailscaleDir, problem, "")
	if problem != nil {
		return gateUnavailableText(gateTailscaleDir, c.infoTailscaleDir, problem)
	}
	return ""
}

// daemonLogTaken is what TakeOverLog found (SPEC 183 §4.2); Run reads it:
// the file taken over ("" none) and the problem of daemon.log.file.
type daemonLogTaken struct {
	checked    bool
	configured string
	path       string
	problem    *pathProblem
	off        string
}

var (
	daemonLogAccess sync.Mutex
	daemonLogState  daemonLogTaken
)

func setDaemonLogTaken(taken daemonLogTaken) {
	daemonLogAccess.Lock()
	daemonLogState = taken
	daemonLogAccess.Unlock()
}

// takeDaemonLogTaken reads what TakeOverLog found and forgets it: one Run
// per take-over.
func takeDaemonLogTaken() daemonLogTaken {
	daemonLogAccess.Lock()
	defer daemonLogAccess.Unlock()
	taken := daemonLogState
	daemonLogState = daemonLogTaken{}
	return taken
}

// fallbackLogPath is the default log file on the systems without a system
// log for a service (SPEC 183 §4.2): macOS the StandardOutPath of the plist
// beside the state directory, Windows <ProgramData>\sing-box-lxd\logs.
func fallbackLogPath(options Options) string {
	switch runtime.GOOS {
	case "darwin":
		return DefaultLogPath(options.StateDir)
	case "windows":
		return ServiceDefaultLogFile()
	}
	return ""
}

// recordQuiet stores a problem whose WARN was already written.
func (g *pathGate) recordQuiet(key string, path string, problem *pathProblem, offText string) {
	if g == nil || problem == nil {
		return
	}
	g.access.Lock()
	defer g.access.Unlock()
	if g.problems == nil {
		g.problems = make(map[string]pathGateEntry)
	}
	g.problems[key] = pathGateEntry{key: key, path: path, problem: problem.text, off: offText}
}

// chooseDaemonLog decides which file the daemon takes over (SPEC 183 §4.2):
// daemon.log.file when it passes §2.3 (created when missing), else the
// fallback of the systems without a system log ("" elsewhere), else none.
func chooseDaemonLog(configured string, fallback string) daemonLogTaken {
	_, problem := checkLogFile(configured, true)
	taken := daemonLogTaken{checked: true, configured: configured, path: configured, problem: problem}
	if problem == nil {
		return taken
	}
	taken.path = ""
	taken.off = gateOffText[gateDaemonLog]
	if fallback != "" && !sameDirectory(fallback, configured) {
		if _, fallbackProblem := checkLogFile(fallback, true); fallbackProblem == nil {
			taken.path = fallback
			taken.off = "the daemon writes its log to " + fallback
		}
	}
	return taken
}

// The keys of the Taildrop entries in /admin/info.path_problems.
const (
	gateTaildropDir   = "tailscale.taildrop_dir"
	gateTaildropOwner = "tailscale.taildrop_owner"
)

// recordTaildrop lists in /admin/info.path_problems what turned Taildrop off
// at the start (SPEC 181 §4.2, §2; SPEC 183 §3.2): a client sees the cause
// instead of guessing it. The WARN was written with the start's warnings.
// The entries stay until the service restarts, like the turn off itself.
func (g *pathGate) recordTaildrop(root taildropRoot) {
	if root.owner.off != "" {
		g.recordText(gateTaildropOwner, root.owner.value,
			taildropGateProblem(root.owner.off, gateTaildropOwner+" "+strconv.Quote(root.owner.value), taildropAllOffTail), taildropAllOffTail)
	}
	if root.off != "" {
		g.recordText(gateTaildropDir, root.path, taildropGateProblem(root.off, gateTaildropDir+" "+root.path, taildropOffTail), taildropOffTail)
	}
}

// taildropGateProblem is the WARN without its "lxd: <key> <path>" head and
// its turn-off phrase, with the restart the fix needs: the key is read only
// at the start.
func taildropGateProblem(warning string, head string, off string) string {
	text := strings.TrimPrefix(warning, "lxd: "+head)
	text = strings.TrimPrefix(text, ": ")
	text = strings.TrimSpace(text)
	text = strings.Replace(text, "; "+off, "", 1)
	text = strings.Replace(text, ". "+off, "", 1)
	text = strings.TrimSuffix(text, ".")
	return text + "; fix it and restart the service"
}

// recordText stores an entry whose problem is already a text; its WARN was
// written elsewhere.
func (g *pathGate) recordText(key string, path string, problem string, offText string) {
	if g == nil {
		return
	}
	g.access.Lock()
	defer g.access.Unlock()
	if g.problems == nil {
		g.problems = make(map[string]pathGateEntry)
	}
	g.problems[key] = pathGateEntry{key: key, path: path, problem: problem, off: offText}
}
