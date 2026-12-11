package transport

// lx: SPEC 177 — the first A + AAAA pair on a freshly created UDP transport (on
// the NanoPi stand of the upstream syncs one of the two stays unanswered for
// the whole DNS timeout).
//
// TestLxUDPFirstPair* pin what the transport does right: both queries of a
// simultaneous pair leave on the fresh connection and both answers are
// delivered. TestLxUDPLostDatagram* and TestLxDNSClientRetry* pin what turns a
// single lost datagram into the 10 s hang: the transport sends a query once,
// and the client parks a retry of the same question behind the hung exchange.

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
)

// lxFakeUDPDNS answers the queries it receives and counts them, so a test can
// tell a query that never left from an answer that was never delivered.
type lxFakeUDPDNS struct {
	conn *net.UDPConn
	// delay holds every answer back, so the queries of a pair are in flight
	// together, as they are over a real path.
	delay time.Duration
	// drop is how many of the first datagrams get no answer.
	drop     atomic.Int32
	received atomic.Int32
	answered atomic.Int32
}

func lxServeUDPDNS(t *testing.T, delay time.Duration, drop int32) *lxFakeUDPDNS {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	server := &lxFakeUDPDNS{conn: conn, delay: delay}
	server.drop.Store(drop)
	t.Cleanup(func() { conn.Close() })
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, source, readErr := conn.ReadFromUDP(buffer)
			if readErr != nil {
				return
			}
			var query mDNS.Msg
			if query.Unpack(buffer[:n]) != nil {
				continue
			}
			server.received.Add(1)
			if server.drop.Add(-1) >= 0 {
				continue
			}
			response := new(mDNS.Msg)
			response.SetReply(&query)
			packed, packErr := response.Pack()
			if packErr != nil {
				continue
			}
			go func() {
				time.Sleep(server.delay)
				_, writeErr := conn.WriteToUDP(packed, source)
				if writeErr == nil {
					server.answered.Add(1)
				}
			}()
		}
	}()
	return server
}

func lxNewUDPTransport(t *testing.T, server *lxFakeUDPDNS) *UDPTransport {
	transport := NewUDPRaw(
		logger.NOP(),
		dns.NewTransportAdapter("udp", "lx-test", nil),
		N.SystemDialer,
		M.SocksaddrFromNet(server.conn.LocalAddr()),
	)
	t.Cleanup(func() { transport.multiplexer.Close() })
	return transport
}

func lxQuery(name string, qType uint16, udpSize uint16) *mDNS.Msg {
	message := new(mDNS.Msg)
	message.SetQuestion(name, qType)
	if udpSize > 0 {
		message.SetEdns0(udpSize, false)
	}
	return message
}

// lxExchangePair sends A and AAAA at once on a transport nobody used yet.
func lxExchangePair(transport *UDPTransport, timeout time.Duration, udpSize uint16, async bool) (errA error, errAAAA error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	exchange := func(message *mDNS.Msg) error {
		if !async {
			_, err := transport.Exchange(ctx, message)
			return err
		}
		done := make(chan error, 1)
		transport.ExchangeAsync(ctx, message, func(_ *mDNS.Msg, err error) { done <- err })
		return <-done
	}
	start := make(chan struct{})
	var group sync.WaitGroup
	group.Add(2)
	go func() {
		defer group.Done()
		<-start
		errA = exchange(lxQuery("example.com.", mDNS.TypeA, udpSize))
	}()
	go func() {
		defer group.Done()
		<-start
		errAAAA = exchange(lxQuery("example.com.", mDNS.TypeAAAA, udpSize))
	}()
	close(start)
	group.Wait()
	return
}

func lxRunFirstPair(t *testing.T, udpSize uint16, async bool) {
	// A round ends as soon as both answers are in; the budget is wide so a busy
	// machine does not turn a late answer into a lost one.
	const rounds = 100
	var lost, unsent int
	for round := 0; round < rounds; round++ {
		server := lxServeUDPDNS(t, 2*time.Millisecond, 0)
		transport := lxNewUDPTransport(t, server)
		errA, errAAAA := lxExchangePair(transport, 5*time.Second, udpSize, async)
		transport.multiplexer.Close()
		if errA == nil && errAAAA == nil {
			continue
		}
		lost++
		received, answered := server.received.Load(), server.answered.Load()
		if received < 2 {
			unsent++
		}
		t.Logf("round %d: A=%v AAAA=%v; server received %d, answered %d", round, errA, errAAAA, received, answered)
	}
	if lost > 0 {
		t.Fatalf("%d of %d first pairs lost a query (%d of them never reached the server)", lost, rounds, unsent)
	}
}

func TestLxUDPFirstPair(t *testing.T) {
	lxRunFirstPair(t, 0, false)
}

func TestLxUDPFirstPairAsync(t *testing.T) {
	lxRunFirstPair(t, 0, true)
}

