//go:build with_lx_command

package daemon

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxtrace"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/route"
	E "github.com/sagernet/sing/common/exceptions"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"golang.org/x/net/idna"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// lx: SPEC 139 §3.7 — MatchRoute: which route rule the running core would apply
// to a connection described by the request. The router's own loop matches
// (route/match_route_lx.go), the app's DNS queries are those of the connection
// test; nothing is connected to.

const matchRouteDefaultPort = 443

// routeMatcherLx is reached by assertion, as ruleHitsReader: the method lives on
// the concrete router, not on the adapter interface.
type routeMatcherLx interface {
	MatchRouteLx(ctx context.Context, metadata adapter.InboundContext, payload []byte, sniffedDomain string) route.RouteMatchLx
}

func (s *StartedService) MatchRoute(ctx context.Context, request *MatchRouteRequest) (*MatchRouteResponse, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED || s.instance == nil {
		s.serviceAccess.RUnlock()
		return nil, status.Error(codes.FailedPrecondition, "service is not started")
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()

	matcher, isMatcher := boxService.router.(routeMatcherLx)
	if !isMatcher {
		return nil, status.Error(codes.FailedPrecondition, "router not available")
	}
	target, err := parseMatchRouteTarget(request)
	if err != nil {
		return matchRouteInvalid(err), nil
	}
	metadata, err := matchRouteSource(boxService, request)
	if err != nil {
		return matchRouteInvalid(err), nil
	}
	ctx, cancel := context.WithTimeout(ctx, connectionTestDefaultTimeout)
	defer cancel()

	response := &MatchRouteResponse{}
	metadata.Destination = M.ParseSocksaddrHostPort(target.host, target.port)
	if request.AppDNS && !metadata.Destination.IsIP() {
		answer, err := matchRouteAppDNS(ctx, boxService, target.host, metadata, response)
		if err != nil {
			return nil, err
		}
		if answer.IsValid() {
			metadata.Destination = M.SocksaddrFrom(answer, target.port)
		}
	}
	metadata.Domain = target.domain
	metadata.Protocol = strings.TrimSpace(request.Protocol)
	metadata.Client = strings.TrimSpace(request.Client)

	name := target.domain
	if name == "" {
		name = target.host
	}
	var payload []byte
	if metadata.Network == N.NetworkTCP {
		payload = matchRoutePayload(target.scheme, name)
	}
	if _, err = netip.ParseAddr(name); err == nil {
		name = "" // an address is not a name the sniffer would find
	}
	match := matcher.MatchRouteLx(matchRouteTrace(ctx, boxService), metadata, payload, name)
	matchRouteToProto(match, response)
	return response, nil
}

func matchRouteInvalid(err error) *MatchRouteResponse {
	return &MatchRouteResponse{Error: err.Error(), RuleIndex: -1}
}

// matchRouteTrace marks everything done in ctx as a test: no counters, no
// refusals, no group state (SPEC 139 §5).
func matchRouteTrace(ctx context.Context, instance *Instance) context.Context {
	return lxtrace.With(ctx, lxtrace.New(lxtrace.Options{
		Probe:     true,
		Depth:     lxtrace.DepthRoute,
		Outbounds: instance.outboundManager,
	}))
}

type matchRouteTarget struct {
	scheme string // "http", "https" or empty: the first bytes of the client are unknown
	host   string // an address without brackets or a normalized domain
	domain string // MatchRouteRequest.domain, normalized
	port   uint16
}

func parseMatchRouteTarget(request *MatchRouteRequest) (matchRouteTarget, error) {
	var target matchRouteTarget
	text := strings.TrimSpace(request.Target)
	if text == "" {
		return target, E.New("empty target")
	}
	var portText string
	if address, err := netip.ParseAddr(text); err == nil {
		target.host = address.Unmap().String()
	} else {
		if !strings.Contains(text, "://") {
			text = "//" + text
		}
		link, err := url.Parse(text)
		if err != nil {
			return target, E.New("invalid target: ", request.Target)
		}
		target.scheme = link.Scheme
		portText = link.Port()
		if address, err := netip.ParseAddr(strings.TrimSuffix(link.Hostname(), ".")); err == nil {
			target.host = address.Unmap().String()
		} else if target.host, err = normalizeDomainLx(link.Hostname()); err != nil {
			return target, E.Cause(err, "invalid target: ", request.Target)
		}
	}
	if strings.TrimSpace(request.Domain) != "" {
		var err error
		target.domain, err = normalizeDomainLx(request.Domain)
		if err != nil {
			return target, E.Cause(err, "invalid domain: ", request.Domain)
		}
	}
	switch {
	case request.Port > 65535:
		return target, E.New("invalid port: ", request.Port)
	case request.Port != 0:
		target.port = uint16(request.Port)
	case portText != "":
		port, err := strconv.ParseUint(portText, 10, 16)
		if err != nil || port == 0 {
			return target, E.New("invalid port: ", portText)
		}
		target.port = uint16(port)
	case target.scheme == "http":
		target.port = 80
	default:
		target.port = matchRouteDefaultPort
	}
	switch target.scheme {
	case "http", "https":
	default:
		switch target.port {
		case 80:
			target.scheme = "http"
		case 443:
			target.scheme = "https"
		default:
			target.scheme = ""
		}
	}
	return target, nil
}

// domainToASCIILx converts national letters the way browsers do. Only a name with
// such letters goes through it: names like r3---sn or _dmarc are real and the
// stricter checks refuse them.
var domainToASCIILx = idna.New(idna.MapForLookup(), idna.Transitional(false), idna.StrictDomainName(false))

func normalizeDomainLx(domain string) (string, error) {
	domain = strings.TrimSpace(domain)
	for _, char := range domain {
		if char < 0x80 {
			continue
		}
		var err error
		domain, err = domainToASCIILx.ToASCII(domain)
		if err != nil {
			return "", err
		}
		break
	}
	domain = strings.ToLower(strings.TrimSuffix(domain, "."))
	if domain == "" {
		return "", E.New("missing host")
	}
	if !M.IsDomainName(domain) {
		return "", E.New("not a domain name")
	}
	return domain, nil
}

// matchRouteSource is the source of a connection test plus the fields only
// MatchRoute takes.
func matchRouteSource(instance *Instance, request *MatchRouteRequest) (adapter.InboundContext, error) {
	network := strings.ToLower(strings.TrimSpace(request.Network))
	switch network {
	case "":
		network = N.NetworkTCP
	case N.NetworkTCP, N.NetworkUDP:
	default:
		return adapter.InboundContext{}, E.New("invalid network: ", request.Network)
	}
	metadata, err := connectionTestMetadata(instance, request.Source, network)
	if err != nil {
		return metadata, err
	}
	if request.SourcePort > 65535 {
		return metadata, E.New("invalid source port: ", request.SourcePort)
	}
	if request.SourcePort != 0 {
		metadata.Source.Port = uint16(request.SourcePort)
	}
	metadata.SourceHostname = request.SourceHostname
	if request.User != "" {
		if metadata.ProcessInfo == nil {
			metadata.ProcessInfo = &adapter.ConnectionOwner{UserId: -1}
		}
		metadata.ProcessInfo.UserName = request.User
		if request.User == "root" && metadata.ProcessInfo.UserId == -1 {
			metadata.ProcessInfo.UserId = 0
		}
	}
	return metadata, nil
}

// matchRouteAppDNS asks the DNS queries of the connection test (runAppDNS) and
// returns the address the app would connect to.
func matchRouteAppDNS(ctx context.Context, instance *Instance, host string, metadata adapter.InboundContext, response *MatchRouteResponse) (netip.Addr, error) {
	dnsRouter := service.FromContext[adapter.DNSRouter](instance.ctx)
	if dnsRouter == nil {
		return netip.Addr{}, status.Error(codes.FailedPrecondition, "dns router not available")
	}
	ctx = matchRouteTrace(ctx, instance)
	metadata.Destination = M.Socksaddr{}
	test := &connectionTest{instance: instance, host: host, metadata: metadata, dnsRouter: dnsRouter}
	answer := test.runAppDNS(ctx).Unmap()
	for _, address := range test.answers {
		response.Addresses = append(response.Addresses, address.Unmap().String())
	}
	stages := lxtrace.From(ctx).Finish(nil).Stages
	query := matchRouteAppDNSQuery(stages, answer)
	if query == nil {
		response.DnsError = "no DNS query was made"
		return answer, nil
	}
	response.DnsRule = strings.TrimSuffix(lastSnapshotAttr(*query, "dns_rule"), " ("+snapshotAttr(*query, "type")+")")
	for _, stage := range stages {
		if stage.Kind == "dns" && stage.Parent == query.ID {
			response.DnsServer = stage.Subject // the last one is the one the answer came from
		}
	}
	if !answer.IsValid() {
		response.DnsError = query.Error
		if response.DnsError == "" {
			response.DnsError = "no address in the answer"
		}
	}
	return answer, nil
}

// matchRouteAppDNSQuery picks the query to report: the one that gave the address,
// else the first failed one of A and AAAA, else the first one.
func matchRouteAppDNSQuery(stages []lxtrace.StageSnapshot, answer netip.Addr) *lxtrace.StageSnapshot {
	wanted := "A"
	if answer.Is6() {
		wanted = "AAAA"
	}
	var first, failed *lxtrace.StageSnapshot
	for i := range stages {
		stage := &stages[i]
		if stage.Kind != stageAppDNS {
			continue
		}
		queryType := snapshotAttr(*stage, "type")
		if answer.IsValid() && queryType == wanted {
			return stage
		}
		if first == nil {
			first = stage
		}
		if failed == nil && stage.Result == lxtrace.Failed && queryType != "HTTPS" {
			failed = stage
		}
	}
	if failed != nil {
		return failed
	}
	return first
}

func lastSnapshotAttr(snapshot lxtrace.StageSnapshot, key string) string {
	var value string
	for _, attr := range snapshot.Attrs {
		if attr.Key == key {
			value = attr.Value
		}
	}
	return value
}

// matchRoutePayload is what a browser would send first, for the sniffer: a TLS
// ClientHello or an HTTP request with the name. For another port it is unknown.
func matchRoutePayload(scheme string, host string) []byte {
	switch scheme {
	case "http":
		if strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		return []byte("GET / HTTP/1.1\r\nHost: " + host + "\r\n\r\n")
	case "https":
		conn := &clientHelloConnLx{}
		_ = tls.Client(conn, &tls.Config{ServerName: host, NextProtos: []string{"h2", "http/1.1"}}).Handshake()
		return conn.clientHello
	default:
		return nil
	}
}

// clientHelloConnLx keeps the first write of a TLS client and ends its handshake.
type clientHelloConnLx struct {
	net.Conn
	clientHello []byte
}

func (c *clientHelloConnLx) Write(p []byte) (int, error) {
	if c.clientHello == nil {
		c.clientHello = append([]byte(nil), p...)
	}
	return len(p), nil
}

func (c *clientHelloConnLx) Read([]byte) (int, error) { return 0, io.EOF }

func (c *clientHelloConnLx) Close() error { return nil }

func matchRouteToProto(match route.RouteMatchLx, response *MatchRouteResponse) {
	if match.Err != nil {
		response.Error = match.Err.Error()
	}
	response.RuleIndex = int32(match.RuleIndex)
	switch {
	case match.Rule != nil:
		response.Rule = match.Rule.String()
		response.Action = match.Rule.Action().Type()
	case match.Outbound != "":
		response.Rule = ruleTypeFinal
		response.Action = C.RuleActionTypeRoute
	}
	response.Outbound = match.Outbound
	response.Chain = match.Chain
	response.RuleSet = match.RuleSet
	response.RuleSets = match.RuleSets
	if len(response.Addresses) == 0 {
		response.Addresses = F.MapToString(match.Addresses)
	}
	for _, it := range match.NotEvaluated {
		response.NotEvaluated = append(response.NotEvaluated, &MatchRouteNotEvaluated{
			RuleIndex: int32(it.RuleIndex),
			Rule:      it.Rule.String(),
			Reason:    it.Reason,
		})
	}
}
