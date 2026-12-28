package wireguard_test

// lx: SPEC 212 — which nodes of a config start their handshakes with IPv4, and a
// live chain whose upper node has its server by name.

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

func startsWithIPv4(t *testing.T, instance *box.Box, tag string) bool {
	t.Helper()
	endpoint, loaded := instance.Endpoint().Get(tag)
	require.True(t, loaded, tag)
	return endpoint.(interface{ IPv4FirstForTest() bool }).IPv4FirstForTest()
}

func TestIPv4First_config(t *testing.T) {
	key, _ := chainKeyPair(t)
	_, public := chainKeyPair(t)
	node := func(tag string, fields string) string {
		return fmt.Sprintf(`{"type":"wireguard","tag":%q,%s"address":["10.90.0.2/32"],"private_key":%q,"peers":[{"address":"server.test","port":2408,"public_key":%q,"allowed_ips":["0.0.0.0/0"]}]}`, tag, fields, key, public)
	}
	config := func(dns string, resolver string) string {
		return fmt.Sprintf(`{
	"log":{"disabled":true},
	"dns":{%s"servers":[{"type":"hosts","tag":"hosts","predefined":{"server.test":["127.0.0.1","::1"]}},{"type":"local","tag":"local"}]},
	"endpoints":[%s,%s,%s,%s,%s,%s,%s,%s,%s,%s],
	"outbounds":[
	 {"type":"direct","tag":"direct"},
	 {"type":"selector","tag":"to-low","outbounds":["low","socks"]},
	 {"type":"selector","tag":"to-socks","outbounds":["low","socks"],"default":"socks"},
	 {"type":"urltest","tag":"auto","outbounds":["low"],"url":"http://127.0.0.1:1/","interval":"10m"},
	 {"type":"selector","tag":"nested","outbounds":["to-low"]},
	 {"type":"socks","tag":"socks","server":"127.0.0.1","server_port":1},
	 {"type":"socks","tag":"socks-over-low","server":"127.0.0.1","server_port":1,"detour":"low"}],
	"route":{"final":"direct","default_domain_resolver":%s}}`, dns,
			node("low", ""),
			node("over-low", `"detour":"low",`),
			node("over-selector", `"detour":"to-low",`),
			node("over-urltest", `"detour":"auto",`),
			node("over-nested", `"detour":"nested",`),
			node("over-hop", `"detour":"socks-over-low",`),
			node("over-socks", `"detour":"socks",`),
			node("over-selected-socks", `"detour":"to-socks",`),
			node("own-strategy", `"detour":"low","domain_resolver":{"server":"hosts","strategy":"prefer_ipv6"},`),
			node("own-resolver", `"detour":"low","domain_resolver":"hosts",`),
			resolver)
	}
	over := []string{"over-low", "over-selector", "over-urltest", "over-nested", "over-hop", "own-resolver"}

	instance := startChainBox(t, config("", `"hosts"`))
	for _, tag := range over {
		require.True(t, startsWithIPv4(t, instance, tag), tag)
	}
	for _, tag := range []string{"low", "over-socks", "over-selected-socks", "own-strategy"} {
		require.False(t, startsWithIPv4(t, instance, tag), tag)
	}
	// A group counts by its choice at the moment.
	group, _ := instance.Outbound().Outbound("to-low")
	require.True(t, group.(interface{ SelectOutbound(tag string) bool }).SelectOutbound("socks"))
	require.False(t, startsWithIPv4(t, instance, "over-selector"))
	require.False(t, startsWithIPv4(t, instance, "over-nested"))

	for name, content := range map[string]string{
		"dns.strategy":            config(`"strategy":"prefer_ipv4",`, `"hosts"`),
		"default_domain_resolver": config("", `{"server":"hosts","strategy":"prefer_ipv6"}`),
	} {
		instance = startChainBox(t, content)
		for _, tag := range over {
			if name == "default_domain_resolver" && tag == "own-resolver" {
				continue // has a resolver of its own, without a strategy
			}
			require.False(t, startsWithIPv4(t, instance, tag), "%s: %s", name, tag)
		}
	}
}

// Both addresses of the name lead to the server, and every handshake finds the
// IPv4 one.
func TestIPv4First_chain(t *testing.T) {
	for _, detour := range []string{"outer", "select", "auto"} {
		t.Run(detour, func(t *testing.T) {
			chain := newNamedWGChain(t, detour)
			server := func() netip.Addr {
				statuses := chain.inner.(adapter.PeerStatusReporter).PeerStatuses()
				require.Len(t, statuses, 1)
				return netip.MustParseAddrPort(statuses[0].Endpoint).Addr()
			}
			started := time.Now()
			conn := chain.open()
			require.Less(t, time.Since(started), 4*time.Second, "the first handshake was lost")
			require.Equal(t, "10.90.0.1", server().String())
			for range 2 {
				chain.inner.InterfaceUpdated(t.Context())
				time.Sleep(100 * time.Millisecond)
				chain.ping(conn)
				require.Equal(t, "10.90.0.1", server().String())
			}
		})
	}
}
