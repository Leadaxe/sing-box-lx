package masque

// lx: SPEC 197 — what the path probe of the masque-client endpoint
// (protocol/masque/path_probe_lx.go) needs from the tunnel client: the session
// to send its pings through, and the move of the tunnel to HTTP/2.

import (
	"context"
	"errors"
	"net/netip"

	"github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
)

var (
	// ErrPacketTooBigLx is a packet that does not fit one QUIC datagram.
	ErrPacketTooBigLx = E.New("packet too big")
	// ErrNoRouteLx is a destination outside the routes the server advertised.
	ErrNoRouteLx = E.New("no route")
)

// ProbeSessionLx is one session of the tunnel.
type ProbeSessionLx interface {
	// Context is done when the session ends.
	Context() context.Context
	// Addresses are the tunnel's own addresses; one of them may be invalid.
	Addresses() (inet4Address netip.Addr, inet6Address netip.Addr)
	// WritePacket sends one IP packet. An error does not end the session.
	WritePacket(packet []byte) error
}

// ProbeSessionLx returns the current session once it is ready.
func (c *Client) ProbeSessionLx(ctx context.Context) (ProbeSessionLx, error) {
	for {
		c.access.Lock()
		current := c.current
		stateUpdated := c.stateUpdated
		c.access.Unlock()
		if current != nil {
			current.access.Lock()
			ready := current.ready
			current.access.Unlock()
			if ready && current.session.ctx.Err() == nil {
				return (*probeSessionLx)(current), nil
			}
		}
		select {
		case <-stateUpdated:
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-c.ctx.Done():
			return nil, c.ctx.Err()
		}
	}
}

// ReopenHTTP2Lx closes the tunnel of the session and opens the next ones below
// HTTP/3 until AllowHTTP3Lx. It does nothing and returns false when the
// session has already ended.
func (c *Client) ReopenHTTP2Lx(session ProbeSessionLx) bool {
	current, _ := session.(*probeSessionLx)
	c.access.Lock()
	defer c.access.Unlock()
	if current == nil || c.current != (*clientSession)(current) || current.session.ctx.Err() != nil {
		return false
	}
	// As RestartSession does: the loop connects again at once, without an
	// error line and without a backoff, and only after the connection is gone.
	c.restarting = true
	current.session.cancel(E.New("reopening over HTTP/2"))
	c.lastError = nil
	c.httpClient.AvoidHTTP3Lx()
	c.notifyStateLocked()
	return true
}

// AllowHTTP3Lx gives the tunnel its configured order of versions back.
func (c *Client) AllowHTTP3Lx() {
	c.httpClient.AllowHTTP3Lx()
}

type probeSessionLx clientSession

func (s *probeSessionLx) Context() context.Context {
	return s.session.ctx
}

func (s *probeSessionLx) Addresses() (netip.Addr, netip.Addr) {
	s.access.Lock()
	defer s.access.Unlock()
	return firstAddresses(s.configuration.Address)
}

// WritePacket is writePackets for one packet, but a packet too big for a
// datagram is the caller's to know about and never the end of the session.
func (s *probeSessionLx) WritePacket(packet []byte) error {
	_, destination, protocol, valid := packetAddresses(packet)
	if !valid {
		return E.New("invalid packet")
	}
	s.access.Lock()
	configuration := s.configuration
	s.access.Unlock()
	if configuration.RoutesAdvertised && !RoutesContain(configuration.Routes, destination, protocol) {
		return ErrNoRouteLx
	}
	buffer := buf.NewSize(PacketHeadroom + len(packet))
	buffer.Resize(PacketHeadroom, 0)
	common.Must1(buffer.Write(packet))
	if s.session.datagrams == nil {
		return s.session.writePackets([]*buf.Buffer{buffer})
	}
	datagram := http.PrependContextID(buffer)
	err := s.session.datagrams.SendDatagram(datagram.Bytes())
	if errors.Is(err, http.ErrDatagramUnsupported) {
		if s.session.omitCapsuleContextID {
			datagram.Advance(1)
		}
		s.session.writeAccess.Lock()
		defer s.session.writeAccess.Unlock()
		return http.WriteDatagramCapsules(s.session.stream, []*buf.Buffer{datagram})
	}
	datagram.Release()
	if _, isTooLarge := errors.AsType[*http.DatagramTooLargeError](err); isTooLarge {
		return ErrPacketTooBigLx
	}
	return err
}
