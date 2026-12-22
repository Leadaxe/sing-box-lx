//go:build with_lxd && darwin

package lxd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// nextTagAfterKey returns the first XML tag following the given <key> entry,
// so assertions survive indentation changes but still verify tag adjacency.
func nextTagAfterKey(t *testing.T, plist, key string) string {
	t.Helper()
	marker := "<key>" + key + "</key>"
	idx := strings.Index(plist, marker)
	if idx < 0 {
		t.Fatalf("plist has no %s", marker)
	}
	rest := strings.TrimLeft(plist[idx+len(marker):], " \t\n")
	end := strings.Index(rest, "\n")
	if end < 0 {
		end = len(rest)
	}
	return strings.TrimSpace(rest[:end])
}

// capture runs fn with stdout redirected to a pipe and returns what it wrote.
func capture(t *testing.T, fn func() error) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	original := os.Stdout
	os.Stdout = writer
	runErr := fn()
	os.Stdout = original
	_ = writer.Close()
	buf := make([]byte, 1<<16)
	n, _ := reader.Read(buf)
	_ = reader.Close()
	if runErr != nil {
		t.Fatalf("dry run returned an error: %v", runErr)
	}
	return string(buf[:n])
}

// TestDryRunInstallTouchesNothing: --dry-run must be safe to run anywhere,
// including without root — it reports the plan and writes nothing. The user
// scope is used because its paths are the ones a test can legitimately check.
func TestDryRunInstallTouchesNothing(t *testing.T) {
	scope := userScope()
	_, plistExistedBefore := os.Stat(scope.plist)

	out := capture(t, func() error {
		return InstallUserService([]string{"lxd", "--state-dir", "/tmp/lxd-dry-run"}, true)
	})

	if !strings.Contains(out, "dry run") || !strings.Contains(out, "nothing was installed") {
		t.Fatalf("dry run must say it changed nothing; got:\n%s", out)
	}
	if !strings.Contains(out, "<key>ProgramArguments</key>") {
		t.Fatalf("dry run must show the plist; got:\n%s", out)
	}
	if !strings.Contains(out, "--state-dir") || !strings.Contains(out, "/tmp/lxd-dry-run") {
		t.Fatalf("dry run plist must carry the daemon args; got:\n%s", out)
	}
	// The plist must be exactly as absent (or as present) as it was before.
	if _, plistExistsNow := os.Stat(scope.plist); (plistExistsNow == nil) != (plistExistedBefore == nil) {
		t.Fatal("dry run must not create or remove the plist")
	}
	if _, err := os.Stat("/tmp/lxd-dry-run"); !os.IsNotExist(err) {
		t.Fatal("dry run must not create the state dir")
	}
}

func TestBuildPlist(t *testing.T) {
	programArgs := []string{"/usr/local/bin/sing-box", "lxd", "--listen", "127.0.0.1:9090"}
	logPath := "/Library/Application Support/sing-box-lxd/lxd.log"
	plist := buildPlist(launchdLabel, programArgs, logPath)

	if nextTagAfterKey(t, plist, "Label") != "<string>"+launchdLabel+"</string>" {
		t.Fatal("Label must be the launchd label")
	}

	// Every program argument must appear as its own <string>, in call order —
	// launchd feeds ProgramArguments to execve positionally.
	lastIdx := -1
	for _, arg := range programArgs {
		idx := strings.Index(plist, "<string>"+arg+"</string>")
		if idx < 0 {
			t.Fatal("missing program argument:", arg)
		}
		if idx <= lastIdx {
			t.Fatal("program argument out of order:", arg)
		}
		lastIdx = idx
	}

	// RunAtLoad + KeepAlive keep the daemon supervised across crashes/reboots.
	if nextTagAfterKey(t, plist, "RunAtLoad") != "<true/>" {
		t.Fatal("RunAtLoad must be true")
	}
	if nextTagAfterKey(t, plist, "KeepAlive") != "<true/>" {
		t.Fatal("KeepAlive must be true")
	}
	// launchd's own 20 s would kill the daemon in the middle of a core close
	// (up to 31 s, SPEC 182).
	if got := nextTagAfterKey(t, plist, "ExitTimeOut"); got != "<integer>50</integer>" {
		t.Fatalf("ExitTimeOut must be 50, got %s", got)
	}

	// Both stdout and stderr land in the same log file.
	wantLog := "<string>" + logPath + "</string>"
	if nextTagAfterKey(t, plist, "StandardOutPath") != wantLog {
		t.Fatal("StandardOutPath must be the log path")
	}
	if nextTagAfterKey(t, plist, "StandardErrorPath") != wantLog {
		t.Fatal("StandardErrorPath must be the log path")
	}
}

func TestBuildPlistEscapesArguments(t *testing.T) {
	rawArg := `--token=a&b<c>d`
	plist := buildPlist(launchdLabel, []string{"/bin/daemon", rawArg}, "/tmp/lxd.log")
	if !strings.Contains(plist, "<string>--token=a&amp;b&lt;c&gt;d</string>") {
		t.Fatal("special characters in an argument must be XML-escaped")
	}
	if strings.Contains(plist, rawArg) {
		t.Fatal("raw unescaped argument leaked into the plist")
	}
}

