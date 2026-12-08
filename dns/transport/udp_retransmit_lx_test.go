package transport

// lx: SPEC 177 — one test per rule of
// SPECS/TASKS/177-DNS_UDP_QUERY_RETRANSMIT/ALGORITHM.md, the rule's number in
// the test's name.

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
)

type lxDatagramAction struct {
	drop      bool
	delay     time.Duration
	truncated bool
}

// lxScriptedUDPDNS records when every datagram arrived and lets a test decide
// what happens to the n-th one.
type lxScriptedUDPDNS struct {
	conn     *net.UDPConn
	script   func(n int) lxDatagramAction
	access   sync.Mutex
	arrivals []time.Time
	sources  []string
}

func lxServeScriptedUDPDNS(t *testing.T, script func(n int) lxDatagramAction) *lxScriptedUDPDNS {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	server := &lxScriptedUDPDNS{conn: conn, script: script}
	t.Cleanup(func() { conn.Close() })
	go server.serve()
	return server
}

func (s *lxScriptedUDPDNS) serve() {
	buffer := make([]byte, 4096)
	for {
		n, source, err := s.conn.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		var query mDNS.Msg
		if query.Unpack(buffer[:n]) != nil {
			continue
		}
		s.access.Lock()
		index := len(s.arrivals)
		s.arrivals = append(s.arrivals, time.Now())
		s.sources = append(s.sources, source.String())
		s.access.Unlock()
		action := s.script(index)
		if action.drop {
			continue
		}
		response := new(mDNS.Msg)
		response.SetReply(&query)
		response.Truncated = action.truncated
		packed, err := response.Pack()
		if err != nil {
			continue
		}
		go func() {
			time.Sleep(action.delay)
			s.conn.WriteToUDP(packed, source)
		}()
	}
}

func (s *lxScriptedUDPDNS) received() int {
	s.access.Lock()
	defer s.access.Unlock()
	return len(s.arrivals)
}

func (s *lxScriptedUDPDNS) sourceOf(n int) string {
	s.access.Lock()
	defer s.access.Unlock()
	return s.sources[n]
}

func (s *lxScriptedUDPDNS) gaps() []time.Duration {
	s.access.Lock()
	defer s.access.Unlock()
	var gaps []time.Duration
	for i := 1; i < len(s.arrivals); i++ {
		gaps = append(gaps, s.arrivals[i].Sub(s.arrivals[i-1]))
	}
	return gaps
}

func lxNewScriptedTransport(t *testing.T, server *lxScriptedUDPDNS, dialer N.Dialer) *UDPTransport {
	transport := NewUDPRaw(
		logger.NOP(),
		dns.NewTransportAdapter("udp", "lx-test", nil),
		dialer,
		M.SocksaddrFromNet(server.conn.LocalAddr()),
	)
	t.Cleanup(func() { transport.multiplexer.Close() })
	return transport
}

func lxSetRetransmitInterval(t *testing.T, interval time.Duration) {
	previous := udpRetransmitIntervalLx
	udpRetransmitIntervalLx = interval
	t.Cleanup(func() { udpRetransmitIntervalLx = previous })
}

func lxPendingQueries(transport *UDPTransport) int {
	transport.multiplexer.queryAccess.Lock()
	defer transport.multiplexer.queryAccess.Unlock()
	return len(transport.multiplexer.queries)
}

