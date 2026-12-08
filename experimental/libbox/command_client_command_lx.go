package libbox

import (
	"context"

	"github.com/sagernet/sing-box/daemon"
	E "github.com/sagernet/sing/common/exceptions"

	"google.golang.org/protobuf/types/known/emptypb"
)

// DnsQuery is the libbox view of one DNS resolution (SPEC 018). Failed marks
// timeout/SERVFAIL/rejected; Rcode is -1 when there was no response. Answers is the full
// response (CNAME hops + A/AAAA) in order, present only when SubscribeDNSQueries was asked
// to include it. ProcessInfo carries the same app attribution as a Connection.
type DnsQuery struct {
	Domain        string
	QueryType     int32
	Rcode         int32
	TTL           int32
	Source        string
	Failed        bool
	Error         string
	DNSServer     string // which DNS server (transport) resolved this (SPEC 018); for a group — the answering member (SPEC 035)
	DNSServerType string // udp / tls / https / quic
	Fanned        bool   // the query involved a group fan-out: rescue / election / parallel (SPEC 035)
	Survival      bool   // answered via the least dirty server — no clean members (SPEC 035)
	ProcessInfo   *ProcessInfo
	answers       []*DnsAnswer
	outbound      []string
	groupPath     []string
	attempts      []*DnsGroupAttempt
}

// Answers returns the resolution's resource records (CNAME chain + final addresses) in
// wire order. Empty unless includeAnswers was set on the subscription.
func (q *DnsQuery) Answers() DnsAnswerIterator {
	return newIterator(q.answers)
}

// Outbound returns the channel the query went out through: the DNS server's detour, with a
// selector expanded to its live node. Empty on cached/optimistic (the query never left).
func (q *DnsQuery) Outbound() StringIterator {
	return newIterator(q.outbound)
}

// GroupPath returns the DNS-group nesting the query went through, inside-out (SPEC 035).
// Empty = the query did not go through a group (or was served from the group's cache).
func (q *DnsQuery) GroupPath() StringIterator {
	return newIterator(q.groupPath)
}

// Attempts returns the probe chronology of the query through its group(s), snapshotted at
// answer time — race stragglers that resolved later are absent by design; the completed
// picture is GetDNSGroups. Empty for non-group queries and cache hits. SPEC 035.
func (q *DnsQuery) Attempts() DnsGroupAttemptIterator {
	return newIterator(q.attempts)
}

// DnsGroupAttempt is one resolved member probe of a DNS group (SPEC 035). Outcome is one
// of: "answered" (valid response, NXDOMAIN/empty included), "timeout", "network_error",
// "servfail". RTTMs is the probe duration in milliseconds.
type DnsGroupAttempt struct {
	Server     string
	ServerType string
	Outcome    string
	RTTMs      int32
}

type DnsGroupAttemptIterator interface {
	Next() *DnsGroupAttempt
	HasNext() bool
}

// DnsAnswer is one resource record. Type is dns.Type; RData is the textual record (CNAME
// target or IP). Kept distinct from the final IP so a client can rebuild the CNAME chain.
type DnsAnswer struct {
	Name  string
	Type  int32
	RData string
	TTL   int32
}

type DnsAnswerIterator interface {
	Next() *DnsAnswer
	HasNext() bool
}

// handleDNSStream multiplexes the SPEC 018 DNS-query stream into the CommandClient exactly
// like handleConnectionsStream: it runs on the shared c.ctx (which Connect() recreates on
// reconnect), so the DNS stream auto-recovers with every other profiler stream and dies with
// the client — no standalone subscription, no per-stream Close(), no bespoke reconnect. A
// recv error routes through Disconnected() (the common path that drives the client's
// reconnect), not a DNS-specific OnError. includeAnswers comes from options, like
// StatusInterval. Dispatched from dispatchCommands on CommandDNS.
func (c *CommandClient) handleDNSStream(client daemon.StartedServiceClient, ctx context.Context) {
	stream, err := client.SubscribeDNSQueries(ctx, &daemon.SubscribeDNSQueriesRequest{
		IncludeAnswers: c.options.DNSIncludeAnswers,
	})
	if err != nil {
		c.handler.Disconnected(E.Cause(err, "subscribe dns queries").Error())
		return
	}

	for {
		event, err := stream.Recv()
		if err != nil {
			c.handler.Disconnected(E.Cause(err, "dns query stream recv").Error())
			return
		}
		c.handler.WriteDNSQuery(dnsQueryFromGRPC(event))
	}
}

