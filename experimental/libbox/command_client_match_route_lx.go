package libbox

// lx: SPEC 139 §3.7 — which route rule the running core would apply to a
// described connection.

import (
	"context"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"
)

// MatchRouteRequest describes a connection as the rules see it. Everything but
// the target is optional: what is not set the core determines as for a real
// connection. The fields of the source are those of ConnectionTestRequest.
type MatchRouteRequest struct {
	target         string
	network        string
	port           int32
	source         connectionTestSource
	appDNS         bool
	domain         string
	protocol       string
	client         string
	sourcePort     int32
	sourceHostname string
	user           string
}

func NewMatchRouteRequest() *MatchRouteRequest {
	return new(MatchRouteRequest)
}

// SetTarget sets the domain, address, host:port or URL.
func (r *MatchRouteRequest) SetTarget(target string) { r.target = target }

// SetNetwork sets "tcp" (default) or "udp".
func (r *MatchRouteRequest) SetNetwork(network string) { r.network = network }

// SetPort sets the destination port; 0 means the port of the target, else 443.
func (r *MatchRouteRequest) SetPort(port int32) { r.port = port }

// SetAppDNS first asks DNS the way an app does and matches the address it gets:
// what a connection through TUN looks like.
func (r *MatchRouteRequest) SetAppDNS(enabled bool) { r.appDNS = enabled }

// SetDomain sets the name of the connection when the target is an address.
func (r *MatchRouteRequest) SetDomain(domain string) { r.domain = domain }

// SetProtocol sets what the sniffer would find, e.g. "quic"; the sniffer does not
// run then.
func (r *MatchRouteRequest) SetProtocol(protocol string) { r.protocol = protocol }

// SetClient sets the client the sniffer would find, e.g. "chromium".
func (r *MatchRouteRequest) SetClient(client string) { r.client = client }

// SetInbound sets the inbound tag the connection enters through.
func (r *MatchRouteRequest) SetInbound(tag string) { r.source.Inbound = tag }

// SetPackageName sets the Android package.
func (r *MatchRouteRequest) SetPackageName(name string) { r.source.PackageName = name }

// SetUID sets the source user id; 0 means not set.
func (r *MatchRouteRequest) SetUID(uid int32) { r.source.Uid = uid }

// SetUser sets the system user of the program; "root" is also user id 0.
func (r *MatchRouteRequest) SetUser(user string) { r.user = user }

// SetProcessPath sets the process path; the rules take the process name from it.
func (r *MatchRouteRequest) SetProcessPath(path string) { r.source.ProcessPath = path }

// SetSourceIP sets the source address.
func (r *MatchRouteRequest) SetSourceIP(ip string) { r.source.SourceIP = ip }

// SetSourcePort sets the source port; 0 means a random one.
func (r *MatchRouteRequest) SetSourcePort(port int32) { r.sourcePort = port }

// SetSourceMAC sets the source MAC address.
func (r *MatchRouteRequest) SetSourceMAC(mac string) { r.source.SourceMAC = mac }

// SetSourceHostname sets the name of the source device.
func (r *MatchRouteRequest) SetSourceHostname(name string) { r.sourceHostname = name }

// SetAuthUser sets the authenticated inbound user.
func (r *MatchRouteRequest) SetAuthUser(user string) { r.source.AuthUser = user }

func (r *MatchRouteRequest) toGRPC() *daemon.MatchRouteRequest {
	source := &ConnectionTestRequest{source: r.source}
	return &daemon.MatchRouteRequest{
		Target:         r.target,
		Network:        r.network,
		Port:           uint32(max(r.port, 0)),
		Source:         source.toGRPC().Source,
		AppDNS:         r.appDNS,
		Domain:         r.domain,
		Protocol:       r.protocol,
		Client:         r.client,
		SourcePort:     uint32(max(r.sourcePort, 0)),
		SourceHostname: r.sourceHostname,
		User:           r.user,
	}
}

// MatchRouteResult is the answer of CommandClient.MatchRoute: an object with
// getters and iterators, as gomobile binds no slices (SPEC 037, SPEC 038).
type MatchRouteResult struct {
	err          string
	ruleIndex    int32
	rule         string
	action       string
	outbound     string
	chain        []string
	ruleSet      string
	ruleSets     []string
	addresses    []string
	dnsServer    string
	dnsRule      string
	dnsError     string
	notEvaluated []*MatchRouteNotEvaluated
}

