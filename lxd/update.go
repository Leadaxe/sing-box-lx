//go:build with_lxd

package lxd

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	C "github.com/sagernet/sing-box/constant"
	E "github.com/sagernet/sing/common/exceptions"
)

// Self-update (SPEC 129): `sing-box lxd update` replaces the running binary
// with the latest release for ITS platform, verified against the release's
// SHA256SUMS, and restarts the service through the host's init (linux:
// procd, systemd, openrc; macOS: launchd, §2.8). No code is
// downloaded — only the archive, and the sum is checked before anything on
// disk changes. The process is independent of the daemon: started by a named
// command (SPEC 128) it survives the restart it causes; started by hand over
// SSH it prints the same lines.
//
// The pieces are pure and the environment is injected (updateEnv), so the
// whole flow runs in a test on any host against a synthetic archive.

// updateRepo is the trust anchor: the asset and its sum come from one release
// of this repository. Deliberately not configurable — a mirror would be a
// second anchor and a separate decision.
const updateRepo = "Leadaxe/sing-box-lx"

// updateDefaultService is the init unit/script name the recipes install.
const updateDefaultService = "sing-box-lxd"

// updateDownloadTimeout bounds the whole download; a router behind a slow
// uplink pulls ~20 MiB.
const updateDownloadTimeout = 10 * time.Minute

// UpdateOptions are the command's flags.
type UpdateOptions struct {
	DryRun     bool
	Prerelease bool
	NoRestart  bool
	// Service is the init unit/script name; default sing-box-lxd.
	Service string
	// StateDir locates last_good.json for the `check` of the new binary.
	StateDir string
	// LowSpace forces the low-space flow (update_lowspace.go) even when a
	// second copy fits beside the binary; without it the flow is the
	// automatic fallback of a failed room check.
	LowSpace bool
}

// Exit codes of `lxd update`.
const (
	UpdateExitOK         = 0 // updated, or already up to date
	UpdateExitFailed     = 1 // nothing changed
	UpdateExitRolledBack = 2 // the new daemon did not come up; the old binary is back
	// UpdateExitBroken is the low-space flow's dead end: the new binary failed
	// and the old one could not be restored from its copy. The copies stay in
	// the stage directory and the log carries the command that restores them.
	UpdateExitBroken = 3
)

// updateEnv is everything the flow reads from the world; tests fake it.
type updateEnv struct {
	goos       string
	euid       int
	executable string // the running binary, symlinks resolved — the file to replace
	version    string // C.Version
	platform   string // release asset suffix (SPEC 127)
	packed     bool   // the running binary is a UPX-packed copy (*.upx.tar.gz)
	initSystem string // host's init (SPEC 127)
	out        io.Writer
	// fetch GETs a URL; the caller closes the body. size is the response's
	// Content-Length, -1 when the server did not say.
	fetch func(url string) (body io.ReadCloser, size int64, err error)
	// run executes a program with arguments and returns its combined output.
	run func(name string, args ...string) (string, error)
	// freeBytes is the free space on the filesystem holding dir.
	freeBytes func(dir string) (uint64, error)
	sleep     func(time.Duration)
	// now is the clock behind the download progress lines; nil = time.Now.
	now func() time.Time
	// coreStatus asks the (new) daemon whether the core is up — /admin/status
	// over loopback. nil = the probe is unavailable; coreStatusSkip says why.
	coreStatus     func() (CoreStatus, error)
	coreStatusSkip string
	// stateErr: the daemon's state directory was not found or its daemon.json
	// cannot be read, so neither the config nor the core can be checked. The
	// update refuses before it changes anything.
	stateErr error
	// The low-space flow (update_lowspace.go). tempDir is where it stages,
	// "" = os.TempDir(); memAvailable is the kernel's MemAvailable, ok=false
	// when unknown; replaceProcess execs another binary in place of this
	// process and returns only on failure.
	tempDir        string
	memAvailable   func() (bytes uint64, ok bool)
	replaceProcess func(path string, argv []string) error
	// writeBinary writes a binary to the flash, durably; nil = writeFileSynced.
	writeBinary func(dst string, content io.Reader) error
	// syncFile and syncDir put a file and a directory on the disk; nil = the
	// real ones.
	syncFile func(path string) error
	syncDir  func(dir string)
	// launchdProgram is the program the plist of the launchd job label makes
	// launchd execute, symlinks resolved; user picks the LaunchAgent of the
	// caller instead of the LaunchDaemon. macOS only (§2.8).
	launchdProgram func(label string, user bool) (string, error)
}

// updateCoreWait bounds the wait for the core inside the restarted daemon
// (§2.2 step 8b): the daemon itself retries a busy TUN for 10 s, so 20 s
// covers that plus a slow start on a router.
const updateCoreWait = 20 * time.Second

func (env updateEnv) say(format string, args ...any) {
	fmt.Fprintf(env.out, "update: "+format+"\n", args...)
}

// progressInterval bounds the download progress lines to one per second:
// the log is a file the daemon serves by its tail and the launcher polls
// once a second, so a line per second is what a reader can see, and a
// 15 MiB archive on a router leaves tens of lines, not thousands.
const progressInterval = time.Second

