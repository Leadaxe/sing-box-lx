package masque

import (
	"context"
	"encoding/binary"
	"math/rand/v2"
	"net/netip"
	"time"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-tun/gtcpip/header"

	mDNS "github.com/miekg/dns"
)

// lx: SPEC 204 — the packets the opening of a tunnel through a helper makes
// itself: the QUIC datagrams of the connection as IP packets of the temporary
// tunnel (ALGORITHM M4), and the question that proves the move (O6, O7).

const (
	udp4HeaderSizeLx = header.IPv4MinimumSize + header.UDPMinimumSize
	udp6HeaderSizeLx = header.IPv6MinimumSize + header.UDPMinimumSize
)

func udpHeaderSizeLx(address netip.Addr) int {
	if address.Is6() {
		return udp6HeaderSizeLx
	}
	return udp4HeaderSizeLx
}

// innerPortLx is a source port inside a tunnel that no connection of the user
// has: the ports the stack of the endpoint and the systems give out begin at
// 32768.
func innerPortLx() uint16 {
	return uint16(20000 + rand.IntN(12000))
}

// encodeUDPLx writes the headers of an IP/UDP packet whose payload is in place
// already, udpHeaderSizeLx bytes into packet. Both addresses are of one family.
func encodeUDPLx(packet []byte, source netip.AddrPort, destination netip.AddrPort) {
	if source.Addr().Is6() {
		encodeUDP6Lx(packet, source, destination)
	} else {
		encodeUDP4Lx(packet, source, destination)
	}
}

func encodeUDP6Lx(packet []byte, source netip.AddrPort, destination netip.AddrPort) {
	ipHdr := header.IPv6(packet)
	ipHdr.Encode(&header.IPv6Fields{
		PayloadLength:     uint16(len(packet) - header.IPv6MinimumSize),
		TransportProtocol: header.UDPProtocolNumber,
		HopLimit:          64,
		SrcAddr:           source.Addr(),
		DstAddr:           destination.Addr(),
	})
	udpHdr := header.UDP(packet[header.IPv6MinimumSize:])
	udpHdr.Encode(&header.UDPFields{
		SrcPort: source.Port(),
		DstPort: destination.Port(),
		Length:  uint16(len(packet) - header.IPv6MinimumSize),
	})
	udpHdr.SetChecksumFromPayload(ipHdr.SourceAddressSlice(), ipHdr.DestinationAddressSlice())
}

// encodeUDP4Lx writes the headers of an IPv4/UDP packet whose payload is in
// place already, udp4HeaderSizeLx bytes into packet.
func encodeUDP4Lx(packet []byte, source netip.AddrPort, destination netip.AddrPort) {
	ipHdr := header.IPv4(packet)
	ipHdr.Encode(&header.IPv4Fields{
		TotalLength: uint16(len(packet)),
		ID:          uint16(rand.Uint32()),
		TTL:         64,
		Protocol:    uint8(header.UDPProtocolNumber),
		SrcAddr:     source.Addr(),
		DstAddr:     destination.Addr(),
	})
	ipHdr.SetChecksum(^ipHdr.CalculateChecksum())
	udpHdr := header.UDP(packet[header.IPv4MinimumSize:])
	udpHdr.Encode(&header.UDPFields{
		SrcPort: source.Port(),
		DstPort: destination.Port(),
		Length:  uint16(len(packet) - header.IPv4MinimumSize),
	})
	udpHdr.SetChecksumFromPayload(ipHdr.SourceAddressSlice(), ipHdr.DestinationAddressSlice())
}

// decodeUDPLx returns the payload of a whole IP/UDP packet between the two
// addresses. A fragment is not whole: only the server's probes of 1500 bytes
// come in fragments, and QUIC does without them.
func decodeUDPLx(packet []byte, source netip.AddrPort, destination netip.AddrPort) (payload []byte, matched bool) {
	var udpHdr header.UDP
	switch header.IPVersion(packet) {
	case header.IPv4Version:
		ipHdr := header.IPv4(packet)
		if !ipHdr.IsValid(len(packet)) || ipHdr.Protocol() != uint8(header.UDPProtocolNumber) || ipHdr.IsFragment() ||
			ipHdr.SourceAddr() != source.Addr() || ipHdr.DestinationAddr() != destination.Addr() {
			return nil, false
		}
		udpHdr = header.UDP(ipHdr.Payload())
	case header.IPv6Version:
		ipHdr := header.IPv6(packet)
		// The header of a fragment stands in place of the UDP one.
		if !ipHdr.IsValid(len(packet)) || ipHdr.TransportProtocol() != header.UDPProtocolNumber ||
			ipHdr.SourceAddr() != source.Addr() || ipHdr.DestinationAddr() != destination.Addr() {
			return nil, false
		}
		udpHdr = header.UDP(ipHdr.Payload())
	default:
		return nil, false
	}
	if len(udpHdr) < header.UDPMinimumSize || int(udpHdr.Length()) < header.UDPMinimumSize || int(udpHdr.Length()) > len(udpHdr) ||
		udpHdr.SourcePort() != source.Port() || udpHdr.DestinationPort() != destination.Port() {
		return nil, false
	}
	return udpHdr[header.UDPMinimumSize:udpHdr.Length()], true
}

