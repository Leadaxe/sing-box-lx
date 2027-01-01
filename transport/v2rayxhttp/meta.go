package v2rayxhttp

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	E "github.com/sagernet/sing/common/exceptions"
)

// Placement constants (Xray-compatible). They name WHERE a metadata value
// (session id, sequence number, uplink payload, padding) is carried on a request.
const (
	placementPath          = "path"
	placementQuery         = "query"
	placementHeader        = "header"
	placementCookie        = "cookie"
	placementBody          = "body"
	placementAuto          = "auto"
	placementQueryInHeader = "queryInHeader"
)

// Padding generator methods (Xray-compatible).
const (
	methodRepeatX  = "repeat-x"
	methodTokenish = "tokenish"
)

// intRange is a parsed inclusive [min,max] integer range. Range option fields are
// expressed as the "min-max" string form (see parsePaddingRange / parseRange).
type intRange struct {
	min int
	max int
}

// rand returns a random value in [min,max]. With min==max it returns min.
func (r intRange) rand() int {
	if r.max <= r.min {
		return r.min
	}
	return r.min + randIntn(r.max-r.min+1)
}

// metaConfig holds the normalized, validated placement/key/method selection for a
// client. It is computed once in NewClient from V2RayXHTTPOptions and consulted on
// every request, so per-request work stays allocation-light.
type metaConfig struct {
	sessionPlacement string
	sessionKey       string
	seqPlacement     string
	seqKey           string

	// sessionTable is the resolved alphabet random session ids are drawn from, and
	// sessionLength the resolved length range. Both empty/zero means "dashed UUID"
	// (the default). They are only ever both set or both unset — see resolveSessionID.
	sessionTable  string
	sessionLength intRange

	uplinkDataPlacement string
	uplinkDataKey       string
	uplinkChunkSize     intRange // resolved (placement-dependent default already applied)
	uplinkHTTPMethod    string

	xPaddingObfsMode  bool
	xPaddingKey       string
	xPaddingHeader    string
	xPaddingPlacement string
	xPaddingMethod    string

	scMaxEachPostBytes   intRange
	scMinPostsIntervalMs intRange
}

