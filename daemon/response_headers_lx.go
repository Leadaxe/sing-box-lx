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

// headerBudget hands out the shared header budget. Pairs are kept whole: the
// first pair that does not fit ends its list, and the list is marked truncated.
type headerBudget struct {
	left      int
	truncated bool
}

func newHeaderBudget() *headerBudget {
	return &headerBudget{left: responseHeadersBudget}
}

func (b *headerBudget) take(pairs []*HttpHeaderPair) []*HttpHeaderPair {
	for i, pair := range pairs {
		size := len(pair.Key) + len(pair.Value)
		if size > b.left {
			b.truncated = true
			b.left = 0
			if i == 0 {
				return nil
			}
			return pairs[:i]
		}
		b.left -= size
	}
	return pairs
}
