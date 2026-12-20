//go:build with_lx_command

package daemon

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/certificate"
	"github.com/sagernet/sing-box/common/dnstrack"
	"github.com/sagernet/sing-box/common/urltest"
	C "github.com/sagernet/sing-box/constant"
	dnsgroup "github.com/sagernet/sing-box/dns/transport/group"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/group"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/ntp"
	"github.com/sagernet/sing/service"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// SPEC 014 — libbox command-protocol extensions (CONSTITUTION §3.6). These handlers
// bridge two kernel capabilities that upstream only exposes through the (trimmed)
// Clash API: per-node delay testing and a route/DNS rule-table snapshot. They are a
// pure bridge — no new subsystem, no inbound/server logic. The build-tag twin
// started_service_command_lx_stub.go returns codes.Unimplemented when with_lx_command
// is absent, keeping tag-less builds behaviourally equivalent to upstream.

// URLTestOutbound measures the latency of a single node — an outbound OR an endpoint
// (WG/AWG/Tailscale) — with a caller-supplied URL and timeout, returning a synchronous
// {delay, error}. Unlike the group-level URLTest RPC it never type-asserts to
// adapter.OutboundGroup; an endpoint embeds adapter.Outbound (and thus N.Dialer), so it
// flows straight into urltest.URLTest without wrappers.
//
// Error model — Variant B (SPEC §3.2): every application-level outcome is reported in the
// response payload, never as a transport gRPC error, so the handler always returns
// (resp, nil). The source of truth for the client is the error field: delay is valid
// iff error == "". delay==0 && error=="" is success at 0 ms, NOT a failure (a fast
// local node must not read as a false fail).
func (s *StartedService) URLTestOutbound(ctx context.Context, request *URLTestOutboundRequest) (*URLTestOutboundResponse, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, os.ErrInvalid
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()

	tag := request.OutboundTag
	// Resolve in BOTH managers: outbound first, then endpoint. adapter.Endpoint embeds
	// adapter.Outbound, so either resolution yields an N.Dialer for urltest.URLTest.
	var detour N.Dialer
	if outbound, isLoaded := boxService.outboundManager.Outbound(tag); isLoaded {
		detour = outbound
	} else if endpoint, isLoaded := boxService.endpointManager.Get(tag); isLoaded {
		detour = endpoint
	} else {
		return &URLTestOutboundResponse{Error: "outbound or endpoint not found: " + tag}, nil
	}

	// Cancellation (SPEC 015 §3.6): the test is parented to the gRPC per-call ctx, NOT
	// boxService.ctx. gRPC cancels this ctx automatically when the client cancels the call
	// (or the conn drops), so a single in-flight test aborts at its dial/handshake without
	// touching other streams — the granular per-node cancel Clash had via r.Context().
	// Parenting to boxService.ctx (the old code) made the test outlive the call: client
	// cancel could not reach the dial, and the only lever was tearing down the whole conn.
	// timeout == 0 → bounded only by the call ctx (core default, no extra deadline);
	// > 0 → a bounded child context in milliseconds layered on top of the call ctx.
	// The values come from the core context (issue #96): the per-call ctx lacks the
	// certificate store and the NTP clock, and an HTTPS probe would ignore the
	// `certificate` section of the config.
	testCtx, cancel := probeContext(boxService.ctx, ctx)
	defer cancel()
	if request.Timeout > 0 {
		testCtx, cancel = context.WithTimeout(testCtx, time.Duration(request.Timeout)*time.Millisecond)
		defer cancel()
	}

	// SPEC 168, W1 — the measurement neither writes nor erases the URL test history:
	// its target and timeout are the caller's, and the history is what the urltest
	// groups judge a node alive by, with their own URL. The delay goes to the
	// response only.
	delay, err := urltest.URLTest(testCtx, request.Link, detour)
	if err != nil {
		return &URLTestOutboundResponse{Error: err.Error()}, nil
	}
	return &URLTestOutboundResponse{Delay: uint32(delay)}, nil
}

// probeContext carries the values of the core context (the certificate store, the NTP
// clock) and ends when either the core or the call ends.
func probeContext(core, call context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(core)
	stop := context.AfterFunc(call, cancel)
	return ctx, func() {
		stop()
		cancel()
	}
}

