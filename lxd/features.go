//go:build with_lxd

package lxd

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
)

// lx: SPEC 219 — what the config of the core may use on this machine is up to
// the administrator: security.allowed_features of daemon.json. The rest is
// refused one feature or one node at a time, and the refusal says how to allow
// it.

// featurePolicy is the security policy of the core. It keeps what the last
// start was refused, for the log and the answer to apply.
type featurePolicy struct {
	inner      adapter.SecurityPolicy
	configPath string

	access   sync.Mutex
	refusals []string
}

func newFeaturePolicy(configPath string, allowed []string) (*featurePolicy, error) {
	inner, err := adapter.NewSecurityPolicyLx("by this daemon", allowed...)
	if err != nil {
		return nil, E.Cause(err, "security.allowed_features")
	}
	return &featurePolicy{inner: inner, configPath: configPath}, nil
}

func (p *featurePolicy) CheckFeature(ctx context.Context, feature string) error {
	err := p.inner.CheckFeature(ctx, feature)
	var refused *adapter.SecurityFeatureRefusedLx
	if !errors.As(err, &refused) {
		return err
	}
	if name := adapter.SecurityFeatureNameLx(feature); name != "" {
		refused.Where += `; to allow it, the administrator adds "` + name + `" to "security": {"allowed_features": [...]} in ` +
			p.configPath + " (or runs `sing-box lxd feature allow " + name + "`) and restarts the daemon"
	}
	// box.New gives every endpoint and outbound its tag this way.
	message := refused.Error()
	if metadata := adapter.ContextFrom(ctx); metadata != nil && metadata.Outbound != "" {
		message = F.ToString("node [", metadata.Outbound, "]: ", message)
	}
	p.access.Lock()
	defer p.access.Unlock()
	if !slices.Contains(p.refusals, message) {
		p.refusals = append(p.refusals, message)
	}
	return refused
}

func (p *featurePolicy) reset() {
	if p == nil {
		return
	}
	p.access.Lock()
	defer p.access.Unlock()
	p.refusals = nil
}

func (p *featurePolicy) refused() []string {
	if p == nil {
		return nil
	}
	p.access.Lock()
	defer p.access.Unlock()
	return slices.Clone(p.refusals)
}

// SetFeature allows or denies one feature in daemon.json and changes nothing
// else in the file. changed is false when it was so already.
func SetFeature(stateDir string, name string, allow bool) (changed bool, err error) {
	config, found, err := LoadDaemonConfig(stateDir)
	if err != nil {
		return false, err
	}
	if !found {
		return false, E.New("no ", daemonConfigFile, " in ", stateDir, " (pass --state-dir of the daemon's home)")
	}
	if names := adapter.SecurityFeatureNamesLx(); !slices.Contains(names, name) {
		return false, E.New("unknown feature: ", name, ", known: ", strings.Join(names, ", "))
	}
	if slices.Contains(config.AllowedFeatures, name) == allow {
		return false, nil
	}
	allowed := slices.DeleteFunc(slices.Clone(config.AllowedFeatures), func(it string) bool { return it == name })
	if allow {
		allowed = append(allowed, name)
	}
	updated, err := insertAllowedFeatures(config.Original, allowed)
	if err != nil {
		return false, err
	}
	return true, replaceDaemonConfig(daemonConfigPath(stateDir), updated)
}

// insertAllowedFeatures sets security.allowed_features in the text.
func insertAllowedFeatures(content []byte, allowed []string) ([]byte, error) {
	list := "[]"
	if len(allowed) > 0 {
		list = `["` + strings.Join(allowed, `", "`) + `"]`
	}
	top, err := jsonMembers(content)
	if err != nil {
		return nil, err
	}
	member := `"allowed_features": ` + list
	updated := addMember(content, len(top) > 0, `"security": {`+member+`}`)
	for _, section := range top {
		if section.key != "security" || content[section.start] != '{' {
			continue
		}
		text := content[section.start:section.end]
		members, err := jsonMembers(text)
		if err != nil {
			return nil, err
		}
		updated = replaceBytes(content, section.start, section.end, string(addMember(text, len(members) > 0, member)))
		for _, own := range members {
			if strings.EqualFold(own.key, "allowed_features") {
				updated = replaceBytes(content, section.start+own.start, section.start+own.end, list)
			}
		}
	}
	// The result must read as the same settings with the list set.
	var before, after DaemonConfig
	if err = json.Unmarshal(content, &before); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(updated, &after); err != nil {
		return nil, err
	}
	if !slices.Equal(after.AllowedFeatures, allowed) {
		return nil, E.New("cannot place security.allowed_features in ", daemonConfigFile, ", set it by hand")
	}
	before.AllowedFeatures, after.AllowedFeatures = nil, nil
	if !reflect.DeepEqual(before, after) {
		return nil, E.New("cannot place security.allowed_features in ", daemonConfigFile, ", set it by hand")
	}
	return updated, nil
}