func dnsQueryFromGRPC(event *daemon.DnsQueryEvent) *DnsQuery {
	query := &DnsQuery{
		Domain:        event.Domain,
		QueryType:     int32(event.QueryType),
		Rcode:         event.Rcode,
		TTL:           int32(event.Ttl),
		Source:        event.Source,
		Failed:        event.Failed,
		Error:         event.Error,
		DNSServer:     event.DnsServer,
		DNSServerType: event.DnsServerType,
		Fanned:        event.Fanned,
		Survival:      event.Survival,
		outbound:      event.Outbound,
		groupPath:     event.DnsGroupPath,
	}
	for _, attempt := range event.Attempts {
		query.attempts = append(query.attempts, &DnsGroupAttempt{
			Server:     attempt.Server,
			ServerType: attempt.ServerType,
			Outcome:    attempt.Outcome,
			RTTMs:      int32(attempt.RttMs),
		})
	}
	if event.ProcessInfo != nil {
		query.ProcessInfo = &ProcessInfo{
			ProcessID:    int64(event.ProcessInfo.ProcessId),
			UserID:       event.ProcessInfo.UserId,
			UserName:     event.ProcessInfo.UserName,
			ProcessPath:  event.ProcessInfo.ProcessPath,
			packageNames: event.ProcessInfo.PackageNames,
		}
	}
	for _, answer := range event.Answers {
		query.answers = append(query.answers, &DnsAnswer{
			Name:  answer.Name,
			Type:  int32(answer.Type),
			RData: answer.Rdata,
			TTL:   int32(answer.Ttl),
		})
	}
	return query
}

// SPEC 014 — client side of the libbox command-protocol extensions (CONSTITUTION §3.6).
// The generated gRPC stubs (client.URLTestOutbound / client.GetRules) always exist after
// proto regeneration, so this wrapper is not behind a build-tag: the method is present in
// every libbox.aar and LxBox can call it. Behaviour is decided by the core build — a core
// without with_lx_command answers codes.Unimplemented (see started_service_command_lx_stub.go).

// URLTestOutboundResult carries the synchronous outcome of a single-node delay test.
// The error model is Variant B (SPEC §3.2): the application-level result lives in this
// struct, never in the returned Go error (which is reserved for transport failures).
// Source of truth is Error: Delay is valid iff Error == "". Delay == 0 with Error == ""
// is a successful 0 ms test, NOT a failure — a fast local node must not read as a fail.
type URLTestOutboundResult struct {
	Delay int32
	Error string
}

// URLTestOutbound measures the latency of a single node — an outbound OR an endpoint
// (WG/AWG/Tailscale) — over a caller-supplied link with a timeout in milliseconds (0 =
// core default, no explicit deadline). It mirrors the Clash /proxies/{name}/delay
// semantics that the trimmed Clash API used to provide. Mass-pinging N nodes is the
// caller's job (a worker pool in LxBox); the core measures one node synchronously and
// stateless. Cancellation (SPEC 015 §3.6): the core handler parents the test to the gRPC
// call ctx, so dropping the call aborts that in-flight test at its dial. The gomobile
// binding exposes no per-call cancel and this CommandClient shares one c.ctx across all
// calls, so mass-cancel is done by running the ping pool on a SEPARATE CommandClient
// instance and calling Disconnect() on it — its c.cancel()+conn.Close() reach the test
// ctx without touching other streams. No server-side batch RPC exists yet (deferred, see
// SPEC 015 §5). Detail: CLIENT_FEEDBACK_urltest_cancel_binding.md.
func (c *CommandClient) URLTestOutbound(outboundTag string, link string, timeout int32) (*URLTestOutboundResult, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*URLTestOutboundResult, error) {
		response, err := client.URLTestOutbound(ctx, &daemon.URLTestOutboundRequest{
			OutboundTag: outboundTag,
			Link:        link,
			Timeout:     uint32(timeout),
		})
		if err != nil {
			return nil, E.Cause(err, "url test outbound")
		}
		return &URLTestOutboundResult{
			Delay: int32(response.Delay),
			Error: response.Error,
		}, nil
	})
}

