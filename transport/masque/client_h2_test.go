package masque

import (
	"bytes"
	"io"
	"net"
	"testing"

	"github.com/sagernet/quic-go/quicvarint"

	xhttp2 "golang.org/x/net/http2"
)

// encodeCapsule builds a DATAGRAM capsule (type 0) around a payload.
func encodeCapsule(payload []byte) []byte {
	frame := quicvarint.Append(nil, h2DatagramCapsuleType)
	frame = quicvarint.Append(frame, uint64(len(payload)))
	return append(frame, payload...)
}

// TestH2ReassemblyAcrossDataFrames verifies receiveDatagram reassembles a
// capsule split across multiple DATA-frame chunks, and yields multiple capsules
// packed into a single chunk.
func TestH2ReassemblyAcrossDataFrames(t *testing.T) {
	t.Parallel()

	pkt1 := bytes.Repeat([]byte{0x45, 0xAB}, 40) // 80 bytes, looks like IPv4-ish
	pkt2 := bytes.Repeat([]byte{0x60, 0xCD}, 30) // 60 bytes

	cap1 := encodeCapsule(pkt1)
	cap2 := encodeCapsule(pkt2)

	raw := &h2RawConn{recvCh: make(chan []byte, 8), closed: make(chan struct{})}
	conn := &h2IpConn{str: raw, closeChan: make(chan struct{})}

	// cap1 split across two chunks; cap2 fully inside a third chunk that also
	// carries the tail of nothing (clean boundary).
	stream := append(append([]byte{}, cap1...), cap2...)
	// feed in awkward slices: 5 bytes, then rest of cap1+start of cap2, then rest
	split1 := 5
	split2 := len(cap1) + 3
	raw.recvCh <- stream[:split1]
	raw.recvCh <- stream[split1:split2]
	raw.recvCh <- stream[split2:]
	close(raw.recvCh)

	got1, err := conn.receiveDatagram()
	if err != nil {
		t.Fatalf("first datagram: %v", err)
	}
	if !bytes.Equal(got1, pkt1) {
		t.Fatalf("first payload mismatch: got %d bytes", len(got1))
	}
	got2, err := conn.receiveDatagram()
	if err != nil {
		t.Fatalf("second datagram: %v", err)
	}
	if !bytes.Equal(got2, pkt2) {
		t.Fatalf("second payload mismatch: got %d bytes", len(got2))
	}
}

// TestH2NonZeroCapsuleSkipped ensures non-DATAGRAM capsules are skipped.
func TestH2NonZeroCapsuleSkipped(t *testing.T) {
	t.Parallel()

	// a capsule of type 1 (not DATAGRAM) followed by a real DATAGRAM
	other := quicvarint.Append(nil, 1)
	other = quicvarint.Append(other, 3)
	other = append(other, 0xDE, 0xAD, 0xBE)

	pkt := bytes.Repeat([]byte{0x45, 0x11}, 20)
	stream := append(other, encodeCapsule(pkt)...)

	raw := &h2RawConn{recvCh: make(chan []byte, 4), closed: make(chan struct{})}
	conn := &h2IpConn{str: raw, closeChan: make(chan struct{})}
	raw.recvCh <- stream
	close(raw.recvCh)

	got, err := conn.receiveDatagram()
	if err != nil {
		t.Fatalf("datagram: %v", err)
	}
	if !bytes.Equal(got, pkt) {
		t.Fatal("should skip non-DATAGRAM capsule and return the real one")
	}
}

// writeRecorder is the TLS conn of an h2 tunnel: it keeps what is written.
type writeRecorder struct {
	net.Conn
	bytes.Buffer
}

func (r *writeRecorder) Write(b []byte) (int, error) { return r.Buffer.Write(b) }
func (r *writeRecorder) Read([]byte) (int, error)    { return 0, io.EOF }

// lx: SPEC 021, SPEC 022 #6 — the TTL decrement on the h2 path recomputes the
// IPv4 checksum over the whole header, options included, as the h3 path does.
func TestH2WritePacketChecksum(t *testing.T) {
	t.Parallel()
	for _, headerLen := range []int{20, 24, 60} {
		packet := make([]byte, headerLen+8)
		packet[0] = 0x40 | byte(headerLen/4)
		packet[3] = byte(len(packet))
		packet[8], packet[9] = 64, 17
		copy(packet[12:], []byte{172, 16, 0, 2, 1, 1, 1, 1})
		for i := 20; i < headerLen; i++ {
			packet[i] = byte(i)
		}
		recorder := &writeRecorder{}
		conn := &h2IpConn{str: &h2RawConn{framer: xhttp2.NewFramer(recorder, nil)}, closeChan: make(chan struct{})}
		if _, err := conn.WritePacket(packet); err != nil {
			t.Fatal(err)
		}
		// 9 bytes of frame header, then the capsule: type 0, length (< 64 or
		// two bytes), packet.
		sent := recorder.Bytes()[9+1:]
		sent = sent[quicvarint.Len(uint64(len(packet))):]
		if len(sent) != len(packet) || sent[8] != 63 {
			t.Fatalf("header %d: sent %d bytes, TTL %d", headerLen, len(sent), sent[8])
		}
		// The one's complement sum of a valid header is 0xffff.
		var sum uint32
		for i := 0; i < headerLen; i += 2 {
			sum += uint32(sent[i])<<8 | uint32(sent[i+1])
		}
		for sum>>16 > 0 {
			sum = sum&0xffff + sum>>16
		}
		if sum != 0xffff {
			t.Fatalf("header of %d bytes: wrong checksum %x", headerLen, sent[10:12])
		}
	}
}

// A header length that overruns the packet is dropped, not sent.
func TestH2WritePacketDropsBrokenHeaderLength(t *testing.T) {
	t.Parallel()
	packet := make([]byte, 28)
	packet[0], packet[8] = 0x4f, 64
	recorder := &writeRecorder{}
	conn := &h2IpConn{str: &h2RawConn{framer: xhttp2.NewFramer(recorder, nil)}, closeChan: make(chan struct{})}
	if _, err := conn.WritePacket(packet); err != nil || recorder.Len() != 0 {
		t.Fatalf("err %v, sent %d bytes", err, recorder.Len())
	}
}
