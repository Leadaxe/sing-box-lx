package sniff

// lx: SPEC 222 — Mainline DHT (KRPC over BEP 5) sniffer. DHT is the peer
// discovery of BitTorrent and shares the client's UDP port with uTP, so the
// datagram is named `bittorrent`, like the upstream TCP handshake, uTP and
// UDP tracker sniffers; there is no separate protocol name. A KRPC message is
// a bencoded dictionary carried in one UDP datagram:
//
//	request  d1:ad2:id20:...e1:q<method>1:t<txid>1:y1:qe
//	response d1:rd2:id20:...e1:t<txid>1:y1:re
//	error    d1:eli<code>e<message>e1:t<txid>1:y1:ee
//
// The check parses the whole packet as bencode (no allocations, no regexp),
// rejects trailing bytes and requires the KRPC envelope: non-empty `t`, `y`
// equal to q/r/e, and for q/r the argument/result dictionary with a 20-byte
// `id`; for q also the method name `q`; for e the two-element error list
// (integer code, byte-string message). Real DHT packets have an id in a/r,
// which separates KRPC from other bencoded UDP (for example tracker responses)
// without a method whitelist.

import (
	"context"
	"os"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
)

const (
	dhtMaxDepth     = 16
	dhtIDLength     = 20
	dhtTypeRequest  = 'q'
	dhtTypeResponse = 'r'
	dhtTypeError    = 'e'
)

type dhtField struct {
	present bool
	start   int
	end     int
}

// DHT detects a Mainline DHT KRPC datagram (BEP 5) and names it bittorrent.
func DHT(_ context.Context, metadata *adapter.InboundContext, packet []byte) error {
	if len(packet) < 2 || packet[0] != 'd' {
		return os.ErrInvalid
	}
	var t, y, a, q, r, e dhtField
	pos := 1
	for {
		if pos >= len(packet) {
			return os.ErrInvalid
		}
		if packet[pos] == 'e' {
			pos++
			break
		}
		key, next, ok := dhtParseBytes(packet, pos)
		if !ok || next >= len(packet) {
			return os.ErrInvalid
		}
		valueEnd, ok := dhtSkipValue(packet, next, 2)
		if !ok {
			return os.ErrInvalid
		}
		var field *dhtField
		switch {
		case dhtKeyEqual(key, "t"):
			field = &t
		case dhtKeyEqual(key, "y"):
			field = &y
		case dhtKeyEqual(key, "a"):
			field = &a
		case dhtKeyEqual(key, "q"):
			field = &q
		case dhtKeyEqual(key, "r"):
			field = &r
		case dhtKeyEqual(key, "e"):
			field = &e
		}
		if field != nil {
			if field.present {
				return os.ErrInvalid // duplicate top-level key
			}
			field.present = true
			field.start = next
			field.end = valueEnd
		}
		pos = valueEnd
	}
	if pos != len(packet) {
		return os.ErrInvalid // trailing bytes
	}
	tValue, ok := dhtStringField(packet, t)
	if !ok || len(tValue) == 0 {
		return os.ErrInvalid
	}
	yValue, ok := dhtStringField(packet, y)
	if !ok || len(yValue) != 1 {
		return os.ErrInvalid
	}
	switch yValue[0] {
	case dhtTypeRequest:
		qValue, ok := dhtStringField(packet, q)
		if !ok || len(qValue) == 0 || !dhtDictHasID(packet, a) {
			return os.ErrInvalid
		}
	case dhtTypeResponse:
		if !dhtDictHasID(packet, r) {
			return os.ErrInvalid
		}
	case dhtTypeError:
		if !dhtErrorList(packet, e) {
			return os.ErrInvalid
		}
	default:
		return os.ErrInvalid
	}
	metadata.Protocol = C.ProtocolBitTorrent
	return nil
}

func dhtKeyEqual(key []byte, name string) bool {
	if len(key) != len(name) {
		return false
	}
	for i := range key {
		if key[i] != name[i] {
			return false
		}
	}
	return true
}

// dhtStringField returns a field payload when the field is exactly one
// bencoded byte string.
func dhtStringField(packet []byte, field dhtField) ([]byte, bool) {
	if !field.present || field.start >= field.end {
		return nil, false
	}
	value, end, ok := dhtParseBytes(packet, field.start)
	if !ok || end != field.end {
		return nil, false
	}
	return value, true
}

