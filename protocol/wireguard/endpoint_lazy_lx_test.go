package wireguard

// lx: SPEC 097 — lazy device build, endpoint side. The network stacks are fakes
// injected through newDeviceLx; a real WireGuard device runs on top of them
// without a network, and the tests count builds and live devices.

import (
	"context"
	"net"
	"net/netip"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// deviceCounter counts fake device builds and the devices alive right now.
type deviceCounter struct {
	builds  atomic.Int32
	live    atomic.Int32
	maxLive atomic.Int32
	// gate, when set, blocks every build until it is closed.
	gate chan struct{}
}

// countDeviceBuilds swaps the constructor of the network stack for fakes for the
// duration of the test. Register it before any endpoint so its restore runs
// after the endpoints' Close cleanups.
func countDeviceBuilds(t *testing.T) *deviceCounter {
	t.Helper()
	counter := &deviceCounter{}
	restore := newDeviceLx
	newDeviceLx = func(options device.Options) (device.Device, error) {
		if counter.gate != nil {
			<-counter.gate
		}
		counter.builds.Add(1)
		live := counter.live.Add(1)
		for {
			seen := counter.maxLive.Load()
			if live <= seen || counter.maxLive.CompareAndSwap(seen, live) {
				break
			}
		}
		return &fakeDevice{counter: counter}, nil
	}
	t.Cleanup(func() { newDeviceLx = restore })
	return counter
}

// fakeDevice refuses every dial; the methods it does not have are not reached.
type fakeDevice struct {
	device.Device
	counter   *deviceCounter
	closeOnce sync.Once
	attached  atomic.Pointer[tun.Return]
}

func (d *fakeDevice) Start() error                        { return nil }
func (d *fakeDevice) SetPacketWriter(device.PacketWriter) {}
func (d *fakeDevice) FrontHeadroom() int                  { return 0 }
func (d *fakeDevice) AttachReturn(path tun.Return) error  { d.attached.Store(&path); return nil }
func (d *fakeDevice) DetachReturn(tun.Return) error       { d.attached.Store(nil); return nil }
func (d *fakeDevice) WriteInboundBuffers(packets []*buf.Buffer) error {
	buf.ReleaseMulti(packets)
	return nil
}

func (d *fakeDevice) Close() error {
	d.closeOnce.Do(func() { d.counter.live.Add(-1) })
	return nil
}

func (d *fakeDevice) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	return nil, os.ErrInvalid
}

func (d *fakeDevice) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, os.ErrInvalid
}

// newLazyTestEndpoint builds a lazy endpoint; its network stacks come from
// countDeviceBuilds. Closed at cleanup.
func newLazyTestEndpoint(t *testing.T, tag string, budget *BuildBudget) *Endpoint {
	t.Helper()
	w := makeLazyTestEndpoint(t, tag, budget, nil)
	t.Cleanup(func() { _ = w.Close() })
	return w
}

// makeLazyTestEndpoint is the same with the dialer of a detour, not closed.
func makeLazyTestEndpoint(t *testing.T, tag string, budget *BuildBudget, detour N.Dialer) *Endpoint {
	t.Helper()
	w := newTunnelTestEndpoint(tag, "10.0.0.2/32", "0.0.0.0/0")
	w.lazy = true
	w.budget = budget
	if detour != nil {
		w.outboundDialer = detour
	}
	return w
}

// startLazy walks the endpoint through the box's start stages, Initialize
// included: that stage hands the transport its device recipe, and a lazy
// endpoint that skipped it crashed on its first dial (1.15 port, found live).
func startLazy(t *testing.T, w *Endpoint) {
	t.Helper()
	for _, stage := range []adapter.StartStage{adapter.StartStateInitialize, adapter.StartStateStart, adapter.StartStatePostStart} {
		if err := w.Start(stage, testScope()); err != nil {
			t.Fatalf("start stage %d: %v", stage, err)
		}
	}
}

func dialOnce(w *Endpoint) {
	// The fake device refuses the dial itself; only the wake/build matters.
	_, _ = w.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("10.0.0.9:80"))
}

func assertState(t *testing.T, w *Endpoint, want string) {
	t.Helper()
	if got := w.IdleState().State; got != want {
		t.Fatalf("state: got %q, want %q", got, want)
	}
}

// PLAN test 1: a lazy start builds nothing and reports never_built.
func TestLazyStart_buildsNoDevice(t *testing.T) {
	counter := countDeviceBuilds(t)
	w := newLazyTestEndpoint(t, "wg-lazy", nil)
	startLazy(t, w)
	if n := counter.builds.Load(); n != 0 {
		t.Fatalf("lazy start built %d devices, want 0", n)
	}
	if !w.tunnel.TornDown() {
		t.Fatal("the transport must still have no device")
	}
	assertState(t, w, adapter.EndpointStateNeverBuilt)
	if !w.torndown.Load() || !w.idleAsleep.Load() || w.started.Load() || !w.neverBuilt.Load() {
		t.Fatal("a lazy endpoint starts at level 3: torndown && idleAsleep && !started && neverBuilt")
	}
	if w.lastActivity.Load() == 0 || w.sleepSince.Load() == 0 {
		t.Fatal("the idle and sleep clocks must be stamped at start")
	}
	// The idle tick must leave a never-built endpoint alone.
	w.SuspendIfIdle(false, 0, 0)
	w.TeardownIfSlept(time.Nanosecond)
	if n := counter.builds.Load(); n != 0 {
		t.Fatalf("idle tick built %d devices", n)
	}
	assertState(t, w, adapter.EndpointStateNeverBuilt)
}

