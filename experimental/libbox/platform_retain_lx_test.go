package libbox

import (
	"os"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/route"
	"github.com/sagernet/sing/common/control"
	"github.com/sagernet/sing/common/logger"
)

// retainingPlatform imitates the bindings' ref table before the platform's own
// GC: it keeps every Go object it was handed.
type retainingPlatform struct {
	PlatformInterface
	held []any
}

func (p *retainingPlatform) StartDefaultInterfaceMonitor(listener InterfaceUpdateListener) error {
	p.held = append(p.held, listener)
	return nil
}

func (p *retainingPlatform) CloseDefaultInterfaceMonitor(listener InterfaceUpdateListener) error {
	return nil
}

type retainMarker struct {
	payload [64 << 10]byte
}

// newRetainMarker returns a marker and a flag that turns true once the GC has
// collected it.
func newRetainMarker() (*retainMarker, *atomic.Bool) {
	marker := new(retainMarker)
	collected := new(atomic.Bool)
	runtime.AddCleanup(marker, func(flag *atomic.Bool) { flag.Store(true) }, collected)
	return marker, collected
}

func waitCollected(collected *atomic.Bool) bool {
	for range 50 {
		runtime.GC()
		if collected.Load() {
			return true
		}
		time.Sleep(10 * time.Millisecond)
	}
	return false
}

func TestInterfaceMonitorPlatformDoesNotPinInstance(t *testing.T) {
	platform := new(retainingPlatform)
	collected := func() *atomic.Bool {
		wrapper := &platformInterfaceWrapper{iif: platform}
		monitor := wrapper.CreateDefaultInterfaceMonitor(logger.NOP())
		marker, collected := newRetainMarker()
		monitor.RegisterCallback(func(*control.Interface, int) { _ = marker.payload[0] })
		if err := monitor.Start(); err != nil {
			t.Fatal(err)
		}
		if err := monitor.Close(); err != nil {
			t.Fatal(err)
		}
		return collected
	}()
	if !waitCollected(collected) {
		t.Fatal("the listener the platform still holds keeps the closed monitor's callbacks alive")
	}
	runtime.KeepAlive(platform)
}

func TestInterfaceMonitorProxyAfterClose(t *testing.T) {
	platform := new(retainingPlatform)
	wrapper := &platformInterfaceWrapper{iif: platform}
	monitor := wrapper.CreateDefaultInterfaceMonitor(logger.NOP())
	if err := monitor.Start(); err != nil {
		t.Fatal(err)
	}
	if err := monitor.Close(); err != nil {
		t.Fatal(err)
	}
	listener := platform.held[0].(InterfaceUpdateListener)
	// A late platform callback must be a no-op, not a call into a closed instance.
	listener.UpdateDefaultInterface("en0", 1, false, false)
	listener.UpdateNetworkPath("satisfied")
}

// startStopPlatform is a platform for a full command server start: it keeps
// everything handed to it, like the bindings' ref table before Java's GC.
type startStopPlatform struct {
	retainingPlatform
}

func (p *startStopPlatform) LocalDNSTransport() LocalDNSTransport        { return nil }
func (p *startStopPlatform) UsePlatformAutoDetectInterfaceControl() bool { return false }
func (p *startStopPlatform) AutoDetectInterfaceControl(fd int32) error   { return nil }
func (p *startStopPlatform) UnderNetworkExtension() bool                 { return false }
func (p *startStopPlatform) UnderAppStore() bool                         { return false }
func (p *startStopPlatform) IncludeAllNetworks() bool                    { return false }
func (p *startStopPlatform) ReadWIFIState() WIFIState                    { return WIFIState{} }
func (p *startStopPlatform) ClearDNSCache()                              {}
func (p *startStopPlatform) RegisterMyInterface(name string)             {}
func (p *startStopPlatform) UsePlatformShell() bool                      { return false }
func (p *startStopPlatform) UsePlatformBridge() bool                     { return false }
func (p *startStopPlatform) DeviceHostname() string                      { return "" }
func (p *startStopPlatform) SendNotification(Notification) error         { return nil }
func (p *startStopPlatform) CancelNotification(string, int32) error      { return nil }

func (p *startStopPlatform) StartNeighborMonitor(listener NeighborUpdateListener) error {
	p.held = append(p.held, listener)
	return nil
}

func (p *startStopPlatform) CloseNeighborMonitor(NeighborUpdateListener) error { return nil }

func (p *startStopPlatform) StartDefaultInterfaceMonitor(listener InterfaceUpdateListener) error {
	p.held = append(p.held, listener)
	listener.UpdateDefaultInterface("en0", 1, false, false)
	return nil
}

func (p *startStopPlatform) GetInterfaces() ([]NetworkInterface, error) {
	return []NetworkInterface{{
		Index:     1,
		MTU:       1500,
		Name:      "en0",
		Addresses: []string{"192.168.1.10/24"},
		Flags:     0x13,
		Type:      InterfaceTypeWIFI,
	}}, nil
}

type startStopHandler struct{}

