package v2rayxhttp

import (
	"strconv"
	"strings"
	"time"

	"github.com/sagernet/sing-box/option"
)

// lx: SPEC 220 — the largest value each numeric field takes. A larger one is
// brought down to the limit when the node is created and named in one warning; the
// config loads. Values up to the limit go through as written.
const (
	// maxPaddingBytes is far above the header limit of any server.
	maxPaddingBytes = 65535
	// maxSessionLength bounds the session id, sent with every request.
	maxSessionLength = 1024
	// maxPostBytes is one upload POST, a buffer of which every stream holds.
	maxPostBytes = 16 << 20
	// maxPostsIntervalMs is a minute between the upload POSTs of a stream.
	maxPostsIntervalMs = 60 * 1000
	// maxPoolConnections bounds a pool that opens a connection for every stream
	// until it is full and drops none of them before their time.
	maxPoolConnections = 1024
	// maxCount is the limit of the counters and of the times in seconds: they
	// are kept in 32 bits and multiplied into a time.Duration.
	maxCount = int(maxInt32)
)

// valueLimits applies the limits and collects what it has changed.
type valueLimits struct {
	reduced []string
}

func (l *valueLimits) note(field string, value int64, limit int) {
	l.reduced = append(l.reduced, field+" "+strconv.FormatInt(value, 10)+" -> "+strconv.Itoa(limit))
}

// apply brings a range into [0, limit]. A negative end, possible in the second
// half of "min-max" only, always meant "none" and becomes 0.
func (l *valueLimits) apply(field string, value *intRange, limit int) {
	if value.max > limit {
		l.note(field, int64(value.max), limit)
	}
	value.min = min(max(value.min, 0), limit)
	value.max = min(max(value.max, 0), limit)
}

// meta limits the fields normalizeMeta has parsed. uplink_chunk_size has no limit
// of its own: a chunk is a slice of the POST, never longer than it.
func (l *valueLimits) meta(config *metaConfig) {
	l.apply("session_length", &config.sessionLength, maxSessionLength)
	l.apply("sc_max_each_post_bytes", &config.scMaxEachPostBytes, maxPostBytes)
	l.apply("sc_min_posts_interval_ms", &config.scMinPostsIntervalMs, maxPostsIntervalMs)
}

func (l *valueLimits) xmux(config *xmuxConfig, options *option.V2RayXHTTPXmuxOptions) {
	l.apply("xmux.max_concurrency", &config.maxConcurrency, maxCount)
	l.apply("xmux.max_connections", &config.maxConnections, maxPoolConnections)
	l.apply("xmux.c_max_reuse_times", &config.cMaxReuseTimes, maxCount)
	l.apply("xmux.h_max_request_times", &config.hMaxRequestTimes, maxCount)
	l.apply("xmux.h_max_reusable_secs", &config.hMaxReusableSecs, maxCount)
	if options == nil {
		return
	}
	switch period := options.HKeepAlivePeriod; {
	case period > int64(maxCount):
		l.note("xmux.h_keep_alive_period", period, maxCount)
		config.keepAlivePeriod = time.Duration(maxCount) * time.Second
	case period < 0: // any negative value turns the pings off
		config.keepAlivePeriod = -time.Second
	}
}

// warning is the one message about everything reduced, "" when nothing was.
func (l *valueLimits) warning(tag string) string {
	if len(l.reduced) == 0 {
		return ""
	}
	message := "values above the limit are reduced to it: " + strings.Join(l.reduced, ", ")
	if tag != "" {
		message = "outbound " + tag + ": " + message
	}
	return message
}