// GetRules returns a snapshot of the routing rule table — route rules and DNS rules,
// split by IsDNS. Route fields match the Clash /rules shape; DNS rules go beyond Clash,
// which never exposed them. The result is an iterator for gomobile binding parity with
// the other libbox list accessors.
func (c *CommandClient) GetRules() (RuleIterator, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (RuleIterator, error) {
		ruleList, err := client.GetRules(ctx, &emptypb.Empty{})
		if err != nil {
			return nil, E.Cause(err, "get rules")
		}
		rules := make([]*Rule, 0, len(ruleList.Rules))
		for _, rule := range ruleList.Rules {
			rules = append(rules, &Rule{
				Type:    rule.Type,
				Payload: rule.Payload,
				Action:  rule.Action,
				IsDNS:   rule.IsDNS,
				Index:   rule.Index,
				// gomobile has no unsigned types; a count past 2^63 is not reachable.
				MatchCount: int64(rule.MatchCount),
				Upload:     rule.Upload,
				Download:   rule.Download,
			})
		}
		return newIterator(rules), nil
	})
}

// GetGroups returns a pull snapshot of the outbound groups — the same data the
// CommandGroup subscription pushes, but fetched synchronously on demand. SPEC 015 §3.3:
// the subscription only delivers an initial snapshot if its stream opened; a lost or
// never-opened stream left the client unable to re-read group state (empty main screen).
// This getter closes that gap without recreating the client. Reuses the same gRPC→libbox
// conversion as the subscription, so the returned iterator is identical in shape.
func (c *CommandClient) GetGroups() (OutboundGroupIterator, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (OutboundGroupIterator, error) {
		groups, err := client.GetGroups(ctx, &emptypb.Empty{})
		if err != nil {
			return nil, E.Cause(err, "get groups")
		}
		return outboundGroupIteratorFromGRPC(groups), nil
	})
}

// GetGroup returns one group with the full status (SPEC 168 §6.1): every member with
// its penalties, the state of the runs and the settings. GetGroups and the CommandGroup
// subscription carry the lean list. Reuses the gRPC→libbox conversion of GetGroups and
// returns the group object, not a string (see RunningConfig).
func (c *CommandClient) GetGroup(tag string) (*OutboundGroup, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*OutboundGroup, error) {
		g, err := client.GetGroup(ctx, &daemon.GetGroupRequest{Tag: tag})
		if err != nil {
			return nil, E.Cause(err, "get group")
		}
		return outboundGroupIteratorFromGRPC(&daemon.Groups{Group: []*daemon.Group{g}}).Next(), nil
	})
}

// GetOutbounds returns a pull snapshot of the flat outbound/endpoint list — the same
// data SubscribeOutbounds pushes. Needed alongside GetGroups because standalone outbounds
// and endpoints (WG/AWG/Tailscale) appear only in this flat list, not in CommandGroup.
func (c *CommandClient) GetOutbounds() (OutboundGroupItemIterator, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (OutboundGroupItemIterator, error) {
		list, err := client.GetOutbounds(ctx, &emptypb.Empty{})
		if err != nil {
			return nil, E.Cause(err, "get outbounds")
		}
		return outboundGroupItemListFromGRPC(list), nil
	})
}

// RunningConfig wraps the running-config document for gomobile. The wrapper is not
// cosmetic: a method returning a bare string binds to a cgo frame whose result slot is an
// nstring (a struct carrying a pointer), and cgo marks that frame __packed__, so the C
// local is only 4-byte aligned on arm64 while the Go side writes the pointer-bearing slot
// through a write barrier that requires 8. That combination kills the process in
// bulkBarrierPreWrite. Returning a Go object (a refnum across the bridge) keeps the frame
// pointer-free — the same shape Rule/PoolSlot already use.
type RunningConfig struct {
	content string
}