// progress wraps the download body so the archive's bytes are reported as
// they stream in: `downloading <name>: 3.2 / 14.1 MiB (23%)`, or only the
// count when the server gave no Content-Length. Nothing is printed when the
// download finishes within one tick; "sha256 match" follows anyway.
func (env updateEnv) progress(body io.Reader, name string, total int64) io.Reader {
	now := env.now
	if now == nil {
		now = time.Now
	}
	return &progressReader{Reader: body, env: env, name: name, total: total, now: now, last: now()}
}

type progressReader struct {
	io.Reader
	env   updateEnv
	name  string
	total int64
	done  int64
	now   func() time.Time
	last  time.Time
}

func (r *progressReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.done += int64(n)
	if n > 0 {
		if at := r.now(); at.Sub(r.last) >= progressInterval {
			r.last = at
			r.env.say("downloading %s: %s", r.name, formatProgress(r.done, r.total))
		}
	}
	return n, err
}

func formatProgress(done, total int64) string {
	mib := func(n int64) string { return strconv.FormatFloat(float64(n)/(1<<20), 'f', 1, 64) }
	if total <= 0 {
		return mib(done) + " MiB"
	}
	return mib(done) + " / " + mib(total) + " MiB (" + strconv.FormatInt(done*100/total, 10) + "%)"
}

// lxVersion is a fork version: upstream semver, the lx build number, and an
// optional rc. "1.14.3-lx.16" and "1.14.3-lx.16-rc.2".
type lxVersion struct {
	major, minor, patch, lx, rc int
	hasRC                       bool
}

