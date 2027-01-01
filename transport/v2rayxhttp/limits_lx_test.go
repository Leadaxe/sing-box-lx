package v2rayxhttp

import (
	"context"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	F "github.com/sagernet/sing/common/format"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
)

// lx: SPEC 220 — a value above the limit is brought down to it with one warning
// per node, the limit itself and everything below go through as written.

type limitsFactory struct {
	log.Factory
	lines *[]string
}

func (f limitsFactory) NewLogger(string) log.ContextLogger {
	return limitsLogger{f.Factory.NewLogger(""), f.lines}
}

type limitsLogger struct {
	log.ContextLogger
	lines *[]string
}

func (l limitsLogger) Warn(args ...any) { *l.lines = append(*l.lines, F.ToString(args...)) }

func newLimitsClient(t *testing.T, options option.V2RayXHTTPOptions) (*Client, []string) {
	t.Helper()
	var lines []string
	ctx := service.ContextWith[log.Factory](context.Background(), limitsFactory{log.NewNOPFactory(), &lines})
	ctx = adapter.ContextWithOutboundTag(ctx, "node")
	transport, err := NewClient(ctx, N.SystemDialer, M.ParseSocksaddr("127.0.0.1:80"), options, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { transport.Close() })
	return transport.(*Client), lines
}

func TestValueLimits(t *testing.T) {
	const beyondInt = "99999999999999999999999"
	xmux := func(set func(*option.V2RayXHTTPXmuxOptions, option.XmuxRange)) func(*option.V2RayXHTTPOptions, string) {
		return func(options *option.V2RayXHTTPOptions, value string) {
			options.Xmux = &option.V2RayXHTTPXmuxOptions{}
			set(options.Xmux, option.XmuxRange(value))
		}
	}
	for _, testCase := range []struct {
		field string
		limit int
		set   func(*option.V2RayXHTTPOptions, string)
		get   func(*Client) intRange
	}{
		{"x_padding_bytes", 65535, func(o *option.V2RayXHTTPOptions, v string) { o.XPaddingBytes = v }, func(c *Client) intRange { return c.paddingRange }},
		{"session_length", 1024, func(o *option.V2RayXHTTPOptions, v string) { o.SessionTable, o.SessionLength = "hex", v }, func(c *Client) intRange { return c.meta.sessionLength }},
		{"sc_max_each_post_bytes", 16 << 20, func(o *option.V2RayXHTTPOptions, v string) { o.ScMaxEachPostBytes = v }, func(c *Client) intRange { return c.meta.scMaxEachPostBytes }},
		{"sc_min_posts_interval_ms", 60000, func(o *option.V2RayXHTTPOptions, v string) { o.ScMinPostsIntervalMs = v }, func(c *Client) intRange { return c.meta.scMinPostsIntervalMs }},
		{"xmux.max_concurrency", math.MaxInt32, xmux(func(o *option.V2RayXHTTPXmuxOptions, v option.XmuxRange) { o.MaxConcurrency = v }), func(c *Client) intRange { return c.xmux.config.maxConcurrency }},
		{"xmux.max_connections", 1024, xmux(func(o *option.V2RayXHTTPXmuxOptions, v option.XmuxRange) { o.MaxConnections = v }), func(c *Client) intRange { return c.xmux.config.maxConnections }},
		{"xmux.c_max_reuse_times", math.MaxInt32, xmux(func(o *option.V2RayXHTTPXmuxOptions, v option.XmuxRange) { o.CMaxReuseTimes = v }), func(c *Client) intRange { return c.xmux.config.cMaxReuseTimes }},
		{"xmux.h_max_request_times", math.MaxInt32, xmux(func(o *option.V2RayXHTTPXmuxOptions, v option.XmuxRange) { o.HMaxRequestTimes = v }), func(c *Client) intRange { return c.xmux.config.hMaxRequestTimes }},
		{"xmux.h_max_reusable_secs", math.MaxInt32, xmux(func(o *option.V2RayXHTTPXmuxOptions, v option.XmuxRange) { o.HMaxReusableSecs = v }), func(c *Client) intRange { return c.xmux.config.hMaxReusableSecs }},
	} {
		t.Run(testCase.field, func(t *testing.T) {
			limit := F.ToString(testCase.limit)
			for _, value := range []struct {
				raw     string
				want    intRange
				reduced bool
			}{
				{"16", intRange{16, 16}, false},
				{"16-" + limit, intRange{16, testCase.limit}, false},
				{limit, intRange{testCase.limit, testCase.limit}, false},
				{"16-" + beyondInt, intRange{16, testCase.limit}, true},
				{beyondInt + "-16", intRange{16, testCase.limit}, true},
				{beyondInt, intRange{testCase.limit, testCase.limit}, true},
			} {
				var options option.V2RayXHTTPOptions
				testCase.set(&options, value.raw)
				client, warnings := newLimitsClient(t, options)
				if got := testCase.get(client); got != value.want {
					t.Errorf("%s = %v, want %v", value.raw, got, value.want)
				}
				if !value.reduced {
					if len(warnings) != 0 {
						t.Errorf("%s: warnings %q", value.raw, warnings)
					}
					continue
				}
				if len(warnings) != 1 || !strings.Contains(warnings[0], "outbound node: ") || !strings.HasSuffix(warnings[0], testCase.field+" "+F.ToString(math.MaxInt)+" -> "+limit) {
					t.Errorf("%s: warnings %q", value.raw, warnings)
				}
			}
		})
	}
}