// Content returns the canonical JSON document.
func (c *RunningConfig) Content() string {
	return c.content
}

// GetRunningConfig returns the canonical JSON of the config the running box was actually
// built from (SPEC 037): the post-override options snapshot captured at service start.
// This is the source of truth for "what is running" — after a profile edit without
// restart, the client compares/extracts against THIS, not its own profile text. The
// document is a re-marshal (field order, omitempty, [] -> null normalization), so any
// diff against the stored profile must be semantic, not textual. Per-node JSON ("View
// details" / "Copy JSON") is derived client-side by extracting the tag from this
// document — there is deliberately no per-tag RPC.
func (c *CommandClient) GetRunningConfig() (*RunningConfig, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*RunningConfig, error) {
		response, err := client.GetRunningConfig(ctx, &emptypb.Empty{})
		if err != nil {
			return nil, E.Cause(err, "get running config")
		}
		return &RunningConfig{content: response.Content}, nil
	})
}

// HTTPHeaders builds the optional request headers for GetURLViaOutbound. It exists
// because gomobile binds neither maps nor slices of pairs: the bridge carries only
// objects and []byte. A nil *HTTPHeaders is a legal argument meaning "no headers" —
// that is how an optional parameter is expressed across a binding that has neither
// overloads nor variadics.
type HTTPHeaders struct {
	pairs []*daemon.HttpHeaderPair
}

func NewHTTPHeaders() *HTTPHeaders {
	return new(HTTPHeaders)
}

// Add appends one header. Repeated keys are sent as given — no deduplication.
// A "Host" key is honoured by the core, which moves it to the request's Host field.
func (h *HTTPHeaders) Add(key string, value string) {
	h.pairs = append(h.pairs, &daemon.HttpHeaderPair{Key: key, Value: value})
}

// GetURLResult carries the outcome of a diagnostic fetch through one node (SPEC 058).
// Like RunningConfig this is an object rather than a bare string return: a gomobile
// method returning a string writes a pointer-bearing slot into a __packed__ cgo frame
// and kills the process on android/arm64 (SPEC 038).
//
// Status is the HTTP status of the final response — a non-2xx is a RESULT, not a
// failure: 403 or 500 is exactly the kind of answer this probe exists to surface.
// A failed exchange (unknown tag, dial error, timeout) arrives as a Go error instead,
// and never as a GetURLResult.
type GetURLResult struct {
	status           int32
	content          string
	truncated        bool
	contentType      string
	remoteAddr       string
	elapsedMs        int32
	headers          []*HTTPHeader
	headersTruncated bool
	redirects        []*GetURLRedirect
}

// HTTPHeader is one response header (SPEC 058 §2.4). Names come in Go's canonical
// form ("Cf-Ray"); compare them case-insensitively.
type HTTPHeader struct {
	key   string
	value string
}

func (h *HTTPHeader) Key() string   { return h.key }
func (h *HTTPHeader) Value() string { return h.value }

// HTTPHeaderIterator walks response headers: names sorted, repeated values of one
// name (Set-Cookie) as separate entries in arrival order. The arrival order of
// different names is not preserved.
type HTTPHeaderIterator interface {
	Len() int32
	HasNext() bool
	Next() *HTTPHeader
}

// GetURLRedirect is one redirect followed on the way to the final response.
type GetURLRedirect struct {
	link       string
	status     int32
	location   string
	remoteAddr string
	headers    []*HTTPHeader
}

// Link returns the URL requested at this hop.
func (r *GetURLRedirect) Link() string { return r.link }

// Status returns the 3xx status of this hop.
func (r *GetURLRedirect) Status() int32 { return r.status }

// Location returns where this hop sent the request next.
func (r *GetURLRedirect) Location() string { return r.location }

// RemoteAddr returns the address of this hop's connection, as GetURLResult.RemoteAddr.
func (r *GetURLRedirect) RemoteAddr() string { return r.remoteAddr }

