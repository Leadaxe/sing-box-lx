package sniff_test

import (
	"context"
	"math/rand"
	"os"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"

	"github.com/stretchr/testify/require"
)

// ---- bencode builders for KRPC vectors (SPEC 222) --------------------------

func dhtBStr(s string) []byte { return dhtBStrBytes([]byte(s)) }

func dhtBStrBytes(b []byte) []byte {
	return append([]byte(dhtItoa(len(b))+":"), b...)
}

func dhtBInt(v int) []byte {
	neg := ""
	if v < 0 {
		neg = "-"
		v = -v
	}
	return []byte("i" + neg + dhtItoa(v) + "e")
}

func dhtBList(items ...[]byte) []byte {
	out := []byte{'l'}
	for _, item := range items {
		out = append(out, item...)
	}
	return append(out, 'e')
}

// dhtBMap takes key, value, key, value, ... and emits a bencode dictionary.
// It does not sort keys: the tests exercise arbitrary key order.
func dhtBMap(pairs ...[]byte) []byte {
	out := []byte{'d'}
	for _, pair := range pairs {
		out = append(out, pair...)
	}
	return append(out, 'e')
}

func dhtItoa(v int) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}

func dhtID(seed byte) []byte {
	id := make([]byte, 20)
	for i := range id {
		id[i] = seed + byte(i)
	}
	return id
}

func dhtPingQuery() []byte {
	return dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("ping"),
		dhtBStr("a"), dhtBMap(dhtBStr("id"), dhtBStrBytes(dhtID(1))),
	)
}

func dhtFindNodeQuery() []byte {
	return dhtBMap(
		dhtBStr("a"), dhtBMap(
			dhtBStr("id"), dhtBStrBytes(dhtID(2)),
			dhtBStr("target"), dhtBStrBytes(dhtID(3)),
		),
		dhtBStr("q"), dhtBStr("find_node"),
		dhtBStr("t"), dhtBStr("bb"),
		dhtBStr("y"), dhtBStr("q"),
	)
}

