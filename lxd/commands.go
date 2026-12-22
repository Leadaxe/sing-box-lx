//go:build with_lxd

package lxd

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	E "github.com/sagernet/sing/common/exceptions"
)

// Named commands (SPEC 128): the operator lists root commands in daemon.json
// and a client runs one BY NAME — never with input of its own. The sudoers
// model: whoever holds root on the host enumerates what the network client
// may fire, and the daemon only picks from that list. The border of SPEC 100
// (a client configures the network but executes no code) holds: the code that
// runs is the operator's, written on the host.
//
// Execution is detached: the command lives in its own session, so a service
// restart — which `update` does — kills the daemon but not the command. The
// wrapper shell writes the exit code itself, so the outcome is on disk whether
// or not the daemon that started it is still around; the daemon derives the
// state from the files, never from memory.

// commandNamePattern keeps a name safe in a URL and a file name.
var commandNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// commandLogTail is how much of a command's log a GET returns.
const commandLogTail = 64 << 10

// validateCommands applies the daemon.json rules: a name is [a-z0-9][a-z0-9_-]{0,31},
// a command is a non-empty string. The daemon refuses to start otherwise, naming
// the offender — a typo must not become a silently missing button.
func validateCommands(commands map[string]string) error {
	for name, command := range commands {
		if !commandNamePattern.MatchString(name) {
			return E.New("daemon.json: commands: invalid name ", strconv.Quote(name), " (want [a-z0-9][a-z0-9_-]{0,31})")
		}
		if command == "" {
			return E.New("daemon.json: commands: ", name, ": empty command")
		}
	}
	return nil
}

// commandState is the lifecycle of the last run of one named command.
const (
	commandIdle    = "idle"    // never run (since the outcome directory was last cleared)
	commandRunning = "running" // started, no exit code yet, its process alive
	commandDone    = "done"    // exit code recorded
	commandLost    = "lost"    // started, no exit code, its process gone — killed before the wrapper could record
)

// commandRun is what the daemon records BEFORE spawning (<name>.json), with
// pid 0, and completes with the process right after. It is the only part of
// the outcome the daemon writes; the log and the exit code are written by the
// command and its wrapper.
type commandRun struct {
	StartedAt string `json:"started_at"`
	PID       int    `json:"pid"`
	Client    string `json:"client"`
	// Process tells the wrapper from a later process with the same pid (after
	// a reboot of the host): processStamp at the start. Empty in a record of
	// an older daemon and where the system gives none — then the pid decides.
	Process string `json:"process,omitempty"`
}