// Headers returns this hop's response headers. Hop headers are dropped first
// when the shared 16 KiB budget runs out; status and Location always stay.
func (r *GetURLRedirect) Headers() HTTPHeaderIterator { return newIterator(r.headers) }

type GetURLRedirectIterator interface {
	Len() int32
	HasNext() bool
	Next() *GetURLRedirect
}

func getURLResultFromGRPC(response *daemon.GetURLViaOutboundResponse) *GetURLResult {
	var redirects []*GetURLRedirect
	for _, hop := range response.Redirects {
		redirects = append(redirects, &GetURLRedirect{
			link:       hop.GetLink(),
			status:     int32(hop.GetHttpStatus()),
			location:   hop.GetLocation(),
			remoteAddr: hop.GetRemoteAddr(),
			headers:    httpHeadersFromGRPC(hop.GetResponseHeaders()),
		})
	}
	return &GetURLResult{
		status:      int32(response.HttpStatus),
		content:     string(response.Body),
		truncated:   response.Truncated,
		contentType: response.ContentType,
		remoteAddr:  response.RemoteAddr,
		elapsedMs:   int32(response.ElapsedMs),

		headers:          httpHeadersFromGRPC(response.ResponseHeaders),
		headersTruncated: response.HeadersTruncated,
		redirects:        redirects,
	}
}

func httpHeadersFromGRPC(pairs []*daemon.HttpHeaderPair) []*HTTPHeader {
	if len(pairs) == 0 {
		return nil
	}
	headers := make([]*HTTPHeader, 0, len(pairs))
	for _, pair := range pairs {
		headers = append(headers, &HTTPHeader{key: pair.GetKey(), value: pair.GetValue()})
	}
	return headers
}

// Status returns the HTTP status code of the final response (after redirects).
func (r *GetURLResult) Status() int32 {
	return r.status
}

// Content returns the response body, clamped to the requested limit. The probe targets
// textual diagnostic endpoints; a binary body survives this conversion only lossily.
func (r *GetURLResult) Content() string {
	return r.content
}

// Truncated reports whether the body was longer than the limit and got cut.
func (r *GetURLResult) Truncated() bool {
	return r.truncated
}

// ContentType returns the response Content-Type as sent by the server.
func (r *GetURLResult) ContentType() string {
	return r.contentType
}

// RemoteAddr returns the address the connection actually reached from inside the tunnel —
// where the target resolved to through THIS node. It is not the node's exit IP; that one
// is carried by the body (e.g. the ip= line of cdn-cgi/trace).
func (r *GetURLResult) RemoteAddr() string {
	return r.remoteAddr
}

// ElapsedMs returns the duration of the whole exchange including the body read. It is
// not a latency measurement and is deliberately absent from the node's urltest history.
func (r *GetURLResult) ElapsedMs() int32 {
	return r.elapsedMs
}

// Headers returns the headers of the final response (SPEC 058 §2.4).
func (r *GetURLResult) Headers() HTTPHeaderIterator {
	return newIterator(r.headers)
}

// HeadersTruncated reports that whole headers were dropped by the 16 KiB budget,
// shared by the final response and the redirect hops.
func (r *GetURLResult) HeadersTruncated() bool {
	return r.headersTruncated
}

// Redirects returns the redirects followed before the final response, in order.
func (r *GetURLResult) Redirects() GetURLRedirectIterator {
	return newIterator(r.redirects)
}