// Body limits for GetURLViaOutbound (SPEC 058). The clamp lives in the core, not the
// caller: a diagnostic probe must not be able to pull an unbounded response into the
// memory of a gomobile process.
const (
	getURLDefaultMaxBytes = 256 * 1024
	getURLMaxBytesCeiling = 1024 * 1024
)

// GetURLViaOutbound performs a diagnostic HTTP GET through a single node — an outbound OR
// an endpoint (WG/AWG/Tailscale) — and returns the response body (SPEC 058). It answers the
// class of question URLTestOutbound cannot: not "is this node alive" but "what does the
// world look like through it" — exit IP, geo, warp state (api.ip2location.io,
// 1.1.1.1/cdn-cgi/trace). Synchronous and unary; cancellation is by dropping the call.
//
// Deliberate differences from URLTestOutbound, its neighbour and donor:
//
//   - The urltest history is NOT touched. elapsedMs covers the whole exchange including
//     body read over a caller-chosen URL, so writing it into urlTestHistoryStorage would
//     corrupt the delay figures the UI shows for that node.
//   - A non-2xx status is a RESULT, not an error: a 403 from Cloudflare is exactly the
//     kind of answer this probe exists to surface. error is reserved for an exchange that
//     never happened (unknown tag, dial/TLS failure, timeout).
//
// GET only, by design (SPEC 058 §5): an arbitrary-method HTTP client reachable through
// every tunnel of the user is a much larger surface than diagnostics needs.
func (s *StartedService) GetURLViaOutbound(ctx context.Context, request *GetURLViaOutboundRequest) (*GetURLViaOutboundResponse, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, os.ErrInvalid
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()

	// Resolve in BOTH managers, exactly as URLTestOutbound does: adapter.Endpoint embeds
	// adapter.Outbound, so a WG/AWG node yields an N.Dialer just like a plain outbound.
	tag := request.OutboundTag
	var detour N.Dialer
	if outbound, isLoaded := boxService.outboundManager.Outbound(tag); isLoaded {
		detour = outbound
	} else if endpoint, isLoaded := boxService.endpointManager.Get(tag); isLoaded {
		detour = endpoint
	} else {
		return &GetURLViaOutboundResponse{Error: "outbound or endpoint not found: " + tag}, nil
	}

	// Same cancellation model as URLTestOutbound: parented to the per-call ctx so a client
	// dropping the call aborts the fetch at its dial, without touching other streams.
	fetchCtx := ctx
	if request.Timeout > 0 {
		var cancel context.CancelFunc
		fetchCtx, cancel = context.WithTimeout(ctx, time.Duration(request.Timeout)*time.Millisecond)
		defer cancel()
	}

	maxBytes := int64(request.MaxBytes)
	if maxBytes <= 0 {
		maxBytes = getURLDefaultMaxBytes
	} else if maxBytes > getURLMaxBytesCeiling {
		maxBytes = getURLMaxBytesCeiling
	}

	httpRequest, err := http.NewRequestWithContext(fetchCtx, http.MethodGet, request.Link, nil)
	if err != nil {
		return &GetURLViaOutboundResponse{Error: err.Error()}, nil
	}
	for _, header := range request.Headers {
		// Host is a dedicated field in net/http; setting it through Header is ignored.
		if http.CanonicalHeaderKey(header.Key) == "Host" {
			httpRequest.Host = header.Value
			continue
		}
		httpRequest.Header.Set(header.Key, header.Value)
	}

	// remoteAddr is captured from the connection actually established inside the tunnel —
	// this is where the target resolved to through THIS node, not the node's own exit IP
	// (that one is carried by the body). Not every conn has an address: a naive node
	// (cronet-go BidirectionalConn) returns nil from RemoteAddr(), and calling String()
	// on that nil interface took the whole process down (SPEC 099). Nil address = empty
	// field, the same state the response already has for a probe that never connected.
	//
	// The trace context is inherited by every redirect request, so remoteAddr always
	// holds the address of the latest hop's connection.
	var (
		remoteAccess sync.Mutex
		remoteAddr   string
	)
	httpRequest = httpRequest.WithContext(httptrace.WithClientTrace(httpRequest.Context(), &httptrace.ClientTrace{
		GotConn: func(info httptrace.GotConnInfo) {
			var address string
			if info.Conn != nil {
				if addr := info.Conn.RemoteAddr(); addr != nil {
					address = addr.String()
				}
			}
			remoteAccess.Lock()
			remoteAddr = address
			remoteAccess.Unlock()
		},
	}))
	currentRemoteAddr := func() string {
		remoteAccess.Lock()
		defer remoteAccess.Unlock()
		return remoteAddr
	}

	transport := &http.Transport{
		ForceAttemptHTTP2:   true,
		TLSHandshakeTimeout: C.TCPTimeout,
		DisableKeepAlives:   true, // a probe must not keep a socket (or a WG tunnel) alive afterwards
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return detour.DialContext(ctx, network, M.ParseSocksaddr(addr))
		},
	}
	// The roots and the clock of the core (issue #96): a root from the `certificate`
	// section is trusted here as it is by the traffic through the node. The core
	// registers its store whenever the section is set, and always on Android.
	if pool := adapter.RootPoolFromContext(boxService.ctx); pool != nil {
		transport.TLSClientConfig = &tls.Config{
			Time:    ntp.TimeFuncFromContext(boxService.ctx),
			RootCAs: pool,
		}
	} else if C.IsAndroid {
		// The system x509 pool is empty inside a mobile process, so HTTPS needs the same
		// certificate store libbox's own HTTP client uses — without it every https:// probe
		// would fail verification on Android regardless of the node.
		store, err := certificate.NewStore(boxService.ctx, logger.NOP(), option.CertificateOptions{})
		if err != nil {
			return &GetURLViaOutboundResponse{Error: E.Cause(err, "initialize certificate store").Error()}, nil
		}
		// Same pattern as libbox NewHTTPClient: the store fills its pool at
		// Initialize and releases it through the scope.
		storeScope := adapter.NewScope(boxService.ctx, log.NewNOPFactory().Logger())
		defer storeScope.Close()
		err = store.Start(adapter.StartStateInitialize, storeScope)
		if err != nil {
			return &GetURLViaOutboundResponse{Error: E.Cause(err, "initialize certificate store").Error()}, nil
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: store.Pool()}
	}
	defer transport.CloseIdleConnections()

	// Redirects are followed as before; each hop is recorded (SPEC 058 §2.4) from
	// the response that caused the next request. Its headers are budgeted later,
	// after the final response has taken its share.
	var (
		redirects  []*GetURLRedirect
		hopHeaders [][]*HttpHeaderPair
	)
	client := &http.Client{
		Transport: transport,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return E.New("stopped after 10 redirects")
			}
			hop := &GetURLRedirect{
				Link:       via[len(via)-1].URL.String(),
				RemoteAddr: currentRemoteAddr(),
			}
			var headers []*HttpHeaderPair
			if response := next.Response; response != nil {
				hop.HttpStatus = uint32(response.StatusCode)
				hop.Location = response.Header.Get("Location")
				headers = responseHeaderPairs(response.Header)
			}
			redirects = append(redirects, hop)
			hopHeaders = append(hopHeaders, headers)
			return nil
		},
	}

	started := time.Now()
	httpResponse, err := client.Do(httpRequest)
	if err != nil {
		return &GetURLViaOutboundResponse{Error: err.Error()}, nil
	}
	defer httpResponse.Body.Close()

	// Read one byte past the limit: that extra byte is what distinguishes "body ended
	// exactly at the limit" from "body was cut", so truncation is never silent.
	body, err := io.ReadAll(io.LimitReader(httpResponse.Body, maxBytes+1))
	if err != nil {
		return &GetURLViaOutboundResponse{Error: err.Error()}, nil
	}
	var truncated bool
	if int64(len(body)) > maxBytes {
		body = body[:maxBytes]
		truncated = true
	}

	// The final response takes the header budget first; hop headers get the rest.
	budget := newHeaderBudget()
	responseHeaders := budget.take(responseHeaderPairs(httpResponse.Header))
	for i, hop := range redirects {
		hop.ResponseHeaders = budget.take(hopHeaders[i])
	}

	return &GetURLViaOutboundResponse{
		HttpStatus:       uint32(httpResponse.StatusCode),
		Body:             body,
		Truncated:        truncated,
		ContentType:      httpResponse.Header.Get("Content-Type"),
		RemoteAddr:       currentRemoteAddr(),
		ElapsedMs:        uint32(time.Since(started).Milliseconds()),
		ResponseHeaders:  responseHeaders,
		HeadersTruncated: budget.truncated,
		Redirects:        redirects,
	}, nil
}

