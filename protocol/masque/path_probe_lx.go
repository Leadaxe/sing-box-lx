package masque

// lx: SPEC 197 — the path probe of the masque-client endpoint: a tunnel that is
// up over HTTP/3 on a path too tight for full-size packets moves to HTTP/2. The
// rules W, P, A, R and I are SPECS/TASKS/197-MASQUE_PATH_PROBE/ALGORITHM.md;
// the numbers below refer to them.

import (
	"context"
	"errors"
	"math/rand"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
)

const (
	pathProbeAttemptsLx     = 3
	pathProbeWaitLx         = time.Second
	pathProbeSecondRepeatLx = 15 * time.Second // from the start of the first repeat
	pathProbeRunsLx         = 3                // the probe and its two repeats
	pathProbePayloadLx      = 36               // 64 bytes over IPv4, 84 over IPv6
)

type pathProbeStateLx uint8

const (
	pathUnknownLx pathProbeStateLx = iota
	pathFineLx
	pathTightLx
	pathSilentLx
)

// pathProbeTunnelLx is the tunnel under the probe.
type pathProbeTunnelLx interface {
	ProbeSessionLx(ctx context.Context) (masque.ProbeSessionLx, error)
	ReopenHTTP2Lx(session masque.ProbeSessionLx) bool
	AllowHTTP3Lx()
}

// pathProbeLx is the probe of one endpoint. A nil *pathProbeLx is a probe that
// is off (W2): every method is a no-op.
type pathProbeLx struct {
	logger  log.ContextLogger
	tunnel  pathProbeTunnelLx
	targets []netip.Addr
	mtu     int
	// task is the probe of the current session, readable without the lock: the
	// packet path only loads it.
	task atomic.Pointer[pathProbeTaskLx]
	done sync.WaitGroup

	access sync.Mutex
	closed bool
	state  pathProbeStateLx
	runs   int // finished without a verdict since the last reset
}

// pathProbeTaskLx lives as long as its session has something to probe.
type pathProbeTaskLx struct {
	cancel  context.CancelFunc
	run     atomic.Pointer[pathProbeRunLx]
	waiting atomic.Bool   // for any inbound packet (A3)
	inbound chan struct{} // capacity 1
}

func newPathProbeLx(logger log.ContextLogger, tunnel pathProbeTunnelLx, targets []netip.Addr, mtu uint32) *pathProbeLx {
	if len(targets) == 0 {
		return nil
	}
	return &pathProbeLx{logger: logger, tunnel: tunnel, targets: targets, mtu: int(mtu)}
}

// opened is told the HTTP version of every session that opens (W3, A6). The
// session before it is over, and its probe with it.
func (p *pathProbeLx) opened(vhttp string) {
	if p == nil {
		return
	}
	p.access.Lock()
	defer p.access.Unlock()
	p.cancelLocked()
	if p.closed || vhttp != "h3" || p.state != pathUnknownLx {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := &pathProbeTaskLx{cancel: cancel, inbound: make(chan struct{}, 1)}
	p.task.Store(task)
	p.done.Go(func() {
		defer cancel()
		defer p.task.CompareAndSwap(task, nil)
		p.probe(ctx, task)
	})
}

// reset forgets the verdict (R1, R2).
func (p *pathProbeLx) reset() {
	if p == nil {
		return
	}
	p.access.Lock()
	defer p.access.Unlock()
	p.cancelLocked()
	p.state = pathUnknownLx
	p.runs = 0
	p.tunnel.AllowHTTP3Lx()
}

// close ends the probe and waits for it.
func (p *pathProbeLx) close() error {
	p.access.Lock()
	p.closed = true
	p.cancelLocked()
	p.access.Unlock()
	p.done.Wait()
	return nil
}

func (p *pathProbeLx) cancelLocked() {
	if task := p.task.Swap(nil); task != nil {
		task.cancel()
	}
}

// probe runs the probe and its repeats on one session.
func (p *pathProbeLx) probe(ctx context.Context, task *pathProbeTaskLx) {
	session, err := p.tunnel.ProbeSessionLx(ctx)
	if err != nil {
		return
	}
	// P6: with the tunnel down everything below stops, the waits included.
	stop := context.AfterFunc(session.Context(), task.cancel)
	defer stop()
	for {
		startedAt := time.Now()
		run := newPathProbeRunLx(session, p.targets, p.mtu)
		state := pathSilentLx
		if len(run.targets) > 0 {
			p.logRepeat()
			task.run.Store(run)
			state = run.probe(ctx)
			task.run.Store(nil)
		}
		switch p.conclude(ctx, session, state) {
		case 0:
			return
		case 1: // A3
			task.waiting.Store(true)
			select {
			case <-task.inbound:
			case <-ctx.Done():
				return
			}
			task.waiting.Store(false)
		default: // A4
			timer := time.NewTimer(pathProbeSecondRepeatLx - time.Since(startedAt))
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return
			}
		}
	}
}