// commandView is the REST shape of one command.
type commandView struct {
	Name       string `json:"name"`
	Command    string `json:"command"`
	State      string `json:"state"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	ExitCode   *int   `json:"exit_code"`
	Client     string `json:"client"`
	Log        string `json:"log,omitempty"`
}

// commandRunner holds the configured commands and the outcome directory.
type commandRunner struct {
	commands map[string]string
	// dir is where outcomes live: beside the daemon's log (tmpfs on a router,
	// so a run wears no flash), or the state dir for a terminal run.
	dir string
	// env is the daemon-provided environment for every command (LXD_*).
	env []string
	// spawn starts the wrapper detached and returns its pid and processStamp;
	// tests swap it.
	spawn func(dir, name, command string, env []string) (int, string, error)
	// alive reports whether the process of a run still runs; tests swap it.
	alive func(run commandRun) bool

	access sync.Mutex
	// runs are the runs this daemon started, by name: what view needs while
	// the record on disk has no pid yet, or never got one.
	runsAccess sync.Mutex
	runs       map[string]commandRun
}

// newCommandRunner prepares the outcome directory and clears outcomes of names
// no longer configured, so a renamed command does not show a stranger's result.
// A directory that fails checkOutcomeDir is left alone: the routes answer 503
// until it is fixed.
func newCommandRunner(commands map[string]string, dir string, env []string) (*commandRunner, error) {
	runner := &commandRunner{
		commands: commands,
		dir:      dir,
		env:      env,
		spawn:    spawnDetached,
		alive:    runAlive,
		runs:     make(map[string]commandRun),
	}
	if checkOutcomeDir(dir) != nil {
		return runner, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, E.Cause(err, "read command outcome directory ", dir)
	}
	for _, entry := range entries {
		name, isRecord := strings.CutSuffix(entry.Name(), ".json")
		if _, configured := commands[name]; !isRecord || configured || !commandNamePattern.MatchString(name) {
			continue
		}
		// Only a record of a run is ours to remove, with its log and exit code.
		if _, recorded := runner.recordedRun(name); !recorded {
			continue
		}
		for _, path := range []string{runner.logPath(name), runner.exitPath(name), runner.runPath(name)} {
			_ = os.Remove(path)
		}
	}
	return runner, nil
}

// checkOutcomeDir checks the directory where root writes what commands and
// hooks leave behind, before every use, and creates a missing one (0700). It
// lies beside the daemon's log, on a router in /tmp, where anybody may have
// taken the name first: besides the rule of SPEC 183 §2.1 it must be no link
// and be closed to group and others.
func checkOutcomeDir(path string) *pathProblem {
	info, err := trustLstat(path)
	if err == nil && info.mode&fs.ModeSymlink != 0 {
		return &pathProblem{kind: problemNotRegular, path: path, text: path + " is a symbolic link"}
	}
	if problem := checkDaemonFolder(path); problem != nil {
		return problem
	}
	info, err = trustLstat(path)
	if err != nil {
		return &pathProblem{kind: problemUnreadable, path: path, text: path + " cannot be read: " + err.Error()}
	}
	if info.known && info.mode.Perm()&0o077 != 0 {
		return &pathProblem{kind: problemNotRegular, path: path, text: path + " has mode " + formatMode(info.mode) + ", the daemon's own has 0700"}
	}
	return nil
}

// commandsUnavailable checks the outcome directory before a command route
// touches it: the 503 text, "" when it passes (SPEC 183 §3.3).
func (c *controller) commandsUnavailable() string {
	problem := checkOutcomeDir(c.commands.dir)
	c.paths.record(gateCommands, c.commands.dir, problem, "")
	if problem != nil {
		return gateUnavailableText(gateCommands, c.commands.dir, problem)
	}
	return ""
}

// checkOutcomeFolders checks both outcome directories at the start of the
// daemon, so the WARN does not wait for the first command or hook.
func (c *controller) checkOutcomeFolders() {
	if c.commands != nil {
		c.commandsUnavailable()
	}
	if c.hooks != nil {
		c.hooks.paths = c.paths
		if c.hooks.enabled {
			c.hooks.logTrusted()
		}
	}
}

func (r *commandRunner) runPath(name string) string  { return filepath.Join(r.dir, name+".json") }
func (r *commandRunner) logPath(name string) string  { return filepath.Join(r.dir, name+".log") }
func (r *commandRunner) exitPath(name string) string { return filepath.Join(r.dir, name+".exit") }

// view reads the outcome of one command from its files. withLog adds the log
// tail (only the single-command GET carries it).
func (r *commandRunner) view(name string, withLog bool) commandView {
	view := commandView{Name: name, Command: r.commands[name], State: commandIdle}
	run, recorded := r.recordedRun(name)
	if !recorded {
		return view
	}
	starting := false
	if run.PID == 0 {
		// The record as written before the spawn: this daemon knows the rest.
		// A run no daemon knows ended before its process was recorded.
		r.runsAccess.Lock()
		current := r.runs[name]
		r.runsAccess.Unlock()
		if current.StartedAt == run.StartedAt {
			run = current
			starting = run.PID == 0
		}
	}
	view.StartedAt = run.StartedAt
	view.Client = run.Client
	code, finishedAt, finished := r.exitCode(name)
	if !finished {
		if starting || r.alive(run) {
			view.State = commandRunning
		} else if code, finishedAt, finished = r.exitCode(name); !finished {
			// Looked at twice: the process may have written its code and gone
			// between the first look and the check of the process.
			view.State = commandLost
		}
	}
	if finished {
		view.State, view.ExitCode, view.FinishedAt = commandDone, &code, finishedAt
	}
	if withLog {
		view.Log = tailFile(r.logPath(name), commandLogTail)
	}
	return view
}

// exitCode reads what the wrapper recorded at the end of a run. The shell
// creates the file before it writes the code, so an empty one is a run that
// has not ended yet.
func (r *commandRunner) exitCode(name string) (code int, finishedAt string, finished bool) {
	info, err := os.Stat(r.exitPath(name))
	if err != nil {
		return 0, "", false
	}
	raw, err := os.ReadFile(r.exitPath(name))
	if err != nil {
		return 0, "", false
	}
	if code, err = strconv.Atoi(strings.TrimSpace(string(raw))); err != nil {
		return 0, "", false
	}
	return code, info.ModTime().UTC().Format(time.RFC3339), true
}

// recordedRun reads the record of the last run of name, false when there is
// none.
func (r *commandRunner) recordedRun(name string) (commandRun, bool) {
	var run commandRun
	content, err := os.ReadFile(r.runPath(name))
	if err != nil || json.Unmarshal(content, &run) != nil || run.StartedAt == "" {
		return commandRun{}, false
	}
	return run, true
}

// record writes the record of a run through a new file and a rename: a
// reader never sees half of it, and nothing is written through a link.
func (r *commandRunner) record(name string, run commandRun) error {
	r.runsAccess.Lock()
	r.runs[name] = run
	r.runsAccess.Unlock()
	encoded, err := json.Marshal(run)
	if err != nil {
		return err
	}
	return (&store{dir: r.dir}).writeAtomic(r.runPath(name), encoded)
}

// start spawns the named command for client. Serialised per runner: the check
// "already running" and the spawn must not race two POSTs into two processes.
func (r *commandRunner) start(name, client string) (commandView, error) {
	r.access.Lock()
	defer r.access.Unlock()
	command, configured := r.commands[name]
	if !configured {
		return commandView{}, errCommandUnknown
	}
	if current := r.view(name, false); current.State == commandRunning {
		return current, errCommandRunning
	}
	// The old outcome goes record first: without it the rest is not read.
	for _, path := range []string{r.runPath(name), r.exitPath(name), r.logPath(name)} {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return commandView{}, E.Cause(err, "clear the last outcome of command ", name)
		}
	}
	// The record is on disk before the process exists: a daemon that dies in
	// between leaves a run that is lost, not one nobody knows about.
	run := commandRun{StartedAt: nowStamp(), Client: client}
	if err := r.record(name, run); err != nil {
		return commandView{}, E.Cause(err, "record command ", name)
	}
	env := append([]string{"LXD_CLIENT=" + client}, r.env...)
	pid, process, err := r.spawn(r.dir, name, command, env)
	if err != nil {
		_ = os.Remove(r.runPath(name))
		_ = os.Remove(r.logPath(name))
		return commandView{}, E.Cause(err, "start command ", name)
	}
	run.PID, run.Process = pid, process
	if err := r.record(name, run); err != nil {
		// The command runs; until the daemon restarts its state is known here.
		log.Error(E.Cause(err, "lxd: record the process of command ", name))
	}
	log.Info("lxd: command ", name, " started by ", client, " (pid ", pid, ")")
	return r.view(name, false), nil
}

var (
	errCommandUnknown = errors.New("no such command")
	errCommandRunning = errors.New("command is already running")
)

// pidAlive: signal 0 reaches a live process (or one we may not signal — still alive).
func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = process.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, os.ErrPermission)
}

// runAlive: the process of a run is alive and is that very process, not a
// later one that got its pid.
func runAlive(run commandRun) bool {
	if !pidAlive(run.PID) {
		return false
	}
	if run.Process == "" {
		return true
	}
	current := processStamp(run.PID)
	return current == "" || current == run.Process
}

// tailFile returns the last limit bytes of a file, "" when absent.
func tailFile(path string, limit int64) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	if info.Size() > limit {
		if _, err := file.Seek(info.Size()-limit, io.SeekStart); err != nil {
			return ""
		}
	}
	content, err := io.ReadAll(file)
	if err != nil {
		return ""
	}
	return string(content)
}

// commandEnv is the daemon-provided environment of every command: facts about
// the host from the daemon, never input from the client. PATH is set when the
// daemon has none (procd starts services with a bare environment).
func commandEnv(platform platformInfo, stateDir, executable string) []string {
	env := []string{
		"LXD_PLATFORM=" + platform.platform,
		"LXD_VERSION=" + C.Version,
		"LXD_INIT_SYSTEM=" + platform.initSystem,
		"LXD_STATE_DIR=" + stateDir,
		"LXD_BIN=" + executable,
	}
	if os.Getenv("PATH") == "" {
		env = append(env, "PATH=/usr/sbin:/usr/bin:/sbin:/bin")
	}
	return env
}

// commandOutcomeDir is where outcomes live: beside the daemon's log when it
// has one (tmpfs on a router — a run wears no flash), else in the state dir.
func commandOutcomeDir(logFile, stateDir string) string {
	if logFile != "" {
		return filepath.Join(filepath.Dir(logFile), "commands")
	}
	return filepath.Join(stateDir, "commands")
}

// ---- REST ----

func (c *controller) handleCommandList(writer http.ResponseWriter, request *http.Request) {
	if text := c.commandsUnavailable(); text != "" {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": text})
		return
	}
	names := make([]string, 0, len(c.commands.commands))
	for name := range c.commands.commands {
		names = append(names, name)
	}
	sort.Strings(names)
	views := make([]commandView, 0, len(names))
	for _, name := range names {
		views = append(views, c.commands.view(name, false))
	}
	writeJSON(writer, http.StatusOK, map[string]any{"commands": views})
}

func (c *controller) handleCommandGet(writer http.ResponseWriter, request *http.Request) {
	name := request.PathValue("name")
	if _, configured := c.commands.commands[name]; !configured {
		writeJSON(writer, http.StatusNotFound, map[string]any{"error": "no such command"})
		return
	}
	if text := c.commandsUnavailable(); text != "" {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": text})
		return
	}
	writeJSON(writer, http.StatusOK, c.commands.view(name, true))
}

// handleCommandStart: the contract "a client passes nothing" is enforced, not
// documented — a non-empty body is a 400.
func (c *controller) handleCommandStart(writer http.ResponseWriter, request *http.Request) {
	name := request.PathValue("name")
	if request.Body != nil {
		probe := make([]byte, 1)
		if n, _ := request.Body.Read(probe); n > 0 {
			writeJSON(writer, http.StatusBadRequest, map[string]any{"error": "commands take no input"})
			return
		}
	}
	if text := c.commandsUnavailable(); text != "" {
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"error": text})
		return
	}
	view, err := c.commands.start(name, clientNameOf(request, c.clients))
	switch {
	case errors.Is(err, errCommandUnknown):
		writeJSON(writer, http.StatusNotFound, map[string]any{"error": "no such command"})
	case errors.Is(err, errCommandRunning):
		writeJSON(writer, http.StatusConflict, view)
	case err != nil:
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"error": err.Error()})
	default:
		writeJSON(writer, http.StatusAccepted, view)
	}
}

// clientNameOf names the caller for the audit line and LXD_CLIENT: the trusted
// client's name by certificate, "operator" over the Bearer path.
func clientNameOf(request *http.Request, clients *clientRegistry) string {
	if clients != nil && request.TLS != nil && len(request.TLS.PeerCertificates) > 0 {
		if name, found := clients.nameOf(fingerprintOf(request.TLS.PeerCertificates[0].Raw)); found {
			return name
		}
	}
	return "operator"
}
