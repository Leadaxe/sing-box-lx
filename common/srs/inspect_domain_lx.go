package srs

import (
	"container/heap"
	"math/bits"
	"sort"
	"unicode/utf8"
	"unsafe"

	"github.com/sagernet/sing/common/domain"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 174 — the rule-set viewer walks the compressed domain set as a
// stream instead of calling domain.Matcher.Dump(), which builds a map of every
// key (hundreds of megabytes on a set of 1.6M suffixes). sing does not export
// the set, so it is read through a mirror of its layout, the way this package
// already reads netipx.IPSet through myIPSet. TestLXDomainSetMirror fails when
// sing changes the layout.

type lxMatcherMirror struct {
	set *lxSetMirror
}

type lxSetMirror struct {
	leaves, labelBitmap []uint64
	labels              []byte
	ranks, selects      []int32
	storage             any // 1.15: sing keeps the mapping of an mmap-ed set here
}

const (
	lxPrefixLabel = '\r'
	lxRootLabel   = '\n'
	lxSuffixLabel = '\b'
)

func lxDomainSet(matcher *domain.Matcher) *lxSetMirror {
	if matcher == nil {
		return nil
	}
	return (*lxMatcherMirror)(unsafe.Pointer(matcher)).set
}

func lxAdGuardSet(matcher *domain.AdGuardMatcher) *lxSetMirror {
	if matcher == nil {
		return nil
	}
	return (*lxMatcherMirror)(unsafe.Pointer(matcher)).set
}

type lxTrieFrame struct {
	nodeID, bmIdx int
	leaf          bool
}

func (s *lxSetMirror) bit(bitmap []uint64, index int) bool {
	return bitmap[index>>6]&(1<<uint(index&63)) != 0
}

// countZeros is the number of zero bits in labelBitmap[0:index).
func (s *lxSetMirror) countZeros(index int) int {
	word := index >> 6
	ones := int(s.ranks[word])
	if offset := uint(index & 63); offset > 0 {
		ones += bits.OnesCount64(s.labelBitmap[word] & (1<<offset - 1))
	}
	return index - ones
}

// selectOne is the position of the one bit number index, counted from zero.
func (s *lxSetMirror) selectOne(index int) int {
	wordCount := len(s.labelBitmap)
	word := sort.Search(wordCount, func(i int) bool {
		return int(s.ranks[i+1]) > index
	})
	value := s.labelBitmap[word]
	for range index - int(s.ranks[word]) {
		value &= value - 1
	}
	if value == 0 {
		panic("lx: malformed succinct set")
	}
	return word<<6 + bits.TrailingZeros64(value)
}

func (s *lxSetMirror) child(parent lxTrieFrame, bmIdx int) lxTrieFrame {
	nodeID := s.countZeros(bmIdx + 1)
	return lxTrieFrame{
		nodeID: nodeID,
		bmIdx:  s.selectOne(nodeID-1) + 1,
		leaf:   s.bit(s.leaves, nodeID),
	}
}

// hasLeafPath reports whether the two labels lead from the node to a key.
func (s *lxSetMirror) hasLeafPath(node lxTrieFrame, first, second byte) bool {
	for bmIdx := node.bmIdx; !s.bit(s.labelBitmap, bmIdx); bmIdx++ {
		if s.labels[bmIdx-node.nodeID] != first {
			continue
		}
		middle := s.child(node, bmIdx)
		for nextIdx := middle.bmIdx; !s.bit(s.labelBitmap, nextIdx); nextIdx++ {
			if s.labels[nextIdx-middle.nodeID] == second {
				return s.child(middle, nextIdx).leaf
			}
		}
		return false
	}
	return false
}

// walk calls visit for every key of the set in the order of the trie. The key
// is the stored (reversed) form and is only valid during the call; stack[i] is
// the node of key[:i].
func (s *lxSetMirror) walk(visit func(key []byte, stack []lxTrieFrame)) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = E.New("malformed domain set")
		}
	}()
	if len(s.labelBitmap) == 0 || len(s.ranks) != len(s.labelBitmap)+1 || len(s.leaves) == 0 {
		return E.New("malformed domain set")
	}
	stepLimit := len(s.labelBitmap)<<7 + 16
	var key []byte
	stack := []lxTrieFrame{{leaf: s.bit(s.leaves, 0)}}
	if stack[0].leaf {
		visit(key, stack)
	}
	for steps := 0; len(stack) > 0; steps++ {
		if steps > stepLimit {
			return E.New("malformed domain set")
		}
		top := &stack[len(stack)-1]
		if s.bit(s.labelBitmap, top.bmIdx) {
			stack = stack[:len(stack)-1]
			if len(stack) > 0 {
				key = key[:len(key)-1]
				stack[len(stack)-1].bmIdx++
			}
			continue
		}
		key = append(key, s.labels[top.bmIdx-top.nodeID])
		next := s.child(*top, top.bmIdx)
		stack = append(stack, next)
		if next.leaf {
			visit(key, stack)
		}
	}
	return nil
}