func (p *pathProbeLx) logRepeat() {
	p.access.Lock()
	runs := p.runs
	p.access.Unlock()
	if runs > 0 {
		p.logger.Debug("path probe: repeat ", runs)
	}
}

// conclude takes the result of one run and returns the number of the repeat to
// wait for, 0 for none. pathUnknownLx is a run without a verdict.
func (p *pathProbeLx) conclude(ctx context.Context, session masque.ProbeSessionLx, state pathProbeStateLx) int {
	p.access.Lock()
	defer p.access.Unlock()
	// Cancelled under this lock by a reset, a new session and the close: a
	// verdict about the past is dropped.
	if ctx.Err() != nil || session.Context().Err() != nil {
		return 0
	}
	switch state {
	case pathFineLx: // A1
		p.state = state
		p.logger.Debug("path probe passed, staying on HTTP/3")
	case pathTightLx: // A2
		if p.tunnel.ReopenHTTP2Lx(session) {
			p.state = state
			p.logger.Warn("path is too tight for HTTP/3, reopening over HTTP/2")
		}
	case pathSilentLx: // W4
		p.state = state
		p.logger.Debug("path probe has no target of an address family of the tunnel")
	default:
		p.runs++
		switch p.runs {
		case 1:
			p.logger.Debug("path probe has no verdict, repeating after the next inbound packet")
		case pathProbeRunsLx: // A5
			p.state = pathSilentLx
			p.logger.Debug("path probe has no verdict, no more repeats")
			return 0
		default:
			p.logger.Debug("path probe has no verdict, repeating ", pathProbeSecondRepeatLx, " after the previous repeat")
		}
		return p.runs
	}
	return 0
}

// filterInbound takes the answers to the probe's own pings out of the packets
// from the tunnel: nobody else waits for them, and they are no activity of the
// tunnel (SPEC 110).
func (p *pathProbeLx) filterInbound(packetBuffers []*buf.Buffer) []*buf.Buffer {
	if p == nil {
		return packetBuffers
	}
	task := p.task.Load()
	if task == nil {
		return packetBuffers
	}
	if run := task.run.Load(); run != nil {
		return common.Filter(packetBuffers, func(packetBuffer *buf.Buffer) bool {
			if !run.answer(packetBuffer.Bytes()) {
				return true
			}
			packetBuffer.Release()
			return false
		})
	}
	if len(packetBuffers) > 0 && task.waiting.Load() {
		select {
		case task.inbound <- struct{}{}:
		default:
		}
	}
	return packetBuffers
}

const (
	pingPendingLx uint32 = iota
	pingAnsweredLx
	pingFailedLx
)

// pathProbeRunLx is section 4 of the algorithm: one run over all targets.
type pathProbeRunLx struct {
	session    masque.ProbeSessionLx
	identifier uint16
	targets    []pathProbeTargetLx
	updated    chan struct{} // capacity 1
}

type pathProbeTargetLx struct {
	source      netip.Addr
	destination netip.Addr
	pings       [2]pathProbePingLx // the small one and the full-size one
}

type pathProbePingLx struct {
	size   int
	result atomic.Uint32
}