func TestPlistEscape(t *testing.T) {
	for _, testCase := range []struct {
		in   string
		want string
	}{
		{"", ""},
		{"plain-arg", "plain-arg"},
		{"&<>", "&amp;&lt;&gt;"},
		{"a&&b<<c>>d", "a&amp;&amp;b&lt;&lt;c&gt;&gt;d"},
	} {
		if got := plistEscape(testCase.in); got != testCase.want {
			t.Fatalf("plistEscape(%q) = %q, want %q", testCase.in, got, testCase.want)
		}
	}
}

func TestDefaultServiceStateDir(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	for _, user := range []bool{false, true} {
		dir := DefaultServiceStateDir(user)
		// A launchd unit runs with cwd "/" — a relative state dir would land there.
		if !filepath.IsAbs(dir) {
			t.Fatalf("state dir must be absolute (user=%v): %s", user, dir)
		}
		if filepath.Base(dir) != "state" {
			t.Fatalf("state dir must end in /state (user=%v): %s", user, dir)
		}
	}

	if !strings.HasPrefix(DefaultServiceStateDir(true), home+string(filepath.Separator)) {
		t.Fatal("user state dir must live under the home directory:", DefaultServiceStateDir(true))
	}
	if !strings.HasPrefix(DefaultServiceStateDir(false), "/Library/") {
		t.Fatal("system state dir must live under /Library:", DefaultServiceStateDir(false))
	}
}

func TestServiceScopes(t *testing.T) {
	system := systemScope()
	if system.user {
		t.Fatal("system scope must not be flagged as user")
	}
	if !filepath.IsAbs(system.plist) {
		t.Fatal("system plist path must be absolute:", system.plist)
	}
	if system.bootTgt != "system" {
		t.Fatal("system boot target must be \"system\":", system.bootTgt)
	}
	if !system.needRoot {
		t.Fatal("installing a LaunchDaemon must require root")
	}

	user := userScope()
	if !user.user {
		t.Fatal("user scope must be flagged as user")
	}
	if !filepath.IsAbs(user.plist) {
		t.Fatal("user plist path must be absolute:", user.plist)
	}
	if !strings.HasPrefix(user.bootTgt, "gui/") {
		t.Fatal("user boot target must be in the gui domain:", user.bootTgt)
	}
	if user.bootTgt != "gui/"+strconv.Itoa(os.Getuid()) {
		t.Fatal("user boot target must carry the current uid:", user.bootTgt)
	}
	if user.needRoot {
		t.Fatal("installing a LaunchAgent must not require root")
	}
}

// useOwnerLstat swaps the stat behind the invariant walks for one test.
func useOwnerLstat(t *testing.T, lstat func(string) (ownerInfo, error)) {
	t.Helper()
	saved := ownerLstat
	ownerLstat = lstat
	t.Cleanup(func() { ownerLstat = saved })
}

// rootOwnsEverything reports the real file tree as if root owned it with no
// group/other write — the state install produces, without needing root.
func rootOwnsEverything(path string) (ownerInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return ownerInfo{}, err
	}
	return ownerInfo{mode: info.Mode() &^ 0o022}, nil
}

// realTempDir resolves t.TempDir: on macOS it sits under /var, a symlink the
// invariant rightly refuses.
func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestBuildPlistRoundTrip(t *testing.T) {
	programArgs := []string{
		"/Library/PrivilegedHelperTools/sing-box-lxd",
		"lxd", "--state-dir", "/Library/Application Support/sing-box-lxd/state",
		"-c", "/tmp/a&b<c>.json",
	}
	program, arguments, err := parsePlistProgram([]byte(buildPlist(launchdLabel, programArgs, "/tmp/lxd.log")))
	if err != nil {
		t.Fatal(err)
	}
	if program != programArgs[0] || !slices.Equal(arguments, programArgs) {
		t.Fatalf("round trip: program %q args %q", program, arguments)
	}
}

func TestBuildPlistProgramKey(t *testing.T) {
	// launchd prefers Program over ProgramArguments[0]; so does status.
	withProgram := `<?xml version="1.0"?><plist version="1.0"><dict>
<key>EnvironmentVariables</key><dict><key>Program</key><string>/nested/ignored</string></dict>
<key>Program</key><string>/usr/local/libexec/sing-box</string>
<key>ProgramArguments</key><array><string>sing-box</string><integer>1</integer><string>lxd</string></array>
</dict></plist>`
	program, arguments, err := parsePlistProgram([]byte(withProgram))
	if err != nil {
		t.Fatal(err)
	}
	if program != "/usr/local/libexec/sing-box" || !slices.Equal(arguments, []string{"sing-box", "lxd"}) {
		t.Fatalf("program %q args %q", program, arguments)
	}
	if _, _, err = parsePlistProgram([]byte(`<plist><dict><key>Label</key><string>x</string></dict></plist>`)); err == nil {
		t.Fatal("a plist without a program must be an error")
	}
}