// GetRules returns a snapshot of the routing rule table — route rules and DNS rules,
// distinguished by isDNS. Rules are static for the lifetime of a config, so this is a
// unary snapshot (no stream). Route fields match the Clash /rules shape; DNS rules go
// further than Clash, which does not expose them at all.
//
// The router is read from instance.router — resolved from the service context by both
// constructors — and never through instance.instance.Router(): the attached-service path
// (services: [{type: "api"}]) leaves the *box.Box nil, so that call panicked instead of
// answering. A nil router degrades to Unavailable, the same discipline GetRunningConfig
// follows for its missing snapshot.
func (s *StartedService) GetRules(ctx context.Context, empty *emptypb.Empty) (*RuleList, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, os.ErrInvalid
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()

	router := boxService.router
	if router == nil {
		return nil, status.Error(codes.Unavailable, "router is not available for this service")
	}
	routeRules := router.Rules()
	routeHits := ruleHitsOf(router)
	var upload, download []int64
	if boxService.trafficManager != nil {
		upload, download = boxService.trafficManager.RuleTrafficLx(routeRules)
	}
	rules := make([]*Rule, 0, len(routeRules)+1)
	for i, rule := range routeRules {
		rules = append(rules, &Rule{
			Type:       rule.Type(),
			Payload:    rule.String(),
			Action:     rule.Action().String(),
			IsDNS:      false,
			Index:      int32(i),
			MatchCount: hitAt(routeHits, i),
			Upload:     bytesAt(upload, i),
			Download:   bytesAt(download, i),
		})
	}
	var finalOutbound string
	if boxService.outboundManager != nil {
		if outbound := boxService.outboundManager.Default(); outbound != nil {
			finalOutbound = outbound.Tag()
		}
	}
	rules = append(rules, &Rule{
		Type:       ruleTypeFinal,
		Payload:    finalOutbound,
		Action:     C.RuleActionTypeRoute,
		IsDNS:      false,
		Index:      int32(len(routeRules)),
		MatchCount: hitAt(routeHits, len(routeRules)),
		Upload:     bytesAt(upload, len(routeRules)),
		Download:   bytesAt(download, len(routeRules)),
	})
	if dnsRouter := service.FromContext[adapter.DNSRouter](boxService.ctx); dnsRouter != nil {
		dnsHits := ruleHitsOf(dnsRouter)
		dnsRules := dnsRouter.Rules()
		for i, rule := range dnsRules {
			rules = append(rules, &Rule{
				Type:       rule.Type(),
				Payload:    rule.String(),
				Action:     rule.Action().String(),
				IsDNS:      true,
				Index:      int32(i),
				MatchCount: hitAt(dnsHits, i),
			})
		}
		var finalServer string
		if transportManager := service.FromContext[adapter.DNSTransportManager](boxService.ctx); transportManager != nil {
			if transport := transportManager.Default(); transport != nil {
				finalServer = transport.Tag()
			}
		}
		rules = append(rules, &Rule{
			Type:       ruleTypeFinal,
			Payload:    finalServer,
			Action:     C.RuleActionTypeRoute,
			IsDNS:      true,
			Index:      int32(len(dnsRules)),
			MatchCount: hitAt(dnsHits, len(dnsRules)),
		})
	}
	return &RuleList{Rules: rules}, nil
}