// newPathProbeRunLx leaves out the targets of a family the tunnel has no
// address of (W4).
func newPathProbeRunLx(session masque.ProbeSessionLx, addresses []netip.Addr, mtu int) *pathProbeRunLx {
	run := &pathProbeRunLx{
		session:    session,
		identifier: uint16(rand.Uint32()),
		updated:    make(chan struct{}, 1),
		targets:    make([]pathProbeTargetLx, 0, len(addresses)),
	}
	inet4Address, inet6Address := session.Addresses()
	for _, address := range addresses {
		source, headerSize := inet4Address, header.IPv4MinimumSize+header.ICMPv4MinimumSize
		if address.Is6() {
			source, headerSize = inet6Address, header.IPv6MinimumSize+header.ICMPv6EchoMinimumSize
		}
		if !source.IsValid() {
			continue
		}
		run.targets = run.targets[:len(run.targets)+1]
		target := &run.targets[len(run.targets)-1]
		target.source, target.destination = source, address
		target.pings[0].size = headerSize + pathProbePayloadLx
		target.pings[1].size = max(mtu, headerSize)
	}
	return run
}

// probe returns pathFineLx, pathTightLx, or pathUnknownLx without a verdict.
func (r *pathProbeRunLx) probe(ctx context.Context) pathProbeStateLx {
	for attempt := range pathProbeAttemptsLx {
		for i := range r.targets {
			target := &r.targets[i]
			for kind := range target.pings {
				if target.pings[kind].result.Load() != pingPendingLx {
					continue
				}
				if ctx.Err() != nil {
					return pathUnknownLx
				}
				packet := buildPingLx(target.source, target.destination, target.pings[kind].size, r.identifier, r.sequence(i, kind, attempt))
				// Any other error is a ping that did not come back.
				if errors.Is(r.session.WritePacket(packet), masque.ErrPacketTooBigLx) {
					r.finish(i, kind, pingFailedLx)
				}
			}
		}
		timer := time.NewTimer(pathProbeWaitLx)
		for waiting := true; waiting; {
			if state, decided := r.verdict(); decided {
				timer.Stop()
				return state
			}
			select {
			case <-r.updated:
			case <-timer.C:
				waiting = false
			case <-ctx.Done():
				timer.Stop()
				return pathUnknownLx
			}
		}
	}
	for i := range r.targets {
		for kind := range r.targets[i].pings {
			r.finish(i, kind, pingFailedLx)
		}
	}
	state, _ := r.verdict()
	return state
}

// verdict is P3–P5: the judge is the first target in list order whose small
// ping came back, so a target still waiting for its own holds the rest.
func (r *pathProbeRunLx) verdict() (state pathProbeStateLx, decided bool) {
	for i := range r.targets {
		small, full := r.targets[i].pings[0].result.Load(), r.targets[i].pings[1].result.Load()
		switch {
		case small == pingPendingLx:
			return pathUnknownLx, false
		case small == pingFailedLx:
			continue
		case full == pingPendingLx:
			return pathUnknownLx, false
		case full == pingAnsweredLx:
			return pathFineLx, true
		default:
			return pathTightLx, true
		}
	}
	return pathUnknownLx, true
}

func (r *pathProbeRunLx) sequence(target int, kind int, attempt int) uint16 {
	return uint16((target*len(r.targets[target].pings)+kind)*pathProbeAttemptsLx + attempt)
}

func (r *pathProbeRunLx) finish(target int, kind int, result uint32) {
	if !r.targets[target].pings[kind].result.CompareAndSwap(pingPendingLx, result) {
		return
	}
	select {
	case r.updated <- struct{}{}:
	default:
	}
}

// answer reports whether a packet from the tunnel answers a ping of this run,
// and takes the result: an echo reply (M4) or "packet too big" (P2).
func (r *pathProbeRunLx) answer(packet []byte) bool {
	identifier, sequence, result, isAnswer := parsePingAnswerLx(packet)
	if !isAnswer || identifier != r.identifier {
		return false
	}
	ping := int(sequence) / pathProbeAttemptsLx
	target, kind := ping/2, ping%2
	if target >= len(r.targets) {
		return false
	}
	r.finish(target, kind, result)
	return true
}