// Queries with an EDNS0 size above the transport's 2048 default make the first
// of them reset the connection pool (UDPTransport.updateUDPSize).
func TestLxUDPFirstPairLargeEDNS0(t *testing.T) {
	lxRunFirstPair(t, 4096, true)
}

// One datagram of the first pair is lost on the path; the server is up and
// answers everything else at once. The query whose datagram was lost has to be
// answered well before its deadline.
func TestLxUDPLostDatagramOfFirstPair(t *testing.T) {
	const deadline = 3 * time.Second // stands for the 10 s C.DNSTimeout
	server := lxServeUDPDNS(t, 2*time.Millisecond, 1)
	transport := lxNewUDPTransport(t, server)
	startTime := time.Now()
	errA, errAAAA := lxExchangePair(transport, deadline, 0, true)
	elapsed := time.Since(startTime)
	t.Logf("A=%v AAAA=%v after %s; server received %d datagram(s), answered %d",
		errA, errAAAA, elapsed.Round(time.Millisecond), server.received.Load(), server.answered.Load())
	if errA != nil || errAAAA != nil {
		t.Fatalf("a query of the pair stayed unanswered until its deadline: the transport sent it once (%d datagrams for 2 queries) and never again",
			server.received.Load())
	}
}

// The client asks again 300 ms after the query whose datagram was lost, as a
// stub resolver does. The retry has to be answered long before the first
// exchange runs out of time.
func TestLxDNSClientRetryAfterLostDatagram(t *testing.T) {
	const timeout = 3 * time.Second // stands for the 10 s C.DNSTimeout
	server := lxServeUDPDNS(t, 2*time.Millisecond, 1)
	transport := lxNewUDPTransport(t, server)
	client := dns.NewClient(dns.ClientOptions{
		Context: context.Background(),
		Timeout: timeout,
		Logger:  logger.NOP(),
	})
	firstDone := make(chan error, 1)
	go func() {
		_, err := client.Exchange(context.Background(), transport, lxQuery("example.com.", mDNS.TypeA, 0), adapter.DNSQueryOptions{}, nil)
		firstDone <- err
	}()
	time.Sleep(300 * time.Millisecond)
	retryStart := time.Now()
	_, retryErr := client.Exchange(context.Background(), transport, lxQuery("example.com.", mDNS.TypeA, 0), adapter.DNSQueryOptions{}, nil)
	retryElapsed := time.Since(retryStart)
	firstErr := <-firstDone
	t.Logf("first=%v; retry=%v after %s; server received %d datagram(s)",
		firstErr, retryErr, retryElapsed.Round(time.Millisecond), server.received.Load())
	if retryErr != nil {
		t.Fatal("retry failed: ", retryErr)
	}
	if retryElapsed > timeout/2 {
		t.Fatalf("the retry waited %s for the first exchange to time out: nothing asked the server again", retryElapsed.Round(time.Millisecond))
	}
}

// A query raises the EDNS0 size while another is in flight on the shared
// connection: UDPTransport.updateUDPSize resets the pool, the connection under
// the first query is closed although nothing failed. The first query has to be
// answered, not ended with "use of closed network connection" (the CI flake of
// TestLxUDPFirstPairLargeEDNS0, made deterministic).
func TestLxUDPResetUnderInFlightQuery(t *testing.T) {
	server := lxServeUDPDNS(t, 300*time.Millisecond, 0)
	transport := lxNewUDPTransport(t, server)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	firstDone := make(chan error, 1)
	transport.ExchangeAsync(ctx, lxQuery("example.com.", mDNS.TypeA, 0), func(_ *mDNS.Msg, err error) { firstDone <- err })
	for server.received.Load() < 1 {
		time.Sleep(time.Millisecond)
	}
	_, secondErr := transport.Exchange(ctx, lxQuery("example.com.", mDNS.TypeAAAA, 4096))
	firstErr := <-firstDone
	if firstErr != nil || secondErr != nil {
		t.Fatalf("A=%v AAAA=%v; server received %d, answered %d", firstErr, secondErr, server.received.Load(), server.answered.Load())
	}
}

// Closing the transport under a pending query still ends the query at once:
// the repeat after a pool reset does not turn Close into a wait for the deadline.
func TestLxUDPCloseUnderInFlightQuery(t *testing.T) {
	server := lxServeUDPDNS(t, 0, 1<<20)
	transport := lxNewUDPTransport(t, server)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	transport.ExchangeAsync(ctx, lxQuery("example.com.", mDNS.TypeA, 0), func(_ *mDNS.Msg, err error) { done <- err })
	for server.received.Load() < 1 {
		time.Sleep(time.Millisecond)
	}
	startTime := time.Now()
	transport.multiplexer.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("query answered by a closed transport")
		}
		if elapsed := time.Since(startTime); elapsed > 500*time.Millisecond {
			t.Fatalf("query ended %s after Close", elapsed.Round(time.Millisecond))
		}
	case <-time.After(3 * time.Second):
		t.Fatal("query still pending 3 s after Close")
	}
}