// lxWaitNoPending waits for the registrations of a finished query to go: the
// cancelled attempts are released by their context, a moment after the caller
// has its answer.
func lxWaitNoPending(t *testing.T, transport *UDPTransport) {
	t.Helper()
	for waited := time.Duration(0); waited < 2*time.Second; waited += 5 * time.Millisecond {
		if lxPendingQueries(transport) == 0 {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%d registration(s) left in the multiplexer after the query finished", lxPendingQueries(transport))
}

// R1: a query answered before the interval is one datagram on the wire.
func TestLxUDPRetransmitR1OneDatagramWhenAnswered(t *testing.T) {
	const interval = 100 * time.Millisecond
	lxSetRetransmitInterval(t, interval)
	server := lxServeScriptedUDPDNS(t, func(int) lxDatagramAction { return lxDatagramAction{} })
	transport := lxNewScriptedTransport(t, server, N.SystemDialer)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, err := transport.Exchange(ctx, lxQuery("example.com.", mDNS.TypeA, 0))
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(4 * interval)
	if received := server.received(); received != 1 {
		t.Fatalf("server received %d datagrams for an answered query, want 1", received)
	}
	lxWaitNoPending(t, transport)
}

// R2: no answer within the interval — the question is sent again and the
// answer to the retransmission is the answer to the query.
func TestLxUDPRetransmitR2ResendsAfterInterval(t *testing.T) {
	const interval = 100 * time.Millisecond
	lxSetRetransmitInterval(t, interval)
	server := lxServeScriptedUDPDNS(t, func(n int) lxDatagramAction { return lxDatagramAction{drop: n == 0} })
	transport := lxNewScriptedTransport(t, server, N.SystemDialer)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	startTime := time.Now()
	_, err := transport.Exchange(ctx, lxQuery("example.com.", mDNS.TypeA, 0))
	elapsed := time.Since(startTime)
	if err != nil {
		t.Fatalf("no answer after %s: %v (server received %d)", elapsed.Round(time.Millisecond), err, server.received())
	}
	if received := server.received(); received != 2 {
		t.Fatalf("server received %d datagrams, want 2", received)
	}
	if gap := server.gaps()[0]; gap < interval*8/10 {
		t.Fatalf("retransmitted after %s, want about %s", gap.Round(time.Millisecond), interval)
	}
	if first, second := server.sourceOf(0), server.sourceOf(1); first != second {
		t.Fatalf("the retransmission left from %s, the first transmission from %s: want the same connection", second, first)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("answered after %s, want about %s", elapsed.Round(time.Millisecond), interval)
	}
}

// R3: the interval doubles after every retransmission and there are three of
// them at most; a silent server gets four datagrams and the caller gets the
// deadline error at the deadline.
func TestLxUDPRetransmitR3BackoffAndLimit(t *testing.T) {
	const interval = 60 * time.Millisecond
	// Datagrams at 0, 60, 180 and 420 ms; a fourth retransmission would leave
	// at 900 ms, inside the deadline.
	const deadline = 1100 * time.Millisecond
	lxSetRetransmitInterval(t, interval)
	server := lxServeScriptedUDPDNS(t, func(int) lxDatagramAction { return lxDatagramAction{drop: true} })
	transport := lxNewScriptedTransport(t, server, N.SystemDialer)
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	startTime := time.Now()
	_, err := transport.Exchange(ctx, lxQuery("example.com.", mDNS.TypeA, 0))
	elapsed := time.Since(startTime)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want the deadline error", err)
	}
	if elapsed < deadline*9/10 {
		t.Fatalf("gave up after %s, before the %s deadline", elapsed.Round(time.Millisecond), deadline)
	}
	time.Sleep(2 * interval)
	if received := server.received(); received != 4 {
		t.Fatalf("server received %d datagrams, want 4 (gaps %v)", received, server.gaps())
	}
	for i, gap := range server.gaps() {
		want := interval << i
		if gap < want*8/10 || gap > want+300*time.Millisecond {
			t.Fatalf("gap %d is %s, want about %s (gaps %v)", i+1, gap.Round(time.Millisecond), want, server.gaps())
		}
	}
	lxWaitNoPending(t, transport)
}

// R4: the answer to any transmission finishes the query — here the answer to
// the first one, arriving after a retransmission has already left; the caller
// is called once and nothing stays registered.
func TestLxUDPRetransmitR4AnyAnswerWins(t *testing.T) {
	const interval = 250 * time.Millisecond
	lxSetRetransmitInterval(t, interval)
	server := lxServeScriptedUDPDNS(t, func(n int) lxDatagramAction {
		if n == 0 {
			return lxDatagramAction{delay: interval * 16 / 10}
		}
		return lxDatagramAction{drop: true}
	})
	transport := lxNewScriptedTransport(t, server, N.SystemDialer)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var calls atomic.Int32
	done := make(chan error, 4)
	transport.ExchangeAsync(ctx, lxQuery("example.com.", mDNS.TypeA, 0), func(_ *mDNS.Msg, err error) {
		calls.Add(1)
		done <- err
	})
	err := <-done
	if err != nil {
		t.Fatalf("the late answer to the first transmission was not used: %v", err)
	}
	if received := server.received(); received != 2 {
		t.Fatalf("server received %d datagrams, want 2", received)
	}
	lxWaitNoPending(t, transport)
	time.Sleep(4 * interval)
	if count := calls.Load(); count != 1 {
		t.Fatalf("the caller was called %d times, want 1", count)
	}
	if received := server.received(); received != 2 {
		t.Fatalf("server received %d datagrams after the query finished, want 2", received)
	}
}

// R5: the first transmission ends with an error — here the caller cancels —
// and the query ends with it at once; no datagram follows.
func TestLxUDPRetransmitR5FirstAttemptErrorEnds(t *testing.T) {
	const interval = 250 * time.Millisecond
	lxSetRetransmitInterval(t, interval)
	server := lxServeScriptedUDPDNS(t, func(int) lxDatagramAction { return lxDatagramAction{drop: true} })
	transport := lxNewScriptedTransport(t, server, N.SystemDialer)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(interval*3/10, cancel)
	startTime := time.Now()
	_, err := transport.Exchange(ctx, lxQuery("example.com.", mDNS.TypeA, 0))
	elapsed := time.Since(startTime)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want the cancellation", err)
	}
	if elapsed > interval*8/10 {
		t.Fatalf("returned %s after the start, want right at the cancellation", elapsed.Round(time.Millisecond))
	}
	time.Sleep(4 * interval)
	if received := server.received(); received != 1 {
		t.Fatalf("server received %d datagrams, want 1: a retransmission left after the query ended", received)
	}
	lxWaitNoPending(t, transport)
}

