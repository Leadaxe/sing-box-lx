package lxmss

import (
	"bytes"
	"encoding/binary"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-tun/gtcpip/checksum"
	"github.com/sagernet/sing-tun/gtcpip/header"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 197 — S4 on ready packets.

var (
	testSource      = netip.MustParseAddr("2606:4700:110::2")
	testDestination = netip.MustParseAddr("2001:db8::1")
)

func mssOption(mss uint16) []byte {
	return []byte{header.TCPOptionMSS, header.TCPOptionMSSLength, byte(mss >> 8), byte(mss)}
}

func testPacket(flags header.TCPFlags, options []byte, payload []byte) []byte {
	for len(options)%4 != 0 {
		options = append(options, header.TCPOptionEOL)
	}
	segment := make([]byte, header.TCPMinimumSize+len(options)+len(payload))
	tcpHdr := header.TCP(segment)
	tcpHdr.Encode(&header.TCPFields{
		SrcPort: 40000, DstPort: 443, SeqNum: 0x01020304,
		DataOffset: uint8(header.TCPMinimumSize + len(options)), Flags: flags, WindowSize: 65535,
	})
	copy(segment[header.TCPMinimumSize:], options)
	copy(segment[header.TCPMinimumSize+len(options):], payload)
	packet := make([]byte, header.IPv6MinimumSize, header.IPv6MinimumSize+len(segment))
	header.IPv6(packet).Encode(&header.IPv6Fields{
		PayloadLength: uint16(len(segment)), TransportProtocol: header.TCPProtocolNumber, HopLimit: 64,
		SrcAddr: testSource, DstAddr: testDestination,
	})
	packet = append(packet, segment...)
	header.TCP(packet[header.IPv6MinimumSize:]).SetChecksum(testChecksum(packet))
	return packet
}

func testChecksum(packet []byte) uint16 {
	segment := bytes.Clone(packet[header.IPv6MinimumSize:])
	header.TCP(segment).SetChecksum(0)
	return ^checksum.Checksum(segment, header.PseudoHeaderChecksum(header.TCPProtocolNumber,
		testSource.AsSlice(), testDestination.AsSlice(), uint16(len(segment))))
}

func TestValues(t *testing.T) {
	require.Equal(t, 1087, int(NarrowMSS))
	require.Equal(t, 1333, int(WideDatagram))
}

// Every MSS above the limit becomes the limit, whatever stands before it, and
// nothing but the MSS and the checksum changes.
func TestLowerIPv6(t *testing.T) {
	sackPermitted := []byte{header.TCPOptionSACKPermitted, 2}
	timestamp := []byte{header.TCPOptionTS, 10, 1, 2, 3, 4, 5, 6, 7, 8}
	unknown := []byte{254, 6, 2, 4, 5, 180} // holds the bytes of an MSS option
	for _, testCase := range []struct {
		name   string
		flags  header.TCPFlags
		before []byte
		mss    uint16
		want   uint16
	}{
		{"SYN", header.TCPFlagSyn, nil, 1220, 1087},
		{"SYN-ACK", header.TCPFlagSyn | header.TCPFlagAck, nil, 1440, 1087},
		{"SYN with ECN", header.TCPFlagSyn | header.TCPFlagEce | header.TCPFlagCwr, nil, 1220, 1087},
		{"one above", header.TCPFlagSyn, nil, 1088, 1087},
		{"largest", header.TCPFlagSyn, nil, 65535, 1087},
		{"after others", header.TCPFlagSyn, append(bytes.Clone(sackPermitted), timestamp...), 1220, 1087},
		{"at an odd offset", header.TCPFlagSyn, []byte{header.TCPOptionNOP}, 1220, 1087},
		{"after an unknown option", header.TCPFlagSyn, unknown, 1220, 1087},
		{"equal", header.TCPFlagSyn, nil, 1087, 1087},
		{"smaller", header.TCPFlagSyn, timestamp, 536, 536},
		{"zero", header.TCPFlagSyn, nil, 0, 0},
		{"not a SYN", header.TCPFlagAck, nil, 1220, 1220},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			options := append(bytes.Clone(testCase.before), mssOption(testCase.mss)...)
			for _, payload := range [][]byte{nil, []byte("abc")} { // TCP Fast Open carries data
				packet := testPacket(testCase.flags, bytes.Clone(options), payload)
				want := bytes.Clone(packet)
				binary.BigEndian.PutUint16(want[header.IPv6MinimumSize+header.TCPMinimumSize+len(testCase.before)+2:], testCase.want)
				header.TCP(want[header.IPv6MinimumSize:]).SetChecksum(testChecksum(want))
				require.Equal(t, testCase.want != testCase.mss, LowerIPv6(packet, NarrowMSS))
				require.Equal(t, want, packet)
			}
		})
	}
}