// normalizeMeta validates the placement/obfs option set against the selected mode
// and resolves all defaults, mirroring sing-box-extended checkV2RayXHTTPBaseOptions
// + GetNormalized*. See SPECS/TASKS/002 PARAM_MAP.md for the per-field rules.
func normalizeMeta(opts metaOptions, mode string) (metaConfig, error) {
	var (
		m   metaConfig
		err error
	)

	// --- session placement / key ---
	m.sessionPlacement = orDefault(opts.SessionPlacement, placementPath)
	if err := validatePlacement("session_placement", m.sessionPlacement, placementPath, placementQuery, placementHeader, placementCookie); err != nil {
		return m, err
	}
	m.sessionKey = resolveKey(opts.SessionKey, m.sessionPlacement, "X-Session", "x_session")

	// --- seq placement / key ---
	m.seqPlacement = orDefault(opts.SeqPlacement, placementPath)
	if err := validatePlacement("seq_placement", m.seqPlacement, placementPath, placementQuery, placementHeader, placementCookie); err != nil {
		return m, err
	}
	m.seqKey = resolveKey(opts.SeqKey, m.seqPlacement, "X-Seq", "x_seq")

	// --- session id alphabet / length ---
	if m.sessionTable, m.sessionLength, err = resolveSessionID(opts.SessionTable, opts.SessionLength); err != nil {
		return m, err
	}

	// --- uplink data placement / key ---
	m.uplinkDataPlacement = orDefault(opts.UplinkDataPlacement, placementAuto)
	if err := validatePlacement("uplink_data_placement", m.uplinkDataPlacement, placementBody, placementAuto, placementHeader, placementCookie); err != nil {
		return m, err
	}
	// header/cookie payload placement is only meaningful for packet-up.
	if (m.uplinkDataPlacement == placementHeader || m.uplinkDataPlacement == placementCookie) && mode != modePacketUp {
		return m, E.New("v2ray-xhttp: uplink_data_placement can be ", m.uplinkDataPlacement, " only in packet-up mode")
	}
	m.uplinkDataKey = resolveUplinkDataKey(opts.UplinkDataKey, m.uplinkDataPlacement)

	// --- uplink http method ---
	m.uplinkHTTPMethod = strings.ToUpper(orDefault(opts.UplinkHTTPMethod, http.MethodPost))
	if m.uplinkHTTPMethod == http.MethodGet && mode != modePacketUp {
		// GET can only carry the uplink in packet-up (other modes put the uplink in
		// the request body, which GET cannot have). A subscription node sometimes
		// ships method=GET on a non-packet-up node; rather than fail the WHOLE config
		// over one bad outbound, fall back to POST (the safe default that works in
		// every mode) and warn, so the rest of the config still loads. lx: SPEC 002.
		if opts.Warn != nil {
			opts.Warn("uplink_http_method=GET is only valid in packet-up mode (mode=" + mode + "), falling back to POST")
		}
		m.uplinkHTTPMethod = http.MethodPost
	}

	// --- packet-up tuning ranges ---
	if m.scMaxEachPostBytes, err = parseRangeOr(opts.ScMaxEachPostBytes, "sc_max_each_post_bytes", intRange{1000000, 1000000}); err != nil {
		return m, err
	}
	if m.scMinPostsIntervalMs, err = parseRangeOr(opts.ScMinPostsIntervalMs, "sc_min_posts_interval_ms", intRange{30, 30}); err != nil {
		return m, err
	}

	// --- uplink chunk size (placement-dependent default) ---
	m.uplinkChunkSize, err = resolveUplinkChunkSize(opts.UplinkChunkSize, m.uplinkDataPlacement, m.scMaxEachPostBytes)
	if err != nil {
		return m, err
	}

	// --- X-Padding obfs ---
	m.xPaddingObfsMode = opts.XPaddingObfsMode
	m.xPaddingKey = orDefault(opts.XPaddingKey, "x_padding")
	m.xPaddingHeader = orDefault(opts.XPaddingHeader, "X-Padding")
	m.xPaddingPlacement = orDefault(opts.XPaddingPlacement, placementQueryInHeader)
	if err := validatePlacement("x_padding_placement", m.xPaddingPlacement, placementCookie, placementHeader, placementQuery, placementQueryInHeader); err != nil {
		return m, err
	}
	m.xPaddingMethod = orDefault(opts.XPaddingMethod, methodRepeatX)
	switch m.xPaddingMethod {
	case methodRepeatX, methodTokenish:
	default:
		return m, E.New("v2ray-xhttp: unknown x_padding_method: ", m.xPaddingMethod)
	}

	return m, nil
}

// metaOptions is the subset of V2RayXHTTPOptions consumed by normalizeMeta. Keeping it
// as a thin local struct lets normalizeMeta be tested without importing the option package.
type metaOptions struct {
	SessionPlacement     string
	SessionKey           string
	SeqPlacement         string
	SeqKey               string
	SessionTable         string
	SessionLength        string
	UplinkDataPlacement  string
	UplinkDataKey        string
	UplinkChunkSize      string
	UplinkHTTPMethod     string
	XPaddingObfsMode     bool
	XPaddingKey          string
	XPaddingHeader       string
	XPaddingPlacement    string
	XPaddingMethod       string
	ScMaxEachPostBytes   string
	ScMinPostsIntervalMs string

	// Warn receives what the user should know about a value replaced here.
	Warn func(message string)
}

// predefinedSessionTables are the named alphabets a session_table may reference,
// byte-for-byte the set Xray ships (splithttp/config.go PredefinedTable). The names
// are case-sensitive: "hex" and "HEX" are different alphabets.
var predefinedSessionTables = map[string]string{
	"ALPHABET": "ABCDEFGHIJKLMNOPQRSTUVWXYZ",
	"Alphabet": "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz",
	"BASE36":   "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ",
	"Base62":   "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz",
	"HEX":      "0123456789ABCDEF",
	"alphabet": "abcdefghijklmnopqrstuvwxyz",
	"base36":   "0123456789abcdefghijklmnopqrstuvwxyz",
	"hex":      "0123456789abcdef",
	"number":   "0123456789",
}

