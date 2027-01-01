package libbox

import (
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
)

// lx: SPEC 184 — objects handed to the platform side (Java and Swift via the
// sing-ffi bindings) stay referenced from the Go ref table until the platform
// garbage-collects its proxy. On Android the VPN process allocates almost
// nothing on the Java heap, so that can take many minutes, and every such
// object that reaches the box instance (callbacks, loggers, the service
// registry in a context) pins the whole previous instance after Stop: about
// 9-10 MB per restart with a ~1000-node profile. Everything below hands the
// platform a small object that no longer reaches the instance once it is done.

// interfaceUpdateListenerProxy is what the platform holds instead of the
// default interface monitor itself. Close detaches it, so a platform that
// keeps the proxy (or calls it late) reaches nothing.
type interfaceUpdateListenerProxy struct {
	monitor atomic.Pointer[platformDefaultInterfaceMonitor]
}

var _ InterfaceUpdateListener = (*interfaceUpdateListenerProxy)(nil)

func newInterfaceUpdateListenerProxy(monitor *platformDefaultInterfaceMonitor) *interfaceUpdateListenerProxy {
	proxy := new(interfaceUpdateListenerProxy)
	proxy.monitor.Store(monitor)
	return proxy
}

func (p *interfaceUpdateListenerProxy) UpdateDefaultInterface(interfaceName string, interfaceIndex int32, isExpensive bool, isConstrained bool) {
	monitor := p.monitor.Load()
	if monitor == nil {
		return
	}
	monitor.UpdateDefaultInterface(interfaceName, interfaceIndex, isExpensive, isConstrained)
}

func (p *interfaceUpdateListenerProxy) UpdateNetworkPath(networkPath string) {
	monitor := p.monitor.Load()
	if monitor == nil {
		return
	}
	monitor.UpdateNetworkPath(networkPath)
}

func (p *interfaceUpdateListenerProxy) detach() {
	p.monitor.Store(nil)
}

// networkManagerLx and releaseNetworkManagerLx drop the wrapper's reference to
// the network manager of a stopped instance. The platform creates a command
// server per start on Android and keeps the old server's proxy until its own
// GC, and the server's wrapper would otherwise keep the stopped instance's
// network manager (router, managers, context) for that long. It is released
// only after the instance is closed: until then the default interface monitor
// may still call into it. A manager set meanwhile by a newer instance is kept.
//
// A network change may outlive the close: the platform call for the interface
// list takes a while and the close does not wait for it. The field is therefore
// only accessed under defaultInterfaceAccess, and updateDefaultInterface takes
// the manager once and ends if it is already released.
func (w *platformInterfaceWrapper) networkManagerLx() adapter.NetworkManager {
	if w == nil {
		return nil
	}
	w.defaultInterfaceAccess.Lock()
	defer w.defaultInterfaceAccess.Unlock()
	return w.networkManager
}

func (w *platformInterfaceWrapper) setNetworkManagerLx(networkManager adapter.NetworkManager) {
	w.defaultInterfaceAccess.Lock()
	defer w.defaultInterfaceAccess.Unlock()
	w.networkManager = networkManager
}

func (w *platformInterfaceWrapper) releaseNetworkManagerLx(networkManager adapter.NetworkManager) {
	if networkManager == nil {
		return
	}
	w.defaultInterfaceAccess.Lock()
	defer w.defaultInterfaceAccess.Unlock()
	if w.networkManager == networkManager {
		w.networkManager = nil
		w.networkPath = platformNetworkPath{}
	}
}