// PLAN test 2: the first dial builds exactly one device, ten parallel first
// dials too.
func TestLazyFirstDial_buildsOnce(t *testing.T) {
	counter := countDeviceBuilds(t)
	w := newLazyTestEndpoint(t, "wg-lazy", nil)
	startLazy(t, w)
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dialOnce(w)
		}()
	}
	wg.Wait()
	if n := counter.builds.Load(); n != 1 {
		t.Fatalf("10 parallel first dials built %d devices, want 1", n)
	}
	assertState(t, w, adapter.EndpointStateUp)
	if w.neverBuilt.Load() || w.torndown.Load() || !w.started.Load() {
		t.Fatal("after the first build the endpoint is up and no longer never-built")
	}
	if w.dialsInFlight.Load() != 0 {
		t.Fatal("every dial must leave the in-flight count")
	}
	dialOnce(w)
	if n := counter.builds.Load(); n != 1 {
		t.Fatalf("a dial on a built endpoint rebuilt it (%d builds)", n)
	}
}

// PLAN test 6 (endpoint half): never_built → building → up → asleep → torn_down.
func TestLazyStateTransitions(t *testing.T) {
	counter := countDeviceBuilds(t)
	counter.gate = make(chan struct{})
	w := newLazyTestEndpoint(t, "wg-lazy", nil)
	startLazy(t, w)
	assertState(t, w, adapter.EndpointStateNeverBuilt)

	done := make(chan struct{})
	go func() {
		defer close(done)
		dialOnce(w)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for w.IdleState().State != adapter.EndpointStateBuilding {
		if time.Now().After(deadline) {
			t.Fatal("never observed the building state")
		}
		time.Sleep(time.Millisecond)
	}
	close(counter.gate)
	<-done
	assertState(t, w, adapter.EndpointStateUp)

	w.lastActivity.Store(time.Now().Add(-time.Hour).UnixNano())
	w.SuspendIfIdle(false, time.Minute, 0)
	assertState(t, w, adapter.EndpointStateAsleep)
	// The sleep clock is elapsed time: read it a tick later, or a coarse clock
	// reports zero and the check below fails on a loaded machine.
	time.Sleep(time.Millisecond)
	if idle := w.IdleState(); idle.IdleSince < time.Hour || idle.SleepSince <= 0 {
		t.Fatalf("asleep: idle clocks not reported: %+v", idle)
	}

	w.sleepSince.Store(time.Now().Add(-time.Hour).UnixNano())
	w.TeardownIfSlept(time.Minute)
	assertState(t, w, adapter.EndpointStateTornDown)
	if counter.live.Load() != 0 {
		t.Fatal("teardown must close the device")
	}

	dialOnce(w)
	assertState(t, w, adapter.EndpointStateUp)
	if n := counter.builds.Load(); n != 2 {
		t.Fatalf("wake after teardown must rebuild once more, builds=%d", n)
	}
	_ = w.Close()
	assertState(t, w, adapter.EndpointStateDown)
}

// PLAN test 3: Close before the first dial is clean — no panic, no device
// built, no goroutine left behind, and a later dial does not resurrect it.
func TestLazyCloseBeforeFirstDial(t *testing.T) {
	counter := countDeviceBuilds(t)
	before := runtime.NumGoroutine()
	w := newLazyTestEndpoint(t, "wg-lazy", nil)
	startLazy(t, w)
	if err := w.Close(); err != nil {
		t.Fatalf("Close of a never-built endpoint: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	dialOnce(w)
	if n := counter.builds.Load(); n != 0 {
		t.Fatalf("a dial after Close built %d devices", n)
	}
	for _, stage := range []adapter.StartStage{adapter.StartStateStart, adapter.StartStatePostStart} {
		if err := w.Start(stage, testScope()); err == nil {
			t.Fatal("Start after Close must refuse")
		}
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines leaked: %d before, %d after", before, runtime.NumGoroutine())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Close of a built lazy endpoint releases its devices and goroutines.
func TestLazyCloseAfterBuild_noLeak(t *testing.T) {
	counter := countDeviceBuilds(t)
	before := runtime.NumGoroutine()
	w := newLazyTestEndpoint(t, "wg-lazy", nil)
	startLazy(t, w)
	dialOnce(w)
	if counter.live.Load() != 1 {
		t.Fatal("precondition: one live device")
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if counter.live.Load() != 0 {
		t.Fatal("Close must close the device")
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines leaked: %d before, %d after", before, runtime.NumGoroutine())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// SPEC acceptance 1: probes over K lazy endpoints under a budget of N keep at
// most N devices alive at once, and every endpoint still gets built.
func TestLazyBudget_probesKeepAtMostN(t *testing.T) {
	counter := countDeviceBuilds(t)
	budget := newTestBudget(t, 2, nil)
	const endpoints = 6
	var all []*Endpoint
	for i := range endpoints {
		w := newLazyTestEndpoint(t, "wg-"+string(rune('a'+i)), budget)
		startLazy(t, w)
		all = append(all, w)
	}
	var wg sync.WaitGroup
	for _, w := range all {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dialOnce(w)
		}()
	}
	waitOrFail(t, &wg, 10*time.Second)
	if max := counter.maxLive.Load(); max > 2 {
		t.Fatalf("at most 2 devices may live at once, saw %d", max)
	}
	if n := counter.builds.Load(); n < endpoints {
		t.Fatalf("every endpoint must be built once, builds=%d", n)
	}
	if snapshot := budget.Snapshot(); len(snapshot.Built) > 2 || len(snapshot.Building) != 0 {
		t.Fatalf("budget left over budget: %+v", snapshot)
	}
	for _, w := range all {
		if state := w.IdleState().State; state != adapter.EndpointStateUp && state != adapter.EndpointStateTornDown {
			t.Fatalf("%s: unexpected state %q", w.Tag(), state)
		}
	}
}

func waitOrFail(t *testing.T, wg *sync.WaitGroup, timeout time.Duration) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		t.Fatal("timed out: deadlock?")
	}
}

// The L3 return path is attached once per port, before or after the first
// build, and must be there in every tunnel built later.
func TestRebuild_keepsReturnPath(t *testing.T) {
	countDeviceBuilds(t)
	w := newLazyTestEndpoint(t, "wg-return", nil)
	startLazy(t, w)
	path := &fakeReturn{}
	if err := w.AttachReturn(path); err != nil {
		t.Fatal(err)
	}
	attached := func() tun.Return {
		if value := w.tunnel.holder.load().device.(*fakeDevice).attached.Load(); value != nil {
			return *value
		}
		return nil
	}
	for range 2 {
		dialOnce(w)
		if attached() != tun.Return(path) {
			t.Fatal("the return path is missing in a new tunnel")
		}
		w.tunnel.Teardown()
		w.torndown.Store(true)
		w.idleAsleep.Store(true)
	}
	if err := w.DetachReturn(path); err != nil {
		t.Fatal(err)
	}
	dialOnce(w)
	if attached() != nil {
		t.Fatal("a detached return path came back")
	}
}

type fakeReturn struct{}

func (*fakeReturn) ReturnHeadroom() int                     { return 0 }
func (*fakeReturn) ReturnPackets(packets [][]byte) [][]byte { return packets }

// Readers of the tunnel hold no lock the teardown and the rebuild take (issue
// #75): run with -race.
func TestTunnelSwap_race(t *testing.T) {
	countDeviceBuilds(t)
	w := newLazyTestEndpoint(t, "wg-race", nil)
	startLazy(t, w)
	stop := make(chan struct{})
	var readers sync.WaitGroup
	for _, read := range []func(){
		func() { dialOnce(w) },
		func() { w.WritePackets([][]byte{{0x45}}) },
		func() { w.PortAddresses(); w.PortMTU(); w.UpstreamPort() },
		func() { w.PreferredAddress(nil, netip.MustParseAddr("1.1.1.1")) },
		func() { w.PeerStatuses(); w.IdleState(); w.tunnel.TransferTotals() },
		func() { w.updateBind(context.Background()); w.RebindStale() },
	} {
		readers.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					read()
				}
			}
		})
	}
	for range 50 {
		w.SetEnabled(false)
		w.SetEnabled(true)
		w.TeardownForBudget()
		time.Sleep(time.Millisecond)
	}
	close(stop)
	readers.Wait()
}

// A packet the stack still has when the tunnel is taken down asks for the queue
// of a peer. It gets one of its own stack, not a nil pointer of the endpoint
// that has no tunnel any more: the device closes that queue.
func TestTeardown_lateOutboundQueue(t *testing.T) {
	var options device.Options
	restore := newDeviceLx
	newDeviceLx = func(o device.Options) (device.Device, error) {
		options = o
		return device.New(o)
	}
	t.Cleanup(func() { newDeviceLx = restore })
	w := newLazyTestEndpoint(t, "wg-queue", nil)
	startLazy(t, w)
	dialer, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, _ = w.ListenPacket(dialer, M.ParseSocksaddr("10.0.0.9:53"))
	state := w.tunnel.holder.current.Swap(nil)
	if state == nil {
		t.Fatal("not built")
	}
	if options.RouteByDestination(netip.MustParseAddr("10.0.0.10")) == nil {
		t.Fatal("no queue")
	}
	if err := state.link.Close(); err != nil {
		t.Fatal(err)
	}
	_ = state.device.Close()
}
