//go:build with_quic

package masque

import (
	"context"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// lx: SPEC 197 — the path probe of a masque-client endpoint built from its
// config, against real HTTP/3 and HTTP/2 servers on loopback. The server
// answers the pings of the tunnel itself; on a tight path it loses the big ones.

type probeServer struct {
	largest  atomic.Int64 // inner packet that gets through over HTTP/3
	pings    atomic.Int64
	invalid  atomic.Int64
	http2    atomic.Int64 // bytes of the tunnel over HTTP/2
	sessions chan string
	drop     atomic.Pointer[context.CancelFunc] // ends the current session
}

func (s *probeServer) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()
	s.drop.Store(&cancel)
	writer.WriteHeader(http.StatusOK)
	writer.(http.Flusher).Flush()
	streamer, isHTTP3 := writer.(http3.HTTPStreamer)
	if !isHTTP3 {
		s.sessions <- "h2"
		go func() {
			n, _ := io.Copy(io.Discard, request.Body)
			s.http2.Add(n)
		}()
		<-ctx.Done()
		return
	}
	s.sessions <- "h3"
	stream := streamer.HTTPStream()
	defer stream.Close()
	defer stream.CancelRead(0)
	for {
		datagram, err := stream.ReceiveDatagram(ctx)
		if err != nil {
			return
		}
		packet := datagram[1:]
		if !isValidPing(packet) {
			s.invalid.Add(1)
			continue
		}
		s.pings.Add(1)
		if int64(len(packet)) <= s.largest.Load() {
			_ = stream.SendDatagram(append([]byte{0}, echoReplyFor(packet)...))
		}
	}
}

// isValidPing checks what a real host checks: the lengths and the checksums.
func isValidPing(packet []byte) bool {
	if header.IPVersion(packet) == header.IPv4Version {
		ipHdr := header.IPv4(packet)
		return ipHdr.IsValid(len(packet)) && int(ipHdr.TotalLength()) == len(packet) && ipHdr.IsChecksumValid() &&
			header.ICMPv4(ipHdr.Payload()).Type() == header.ICMPv4Echo && header.ICMPv4Checksum(ipHdr.Payload(), 0) == header.ICMPv4(ipHdr.Payload()).Checksum()
	}
	ipHdr := header.IPv6(packet)
	if !ipHdr.IsValid(len(packet)) || header.IPv6MinimumSize+int(ipHdr.PayloadLength()) != len(packet) {
		return false
	}
	icmpHdr := header.ICMPv6(ipHdr.Payload())
	return icmpHdr.Type() == header.ICMPv6EchoRequest && icmpHdr.Checksum() == header.ICMPv6Checksum(header.ICMPv6ChecksumParams{
		Header: icmpHdr,
		Src:    ipHdr.SourceAddr().AsSlice(),
		Dst:    ipHdr.DestinationAddr().AsSlice(),
	})
}

type probeStand struct {
	server   *probeServer
	endpoint *ClientEndpoint
	journal  *endpointJournal
	scope    *adapter.Scope
}

// endpointJournal keeps the lines of the probe.
type endpointJournal struct {
	log.ContextLogger
	probeJournal
}

func (j *endpointJournal) Debug(args ...any) { j.probeJournal.Debug(args...) }
func (j *endpointJournal) Warn(args ...any)  { j.probeJournal.Warn(args...) }

const (
	probeSharedLx = `{"masque": {"path_probe": {"targets": ["10.0.0.1", "2606:4700:4700::1111"]}}}`
	tightPathLx   = 1000
	widePathLx    = 1500
)

func newProbeStand(t *testing.T, largest int64, lx string, node string) *probeStand {
	t.Helper()
	server := &probeServer{sessions: make(chan string, 16)}
	server.largest.Store(largest)
	address := startTunnelServer(t, server.ServeHTTP)
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), keepAliveTestNetwork{})
	var root option.Options
	root.LX = new(option.LXOptions)
	require.NoError(t, json.Unmarshal([]byte(lx), root.LX))
	resolved, err := option.ResolveLX(&root)
	require.NoError(t, err)
	ctx = service.ContextWithPtr(ctx, resolved)
	var options option.MASQUEClientEndpointOptions
	require.NoError(t, json.UnmarshalContext(ctx, []byte(`{"address": ["172.16.0.2/32", "2606:4700:110::2/128"], "mtu": 1440, "path": "/", "http2_connect_mode": "plain",
		"tls": {"enabled": true, "insecure": true, "server_name": "example.com"}`+node+`}`), &options))
	options.Server, options.ServerPort = address.AddrString(), address.Port
	journal := &endpointJournal{ContextLogger: log.NewNOPFactory().Logger()}
	created, err := NewClientEndpoint(ctx, nil, journal, "masque", options)
	require.NoError(t, err)
	stand := &probeStand{server: server, endpoint: created.(*ClientEndpoint), journal: journal, scope: adapter.NewScope(ctx, journal)}
	t.Cleanup(func() { stand.scope.Close() })
	require.NoError(t, stand.endpoint.Start(adapter.StartStateInitialize, stand.scope))
	require.NoError(t, stand.endpoint.Start(adapter.StartStatePostStart, stand.scope))
	return stand
}