// SPEC 167 — the per-rule match counters live on the concrete route and DNS
// routers (route/rule_hits_lx.go, dns/rule_hits_lx.go), not on the adapter
// interfaces, so they are reached by assertion; a router without them (a test
// double) reads as all zeros. The DNS rule objects are rebuilt on Start but keep
// the order of dns.rules, so the counter index and the rule index agree.
type ruleHitsReader interface {
	RuleHits() []uint64
}

func ruleHitsOf(router any) []uint64 {
	if reader, ok := router.(ruleHitsReader); ok {
		return reader.RuleHits()
	}
	return nil
}

// ruleTypeFinal marks the last entry of each list: the final outbound or DNS
// server, counted as one more rule after the others (SPEC 167 П7). Rules
// themselves are of type default or logical.
const ruleTypeFinal = "final"

func bytesAt(bytes []int64, index int) int64 {
	if index < len(bytes) {
		return bytes[index]
	}
	return 0
}

func hitAt(hits []uint64, index int) uint64 {
	if index < len(hits) {
		return hits[index]
	}
	return 0
}

// GetGroups returns a pull snapshot of the outbound groups — the same lean list
// SubscribeGroups emits as its first message (SPEC 168 §6.1). SPEC 015 §3.3: the CommandClient is
// push-only, so if the SubscribeGroups stream never opened (service not yet STARTED
// at subscribe time) or broke, the client had no cheap way to re-read group state and
// the main screen stayed empty (tunnel connected, groups=[]). This unary getter closes
// that gap without recreating the whole client / tearing down other streams. It reuses
// the existing s.readGroups() builder (single source, also fixes the len<2 drop) under
// the same RLock the stream uses. Errors via status.Error(FailedPrecondition) when not
// started (as GetOutbounds/GetPool do) — not the Variant-B payload model of URLTestOutbound.
func (s *StartedService) GetGroups(ctx context.Context, empty *emptypb.Empty) (*Groups, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, status.Error(codes.FailedPrecondition, "service is not started")
	}
	groups := s.readGroupListLx()
	s.serviceAccess.RUnlock()
	return groups, nil
}

