//go:build with_lx_command

package daemon_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"

	"github.com/stretchr/testify/require"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
)

// SPEC 015 §3.8 over a started core: the servers of the tunnels run in the same
// core on loopback, the target is a server of the test behind the tunnel address.

type readyStand struct {
	service *daemon.StartedService
	port    string // of the target
}

func freeTCPPort(t *testing.T) int {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

func freeUDPPort(t *testing.T) int {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).Port
}

// masqueNodes is a server and the clients "peer" (options of the caller) and "dead"
// (on_demand, nobody listens at its server). The address of the server in the tunnel
// is 10.99.0.1.
func masqueNodes(t *testing.T, peerOptions string) string {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "device.test"},
		DNSNames:     []string{"device.test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	require.NoError(t, err)
	keyContent, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	lines := func(blockType string, content []byte) string {
		encoded, _ := json.Marshal(strings.Split(strings.TrimSpace(string(pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: content}))), "\n"))
		return string(encoded)
	}
	port := freeTCPPort(t)
	client := `{"type":"masque-client","tag":"%s","server":"127.0.0.1","server_port":%d,"version":2,"tls":{"enabled":true,"server_name":"device.test","certificate":` + lines("CERTIFICATE", certificate) + `}%s}`
	return fmt.Sprintf(`{"type":"masque-server","tag":"masque-server","listen":"127.0.0.1","listen_port":%d,"version":[2],"address":["10.99.0.1/24"],"tls":{"enabled":true,"server_name":"device.test","certificate":%s,"key":%s}},`,
		port, lines("CERTIFICATE", certificate), lines("PRIVATE KEY", keyContent)) +
		fmt.Sprintf(client, "peer", port, peerOptions) + "," +
		fmt.Sprintf(client, "dead", freeTCPPort(t), `,"on_demand":true`)
}

// wireGuardNodes is a server and the clients "wg" (options of the caller, its server at
// address) and "wg-dead" (nobody answers). The address of the server in the tunnel is
// 10.98.0.1.
func wireGuardNodes(t *testing.T, address string, options string) string {
	keys := make([]wgtypes.Key, 3)
	for i := range keys {
		var err error
		keys[i], err = wgtypes.GeneratePrivateKey()
		require.NoError(t, err)
	}
	port := freeUDPPort(t)
	client := func(tag string, key wgtypes.Key, own string, address string, port int, options string) string {
		return fmt.Sprintf(`{"type":"wireguard","tag":"%s","mtu":1200,"address":["%s"],"private_key":"%s","peers":[{"address":"%s","port":%d,"public_key":"%s","allowed_ips":["0.0.0.0/0"]}]%s}`,
			tag, own, key, address, port, keys[0].PublicKey(), options)
	}
	return fmt.Sprintf(`{"type":"wireguard","tag":"wg-server","mtu":1200,"address":["10.98.0.1/32"],"private_key":"%s","listen_port":%d,"peers":[{"public_key":"%s","allowed_ips":["10.98.0.2/32"]}]},`,
		keys[0], port, keys[1].PublicKey()) +
		client("wg", keys[1], "10.98.0.2/32", address, port, options) + "," +
		client("wg-dead", keys[2], "10.98.0.3/32", "127.0.0.1", freeUDPPort(t), "")
}

func newReadyStand(t *testing.T, endpoints ...string) *readyStand {
	t.Helper()
	t.Chdir(t.TempDir()) // the started core writes its cache file into the working directory
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	t.Cleanup(target.Close)
	_, port, err := net.SplitHostPort(target.Listener.Addr().String())
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	t.Cleanup(cancel)
	s := &readyStand{service: daemon.NewStartedService(daemon.ServiceOptions{Context: ctx}), port: port}
	t.Cleanup(s.service.Close)
	require.NoError(t, s.service.StartOrReloadService(ctx, `{"log": {"disabled": true},
"endpoints": [`+strings.Join(endpoints, ",")+`],
"outbounds": [{"type": "direct", "tag": "direct"}],
"route": {"final": "direct", "rules": [{"inbound": ["masque-server", "wg-server"], "ip_cidr": ["127.0.0.0/8"], "outbound": "direct"}]}}`, nil))
	t.Cleanup(func() { s.service.CloseService() })
	return s
}

func (s *readyStand) test(ctx context.Context, tag, address string, timeout time.Duration) string {
	response, err := s.service.URLTestOutbound(ctx, &daemon.URLTestOutboundRequest{OutboundTag: tag, Link: "http://" + address + ":" + s.port, Timeout: uint32(timeout.Milliseconds())})
	if err != nil {
		return err.Error()
	}
	return response.Error
}

