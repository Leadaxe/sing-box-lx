package transport

// lx: SPEC 177 — retransmission of an unanswered UDP query. The rules are in
// SPECS/TASKS/177-DNS_UDP_QUERY_RETRANSMIT/ALGORITHM.md.
//
// Upstream writes a UDP query once and waits for the answer until the query's
// deadline (C.DNSTimeout, 10 s). A single lost datagram therefore costs the
// whole timeout, and the client cannot help itself: dns.Client parks a retry of
// the same question behind the exchange that is still waiting (beginExchange,
// cacheLock), so the stub resolver's own retransmissions never reach the
// server.
//
// Here the transport asks again on the same shared connection while the first
// attempt is still unanswered: after 1 s, then 2 s, then 4 s (datagrams at 0,
// 1, 3 and 7 s of a 10 s deadline), three retransmissions at most. The first
// answer wins and cancels the rest. Errors are the first attempt's. A
// retransmission that cannot be written takes the shared connection down in the
// multiplexer, and the first attempt ends with that connection error.
//
// The seam is in UDPTransport, so it covers every NewUDPRaw user as well: the
// local, resolved, tailscale, openvpn and openconnect DNS transports. The
// client's parking of identical questions is untouched — a retry still waits,
// only not for long.
//
// A reset of the connection pool under the first send (UDPTransport.Reset when
// a query raises the EDNS0 size, the router's reset of its transports) ends that
// send with net.ErrClosed although the connection did not fail: the reset just
// replaced it. The error comes bare from the pool when the query was waiting
// for its answer, and wrapped as a write error when the reset closed the
// connection between its acquire and the write. Such a send is repeated at
// once on the new connection, at most udpRetransmitLimitLx times; a closed transport fails each repeat at once, so
// Close still ends the query without delay.

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	mDNS "github.com/miekg/dns"
)

// The interval before the first retransmission and the cap on retransmissions
// of one query (ALGORITHM.md §3). Variables so the tests can shorten them.
var (
	udpRetransmitIntervalLx = time.Second
	udpRetransmitLimitLx    = 3
)

func (t *UDPTransport) exchangeLx(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	done := make(chan struct{})
	var (
		response *mDNS.Msg
		err      error
	)
	t.exchangeAsyncLx(ctx, message, func(callbackResponse *mDNS.Msg, callbackErr error) {
		response = callbackResponse
		err = callbackErr
		close(done)
	})
	<-done
	return response, err
}

func (t *UDPTransport) exchangeAsyncLx(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	if isFreshLx(ctx) {
		// a fresh=true connection test dials a connection per acquire (SPEC 139)
		t.multiplexer.ExchangeAsync(ctx, message, callback)
		return
	}
	attemptCtx, cancel := context.WithCancel(ctx)
	var (
		access   sync.Mutex
		finished bool
		timer    *time.Timer
		interval = udpRetransmitIntervalLx
		limit    = udpRetransmitLimitLx
		sent     int
	)
	finish := func(response *mDNS.Msg, err error) {
		access.Lock()
		if finished {
			access.Unlock()
			return
		}
		finished = true
		if timer != nil {
			timer.Stop()
		}
		access.Unlock()
		cancel()
		callback(response, err)
	}
	var retransmit func()
	retransmit = func() {
		access.Lock()
		if finished {
			access.Unlock()
			return
		}
		sent++
		if sent < limit {
			interval *= 2
			timer = time.AfterFunc(interval, retransmit)
		}
		access.Unlock()
		t.multiplexer.ExchangeAsync(attemptCtx, message, func(response *mDNS.Msg, err error) {
			if err == nil {
				finish(response, nil)
			}
		})
	}
	var (
		resets    int
		firstSend func(response *mDNS.Msg, err error)
	)
	firstSend = func(response *mDNS.Msg, err error) {
		if errors.Is(err, net.ErrClosed) && attemptCtx.Err() == nil {
			access.Lock()
			resend := !finished && resets < udpRetransmitLimitLx
			resets++
			access.Unlock()
			if resend {
				t.multiplexer.ExchangeAsync(attemptCtx, message, firstSend)
				return
			}
		}
		finish(response, err)
	}
	access.Lock()
	timer = time.AfterFunc(interval, retransmit)
	access.Unlock()
	t.multiplexer.ExchangeAsync(attemptCtx, message, firstSend)
}
