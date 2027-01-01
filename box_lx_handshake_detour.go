package box

import (
	"strings"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
)

// warnOldHandshakeKeys names the keys of masque-client nodes that have moved into
// the block `handshake` (lx: SPEC 204 ALGORITHM C10). It runs before the chain
// rewrite, which builds the nodes anew.
func warnOldHandshakeKeys(options *option.Options, logger log.Logger) {
	for _, endpoint := range options.Endpoints {
		client, isClient := endpoint.Options.(*option.MASQUEClientEndpointOptions)
		if !isClient {
			continue
		}
		for _, key := range client.OldHandshakeKeys {
			logger.Warn("endpoint[", endpoint.Tag, "]: ", key.Old, " is renamed to ", key.New, ", the old name will be a load error in a later release")
		}
	}
}

// checkHandshakeDetours fails the load on a `handshake.detour` of a
// masque-client node that names nothing or reaches the server through that very
// node (lx: SPEC 204 ALGORITHM C2, items 2 and 3). It runs after the chain
// rewrite: a chain is seen as its hops and the `detour` they give.
func checkHandshakeDetours(options *option.Options) error {
	nodes := make(map[string]any, len(options.Outbounds)+len(options.Endpoints))
	for _, outbound := range options.Outbounds {
		nodes[outbound.Tag] = outbound.Options
	}
	for _, endpoint := range options.Endpoints {
		nodes[endpoint.Tag] = endpoint.Options
	}
	for _, endpoint := range options.Endpoints {
		client, isClient := endpoint.Options.(*option.MASQUEClientEndpointOptions)
		if !isClient || client.HandshakeDetour() == "" {
			continue
		}
		helper := client.HandshakeDetour()
		if helper == endpoint.Tag {
			return E.New("endpoint[", endpoint.Tag, "]: handshake.detour is the endpoint itself")
		}
		if _, loaded := nodes[helper]; !loaded {
			return E.New("endpoint[", endpoint.Tag, "]: handshake.detour: unknown outbound/endpoint tag: ", helper)
		}
		if path := dialPath(nodes, helper, endpoint.Tag); path != nil {
			return E.New("endpoint[", endpoint.Tag, "]: handshake.detour goes through the endpoint itself: ", strings.Join(path, " -> "))
		}
	}
	return nil
}

// dialPath returns the tags a dial through from may pass on its way to to, or
// nil when it never gets there. Every member of a group counts, not its pick.
func dialPath(nodes map[string]any, from string, to string) []string {
	visited := make(map[string]bool)
	var walk func(tag string) []string
	walk = func(tag string) []string {
		if tag == to {
			return []string{tag}
		}
		if visited[tag] {
			return nil
		}
		visited[tag] = true
		for _, next := range dialsThrough(nodes[tag]) {
			if path := walk(next); path != nil {
				return append([]string{tag}, path...)
			}
		}
		return nil
	}
	return walk(from)
}

func dialsThrough(rawOptions any) []string {
	var tags []string
	switch options := rawOptions.(type) {
	case *option.SelectorOutboundOptions:
		return option.OutboundTagsLx(options.Outbounds)
	case *option.URLTestOutboundOptions:
		return option.OutboundTagsLx(options.Outbounds)
	case *option.ChainOutboundOptions:
		return options.Outbounds
	case *option.ChainHopOutboundOptions:
		tags = append(tags, options.Outbound)
		if options.Below != "" {
			tags = append(tags, options.Below)
		}
		return tags
	case *option.MASQUEClientEndpointOptions:
		if options.HandshakeDetour() != "" {
			tags = append(tags, options.HandshakeDetour())
		}
	}
	if wrapper, isWrapper := rawOptions.(option.DialerOptionsWrapper); isWrapper {
		if detour := wrapper.TakeDialerOptions().Detour.Tag; detour != "" {
			tags = append(tags, detour)
		}
	}
	return tags
}