func (startStopHandler) ServiceStop() error   { return nil }
func (startStopHandler) ServiceReload() error { return nil }
func (startStopHandler) GetSystemProxyStatus() (SystemProxyStatus, error) {
	return SystemProxyStatus{}, nil
}
func (startStopHandler) SetSystemProxyEnabled(bool) error { return nil }
func (startStopHandler) TriggerNativeCrash() error        { return nil }
func (startStopHandler) WriteDebugMessage(string)         {}
func (startStopHandler) ConnectSSHAgent() (int32, error)  { return 0, nil }

// The Android client creates a command server per start and closes it on
// stop; the platform keeps the old server and the listeners it got until its
// own GC. None of that may keep a stopped instance alive.
func TestStopStartPlatformDoesNotPinInstance(t *testing.T) {
	dir := t.TempDir()
	oldBase, oldWorking, oldTemp, oldUser, oldGroup := sBasePath, sWorkingPath, sTempPath, sUserID, sGroupID
	sBasePath, sWorkingPath, sTempPath, sUserID, sGroupID = dir, dir, dir, os.Getuid(), os.Getgid()
	defer func() {
		sBasePath, sWorkingPath, sTempPath, sUserID, sGroupID = oldBase, oldWorking, oldTemp, oldUser, oldGroup
	}()
	const config = `{"log":{"disabled":true},"inbounds":[{"type":"mixed","listen":"127.0.0.1","listen_port":0}],"outbounds":[{"type":"direct"}]}`
	platform := new(startStopPlatform)
	var collected []*atomic.Bool
	for range 3 {
		server, err := NewCommandServer(startStopHandler{}, platform)
		if err != nil {
			t.Fatal(err)
		}
		platform.held = append(platform.held, server)
		if err = server.StartOrReloadService(config, OverrideOptions{}); err != nil {
			t.Fatal(err)
		}
		flag := new(atomic.Bool)
		// The *box.Box shell is collected even while its graph lives on; watch the router.
		router := server.StartedService.Instance().Box().Router().(*route.Router)
		runtime.AddCleanup(router, func(flag *atomic.Bool) { flag.Store(true) }, flag)
		router = nil
		collected = append(collected, flag)
		server.Close()
		if err = server.CloseService(); err != nil {
			t.Fatal(err)
		}
	}
	for i, flag := range collected {
		if !waitCollected(flag) {
			t.Fatalf("stopped instance %d is still alive while the platform holds its objects", i+1)
		}
	}
	runtime.KeepAlive(platform)
}

// blockingInterfacesPlatform holds the platform call for the interface list
// once blocked is set, like a slow ConnectivityManager on a network change.
type blockingInterfacesPlatform struct {
	startStopPlatform
	blocked atomic.Bool
	entered chan struct{}
	release chan struct{}
}

func (p *blockingInterfacesPlatform) GetInterfaces() ([]NetworkInterface, error) {
	if p.blocked.CompareAndSwap(true, false) {
		close(p.entered)
		<-p.release
	}
	return p.startStopPlatform.GetInterfaces()
}

// A network change that is still inside the platform call when CloseService
// returns must end quietly: the released network manager is not to be used.
func TestCloseServiceDuringInterfaceUpdate(t *testing.T) {
	dir := t.TempDir()
	oldBase, oldWorking, oldTemp, oldUser, oldGroup := sBasePath, sWorkingPath, sTempPath, sUserID, sGroupID
	sBasePath, sWorkingPath, sTempPath, sUserID, sGroupID = dir, dir, dir, os.Getuid(), os.Getgid()
	defer func() {
		sBasePath, sWorkingPath, sTempPath, sUserID, sGroupID = oldBase, oldWorking, oldTemp, oldUser, oldGroup
	}()
	const config = `{"log":{"disabled":true},"inbounds":[{"type":"mixed","listen":"127.0.0.1","listen_port":0}],"outbounds":[{"type":"direct"}]}`
	platform := &blockingInterfacesPlatform{entered: make(chan struct{}), release: make(chan struct{})}
	server, err := NewCommandServer(startStopHandler{}, platform)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err = server.StartOrReloadService(config, OverrideOptions{}); err != nil {
		t.Fatal(err)
	}
	var listener InterfaceUpdateListener
	for _, object := range platform.held {
		if held, isListener := object.(InterfaceUpdateListener); isListener {
			listener = held
		}
	}
	platform.blocked.Store(true)
	result := make(chan any, 1)
	go func() {
		defer func() { result <- recover() }()
		listener.UpdateDefaultInterface("en0", 1, false, false)
	}()
	<-platform.entered
	if err = server.CloseService(); err != nil {
		t.Fatal(err)
	}
	close(platform.release)
	if reason := <-result; reason != nil {
		t.Fatal("a network change overlapping the stop panicked: ", reason)
	}
	// The late callback must not pin the stopped instance's manager again.
	if server.platformWrapper.networkManagerLx() != nil {
		t.Fatal("the network manager of the stopped instance is still referenced")
	}
	if path := server.platformWrapper.networkPath; path != (platformNetworkPath{}) {
		t.Fatal("the next instance starts with the network path of the stopped one: ", path)
	}
}
