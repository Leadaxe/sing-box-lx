//go:build with_lx_command

package daemon

import (
	"io"
	"net"
	"os"
	"sync"
	"time"

	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 139 §3.5 — the in-memory packet pipe of a routed STUN test. The
// client end is the net.PacketConn the STUN client writes into; the server
// end is the N.PacketConn the router takes as an ordinary UDP connection.
// Every packet keeps its address both ways: the client writes to several
// addresses (server, alternate IP and port) through one socket, and the
// router answers from each of them. A queue per direction never blocks a
// writer: a full queue drops the packet, as a UDP socket would, so a refused
// route that nobody reads cannot hang the client. Closing either end closes
// both and unblocks every reader with a non-timeout error.

const packetPipeQueue = 64

type pipePacket struct {
	data []byte
	addr M.Socksaddr
}

type packetPipe struct {
	once sync.Once
	done chan struct{}
}

func (p *packetPipe) close() {
	p.once.Do(func() { close(p.done) })
}

// packetPipeEnd is the state one end reads from: its queue and read deadline.
type packetPipeEnd struct {
	pipe  *packetPipe
	in    chan pipePacket
	local M.Socksaddr

	access   sync.Mutex
	deadline chan struct{} // closed when the read deadline passes; nil — none
	changed  chan struct{} // closed and replaced on every deadline change
	timer    *time.Timer
}

func newPacketPipeEnd(pipe *packetPipe, local M.Socksaddr) *packetPipeEnd {
	return &packetPipeEnd{
		pipe:    pipe,
		in:      make(chan pipePacket, packetPipeQueue),
		local:   local,
		changed: make(chan struct{}),
	}
}

func (e *packetPipeEnd) read() (pipePacket, error) {
	for {
		e.access.Lock()
		deadline, changed := e.deadline, e.changed
		e.access.Unlock()
		select {
		case <-e.pipe.done:
			return pipePacket{}, io.ErrClosedPipe
		default:
		}
		select {
		case packet := <-e.in:
			return packet, nil
		case <-e.pipe.done:
			return pipePacket{}, io.ErrClosedPipe
		case <-deadline:
			return pipePacket{}, os.ErrDeadlineExceeded
		case <-changed:
		}
	}
}

func (e *packetPipeEnd) send(peer *packetPipeEnd, data []byte, addr M.Socksaddr) error {
	select {
	case <-e.pipe.done:
		return io.ErrClosedPipe
	default:
	}
	select {
	case peer.in <- pipePacket{data: data, addr: addr}:
	case <-e.pipe.done:
		return io.ErrClosedPipe
	default:
		// The queue is full: the packet is dropped, as UDP drops it.
	}
	return nil
}

func (e *packetPipeEnd) setReadDeadline(deadline time.Time) {
	e.access.Lock()
	defer e.access.Unlock()
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	if deadline.IsZero() {
		e.deadline = nil
	} else {
		expired := make(chan struct{})
		e.deadline = expired
		if wait := time.Until(deadline); wait <= 0 {
			close(expired)
		} else {
			e.timer = time.AfterFunc(wait, func() { close(expired) })
		}
	}
	close(e.changed)
	e.changed = make(chan struct{})
}

func (e *packetPipeEnd) stopTimer() {
	e.access.Lock()
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	e.access.Unlock()
}

// newPacketPipe returns the two ends of a pipe; local is the address both
// report as LocalAddr (the source of the routed connection).
func newPacketPipe(local M.Socksaddr) (*packetPipeClient, *packetPipeServer) {
	pipe := &packetPipe{done: make(chan struct{})}
	client := &packetPipeClient{end: newPacketPipeEnd(pipe, local)}
	server := &packetPipeServer{end: newPacketPipeEnd(pipe, local)}
	client.peer, server.peer = server.end, client.end
	return client, server
}

// packetPipeClient is the end the STUN client holds.
type packetPipeClient struct {
	end  *packetPipeEnd
	peer *packetPipeEnd
}

var _ net.PacketConn = (*packetPipeClient)(nil)

func (c *packetPipeClient) ReadFrom(p []byte) (int, net.Addr, error) {
	packet, err := c.end.read()
	if err != nil {
		return 0, nil, err
	}
	n := copy(p, packet.data)
	if packet.addr.IsFqdn() {
		return n, packet.addr, nil
	}
	return n, packet.addr.UDPAddr(), nil
}

func (c *packetPipeClient) WriteTo(p []byte, addr net.Addr) (int, error) {
	destination := M.SocksaddrFromNet(addr).Unwrap()
	if !destination.IsValid() {
		return 0, net.ErrWriteToConnected
	}
	err := c.end.send(c.peer, append([]byte(nil), p...), destination)
	if err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *packetPipeClient) Close() error {
	c.end.pipe.close()
	c.end.stopTimer()
	c.peer.stopTimer()
	return nil
}

func (c *packetPipeClient) LocalAddr() net.Addr { return c.end.local.UDPAddr() }

func (c *packetPipeClient) SetDeadline(deadline time.Time) error {
	return c.SetReadDeadline(deadline)
}

func (c *packetPipeClient) SetReadDeadline(deadline time.Time) error {
	c.end.setReadDeadline(deadline)
	return nil
}

func (c *packetPipeClient) SetWriteDeadline(time.Time) error { return nil }

// packetPipeServer is the end the router takes as the inbound connection.
type packetPipeServer struct {
	end  *packetPipeEnd
	peer *packetPipeEnd
}

var _ N.PacketConn = (*packetPipeServer)(nil)

// ReadPacket returns a packet the client wrote, with the address it wrote to.
func (s *packetPipeServer) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	packet, err := s.end.read()
	if err != nil {
		return M.Socksaddr{}, err
	}
	_, err = buffer.Write(packet.data)
	if err != nil {
		return M.Socksaddr{}, err
	}
	return packet.addr, nil
}

// WritePacket hands the client a packet from source.
func (s *packetPipeServer) WritePacket(buffer *buf.Buffer, source M.Socksaddr) error {
	data := append([]byte(nil), buffer.Bytes()...)
	buffer.Release()
	return s.end.send(s.peer, data, source)
}

func (s *packetPipeServer) Close() error {
	s.end.pipe.close()
	s.end.stopTimer()
	s.peer.stopTimer()
	return nil
}

func (s *packetPipeServer) LocalAddr() net.Addr { return s.end.local.UDPAddr() }

func (s *packetPipeServer) SetDeadline(deadline time.Time) error {
	return s.SetReadDeadline(deadline)
}

func (s *packetPipeServer) SetReadDeadline(deadline time.Time) error {
	s.end.setReadDeadline(deadline)
	return nil
}

func (s *packetPipeServer) SetWriteDeadline(time.Time) error { return nil }