// dhtErrorList checks the BEP 5 error value: a two-element list of an integer
// code and a byte-string message.
func dhtErrorList(packet []byte, field dhtField) bool {
	if !field.present || field.start >= field.end || packet[field.start] != 'l' {
		return false
	}
	pos := field.start + 1
	if pos >= field.end || packet[pos] != 'i' {
		return false
	}
	next, ok := dhtSkipInt(packet, pos)
	if !ok || next >= field.end-1 {
		return false
	}
	_, next, ok = dhtParseBytes(packet, next)
	if !ok || next != field.end-1 || packet[next] != 'e' {
		return false
	}
	return true
}

// dhtDictHasID checks that the field is a bencoded dictionary with exactly one
// 20-byte `id` value, regardless of the key order.
func dhtDictHasID(packet []byte, field dhtField) bool {
	if !field.present || field.start >= field.end || packet[field.start] != 'd' {
		return false
	}
	pos := field.start + 1
	foundID := false
	for {
		if pos >= field.end {
			return false
		}
		if packet[pos] == 'e' {
			return foundID && pos+1 == field.end
		}
		key, next, ok := dhtParseBytes(packet, pos)
		if !ok || next >= field.end {
			return false
		}
		valueEnd, ok := dhtSkipValue(packet, next, 3)
		if !ok || valueEnd > field.end {
			return false
		}
		if dhtKeyEqual(key, "id") {
			if foundID {
				return false
			}
			value, end, ok := dhtParseBytes(packet, next)
			if !ok || end != valueEnd || len(value) != dhtIDLength {
				return false
			}
			foundID = true
		}
		pos = valueEnd
	}
}

// dhtParseBytes parses a bencoded byte string at pos and returns its payload
// and the position after it. Length prefixes are bounded by the packet size.
func dhtParseBytes(packet []byte, pos int) (value []byte, next int, ok bool) {
	if pos >= len(packet) || packet[pos] < '0' || packet[pos] > '9' {
		return nil, 0, false
	}
	p := pos
	length := 0
	if packet[p] == '0' {
		p++ // canonical zero length
	} else {
		for p < len(packet) && packet[p] >= '0' && packet[p] <= '9' {
			d := int(packet[p] - '0')
			if length > len(packet)/10 {
				return nil, 0, false
			}
			length = length*10 + d
			if length > len(packet) {
				return nil, 0, false
			}
			p++
		}
	}
	if p >= len(packet) || packet[p] != ':' {
		return nil, 0, false
	}
	p++
	if length > len(packet)-p {
		return nil, 0, false
	}
	end := p + length
	return packet[p:end], end, true
}

// dhtSkipValue validates and skips one bencoded value without allocating.
func dhtSkipValue(packet []byte, pos, depth int) (int, bool) {
	if pos >= len(packet) || depth > dhtMaxDepth {
		return 0, false
	}
	switch c := packet[pos]; {
	case c == 'i':
		return dhtSkipInt(packet, pos)
	case c == 'l':
		pos++
		for {
			if pos >= len(packet) {
				return 0, false
			}
			if packet[pos] == 'e' {
				return pos + 1, true
			}
			next, ok := dhtSkipValue(packet, pos, depth+1)
			if !ok {
				return 0, false
			}
			pos = next
		}
	case c == 'd':
		pos++
		for {
			if pos >= len(packet) {
				return 0, false
			}
			if packet[pos] == 'e' {
				return pos + 1, true
			}
			_, next, ok := dhtParseBytes(packet, pos)
			if !ok || next >= len(packet) {
				return 0, false
			}
			next, ok = dhtSkipValue(packet, next, depth+1)
			if !ok {
				return 0, false
			}
			pos = next
		}
	case c >= '0' && c <= '9':
		_, next, ok := dhtParseBytes(packet, pos)
		if !ok {
			return 0, false
		}
		return next, true
	default:
		return 0, false
	}
}

func dhtSkipInt(packet []byte, pos int) (int, bool) {
	p := pos + 1
	if p >= len(packet) {
		return 0, false
	}
	negative := false
	if packet[p] == '-' {
		negative = true
		p++
		if p >= len(packet) {
			return 0, false
		}
	}
	if packet[p] < '0' || packet[p] > '9' {
		return 0, false
	}
	if packet[p] == '0' {
		p++
		if negative {
			return 0, false // -0 is not canonical bencode
		}
		if p < len(packet) && packet[p] >= '0' && packet[p] <= '9' {
			return 0, false // leading zero
		}
	} else {
		for p < len(packet) && packet[p] >= '0' && packet[p] <= '9' {
			p++
		}
	}
	if p >= len(packet) || packet[p] != 'e' {
		return 0, false
	}
	return p + 1, true
}
