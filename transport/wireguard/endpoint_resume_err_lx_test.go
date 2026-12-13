package wireguard

// lx: upstream 4a332308a/bd40865db keep the error of a failed network resume
// (resumeErr): dials fail with it, and the next BindUpdate retries the Up.
// These tests pin how that meets idle-suspend (SPEC 020): a BindUpdate never
// brings up a device its owner holds down, and a torn-down endpoint does not
// carry the error of the device it released into the rebuilt one.

import (
	"context"
	"errors"
	"testing"

	M "github.com/sagernet/sing/common/metadata"
)

var errResumeLx = errors.New("resume failed")

func TestResumeErrFailsDials(t *testing.T) {
	defer SetNewDeviceFnForTest(func(DeviceOptions) (Device, error) { return newFakeDevice(), nil })()
	e := newBuiltFakeEndpoint(t)
	t.Cleanup(func() { _ = e.Close() })
	e.resumeErr.Store(errResumeLx)
	destination := M.ParseSocksaddr("192.0.2.9:443")
	if _, err := e.DialContext(context.Background(), "tcp", destination); !errors.Is(err, errResumeLx) {
		t.Fatalf("dial after a failed resume: got %v, want the resume error", err)
	}
	if _, err := e.ListenPacket(context.Background(), destination); !errors.Is(err, errResumeLx) {
		t.Fatalf("listen after a failed resume: got %v, want the resume error", err)
	}
}

func TestBindUpdateLeavesSuspendedDeviceDown(t *testing.T) {
	defer SetNewDeviceFnForTest(func(DeviceOptions) (Device, error) { return newFakeDevice(), nil })()
	e := newBuiltFakeEndpoint(t)
	t.Cleanup(func() { _ = e.Close() })
	if err := e.Start(false); err != nil {
		t.Fatal(err)
	}
	e.Suspend()
	e.resumeErr.Store(errResumeLx)
	if err := e.BindUpdate(); err != nil {
		t.Fatalf("BindUpdate on a suspended device: %v", err)
	}
	// upLocked would have replaced the stored error with the result of Up.
	if err := e.resumeErr.Load(); !errors.Is(err, errResumeLx) {
		t.Fatalf("BindUpdate brought a suspended device up (resume error now %v)", err)
	}
}

func TestTeardownClearsResumeErr(t *testing.T) {
	defer SetNewDeviceFnForTest(func(DeviceOptions) (Device, error) { return newFakeDevice(), nil })()
	e := newBuiltFakeEndpoint(t)
	t.Cleanup(func() { _ = e.Close() })
	if err := e.Start(false); err != nil {
		t.Fatal(err)
	}
	e.resumeErr.Store(errResumeLx)
	e.Teardown()
	if err := e.resumeErr.Load(); err != nil {
		t.Fatalf("a torn-down endpoint keeps the resume error %v", err)
	}
}