// One above the limit, where an int is wide enough to hold it on every system.
func TestValueLimitsOneAbove(t *testing.T) {
	client, warnings := newLimitsClient(t, option.V2RayXHTTPOptions{
		XPaddingBytes: "65536", SessionTable: "hex", SessionLength: "1025",
		ScMaxEachPostBytes: "16777217", ScMinPostsIntervalMs: "60001",
		Xmux: &option.V2RayXHTTPXmuxOptions{MaxConnections: "1025", HKeepAlivePeriod: math.MaxInt64},
	})
	if len(warnings) != 1 {
		t.Fatalf("%d warnings, want one for the node: %q", len(warnings), warnings)
	}
	for _, field := range []string{
		"x_padding_bytes 65536 -> 65535", "session_length 1025 -> 1024", "sc_max_each_post_bytes 16777217 -> 16777216",
		"sc_min_posts_interval_ms 60001 -> 60000", "xmux.max_connections 1025 -> 1024",
		"xmux.h_keep_alive_period 9223372036854775807 -> 2147483647",
	} {
		if !strings.Contains(warnings[0], field) {
			t.Errorf("no %q in %q", field, warnings[0])
		}
	}
	if id := client.newSessionID(); len(id) != 1024 {
		t.Errorf("session id of %d bytes", len(id))
	}
	if referer := client.newRequest(context.Background(), "GET", "", "", nil).Header.Get("Referer"); strings.Count(referer, "X") != 65535 {
		t.Errorf("padding of %d bytes", strings.Count(referer, "X"))
	}
	if got := client.xmux.config.maxConnections; got != (intRange{1024, 1024}) {
		t.Errorf("max_connections %v", got)
	}
}

func TestValueLimitsKeepAlive(t *testing.T) {
	for seconds, want := range map[int64]time.Duration{
		30:            30 * time.Second,
		math.MaxInt32: math.MaxInt32 * time.Second,
		math.MaxInt64: math.MaxInt32 * time.Second,
		0:             0,
		-1:            -time.Second,
		math.MinInt64: -time.Second,
	} {
		options := &option.V2RayXHTTPXmuxOptions{HKeepAlivePeriod: seconds}
		config, err := normalizeXmux(options)
		if err != nil {
			t.Fatal(err)
		}
		var limits valueLimits
		limits.xmux(&config, options)
		if config.keepAlivePeriod != want {
			t.Errorf("%d s = %v, want %v", seconds, config.keepAlivePeriod, want)
		}
		if (len(limits.reduced) > 0) != (seconds > math.MaxInt32) {
			t.Errorf("%d s: reduced %v", seconds, limits.reduced)
		}
	}
}

// A connection with the largest h_max_request_times is not retired at once.
func TestValueLimitsRequestCounter(t *testing.T) {
	client, _ := newLimitsClient(t, option.V2RayXHTTPOptions{Xmux: &option.V2RayXHTTPXmuxOptions{HMaxRequestTimes: "4294967295", HMaxReusableSecs: "99999999999"}})
	conn, _, _ := client.xmux.acquire()
	if conn.leftRequests != math.MaxInt32 {
		t.Errorf("left requests %d", conn.leftRequests)
	}
	if cause := conn.evictCause(); cause != "" {
		t.Errorf("a fresh connection is retired: %s", cause)
	}
}

// A negative end is possible in the second half of a range only.
func TestValueLimitsNegative(t *testing.T) {
	client, warnings := newLimitsClient(t, option.V2RayXHTTPOptions{XPaddingBytes: "5--" + strings.Repeat("9", 30), ScMinPostsIntervalMs: "0--7"})
	if client.paddingRange != (intRange{0, 5}) || client.meta.scMinPostsIntervalMs != (intRange{0, 0}) || len(warnings) != 0 {
		t.Errorf("padding %v, interval %v, warnings %q", client.paddingRange, client.meta.scMinPostsIntervalMs, warnings)
	}
}

// The ids of every length of the range count together, as in Xray (roomSize of
// infra/conf): "4-8" is a pair Xray accepts.
func TestSessionIDSpace(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		table, length string
		accepted      bool
	}{
		{"Base62", "4-8", true},
		{"Base62", "1-6", true},
		{"Base62", "6", true},
		{"Base62", "4-5", false},
		{"Base62", "5", false},
		{"number", "9", false},
		{"number", "9-10", true},
		{"hex", "1-7", false},
		{"hex", "1-8", true},
		{"ab", "30", false},
		{"ab", "30-31", true},
		{"ab", "1-30", false},
		{"a", "1-1024", false},
		{"Base62", "1024", true},
	} {
		_, length, err := resolveSessionID(testCase.table, testCase.length)
		if (err == nil) != testCase.accepted {
			t.Errorf("%s %s: %v", testCase.table, testCase.length, err)
		}
		if err == nil && length.min > length.max {
			t.Errorf("%s %s: %v", testCase.table, testCase.length, length)
		}
	}
}