// groupListItemsLx is the most items a group carries in the lean list.
const groupListItemsLx = 10

// readGroupListLx is the lean list of GetGroups and of every SubscribeGroups frame
// (SPEC 168 §6.1): readGroups, then per group the counts, no run state, settings or
// penalties, and at most groupListItemsLx items — selected first, then selected_udp
// when it differs, then the rest in config order. The caller holds serviceAccess.
func (s *StartedService) readGroupListLx() *Groups {
	groups := s.readGroups()
	for _, g := range groups.Group {
		s.fillGroupCountsLx(g)
		g.Tolerance, g.Hold, g.IntervalSeconds = 0, false, 0
		g.CheckRunning, g.CheckForced, g.CheckUrgent, g.LastCheckTime = false, false, false, 0
		g.Items = leanGroupItemsLx(g.Items, g.Selected, g.SelectedUdp)
		for _, item := range g.Items {
			item.Penalties = 0
		}
	}
	return groups
}

// fillGroupCountsLx sets items_total and, for a balancer, pool_size of group g.
func (s *StartedService) fillGroupCountsLx(g *Group) {
	g.ItemsTotal = int32(len(g.Items))
	if detour, loaded := s.instance.outboundManager.Outbound(g.Tag); loaded {
		if provider, isPool := detour.(poolProvider); isPool {
			g.PoolSize = int32(len(provider.Pool()))
		}
	}
}

// leanGroupItemsLx picks the items of the lean list: the item of selected, the item
// of selectedUDP when it is another node, then the rest in config order, at most
// groupListItemsLx. A tag that is not among the items is skipped.
func leanGroupItemsLx(items []*GroupItem, selected string, selectedUDP string) []*GroupItem {
	if selectedUDP == selected {
		selectedUDP = ""
	}
	lean := make([]*GroupItem, 0, min(len(items), groupListItemsLx))
	for _, tag := range []string{selected, selectedUDP} {
		if tag == "" {
			continue
		}
		for _, item := range items {
			if item.Tag == tag {
				lean = append(lean, item)
				break
			}
		}
	}
	for _, item := range items {
		if len(lean) == groupListItemsLx {
			break
		}
		if item.Tag == selected || (selectedUDP != "" && item.Tag == selectedUDP) {
			continue
		}
		lean = append(lean, item)
	}
	return lean
}

// GetGroup returns one group with the full status (SPEC 168 §6.1): every item in
// config order with its penalties, the state of the runs, the settings, items_total
// and pool_size. It picks the group from readGroups, the builder of the list.
func (s *StartedService) GetGroup(ctx context.Context, request *GetGroupRequest) (*Group, error) {
	if request.Tag == "" {
		return nil, status.Error(codes.InvalidArgument, "group tag is empty")
	}
	s.serviceAccess.RLock()
	defer s.serviceAccess.RUnlock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		return nil, status.Error(codes.FailedPrecondition, "service is not started")
	}
	for _, g := range s.readGroups().Group {
		if g.Tag == request.Tag {
			s.fillGroupCountsLx(g)
			return g, nil
		}
	}
	return nil, status.Error(codes.NotFound, "group not found: "+request.Tag)
}

