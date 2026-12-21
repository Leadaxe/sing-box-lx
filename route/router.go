package route

import (
	"context"
	"os"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/process"
	"github.com/sagernet/sing-box/common/taskmonitor"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/task"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/contrab/freelru"
	"github.com/sagernet/sing/contrab/maphash"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"golang.org/x/sync/semaphore" // lx: SPEC 046 dns-hijack-async
)

var (
	_ adapter.Router = (*Router)(nil)
)

type Router struct {
	ctx                           context.Context
	logger                        log.ContextLogger
	inbound                       adapter.InboundManager
	outbound                      adapter.OutboundManager
	dns                           adapter.DNSRouter
	dnsTransport                  adapter.DNSTransportManager
	connection                    adapter.ConnectionManager
	network                       adapter.NetworkManager
	httpClientManager             adapter.HTTPClientManager
	rules                         []adapter.Rule
	staticFindProcessLevel        process.FindLevel
	ruleSetFindProcessLevel       atomic.Uint32
	ruleSetFindProcessLevelAccess sync.Mutex
	hasUpdatableRuleSet           bool
	needFindNeighbor              bool
	leaseFiles                    []string
	ruleSets                      []adapter.RuleSet
	ruleSetMap                    map[string]adapter.RuleSet
	ruleSetUpdater                *R.RuleSetUpdater
	processSearcher               process.Searcher
	processCache                  *freelru.Cache[processCacheKey, processCacheEntry]
	neighborResolver              adapter.NeighborResolver
	pauseManager                  pause.Manager
	trackers                      []adapter.ConnectionTracker
	platformInterface             adapter.PlatformInterface
	// lx:begin idle-suspend
	// SPEC 020. idleSuspend is the configured threshold (0 = feature off). idleStop
	// is closed by Close() to stop the idle tick goroutine. referenceLx is the
	// reachable set and the edge counts the upstream ReferenceManager published
	// after its last update (reference_lx.go); nil until the first one. endpoint
	// is the endpoint manager: WG/AWG endpoints live there (NOT in the outbound
	// manager — outbound.Outbounds() never lists them), so the idle tick must
	// iterate it to find IdleSuspendable endpoints. idleTeardownSet records that
	// lx.wg.idle.teardown was present in the config, which an explicit "0"
	// (teardown disabled) makes indistinguishable from absent in the resolved
	// duration alone. All four windows come from the resolved `lx` block in the
	// context (SPEC 098).
	idleSuspend          time.Duration
	idleSuspendReachable time.Duration
	idleTeardown         time.Duration
	idleTeardownSet      bool
	idleStop             chan struct{}
	idlePauseCallback    *list.Element[pause.Callback]
	referenceLx          atomic.Pointer[referenceSnapshotLx]
	endpoint             adapter.EndpointManager
	// lx:end idle-suspend
	// lx:begin dns-hijack-async
	// SPEC 046. Bounds concurrent hijacked-DNS exchanges: HijackDNSPacket runs
	// them off the stack packet loop, and the semaphore caps the goroutines the
	// loop can spawn while a transport dial hangs (dead detour).
	dnsHijackSem *semaphore.Weighted
	// lx:end dns-hijack-async
	ruleHits []atomic.Uint64 // lx: SPEC 167 — one match counter per route.rules entry
	// lx: SPEC 187 — the resolved lx.fast_fail, read once
	fastFailLx option.LXFastFailResolved
	// lx: SPEC 187 — the IPv6 probe marks, nil while ipv6_probe is off
	fastFailProbeLx *fastFailProbesLx
	// lx: SPEC 191 — QUIC connections refused by a rule
	udpRefusalsLx udpRefusalMemoryLx
}

