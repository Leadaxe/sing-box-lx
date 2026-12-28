package wireguard

// SPEC 211 — the format of the official WARP client, against the captures of the
// stand on live WARP (2026-12-27, 2026-12-28).

import (
	"encoding/binary"
	"encoding/hex"
	"testing"

	"github.com/sagernet/sing/common/buf"

	"github.com/stretchr/testify/require"
)

// message is a WireGuard message of the size with the first 16 bytes given.
func message(t *testing.T, head string, size int) []byte {
	t.Helper()
	content, err := hex.DecodeString(head)
	require.NoError(t, err)
	return append(content, make([]byte, size-len(content))...)
}

func sentHead(f *warpFormat, kind uint32, message []byte, reserved [3]byte) string {
	f.outgoing(kind, []*buf.Buffer{buf.As(message)}, reserved)
	return hex.EncodeToString(message[:12])
}

func TestWARPFormatCaptures(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name                   string
		initiation, wire       string // our initiation, bytes 4-7 are our index
		answer, usual          string // the answer of WARP and what it is as WireGuard
		data, dataWire         string
		arrived, arrivedUsual  string
		tag                    string
		again, againOnTheWire  string // the next initiation
		repeated, repeatedWire string // and its repetition
	}{
		{
			"no masquerade",
			"01000000fb46710001020304", "c1000000004671fb01020304",
			"c2046b0003c87200fb467100", "0200000000c87200fb467100",
			"0400000000c8720000000000", "c4046b0003c8720000000000",
			"c4046b00034671fb00000000", "04000000fb46710000000000",
			"046b0003",
			"01000000ffb2e90001020304", "c1046b0003b2e9ff01020304",
			"0100000033221100aabbccdd", "c100000000221133aabbccdd",
		},
		{
			"the fifth session of a client",
			"0100000041a2f30001020304", "c100000000a2f34101020304",
			"c2041b0005f6c80441a2f300", "0200000004f6c80041a2f300",
			"0400000004f6c80001000000", "c4041b0005f6c80401000000",
			"c4041b0005a2f34101000000", "0400000041a2f30001000000",
			"041b0005",
			"0100000057a76300b3000000", "c1041b0005a76357b3000000",
			"0100000033221100aabbccdd", "c100000000221133aabbccdd",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			format := new(warpFormat)
			require.Equal(t, test.wire, sentHead(format, kindInitiation, message(t, test.initiation, initiationSize), [3]byte{1, 2, 3}))
			answer := message(t, test.answer, responseSize)
			learned := warpIncoming(answer)
			require.Equal(t, test.usual, hex.EncodeToString(answer[:12]))
			require.NotNil(t, learned)
			require.True(t, learned.tagged)
			require.Equal(t, test.tag, hex.EncodeToString(learned.tag[:]))
			format.learn(learned)
			require.Equal(t, test.dataWire, sentHead(format, kindTransport, message(t, test.data, 96), [3]byte{1, 2, 3}))
			arrived := message(t, test.arrived, 92)
			require.Nil(t, warpIncoming(arrived))
			require.Equal(t, test.arrivedUsual, hex.EncodeToString(arrived[:12]))
			require.Equal(t, test.againOnTheWire, sentHead(format, kindInitiation, message(t, test.again, initiationSize), [3]byte{}))
			require.Equal(t, test.againOnTheWire, sentHead(format, kindInitiation, message(t, test.again, initiationSize), [3]byte{}), "no answer: the tag once more")
			require.Equal(t, test.repeatedWire, sentHead(format, kindInitiation, message(t, test.repeated, initiationSize), [3]byte{}), "no answer again: a zero tag")
			format.restart()
			require.Equal(t, test.againOnTheWire, sentHead(format, kindInitiation, message(t, test.again, initiationSize), [3]byte{}), "a new socket: the tag again")
		})
	}
}

