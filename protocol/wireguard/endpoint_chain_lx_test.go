package wireguard_test

// lx: SPEC 210 — a live chain on loopback: the WireGuard endpoint `inner` runs
// through the AmneziaWG endpoint `outer`. The idle tick is called by hand with a
// window of a nanosecond, so a night takes milliseconds.

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

type chainEndpoint interface {
	adapter.Endpoint
	adapter.IdleSuspendable
	adapter.IdleStateReporter
	adapter.InterfaceUpdateListener
}

type wgChain struct {
	t            *testing.T
	inner, outer chainEndpoint
	echo         M.Socksaddr
}

func chainKeyPair(t *testing.T) (private string, public string) {
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, err)
	return base64.StdEncoding.EncodeToString(key.Bytes()), base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
}

var nextUDPPort atomic.Uint32

// chainUDPPort looks below the ports the systems hand out by themselves, or another
// socket of the tests may get the port in between. transport/wireguard, tested at
// the same time, has the ports from 20000, lx-test/chain those from 15000.
func chainUDPPort(t *testing.T) int {
	t.Helper()
	nextUDPPort.CompareAndSwap(0, uint32(os.Getpid())*64)
	for range 1000 {
		port := int(10000 + nextUDPPort.Add(1)%5000)
		socket, err := net.ListenUDP("udp", &net.UDPAddr{Port: port})
		if err == nil {
			socket.Close()
			return port
		}
	}
	t.Fatal("no free UDP port")
	return 0
}

func startChainBox(t *testing.T, content string) *box.Box {
	ctx, cancel := context.WithCancel(service.ExtendContext(include.Context(context.Background())))
	t.Cleanup(cancel)
	options, err := json.UnmarshalExtendedContext[option.Options](ctx, []byte(content))
	require.NoError(t, err)
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, err)
	t.Cleanup(func() { instance.Close() })
	require.NoError(t, instance.Start())
	return instance
}

func newWGChain(t *testing.T, detour string) *wgChain {
	return newWGChainTo(t, detour, "10.90.0.1", nil)
}

// newNamedWGChain gives the server of `inner` by a name with an address of each
// family (SPEC 212).
func newNamedWGChain(t *testing.T, detour string) *wgChain {
	return newWGChainTo(t, detour, "server.test", nil)
}

// relays, if set, stand in front of both servers, and `outer` is a plain
// WireGuard endpoint then, with the options it gives.
func newWGChainTo(t *testing.T, detour string, server string, relays *chainRelays) *wgChain {
	echo, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { echo.Close() })
	go func() {
		for {
			conn, acceptErr := echo.Accept()
			if acceptErr != nil {
				return
			}
			go func() {
				defer conn.Close()
				io.Copy(conn, conn)
			}()
		}
	}()

	awg := `"jc":2,"jmin":8,"jmax":16,"s1":11,"s2":13,"h1":223456701,"h2":223456702,"h3":223456703,"h4":223456704,`
	outerPort, innerPort := chainUDPPort(t), chainUDPPort(t)
	outerServerPort, innerServerPort := outerPort, innerPort
	outerOptions, outbounds := awg, ""
	if relays != nil {
		awg, outerOptions = "", relays.outerOptions
		outerPort, innerPort = relays.outer.start(t, outerServerPort), relays.inner.start(t, innerServerPort)
		if relays.chain {
			detour, outbounds = "", `{"type":"chain","tag":"chain","outbounds":["outer","inner"]},`
		}
	}
	outerKey, outerPublic := chainKeyPair(t)
	innerKey, innerPublic := chainKeyPair(t)
	outerServerKey, outerServerPublic := chainKeyPair(t)
	innerServerKey, innerServerPublic := chainKeyPair(t)
	startChainBox(t, fmt.Sprintf(`{
	"log":{"disabled":true},
	"endpoints":[
	 {"type":"wireguard","tag":"outer-server","mtu":1360,"address":["10.90.0.1/24","fd90::1/64"],"private_key":%q,"listen_port":%d,%s"peers":[{"public_key":%q,"allowed_ips":["10.90.0.2/32","fd90::2/128"]}]},
	 {"type":"wireguard","tag":"inner-server","mtu":1280,"address":["10.91.0.1/24"],"private_key":%q,"listen_port":%d,"peers":[{"public_key":%q,"allowed_ips":["10.91.0.2/32"]}]}],
	"outbounds":[{"type":"direct","tag":"direct"}],
	"route":{"rules":[{"action":"route-options","override_address":"127.0.0.1"},{"action":"route","outbound":"direct"}]}}`,
		outerServerKey, outerServerPort, awg, outerPublic, innerServerKey, innerServerPort, innerPublic))
	client := startChainBox(t, fmt.Sprintf(`{
	"log":{"disabled":true},
	"dns":{"servers":[{"type":"hosts","tag":"hosts","predefined":{"server.test":["10.90.0.1","fd90::1"]}}]},
	"endpoints":[
	 {"type":"wireguard","tag":"outer","mtu":1360,"address":["10.90.0.2/24","fd90::2/64"],"private_key":%q,%s"peers":[{"address":"127.0.0.1","port":%d,"public_key":%q,"allowed_ips":["10.90.0.1/32","fd90::1/128"]}]},
	 {"type":"wireguard","tag":"inner","mtu":1280,"detour":%q,"address":["10.91.0.2/24"],"private_key":%q,"peers":[{"address":%q,"port":%d,"public_key":%q,"allowed_ips":["10.91.0.1/32"]}]}],
	"outbounds":[%s
	 {"type":"direct","tag":"direct"},
	 {"type":"selector","tag":"select","outbounds":["outer"]},
	 {"type":"urltest","tag":"auto","outbounds":["outer"],"url":"http://10.90.0.1:1/","interval":"10m"}],
	"route":{"final":"inner","default_domain_resolver":"hosts"}}`,
		outerKey, outerOptions, outerPort, outerServerPublic, detour, innerKey, server, innerPort, innerServerPublic, outbounds))

	endpoint := func(tag string) chainEndpoint {
		found, loaded := client.Outbound().Outbound(tag)
		require.True(t, loaded)
		return found.(chainEndpoint)
	}
	return &wgChain{
		t:     t,
		inner: endpoint("inner"),
		outer: endpoint("outer"),
		echo:  M.ParseSocksaddrHostPort("10.91.0.1", uint16(echo.Addr().(*net.TCPAddr).Port)),
	}
}