// lxReverse turns a stored key back into the domain, rune by rune, into
// buffer.
func lxReverse(key []byte, buffer []byte) []byte {
	length := len(key)
	if cap(buffer) < length {
		buffer = make([]byte, length)
	}
	buffer = buffer[:length]
	for index := 0; index < length; {
		r, size := utf8.DecodeRune(key[index:])
		index += size
		utf8.EncodeRune(buffer[length-index:], r)
	}
	return buffer
}

// lxSmallest counts every value and keeps the limit smallest ones.
type lxSmallest struct {
	limit  int
	total  int
	values lxMaxHeap
}

type lxMaxHeap []string

func (h lxMaxHeap) Len() int           { return len(h) }
func (h lxMaxHeap) Less(i, j int) bool { return h[i] > h[j] }
func (h lxMaxHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *lxMaxHeap) Push(value any)    { *h = append(*h, value.(string)) }
func (h *lxMaxHeap) Pop() any {
	old := *h
	value := old[len(old)-1]
	*h = old[:len(old)-1]
	return value
}

func (c *lxSmallest) add(value []byte) {
	c.total++
	if c.limit <= 0 {
		return
	}
	if len(c.values) < c.limit {
		heap.Push(&c.values, string(value))
		return
	}
	if string(value) < c.values[0] {
		c.values[0] = string(value)
		heap.Fix(&c.values, 0)
	}
}

func (c *lxSmallest) sorted() []string {
	result := []string(c.values)
	sort.Strings(result)
	return result
}

// lxFirst counts every value and keeps the first limit ones.
type lxFirst struct {
	limit  int
	total  int
	values []string
}

func (c *lxFirst) add(value string) {
	c.total++
	if len(c.values) < c.limit {
		c.values = append(c.values, value)
	}
}

// lxWalkDomains gives what domain.Matcher.Dump() gives, counted in full and
// cut to the limit smallest values of each list.
func lxWalkDomains(set *lxSetMirror, limit int) (domains, suffixes *lxSmallest, err error) {
	domains = &lxSmallest{limit: limit}
	suffixes = &lxSmallest{limit: limit}
	var buffer []byte
	err = set.walk(func(key []byte, stack []lxTrieFrame) {
		length := len(key)
		if length == 0 {
			return
		}
		switch key[length-1] {
		case lxRootLabel:
			buffer = lxReverse(key[:length-1], buffer)
			suffixes.add(buffer)
		case lxPrefixLabel:
			raw := key[:length-1]
			// ".example.com" stored next to the domain "example.com" is the
			// legacy (version 1) form of the suffix "example.com".
			if rawLength := len(raw); rawLength > 1 && raw[rawLength-1] == '.' {
				rest := raw[:rawLength-1]
				first := rest[len(rest)-1]
				if stack[len(rest)].leaf && first != lxPrefixLabel && first != lxRootLabel {
					raw = rest
				}
			}
			buffer = lxReverse(raw, buffer)
			suffixes.add(buffer)
		default:
			if set.hasLeafPath(stack[length], '.', lxPrefixLabel) {
				return
			}
			buffer = lxReverse(key, buffer)
			domains.add(buffer)
		}
	})
	return
}

// lxWalkAdGuard gives what domain.AdGuardMatcher.Dump() gives, counted in
// full and cut to the first limit lines.
func lxWalkAdGuard(set *lxSetMirror, limit int) (lines *lxFirst, err error) {
	lines = &lxFirst{limit: limit}
	var buffer []byte
	err = set.walk(func(key []byte, stack []lxTrieFrame) {
		if len(key) == 0 {
			return
		}
		if len(lines.values) >= lines.limit {
			lines.total++
			return
		}
		buffer = lxReverse(key, buffer)
		rule := buffer
		var isSuffix, hasStart, hasEnd bool
		switch rule[0] {
		case lxPrefixLabel:
			rule = rule[1:]
		case lxRootLabel:
			rule = rule[1:]
			isSuffix = true
		default:
			hasStart = true
		}
		if len(rule) > 0 && rule[len(rule)-1] == lxSuffixLabel {
			rule = rule[:len(rule)-1]
		} else {
			hasEnd = true
		}
		line := string(rule)
		if isSuffix {
			line = "||" + line
		} else if hasStart {
			line = "|" + line
		}
		if hasEnd {
			line += "^"
		}
		lines.add(line)
	})
	return
}