// `02` on `c1`, as WARP sent it on 2026-12-27: the session goes in the usual
// format, with the reserved bytes of the config.
func TestWARPUsualAnswer(t *testing.T) {
	t.Parallel()
	format := new(warpFormat)
	format.learn(&warpSession{index: 7, tagged: true, tag: warpTag{4, 0x6b, 0, 3}})
	answer := message(t, "024a864b01d1e90025423300", responseSize)
	learned := warpIncoming(answer)
	require.Equal(t, "0200000001d1e90025423300", hex.EncodeToString(answer[:12]))
	require.NotNil(t, learned)
	require.False(t, learned.tagged)
	format.learn(learned)
	require.Equal(t, "044a864b01d1e90001000000", sentHead(format, kindTransport, message(t, "0400000001d1e90001000000", 96), [3]byte{0x4a, 0x86, 0x4b}))
	require.Equal(t, "0400000001d1e90001000000", sentHead(format, kindTransport, message(t, "0400000001d1e90001000000", 96), [3]byte{}))
	require.Equal(t, "c1000000000000ff00000000", sentHead(format, kindInitiation, message(t, "01000000ff00000000000000", initiationSize), [3]byte{0x4a, 0x86, 0x4b}),
		"the next handshake asks for a tag again")
	// What is still queued for the session before leaves as that one was.
	require.Equal(t, "c4046b000300000700000000", sentHead(format, kindTransport, message(t, "040000000700000000000000", 96), [3]byte{0x4a, 0x86, 0x4b}))
}

func TestWARPIncomingLeavesAlone(t *testing.T) {
	t.Parallel()
	for _, packet := range [][]byte{
		message(t, "cf0000000003c6000b00000000000000", warpRefusalSize), // a refusal
		message(t, "c5010203040506070809", 92),
		message(t, "82010203040506070809", 92),
		message(t, "42010203040506070809", 92),
		message(t, "00010203040506070809", 92),
		message(t, "c4010203040506070809", transportOverhead-1),
		{},
	} {
		before := hex.EncodeToString(packet)
		require.Nil(t, warpIncoming(packet))
		require.Equal(t, before, hex.EncodeToString(packet))
	}
	cookie := message(t, "c3046b00034671fb00000000", cookieReplySize)
	require.Nil(t, warpIncoming(cookie))
	require.Equal(t, "03000000fb46710000000000", hex.EncodeToString(cookie[:12]))
}

// An initiation that has not left gives back its own attempt, not the whole
// count, and nothing once the count is over (S3).
func TestWARPInitiationNotSent(t *testing.T) {
	t.Parallel()
	format := new(warpFormat)
	format.learn(&warpSession{index: 7, tagged: true, tag: warpTag{1, 2, 3, 4}})
	send := func() (tagged bool, count uint32) {
		packet := make([]byte, initiationSize)
		packet[0] = kindInitiation
		count = format.outgoing(kindInitiation, []*buf.Buffer{buf.As(packet)}, [3]byte{})
		return warpTag(packet[1:5]) != warpTag{}, count
	}
	expect := func(want bool) (count uint32) {
		t.Helper()
		tagged, count := send()
		require.Equal(t, want, tagged)
		return count
	}
	expect(true)
	format.notSent(expect(true))
	expect(true)
	format.notSent(expect(false))
	expect(false)
	stale := expect(false)
	format.restart()
	expect(true)
	format.notSent(stale)
	expect(true)
	expect(false)
}

// Nothing is taken from memory per packet.
func TestWARPFormatAllocations(t *testing.T) {
	format := new(warpFormat)
	format.learn(&warpSession{index: 7, tagged: true, tag: warpTag{1, 2, 3, 4}})
	format.learn(&warpSession{index: 8, tagged: true, tag: warpTag{1, 2, 3, 4}})
	packets := make([]*buf.Buffer, 64)
	for i := range packets {
		packets[i] = buf.As(make([]byte, 1312))
	}
	require.Zero(t, testing.AllocsPerRun(100, func() {
		for _, packet := range packets {
			content := packet.Bytes()
			binary.LittleEndian.PutUint32(content, kindTransport)
			binary.LittleEndian.PutUint32(content[4:], 8)
		}
		format.outgoing(kindTransport, packets, [3]byte{})
		for _, packet := range packets {
			warpIncoming(packet.Bytes())
		}
	}))
}

func TestWARPProfileValue(t *testing.T) {
	t.Parallel()
	for value, want := range map[string]bool{"": false, "cloudflare": true} {
		enabled, err := WARPFormat(value)
		require.NoError(t, err)
		require.Equal(t, want, enabled)
	}
	for _, value := range []string{"Cloudflare", "warp"} {
		_, err := WARPFormat(value)
		require.ErrorContains(t, err, "unknown profile: "+value+", expected cloudflare")
	}
}
