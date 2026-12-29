package openconnect

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 219 — a wrapper the security policy refuses is dropped, and the
// endpoint works as one without a wrapper: a gateway that asks for the check of
// the device gets the report the core builds itself.

const refusedWrapperConsequenceLx = "the built-in check of the device is used"

// dropRefusedWrappersLx returns the options without the refused wrappers and
// the refusals. The structures behind the options stay as they are.
func dropRefusedWrappersLx(ctx context.Context, logger log.ContextLogger, options option.OpenConnectEndpointOptions) (option.OpenConnectEndpointOptions, error) {
	var refusals []error
	refused := func(wrapperPath string, feature string) bool {
		if wrapperPath == "" {
			return false
		}
		refusal := adapter.CheckRefusedFeatureLx(ctx, logger, feature, refusedWrapperConsequenceLx)
		if refusal == nil {
			return false
		}
		refusals = append(refusals, refusal)
		return true
	}
	if options.CSD != nil && refused(options.CSD.WrapperPath, adapter.SecurityFeatureCSDWrapperLx) {
		csd := *options.CSD
		csd.WrapperPath = ""
		options.CSD = &csd
	}
	if options.HIP != nil && refused(options.HIP.WrapperPath, adapter.SecurityFeatureHIPWrapperLx) {
		hip := *options.HIP
		hip.WrapperPath = ""
		options.HIP = &hip
	}
	if options.TNCC != nil && refused(options.TNCC.WrapperPath, adapter.SecurityFeatureTNCCWrapperLx) {
		tncc := *options.TNCC
		tncc.WrapperPath = ""
		options.TNCC = &tncc
	}
	return options, E.Errors(refusals...)
}

// explainRefusedWrapperLx adds the refusal to the error of a tunnel that does
// not come up: the gateway may be the one that wants the wrapper's report.
func (e *Endpoint) explainRefusedWrapperLx(status *adapter.VPNStatus) {
	if e.refusedWrapper == nil {
		return
	}
	note := " (" + e.refusedWrapper.Error() + ": " + refusedWrapperConsequenceLx + ")"
	if status.Error != "" {
		status.Error += note
	}
	if status.LastError != "" {
		status.LastError += note
	}
}
