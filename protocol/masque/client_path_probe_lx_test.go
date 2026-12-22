//go:build with_quic

package masque

import (
	"context"
	"io"
	"net"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go/http3"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun/gtcpip/header"
	F "github.com/sagernet/sing/common/format"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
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
	return newProbeStandMTU(t, largest, lx, 1440, node)
}

func newProbeStandMTU(t *testing.T, largest int64, lx string, mtu int, node string) *probeStand {
	t.Helper()
	server := &probeServer{sessions: make(chan string, 16)}
	server.largest.Store(largest)
	address := startTunnelServer(t, server.ServeHTTP)
	endpoint, journal, ctx := newProbeEndpoint(t, address, lx, mtu, node)
	stand := &probeStand{server: server, endpoint: endpoint, journal: journal, scope: adapter.NewScope(ctx, journal)}
	t.Cleanup(func() { stand.scope.Close() })
	require.NoError(t, stand.endpoint.Start(adapter.StartStateInitialize, stand.scope))
	require.NoError(t, stand.endpoint.Start(adapter.StartStatePostStart, stand.scope))
	return stand
}

func newProbeEndpoint(t *testing.T, address M.Socksaddr, lx string, mtu int, node string) (*ClientEndpoint, *endpointJournal, context.Context) {
	t.Helper()
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), keepAliveTestNetwork{})
	var root option.Options
	root.LX = new(option.LXOptions)
	require.NoError(t, json.Unmarshal([]byte(lx), root.LX))
	resolved, err := option.ResolveLX(&root)
	require.NoError(t, err)
	ctx = service.ContextWithPtr(ctx, resolved)
	var options option.MASQUEClientEndpointOptions
	require.NoError(t, json.UnmarshalContext(ctx, []byte(`{"address": ["172.16.0.2/32", "2606:4700:110::2/128"], "path": "/", "http2_connect_mode": "plain",
		"tls": {"enabled": true, "insecure": true, "server_name": "example.com"}, "mtu": `+strconv.Itoa(mtu)+node+`}`), &options))
	options.Server, options.ServerPort = address.AddrString(), address.Port
	journal := &endpointJournal{ContextLogger: log.NewNOPFactory().Logger()}
	created, err := NewClientEndpoint(ctx, nil, journal, "masque", options)
	require.NoError(t, err)
	return created.(*ClientEndpoint), journal, ctx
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

// Acceptance 10: a WARP node on a path of the given size, the bytes as measured
// on the live WARP. An echo reply comes back when it and 23 bytes of QUIC and 28 of
// UDP and IPv4 fit the path. A TCP segment needs 53 bytes instead of 23; WARP lowers
// the segments to fit, but over IPv6 not below 1280, and drops what is still too
// large. The probe agrees with TCP on every path, for both the mtu of 1280 and the
// default 1300: a ping of mtu + 30 would call 1361 to 1380 tight with 1300.
func TestClientPathProbeWARPSegments(t *testing.T) {
	t.Parallel()
	for _, mtu := range []int{1280, 1300} {
		for _, path := range []int{1331, 1340, 1351, 1360, 1361, 1362, 1370, 1379, 1381, 1500} {
			t.Run(F.ToString("mtu ", mtu, " path ", path), func(t *testing.T) {
				t.Parallel()
				segment := max(1280, min(mtu, path-28-53))
				isHanging := segment+53+28 > path
				stand := newProbeStandMTU(t, int64(path-28-23), probeSharedLx, mtu, `, "protocol": "cf-connect-ip"`)
				stand.requireSession(t, "h3")
				if isHanging {
					stand.requireLine(t, probeWarnLx)
					stand.requireSession(t, "h2")
				} else {
					stand.requireLine(t, probePassedLx)
				}
				require.Zero(t, stand.server.invalid.Load())
			})
		}
	}
}

// ALGORITHM 2.1: the size of the first QUIC packet on the wire. Only a WARP
// endpoint with a probe and a small mtu starts larger; an initial_packet_size
// from the config and an endpoint without a probe stay as they were.
func TestClientPathProbeInitialPacket(t *testing.T) {
	t.Parallel()
	const warp, noProbe = `, "protocol": "cf-connect-ip"`, `, "path_probe": false`
	for _, testCase := range []struct {
		name string
		mtu  int
		node string
		want int
	}{
		{"1280", 1280, warp, 1352},
		{"1300", 1300, warp, 1352},
		{"1360", 1360, warp, 1411},
		{"1408", 1408, warp, 1452},
		{"1440", 1440, warp, 1452},
		{"1280 without a probe", 1280, warp + noProbe, 1331},
		{"1300 without a probe", 1300, warp + noProbe, 1351},
		{"1280 not WARP", 1280, ``, 1331},
		{"explicit", 1300, warp + `, "initial_packet_size": 1250`, 1250},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
			require.NoError(t, err)
			defer packetConn.Close()
			endpoint, _, ctx := newProbeEndpoint(t, M.ParseSocksaddr(packetConn.LocalAddr().String()), probeSharedLx, testCase.mtu, testCase.node)
			scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
			defer scope.Close()
			require.NoError(t, endpoint.Start(adapter.StartStateInitialize, scope))
			require.NoError(t, endpoint.Start(adapter.StartStatePostStart, scope))
			packet := make([]byte, 2000)
			require.NoError(t, packetConn.SetReadDeadline(time.Now().Add(10*time.Second)))
			n, _, err := packetConn.ReadFrom(packet)
			require.NoError(t, err)
			require.Equal(t, testCase.want, n)
		})
	}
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