func (s *readyStand) masqueState(t *testing.T, tag string) string {
	t.Helper()
	status, err := s.service.GetMasqueStatus(context.Background(), &daemon.MasqueStatusRequest{Tag: tag})
	require.NoError(t, err)
	return status.State
}

func (s *readyStand) requireAsleep(t *testing.T, tag string) {
	t.Helper()
	require.Eventually(t, func() bool { return s.masqueState(t, tag) == adapter.EndpointStateAsleep }, 10*time.Second, 5*time.Millisecond, "%s does not sleep", tag)
}

const (
	masqueTarget    = "10.99.0.1"
	wireGuardTarget = "10.98.0.1"
)

func TestLxProbeReadyRightAfterStart(t *testing.T) {
	s := newReadyStand(t, masqueNodes(t, ""), wireGuardNodes(t, "127.0.0.1", ""))
	require.Empty(t, s.test(t.Context(), "peer", masqueTarget, 10*time.Second))
	require.Empty(t, s.test(t.Context(), "wg", wireGuardTarget, 10*time.Second))
	fetched, err := s.service.GetURLViaOutbound(t.Context(), &daemon.GetURLViaOutboundRequest{OutboundTag: "peer", Link: "http://" + masqueTarget + ":" + s.port, Timeout: 10000})
	require.NoError(t, err)
	require.Empty(t, fetched.Error)
	require.EqualValues(t, http.StatusNoContent, fetched.HttpStatus)
}

// Asleep, measured, asleep again; the same for two measurements at once.
func TestLxProbeReadyOnDemand(t *testing.T) {
	s := newReadyStand(t, masqueNodes(t, `,"on_demand":true`))
	s.requireAsleep(t, "peer")
	require.Empty(t, s.test(t.Context(), "peer", masqueTarget, 10*time.Second))
	s.requireAsleep(t, "peer")

	results := make(chan string, 2)
	for range 2 {
		go func() { results <- s.test(context.Background(), "peer", masqueTarget, 10*time.Second) }()
	}
	require.Empty(t, <-results)
	require.Empty(t, <-results)
	s.requireAsleep(t, "peer")
}

// The node dials through an on_demand one that sleeps.
func TestLxProbeReadyChain(t *testing.T) {
	s := newReadyStand(t, masqueNodes(t, `,"on_demand":true`), wireGuardNodes(t, masqueTarget, `,"on_demand":true,"detour":"peer"`))
	s.requireAsleep(t, "peer")
	require.Empty(t, s.test(t.Context(), "wg", wireGuardTarget, 15*time.Second))
	s.requireAsleep(t, "peer")
}

// A dead server: the time of the caller and the reason of the node. A canceled call
// ends at once. Either way the node goes back to sleep.
func TestLxProbeReadyDeadServer(t *testing.T) {
	s := newReadyStand(t, masqueNodes(t, ""), wireGuardNodes(t, "127.0.0.1", ""))
	begin := time.Now()
	failure := s.test(t.Context(), "dead", masqueTarget, 1500*time.Millisecond)
	require.Contains(t, failure, "endpoint is not ready yet: ")
	require.Contains(t, failure, "refused")
	require.GreaterOrEqual(t, time.Since(begin), 1400*time.Millisecond)
	require.Less(t, time.Since(begin), 5*time.Second)
	s.requireAsleep(t, "dead")

	require.Contains(t, s.test(t.Context(), "wg-dead", wireGuardTarget, 1500*time.Millisecond), "no handshake with the peer")

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(300*time.Millisecond, cancel)
	begin = time.Now()
	require.NotEmpty(t, s.test(ctx, "dead", masqueTarget, 30*time.Second))
	require.Less(t, time.Since(begin), 10*time.Second)
	s.requireAsleep(t, "dead")
}

func TestLxProbeReadyDisabled(t *testing.T) {
	s := newReadyStand(t, wireGuardNodes(t, "127.0.0.1", ""))
	_, err := s.service.SetEndpointEnabled(t.Context(), &daemon.SetEndpointEnabledRequest{Tag: "wg", Enabled: false})
	require.NoError(t, err)
	begin := time.Now()
	require.Equal(t, "WireGuard endpoint is disabled", s.test(t.Context(), "wg", wireGuardTarget, 30*time.Second))
	require.Less(t, time.Since(begin), 10*time.Second)
}
