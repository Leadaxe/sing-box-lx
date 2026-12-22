// lx:begin idle-suspend

package wireguard

import (
	"testing"
	"time"

	"github.com/sagernet/sing/service/pause"
)

// TestOnPauseUpdated_wakeSkipsSuspendedDevice pins the SPEC 020/007 pause fix:
// a device the protocol layer holds down (idle-suspend, build budget or manual switch) must NOT be
// brought Up by a device/network wake event. The endpoint here has a nil device,
// so reaching e.device.Up() would nil-panic — the test passing at all proves the
// suspended gate short-circuits first.
func TestOnPauseUpdated_wakeSkipsSuspendedDevice(t *testing.T) {
	e := &Endpoint{}
	e.Suspend() // protocol layer put the device down (nil device → no-op Down)
	e.onPauseUpdated(pause.EventDeviceWake)
	e.onPauseUpdated(pause.EventNetworkWake)
	if !e.idle.Load() {
		t.Fatal("wake events must not clear the suspended state")
	}
	// Resume (the dial-wake path) clears the flag again.
	if err := e.Resume(); err != nil {
		t.Fatalf("Resume on a nil device must be a no-op, got %v", err)
	}
	if e.idle.Load() {
		t.Fatal("Resume must clear the suspended state")
	}
}

// TestTransferTotalsNilDevice: no device → 0, never panics.
func TestTransferTotalsNilDevice(t *testing.T) {
	e := &Endpoint{}
	if got := e.TransferTotals(); got != 0 {
		t.Fatalf("nil device must report 0 transfer, got %d", got)
	}
}

// lx:end idle-suspend

// The pause handler reads the sleep flag and raises the device under
// stateAccess. Suspend and Resume take the same mutex for the flag and the
// device together, so a wake event cannot land between the two and raise a
// device that is being put to sleep.
func TestSuspendResumeUnderStateAccess(t *testing.T) {
	e := &Endpoint{}
	for _, step := range []struct {
		name   string
		run    func()
		asleep bool
	}{
		{"Suspend", e.Suspend, true},
		{"Resume", func() { _ = e.Resume() }, false},
	} {
		e.stateAccess.Lock() // the pause handler is at work
		done := make(chan struct{})
		go func() {
			step.run()
			close(done)
		}()
		time.Sleep(50 * time.Millisecond)
		if e.idle.Load() == step.asleep {
			t.Errorf("%s changed the sleep flag while the pause handler was at work", step.name)
		}
		e.stateAccess.Unlock()
		<-done
		if e.idle.Load() != step.asleep {
			t.Errorf("after %s: asleep = %v", step.name, !step.asleep)
		}
	}
}