func dhtGetPeersQuery() []byte {
	return dhtBMap(
		dhtBStr("t"), dhtBStr("cc"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("get_peers"),
		dhtBStr("a"), dhtBMap(
			dhtBStr("id"), dhtBStrBytes(dhtID(4)),
			dhtBStr("info_hash"), dhtBStrBytes(dhtID(5)),
		),
	)
}

func dhtAnnouncePeerQuery() []byte {
	return dhtBMap(
		dhtBStr("t"), dhtBStr("dd"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("announce_peer"),
		dhtBStr("a"), dhtBMap(
			dhtBStr("id"), dhtBStrBytes(dhtID(6)),
			dhtBStr("info_hash"), dhtBStrBytes(dhtID(7)),
			dhtBStr("port"), dhtBInt(6881),
			dhtBStr("token"), dhtBStr("tok"),
			dhtBStr("implied_port"), dhtBInt(0),
		),
	)
}

func dhtPingResponse() []byte {
	return dhtBMap(
		dhtBStr("t"), dhtBStr("ee"),
		dhtBStr("y"), dhtBStr("r"),
		dhtBStr("r"), dhtBMap(dhtBStr("id"), dhtBStrBytes(dhtID(8))),
	)
}

func dhtGetPeersResponseValues() []byte {
	peer := append([]byte{127, 0, 0, 1}, 0x1b, 0x39) // port 6881
	return dhtBMap(
		dhtBStr("t"), dhtBStr("ff"),
		dhtBStr("y"), dhtBStr("r"),
		dhtBStr("r"), dhtBMap(
			dhtBStr("id"), dhtBStrBytes(dhtID(9)),
			dhtBStr("token"), dhtBStr("tok"),
			dhtBStr("values"), dhtBList(dhtBStrBytes(peer), dhtBStrBytes(peer)),
		),
	)
}

func dhtGetPeersResponseNodes() []byte {
	return dhtBMap(
		dhtBStr("t"), dhtBStr("gg"),
		dhtBStr("y"), dhtBStr("r"),
		dhtBStr("r"), dhtBMap(
			dhtBStr("id"), dhtBStrBytes(dhtID(10)),
			dhtBStr("nodes"), dhtBStrBytes(make([]byte, 26)),
		),
	)
}

func dhtError() []byte {
	return dhtBMap(
		dhtBStr("t"), dhtBStr("hh"),
		dhtBStr("y"), dhtBStr("e"),
		dhtBStr("e"), dhtBList(dhtBInt(201), dhtBStr("Generic Error")),
	)
}

func dhtWithExtra() []byte {
	return dhtBMap(
		dhtBStr("ip"), dhtBStrBytes([]byte{1, 2, 3, 4}),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("t"), dhtBStr("ii"),
		dhtBStr("q"), dhtBStr("custom_method"),
		dhtBStr("a"), dhtBMap(
			dhtBStr("target"), dhtBStrBytes(dhtID(11)),
			dhtBStr("id"), dhtBStrBytes(dhtID(12)),
		),
	)
}

func dhtPositiveVectors() map[string][]byte {
	return map[string][]byte{
		"ping":                dhtPingQuery(),
		"find_node":           dhtFindNodeQuery(),
		"get_peers":           dhtGetPeersQuery(),
		"announce_peer":       dhtAnnouncePeerQuery(),
		"response-ping":       dhtPingResponse(),
		"response-values":     dhtGetPeersResponseValues(),
		"response-nodes":      dhtGetPeersResponseNodes(),
		"error":               dhtError(),
		"extra-key-and-order": dhtWithExtra(),
	}
}

func TestSniffDHT(t *testing.T) {
	t.Parallel()
	for name, pkt := range dhtPositiveVectors() {
		var m adapter.InboundContext
		require.NoError(t, sniff.DHT(context.TODO(), &m, pkt), name)
		require.Equal(t, C.ProtocolBitTorrent, m.Protocol, name)
	}
}

func TestSniffNotDHT(t *testing.T) {
	t.Parallel()
	valid := dhtPingQuery()

	missingT := dhtBMap(
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("ping"),
		dhtBStr("a"), dhtBMap(dhtBStr("id"), dhtBStrBytes(dhtID(1))),
	)
	emptyT := dhtBMap(
		dhtBStr("t"), dhtBStr(""),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("ping"),
		dhtBStr("a"), dhtBMap(dhtBStr("id"), dhtBStrBytes(dhtID(1))),
	)
	badY := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("x"),
	)
	longY := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("qq"),
	)
	missingA := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("ping"),
	)
	missingQ := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("a"), dhtBMap(dhtBStr("id"), dhtBStrBytes(dhtID(1))),
	)
	emptyQ := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr(""),
		dhtBStr("a"), dhtBMap(dhtBStr("id"), dhtBStrBytes(dhtID(1))),
	)
	intQ := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBInt(1),
		dhtBStr("a"), dhtBMap(dhtBStr("id"), dhtBStrBytes(dhtID(1))),
	)
	listA := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("ping"),
		dhtBStr("a"), dhtBList(dhtBStr("id")),
	)
	noIDRequest := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("ping"),
		dhtBStr("a"), dhtBMap(dhtBStr("target"), dhtBStrBytes(dhtID(1))),
	)
	shortID := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("ping"),
		dhtBStr("a"), dhtBMap(dhtBStr("id"), dhtBStrBytes(dhtID(1)[:19])),
	)
	longID := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("ping"),
		dhtBStr("a"), dhtBMap(dhtBStr("id"), dhtBStrBytes(append(dhtID(1), 1))),
	)
	duplicateID := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("q"),
		dhtBStr("q"), dhtBStr("ping"),
		dhtBStr("a"), dhtBMap(
			dhtBStr("id"), dhtBStrBytes(dhtID(1)),
			dhtBStr("id"), dhtBStrBytes(dhtID(2)),
		),
	)
	missingR := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("r"),
	)
	listR := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("r"),
		dhtBStr("r"), dhtBList(dhtBStr("id")),
	)
	noIDResponse := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("r"),
		dhtBStr("r"), dhtBMap(dhtBStr("token"), dhtBStr("x")),
	)
	missingE := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("e"),
	)
	dictE := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("e"),
		dhtBStr("e"), dhtBMap(dhtBStr("code"), dhtBInt(201)),
	)
	stringE := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("e"),
		dhtBStr("e"), dhtBStr("bad"),
	)
	emptyListE := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("e"),
		dhtBStr("e"), dhtBList(),
	)
	shortListE := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("e"),
		dhtBStr("e"), dhtBList(dhtBInt(201)),
	)
	stringCodeE := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("e"),
		dhtBStr("e"), dhtBList(dhtBStr("201"), dhtBStr("fail")),
	)
	stringMessageE := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("e"),
		dhtBStr("e"), dhtBList(dhtBInt(201), dhtBInt(1)),
	)
	longListE := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("y"), dhtBStr("e"),
		dhtBStr("e"), dhtBList(dhtBInt(201), dhtBStr("fail"), dhtBInt(1)),
	)
	duplicateT := dhtBMap(
		dhtBStr("t"), dhtBStr("aa"),
		dhtBStr("t"), dhtBStr("bb"),
		dhtBStr("y"), dhtBStr("r"),
		dhtBStr("r"), dhtBMap(dhtBStr("id"), dhtBStrBytes(dhtID(1))),
	)
	deep := []byte("d1:t2:aa1:y1:r1:rd2:id20:aaaaaaaaaaaaaaaaaaaae1:x")
	for range 20 {
		deep = append(deep, 'l')
	}
	deep = append(deep, 'e')
	for range 20 {
		deep = append(deep, 'e')
	}
	deep = append(deep, 'e')

	for name, pkt := range map[string][]byte{
		"empty":            {},
		"one-byte":         {'d'},
		"not-dict":         []byte("i123e"),
		"string":           []byte("3:abc"),
		"list":             dhtBList(dhtBStr("x")),
		"tracker-response": []byte("d8:intervali1800e5:peers6:abcdef12:tracker id1:xe"),
		"tracker-minimal":  dhtBMap(dhtBStr("interval"), dhtBInt(1800), dhtBStr("peers"), dhtBStr("abcdef")),
		"random-after-d":   []byte("d not bencode at all"),
		"missing-t":        missingT,
		"empty-t":          emptyT,
		"bad-y":            badY,
		"long-y":           longY,
		"missing-a":        missingA,
		"missing-q":        missingQ,
		"empty-q":          emptyQ,
		"int-q":            intQ,
		"list-a":           listA,
		"request-no-id":    noIDRequest,
		"short-id":         shortID,
		"long-id":          longID,
		"duplicate-id":     duplicateID,
		"missing-r":        missingR,
		"list-r":           listR,
		"response-no-id":   noIDResponse,
		"missing-e":        missingE,
		"dict-e":           dictE,
		"string-e":         stringE,
		"empty-list-e":     emptyListE,
		"short-list-e":     shortListE,
		"string-code-e":    stringCodeE,
		"string-message-e": stringMessageE,
		"long-list-e":      longListE,
		"duplicate-t":      duplicateT,
		"trailing-byte":    append(append([]byte{}, valid...), 0),
		"trailing-dict":    append(append([]byte{}, valid...), dhtPingResponse()...),
		"truncated-dict":   valid[:len(valid)-1],
		"missing-colon":    []byte("d1:t2aa1:y1:q1:q4:ping1:ad2:id20:aaaaaaaaaaaaaaaaaaaae"),
		"length-overflow":  []byte("d1:t9999:aa1:y1:qe"),
		"leading-zero-len": []byte("d1:t02:aa1:y1:qe"),
		"bad-int":          []byte("d1:t2:aa1:y1:qi1x1:ed2:id20:aaaaaaaaaaaaaaaaaaaae"),
		"negative-zero":    []byte("d1:t2:aa1:y1:qi-0e1:q1:qe1:ad2:id20:aaaaaaaaaaaaaaaaaaaae"),
		"nested-unclosed":  []byte("d1:t2:aa1:y1:r1:rd2:id20:aaaaaaaaaaaaaaaaaaaa1:xl1:iee"),
		"too-deep":         deep,
	} {
		var m adapter.InboundContext
		err := sniff.DHT(context.TODO(), &m, pkt)
		require.ErrorIs(t, err, os.ErrInvalid, name)
		require.Empty(t, m.Protocol, name)
	}
}