// R6: a retransmission that cannot be sent while the connection is intact —
// the multiplexer has no free query ID — is dropped, and the query is still
// answered by the first transmission.
func TestLxUDPRetransmitR6RetransmitErrorDropped(t *testing.T) {
	const interval = 250 * time.Millisecond
	lxSetRetransmitInterval(t, interval)
	server := lxServeScriptedUDPDNS(t, func(int) lxDatagramAction {
		return lxDatagramAction{delay: interval * 25 / 10}
	})
	transport := lxNewScriptedTransport(t, server, N.SystemDialer)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan error, 1)
	transport.ExchangeAsync(ctx, lxQuery("example.com.", mDNS.TypeA, 0), func(_ *mDNS.Msg, err error) {
		done <- err
	})
	multiplexer := transport.multiplexer
	for waited := time.Duration(0); lxPendingQueries(transport) == 0; waited += time.Millisecond {
		if waited > interval/2 {
			t.Fatal("the first transmission was not registered in time")
		}
		time.Sleep(time.Millisecond)
	}
	// Occupy every other query ID.
	multiplexer.queryAccess.Lock()
	filler := new(pendingQuery)
	for id := 0; id <= 0xFFFF; id++ {
		if _, taken := multiplexer.queries[uint16(id)]; !taken {
			multiplexer.queries[uint16(id)] = filler
		}
	}
	multiplexer.queryAccess.Unlock()
	t.Cleanup(func() {
		multiplexer.queryAccess.Lock()
		for id, pending := range multiplexer.queries {
			if pending == filler {
				delete(multiplexer.queries, id)
			}
		}
		multiplexer.queryAccess.Unlock()
	})
	err := <-done
	if err != nil {
		t.Fatalf("the query ended with the retransmission's error: %v", err)
	}
	if received := server.received(); received != 1 {
		t.Fatalf("server received %d datagrams, want 1: the retransmission had no ID to go out with", received)
	}
}