// GetOutbounds returns a pull snapshot of the flat outbound/endpoint list — the same
// payload SubscribeOutbounds emits. Needed alongside GetGroups (SPEC 015 §3.4) because
// SubscribeGroups covers only in-group nodes, whereas standalone outbounds and any
// endpoints (WG/AWG/Tailscale) appear only here. No readOutbounds() helper exists —
// SubscribeOutbounds builds OutboundList inline — so the builder is duplicated here
// rather than refactoring the upstream started_service.go.
func (s *StartedService) GetOutbounds(ctx context.Context, empty *emptypb.Empty) (*OutboundList, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, status.Error(codes.FailedPrecondition, "service is not started")
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()

	historyStorage := boxService.urlTestHistoryStorage
	var list OutboundList
	appendItem := func(detour adapter.Outbound) {
		item := &GroupItem{Tag: detour.Tag(), Type: detour.Type()}
		if history := historyStorage.LoadURLTestHistory(group.RealTag(detour, N.NetworkTCP)); history != nil {
			item.UrlTestTime = history.Time.Unix()
			item.UrlTestDelay = int32(history.Delay)
		}
		// SPEC 097: a WG/AWG endpoint reports its build/sleep state — "not
		// built yet" is a state for the app to show, not a dead node.
		if reporter, isReporter := detour.(adapter.IdleStateReporter); isReporter {
			idleState := reporter.IdleState()
			item.EndpointState = idleState.State
			item.IdleSinceSeconds = int64(idleState.IdleSince / time.Second)
		}
		list.Outbounds = append(list.Outbounds, item)
	}
	for _, ob := range boxService.outboundManager.Outbounds() {
		appendItem(ob)
	}
	for _, ep := range boxService.endpointManager.Endpoints() {
		appendItem(ep) // adapter.Endpoint embeds adapter.Outbound
	}
	return &list, nil
}

// poolProvider is any outbound exposing a rotation pool (SPEC 019 v2). Every urltest
// group implements it — Pool() is an unconditional method on *group.URLTest — but a
// least_test group returns nil (no balancer), so a non-round_robin urltest and any
// non-urltest outbound both fall through to an empty PoolList, not an error.
type poolProvider interface {
	Pool() []group.PoolSlot
}

// poolHealProvider is the group-wide self-heal state of a round_robin group (SPEC 138);
// zero for least_test and failover.
type poolHealProvider interface {
	PoolHeal() group.PoolHeal
}

// GetPool returns the current round_robin rotation pool of a urltest group (SPEC 019 v2).
// delay is clamped 0->1 for live nodes inside Pool(), so 0 in the response unambiguously
// means dead/not-measured. A non-round_robin group (or unknown tag) returns empty slots.
func (s *StartedService) GetPool(ctx context.Context, request *GetPoolRequest) (*PoolList, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, status.Error(codes.FailedPrecondition, "service is not started")
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()

	var list PoolList
	detour, loaded := boxService.outboundManager.Outbound(request.GroupTag)
	if !loaded {
		return &list, nil // unknown tag → empty pool (not an error)
	}
	provider, ok := detour.(poolProvider)
	if !ok {
		return &list, nil // not a urltest group → empty pool
	}
	for _, slot := range provider.Pool() {
		list.Slots = append(list.Slots, &PoolSlot{
			Slot:              uint32(slot.Slot),
			Tag:               slot.Tag,
			Delay:             uint32(slot.Delay),
			Quarantined:       slot.Quarantined,
			Connections:       slot.Conns,
			ConfirmedFailures: slot.Fails,
		})
	}
	if healProvider, ok := detour.(poolHealProvider); ok {
		heal := healProvider.PoolHeal()
		list.ShiftedKeys = uint32(heal.ShiftedKeys)
		list.MarkedKeys = uint32(heal.MarkedKeys)
		list.Frozen = heal.Frozen
		list.FrozenSeconds = uint32((heal.FrozenFor + time.Second - 1) / time.Second)
	}
	return &list, nil
}

// dnsGroupStateProvider is the DNS-group transport's health snapshot hook (SPEC 035).
// Discovered by type-assertion over the transport manager's list — mirrors poolProvider:
// any transport not implementing it (every non-group type) is silently skipped.
type dnsGroupStateProvider interface {
	GroupState() dnsgroup.State
}