func NewRouter(ctx context.Context, logFactory log.Factory, options option.RouteOptions, dnsOptions option.DNSOptions) *Router {
	platformInterface := service.FromContext[adapter.PlatformInterface](ctx)
	var findProcessLevel process.FindLevel
	if options.FindProcess || hasRule(options.Rules, isProcessPathRule) || hasDNSRule(dnsOptions.Rules, isProcessPathDNSRule) {
		findProcessLevel = process.FindLevelPath
	} else if hasRule(options.Rules, isProcessOwnerRule) || hasDNSRule(dnsOptions.Rules, isProcessOwnerDNSRule) || C.IsAndroid && platformInterface != nil {
		findProcessLevel = process.FindLevelOwner
	}
	return &Router{
		ctx:                    ctx,
		logger:                 logFactory.NewLogger("router"),
		inbound:                service.FromContext[adapter.InboundManager](ctx),
		outbound:               service.FromContext[adapter.OutboundManager](ctx),
		dns:                    service.FromContext[adapter.DNSRouter](ctx),
		dnsTransport:           service.FromContext[adapter.DNSTransportManager](ctx),
		connection:             service.FromContext[adapter.ConnectionManager](ctx),
		network:                service.FromContext[adapter.NetworkManager](ctx),
		httpClientManager:      service.FromContext[adapter.HTTPClientManager](ctx),
		rules:                  make([]adapter.Rule, 0, len(options.Rules)),
		ruleSetMap:             make(map[string]adapter.RuleSet),
		staticFindProcessLevel: findProcessLevel,
		needFindNeighbor:       hasRule(options.Rules, isNeighborRule) || hasDNSRule(dnsOptions.Rules, isNeighborDNSRule) || hasLocalNeighborDNSServer(dnsOptions.Servers) || options.FindNeighbor,
		leaseFiles:             options.DHCPLeaseFiles,
		pauseManager:           service.FromContext[pause.Manager](ctx),
		platformInterface:      platformInterface,
		idleSuspend:            lxWG(ctx).IdleSuspend,                             // lx: SPEC 020/098 — lx.wg.idle.suspend (0 = off)
		idleSuspendReachable:   lxWG(ctx).IdleSuspendReachable,                    // lx: SPEC 020/098 (0 = reachable never suspends)
		idleTeardown:           lxWG(ctx).IdleTeardown,                            // lx: SPEC 020/098 level 3 (default = reachable window, explicit "0" = off)
		idleTeardownSet:        lxWG(ctx).IdleTeardownSet,                         // lx: SPEC 020/098 — "0" is a value, not an absence
		endpoint:               service.FromContext[adapter.EndpointManager](ctx), // lx: SPEC 020 — idle tick iterates endpoints
		dnsHijackSem:           semaphore.NewWeighted(dnsHijackConcurrencyLimit),  // lx: SPEC 046
		fastFailLx:             fastFailFromContextLx(ctx),                        // lx: SPEC 187
	}
}

func (r *Router) Initialize(rules []option.Rule, ruleSets []option.RuleSet) error {
	for i, options := range rules {
		err := R.ValidateNoNestedRuleActions(options)
		if err != nil {
			return E.Cause(err, "parse rule[", i, "]")
		}
		rule, err := R.NewRule(r.ctx, r.logger, options, true)
		if err != nil {
			return E.Cause(err, "parse rule[", i, "]")
		}
		r.rules = append(r.rules, rule)
	}
	r.initRuleHits() // lx: SPEC 167
	// lx: SPEC 187 — the IPv6 probe of lx.fast_fail
	r.initFastFailLx()
	for i, options := range ruleSets {
		for _, tag := range options.Tag {
			if _, exists := r.ruleSetMap[tag]; exists {
				return E.New("duplicate rule-set tag: ", tag)
			}
			ruleSet, err := R.NewRuleSet(r.ctx, r.logger, tag, options)
			if err != nil {
				return E.Cause(err, "parse rule-set[", i, "]")
			}
			r.ruleSets = append(r.ruleSets, ruleSet)
			r.ruleSetMap[tag] = ruleSet
			if options.Type != C.RuleSetTypeInline {
				r.hasUpdatableRuleSet = true
			}
		}
	}
	return nil
}

func (r *Router) ValidateRuleActions() error {
	for i, rule := range r.rules {
		var outboundTag, serverTag string
		switch action := rule.Action().(type) {
		case *R.RuleActionRoute:
			outboundTag = action.Outbound
		case *R.RuleActionBypass:
			outboundTag = action.Outbound
		case *R.RuleActionResolve:
			serverTag = action.Server
		}
		if outboundTag != "" {
			if _, loaded := r.outbound.Outbound(outboundTag); !loaded {
				return E.New("rule[", i, "]: outbound not found: ", outboundTag)
			}
		}
		if serverTag != "" {
			if _, loaded := r.dnsTransport.Transport(serverTag); !loaded {
				return E.New("rule[", i, "]: DNS server not found: ", serverTag)
			}
		}
	}
	return nil
}