// GetURLViaOutbound performs a diagnostic HTTP GET through a single node — an outbound OR
// an endpoint (WG/AWG/Tailscale) — and returns the response body (SPEC 058). This answers
// the class of question URLTestOutbound cannot: not "is this node alive" but "what does
// the world look like through it" — exit IP, geo, warp state (1.1.1.1/cdn-cgi/trace,
// api.ip2location.io). The node is addressed by tag, so probing does not disturb the
// active selector: no switching a live group just to inspect one of its members.
//
// timeout is in milliseconds (0 = bounded only by the call). maxBytes clamps the body
// (0 = 256 KiB default; the core caps it at 1 MiB regardless). headers may be nil.
//
// The body is returned raw — parsing the format of an external service is the caller's
// job, so a change on Cloudflare's or ip2location's side never becomes a core bug.
//
// This is a per-node probe, NOT an answer to "where am I coming from right now": the
// live route (rules, sniffing, group selection) is only exercised by an ordinary request
// from the device with the tunnel up. It also sends real traffic through the node and
// wakes sleeping WG endpoints, so it belongs behind an explicit user action, never behind
// a background sweep of the node list.
func (c *CommandClient) GetURLViaOutbound(outboundTag string, link string, timeout int32, maxBytes int32, headers *HTTPHeaders) (*GetURLResult, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*GetURLResult, error) {
		request := &daemon.GetURLViaOutboundRequest{
			OutboundTag: outboundTag,
			Link:        link,
			Timeout:     uint32(timeout),
			MaxBytes:    uint32(maxBytes),
		}
		if headers != nil {
			request.Headers = headers.pairs
		}
		response, err := client.GetURLViaOutbound(ctx, request)
		if err != nil {
			return nil, E.Cause(err, "get url via outbound")
		}
		// Variant B: the application-level failure lives in the payload; surface it as a
		// Go error here so the caller has one thing to check, mirroring URLTestOutbound.
		if response.Error != "" {
			return nil, E.New(response.Error)
		}
		return getURLResultFromGRPC(response), nil
	})
}

// Rule is the libbox view of one routing rule. Type/Payload/Action mirror the Clash
// /rules JSON; IsDNS distinguishes route rules (false) from DNS rules (true).
type Rule struct {
	Type    string
	Payload string
	Action  string
	IsDNS   bool
	// SPEC 167 — position of the rule in route.rules (IsDNS false) or dns.rules
	// (IsDNS true) of the running config, and its matches since the core started.
	// Zero counts are listed too: they are how the app finds rules that never fire.
	// The last entry of each list is its final: Type "final", Index = number of
	// rules, Payload = the final outbound or DNS server.
	Index      int32
	MatchCount int64
	// SPEC 167 — bytes of the connections the rule chose the route for, closed and
	// open: Upload from the client, Download to it. Zero for DNS entries.
	Upload   int64
	Download int64
}

// RuleIterator binds the rule snapshot for gomobile (no slice support across the bridge).
type RuleIterator interface {
	Next() *Rule
	HasNext() bool
}

// PoolSlot is the libbox view of one round_robin rotation-pool slot (SPEC 019 v2). Slot is
// the fixed slot index; Tag is the node currently in it; Delay is its last test result in
// ms (0 = dead/not-measured — a live node is clamped to >= 1 server-side).
// Quarantined, Connections and ConfirmedFailures are the self-heal state of the node
// (SPEC 138): taken out of rotation until the next scheduled run, manual run or network
// change; the slot counters since the node took the slot (both halved at 256
// connections). All zero outside round_robin and from a core without them.
type PoolSlot struct {
	Slot              int32
	Tag               string
	Delay             int32
	Quarantined       bool
	Connections       int32
	ConfirmedFailures int32
}

// PoolSlotIterator binds the pool snapshot for gomobile.
type PoolSlotIterator interface {
	Next() *PoolSlot
	HasNext() bool
}

// PoolState is the libbox view of a round_robin pool with the group-wide self-heal
// state (SPEC 138). ShiftedKeys: keys moved off their own slot; MarkedKeys: keys marked as
// an address problem; Frozen: the self-heal does nothing for now, FrozenSeconds is what is
// left of it (0 while it lasts only for the full run after a network change).
type PoolState struct {
	ShiftedKeys   int32
	MarkedKeys    int32
	Frozen        bool
	FrozenSeconds int32
	slots         []*PoolSlot
}

// Slots returns the slot snapshot in slot order.
func (s *PoolState) Slots() PoolSlotIterator {
	return newIterator(s.slots)
}

// GetPool returns the current round_robin rotation pool of a urltest group (SPEC 019 v2).
// A non-round_robin group (selector/least_test) or unknown tag yields an empty iterator —
// "no pool", not an error. Lets the UI show which N nodes are actually in rotation, with
// their delays, instead of the full 1000-node config list.
func (c *CommandClient) GetPool(groupTag string) (PoolSlotIterator, error) {
	state, err := c.GetPoolState(groupTag)
	if err != nil {
		return nil, err
	}
	return state.Slots(), nil
}

