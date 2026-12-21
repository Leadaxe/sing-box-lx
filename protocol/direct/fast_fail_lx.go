package direct

import (
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing/common"
)

// lx: SPEC 187 — the interface lx.fast_fail.auto judges a direct outbound by
// (ALGORITHM §10, AU1): bind_interface if set, otherwise the default interface
// the core tracks.

// FastFailInterfaceLx is the name of the bound interface; empty for the
// default one.
func (h *Outbound) FastFailInterfaceLx() string {
	defaultDialer, isDefault := common.Cast[*dialer.DefaultDialer](h.dialer)
	if !isDefault {
		return ""
	}
	return defaultDialer.BindInterfaceLx()
}
