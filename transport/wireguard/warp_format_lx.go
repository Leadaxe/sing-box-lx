package wireguard

// lx: SPEC 211 — `profile: cloudflare`, the packets of the official WARP client.
//
// Many machines of Cloudflare serve one address of WARP, and a session lives on
// the one that made the handshake. The answer to a handshake carries a tag of
// that machine, and a packet with the tag reaches it from any port:
//
//	byte  0     the type with the bits c0
//	bytes 1-4   the tag, zero in the first initiation
//	byte  7     byte 4 of the message; its own byte 7 is lost, so the high byte
//	            of a session index has to be zero (Options.ShortIndices)
//
// The rest is WireGuard. The MACs are taken over the usual form, so a message is
// changed last on the way out and first on the way in. The rules, by the numbers
// used below, are in ALGORITHM.md of the task.

import (
	"encoding/binary"
	"encoding/hex"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/option"
	wg "github.com/sagernet/sing-wireguard"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
)

const warpTypeBits = 0xc0

// taggedInitiations is how many initiations in a row carry the tag, S1 and S2. One
// lost datagram does not mean that the machine is gone, and another machine
// breaks every connection. Another port for a repetition (SPEC 041) does not begin
// the count anew.
const taggedInitiations = 2

// WARPFormat reads `profile` of the endpoint.
func WARPFormat(profile string) (bool, error) {
	switch profile {
	case "":
		return false, nil
	case option.WireGuardProfileCloudflare:
		return true, nil
	default:
		return false, E.New("unknown profile: ", profile, ", expected ", option.WireGuardProfileCloudflare)
	}
}

// ApplyWARPFormat puts the format into the options the device is made with.
func ApplyWARPFormat(options *wg.Options[struct{}], enabled bool) {
	options.ShortIndices = enabled
}

type warpTag [4]byte

// warpSession is the form a session of the server is spoken to in. Immutable.
type warpSession struct {
	index    uint32 // the server's
	tagged   bool
	tag      warpTag
	previous *warpSession
}

// firstWARPSession stands for the one before the first answer.
var firstWARPSession = &warpSession{tagged: true}

// warpFormat is the state of one peer; nil without the profile.
type warpFormat struct {
	session atomic.Pointer[warpSession]

	access sync.Mutex
	count  uint32 // M4: which count it is
	sent   int    // M4: the initiations of this count
}

// restart begins the count of the initiations anew: an answer or a new socket.
func (f *warpFormat) restart() {
	if f == nil {
		return
	}
	f.access.Lock()
	defer f.access.Unlock()
	f.count++
	f.sent = 0
}

// next counts an initiation about to leave and returns how many went before it.
func (f *warpFormat) next() (before int, count uint32) {
	f.access.Lock()
	defer f.access.Unlock()
	f.sent++
	return f.sent - 1, f.count
}

// notSent takes back an initiation that has not left, S3, unless its count is over.
func (f *warpFormat) notSent(count uint32) {
	f.access.Lock()
	defer f.access.Unlock()
	if f.count == count {
		f.sent--
	}
}

// outgoing puts the messages of one send into the form of their session. count is
// for notSent, of an initiation.
func (f *warpFormat) outgoing(kind uint32, packets []*buf.Buffer, reserved [3]byte) (count uint32) {
	session := f.session.Load()
	if session == nil {
		session = firstWARPSession
	}
	tag, tagged := session.tag, session.tagged
	switch kind {
	case kindInitiation:
		var before int
		before, count = f.next()
		if before >= taggedInitiations {
			tag = warpTag{} // S2
		}
		tagged = true // S1
	case kindTransport:
		// One send is one session, S5.
		index := binary.LittleEndian.Uint32(packets[0].Bytes()[4:])
		if previous := session.previous; index != session.index && previous != nil && index == previous.index {
			tag, tagged = previous.tag, previous.tagged
		}
	}
	for _, packet := range packets {
		message := packet.Bytes()
		if !tagged {
			copy(message[1:4], reserved[:])
			continue
		}
		message[0] |= warpTypeBits
		message[7] = message[4]
		copy(message[1:5], tag[:])
	}
	return
}

// learn takes the form of an answer the module has accepted, R1–R3. It runs
// under the lock of the peer, ahead of the first packet of the new session.
func (f *warpFormat) learn(answer *warpSession) {
	if last := f.session.Load(); last != nil {
		answer.previous = &warpSession{index: last.index, tagged: last.tagged, tag: last.tag}
	}
	f.session.Store(answer)
	f.restart()
}

func (s *warpSession) String() string {
	if !s.tagged {
		return "WARP answered without a tag, the session goes in the usual format"
	}
	return "WARP tag of the session: " + hex.EncodeToString(s.tag[:])
}

// warpIncoming puts an arrived datagram back into the usual form, P3 and P4. For
// an answer to a handshake it returns the form it had.
func warpIncoming(message []byte) *warpSession {
	if len(message) < transportOverhead {
		return nil
	}
	kind := uint32(message[0] &^ warpTypeBits)
	if kind < kindInitiation || kind > kindTransport {
		return nil
	}
	form := warpSession{tagged: message[0]&warpTypeBits == warpTypeBits}
	if form.tagged {
		form.tag = warpTag(message[1:5])
		message[4], message[7] = message[7], 0
	} else if message[0]&warpTypeBits != 0 {
		return nil
	}
	message[0] = byte(kind)
	clear(message[1:4])
	if kind != kindResponse {
		return nil
	}
	return &warpSession{index: binary.LittleEndian.Uint32(message[4:]), tagged: form.tagged, tag: form.tag}
}