// GetDNSGroups returns a point-in-time record snapshot of every DNS group in the
// running config (SPEC 035 v3): mode, sticky target, and per-member records
// (clean, live errors with the age of the newest, live wins, last rtt). Groups
// are few and the UI draws them all, so there is no per-tag request. No groups
// (or no DNS transport manager) yields an empty list, not an error.
func (s *StartedService) GetDNSGroups(ctx context.Context, empty *emptypb.Empty) (*DnsGroupList, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, status.Error(codes.FailedPrecondition, "service is not started")
	}
	boxService := s.instance
	s.serviceAccess.RUnlock()

	var list DnsGroupList
	transportManager := service.FromContext[adapter.DNSTransportManager](boxService.ctx)
	if transportManager == nil {
		return &list, nil
	}
	for _, transport := range transportManager.Transports() {
		provider, isGroup := transport.(dnsGroupStateProvider)
		if !isGroup {
			continue
		}
		snapshot := provider.GroupState()
		groupProto := &DnsGroupState{
			Tag:     snapshot.Tag,
			Mode:    snapshot.Mode,
			Current: snapshot.Current,
		}
		for _, memberSnapshot := range snapshot.Members {
			memberProto := &DnsGroupMember{
				Tag:            memberSnapshot.Tag,
				ServerType:     memberSnapshot.ServerType,
				Clean:          memberSnapshot.Clean,
				LiveErrors:     uint32(memberSnapshot.LiveErrors),
				LastErrorAgeMs: -1,
				LiveWins:       uint32(memberSnapshot.LiveWins),
				Current:        memberSnapshot.Current,
				LastRttMs:      clampRttMs(memberSnapshot.LastRTT),
			}
			if memberSnapshot.HasError {
				memberProto.LastErrorAgeMs = memberSnapshot.LastErrorAge.Milliseconds()
			}
			groupProto.Members = append(groupProto.Members, memberProto)
		}
		list.Groups = append(list.Groups, groupProto)
	}
	return &list, nil
}

// GetRunningConfig returns the canonical serialization of the options the running box
// was actually built from (SPEC 037) — the post-override struct captured once in
// newInstance, NOT the profile text the client sent: tun AutoRedirect/packages and the
// injected OOM-killer service are included, field order / omitempty / [] -> null follow
// the re-marshal. This is the single source of truth for "what is running" — the client
// derives per-node JSON ("View details" / "Copy JSON") by extracting the tag from this
// document instead of a per-tag RPC. Unavailable (not FailedPrecondition) distinguishes
// "started but no snapshot" — the attached-service path (service/api) never captures one.
func (s *StartedService) GetRunningConfig(ctx context.Context, empty *emptypb.Empty) (*RunningConfig, error) {
	s.serviceAccess.RLock()
	if s.serviceStatus.Status != ServiceStatus_STARTED {
		s.serviceAccess.RUnlock()
		return nil, status.Error(codes.FailedPrecondition, "service is not started")
	}
	content := s.instance.runningConfig
	s.serviceAccess.RUnlock()
	if content == "" {
		return nil, status.Error(codes.Unavailable, "running config was not captured for this service")
	}
	return &RunningConfig{Content: content}, nil
}

// clampRttMs converts a measured rtt to ms, clamping sub-millisecond
// measurements to 1 so that 0 unambiguously means "never measured"
// (precedent: GetPool clamps live-node delay 0->1).
func clampRttMs(rtt time.Duration) uint32 {
	if rtt <= 0 {
		return 0
	}
	if ms := rtt.Milliseconds(); ms > 0 {
		return uint32(ms)
	}
	return 1
}