// The checksum is computed anew: a partial one, as checksum offload leaves it,
// comes out right, and bytes after the packet do not count.
func TestLowerIPv6Checksum(t *testing.T) {
	packet := testPacket(header.TCPFlagSyn, mssOption(1220), nil)
	header.TCP(packet[header.IPv6MinimumSize:]).SetChecksum(0x1234)
	length := len(packet)
	packet = append(packet, 0xde, 0xad)
	require.True(t, LowerIPv6(packet, NarrowMSS))
	require.Equal(t, testChecksum(packet[:length]), header.TCP(packet[header.IPv6MinimumSize:]).Checksum())
	require.Equal(t, []byte{0xde, 0xad}, packet[length:])
}

// What S4 leaves alone stays byte for byte, and nothing panics.
func TestLowerIPv6Unchanged(t *testing.T) {
	syn := testPacket(header.TCPFlagSyn, mssOption(1220), nil)
	edit := func(f func(packet []byte)) []byte {
		packet := bytes.Clone(syn)
		f(packet)
		return packet
	}
	const options = header.IPv6MinimumSize + header.TCPMinimumSize
	extended := append(bytes.Clone(syn[:header.IPv6MinimumSize]), header.TCPOptionNOP, 0, 0, 0, 0, 0, 0, 0)
	extended = append(extended, syn[header.IPv6MinimumSize:]...)
	extended[header.IPv6MinimumSize] = uint8(header.TCPProtocolNumber)
	header.IPv6(extended).SetNextHeader(60) // destination options
	header.IPv6(extended).SetPayloadLength(uint16(len(extended) - header.IPv6MinimumSize))
	for name, packet := range map[string][]byte{
		"empty":                   {},
		"no MSS":                  testPacket(header.TCPFlagSyn, []byte{header.TCPOptionSACKPermitted, 2}, nil),
		"no options":              testPacket(header.TCPFlagSyn, nil, nil),
		"MSS after the end":       testPacket(header.TCPFlagSyn, append([]byte{header.TCPOptionEOL}, mssOption(1220)...), nil),
		"MSS of 3 bytes":          testPacket(header.TCPFlagSyn, []byte{header.TCPOptionMSS, 3, 5}, nil),
		"broken option before":    testPacket(header.TCPFlagSyn, append([]byte{header.TCPOptionTS, 0}, mssOption(1220)...), nil),
		"broken option after":     testPacket(header.TCPFlagSyn, append(mssOption(1220), header.TCPOptionTS, 10, 0, 0), nil),
		"option without a length": testPacket(header.TCPFlagSyn, append(mssOption(1220), 1, 1, 1, header.TCPOptionTS), nil),
		"extension header":        extended,
		"UDP":                     edit(func(packet []byte) { header.IPv6(packet).SetNextHeader(uint8(header.UDPProtocolNumber)) }),
		"payload length over":     edit(func(packet []byte) { header.IPv6(packet).SetPayloadLength(uint16(len(packet))) }),
		"payload length under":    edit(func(packet []byte) { header.IPv6(packet).SetPayloadLength(19) }),
		"data offset over":        edit(func(packet []byte) { header.TCP(packet[header.IPv6MinimumSize:]).SetDataOffset(60) }),
		"data offset under":       edit(func(packet []byte) { header.TCP(packet[header.IPv6MinimumSize:]).SetDataOffset(16) }),
		"IPv4":                    edit(func(packet []byte) { packet[0] = 0x45 }),
	} {
		t.Run(name, func(t *testing.T) {
			want := bytes.Clone(packet)
			require.False(t, LowerIPv6(packet, NarrowMSS))
			require.Equal(t, want, packet)
		})
	}
	for length := range syn {
		packet := bytes.Clone(syn[:length])
		require.False(t, LowerIPv6(packet, NarrowMSS))
		require.Equal(t, syn[:length], packet)
	}
	require.Len(t, syn, options+header.TCPOptionMSSLength)
}