func TestServiceLaunchctlPrint(t *testing.T) {
	output := "system/com.leadaxe.sing-box-lxd = {\n" +
		"\tactive count = 1\n" +
		"\tpath = /Library/LaunchDaemons/com.leadaxe.sing-box-lxd.plist\n" +
		"\ttype = LaunchDaemon\n" +
		"\tstate = running\n" +
		"\n" +
		"\tprogram = /Library/PrivilegedHelperTools/sing-box-lxd\n" +
		"\targuments = {\n" +
		"\t\t/Library/PrivilegedHelperTools/sing-box-lxd\n" +
		"\t}\n" +
		"\tendpoints = {\n" +
		"\t\t\"com.example\" = {\n" +
		"\t\t\tstate = active\n" +
		"\t\t\tpid = 1\n" +
		"\t\t}\n" +
		"\t}\n" +
		"\tpid = 86234\n" +
		"}\n"
	state, pid, program := parseLaunchctlPrint(output)
	if state != "running" || pid != "86234" || program != "/Library/PrivilegedHelperTools/sing-box-lxd" {
		t.Fatalf("state %q pid %q program %q", state, pid, program)
	}
}

// TestDryRunSystemInstallPlansCopy: the system dry run shows the whole copy
// plan and a plist that runs the copy, and creates nothing.
func TestDryRunSystemInstallPlansCopy(t *testing.T) {
	useOwnerLstat(t, rootOwnsEverything)
	execDir := filepath.Join(realTempDir(t), "lxd-bin")
	target := filepath.Join(execDir, execCopyName)
	self, err := resolveOwnExecutable()
	if err != nil {
		t.Fatal(err)
	}
	daemonArgs := []string{"lxd", "--state-dir", "/tmp/lxd-dry-run"}
	var out bytes.Buffer
	if err = printPlan(&out, systemScope(), daemonArgs, execDir, true); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{
		"lxd: dry run — nothing was installed.",
		"lxd: would create " + execDir + " (root:wheel 0755)",
		"lxd: would copy " + self + " -> " + target,
		"chown root:wheel, chmod 0755, verify sha256, rename into place",
		"lxd: would write sidecar " + filepath.Join(execDir, installMarkerName) + " (root:wheel 0644)",
		"lxd: dry run result: plist ProgramArguments[0] = " + target,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	program, arguments, err := parsePlistProgram([]byte(text[strings.Index(text, "<?xml"):]))
	if err != nil {
		t.Fatal(err)
	}
	// Only ProgramArguments[0] changes; the daemon arguments ride as before.
	if program != target || !slices.Equal(arguments[1:], daemonArgs) {
		t.Fatalf("plist runs %q with %q", program, arguments)
	}
	if _, err = os.Lstat(execDir); !os.IsNotExist(err) {
		t.Fatal("dry run must not create the exec dir")
	}
}

func TestDryRunSystemInstallRefusesUnsafeExecDir(t *testing.T) {
	// Real ownership: a test's temp dir belongs to the user running it.
	execDir := filepath.Join(realTempDir(t), "lxd-bin")
	var out bytes.Buffer
	err := printPlan(&out, systemScope(), []string{"lxd"}, execDir, true)
	if os.Geteuid() == 0 {
		t.Skip("running as root: the temp dir may well be root-owned")
	}
	if err == nil || !strings.Contains(err.Error(), "must be root-owned and not group/world-writable") {
		t.Fatalf("a user-owned exec dir must be refused, got %v", err)
	}
	if !strings.Contains(out.String(), "lxd: dry run result: would refuse:") {
		t.Fatalf("the refusal must be printed:\n%s", out.String())
	}
}

// squash collapses runs of spaces so assertions survive column alignment.
func squash(text string) string {
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool { return r == ' ' }), " ")
}

