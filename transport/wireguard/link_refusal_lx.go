package wireguard

// sing-box-lx SPEC 195 — WARP's refusal of a roamed session.
//
// Cloudflare WARP serves one address with many machines; a session lives on the
// machine that did the handshake. After the client roams (new source port), its
// transport packets may land on another machine, which answers each of them
// with an undocumented 16-byte datagram instead of accepting the roamed
// session:
//
//	byte  0     0xcf
//	bytes 1-3   zero
//	bytes 4-7   our receiver index, its first byte (the server's session
//	            counter) moved to the end; byte 4 is not known
//	bytes 8-15  the counter of the packet it answers
//
// WireGuard drops anything that short unread, so the peer saw silence until the
// keepalive and rekey timers started a handshake 15 seconds later. A datagram
// that matches the current session of the peer it came from starts that
// handshake at once, under the regular rate limit. The session is kept: the
// refusal is not authenticated, and the server may still know it.

import (
	"encoding/binary"
	"fmt"
	"sync/atomic"
	"time"

	wg "github.com/sagernet/sing-wireguard"
)

const (
	warpRefusalSize = 16
	warpRefusalType = 0xcf

	// warpRefusalLogInterval limits the "not taken" log line per peer.
	warpRefusalLogInterval = 5 * time.Second
)

// sentSession is the session the last data packet went out in.
type sentSession struct {
	known   atomic.Bool
	index   atomic.Uint32
	counter atomic.Uint64
}

// note reads the header of a sealed packet before it is obfuscated.
func (s *sentSession) note(packet []byte) {
	s.index.Store(binary.LittleEndian.Uint32(packet[4:]))
	s.counter.Store(binary.LittleEndian.Uint64(packet[8:]))
	s.known.Store(true)
}

type refusalState struct {
	logged atomic.Int64
}

// warpRefusalMatches reports whether packet is WARP's refusal of the session
// whose receiver index is remoteIndex and in which packets up to the counter
// sent were sent. Byte 4 of the refusal is not compared; a refusal that repeats
// our index unchanged is accepted too.
func warpRefusalMatches(packet []byte, remoteIndex uint32, sent uint64) bool {
	if len(packet) != warpRefusalSize || packet[0] != warpRefusalType {
		return false
	}
	var ours [4]byte
	binary.LittleEndian.PutUint32(ours[:], remoteIndex)
	r := packet[4:8]
	moved := r[1] == ours[1] && r[2] == ours[2] && r[3] == ours[0]
	if !moved && [4]byte(r) != ours {
		return false
	}
	return binary.LittleEndian.Uint64(packet[8:16]) <= sent
}

func (l *Link) receiveRefusal(source wg.Source, packet []byte) {
	address := (&linkSource{Source: source}).address()
	for _, p := range l.peers {
		if remote := p.remote.Load(); remote != nil && *remote == address {
			p.receiveRefusal(packet)
		}
	}
}

func (p *linkPeer) receiveRefusal(packet []byte) {
	index := p.sent.index.Load()
	if !p.sent.known.Load() || !warpRefusalMatches(packet, index, p.sent.counter.Load()) {
		// A change of the format on the server side would otherwise look like
		// the old silent pause.
		now := time.Now().UnixNano()
		last := p.refusal.logged.Load()
		if now-last >= int64(warpRefusalLogInterval) && p.refusal.logged.CompareAndSwap(last, now) {
			p.link.logger.Debug(fmt.Sprintf("16-byte datagram %x is not a refusal of the current session", packet))
		}
		return
	}
	peer := p.link.device.Peer(p.publicKey)
	if peer != nil && peer.RequestHandshake() {
		p.link.logger.Debug(fmt.Sprintf("WARP refused the session (refusal %x), handshake started", packet))
	}
}
