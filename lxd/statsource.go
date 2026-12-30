//go:build with_lxd

package lxd

import (
	"context"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/daemon"
)

// statsSource is the slice of the running service GET /admin/stats needs.
// It is separate from `reloader` and optional: the controller type-asserts for
// it, so unit tests keep passing a bare reloader fake and the endpoint simply
// reports "no core" for them.
type statsSource interface {
	// CoreStats returns the live counters, or ok=false when no core is up.
	CoreStats() (uptime time.Duration, uplink int64, downlink int64, connections int, ok bool)
}

// observableService is the real service as the controller sees it: a reloader
// that also answers CoreStats. Embedding rather than wrapping keeps every
// other method (CloseService) reachable unchanged.
type observableService struct {
	*daemon.StartedService
	features *featurePolicy
}

// StartOrReloadService starts the count of the refused features anew (SPEC 219).
func (s observableService) StartOrReloadService(ctx context.Context, profileContent string, options *daemon.OverrideOptions) error {
	s.features.reset()
	return s.StartedService.StartOrReloadService(ctx, profileContent, options)
}

// CoreStats reads the live counters. The traffic manager belongs to the box
// instance, so every field disappears together when the core goes down —
// hence one `ok` for the whole set rather than a per-field optional.
func (s observableService) CoreStats() (time.Duration, int64, int64, int, bool) {
	instance := s.Instance()
	if instance == nil {
		return 0, 0, 0, 0, false
	}
	manager := instance.TrafficManager()
	if manager == nil {
		return 0, 0, 0, 0, false
	}
	// startedAt is zeroed on stop, so a zero value means "not running" even if
	// an Instance pointer lingers.
	startedAt := s.StartedAt()
	if startedAt.IsZero() {
		return 0, 0, 0, 0, false
	}
	uplink, downlink := manager.Total()
	return time.Since(startedAt), uplink, downlink, manager.ConnectionsLen(), true
}

// LiveRuleSet hands out a rule-set of the running core by tag (SPEC 159), so
// the controller can wait for it to reload a replaced file.
func (s observableService) LiveRuleSet(tag string) (liveRuleSet, bool) {
	instance := s.Instance()
	if instance == nil {
		return nil, false
	}
	boxInstance := instance.Box()
	if boxInstance == nil {
		return nil, false
	}
	return boxInstance.Router().RuleSet(tag)
}

// TunInterfaceNames answers the hooks' LXD_TUN_INTERFACE (SPEC 135): the
// actual name of every tun inbound named by tag, in the caller's order, ""
// where the box has no such tun. The core runs in this process, so the name
// is read straight off the inbound through its lx accessor.
func (s observableService) TunInterfaceNames(tags []string) []string {
	names := make([]string, len(tags))
	instance := s.Instance()
	if instance == nil {
		return names
	}
	boxInstance := instance.Box()
	if boxInstance == nil {
		return names
	}
	manager := boxInstance.Inbound()
	for index, tag := range tags {
		inbound, loaded := manager.Get(tag)
		if !loaded || inbound.Type() != C.TypeTun {
			continue
		}
		if named, ok := inbound.(interface{ InterfaceName() string }); ok {
			names[index] = named.InterfaceName()
		}
	}
	return names
}