func (c *wgChain) open() net.Conn {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := c.inner.DialContext(ctx, N.NetworkTCP, c.echo)
	require.NoError(c.t, err)
	c.t.Cleanup(func() { conn.Close() })
	c.ping(conn)
	return conn
}

func (c *wgChain) ping(conn net.Conn) {
	c.t.Helper()
	require.NoError(c.t, conn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err := conn.Write([]byte("ping"))
	require.NoError(c.t, err)
	_, err = io.ReadFull(conn, make([]byte, 4))
	require.NoError(c.t, err)
}

// tick is one idle tick long after the last dial.
func (c *wgChain) tick() {
	time.Sleep(10 * time.Millisecond)
	for _, endpoint := range []chainEndpoint{c.outer, c.inner} {
		endpoint.SuspendIfIdle(true, time.Nanosecond, time.Nanosecond)
	}
}

func (c *wgChain) requireAwake() {
	c.t.Helper()
	for range 5 {
		c.tick()
		require.Equal(c.t, adapter.EndpointStateUp, c.inner.IdleState().State, "the endpoint above has a live connection")
		require.Equal(c.t, adapter.EndpointStateUp, c.outer.IdleState().State, "asleep under a live endpoint")
	}
}

func (c *wgChain) requireBothSleep() {
	c.t.Helper()
	require.Eventually(c.t, func() bool {
		c.tick()
		return c.inner.IdleState().State == adapter.EndpointStateAsleep && c.outer.IdleState().State == adapter.EndpointStateAsleep
	}, 10*time.Second, 20*time.Millisecond, "an idle chain must fall asleep whole")
}

func TestWGChain_lowerSleepsAfterUpper(t *testing.T) {
	for _, detour := range []string{"outer", "select", "auto"} {
		t.Run(detour, func(t *testing.T) {
			chain := newWGChain(t, detour)
			for range 2 { // the second round wakes the chain from above
				conn := chain.open()
				chain.requireAwake()
				chain.ping(conn)
				conn.Close()
				chain.requireBothSleep()
			}
		})
	}
}

// The endpoint above reopens its socket when the network changes: the new one
// counts, the old one does not.
func TestWGChain_networkChange(t *testing.T) {
	chain := newWGChain(t, "outer")
	conn := chain.open()
	for range 3 {
		chain.inner.InterfaceUpdated(context.Background())
		time.Sleep(100 * time.Millisecond)
		chain.ping(conn)
		chain.requireAwake()
	}
	conn.Close()
	chain.requireBothSleep()
}

// A UDP flow of an application is not a socket of a node: a silent one does not
// keep the endpoint awake, as before.
func TestWGChain_applicationUDPDoesNotCount(t *testing.T) {
	chain := newWGChain(t, "outer")
	conn, err := chain.outer.ListenPacket(context.Background(), M.ParseSocksaddr("10.90.0.1:9"))
	require.NoError(t, err)
	defer conn.Close()
	chain.requireBothSleep()
}
