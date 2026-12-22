//go:build darwin || linux || windows

package libbox

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
)

// fillReportArchive creates an archive over the count limit and returns the
// name of its newest old report.
func fillReportArchive(t *testing.T, reportsDir string) string {
	t.Helper()
	base := time.Now().Add(-100 * time.Hour)
	var newest string
	for i := range maxReportCount + 8 {
		newest = "report-" + strconv.Itoa(i)
		writeReportDir(t, reportsDir, newest, 16, base.Add(time.Duration(i)*time.Hour))
	}
	return newest
}

func setReportWorkingPath(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	oldWorking, oldUser, oldGroup := sWorkingPath, sUserID, sGroupID
	sWorkingPath, sUserID, sGroupID = dir, os.Getuid(), os.Getgid()
	t.Cleanup(func() { sWorkingPath, sUserID, sGroupID = oldWorking, oldUser, oldGroup })
	return dir
}

func writeOOMDraft(t *testing.T, workingPath string) {
	t.Helper()
	draftDir := filepath.Join(workingPath, oomkiller.DraftDirectoryName)
	if err := os.MkdirAll(draftDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"events.jsonl":  `{"t":"pressure"}` + "\n",
		"metadata.json": `{"appVersion":"` + sAppVersion + `","appMarketingVersion":"` + sAppMarketingVersion + `"}`,
	} {
		if err := os.WriteFile(filepath.Join(draftDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// requireCappedArchive checks that the archive holds exactly the count limit,
// the new report and the newest old one among them.
func requireCappedArchive(t *testing.T, reportsDir string, newestOld string) {
	t.Helper()
	names := reportNames(t, reportsDir)
	if len(names) != maxReportCount {
		t.Fatalf("the archive holds %d reports, want %d", len(names), maxReportCount)
	}
	var hasOld, hasNew bool
	for _, name := range names {
		if name == newestOld {
			hasOld = true
		} else if len(name) < 7 || name[:7] != "report-" {
			hasNew = true
		}
	}
	if !hasNew || !hasOld {
		t.Fatalf("new report kept: %v, newest old report kept: %v (%v)", hasNew, hasOld, names)
	}
}

// The recorder promotes the draft of the previous session by itself on every
// start of the command server: the main way reports get into the archive.
func TestOOMRecorderStartCapsArchive(t *testing.T) {
	dir := setReportWorkingPath(t)
	reportsDir := filepath.Join(dir, oomkiller.ReportsDirectoryName)
	newest := fillReportArchive(t, reportsDir)
	writeOOMDraft(t, dir)
	recorder := oomkiller.NewRecorder(OOMRecorderOptions(nil))
	recorder.Start()
	defer recorder.Close()
	requireCappedArchive(t, reportsDir, newest)
}

func TestPromoteOOMDraftCapsArchive(t *testing.T) {
	dir := setReportWorkingPath(t)
	reportsDir := filepath.Join(dir, oomkiller.ReportsDirectoryName)
	newest := fillReportArchive(t, reportsDir)
	writeOOMDraft(t, dir)
	PromoteOOMDraft()
	requireCappedArchive(t, reportsDir, newest)
}

// A manual report goes through Recorder.WriteReport and the owner callback.
func TestOOMOwnerCallbackCapsArchive(t *testing.T) {
	dir := setReportWorkingPath(t)
	reportsDir := filepath.Join(dir, oomkiller.ReportsDirectoryName)
	fillReportArchive(t, reportsDir)
	OOMRecorderOptions(nil).OwnerCallback(reportsDir)
	if names := reportNames(t, reportsDir); len(names) != maxReportCount-1 {
		t.Fatalf("the archive holds %d reports before a manual one, want %d", len(names), maxReportCount-1)
	}
}

// Closing the recorder moves its draft into the archive.
func TestPowerReportCapsArchive(t *testing.T) {
	dir := setReportWorkingPath(t)
	reportsDir := filepath.Join(dir, powerreport.ReportsDirectoryName)
	newest := fillReportArchive(t, reportsDir)
	options := PowerReportOptions(nil)
	options.LogCallback = nil
	options.ProfileCallback = nil
	manager := powerreport.NewManager()
	if err := manager.Start(options); err != nil {
		t.Fatal(err)
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}
	requireCappedArchive(t, reportsDir, newest)
}