// ErrorMessage returns an invalid request (RuleIndex -1, empty Rule), or why the
// router would refuse the connection at Rule. A reject rule is not an error.
func (r *MatchRouteResult) ErrorMessage() string { return r.err }

// RuleIndex returns the position in route.rules; -1: no rule matched, Rule is
// "final" and Outbound is the final outbound.
func (r *MatchRouteResult) RuleIndex() int32 { return r.ruleIndex }
func (r *MatchRouteResult) Rule() string     { return r.rule }

// Action returns route, bypass, reject or hijack-dns.
func (r *MatchRouteResult) Action() string   { return r.action }
func (r *MatchRouteResult) Outbound() string { return r.outbound }

// Chain returns Outbound and, through its groups, the node of this moment.
func (r *MatchRouteResult) Chain() StringIterator { return newIterator(r.chain) }

// RuleSet returns the set by which the rule matched, the first one in the order of
// the rule; empty when the rule matched by a condition of its own.
func (r *MatchRouteResult) RuleSet() string { return r.ruleSet }

// RuleSets returns every set of the config that holds the target. A set no rule
// uses is unloaded by the core and never listed.
func (r *MatchRouteResult) RuleSets() StringIterator { return newIterator(r.ruleSets) }

// Addresses returns what DNS returned: for SetAppDNS, else for a resolve rule.
func (r *MatchRouteResult) Addresses() StringIterator { return newIterator(r.addresses) }

// DNSServer, DNSRule and DNSError are about the query of SetAppDNS. With DNSError
// there is no address and the rules were matched for the domain.
func (r *MatchRouteResult) DNSServer() string { return r.dnsServer }
func (r *MatchRouteResult) DNSRule() string   { return r.dnsRule }
func (r *MatchRouteResult) DNSError() string  { return r.dnsError }

// NotEvaluated returns the rules up to the matched one, itself included, whose
// outcome depends on something unknown about the connection.
func (r *MatchRouteResult) NotEvaluated() MatchRouteNotEvaluatedIterator {
	return newIterator(r.notEvaluated)
}

// MatchRouteNotEvaluated is one rule of MatchRouteResult.NotEvaluated.
type MatchRouteNotEvaluated struct {
	ruleIndex int32
	rule      string
	reason    string
}

func (r *MatchRouteNotEvaluated) RuleIndex() int32 { return r.ruleIndex }
func (r *MatchRouteNotEvaluated) Rule() string     { return r.rule }
func (r *MatchRouteNotEvaluated) Reason() string   { return r.reason }

type MatchRouteNotEvaluatedIterator interface {
	Len() int32
	HasNext() bool
	Next() *MatchRouteNotEvaluated
}

// MatchRoute returns the route rule the running core would apply to the described
// connection (SPEC 139 §3.7). Nothing is connected to; DNS is asked only with
// SetAppDNS or by a resolve rule. An invalid request comes back in ErrorMessage.
func (c *CommandClient) MatchRoute(request *MatchRouteRequest) (*MatchRouteResult, error) {
	if request == nil {
		return nil, E.New("match route: missing request")
	}
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*MatchRouteResult, error) {
		response, err := client.MatchRoute(ctx, request.toGRPC())
		if err != nil {
			return nil, E.Cause(err, "match route")
		}
		result := &MatchRouteResult{
			err:       response.Error,
			ruleIndex: response.RuleIndex,
			rule:      response.Rule,
			action:    response.Action,
			outbound:  response.Outbound,
			chain:     response.Chain,
			ruleSet:   response.RuleSet,
			ruleSets:  response.RuleSets,
			addresses: response.Addresses,
			dnsServer: response.DnsServer,
			dnsRule:   response.DnsRule,
			dnsError:  response.DnsError,
		}
		for _, it := range response.NotEvaluated {
			result.notEvaluated = append(result.notEvaluated, &MatchRouteNotEvaluated{
				ruleIndex: it.RuleIndex,
				rule:      it.Rule,
				reason:    it.Reason,
			})
		}
		return result, nil
	})
}
