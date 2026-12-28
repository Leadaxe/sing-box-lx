//go:build with_lx_command && with_clash_api

package daemon_test

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

// SPEC 015 §3.8 — GET /proxies/{name}/delay of the Clash API over a started core. The
// API takes https targets only: example.com, a name in the certificate of httptest,
// resolves to the tunnel address of the server.

type clashStand struct {
	readyStand
	api  string
	link string
}

func newClashStand(t *testing.T, endpoints string) *clashStand {
	t.Helper()
	t.Chdir(t.TempDir()) // the started core writes its cache file into the working directory
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(2 * time.Millisecond) // the API takes a delay of 0 for a failure
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(target.Close)
	_, port, err := net.SplitHostPort(target.Listener.Addr().String())
	require.NoError(t, err)
	trusted := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: target.Certificate().Raw}))
	controller := fmt.Sprint("127.0.0.1:", freeTCPPort(t))
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	t.Cleanup(cancel)
	s := &clashStand{api: "http://" + controller, link: "https://example.com:" + port}
	s.port = port
	s.service = daemon.NewStartedService(daemon.ServiceOptions{Context: ctx})
	t.Cleanup(s.service.Close)
	require.NoError(t, s.service.StartOrReloadService(ctx, `{"log": {"disabled": true},
"certificate": {"store": "none", "certificate": [`+strconv.Quote(trusted)+`]},
"experimental": {"clash_api": {"external_controller": "`+controller+`"}},
"dns": {"servers": [{"type": "hosts", "tag": "hosts", "predefined": {"example.com": ["`+masqueTarget+`"]}}]},
"endpoints": [`+endpoints+`],
"outbounds": [{"type": "direct", "tag": "direct"}, {"type": "selector", "tag": "group", "outbounds": ["peer"]}],
"route": {"final": "direct", "rules": [{"inbound": "masque-server", "ip_cidr": ["127.0.0.0/8"], "outbound": "direct"}]}}`, nil))
	t.Cleanup(func() { s.service.CloseService() })
	return s
}

// delay returns the status and the body of one request.
func (s *clashStand) delay(ctx context.Context, path string, timeout time.Duration) (int, string) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprint(s.api, path, "/delay?timeout=", timeout.Milliseconds(), "&url=", url.QueryEscape(s.link)), nil)
	if err != nil {
		return 0, err.Error()
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, err.Error()
	}
	defer response.Body.Close()
	var body json.RawMessage
	err = json.NewDecoder(response.Body).Decode(&body)
	if err != nil {
		return response.StatusCode, err.Error()
	}
	return response.StatusCode, string(body)
}

func (s *clashStand) recorded(t *testing.T, tag string) bool {
	t.Helper()
	list, err := s.service.GetOutbounds(t.Context(), &emptypb.Empty{})
	require.NoError(t, err)
	for _, node := range list.Outbounds {
		if node.Tag == tag {
			return node.UrlTestTime > 0
		}
	}
	return false
}

func TestLxClashDelayRightAfterStart(t *testing.T) {
	for _, options := range []string{"", `,"on_demand":true`} {
		t.Run("options"+options, func(t *testing.T) {
			s := newClashStand(t, masqueNodes(t, options))
			status, body := s.delay(t.Context(), "/proxies/peer", 10*time.Second)
			require.Equal(t, http.StatusOK, status, body)
			require.Contains(t, body, `"delay":`)
			require.True(t, s.recorded(t, "peer"), "the API records the delay as before")
		})
	}
}

// Asleep, measured, asleep again; two requests at once as well.
func TestLxClashDelayOnDemand(t *testing.T) {
	s := newClashStand(t, masqueNodes(t, `,"on_demand":true`))
	s.requireAsleep(t, "peer")
	for _, requests := range []int{1, 2} {
		results := make(chan string, requests)
		for range requests {
			go func() {
				status, body := s.delay(context.Background(), "/proxies/peer", 10*time.Second)
				if status == http.StatusOK {
					body = ""
				}
				results <- body
			}()
		}
		for range requests {
			require.Empty(t, <-results)
		}
		s.requireAsleep(t, "peer")
	}
}

// A dead server: 504 at the timeout, with the reason after upstream's word. A client
// that leaves lets the node sleep before the timeout.
func TestLxClashDelayDeadServer(t *testing.T) {
	s := newClashStand(t, masqueNodes(t, ""))
	begin := time.Now()
	status, body := s.delay(t.Context(), "/proxies/dead", 1500*time.Millisecond)
	require.Equal(t, http.StatusGatewayTimeout, status, body)
	require.Contains(t, body, `{"message":"Timeout: endpoint is not ready yet: `)
	require.Contains(t, body, "refused")
	require.GreaterOrEqual(t, time.Since(begin), 1400*time.Millisecond)
	require.Less(t, time.Since(begin), 5*time.Second)
	s.requireAsleep(t, "dead")

	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(300*time.Millisecond, cancel)
	status, _ = s.delay(ctx, "/proxies/dead", 30*time.Second)
	require.Zero(t, status)
	s.requireAsleep(t, "dead")
}

// A server that takes the connection and says nothing: the time is over before the first
// attempt is, and the answer names the address.
func TestLxClashDelaySilentServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()
	address := listener.Addr().(*net.TCPAddr)
	s := newClashStand(t, masqueNodes(t, "")+fmt.Sprintf(`,{"type":"masque-client","tag":"silent","server":"127.0.0.1","server_port":%d,"version":2,"tls":{"enabled":true,"server_name":"device.test","insecure":true}}`, address.Port))
	status, body := s.delay(t.Context(), "/proxies/silent", 1500*time.Millisecond)
	require.Equal(t, http.StatusGatewayTimeout, status, body)
	require.Contains(t, body, fmt.Sprintf(`{"message":"Timeout: endpoint is not ready yet: no answer from %s for 1.`, address))
	require.Contains(t, s.test(t.Context(), "silent", masqueTarget, time.Second), fmt.Sprint("endpoint is not ready yet: no answer from ", address, " for "))
}

// A group is not waited for: neither by its own route nor as the named proxy.
func TestLxClashDelayGroup(t *testing.T) {
	s := newClashStand(t, masqueNodes(t, `,"on_demand":true`))
	s.requireAsleep(t, "peer")
	begin := time.Now()
	status, body := s.delay(t.Context(), "/proxies/group", 20*time.Second)
	require.Equal(t, http.StatusServiceUnavailable, status, body)
	require.Equal(t, `{"message":"An error occurred in the delay test"}`, strings.TrimSpace(body))
	status, body = s.delay(t.Context(), "/group/group", 20*time.Second)
	require.Equal(t, http.StatusOK, status, body)
	require.Equal(t, `{}`, strings.TrimSpace(body))
	require.Less(t, time.Since(begin), 10*time.Second)
}

// The connection test by a tag keeps a sleeping node awake for its time; the wait for
// the tunnel stays inside the stages.
func TestLxConnectionTestOnDemandNode(t *testing.T) {
	s := newReadyStand(t, masqueNodes(t, `,"on_demand":true`))
	s.requireAsleep(t, "peer")
	stream := &connectionTestStream{ctx: t.Context()}
	require.NoError(t, s.service.StartConnectionTest(&daemon.ConnectionTestRequest{OutboundTag: "peer", Link: "http://" + masqueTarget + ":" + s.port, Timeout: 10000}, stream))
	require.NotNil(t, stream.result)
	require.EqualValues(t, http.StatusNoContent, stream.result.HttpStatus, "%v", stream.result)
	s.requireAsleep(t, "peer")
}
