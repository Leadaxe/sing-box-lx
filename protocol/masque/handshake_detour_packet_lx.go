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
// itself: the QUIC datagrams of the connection as IPv4 packets of the temporary
// tunnel (ALGORITHM M4), and the question that proves the move (O6, O7).

const udp4HeaderSizeLx = header.IPv4MinimumSize + header.UDPMinimumSize

// innerPortLx is a source port inside a tunnel that no connection of the user
// has: the ports the stack of the endpoint and the systems give out begin at
// 32768.
func innerPortLx() uint16 {
	return uint16(20000 + rand.IntN(12000))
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

// decodeUDP4Lx returns the payload of a whole IPv4/UDP packet between the two
// addresses. A fragment is not whole: only the server's probes of 1500 bytes
// come in fragments, and QUIC does without them.
func decodeUDP4Lx(packet []byte, source netip.AddrPort, destination netip.AddrPort) (payload []byte, matched bool) {
	if header.IPVersion(packet) != header.IPv4Version {
		return nil, false
	}
	ipHdr := header.IPv4(packet)
	if !ipHdr.IsValid(len(packet)) || ipHdr.Protocol() != uint8(header.UDPProtocolNumber) || ipHdr.IsFragment() ||
		ipHdr.SourceAddr() != source.Addr() || ipHdr.DestinationAddr() != destination.Addr() {
		return nil, false
	}
	udpHdr := header.UDP(ipHdr.Payload())
	if len(udpHdr) < header.UDPMinimumSize || int(udpHdr.Length()) < header.UDPMinimumSize || int(udpHdr.Length()) > len(udpHdr) ||
		udpHdr.SourcePort() != source.Port() || udpHdr.DestinationPort() != destination.Port() {
		return nil, false
	}
	return udpHdr[header.UDPMinimumSize:udpHdr.Length()], true
}

// The question of the move: DNS, cloudflare.com, type A, to 1.1.1.1.
const (
	pathQuestionNameLx     = "cloudflare.com."
	pathQuestionIntervalLx = 450 * time.Millisecond
	// pathQuestionLateLx is how long after the move an answer to a repeated
	// question is still taken out of the tunnel.
	pathQuestionLateLx = 10 * time.Second
	// pathAnswerSizeLx is the least a datagram with an answer in it can be:
	// the question repeated, 32 bytes, its IP headers and the context ID.
	pathAnswerSizeLx = 1 + udp4HeaderSizeLx + 32
)

var pathQuestionServerLx = netip.MustParseAddrPort("1.1.1.1:53")

// pathQuestionLx is the question of one opening: the same packet every time
// during the move, one with another ID for every question of O16.
type pathQuestionLx struct {
	local    netip.AddrPort
	first    uint16 // the IDs in use are first to id
	id       uint16
	datagram []byte // with the context ID of HTTP datagrams in front
	// syn is the TCP connection of the check, nil without it.
	syn *pathSYNLx
	// roundTrip is that of the last answer of O16, zero without one.
	roundTrip time.Duration
}

func newPathQuestionLx(local netip.Addr) (*pathQuestionLx, error) {
	message := new(mDNS.Msg).SetQuestion(pathQuestionNameLx, mDNS.TypeA)
	payload, err := message.Pack()
	if err != nil {
		return nil, err
	}
	question := &pathQuestionLx{
		local:    netip.AddrPortFrom(local, innerPortLx()),
		first:    message.Id,
		id:       message.Id,
		datagram: make([]byte, 1+udp4HeaderSizeLx+len(payload)),
	}
	copy(question.datagram[1+udp4HeaderSizeLx:], payload)
	encodeUDP4Lx(question.datagram[1:], question.local, pathQuestionServerLx)
	return question, nil
}

// renew gives the question an ID of its own, so that a late answer to the one
// before is not taken for the answer to this one.
func (q *pathQuestionLx) renew() {
	q.id++
	binary.BigEndian.PutUint16(q.datagram[1+udp4HeaderSizeLx:], q.id)
	encodeUDP4Lx(q.datagram[1:], q.local, pathQuestionServerLx)
}

func (q *pathQuestionLx) isAnswer(datagram []byte) bool {
	id, isAnswer := q.answerID(datagram)
	return isAnswer && id == q.id
}

// isLate tells an answer to any question of the opening.
func (q *pathQuestionLx) isLate(datagram []byte) bool {
	if _, isTCP := q.syn.matches(datagram); isTCP {
		return true
	}
	id, isAnswer := q.answerID(datagram)
	return isAnswer && id-q.first <= q.id-q.first
}

func (q *pathQuestionLx) answerID(datagram []byte) (id uint16, isAnswer bool) {
	if len(datagram) < 1 || datagram[0] != 0 { // the context ID
		return 0, false
	}
	payload, matched := decodeUDP4Lx(datagram[1:], pathQuestionServerLx, q.local)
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