func (s *probeStand) requireSession(t *testing.T, vhttp string) {
	t.Helper()
	select {
	case got := <-s.server.sessions:
		require.Equal(t, vhttp, got)
	case <-time.After(20 * time.Second):
		t.Fatal("no session over ", vhttp)
	}
}

func (s *probeStand) requireLine(t *testing.T, line string) {
	t.Helper()
	var lines []string
	require.Eventually(t, func() bool {
		lines = append(lines, s.journal.take()...)
		return slices.Contains(lines, line)
	}, 20*time.Second, 5*time.Millisecond, line)
	for _, other := range []string{probeWarnLx, probePassedLx, probeNoFirstLx} {
		require.True(t, other == line || !slices.Contains(lines, other), other)
	}
}

// Acceptance 2, scenario 1: an ordinary path carries the full-size ping of
// 1408 bytes from the first second, the tunnel stays on HTTP/3.
func TestClientPathProbeFine(t *testing.T) {
	t.Parallel()
	stand := newProbeStand(t, widePathLx, probeSharedLx, "")
	stand.requireSession(t, "h3")
	stand.requireLine(t, probePassedLx)
	time.Sleep(300 * time.Millisecond)
	require.Empty(t, stand.server.sessions)
	require.Zero(t, stand.server.invalid.Load())
	require.Equal(t, int64(4), stand.server.pings.Load())
	_, vhttp, _ := stand.endpoint.client.TunnelInfoLx()
	require.Equal(t, "h3", vhttp)
}

// Acceptance 1 and 5, scenarios 2, 8, 7: a tight path moves the tunnel to
// HTTP/2; so does every reconnect, without a probe; a network change brings
// HTTP/3 back and a new probe, here on a path that is wide.
func TestClientPathProbeTight(t *testing.T) {
	t.Parallel()
	stand := newProbeStand(t, tightPathLx, probeSharedLx, "")
	stand.requireSession(t, "h3")
	stand.requireLine(t, probeWarnLx)
	stand.requireSession(t, "h2")
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	require.NoError(t, stand.endpoint.client.WaitSessionLx(ctx, false))
	require.Equal(t, uint32(1440), stand.endpoint.PortMTU(), "SPEC 196: the full mtu over HTTP/2")
	pings := stand.server.pings.Load()

	(*stand.server.drop.Load())()
	stand.requireSession(t, "h2")
	require.Equal(t, pings, stand.server.pings.Load())
	require.Zero(t, stand.server.http2.Load(), "no ping over HTTP/2")

	stand.server.largest.Store(widePathLx)
	stand.endpoint.InterfaceUpdated(t.Context())
	stand.requireSession(t, "h3")
	stand.requireLine(t, probePassedLx)
	require.Zero(t, stand.server.invalid.Load())
}

// Acceptance 6 and 7, scenario 10: on a tight path without a probe no ping is
// sent and the tunnel stays where it came up.
func TestClientPathProbeOff(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct{ name, lx, node, vhttp string }{
		{"no list", `{}`, ``, "h3"},
		{"version 2", probeSharedLx, `, "version": 2`, "h2"},
		{"fallback forbidden", probeSharedLx, `, "disable_version_fallback": true`, "h3"},
		{"false in the node", probeSharedLx, `, "path_probe": false`, "h3"},
		{"shared list disabled", strings.Replace(probeSharedLx, `"targets"`, `"enabled": false, "targets"`, 1), ``, "h3"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			stand := newProbeStand(t, tightPathLx, testCase.lx, testCase.node)
			require.Nil(t, stand.endpoint.pathProbeLx)
			stand.requireSession(t, testCase.vhttp)
			time.Sleep(3500 * time.Millisecond)
			require.Empty(t, stand.server.sessions)
			require.Zero(t, stand.server.pings.Load()+stand.server.invalid.Load())
			require.NotContains(t, stand.journal.take(), probeWarnLx)
			stand.endpoint.InterfaceUpdated(t.Context())
			stand.requireSession(t, testCase.vhttp)
		})
	}
}

// The endpoint closes at once in the middle of a probe and leaves nothing of it
// behind.
func TestClientPathProbeClose(t *testing.T) {
	stand := newProbeStand(t, 0, probeSharedLx, "")
	stand.requireSession(t, "h3")
	require.Eventually(t, func() bool { return stand.server.pings.Load() > 0 }, 10*time.Second, time.Millisecond)
	startedAt := time.Now()
	require.NoError(t, stand.scope.Close())
	require.Less(t, time.Since(startedAt), time.Second)
	require.Nil(t, stand.endpoint.pathProbeLx.task.Load())
	stacks := make([]byte, 1<<20)
	stacks = stacks[:runtime.Stack(stacks, true)]
	require.NotContains(t, string(stacks), "pathProbeLx).probe")
	pings := stand.server.pings.Load()
	time.Sleep(1200 * time.Millisecond)
	require.Equal(t, pings, stand.server.pings.Load())
}