// R7: a truncated answer — here the answer to a retransmission — is retried
// over TCP, and the caller gets the TCP answer.
func TestLxUDPRetransmitR7TruncatedGoesTCP(t *testing.T) {
	const interval = 100 * time.Millisecond
	lxSetRetransmitInterval(t, interval)
	var (
		server   *lxScriptedUDPDNS
		listener net.Listener
	)
	for attempt := 0; listener == nil; attempt++ {
		server = lxServeScriptedUDPDNS(t, func(n int) lxDatagramAction {
			return lxDatagramAction{drop: n == 0, truncated: true}
		})
		var err error
		listener, err = net.Listen("tcp4", server.conn.LocalAddr().String())
		if err != nil {
			listener = nil
			if attempt == 5 {
				t.Fatal("no port free for both UDP and TCP: ", err)
			}
		}
	}
	t.Cleanup(func() { listener.Close() })
	tcpAnswer := net.IPv4(192, 0, 2, 7)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				var length uint16
				if binary.Read(conn, binary.BigEndian, &length) != nil {
					return
				}
				raw := make([]byte, length)
				if _, err := io.ReadFull(conn, raw); err != nil {
					return
				}
				var query mDNS.Msg
				if query.Unpack(raw) != nil {
					return
				}
				response := new(mDNS.Msg)
				response.SetReply(&query)
				response.Answer = []mDNS.RR{&mDNS.A{
					Hdr: mDNS.RR_Header{Name: query.Question[0].Name, Rrtype: mDNS.TypeA, Class: mDNS.ClassINET, Ttl: 60},
					A:   tcpAnswer,
				}}
				packed, err := response.Pack()
				if err != nil {
					return
				}
				binary.Write(conn, binary.BigEndian, uint16(len(packed)))
				conn.Write(packed)
			}()
		}
	}()
	transport := lxNewScriptedTransport(t, server, N.SystemDialer)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	response, err := transport.Exchange(ctx, lxQuery("example.com.", mDNS.TypeA, 0))
	if err != nil {
		t.Fatal(err)
	}
	if response.Truncated || len(response.Answer) != 1 {
		t.Fatalf("got the UDP answer (truncated=%v, %d records), want the TCP one", response.Truncated, len(response.Answer))
	}
	if record, isA := response.Answer[0].(*mDNS.A); !isA || !record.A.Equal(tcpAnswer) {
		t.Fatalf("got %v, want the TCP answer %s", response.Answer[0], tcpAnswer)
	}
	if received := server.received(); received != 2 {
		t.Fatalf("server received %d UDP datagrams, want 2", received)
	}
}

var errLxTestWrite = errors.New("lx test: write refused")

// lxFailingWriteDialer hands out connections whose writes fail from the n-th
// one on, as a socket does once the network under it is gone.
type lxFailingWriteDialer struct {
	N.Dialer
	failFrom int32
}

func (d *lxFailingWriteDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	conn, err := d.Dialer.DialContext(ctx, network, destination)
	if err != nil {
		return nil, err
	}
	return &lxFailingWriteConn{Conn: conn, failFrom: d.failFrom}, nil
}

type lxFailingWriteConn struct {
	net.Conn
	writes   atomic.Int32
	failFrom int32
}

func (c *lxFailingWriteConn) Write(p []byte) (int, error) {
	if c.writes.Add(1) >= c.failFrom {
		return 0, errLxTestWrite
	}
	return c.Conn.Write(p)
}

// T9: a retransmission cannot be written to the socket. The multiplexer drops
// the connection, the first transmission gets the connection error, and the
// query ends with it at once instead of waiting for its deadline.
func TestLxUDPRetransmitT9WriteErrorEndsQuery(t *testing.T) {
	const interval = 100 * time.Millisecond
	const deadline = 3 * time.Second
	lxSetRetransmitInterval(t, interval)
	server := lxServeScriptedUDPDNS(t, func(int) lxDatagramAction { return lxDatagramAction{drop: true} })
	transport := lxNewScriptedTransport(t, server, &lxFailingWriteDialer{Dialer: N.SystemDialer, failFrom: 2})
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	startTime := time.Now()
	_, err := transport.Exchange(ctx, lxQuery("example.com.", mDNS.TypeA, 0))
	elapsed := time.Since(startTime)
	if !errors.Is(err, errLxTestWrite) {
		t.Fatalf("got %v after %s, want the write error of the retransmission", err, elapsed.Round(time.Millisecond))
	}
	if elapsed < interval*8/10 || elapsed > deadline/2 {
		t.Fatalf("ended after %s, want about %s — at the failed retransmission, not at the %s deadline",
			elapsed.Round(time.Millisecond), interval, deadline)
	}
}