// SubscribeDNSQueries streams structured, process-attributed DNS resolutions (SPEC 018).
// Unlike SubscribeConnections it is event-driven, not ticked: each resolution in the core
// emits one QueryEvent (dns/client_log.go), forwarded here as it arrives. The dnstrack
// manager lives in the box service context, registered only when observability is on; a
// missing manager means DNS tracking is unavailable (mirrors the connections guard).
func (s *StartedService) SubscribeDNSQueries(request *SubscribeDNSQueriesRequest, server grpc.ServerStreamingServer[DnsQueryEvent]) error {
	if err := s.waitForStarted(server.Context()); err != nil {
		return err
	}
	s.serviceAccess.RLock()
	boxService := s.instance
	s.serviceAccess.RUnlock()

	// PtrFromContext (not FromContext[*T]): the manager is registered via MustRegisterPtr
	// in box.go, which keys on *dnstrack.Manager. FromContext[*dnstrack.Manager] would key
	// on **dnstrack.Manager and never find it — that was the §180 Unimplemented bug. This
	// mirrors how trafficManager is resolved (daemon/instance.go PtrFromContext).
	manager := service.PtrFromContext[dnstrack.Manager](boxService.ctx)
	if manager == nil {
		return status.Error(codes.Unimplemented, "DNS query tracking not available")
	}

	subscription, done, err := manager.SubscribeEvents()
	if err != nil {
		return err
	}
	defer manager.UnSubscribeEvents(subscription)

	includeAnswers := request.GetIncludeAnswers()
	for {
		select {
		case <-s.ctx.Done():
			return s.ctx.Err()
		case <-server.Context().Done():
			return server.Context().Err()
		case <-done:
			return nil
		case event := <-subscription:
			if err := server.Send(dnsQueryEventToProto(event, includeAnswers, boxService.outboundManager)); err != nil {
				return err
			}
		}
	}
}

// dnsQueryEventToProto maps a core dnstrack event to the wire message, reusing the shared
// ProcessInfo shape. answers are dropped unless the subscriber asked for them — the core
// always captures them (cheap, the message is already parsed), the per-subscriber filter
// lives here so one emit serves every subscriber. SPEC 018.
func dnsQueryEventToProto(event dnstrack.QueryEvent, includeAnswers bool, outboundManager adapter.OutboundManager) *DnsQueryEvent {
	proto := &DnsQueryEvent{
		Domain:        event.Domain,
		QueryType:     uint32(event.QueryType),
		Rcode:         event.Rcode,
		Ttl:           event.TTL,
		Source:        string(event.Source),
		Failed:        event.Failed,
		Error:         event.Error,
		DnsServer:     event.DNSServer,
		DnsServerType: event.DNSServerType,
		Outbound:      resolveOutboundChain(event.Outbound, outboundManager),
		DnsGroupPath:  event.GroupPath,
		Fanned:        event.Fanned,
		Survival:      event.Survival,
	}
	for _, attempt := range event.Attempts { // SPEC 035 — probe trace, vocabulary passed through verbatim
		proto.Attempts = append(proto.Attempts, &DnsGroupAttempt{
			Server:     attempt.Server,
			ServerType: attempt.ServerType,
			Outcome:    attempt.Outcome,
			RttMs:      attempt.RTTMs,
		})
	}
	if event.ProcessInfo != nil {
		proto.ProcessInfo = &ProcessInfo{
			ProcessId:    event.ProcessInfo.ProcessID,
			UserId:       event.ProcessInfo.UserId,
			UserName:     event.ProcessInfo.UserName,
			ProcessPath:  firstOrEmpty(event.ProcessInfo.ProcessPaths),
			PackageNames: event.ProcessInfo.PackageNames,
		}
	}
	if includeAnswers && len(event.Answers) > 0 {
		proto.Answers = make([]*DnsAnswer, 0, len(event.Answers))
		for _, answer := range event.Answers {
			proto.Answers = append(proto.Answers, &DnsAnswer{
				Name:  answer.Name,
				Type:  uint32(answer.Type),
				Rdata: answer.RData,
				Ttl:   answer.TTL,
			})
		}
	}
	return proto
}

// resolveOutboundChain expands the DNS server's static detour tag to the live channel:
// if the tag is a selector/urltest group, append its active Now() node so the client sees
// the real outbound, not just the group name (consistent with Connection.Detour, SPEC 017).
// Done here, server-side, only for subscribers — never on the DNS hot path. Empty in →
// empty out (cached/optimistic, where the query never left).
func resolveOutboundChain(tags []string, outboundManager adapter.OutboundManager) []string {
	if len(tags) == 0 {
		return nil
	}
	chain := make([]string, 0, len(tags)+1)
	for _, tag := range tags {
		chain = append(chain, tag)
		detour, loaded := outboundManager.Outbound(tag)
		if !loaded {
			continue
		}
		if group, isGroup := detour.(adapter.OutboundGroup); isGroup {
			if now := adapter.GroupNow(group); now != "" {
				chain = append(chain, now)
			}
		}
	}
	return chain
}

// firstOrEmpty returns the first element or "" — the 1.15 ConnectionOwner
// carries ProcessPaths as a list, the lx command protocol a single path.
func firstOrEmpty(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}
