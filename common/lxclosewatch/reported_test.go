package lxclosewatch

import (
	"testing"
	"time"
)

func isClosed(channel <-chan struct{}) bool {
	select {
	case <-channel:
		return true
	default:
		return false
	}
}

func waitClosed(t *testing.T, what string, channel <-chan struct{}) {
	t.Helper()
	select {
	case <-channel:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

// skipDumps keeps the tests fast: within the cooldown a fire writes the
// header only, which is still a report.
func skipDumps(t *testing.T) {
	lastDump.Store(time.Now().UnixNano())
	t.Cleanup(func() { lastDump.Store(0) })
}

func TestReportedAfterTheReportIsWritten(t *testing.T) {
	skipDumps(t)
	reported, cancel := Reported()
	defer cancel()
	logger := &recordingLogger{}
	w := Start(logger, "box close", 30*time.Millisecond, nil)
	defer w.Stop()
	if isClosed(reported) {
		t.Fatal("nothing has fired yet")
	}
	waitClosed(t, "the report", reported)
	if lines := logger.snapshot(); len(lines) == 0 {
		t.Fatal("the signal must follow the report, not precede it")
	}
}

func TestReportedWaitsForTheInnerWatchdog(t *testing.T) {
	skipDumps(t)
	reported, cancel := Reported()
	defer cancel()
	logger := &recordingLogger{}
	outer := Start(logger, "box close", 20*time.Millisecond, nil)
	defer outer.Stop()
	inner := Start(logger, "close endpoints", 300*time.Millisecond, func() []string { return []string{"ts"} })
	defer inner.Stop()
	waitFor(t, "the outer report", func() bool { return len(logger.snapshot()) > 0 })
	time.Sleep(50 * time.Millisecond)
	if isClosed(reported) {
		t.Fatal("the inner watchdog is armed and has not reported: no signal yet")
	}
	waitClosed(t, "the inner report", reported)
}

func TestReportedWhenTheUnreportedWatchdogStops(t *testing.T) {
	skipDumps(t)
	reported, cancel := Reported()
	defer cancel()
	logger := &recordingLogger{}
	outer := Start(logger, "box close", 20*time.Millisecond, nil)
	defer outer.Stop()
	inner := Start(logger, "close endpoints", time.Hour, nil)
	waitFor(t, "the outer report", func() bool { return len(logger.snapshot()) > 0 })
	if isClosed(reported) {
		t.Fatal("the inner watchdog is still armed")
	}
	inner.Stop()
	waitClosed(t, "the signal after the inner pass returned", reported)
}

func TestReportedNotAfterEverythingReturned(t *testing.T) {
	skipDumps(t)
	reported, cancel := Reported()
	defer cancel()
	logger := &recordingLogger{}
	w := Start(logger, "box close", 20*time.Millisecond, nil)
	waitFor(t, "the report", func() bool { return len(logger.snapshot()) > 0 })
	waitClosed(t, "the report", reported)

	// A fresh subscription is not answered by the report of a past close,
	// nor by a fire that found nothing pending.
	again, cancelAgain := Reported()
	defer cancelAgain()
	w.Stop()
	quiet := Start(logger, "close endpoints", 10*time.Millisecond, func() []string { return nil })
	time.Sleep(60 * time.Millisecond)
	if isClosed(again) {
		t.Fatal("a fire without a report must not signal")
	}
	quiet.Stop()
	if isClosed(again) {
		t.Fatal("no watchdog is armed any more: the close returned, no signal")
	}
}

func TestReportedCancelled(t *testing.T) {
	skipDumps(t)
	reported, cancel := Reported()
	cancel()
	logger := &recordingLogger{}
	w := Start(logger, "box close", 10*time.Millisecond, nil)
	defer w.Stop()
	waitFor(t, "the report", func() bool { return len(logger.snapshot()) > 0 })
	time.Sleep(20 * time.Millisecond)
	if isClosed(reported) {
		t.Fatal("a cancelled subscription is never signalled")
	}
}

func TestDisarmedWatchdogIsNotTracked(t *testing.T) {
	w := Start(nil, "box close", time.Millisecond, nil)
	w.Stop()
	reports.access.Lock()
	_, tracked := reports.armed[w]
	reports.access.Unlock()
	if tracked {
		t.Fatal("a watchdog without a logger is not armed and must not be tracked")
	}
}