// minSessionIDSpace is the smallest acceptable id space: the ids of every
// length of the range together, as roomSize of Xray counts them. Xray
// requires "more than 2.1 billion" combinations so two independent clients do not
// draw the same id and get merged into one server-side session. It is int64: 2^31
// does not fit in a 32-bit int, and this builds for 386/armv7/mips too.
const minSessionIDSpace int64 = 1 << 31

// resolveSessionID resolves the session id alphabet and length range. Both fields
// are needed to take effect: with either empty the client keeps Xray's default
// dashed-UUID id, which is what an unconfigured Xray peer also produces. A
// half-configured pair is a config mistake rather than a silent fallback, so it is
// rejected instead of quietly generating UUIDs the operator did not ask for.
func resolveSessionID(table, length string) (string, intRange, error) {
	table = strings.TrimSpace(table)
	length = strings.TrimSpace(length)
	if table == "" && length == "" {
		return "", intRange{}, nil
	}
	if table == "" || length == "" {
		return "", intRange{}, E.New("v2ray-xhttp: session_table and session_length must be set together")
	}
	if predefined, ok := predefinedSessionTables[table]; ok {
		table = predefined
	}
	for i := 0; i < len(table); i++ {
		if table[i] > unicode.MaxASCII {
			return "", intRange{}, E.New("v2ray-xhttp: session_table must be ASCII")
		}
	}
	r, err := parseRange(length, "session_length")
	if err != nil {
		return "", intRange{}, err
	}
	if r.min <= 0 {
		return "", intRange{}, E.New("v2ray-xhttp: session_length floor must be above 0")
	}
	if !sessionIDSpaceSufficient(len(table), r) {
		return "", intRange{}, E.New("v2ray-xhttp: session_table/session_length yield fewer than ", minSessionIDSpace,
			" possible ids (alphabet ", len(table), " chars, length ", r.min, "-", r.max, "); widen either to avoid session collisions")
	}
	return table, r, nil
}

// sessionIDSpaceSufficient reports whether the sum of size^k over the lengths k of
// the range is at least minSessionIDSpace, without overflowing: it counts in int64
// (a 32-bit int cannot even hold the threshold) and stops as soon as the threshold
// is cleared. A power that clears it below the range does so inside it too.
func sessionIDSpaceSufficient(size int, length intRange) bool {
	if size <= 1 {
		return false
	}
	space, power := int64(0), int64(1)
	for k := 1; k <= length.max; k++ {
		power *= int64(size)
		if k >= length.min {
			space += power
		}
		if max(space, power) >= minSessionIDSpace {
			return true
		}
	}
	return false
}