func (r *Router) Start(stage adapter.StartStage, scope *adapter.Scope) error {
	monitor := taskmonitor.New(r.logger, C.StartTimeout)
	switch stage {
	case adapter.StartStateInitialize:
		for _, ruleSet := range r.ruleSets {
			scope.Add(ruleSet.Close)
		}
		if r.needFindNeighbor {
			if r.platformInterface != nil && r.platformInterface.UsePlatformNeighborResolver() {
				monitor.Start("initialize neighbor resolver")
				resolver := newPlatformNeighborResolver(r.logger, r.platformInterface)
				err := resolver.Start()
				monitor.Finish()
				if err != nil {
					r.logger.Error(E.Cause(err, "start neighbor resolver"))
				} else {
					r.neighborResolver = resolver
					scope.Add(resolver.Close)
				}
			} else {
				monitor.Start("initialize neighbor resolver")
				resolver, err := newNeighborResolver(r.logger, r.leaseFiles)
				monitor.Finish()
				if err != nil {
					if err != os.ErrInvalid {
						r.logger.Error(E.Cause(err, "create neighbor resolver"))
					}
				} else {
					err = resolver.Start()
					if err != nil {
						r.logger.Error(E.Cause(err, "start neighbor resolver"))
					} else {
						r.neighborResolver = resolver
						scope.Add(resolver.Close)
					}
				}
			}
		}
	case adapter.StartStateStart:
		var startContext *adapter.HTTPStartContext
		if len(r.ruleSets) > 0 {
			monitor.Start("initialize rule-set")
			startContext = adapter.NewHTTPStartContext()
			var ruleSetStartGroup task.Group
			for i, ruleSet := range r.ruleSets {
				ruleSetInPlace := ruleSet
				ruleSetStartGroup.Append0(func(ctx context.Context) error {
					err := ruleSetInPlace.StartContext(ctx, startContext)
					if err != nil {
						return E.Cause(err, "initialize rule-set[", i, "]")
					}
					return nil
				})
			}
			if C.IsIos {
				ruleSetStartGroup.Concurrency(1)
			} else {
				ruleSetStartGroup.Concurrency(5)
			}
			ruleSetStartGroup.FastFail()
			err := ruleSetStartGroup.Run(r.ctx)
			monitor.Finish()
			if err != nil {
				return err
			}
			if C.IsIos {
				debug.FreeOSMemory()
			}
		}
		if startContext != nil {
			startContext.Close()
		}
		r.ruleSetUpdater = R.NewRuleSetUpdater(r.ctx, r.logger, r.ruleSets)
		if r.ruleSetUpdater != nil {
			scope.Add(r.ruleSetUpdater.Close)
		}
		r.network.Initialize(r.ruleSets)
		for _, ruleSet := range r.ruleSets {
			ruleSet.RegisterCallback(func(adapter.RuleSet) {
				r.updateRuleSetFindProcessLevel()
			})
		}
		r.updateRuleSetFindProcessLevel()
		if r.NeedFindProcess() || r.hasUpdatableRuleSet {
			if r.platformInterface != nil && r.platformInterface.UsePlatformConnectionOwnerFinder() {
				r.processSearcher = newPlatformSearcher(r.platformInterface)
			} else {
				monitor.Start("initialize process searcher")
				searcher, err := process.NewSearcher(process.Config{
					Logger:         r.logger,
					PackageManager: r.network.PackageManager(),
				})
				monitor.Finish()
				if err != nil {
					if err != os.ErrInvalid {
						r.logger.Warn(E.Cause(err, "create process searcher"))
					}
				} else {
					r.processSearcher = searcher
				}
			}
		}
		if r.processSearcher != nil {
			scope.Add(r.processSearcher.Close)
			processCache := common.Must1(freelru.New[processCacheKey, processCacheEntry](256, maphash.NewHasher[processCacheKey]().Hash32, true))
			processCache.SetLifetime(200 * time.Millisecond)
			r.processCache = processCache
		}
		for i, rule := range r.rules {
			scope.Add(rule.Close)
			monitor.Start("initialize rule[", i, "]")
			err := rule.Start()
			monitor.Finish()
			if err != nil {
				return E.Cause(err, "initialize rule[", i, "]")
			}
		}
	case adapter.StartStatePostStart:
		if r.ruleSetUpdater != nil {
			r.ruleSetUpdater.Start()
		}
		// lx: SPEC 020 — start the idle-suspend tick (with_lx_idle_suspend); the
		// no-tag stub warns here and ignores lx.wg.idle if a key of it is in effect. The
		// scope stops it; box.Close also stops it earlier (QuiesceForShutdown).
		scope.Add(func() error {
			r.stopIdleSuspend()
			return nil
		})
		return r.startIdleSuspend()
	case adapter.StartStateStarted:
		for _, ruleSet := range r.ruleSets {
			ruleSet.Cleanup()
		}
		runtime.GC()
	}
	return nil
}

func (r *Router) RuleSet(tag string) (adapter.RuleSet, bool) {
	ruleSet, loaded := r.ruleSetMap[tag]
	return ruleSet, loaded
}

func (r *Router) Rules() []adapter.Rule {
	return r.rules
}

func (r *Router) AppendTracker(tracker adapter.ConnectionTracker) {
	r.trackers = append(r.trackers, tracker)
}

func (r *Router) NeedFindProcess() bool {
	return r.findProcessLevel() != process.FindLevelNone
}

func (r *Router) findProcessLevel() process.FindLevel {
	return max(r.staticFindProcessLevel, process.FindLevel(r.ruleSetFindProcessLevel.Load()))
}

func (r *Router) updateRuleSetFindProcessLevel() {
	r.ruleSetFindProcessLevelAccess.Lock()
	defer r.ruleSetFindProcessLevelAccess.Unlock()
	level := process.FindLevelNone
	for _, ruleSet := range r.ruleSets {
		metadata := ruleSet.Metadata()
		if metadata.ContainsProcessPathRule {
			level = process.FindLevelPath
			break
		}
		if metadata.ContainsProcessOwnerRule {
			level = process.FindLevelOwner
		}
	}
	r.ruleSetFindProcessLevel.Store(uint32(level))
}

func (r *Router) NeedFindNeighbor() bool {
	return r.needFindNeighbor
}

func (r *Router) NeighborResolver() adapter.NeighborResolver {
	return r.neighborResolver
}

func (r *Router) ResetNetwork() {
	r.httpClientManager.ResetNetwork()
	r.dns.ResetNetwork()
	if r.processCache != nil {
		r.processCache.Purge()
	}
	if r.processSearcher != nil {
		r.processSearcher.ResetCache()
	}
}