// Every prefix of a valid KRPC datagram is rejected without a panic: UDP
// sniffers see the datagram whole (P4 of FEATURE 016).
func TestSniffDHTTruncated(t *testing.T) {
	t.Parallel()
	for name, pkt := range dhtPositiveVectors() {
		for cut := range pkt {
			var m adapter.InboundContext
			require.ErrorIs(t, sniff.DHT(context.TODO(), &m, pkt[:cut]), os.ErrInvalid, "%s[:%d]", name, cut)
			require.Empty(t, m.Protocol, "%s[:%d]", name, cut)
		}
	}
}

func TestSniffDHTRandomData(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewSource(212))
	packet := make([]byte, 256)
	for range 100000 {
		n := 1 + random.Intn(len(packet))
		pkt := packet[:n]
		random.Read(pkt)
		pkt[0] = 'd'
		var m adapter.InboundContext
		if sniff.DHT(context.TODO(), &m, pkt) == nil {
			t.Fatalf("random packet named dht: %x", pkt)
		}
	}
}

// The hot path parses bytes in place: no allocations per datagram on any
// KRPC branch (request, response and error).
func TestSniffDHTNoAlloc(t *testing.T) {
	for name, pkt := range dhtPositiveVectors() {
		var m adapter.InboundContext
		allocs := testing.AllocsPerRun(1000, func() {
			if err := sniff.DHT(context.TODO(), &m, pkt); err != nil {
				panic(err)
			}
		})
		require.Zero(t, allocs, name)
	}
}