// testServiceEnv is a machine in a temp dir: scopes, exec dir and a source
// binary of its own; launchctl is a no-op and root owns every file
// (rootOwnsEverything). root=true opens the system scope; chown stays off.
func testServiceEnv(t *testing.T) (serviceEnv, *bytes.Buffer, string) {
	t.Helper()
	useOwnerLstat(t, rootOwnsEverything)
	base := realTempDir(t)
	for _, dir := range []string{"bundle", "PrivilegedHelperTools", "LaunchDaemons", "LaunchAgents"} {
		if err := os.Mkdir(filepath.Join(base, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	out := &bytes.Buffer{}
	env := serviceEnv{
		out:     out,
		source:  filepath.Join(base, "bundle", "sing-box"),
		execDir: filepath.Join(base, "PrivilegedHelperTools"),
		root:    true,
		system: serviceScope{
			plist:    filepath.Join(base, "LaunchDaemons", launchdLabel+".plist"),
			logPath:  filepath.Join(base, "support-system", "lxd.log"),
			bootTgt:  "gui/2147483646",
			needRoot: true,
		},
		user: serviceScope{
			user:    true,
			plist:   filepath.Join(base, "LaunchAgents", launchdLabel+".plist"),
			logPath: filepath.Join(base, "support-user", "lxd.log"),
			bootTgt: "gui/2147483646",
		},
		load:   func(serviceScope) error { return nil },
		unload: func(serviceScope) error { return nil },
	}
	useLaunchdProbe(t, func(serviceScope) (string, bool) { return "running (test), pid 1", true })
	return env, out, base
}

// useLaunchdProbe replaces the launchd query for one test.
func useLaunchdProbe(t *testing.T, probe func(serviceScope) (string, bool)) {
	t.Helper()
	previous := probeLaunchd
	probeLaunchd = probe
	t.Cleanup(func() { probeLaunchd = previous })
}

// setSource puts a new core binary into the bundle — a launcher update.
func setSource(t *testing.T, env serviceEnv, content string) string {
	t.Helper()
	if err := os.WriteFile(env.source, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return shaOf([]byte(content))
}

// TestServiceStateTransitions walks the state machine of SPEC 100 §2.7:
// none → copy only → installed → (core update) → copy only (--keep-copy) →
// installed → none, and copy only → none.
func TestServiceStateTransitions(t *testing.T) {
	env, out, base := testServiceEnv(t)
	callerSHA := setSource(t, env, "core v1")
	copyPath := filepath.Join(env.execDir, execCopyName)
	exists := func(path string) bool { _, err := os.Lstat(path); return err == nil }

	for _, step := range []struct {
		name        string
		action      func() error
		newCore     string // non-empty: the launcher updated its bundle first
		wantVerdict ServiceVerdict
		wantOutput  string
		wantPlist   bool
		wantCopy    bool
	}{
		{"none", nil, "", ServiceNotInstalled, "lxd: verdict: NOT INSTALLED", false, false},
		{"copy: none → copy only", env.copyOnly, "", ServiceCopyOnly, "lxd: copied ", false, true},
		{"copy again: no-op", env.copyOnly, "", ServiceCopyOnly, "lxd: already up to date " + shaOf([]byte("core v1")), false, true},
		{"install: copy only → installed, no second copy", func() error { return env.installSystem([]string{"lxd", "--state-dir", "/x"}) }, "", ServiceOK, "copy skipped", true, true},
		{"core updated, not yet copied", nil, "core v2", ServiceMismatch, "differs from this one", true, true},
		{"copy under an installed service keeps it bound", env.copyOnly, "", ServiceOK, "lxd: copied ", true, true},
		{"uninstall --keep-copy: installed → copy only", func() error { return env.uninstall(false, true, false) }, "", ServiceCopyOnly, "lxd: copy kept for non-service use: " + copyPath + "; remove with --service=uninstall without --keep-copy", false, true},
		{"uninstall --keep-copy without a service: no-op", func() error { return env.uninstall(false, true, false) }, "", ServiceCopyOnly, "lxd: copy kept for non-service use: " + copyPath, false, true},
		{"install: copy only → installed again", func() error { return env.installSystem([]string{"lxd"}) }, "", ServiceOK, "copy skipped", true, true},
		{"uninstall: installed → none", func() error { return env.uninstall(false, false, false) }, "", ServiceNotInstalled, "lxd: removed copy ", false, false},
		{"copy: none → copy only", env.copyOnly, "", ServiceCopyOnly, "lxd: wrote sidecar", false, true},
		{"uninstall: copy only → none", func() error { return env.uninstall(false, false, false) }, "", ServiceNotInstalled, "lxd: removed copy ", false, false},
	} {
		out.Reset()
		if step.newCore != "" {
			callerSHA = setSource(t, env, step.newCore)
		}
		if step.action != nil {
			if err := step.action(); err != nil {
				t.Fatalf("%s: %v\n%s", step.name, err, out.String())
			}
		}
		actionOutput := out.String()
		verdict, err := env.status(callerSHA)
		if err != nil {
			t.Fatalf("%s: status: %v", step.name, err)
		}
		if verdict != step.wantVerdict {
			t.Fatalf("%s: verdict %s (exit %d), want %s:\n%s", step.name, verdict, verdict.ExitCode(), step.wantVerdict, out.String())
		}
		if !strings.Contains(squash(out.String()), step.wantOutput) {
			t.Fatalf("%s: missing %q in:\n%s", step.name, step.wantOutput, out.String())
		}
		if exists(env.system.plist) != step.wantPlist || exists(copyPath) != step.wantCopy {
			t.Fatalf("%s: plist=%v copy=%v, want %v/%v\n%s", step.name, exists(env.system.plist), exists(copyPath), step.wantPlist, step.wantCopy, actionOutput)
		}
		if marker, found, _ := readInstallMarker(env.execDir); found {
			wantPlist := ""
			if step.wantPlist {
				wantPlist = env.system.plist
			}
			copySHA, _ := sha256File(copyPath, maxExecutableSize)
			if marker.PlistPath != wantPlist || marker.Label != launchdLabel || marker.SHA256 != copySHA {
				t.Fatalf("%s: sidecar %+v, copy sha256 %s", step.name, marker, copySHA)
			}
		} else if step.wantCopy {
			t.Fatalf("%s: the copy has no sidecar", step.name)
		}
	}
	// The exec dir holds only what install put there, and outlives it.
	if entries, err := os.ReadDir(env.execDir); err != nil || len(entries) != 0 {
		t.Fatalf("uninstall must leave the exec dir empty and in place: %v %v", entries, err)
	}
	_ = base
}

// TestServiceStatusAnomalies: every state outside the machine is reported
// with a reason and exit code 2.
func TestServiceStatusAnomalies(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		arrange     func(t *testing.T, env serviceEnv, base string)
		wantVerdict ServiceVerdict
		wantReason  string
	}{
		{"sidecar without its copy", func(t *testing.T, env serviceEnv, base string) {
			mustDo(t, env.copyOnly())
			mustDo(t, os.Remove(filepath.Join(env.execDir, execCopyName)))
		}, ServiceMismatch, "is missing but its sidecar remains"},
		{"copy altered behind the sidecar", func(t *testing.T, env serviceEnv, base string) {
			mustDo(t, env.installSystem([]string{"lxd"}))
			mustDo(t, os.WriteFile(filepath.Join(env.execDir, execCopyName), []byte("tampered"), 0o755))
		}, ServiceMismatch, "differs from its sidecar"},
		{"copy bound to a vanished plist", func(t *testing.T, env serviceEnv, base string) {
			mustDo(t, env.installSystem([]string{"lxd"}))
			mustDo(t, os.Remove(env.system.plist))
		}, ServiceMismatch, "which is absent"},
		{"plist runs a root-owned binary that is not a copy", func(t *testing.T, env serviceEnv, base string) {
			other := filepath.Join(base, "bundle", "root-owned-sing-box")
			mustDo(t, os.WriteFile(other, []byte("core v1"), 0o755))
			mustDo(t, os.WriteFile(env.system.plist, []byte(buildPlist(launchdLabel, []string{other, "lxd"}, env.system.logPath)), 0o644))
		}, ServiceMismatch, "not an installed copy (sing-box-lxd with its sidecar)"},
		{"plist runs a file named like the copy, without a sidecar", func(t *testing.T, env serviceEnv, base string) {
			other := filepath.Join(base, "bundle", execCopyName)
			mustDo(t, os.WriteFile(other, []byte("core v1"), 0o755))
			mustDo(t, os.WriteFile(env.system.plist, []byte(buildPlist(launchdLabel, []string{other, "lxd"}, env.system.logPath)), 0o644))
		}, ServiceMismatch, "no sidecar next to"},
		{"plist runs the lx.11 file name, sidecar and all", func(t *testing.T, env serviceEnv, base string) {
			earlier := placeEarlierBuild(t, env, "core v1")
			mustDo(t, os.WriteFile(env.system.plist, []byte(buildPlist(launchdLabel, []string{earlier, "lxd"}, env.system.logPath)), 0o644))
		}, ServiceMismatch, "not an installed copy"},
		{"plist runs the user-writable bundle binary", func(t *testing.T, env serviceEnv, base string) {
			bundle := filepath.Join(base, "bundle")
			useOwnerLstat(t, func(path string) (ownerInfo, error) {
				info, err := rootOwnsEverything(path)
				if err == nil && strings.HasPrefix(path, bundle) {
					info.uid = 501
				}
				return info, err
			})
			mustDo(t, os.WriteFile(env.system.plist, []byte(buildPlist(launchdLabel, []string{env.source, "lxd"}, env.system.logPath)), 0o644))
		}, ServiceUnsafe, "owned by uid 501"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			env, out, base := testServiceEnv(t)
			callerSHA := setSource(t, env, "core v1")
			testCase.arrange(t, env, base)
			out.Reset()
			verdict, err := env.status(callerSHA)
			if err != nil {
				t.Fatal(err)
			}
			if verdict != testCase.wantVerdict || verdict.ExitCode() != 2 {
				t.Fatalf("verdict %s exit %d, want %s exit 2:\n%s", verdict, verdict.ExitCode(), testCase.wantVerdict, out.String())
			}
			if !strings.Contains(out.String(), "lxd: verdict: "+testCase.wantVerdict.String()+" — ") || !strings.Contains(out.String(), testCase.wantReason) {
				t.Fatalf("verdict line must carry %q:\n%s", testCase.wantReason, out.String())
			}
		})
	}
}

func mustDo(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestServiceStatusUserAgent(t *testing.T) {
	env, out, _ := testServiceEnv(t)
	callerSHA := setSource(t, env, "core v1")
	mustDo(t, os.WriteFile(env.user.plist, []byte(buildPlist(launchdLabel, []string{env.source, "lxd"}, env.user.logPath)), 0o644))
	verdict, err := env.status(callerSHA)
	if err != nil || verdict != ServiceOK {
		t.Fatalf("verdict %s err %v:\n%s", verdict, err, out.String())
	}
	text := squash(out.String())
	for _, want := range []string{"[user scope, LaunchAgent]", "not required for a per-user agent", "launchd: running (test)"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, out.String())
		}
	}
}

func TestDryRunCopyPlansOnlyTheCopy(t *testing.T) {
	useOwnerLstat(t, rootOwnsEverything)
	execDir := filepath.Join(realTempDir(t), "lxd-bin")
	var out bytes.Buffer
	env := serviceEnv{out: &out, execDir: execDir, createExecDir: true}
	mustDo(t, env.planCopy())
	text := out.String()
	for _, want := range []string{"lxd: dry run — nothing was copied.", "lxd: would copy ", "lxd: would write sidecar", "no plist written, launchd untouched"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Contains(text, "<plist") {
		t.Fatal("copy must not plan a plist")
	}
	if _, err := os.Lstat(execDir); !os.IsNotExist(err) {
		t.Fatal("dry run must not create the exec dir")
	}
}

// TestServiceStatusNotRunning: a consistent install whose job launchd does
// not run (a bootstrap that failed, a bootout without bootstrap) is NOT
// RUNNING, exit 5, with the bootstrap command in the reason — not OK.
func TestServiceStatusNotRunning(t *testing.T) {
	env, out, _ := testServiceEnv(t)
	callerSHA := setSource(t, env, "core v1")
	mustDo(t, env.installSystem([]string{"lxd"}))
	useLaunchdProbe(t, func(serviceScope) (string, bool) { return "not loaded (Bad request.)", false })
	verdict, err := env.status(callerSHA)
	if err != nil || verdict != ServiceNotRunning {
		t.Fatalf("verdict %s err %v:\n%s", verdict, err, out.String())
	}
	if verdict.ExitCode() != 5 {
		t.Fatalf("exit code %d, want 5", verdict.ExitCode())
	}
	text := squash(out.String())
	for _, want := range []string{"launchd: not loaded (Bad request.)", "NOT RUNNING", "sudo launchctl bootstrap " + env.system.bootTgt + " " + env.system.plist} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, out.String())
		}
	}
	// A running job restores OK on the same disk state.
	useLaunchdProbe(t, func(serviceScope) (string, bool) { return "running, pid 42", true })
	out.Reset()
	if verdict, err = env.status(callerSHA); err != nil || verdict != ServiceOK {
		t.Fatalf("verdict %s err %v:\n%s", verdict, err, out.String())
	}
}