// GetPoolState is GetPool with the group-wide self-heal state (SPEC 138), from the same
// GetPool call. A non-round_robin group or unknown tag yields no slots and zero state.
func (c *CommandClient) GetPoolState(groupTag string) (*PoolState, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (*PoolState, error) {
		list, err := client.GetPool(ctx, &daemon.GetPoolRequest{GroupTag: groupTag})
		if err != nil {
			return nil, E.Cause(err, "get pool")
		}
		state := &PoolState{
			ShiftedKeys:   int32(list.ShiftedKeys),
			MarkedKeys:    int32(list.MarkedKeys),
			Frozen:        list.Frozen,
			FrozenSeconds: int32(list.FrozenSeconds),
			slots:         make([]*PoolSlot, 0, len(list.Slots)),
		}
		for _, slot := range list.Slots {
			state.slots = append(state.slots, &PoolSlot{
				Slot:              int32(slot.Slot),
				Tag:               slot.Tag,
				Delay:             int32(slot.Delay),
				Quarantined:       slot.Quarantined,
				Connections:       int32(slot.Connections),
				ConfirmedFailures: int32(slot.ConfirmedFailures),
			})
		}
		return state, nil
	})
}

// DnsGroupMember is the libbox view of one DNS-group member's records
// (SPEC 035 v3). Clean = zero live errors; LastErrorAgeMs is the age of the
// newest live error (-1 = none); LiveWins are live win records (fastest);
// Current marks the group's sticky target; LastRTTMs is the last successful
// probe (0 = never measured).
type DnsGroupMember struct {
	Tag            string
	ServerType     string
	Clean          bool
	LiveErrors     int32
	LastErrorAgeMs int64
	LiveWins       int32
	Current        bool
	LastRTTMs      int32
}

type DnsGroupMemberIterator interface {
	Next() *DnsGroupMember
	HasNext() bool
}

// DnsGroup is the libbox view of one DNS group's state (SPEC 035 v3).
// Current is the sticky target ("" = not chosen yet / parallel — a valid
// state, not an error).
type DnsGroup struct {
	Tag     string
	Mode    string // "stable" | "fastest" | "parallel"
	Current string
	members []*DnsGroupMember
}

// Members returns the per-member record snapshot in config order.
func (g *DnsGroup) Members() DnsGroupMemberIterator {
	return newIterator(g.members)
}

type DnsGroupIterator interface {
	Next() *DnsGroup
	HasNext() bool
}

// GetDNSGroups returns a point-in-time health snapshot of every DNS group in the running
// config (SPEC 035). No groups in the config yields an empty iterator, not an error.
func (c *CommandClient) GetDNSGroups() (DnsGroupIterator, error) {
	return callWithResult(c, func(ctx context.Context, client daemon.StartedServiceClient) (DnsGroupIterator, error) {
		list, err := client.GetDNSGroups(ctx, &emptypb.Empty{})
		if err != nil {
			return nil, E.Cause(err, "get dns groups")
		}
		groups := make([]*DnsGroup, 0, len(list.Groups))
		for _, groupState := range list.Groups {
			groupView := &DnsGroup{
				Tag:     groupState.Tag,
				Mode:    groupState.Mode,
				Current: groupState.Current,
			}
			for _, memberState := range groupState.Members {
				groupView.members = append(groupView.members, &DnsGroupMember{
					Tag:            memberState.Tag,
					ServerType:     memberState.ServerType,
					Clean:          memberState.Clean,
					LiveErrors:     int32(memberState.LiveErrors),
					LastErrorAgeMs: memberState.LastErrorAgeMs,
					LiveWins:       int32(memberState.LiveWins),
					Current:        memberState.Current,
					LastRTTMs:      int32(memberState.LastRttMs),
				})
			}
			groups = append(groups, groupView)
		}
		return newIterator(groups), nil
	})
}
