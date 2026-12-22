package daemon

import "github.com/sagernet/sing-box/common/trafficcontrol"

// lx: SPEC 202 — the traffic totals of a status belong to one core: they start from zero
// with it, so a rate is the difference of two totals of the same core only.

// readStatusTrafficLx is readStatus with the traffic manager its totals were read from,
// nil while there is no core. A core replaced during the read is read again.
func (s *StartedService) readStatusTrafficLx() (*Status, *trafficcontrol.Manager) {
	for {
		before := s.trafficManagerLx()
		status := s.readStatus()
		if s.trafficManagerLx() == before {
			return status, before
		}
	}
}

func (s *StartedService) trafficManagerLx() *trafficcontrol.Manager {
	s.serviceAccess.RLock()
	defer s.serviceAccess.RUnlock()
	if s.instance == nil {
		return nil
	}
	return s.instance.trafficManager
}