// TestBootstrapRetryable: only the errors of a job still going away are
// retried; a bad plist is final.
func TestBootstrapRetryable(t *testing.T) {
	for text, want := range map[string]bool{
		"Bootstrap failed: 5: Input/output error":                         true,
		"Bootstrap failed: 37: Operation already in progress":             true,
		"Bootstrap failed: 125: Domain does not support specified action": false,
		"Bootstrap failed: 2: No such file or directory":                  false,
		"": false,
	} {
		if got := bootstrapRetryable(text); got != want {
			t.Fatalf("%q: retryable %v, want %v", text, got, want)
		}
	}
}

// TestWaitUntilGone: the wait ends as soon as the job is gone, and gives up
// at the timeout with a false.
func TestWaitUntilGone(t *testing.T) {
	calls := 0
	out := &bytes.Buffer{}
	if !waitUntilGone(out, func() bool { calls++; return calls >= 3 }, time.Second, time.Millisecond) {
		t.Fatal("expected the job to be reported gone")
	}
	if calls != 3 {
		t.Fatalf("polled %d times, want 3", calls)
	}
	if waitUntilGone(out, func() bool { return false }, 30*time.Millisecond, 5*time.Millisecond) {
		t.Fatal("expected a timeout")
	}
}

// TestServiceExecDirAndLegacyLayout: a directory left where the flat copy
// belongs (an early pre-release's <label>/sing-box) blocks copy and install
// with the remedy, shows in status with exit 2, and is never deleted by
// uninstall.
func TestServiceExecDirAndLegacyLayout(t *testing.T) {
	env, out, _ := testServiceEnv(t)
	callerSHA := setSource(t, env, "core v1")
	var err error

	legacy := filepath.Join(env.execDir, execCopyName)
	mustDo(t, os.MkdirAll(filepath.Join(legacy, "sing-box"), 0o755))
	want := "target is a directory (legacy layout); remove it: sudo rm -rf " + legacy
	for name, action := range map[string]func() error{
		"copy":    env.copyOnly,
		"install": func() error { return env.installSystem([]string{"lxd"}) },
	} {
		if err = action(); err == nil || err.Error() != want {
			t.Fatalf("%s: got %v, want %q", name, err, want)
		}
	}
	if _, statErr := os.Lstat(env.system.plist); !os.IsNotExist(statErr) {
		t.Fatal("a refused install must not write the plist")
	}
	out.Reset()
	verdict, err := env.status(callerSHA)
	if err != nil || verdict != ServiceMismatch || verdict.ExitCode() != 2 || !strings.Contains(out.String(), want) {
		t.Fatalf("status must report the legacy directory with exit 2, got %s %v:\n%s", verdict, err, out.String())
	}
	out.Reset()
	mustDo(t, env.uninstall(false, false, false))
	if !strings.Contains(out.String(), "is a directory (legacy layout), left in place") {
		t.Fatalf("uninstall must explain the leftover:\n%s", out.String())
	}
	if info, statErr := os.Lstat(filepath.Join(legacy, "sing-box")); statErr != nil || !info.IsDir() {
		t.Fatal("uninstall must not delete the legacy directory")
	}
}

