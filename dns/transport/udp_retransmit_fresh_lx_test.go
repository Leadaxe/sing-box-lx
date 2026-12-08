//go:build with_lx_command

package transport

// lx: SPEC 177 — rule R8 of
// SPECS/TASKS/177-DNS_UDP_QUERY_RETRANSMIT/ALGORITHM.md. The fresh=true flag
// of a connection test lives in the trace, which exists only with
// with_lx_command.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/lxtrace"
	N "github.com/sagernet/sing/common/network"

	mDNS "github.com/miekg/dns"
)

// R8: a query of a connection test with fresh=true is not retransmitted.
func TestLxUDPRetransmitR8FreshDoesNotRetransmit(t *testing.T) {
	const interval = 100 * time.Millisecond
	lxSetRetransmitInterval(t, interval)
	server := lxServeScriptedUDPDNS(t, func(int) lxDatagramAction { return lxDatagramAction{drop: true} })
	transport := lxNewScriptedTransport(t, server, N.SystemDialer)
	traced, trace, _ := tracedDNS(lxtrace.Options{Fresh: true})
	defer trace.Finish(nil)
	ctx, cancel := context.WithTimeout(traced, 5*interval)
	defer cancel()
	_, err := transport.Exchange(ctx, lxQuery("example.com.", mDNS.TypeA, 0))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want the deadline error", err)
	}
	time.Sleep(2 * interval)
	if received := server.received(); received != 1 {
		t.Fatalf("server received %d datagrams from a fresh=true test, want 1", received)
	}
}
