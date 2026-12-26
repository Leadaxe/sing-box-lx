package dns

import (
	"context"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// lx: SPEC 204 C4 — the router tells a name without addresses of the family
// from a lookup that failed.
func TestLookupEmptyResult_LX(t *testing.T) {
	t.Parallel()
	logger := log.NewNOPFactory().NewLogger("dns")
	lookup := func(transport *fakeDNSTransport, strategy C.DomainStrategy) ([]netip.Addr, error) {
		router := &Router{ctx: context.Background(), logger: logger, client: NewClient(ClientOptions{Context: context.Background(), Logger: logger})}
		return router.Lookup(t.Context(), "example.org", adapter.DNSQueryOptions{Transport: transport, Strategy: strategy})
	}
	address := netip.MustParseAddr("2001:db8::1")
	addresses, err := lookup(&fakeDNSTransport{tag: "a", address: address}, C.DomainStrategyIPv6Only)
	require.NoError(t, err)
	require.Equal(t, []netip.Addr{address}, addresses)
	_, err = lookup(&fakeDNSTransport{tag: "a", address: address}, C.DomainStrategyIPv4Only)
	require.ErrorIs(t, err, ErrEmptyResultLx)
	require.EqualError(t, err, "lookup example.org: empty result")
	_, err = lookup(&fakeDNSTransport{tag: "a", rcode: mDNS.RcodeNameError}, C.DomainStrategyIPv4Only)
	require.ErrorIs(t, err, RcodeNameError)
	for _, failed := range []*fakeDNSTransport{{tag: "a", rcode: mDNS.RcodeServerFailure}, {tag: "a", exchangeErr: context.DeadlineExceeded}} {
		_, err = lookup(failed, C.DomainStrategyIPv4Only)
		require.Error(t, err)
		require.NotErrorIs(t, err, ErrEmptyResultLx)
		require.NotErrorIs(t, err, RcodeNameError)
	}
}