// placeEarlierBuild lays down what lx.11 installed: the copy named by the
// label and its sidecar, bound to the system plist. Returns the copy's path.
func placeEarlierBuild(t *testing.T, env serviceEnv, content string) string {
	t.Helper()
	earlier := filepath.Join(env.execDir, launchdLabel)
	mustDo(t, os.WriteFile(earlier, []byte(content), 0o755))
	marker := installMarker{SHA256: shaOf([]byte(content)), Version: "1.14.1-lx.11", PlistPath: env.system.plist, Label: launchdLabel}
	encoded, err := json.Marshal(marker)
	mustDo(t, err)
	mustDo(t, os.WriteFile(filepath.Join(env.execDir, launchdLabel+".install.json"), encoded, 0o644))
	return earlier
}

// TestServiceLeavesEarlierBuildFiles: the lx.11 copy (named by the label)
// and its sidecar are not this core's — copy, install and uninstall work on
// sing-box-lxd beside them and never read, rewrite or delete them.
func TestServiceLeavesEarlierBuildFiles(t *testing.T) {
	env, out, _ := testServiceEnv(t)
	callerSHA := setSource(t, env, "core v2")
	earlier := placeEarlierBuild(t, env, "core v1")
	earlierMarker := earlier + ".install.json"
	snapshot := func() (string, string) {
		binary, _ := os.ReadFile(earlier)
		marker, _ := os.ReadFile(earlierMarker)
		return string(binary), string(marker)
	}
	binaryBefore, markerBefore := snapshot()

	mustDo(t, env.installSystem([]string{"lxd"}))
	program, _, err := readPlistProgram(env.system.plist)
	mustDo(t, err)
	if program != filepath.Join(env.execDir, "sing-box-lxd") {
		t.Fatalf("the plist must run sing-box-lxd, runs %s", program)
	}
	out.Reset()
	if verdict, statusErr := env.status(callerSHA); statusErr != nil || verdict != ServiceOK {
		t.Fatalf("status %s %v:\n%s", verdict, statusErr, out.String())
	}
	mustDo(t, env.uninstall(false, false, false))
	if _, statErr := os.Lstat(filepath.Join(env.execDir, "sing-box-lxd")); !os.IsNotExist(statErr) {
		t.Fatal("uninstall must remove sing-box-lxd")
	}
	if binaryAfter, markerAfter := snapshot(); binaryAfter != binaryBefore || markerAfter != markerBefore {
		t.Fatal("the earlier build's copy and sidecar must stay untouched")
	}
}