func buildPingLx(source netip.Addr, destination netip.Addr, size int, identifier uint16, sequence uint16) []byte {
	packet := make([]byte, size)
	if destination.Is4() {
		ipHdr := header.IPv4(packet)
		ipHdr.Encode(&header.IPv4Fields{
			TotalLength: uint16(size),
			Flags:       header.IPv4FlagDontFragment,
			TTL:         64,
			Protocol:    uint8(header.ICMPv4ProtocolNumber),
			SrcAddr:     source,
			DstAddr:     destination,
		})
		ipHdr.SetChecksum(^ipHdr.CalculateChecksum())
		icmpHdr := header.ICMPv4(ipHdr.Payload())
		icmpHdr.SetType(header.ICMPv4Echo)
		icmpHdr.SetIdent(identifier)
		icmpHdr.SetSequence(sequence)
		icmpHdr.SetChecksum(header.ICMPv4Checksum(icmpHdr, 0))
		return packet
	}
	ipHdr := header.IPv6(packet)
	ipHdr.Encode(&header.IPv6Fields{
		PayloadLength:     uint16(size - header.IPv6MinimumSize),
		TransportProtocol: header.ICMPv6ProtocolNumber,
		HopLimit:          64,
		SrcAddr:           source,
		DstAddr:           destination,
	})
	icmpHdr := header.ICMPv6(ipHdr.Payload())
	icmpHdr.SetType(header.ICMPv6EchoRequest)
	icmpHdr.SetIdent(identifier)
	icmpHdr.SetSequence(sequence)
	icmpHdr.SetChecksum(header.ICMPv6Checksum(header.ICMPv6ChecksumParams{
		Header: icmpHdr,
		Src:    source.AsSlice(),
		Dst:    destination.AsSlice(),
	}))
	return packet
}

// parsePingAnswerLx reads an echo reply, or a "packet too big" with the echo
// request it quotes.
func parsePingAnswerLx(packet []byte) (identifier uint16, sequence uint16, result uint32, isAnswer bool) {
	message, isInet4, isICMP := icmpMessageLx(packet)
	if !isICMP {
		return
	}
	var isReply, isTooBig bool
	if isInet4 {
		icmpHdr := header.ICMPv4(message)
		isReply = icmpHdr.Type() == header.ICMPv4EchoReply
		isTooBig = icmpHdr.Type() == header.ICMPv4DstUnreachable && icmpHdr.Code() == header.ICMPv4FragmentationNeeded
	} else {
		icmpHdr := header.ICMPv6(message)
		isReply = icmpHdr.Type() == header.ICMPv6EchoReply
		isTooBig = icmpHdr.Type() == header.ICMPv6PacketTooBig
	}
	result = pingAnsweredLx
	if isTooBig {
		result = pingFailedLx
		message, isInet4, isICMP = icmpMessageLx(message[header.ICMPv4MinimumSize:])
		if !isICMP {
			return
		}
		if isInet4 {
			isReply = header.ICMPv4(message).Type() == header.ICMPv4Echo
		} else {
			isReply = header.ICMPv6(message).Type() == header.ICMPv6EchoRequest
		}
	}
	if !isReply {
		return
	}
	// The identifier and the sequence number stand at the same place in both.
	icmpHdr := header.ICMPv4(message)
	return icmpHdr.Ident(), icmpHdr.Sequence(), result, true
}

// icmpMessageLx is the ICMP message of a packet, which may be cut short as the
// quote in an ICMP error is.
func icmpMessageLx(packet []byte) (message []byte, isInet4 bool, isICMP bool) {
	switch header.IPVersion(packet) {
	case header.IPv4Version:
		if len(packet) < header.IPv4MinimumSize {
			return
		}
		ipHdr := header.IPv4(packet)
		headerLength := int(ipHdr.HeaderLength())
		if ipHdr.Protocol() != uint8(header.ICMPv4ProtocolNumber) || ipHdr.FragmentOffset() != 0 ||
			headerLength < header.IPv4MinimumSize || len(packet) < headerLength+header.ICMPv4MinimumSize {
			return
		}
		return packet[headerLength:], true, true
	case header.IPv6Version:
		if len(packet) < header.IPv6MinimumSize+header.ICMPv6EchoMinimumSize ||
			header.IPv6(packet).NextHeader() != uint8(header.ICMPv6ProtocolNumber) {
			return
		}
		return packet[header.IPv6MinimumSize:], false, true
	}
	return
}