var lxVersionPattern = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)-lx\.(\d+)(?:-rc\.(\d+))?$`)

func parseLxVersion(text string) (lxVersion, error) {
	match := lxVersionPattern.FindStringSubmatch(strings.TrimSpace(text))
	if match == nil {
		return lxVersion{}, E.New("not a sing-box-lx version: ", strconv.Quote(text))
	}
	var version lxVersion
	version.major, _ = strconv.Atoi(match[1])
	version.minor, _ = strconv.Atoi(match[2])
	version.patch, _ = strconv.Atoi(match[3])
	version.lx, _ = strconv.Atoi(match[4])
	if match[5] != "" {
		version.hasRC = true
		version.rc, _ = strconv.Atoi(match[5])
	}
	return version, nil
}

// compareLxVersion orders by upstream semver, then the lx number, then the
// rc: a release without rc is newer than any rc of the same number.
func compareLxVersion(a, b lxVersion) int {
	for _, pair := range [][2]int{{a.major, b.major}, {a.minor, b.minor}, {a.patch, b.patch}, {a.lx, b.lx}} {
		if pair[0] != pair[1] {
			if pair[0] < pair[1] {
				return -1
			}
			return 1
		}
	}
	switch {
	case a.hasRC && !b.hasRC:
		return -1
	case !a.hasRC && b.hasRC:
		return 1
	case a.rc < b.rc:
		return -1
	case a.rc > b.rc:
		return 1
	}
	return 0
}

// releaseAsset is one line of SHA256SUMS that matches this platform.
type releaseAsset struct {
	name    string // sing-box-1.14.3-lx.16-linux-arm64.tar.gz
	sha256  string
	version string // 1.14.3-lx.16
	packed  bool   // the UPX-packed copy, sing-box-…-linux-arm64.upx.tar.gz
}

// parseChecksums finds the asset of platform in a SHA256SUMS file, the
// UPX-packed copy when packed. The name is matched as a whole — a substring
// match could hit a neighbouring asset (linux-mips vs linux-mipsle, the plain
// archive vs its .upx copy).
func parseChecksums(content, platform string, packed bool) (releaseAsset, error) {
	suffix := "-" + platform + ".tar.gz"
	if packed {
		suffix = "-" + platform + ".upx.tar.gz"
	}
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || len(fields[0]) != sha256.Size*2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if !strings.HasPrefix(name, "sing-box-") || !strings.HasSuffix(name, suffix) {
			continue
		}
		version := strings.TrimSuffix(strings.TrimPrefix(name, "sing-box-"), suffix)
		if _, err := parseLxVersion(version); err != nil {
			continue
		}
		return releaseAsset{name: name, sha256: strings.ToLower(fields[0]), version: version, packed: packed}, nil
	}
	if packed {
		return releaseAsset{}, E.New("no UPX-packed asset for platform ", platform, " in SHA256SUMS")
	}
	return releaseAsset{}, E.New("no asset for platform ", platform, " in SHA256SUMS")
}

// upxMagic marks a UPX-packed executable: the loader's l_info header carries
// it right after the ELF program headers.
var upxMagic = []byte("UPX!")

// packedWithUPX reports whether the binary at path is a UPX-packed copy. The
// update then keeps that flavour: a router whose overlay fits only the packed
// binary must not be handed the full-size one.
func packedWithUPX(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	head := make([]byte, 4096)
	n, _ := io.ReadFull(file, head)
	return bytes.Contains(head[:n], upxMagic)
}

// extractBinary streams a .tar.gz into dst: sha256 over the compressed bytes,
// gunzip, tar, and only the entry named sing-box is written — nothing lands
// in a temp dir, nothing is held in memory. The stream is drained to the end
// so the sum covers the whole archive; a mismatch removes dst. dst gets its
// execute bits only after the sum matched. room, when
// set, sees the binary's size from its tar header before a byte is written.
func extractBinary(archive io.Reader, dst, wantSum string, room func(size int64) error) error {
	hasher := sha256.New()
	tee := io.TeeReader(archive, hasher)
	gunzip, err := gzip.NewReader(tee)
	if err != nil {
		return E.Cause(err, "open archive")
	}
	reader := tar.NewReader(gunzip)
	found := false
	var written []byte
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return E.Cause(err, "read archive")
		}
		if header.Typeflag != tar.TypeReg || filepath.Base(header.Name) != "sing-box" {
			continue
		}
		if found {
			return E.New("archive holds more than one sing-box")
		}
		found = true
		if room != nil {
			if err := room(header.Size); err != nil {
				return err
			}
		}
		if written, err = createBinary(dst, reader); err != nil {
			return err
		}
	}
	// Drain: the tar reader stops at the end-of-archive marker, the gzip
	// trailer and any padding still count toward the published sum.
	if _, err := io.Copy(io.Discard, tee); err != nil {
		_ = os.Remove(dst)
		return E.Cause(err, "read archive")
	}
	if !found {
		return E.New("no sing-box binary in the archive")
	}
	if got := hex.EncodeToString(hasher.Sum(nil)); got != wantSum {
		_ = os.Remove(dst)
		return E.New("sha256 MISMATCH (expected ", wantSum, ", got ", got, ")")
	}
	// The published sum covers the stream; the file that will run is read
	// back and compared with what the stream held.
	if err := makeExecutable(dst, written); err != nil {
		_ = os.Remove(dst)
		return err
	}
	return nil
}

// createBinary writes content to a new file dst, 0600: a file that is not
// verified yet cannot be run. What lies at dst is removed first and the file
// is created exclusively, so nothing is written through a link. The result is
// the sha256 of the bytes written.
func createBinary(dst string, content io.Reader) ([]byte, error) {
	if err := os.Remove(dst); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, E.Cause(err, "replace ", dst)
	}
	file, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY|fileNoFollow, 0o600)
	if err != nil {
		return nil, E.Cause(err, "create ", dst)
	}
	hasher := sha256.New()
	_, err = io.Copy(io.MultiWriter(file, hasher), content)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(dst)
		return nil, E.Cause(err, "write ", dst)
	}
	return hasher.Sum(nil), nil
}

// makeExecutable reads the file at path back, compares its sha256 with want
// and gives it 0755, whatever the umask, through the same descriptor.
func makeExecutable(path string, want []byte) error {
	file, err := os.OpenFile(path, os.O_RDONLY|fileNoFollow, 0)
	if err != nil {
		return E.Cause(err, "open ", path)
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err = io.Copy(hasher, file); err != nil {
		return E.Cause(err, "read ", path)
	}
	if !bytes.Equal(hasher.Sum(nil), want) {
		return E.New(path, " does not hold what was written to it")
	}
	if runtimeGOOS == "windows" {
		return nil
	}
	if err = file.Chmod(0o755); err != nil {
		return E.Cause(err, "chmod ", path)
	}
	return nil
}

// syncFile puts the data and the mode of the file at path on the disk.
func syncFile(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR|fileNoFollow, 0)
	if err != nil {
		return err
	}
	err = file.Sync()
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

// durableFile and durableDir are syncFile and syncDir, or what a test put in
// their place. The directory is best effort, as everywhere: not every file system syncs one.
func (env updateEnv) durableFile(path string) error {
	if env.syncFile != nil {
		return env.syncFile(path)
	}
	return syncFile(path)
}

func (env updateEnv) durableDir(dir string) {
	if env.syncDir != nil {
		env.syncDir(dir)
		return
	}
	syncDir(dir)
}

// serviceCommands are the init's restart and "is it running" commands for a
// service name; ok=false when the init is not one we know how to drive.
func serviceCommands(initSystem, service string) (restart, running []string, ok bool) {
	switch initSystem {
	case initNameProcd:
		script := "/etc/init.d/" + service
		return []string{script, "restart"}, []string{script, "running"}, true
	case initNameSystemd:
		return []string{"systemctl", "restart", service}, []string{"systemctl", "is-active", "--quiet", service}, true
	case initNameOpenRC:
		return []string{"rc-service", service, "restart"}, []string{"rc-service", service, "status"}, true
	case initNameLaunchd:
		// service is the launchctl target, <domain>/<label> (launchdTarget).
		return []string{"launchctl", "kickstart", "-k", service}, []string{"launchctl", "print", service}, true
	}
	return nil, nil, false
}

// serviceRunning asks the init whether the service runs. launchd's print
// succeeds for every loaded job, a crashed one included, so there the answer
// is the job's state.
func (env updateEnv) serviceRunning(running []string) bool {
	output, err := env.run(running[0], running[1:]...)
	if err != nil {
		return false
	}
	if env.initSystem == initNameLaunchd {
		state, _, _ := parseLaunchctlPrint(output)
		return state == "running"
	}
	return true
}

// launchdTarget names the launchd job `lxd update` restarts on macOS,
// <domain>/<label>, and refuses unless that job is loaded and executes this
// very binary (§2.8). The service runs a copy of the binary it was installed
// from (SPEC 100), and the update replaces the file it was started from: run
// from another file it would replace that one, restart the service on its
// old copy and report success. The scope follows the caller: root drives the
// LaunchDaemon, a user their own LaunchAgent.
func (env updateEnv) launchdTarget(service string) (string, error) {
	label := service
	if label == updateDefaultService {
		label = launchdLabel
	}
	user := env.euid != 0
	domain, sudo := "system", "sudo "
	if user {
		domain, sudo = "gui/"+strconv.Itoa(env.euid), ""
	}
	target := domain + "/" + label
	if output, err := env.run("launchctl", "print", target); err != nil {
		reason, _, _ := strings.Cut(strings.TrimSpace(output), "\n")
		if reason == "" {
			reason = err.Error()
		}
		if user {
			return "", E.New("no launchd service ", target, " is loaded (", reason, "); the system service is updated as root: sudo <its binary> lxd update")
		}
		return "", E.New("no launchd service ", target, " is loaded (", reason, "); install it first: sudo sing-box lxd --service=install")
	}
	if env.launchdProgram == nil {
		return "", E.New("the program of ", target, " cannot be read on this host")
	}
	program, err := env.launchdProgram(label, user)
	if err != nil {
		return "", E.Cause(err, "read the program of ", target)
	}
	if program != env.executable {
		return "", E.New("the service ", target, " runs ", program, ", not this binary (", env.executable, "); run: ", sudo, shellQuoteArg(program), " lxd update")
	}
	return target, nil
}

// shellQuoteArg renders one argument for /bin/sh: as is when it holds only
// characters the shell leaves alone, single-quoted otherwise.
func shellQuoteArg(arg string) string {
	plain := arg != ""
	for _, char := range arg {
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9':
		case strings.ContainsRune("/._-+:@%", char):
		default:
			plain = false
		}
	}
	if plain {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}

// refreshInstallMarker rewrites the sidecar of an installed copy (SPEC 100
// §2.3) after the update replaced the copy: sha256, version, time and source
// describe the new file, the binding to the service stays, so
// --service=status still finds the copy its own (§2.8). restore puts the
// previous sidecar back for a rollback. A binary with no sidecar beside it (a
// LaunchAgent's file, every Linux binary) has nothing to rewrite.
func (env updateEnv) refreshInstallMarker(target, version, source string) (restore func()) {
	restore = func() {}
	if env.goos != "darwin" || filepath.Base(target) != execCopyName {
		return restore
	}
	dir := filepath.Dir(target)
	previous, found, err := readInstallMarker(dir)
	if err != nil || !found {
		return restore
	}
	chown := os.Geteuid() == 0
	sum, err := sha256File(target, maxExecutableSize)
	if err == nil {
		marker := previous
		marker.SHA256, marker.Version, marker.Source = sum, version, source
		marker.InstalledAt = time.Now().UTC().Format(time.RFC3339)
		err = writeInstallMarker(dir, marker, chown)
	}
	if err != nil {
		env.say("sidecar %s not updated (%s); --service=status will report a mismatch until --service=install", installMarkerPath(dir), err)
		return restore
	}
	return func() {
		if err := writeInstallMarker(dir, previous, chown); err != nil {
			env.say("sidecar %s not restored (%s)", installMarkerPath(dir), err)
		}
	}
}

// releaseListPages bounds the search for a release of the running line: 30
// releases a page, newest first. The other line may have published many since.
const releaseListPages = 10

// sameLine: the upstream major and minor are the same.
func (v lxVersion) sameLine(other lxVersion) bool {
	return v.major == other.major && v.minor == other.minor
}

// lineReleaseTag finds the newest release of the line, rc builds included,
// through the API; "" = none.
func lineReleaseTag(env updateEnv, line lxVersion) (string, lxVersion, error) {
	for page := 1; page <= releaseListPages; page++ {
		tag, version, count, err := lineReleaseOnPage(env, page, line)
		if err != nil {
			return "", lxVersion{}, E.Cause(err, "list releases")
		}
		if tag != "" || count == 0 {
			return tag, version, nil
		}
	}
	return "", lxVersion{}, nil
}

func lineReleaseOnPage(env updateEnv, page int, line lxVersion) (tag string, newest lxVersion, count int, err error) {
	body, _, err := env.fetch("https://api.github.com/repos/" + updateRepo + "/releases?per_page=30&page=" + strconv.Itoa(page))
	if err != nil {
		return "", lxVersion{}, 0, err
	}
	defer body.Close()
	// Release by release: the list carries every asset, megabytes a page.
	decoder := json.NewDecoder(io.LimitReader(body, 16<<20))
	if _, err = decoder.Token(); err != nil {
		return "", lxVersion{}, 0, err
	}
	for decoder.More() {
		var release struct {
			TagName string `json:"tag_name"`
		}
		if err = decoder.Decode(&release); err != nil {
			return "", lxVersion{}, 0, err
		}
		count++
		version, versionErr := parseLxVersion(release.TagName)
		if versionErr != nil || !version.sameLine(line) {
			continue
		}
		if tag == "" || compareLxVersion(version, newest) > 0 {
			tag, newest = release.TagName, version
		}
	}
	return tag, newest, count, nil
}

func fetchText(env updateEnv, url string) (string, error) {
	body, _, err := env.fetch(url)
	if err != nil {
		return "", err
	}
	defer body.Close()
	content, err := io.ReadAll(io.LimitReader(body, 1<<20))
	if err != nil {
		return "", err
	}
	return string(content), nil
}

// findUpdate is step 2. The stable release GitHub calls the latest is taken
// whatever its line: that is how a host moves to the next line. With
// prerelease an rc newer than it is taken too, but only one of the running
// version's own line: an rc of another line is never installed.
func findUpdate(env updateEnv, prerelease bool) (releaseAsset, error) {
	const stable = "/releases/latest/download"
	line, err := parseLxVersion(env.version)
	if !prerelease || err != nil {
		// A build that is not a release has no line, so no rc is its own.
		return assetOf(env, stable)
	}
	tag, newest, err := lineReleaseTag(env, line)
	if err != nil {
		return releaseAsset{}, err
	}
	asset, err := assetOf(env, stable)
	if tag == "" {
		return asset, err
	}
	if err == nil {
		if latest, _ := parseLxVersion(asset.version); compareLxVersion(latest, newest) >= 0 {
			return asset, nil
		}
	}
	return assetOf(env, "/releases/download/"+tag)
}

// assetOf reads SHA256SUMS of one release and picks this platform's asset.
func assetOf(env updateEnv, release string) (releaseAsset, error) {
	sums, err := fetchText(env, "https://github.com/"+updateRepo+release+"/SHA256SUMS")
	if err != nil {
		return releaseAsset{}, E.Cause(err, "download SHA256SUMS")
	}
	asset, err := parseChecksums(sums, env.platform, env.packed)
	if err != nil && env.packed {
		// The UPX copy is optional in CI and may be missing from a release;
		// the plain binary still updates, the room check below guards the
		// overlay against its full size.
		asset, err = parseChecksums(sums, env.platform, false)
	}
	return asset, err
}

// runUpdate is the whole flow (SPEC 129 §2.2); it returns the exit code and
// the error to print on stderr.
func runUpdate(env updateEnv, options UpdateOptions) (int, error) {
	switch env.goos {
	case "linux":
		if env.euid != 0 {
			return UpdateExitFailed, E.New("lxd update must run as root (it replaces ", env.executable, " and restarts the service)")
		}
	case "darwin":
		// The scope follows the caller (launchdTarget below).
	default:
		return UpdateExitFailed, E.New("lxd update works on linux and macOS; on Windows use the launcher's installer")
	}
	if options.Service == "" {
		options.Service = updateDefaultService
	}
	if env.goos == "darwin" {
		// §2.8: the low-space flow is the answer to a router's flash overlay.
		if options.LowSpace {
			return UpdateExitFailed, E.New("--low-space is the mode of a linux router; on macOS the update needs room for a second copy beside the binary")
		}
		launchdTarget, err := env.launchdTarget(options.Service)
		if err != nil {
			return UpdateExitFailed, err
		}
		options.Service = launchdTarget
	}
	target := env.executable
	newPath, oldPath := target+".new", target+".old"
	// Leftovers of a run that died midway.
	_ = os.Remove(newPath)
	_ = os.Remove(oldPath)

	// 2. What is available.
	asset, err := findUpdate(env, options.Prerelease)
	if err != nil {
		return UpdateExitFailed, err
	}
	if env.packed && !asset.packed {
		env.say("no UPX-packed copy in this release, falling back to the plain binary")
	}
	flavour := env.platform
	if asset.packed {
		flavour += ", UPX-packed"
	}
	env.say("installed %s, available %s (%s)", env.version, asset.version, flavour)
	available, _ := parseLxVersion(asset.version)
	if installed, err := parseLxVersion(env.version); err != nil {
		env.say("installed version is not a release build; comparing nothing")
	} else {
		switch compareLxVersion(available, installed) {
		case 0:
			env.say("already up to date")
			return UpdateExitOK, nil
		case -1:
			return UpdateExitFailed, E.New("installed ", env.version, " is newer than ", asset.version, " (pre-release builds: --prerelease)")
		}
	}

	// Without the daemon's state neither its config nor its core can be
	// checked, and a new version without a tunnel would stand. With
	// --no-restart nothing is checked after the swap: that is the way past it.
	if env.stateErr != nil && !options.NoRestart {
		if !options.DryRun {
			return UpdateExitFailed, env.stateErr
		}
		env.say("dry run: the update would refuse: %s", env.stateErr)
	}

	// 3. Room for one more copy beside the running one. The new binary's
	// size is unknown until its tar header arrives, so the running one stands
	// in here and the header is checked again before the write (step 4): a
	// packed binary replaced by the plain one is 4-5x larger.
	targetInfo, err := os.Stat(target)
	if err != nil {
		return UpdateExitFailed, E.Cause(err, "stat ", target)
	}
	room := func(size int64) error {
		need := uint64(size) + uint64(size)/10
		free, err := env.freeBytes(filepath.Dir(target))
		if err != nil {
			return E.Cause(err, "free space of ", filepath.Dir(target))
		}
		if free < need {
			return &noRoomError{E.New("need ", need>>10, " KiB free beside ", target, ", have ", free>>10)}
		}
		return nil
	}
	// No room for a second copy is not the end: the low-space flow keeps the
	// copies in RAM and holds one binary on the flash at a time.
	roomErr := room(targetInfo.Size())
	if env.goos == "linux" && (options.LowSpace || isNoRoom(roomErr)) {
		return runLowSpaceUpdate(env, options, asset, roomErr)
	}
	if roomErr != nil {
		return UpdateExitFailed, roomErr
	}
	if options.DryRun {
		env.say("dry run: would download %s into %s and restart %s via %s", asset.name, newPath, options.Service, env.initSystem)
		return UpdateExitOK, nil
	}

	// 4. Stream the archive into <target>.new; the sum is checked after.
	env.say("downloading %s", asset.name)
	assetURL := "https://github.com/" + updateRepo + "/releases/download/v" + asset.version + "/" + asset.name
	body, size, err := env.fetch(assetURL)
	if err != nil {
		return UpdateExitFailed, E.Cause(err, "download ", asset.name)
	}
	err = extractBinary(env.progress(body, asset.name, size), newPath, asset.sha256, room)
	_ = body.Close()
	if err != nil {
		_ = os.Remove(newPath)
		// The running binary stood in for the new one in step 3; the tar
		// header says the new one does not fit (a packed binary replaced by
		// the plain one).
		if isNoRoom(err) && env.goos == "linux" {
			return runLowSpaceUpdate(env, options, asset, err)
		}
		return UpdateExitFailed, err
	}
	env.say("sha256 match")

	// 5. The new binary must run here and accept the current config.
	if err := env.checkNewBinary(newPath, options.StateDir); err != nil {
		_ = os.Remove(newPath)
		return UpdateExitFailed, err
	}

	// 6. Swap: the hard link keeps the old inode at zero cost; the rename is
	// atomic on the same filesystem — no ETXTBSY, no half-written file. The
	// bytes reach the disk before the rename makes them the binary: on ubifs
	// and jffs2 a power cut after a rename without fsync leaves an empty file.
	if err := env.durableFile(newPath); err != nil {
		_ = os.Remove(newPath)
		return UpdateExitFailed, E.Cause(err, "write ", newPath, " to the disk")
	}
	if err := os.Link(target, oldPath); err != nil {
		_ = os.Remove(newPath)
		return UpdateExitFailed, E.Cause(err, "keep the old binary")
	}
	env.durableDir(filepath.Dir(target))
	if err := os.Rename(newPath, target); err != nil {
		_ = os.Remove(newPath)
		_ = os.Remove(oldPath)
		return UpdateExitFailed, E.Cause(err, "replace ", target)
	}
	env.durableDir(filepath.Dir(target))
	env.say("binary replaced: %s is %s", target, asset.version)
	restoreMarker := env.refreshInstallMarker(target, asset.version, assetURL) // §2.8, before the restart

	// 7. Restart through the init. A failing restart command is not a bad
	// binary: keep it, tell the operator, exit 0.
	restart, running, known := serviceCommands(env.initSystem, options.Service)
	if options.NoRestart || !known {
		_ = os.Remove(oldPath)
		env.say("restart the service yourself to run %s", asset.version)
		return UpdateExitOK, nil
	}
	// daemon.json as the old binary reads it, for a rollback: the new one
	// may rewrite it once its core has started (SPEC 180 §7.1).
	restoreConfig, discardConfig, saveErr := saveDaemonConfigForUpdate(options.StateDir)
	if saveErr != nil {
		env.say("%s; a rollback keeps daemon.json as the new version leaves it", saveErr)
	}
	env.say("restarting %s via %s", options.Service, env.initSystem)
	if output, err := env.run(restart[0], restart[1:]...); err != nil {
		discardConfig()
		_ = os.Remove(oldPath)
		env.say("restart failed (%s); restart the service yourself to run %s", strings.TrimSpace(output+" "+err.Error()), asset.version)
		return UpdateExitOK, nil
	}

	// 8. Health; otherwise the old inode goes back.
	healthy, failure := env.waitHealthy(running, asset.version)
	if healthy {
		discardConfig()
		_ = os.Remove(oldPath)
		env.say("done: %s is running", asset.version)
		return UpdateExitOK, nil
	}
	env.say("%s, rolling back to %s", failure, env.version)
	if err := os.Rename(oldPath, target); err != nil {
		return UpdateExitRolledBack, E.Cause(err, "roll back ", target, " (the old binary is at ", oldPath, ")")
	}
	env.durableDir(filepath.Dir(target))
	restoreMarker()
	if err := restoreConfig(); err != nil {
		env.say("%s", err)
	}
	_, _ = env.run(restart[0], restart[1:]...)
	return UpdateExitRolledBack, E.New(failure, ", rolled back to ", env.version)
}

// checkNewBinary is step 5: the freshly extracted binary runs on this CPU and
// accepts the config the daemon last applied.
func (env updateEnv) checkNewBinary(path, stateDir string) error {
	if output, err := env.run(path, "version"); err != nil {
		return E.Cause(err, "the new binary does not run: ", strings.TrimSpace(output))
	}
	lastGood := filepath.Join(stateDir, "last_good.json")
	if stateDir == "" {
		env.say("no state dir given, skipping check")
	} else if _, err := os.Stat(lastGood); err != nil {
		env.say("no applied config, skipping check")
	} else if output, err := env.run(path, "check", "--disable-color", "-c", lastGood); err != nil {
		return E.Cause(err, "the new binary rejects the config: ", strings.TrimSpace(output))
	}
	return nil
}

// waitHealthy is step 8 and 8b: the service is up within 15 s and still up
// 3 s later (a crash loop under procd flickers), and the core inside the
// daemon has started. failure says what went wrong when healthy is false.
func (env updateEnv) waitHealthy(running []string, version string) (healthy bool, failure string) {
	for i := 0; i < 15; i++ {
		env.sleep(time.Second)
		if env.serviceRunning(running) {
			env.sleep(3 * time.Second)
			if env.serviceRunning(running) {
				healthy = true
			}
			break
		}
	}
	if !healthy {
		return false, version + " did not come up"
	}
	// 8b. The init's "running" is the daemon process, not the core: a daemon
	// that lost the TUN race on restart stays up with a control channel and
	// no VPN (seen live, 2026-10-12). Ask the daemon itself and wait for
	// "started"; a fatal core is a health failure like a dead process.
	if coreErr := env.waitForCore(); coreErr != nil {
		return false, version + " is up but the core did not start: " + coreErr.Error()
	}
	return true, ""
}

// noRoomError marks a failed room check, as opposed to a statfs that failed.
type noRoomError struct{ error }

func isNoRoom(err error) bool {
	_, short := err.(*noRoomError)
	return short
}

// waitForCore polls /admin/status once a second for up to updateCoreWait.
// "started" is success; "fatal" is final at once (the daemon has given up —
// it retries a busy device itself before saying so); "idle" means the core
// is still starting (bootstrap runs behind the listener). A probe that never
// gets an answer is not a verdict: the init says the process is up, and an
// unreachable or misconfigured admin plane must not trigger a rollback, so
// it is reported and the update stands. No probe at all (no daemon.json,
// control channel not on loopback, core stopped by the operator) says why.
func (env updateEnv) waitForCore() error {
	if env.coreStatus == nil {
		env.say("core status not checked: %s", env.coreStatusSkip)
		return nil
	}
	var lastErr error
	last := CoreStatus{}
	for attempt := 0; attempt <= int(updateCoreWait/time.Second); attempt++ {
		if attempt > 0 {
			env.sleep(time.Second)
		}
		status, err := env.coreStatus()
		if err != nil {
			lastErr = err
			continue
		}
		lastErr = nil
		last = status
		switch status.Status {
		case "started":
			env.say("core started")
			return nil
		case "fatal":
			return E.New(status.LastError)
		}
	}
	if lastErr != nil {
		env.say("core status unknown (%s); the service is running, not rolling back", lastErr)
		return nil
	}
	if last.LastError != "" {
		return E.New("still ", last.Status, " after ", updateCoreWait, ": ", last.LastError)
	}
	return E.New("still ", last.Status, " after ", updateCoreWait)
}

// coreProbe builds the /admin/status probe for the host's daemon from its
// state dir, or explains why there is none.
func coreProbe(stateDir string) (func() (CoreStatus, error), string) {
	client, skip := probeClient(stateDir)
	if client == nil {
		return nil, skip
	}
	return func() (CoreStatus, error) {
		// daemon.json again for every question: the daemon that has just
		// started may have written its secret there (SPEC 218 §2).
		if config, found, err := LoadDaemonConfig(stateDir); err == nil && found {
			client.secret = config.Secret
		}
		return client.Status()
	}, ""
}

func probeClient(stateDir string) (*LocalClient, string) {
	if stateDir == "" {
		return nil, "no state dir"
	}
	if !isDirectory(stateDir) {
		return nil, "no state dir " + stateDir
	}
	// The daemon's own settings: daemon.json, and its defaults for what the
	// file or its absence leaves open (daemonConnection of the CLI).
	config, _, err := LoadDaemonConfig(stateDir)
	if err != nil {
		return nil, "daemon.json: " + err.Error()
	}
	if config.Listen.IsZero() {
		config.Listen = ListenAddress(DefaultListen)
	}
	if stateStore, err := newStore(stateDir); err == nil {
		if running, recorded := stateStore.WasRunning(); recorded && !running {
			return nil, "the core is stopped by the operator"
		}
	}
	address := loopbackAdminAddress(config.Listen)
	if address == "" {
		return nil, "control channel is not on loopback (" + config.Listen.Advertise() + ")"
	}
	return NewLocalClient(address, config.Secret, config.TLS, stateDir), ""
}

// loopbackAdminAddress picks a control-channel address the host can reach
// as a loopback peer (the operator route's condition): a loopback bind as is,
// an unspecified bind (0.0.0.0, ::) through 127.0.0.1; a daemon bound only
// to LAN addresses has none.
func loopbackAdminAddress(listen ListenConfig) string {
	for _, address := range listen.Addresses() {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			continue
		}
		if host == "" {
			return net.JoinHostPort("127.0.0.1", port)
		}
		ip, err := netip.ParseAddr(host)
		if err != nil {
			continue
		}
		if ip.IsLoopback() {
			return address
		}
		if ip.IsUnspecified() {
			if ip.Is6() {
				return net.JoinHostPort("::1", port)
			}
			return net.JoinHostPort("127.0.0.1", port)
		}
	}
	return ""
}

// Update runs `lxd update` against the real host (SPEC 129).
func Update(options UpdateOptions, out io.Writer) (int, error) {
	env, err := hostUpdateEnv(out)
	if err != nil {
		return UpdateExitFailed, err
	}
	env.stateErr = checkUpdateStateDir(options.StateDir)
	env.coreStatus, env.coreStatusSkip = coreProbe(options.StateDir)
	return runUpdate(env, options)
}

// UpdateStateDir is the daemon's state directory for `lxd update`: the
// --state-dir flag when given, else LXD_STATE_DIR, which the daemon gives
// every named command (SPEC 128 §2.3), else the installed service's default
// one. "" = not found.
func UpdateStateDir(flag string, flagSet bool) string {
	if flagSet {
		return flag
	}
	if dir := os.Getenv("LXD_STATE_DIR"); dir != "" {
		return dir
	}
	if dir, found := FindServiceStateDir(); found {
		return dir
	}
	// A service that runs on the daemon's defaults has no daemon.json.
	for _, user := range []bool{false, true} {
		if dir := DefaultServiceStateDir(user); isDirectory(dir) {
			return dir
		}
	}
	return ""
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// checkUpdateStateDir says why the state directory cannot serve the checks
// of the update, nil when it can. No daemon.json is no obstacle: the daemon
// runs without it, on its defaults, and coreProbe asks it there.
func checkUpdateStateDir(stateDir string) error {
	const advice = "; pass the service's --state-dir, or replace the binary without the checks with --no-restart"
	if stateDir == "" {
		return E.New("the daemon's state directory was not found, its config and core cannot be checked", advice)
	}
	if !isDirectory(stateDir) {
		return E.New("the state directory ", stateDir, " does not exist, the daemon's config and core cannot be checked", advice)
	}
	if _, _, err := LoadDaemonConfig(stateDir); err != nil {
		return E.Cause(err, "the daemon's config and core cannot be checked")
	}
	return nil
}

// hostUpdateEnv is the real host behind updateEnv, without the core probe.
func hostUpdateEnv(out io.Writer) (updateEnv, error) {
	executable, err := resolveOwnExecutable()
	if err != nil {
		return updateEnv{}, err
	}
	initSystem, _ := detectInitSystem(platformInitSystemEnv())
	client := &http.Client{Timeout: updateDownloadTimeout}
	return updateEnv{
		goos:       runtimeGOOS,
		euid:       os.Geteuid(),
		executable: executable,
		version:    C.Version,
		platform:   releasePlatform(runtimeGOOS, runtimeGOARCH, buildSettings()),
		packed:     packedWithUPX(executable),
		initSystem: initSystem,
		out:        out,
		fetch: func(url string) (io.ReadCloser, int64, error) {
			request, err := http.NewRequest(http.MethodGet, url, nil)
			if err != nil {
				return nil, -1, err
			}
			request.Header.Set("User-Agent", "sing-box-lx/"+C.Version+" lxd update")
			response, err := client.Do(request)
			if err != nil {
				return nil, -1, err
			}
			if response.StatusCode != http.StatusOK {
				_ = response.Body.Close()
				return nil, -1, E.New("HTTP ", response.Status, " for ", url)
			}
			return response.Body, response.ContentLength, nil
		},
		run:            runCombined,
		freeBytes:      freeBytes,
		sleep:          time.Sleep,
		memAvailable:   memAvailable,
		replaceProcess: replaceProcess,
		launchdProgram: launchdProgram,
	}, nil
}
