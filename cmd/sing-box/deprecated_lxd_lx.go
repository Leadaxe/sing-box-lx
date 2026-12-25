//go:build with_lxd

package main

import (
	"context"
	"sync"

	"github.com/sagernet/sing-box/experimental/deprecated"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
)

// lxdDeprecatedManager only warns, as libbox does. The manager of `sing-box run` ends
// the process on a feature that goes away in the next minor version: in the daemon that
// would take the control channel down together with the core, and the service manager
// would start it into the same config again.
type lxdDeprecatedManager struct {
	logger   logger.Logger
	access   sync.Mutex
	reported map[string]bool
}

func contextWithLxdDeprecated(ctx context.Context, logger logger.Logger) context.Context {
	return service.ContextWith[deprecated.Manager](service.ExtendContext(ctx), &lxdDeprecatedManager{
		logger:   logger,
		reported: make(map[string]bool),
	})
}

func (m *lxdDeprecatedManager) ReportDeprecated(feature deprecated.Note) {
	m.access.Lock()
	defer m.access.Unlock()
	if m.reported[feature.Name] {
		return
	}
	m.reported[feature.Name] = true
	m.logger.Warn(feature.MessageWithLink())
}