// The question of the move: DNS, cloudflare.com, type A, to 1.1.1.1 or, from an IPv6
// address of the tunnel, to the IPv6 one of the same resolver.
const (
	pathQuestionNameLx     = "cloudflare.com."
	pathQuestionIntervalLx = 450 * time.Millisecond
	// pathQuestionLateLx is how long after the move an answer to a repeated
	// question is still taken out of the tunnel.
	pathQuestionLateLx = 10 * time.Second
)

// pathAnswerSizeLx is the least a datagram with an answer in it can be: the
// question repeated, 32 bytes, its IP headers and the context ID.
func pathAnswerSizeLx(local netip.Addr) int {
	return 1 + udpHeaderSizeLx(local) + 32
}

var (
	pathQuestionServerLx  = netip.MustParseAddrPort("1.1.1.1:53")
	pathQuestionServer6Lx = netip.MustParseAddrPort("[2606:4700:4700::1111]:53")
)

// pathQuestionLx is the question of one opening: the same packet every time
// during the move, one with another ID for every question of O16.
type pathQuestionLx struct {
	local    netip.AddrPort
	server   netip.AddrPort
	first    uint16 // the IDs in use are first to id
	id       uint16
	datagram []byte // with the context ID of HTTP datagrams in front
}

func newPathQuestionLx(local netip.Addr) (*pathQuestionLx, error) {
	message := new(mDNS.Msg).SetQuestion(pathQuestionNameLx, mDNS.TypeA)
	payload, err := message.Pack()
	if err != nil {
		return nil, err
	}
	headerSize := udpHeaderSizeLx(local)
	question := &pathQuestionLx{
		local:    netip.AddrPortFrom(local, innerPortLx()),
		server:   pathQuestionServerLx,
		first:    message.Id,
		id:       message.Id,
		datagram: make([]byte, 1+headerSize+len(payload)),
	}
	if local.Is6() {
		question.server = pathQuestionServer6Lx
	}
	copy(question.datagram[1+headerSize:], payload)
	encodeUDPLx(question.datagram[1:], question.local, question.server)
	return question, nil
}

// renew gives the question an ID of its own, so that a late answer to the one
// before is not taken for the answer to this one.
func (q *pathQuestionLx) renew() {
	q.id++
	binary.BigEndian.PutUint16(q.datagram[1+udpHeaderSizeLx(q.local.Addr()):], q.id)
	encodeUDPLx(q.datagram[1:], q.local, q.server)
}

func (q *pathQuestionLx) isAnswer(datagram []byte) bool {
	id, isAnswer := q.answerID(datagram)
	return isAnswer && id == q.id
}

// isLate tells an answer to any question of the opening.
func (q *pathQuestionLx) isLate(datagram []byte) bool {
	id, isAnswer := q.answerID(datagram)
	return isAnswer && id-q.first <= q.id-q.first
}

func (q *pathQuestionLx) answerID(datagram []byte) (id uint16, isAnswer bool) {
	if len(datagram) < 1 || datagram[0] != 0 { // the context ID
		return 0, false
	}
	payload, matched := decodeUDPLx(datagram[1:], q.server, q.local)
	if !matched || len(payload) < 12 {
		return 0, false
	}
	return binary.BigEndian.Uint16(payload), payload[2]&0x80 != 0
}

// pathQuestionStreamLx keeps the late answers from the device of the endpoint:
// to its stack they are packets nobody asked for.
type pathQuestionStreamLx struct {
	transportHTTP.DatagramStream
	question *pathQuestionLx // nil once no answer is expected; the receiver's alone
	until    time.Time
}

func (s *pathQuestionStreamLx) ReceiveDatagram(ctx context.Context) ([]byte, error) {
	for {
		datagram, err := s.DatagramStream.ReceiveDatagram(ctx)
		if err != nil || s.question == nil {
			return datagram, err
		}
		if time.Now().After(s.until) {
			s.question = nil
			return datagram, nil
		}
		if !s.question.isLate(datagram) {
			return datagram, nil
		}
	}
}