func orDefault(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func validatePlacement(field, value string, allowed ...string) error {
	for _, a := range allowed {
		if value == a {
			return nil
		}
	}
	return E.New("v2ray-xhttp: unsupported ", field, ": ", value)
}

// resolveKey returns the configured key, or the header/other default per placement.
// For path placement the key is unused and resolves to "".
func resolveKey(configured, placement, headerDefault, otherDefault string) string {
	if configured != "" {
		return configured
	}
	switch placement {
	case placementHeader:
		return headerDefault
	case placementQuery, placementCookie:
		return otherDefault
	default: // path
		return ""
	}
}

// resolveUplinkDataKey mirrors checkV2RayXHTTPBaseOptions: X-Data for header/auto,
// x_data for cookie, empty for body.
func resolveUplinkDataKey(configured, placement string) string {
	if configured != "" {
		return configured
	}
	switch placement {
	case placementHeader, placementAuto:
		return "X-Data"
	case placementCookie:
		return "x_data"
	default: // body
		return ""
	}
}

// resolveUplinkChunkSize mirrors GetNormalizedUplinkChunkSize: placement-dependent
// default and a floor of 64 base64 characters.
func resolveUplinkChunkSize(raw, placement string, scMaxEachPost intRange) (intRange, error) {
	if strings.TrimSpace(raw) != "" {
		r, err := parseRange(raw, "uplink_chunk_size")
		if err != nil {
			return intRange{}, err
		}
		return clampChunkFloor(r), nil
	}
	switch placement {
	case placementCookie:
		return intRange{2048, 3072}, nil
	case placementHeader:
		return intRange{3000, 4000}, nil
	default:
		return scMaxEachPost, nil
	}
}

func clampChunkFloor(r intRange) intRange {
	if r.min < 64 {
		r.min = 64
	}
	if r.max < r.min {
		r.max = r.min
	}
	return r
}

// parseRangeOr parses a "min-max" range or returns def when raw is empty.
func parseRangeOr(raw, field string, def intRange) (intRange, error) {
	if strings.TrimSpace(raw) == "" {
		return def, nil
	}
	return parseRange(raw, field)
}

// parseRange parses "min-max" or a single integer "n" (== "n-n"). A number too large
// for an int is the largest int: valueLimits brings it down, the config loads.
func parseRange(raw, field string) (intRange, error) {
	raw = strings.TrimSpace(raw)
	if !strings.Contains(raw, "-") {
		v, err := parseRangeNumber(raw)
		if err != nil {
			return intRange{}, E.Cause(err, "parse "+field)
		}
		return intRange{v, v}, nil
	}
	parts := strings.SplitN(raw, "-", 2)
	minV, err := parseRangeNumber(strings.TrimSpace(parts[0]))
	if err != nil {
		return intRange{}, E.Cause(err, "parse "+field+" min")
	}
	maxV, err := parseRangeNumber(strings.TrimSpace(parts[1]))
	if err != nil {
		return intRange{}, E.Cause(err, "parse "+field+" max")
	}
	if maxV < minV {
		minV, maxV = maxV, minV
	}
	return intRange{minV, maxV}, nil
}

// parseRangeNumber is strconv.Atoi without the range error, on which Atoi returns
// the nearest int. lx: SPEC 220.
func parseRangeNumber(raw string) (int, error) {
	value, err := strconv.Atoi(raw)
	if errors.Is(err, strconv.ErrRange) {
		return value, nil
	}
	return value, err
}

// applyMeta writes the session id and (for packet-up) the sequence number onto the
// request per the configured placements. The base path has already been set on
// u.Path by the caller. For path placement, session id is the FIRST appended
// segment and seq the SECOND — the order is load-bearing (the server reads path
// segments positionally). seqStr == "" means "no seq" (stream modes).
//
// applyMeta mutates the request URL (path/query) and headers/cookies in place; the
// final path is written to request.URL.Path.
func (c *Client) applyMeta(request *http.Request, basePath, sessionID, seqStr string) {
	m := &c.meta
	// Xray/NekoBox normalize the CONFIGURED path to end in "/" whenever session or
	// seq live in the path (GetNormalizedPath), and the server prefix-matches every
	// request against that normalized path. Trimming the slash made stream-one
	// request "<path>" against a server expecting "<path>/" — no prefix match, 404,
	// and the dial hung until timeout (lx: SPEC 043, wire-reproduced). The same
	// rule covers every request (lx: SPEC 142): with the session off the path and
	// the seq on it, the download GET of "/up" missed the server's "/up/" the
	// same way, while session-in-path requests always got the slash from
	// appendPathSegment. Off-path placements keep the configured path verbatim
	// (SPEC 002 §9: a reverse proxy's `location /upload/` 301s a bare "/upload").
	path := normalizedBasePath(basePath, m)

	// session id — an empty sessionID (stream-one) emits no session metadata.
	if sessionID != "" {
		switch m.sessionPlacement {
		case placementPath:
			path = appendPathSegment(path, sessionID)
		case placementQuery:
			setQuery(request.URL, m.sessionKey, sessionID)
		case placementHeader:
			request.Header.Set(m.sessionKey, sessionID)
		case placementCookie:
			request.AddCookie(&http.Cookie{Name: m.sessionKey, Value: sessionID, Path: "/"})
		}
	}

	// seq (packet-up only)
	if seqStr != "" {
		switch m.seqPlacement {
		case placementPath:
			path = appendPathSegment(path, seqStr)
		case placementQuery:
			setQuery(request.URL, m.seqKey, seqStr)
		case placementHeader:
			request.Header.Set(m.seqKey, seqStr)
		case placementCookie:
			request.AddCookie(&http.Cookie{Name: m.seqKey, Value: seqStr, Path: "/"})
		}
	}

	request.URL.Path = path
}

// applyUplinkData attaches a packet-up upload payload to a request per
// uplink_data_placement:
//   - body / auto: the raw payload is the request body (Content-Length set, no
//     Content-Type, as Xray). On the client "auto" == body.
//   - header / cookie: the payload is base64.RawURLEncoding-encoded and sliced into
//     chunks sized by uplink_chunk_size; each chunk i becomes header "<key>-<i>" or
//     cookie "<key>_<i>" (i ascending from 0). No request body.
func (c *Client) applyUplinkData(request *http.Request, payload []byte) {
	m := &c.meta
	switch m.uplinkDataPlacement {
	case placementHeader:
		for i, chunk := range chunkEncoded(payload, m.uplinkChunkSize) {
			request.Header.Set(fmt.Sprintf("%s-%d", m.uplinkDataKey, i), chunk)
		}
	case placementCookie:
		for i, chunk := range chunkEncoded(payload, m.uplinkChunkSize) {
			request.AddCookie(&http.Cookie{Name: fmt.Sprintf("%s_%d", m.uplinkDataKey, i), Value: chunk, Path: "/"})
		}
	default: // body / auto
		// No Content-Type: Xray's FillPacketRequest sets none on a packet-up
		// POST, and the body type was one more byte-level difference from it on
		// the wire (lx: SPEC 142).
		request.Body = readCloser{&byteReader{data: payload}}
		request.ContentLength = int64(len(payload))
		// lx: SPEC 076 — the payload is a bounded slice we own, so hand http2 a
		// replay: with GetBody set the transport silently retries the POST on a
		// fresh connection after a graceful GOAWAY instead of surfacing "cannot
		// retry err ... after Request.Body was written" and killing the session
		// (observed in the issue #14 field logs).
		request.GetBody = func() (io.ReadCloser, error) {
			return readCloser{&byteReader{data: payload}}, nil
		}
	}
}

// chunkEncoded base64.RawURLEncoding-encodes the payload and splits the encoded
// string into chunks. Each chunk takes a random size in the configured range,
// capped by the remaining length; the server re-joins chunks blindly so any valid
// split works.
func chunkEncoded(payload []byte, size intRange) []string {
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	var chunks []string
	for len(encoded) > 0 {
		n := size.rand()
		if n <= 0 || n > len(encoded) {
			n = len(encoded)
		}
		chunks = append(chunks, encoded[:n])
		encoded = encoded[n:]
	}
	return chunks
}

// timeNow is a small indirection over time.Now to keep the throttle logic and
// the XMUX age-based eviction (SPECS/TASKS/059) testable without sleeping.
var timeNow = time.Now

// normalizedBasePath is Xray's GetNormalizedPath: the configured path ends in
// "/" when session or seq are placed in the path (the server prefix-matches
// every request against that form), and is left alone otherwise — non-path
// placements keep the configured path verbatim, trailing slash included
// (SPEC 002 §9). An empty path is the root. lx: SPEC 043, 142.
func normalizedBasePath(path string, m *metaConfig) string {
	if path == "" {
		return "/"
	}
	if m.sessionPlacement != placementPath && m.seqPlacement != placementPath {
		return path
	}
	if !strings.HasSuffix(path, "/") {
		return path + "/"
	}
	return path
}

// appendPathSegment joins a "/"-separated segment onto a path, inserting exactly one
// separator. Mirrors Xray's appendToPath.
func appendPathSegment(path, seg string) string {
	if strings.HasSuffix(path, "/") {
		return path + seg
	}
	return path + "/" + seg
}

// setQuery adds key=value to the URL's RawQuery, preserving any existing params.
func setQuery(u *url.URL, key, value string) {
	q := u.Query()
	q.Set(key, value)
	u.RawQuery = q.Encode()
}
