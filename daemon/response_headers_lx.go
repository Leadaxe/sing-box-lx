//go:build with_lx_command

package daemon

import (
	"net/http"
	"sort"
)

// responseHeadersBudget bounds the response headers handed to the client
// (SPEC 058 §2.4): the sum of name and value lengths over the final response
// and every redirect hop. Fixed, not a request field.
const responseHeadersBudget = 16 * 1024

// responseHeaderPairs flattens a header map into pairs: names sorted, repeated
// values of one name as separate pairs in arrival order. The arrival order of
// different names is not recoverable — net/http keeps a map, and HTTP/2 does
// not preserve it either.
func responseHeaderPairs(header http.Header) []*HttpHeaderPair {
	if len(header) == 0 {
		return nil
	}
	names := make([]string, 0, len(header))
	for name := range header {
		names = append(names, name)
	}
	sort.Strings(names)
	var pairs []*HttpHeaderPair
	for _, name := range names {
		for _, value := range header[name] {
			pairs = append(pairs, &HttpHeaderPair{Key: name, Value: value})
		}
	}
	return pairs
}

// headerBudget hands out the shared header budget. Pairs are kept whole: a pair
// that does not fit is skipped, the following ones still get their chance (one
// large Content-Security-Policy must not hide Location or Server), and the
// response is marked truncated.
type headerBudget struct {
	left      int
	truncated bool
}

func newHeaderBudget() *headerBudget {
	return &headerBudget{left: responseHeadersBudget}
}

func (b *headerBudget) take(pairs []*HttpHeaderPair) []*HttpHeaderPair {
	var kept []*HttpHeaderPair
	for _, pair := range pairs {
		size := len(pair.Key) + len(pair.Value)
		if size > b.left {
			b.truncated = true
			continue
		}
		b.left -= size
		kept = append(kept, pair)
	}
	return kept
}