// TestServiceDefaultExecDirCreated (SPEC 124): a clean macOS has no
// PrivilegedHelperTools until SMJobBless installs a helper. install and copy
// create the default's last component root:wheel 0755, the dry run announces
// it, status and uninstall leave it absent; a missing parent, an unsafe
// parent and an unsafe existing directory are refused as before.
func TestServiceDefaultExecDirCreated(t *testing.T) {
	env, out, base := testServiceEnv(t)
	callerSHA := setSource(t, env, "core v1")
	mustDo(t, os.Remove(env.execDir))
	absent := func() bool { _, err := os.Lstat(env.execDir); return os.IsNotExist(err) }
	created := "lxd: created " + env.execDir + " (root:wheel 0755)"

	verdict, err := env.status(callerSHA)
	if err != nil || verdict != ServiceNotInstalled || !absent() {
		t.Fatalf("status over a missing default: %s %v, absent=%v\n%s", verdict, err, absent(), out.String())
	}
	out.Reset()
	if err = env.uninstall(false, false, false); err != nil || !absent() {
		t.Fatalf("uninstall over a missing default: %v, absent=%v\n%s", err, absent(), out.String())
	}
	out.Reset()
	mustDo(t, env.planCopy())
	if !strings.Contains(out.String(), "lxd: would create "+env.execDir+" (root:wheel 0755)") || !absent() {
		t.Fatalf("dry-run copy must announce the directory and create nothing:\n%s", out.String())
	}
	out.Reset()
	mustDo(t, printPlan(out, env.system, []string{"lxd"}, env.execDir, false))
	if !strings.Contains(out.String(), "lxd: would create "+env.execDir+" (root:wheel 0755)") || !absent() {
		t.Fatalf("dry-run install must announce the directory and create nothing:\n%s", out.String())
	}

	for name, action := range map[string]func() error{
		"copy":    env.copyOnly,
		"install": func() error { return env.installSystem([]string{"lxd"}) },
	} {
		out.Reset()
		if err = action(); err != nil {
			t.Fatalf("%s over a missing default: %v\n%s", name, err, out.String())
		}
		info, statErr := os.Lstat(env.execDir)
		if statErr != nil || !info.IsDir() || info.Mode().Perm() != 0o755 || !strings.Contains(out.String(), created) {
			t.Fatalf("%s must create the default 0755 and say so: %v %v\n%s", name, info, statErr, out.String())
		}
		mustDo(t, env.uninstall(false, false, false))
		mustDo(t, os.Remove(env.execDir))
	}

	// Only the last component: a missing parent is a damaged system.
	deep := env
	deep.execDir = filepath.Join(base, "Library", "PrivilegedHelperTools")
	if err = deep.copyOnly(); err == nil || !strings.Contains(err.Error(), "its parent "+filepath.Join(base, "Library")+" does not exist") {
		t.Fatalf("a missing parent must be refused, got %v", err)
	}
	if _, statErr := os.Lstat(filepath.Join(base, "Library")); !os.IsNotExist(statErr) {
		t.Fatal("a missing parent must never be created")
	}

	// A parent failing the chain: refused before anything is created.
	useOwnerLstat(t, func(path string) (ownerInfo, error) {
		if path == base {
			return ownerInfo{uid: 501, mode: os.ModeDir | 0o755}, nil
		}
		return rootOwnsEverything(path)
	})
	if err = env.copyOnly(); err == nil || !strings.Contains(err.Error(), "must be root-owned") || !absent() {
		t.Fatalf("an unsafe parent must be refused, got %v, absent=%v", err, absent())
	}

	// An existing directory is checked as before, never repaired.
	mustDo(t, os.Mkdir(env.execDir, 0o755))
	useOwnerLstat(t, func(path string) (ownerInfo, error) {
		if path == env.execDir {
			return ownerInfo{uid: 501, mode: os.ModeDir | 0o755}, nil
		}
		return rootOwnsEverything(path)
	})
	for _, plan := range []bool{false, true} {
		run := env.copyOnly
		if plan {
			run = env.planCopy
		}
		if err = run(); err == nil || !strings.Contains(err.Error(), env.execDir+": owned by uid 501") {
			t.Fatalf("an unsafe existing default must be refused (dry run %v), got %v", plan, err)
		}
	}
	useOwnerLstat(t, rootOwnsEverything)
	mustDo(t, os.Remove(env.execDir))
	mustDo(t, os.Symlink(filepath.Join(base, "bundle"), env.execDir))
	if err = env.copyOnly(); err == nil || !strings.Contains(err.Error(), "is a symbolic link") {
		t.Fatalf("a symlinked default must be refused, got %v", err)
	}
}

