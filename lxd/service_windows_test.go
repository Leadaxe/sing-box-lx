//go:build with_lxd && windows

package lxd

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/svc"
)

// fakeSCM holds one service in memory.
type fakeSCM struct{ info scmServiceInfo }

func (s *fakeSCM) query(string) (scmServiceInfo, error) { return s.info, nil }

func (s *fakeSCM) stop(io.Writer, string) error {
	s.info.state = svc.Stopped
	return nil
}

func (s *fakeSCM) start(io.Writer, string) error {
	s.info.state = svc.Running
	return nil
}

func (s *fakeSCM) configure(_, binaryPathName string) error {
	s.info = scmServiceInfo{exists: true, binaryPath: binaryPathName, state: svc.Stopped}
	return nil
}

func (s *fakeSCM) remove(io.Writer, string) error {
	s.info = scmServiceInfo{}
	return nil
}

// openFS accepts every path: the ACLs have tests of their own.
type openFS struct{}

func (openFS) checkAncestors(string) error       { return nil }
func (openFS) checkProtected(string, bool) error { return nil }
func (openFS) ensureCopyDir(_ io.Writer, dir string) error {
	return os.MkdirAll(dir, 0o755)
}
func (openFS) protectFile(string) (bool, error)                           { return false, nil }
func (openFS) prepareDataDir(io.Writer, string) ([]installWarning, error) { return nil, nil }
func (openFS) owner(string) string                                        { return "Administrators" }
func (openFS) dataDirSummary(string) string                               { return "protected" }

// A service without wintun.dll, or with a core that did not start, is
// installed and exits 0, but its verdict is not OK (SPEC 103 §2.9).
func TestServiceStatusWarning(t *testing.T) {
	source, dir := setFixture(t, "core", "")
	var out strings.Builder
	core, coreErr := CoreStatus{Status: "started"}, error(nil)
	askedDir := ""
	env := &windowsServiceEnv{
		out: &out, source: source, execDir: dir, dataRoot: t.TempDir(), privileged: true, scm: &fakeSCM{}, fs: openFS{},
		coreProbe: func(stateDir string) (func() (CoreStatus, error), string) {
			askedDir = stateDir
			return func() (CoreStatus, error) { return core, coreErr }, ""
		},
	}
	check := func(step string, want ServiceVerdict, parts ...string) {
		t.Helper()
		out.Reset()
		verdict, err := env.status()
		if err != nil || verdict != want || verdict.ExitCode() != 0 {
			t.Fatalf("%s: verdict %s, error %v, want %s:\n%s", step, verdict, err, want, out.String())
		}
		for _, part := range parts {
			if !strings.Contains(out.String(), part) {
				t.Fatalf("%s: no %q in:\n%s", step, part, out.String())
			}
		}
	}
	install := func() {
		t.Helper()
		if err := env.install([]string{"lxd", "--state-dir", `C:\a b\state`}); err != nil {
			t.Fatalf("%v:\n%s", err, out.String())
		}
	}

	install()
	marker, _, err := readInstallSetMarker(dir)
	if err != nil || len(marker.Warnings) != 1 || marker.Warnings[0].Code != warningWintunMissing {
		t.Fatalf("sidecar warnings %+v, error %v", marker.Warnings, err)
	}
	check("no wintun.dll", ServiceWarning, "lxd: verdict: WARNING — no wintun.dll", "unpacked release archive", warningWintunMissing)
	if askedDir != `C:\a b\state` {
		t.Fatal("the core was asked through ", askedDir)
	}

	writeFile(t, filepath.Join(filepath.Dir(source), wintunLibraryName), "wintun")
	install()
	if marker, _, err = readInstallSetMarker(dir); err != nil || len(marker.Warnings) != 0 {
		t.Fatalf("sidecar warnings %+v, error %v", marker.Warnings, err)
	}
	check("full set", ServiceOK, "lxd: verdict: OK\n")

	core = CoreStatus{Status: "fatal", LastError: "start inbound/tun: refused"}
	check("core failed", ServiceWarning, "lxd: verdict: WARNING — the core did not start: start inbound/tun: refused\n")
	core, coreErr = CoreStatus{}, errors.New("unreachable")
	check("no answer", ServiceOK, "unknown: unreachable")
	env.privileged = false
	check("no elevation", ServiceOK, "not checked: run status as administrator")
}
