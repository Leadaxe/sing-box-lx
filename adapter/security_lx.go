package adapter

// lx: SPEC 219 — a security policy that refuses a feature and keeps the config.
//
// The policy of upstream's daemon answers with a plain error, and the config
// does not load. The policy here answers with SecurityFeatureRefusedLx: the
// caller drops the one feature (or, where nothing is left without it, the one
// node) with a warning, and the rest of the config runs.

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
)

// The features as upstream names them in the calls of CheckSecurityFeature.
const (
	SecurityFeatureNTPWriteLx     = "NTP `write_to_system`"
	SecurityFeatureCSDWrapperLx   = "OpenConnect `csd.wrapper_path`"
	SecurityFeatureHIPWrapperLx   = "OpenConnect `hip.wrapper_path`"
	SecurityFeatureTNCCWrapperLx  = "OpenConnect `tncc.wrapper_path`"
	SecurityFeatureTailscaleSSHLx = "Tailscale `ssh_server`"
	securityFeatureTorLx          = "Tor outbound"
)

// securityFeatureNamesLx maps a feature to the name an allow list uses. A
// feature that is not here cannot be allowed; security_lx_test.go fails when
// upstream adds one.
var securityFeatureNamesLx = map[string]string{
	SecurityFeatureNTPWriteLx:     "ntp.write_to_system",
	SecurityFeatureCSDWrapperLx:   "openconnect.csd.wrapper_path",
	SecurityFeatureHIPWrapperLx:   "openconnect.hip.wrapper_path",
	SecurityFeatureTNCCWrapperLx:  "openconnect.tncc.wrapper_path",
	SecurityFeatureTailscaleSSHLx: "tailscale.ssh_server",
	securityFeatureTorLx:          "tor",
}

// SecurityFeatureRefusedLx is the answer of a policy that refuses the feature
// only, not the config.
type SecurityFeatureRefusedLx struct {
	Feature string
	Where   string
}

func (e *SecurityFeatureRefusedLx) Error() string {
	return e.Feature + " is not allowed " + e.Where
}

// SecurityFeatureNamesLx returns the names an allow list may hold, sorted.
func SecurityFeatureNamesLx() []string {
	names := make([]string, 0, len(securityFeatureNamesLx))
	for _, name := range securityFeatureNamesLx {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// SecurityFeatureNameLx returns the name of a feature in an allow list, "" for
// one that cannot be allowed.
func SecurityFeatureNameLx(feature string) string {
	return securityFeatureNamesLx[feature]
}

// IsSecurityFeatureRefusedLx tells that answer from any other error.
func IsSecurityFeatureRefusedLx(err error) bool {
	var refused *SecurityFeatureRefusedLx
	return errors.As(err, &refused)
}

// CheckRefusedFeatureLx returns the refusal when the policy refuses the feature
// only, after a warning that says what happens without the feature. Any other
// answer is left to the CheckSecurityFeature call that follows: nil here.
func CheckRefusedFeatureLx(ctx context.Context, logger logger.Logger, feature string, consequence string) error {
	err := CheckSecurityFeature(ctx, feature)
	if !IsSecurityFeatureRefusedLx(err) {
		return nil
	}
	logger.Warn(err, ": ", consequence)
	return err
}

type securityPolicyLx struct {
	where   string
	allowed []string
}

// NewSecurityPolicyLx refuses every feature except the allowed ones, given by
// the names of securityFeatureNamesLx. where ends the refusal: "on Android".
func NewSecurityPolicyLx(where string, allowed ...string) (SecurityPolicy, error) {
	known := SecurityFeatureNamesLx()
	for _, name := range allowed {
		if !common.Contains(known, name) {
			return nil, E.New("unknown security feature: ", name, ", known: ", strings.Join(known, ", "))
		}
	}
	return &securityPolicyLx{where: where, allowed: allowed}, nil
}

func (p *securityPolicyLx) CheckFeature(ctx context.Context, feature string) error {
	name, listed := securityFeatureNamesLx[feature]
	if listed && common.Contains(p.allowed, name) {
		return nil
	}
	return &SecurityFeatureRefusedLx{Feature: feature, Where: p.where}
}
