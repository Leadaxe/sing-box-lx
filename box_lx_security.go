package box

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
)

// dropRefusedNTPWriteLx turns write_to_system off when the security policy
// refuses it (SPEC 219): the core still takes the time from NTP for itself.
func dropRefusedNTPWriteLx(ctx context.Context, logger log.ContextLogger, options *option.NTPOptions) {
	if options.WriteToSystem && adapter.CheckRefusedFeatureLx(ctx, logger, adapter.SecurityFeatureNTPWriteLx, "the system clock is left alone") != nil {
		options.WriteToSystem = false
	}
}