// TestServiceRootLeavesUserAgent: under sudo HOME is still the caller's, so
// root sees the caller's agent — and must not touch it, its state included.
func TestServiceRootLeavesUserAgent(t *testing.T) {
	env, out, _ := testServiceEnv(t)
	setSource(t, env, "core v1")
	var unloaded []string
	env.unload = func(scope serviceScope) error {
		unloaded = append(unloaded, scope.name())
		return nil
	}
	userState := filepath.Join(filepath.Dir(env.user.logPath), "state")
	mustDo(t, os.MkdirAll(userState, 0o700))
	mustDo(t, os.WriteFile(env.user.plist, []byte(buildPlist(launchdLabel, []string{env.source, "lxd"}, env.user.logPath)), 0o644))
	intact := func() bool {
		_, plistErr := os.Lstat(env.user.plist)
		_, stateErr := os.Lstat(userState)
		return plistErr == nil && stateErr == nil
	}

	// Both services: the system one goes, the agent stays with a hint.
	mustDo(t, env.installSystem([]string{"lxd"}))
	out.Reset()
	mustDo(t, env.uninstall(true, false, false))
	if !intact() || len(unloaded) != 1 || unloaded[0] != env.system.name() {
		t.Fatalf("root touched the user's agent: intact=%v unloaded=%v\n%s", intact(), unloaded, out.String())
	}
	if _, err := os.Lstat(env.system.plist); !os.IsNotExist(err) {
		t.Fatal("the system service must be removed")
	}
	if !strings.Contains(out.String(), env.user.plist+" is left in place") {
		t.Fatalf("the agent left behind must be named:\n%s", out.String())
	}

	// Only the agent: nothing root may do, and that is an error.
	if err := env.uninstall(true, false, false); err == nil || !strings.Contains(err.Error(), "without sudo") || !intact() {
		t.Fatalf("root over an agent only: err=%v intact=%v", err, intact())
	}

	// The user removes it as before.
	env.root = false
	mustDo(t, env.uninstall(true, false, false))
	if intact() {
		t.Fatal("the user's own uninstall must remove the agent")
	}
}

func TestUserScopeUnderSudo(t *testing.T) {
	if err := checkUserScope("darwin", 0); err == nil || !strings.Contains(err.Error(), "must run without sudo") {
		t.Fatalf("install-user as root must be refused, got %v", err)
	}
	mustDo(t, checkUserScope("darwin", 501))
	mustDo(t, checkUserScope("linux", 0))
	for _, testCase := range []struct {
		uid     int
		sudoUID string
		want    int
	}{{501, "", 501}, {501, "502", 501}, {0, "501", 501}, {0, "", 0}} {
		if got := launchdUserID(testCase.uid, testCase.sudoUID); got != testCase.want {
			t.Fatalf("uid %d, SUDO_UID %q: %d, want %d", testCase.uid, testCase.sudoUID, got, testCase.want)
		}
	}
}
