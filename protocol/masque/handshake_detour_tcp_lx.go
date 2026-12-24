package masque

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/netip"
	"time"

	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing-tun/gtcpip/header"
	E "github.com/sagernet/sing/common/exceptions"
)

// lx: SPEC 204 — whether a TCP connection opens through the tunnel. On the stand
// some tunnels answered DNS in 60 ms and a SYN after 2 to 40 seconds. The check
// is off (handshakeDetourLx.checkTCP) until the board has told whether the delay
// belongs to openings through a helper or to WARP as such.

const (
	synTimeLx = time.Second // or 4 round trips if that is more

	silentTCPReopenLx = "no TCP connection opens through the tunnel, reopening"
	silentTCPAcceptLx = "no TCP connection opens through the tunnel, it is opened as it is"
)

const tcp4HeaderSizeLx = header.IPv4MinimumSize + header.TCPMinimumSize

var pathSYNServerLx = netip.MustParseAddrPort("1.1.1.1:443")

// pathSYNLx is one TCP connection of ours, reset as soon as it is answered.
type pathSYNLx struct {
	local     netip.AddrPort
	sequence  uint32
	begun     time.Time
	roundTrip time.Duration // zero until the answer
}

func newPathSYNLx(local netip.Addr) *pathSYNLx {
	return &pathSYNLx{local: netip.AddrPortFrom(local, innerPortLx()), sequence: rand.Uint32()}
}

func (p *pathSYNLx) datagram(flags header.TCPFlags, sequence uint32, acknowledgment uint32) []byte {
	datagram := make([]byte, 1+tcp4HeaderSizeLx) // with the context ID in front
	ipHdr := header.IPv4(datagram[1:])
	ipHdr.Encode(&header.IPv4Fields{
		TotalLength: tcp4HeaderSizeLx,
		ID:          uint16(rand.Uint32()),
		TTL:         64,
		Protocol:    uint8(header.TCPProtocolNumber),
		SrcAddr:     p.local.Addr(),
		DstAddr:     pathSYNServerLx.Addr(),
	})
	ipHdr.SetChecksum(^ipHdr.CalculateChecksum())
	tcpHdr := header.TCP(ipHdr.Payload())
	tcpHdr.Encode(&header.TCPFields{
		SrcPort:    p.local.Port(),
		DstPort:    pathSYNServerLx.Port(),
		SeqNum:     sequence,
		AckNum:     acknowledgment,
		DataOffset: header.TCPMinimumSize,
		Flags:      flags,
		WindowSize: 65535,
	})
	tcpHdr.SetChecksum(^tcpHdr.CalculateChecksum(header.PseudoHeaderChecksum(header.TCPProtocolNumber, ipHdr.SourceAddressSlice(), ipHdr.DestinationAddressSlice(), header.TCPMinimumSize)))
	return datagram
}

// matches tells a segment of the server to this connection.
func (p *pathSYNLx) matches(datagram []byte) (tcpHdr header.TCP, matched bool) {
	if p == nil || len(datagram) < 1+tcp4HeaderSizeLx || datagram[0] != 0 || header.IPVersion(datagram[1:]) != header.IPv4Version {
		return nil, false
	}
	ipHdr := header.IPv4(datagram[1:])
	if !ipHdr.IsValid(len(datagram)-1) || ipHdr.Protocol() != uint8(header.TCPProtocolNumber) || ipHdr.IsFragment() ||
		ipHdr.SourceAddr() != pathSYNServerLx.Addr() || ipHdr.DestinationAddr() != p.local.Addr() {
		return nil, false
	}
	tcpHdr = header.TCP(ipHdr.Payload())
	return tcpHdr, len(tcpHdr) >= header.TCPMinimumSize && tcpHdr.SourcePort() == pathSYNServerLx.Port() && tcpHdr.DestinationPort() == p.local.Port()
}

func (p *pathSYNLx) send(stream transportHTTP.DatagramStream) error {
	if p.begun.IsZero() {
		p.begun = time.Now()
	}
	return stream.SendDatagram(p.datagram(header.TCPFlagSyn, p.sequence, 0))
}

// take reads a datagram of the tunnel. An answer of any kind, a reset too, shows
// that TCP works; the connection the server has opened is reset.
func (p *pathSYNLx) take(stream transportHTTP.DatagramStream, datagram []byte) {
	tcpHdr, matched := p.matches(datagram)
	if !matched || p.roundTrip != 0 || tcpHdr.AckNumber() != p.sequence+1 {
		return
	}
	p.roundTrip = max(time.Since(p.begun), 1)
	if tcpHdr.Flags()&header.TCPFlagRst == 0 {
		_ = stream.SendDatagram(p.datagram(header.TCPFlagRst|header.TCPFlagAck, p.sequence+1, tcpHdr.SequenceNumber()+1))
	}
}

// verifyTCP waits for the answer to the SYN sent at the start of the check. The
// server gets a second and four round trips of the question if that is more.
func (d *handshakeDetourLx) verifyTCP(ctx context.Context, conn *movableConnLx, stream transportHTTP.DatagramStream, syn *pathSYNLx, roundTrip time.Duration) (answered bool, err error) {
	limit := max(synTimeLx, 4*roundTrip)
	for syn.roundTrip == 0 {
		left := limit - time.Since(syn.begun)
		if left <= 0 {
			return false, nil
		}
		receiveCtx, cancel := context.WithTimeout(ctx, min(pathQuestionIntervalLx, left))
		for syn.roundTrip == 0 && err == nil {
			var datagram []byte
			datagram, err = stream.ReceiveDatagram(receiveCtx)
			if err == nil {
				syn.take(stream, datagram)
			}
		}
		isLate := receiveCtx.Err() != nil
		cancel()
		if syn.roundTrip != 0 {
			break
		}
		if ctx.Err() != nil {
			if errors.Is(context.Cause(ctx), context.DeadlineExceeded) {
				return true, nil // the time of the opening is over, not of the server
			}
			return false, context.Cause(ctx)
		}
		if !isLate {
			return false, E.Cause(err, "move to the direct line")
		}
		err = syn.send(stream) // the one before may be lost
		if err != nil && isClosedLx(conn.closed) {
			return false, E.Cause(err, "move to the direct line")
		}
		err = nil
	}
	d.logger.Debug("TCP opens through the tunnel, ", syn.roundTrip.Milliseconds(), " ms")
	return true, nil
}
