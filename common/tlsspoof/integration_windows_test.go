//go:build windows && (amd64 || 386)

package tlsspoof

import (
	"bytes"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tlsfragment"
	"github.com/sagernet/sing-box/common/windivert"
	"github.com/sagernet/sing-box/common/winmutex"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/windows"
)

func TestMain(m *testing.M) {
	exitCode, err := winmutex.WithLock("SingBoxWinDivertIntegrationTests", 3*time.Minute, func() (int, error) {
		return m.Run(), nil
	})
	if err != nil {
		log.Print(E.Cause(err, "run in exclusive WinDivert integration test environment"))
		os.Exit(1)
	}
	os.Exit(exitCode)
}

func newSpoofer(t *testing.T, conn net.Conn, method Method, ttl uint8) rawSpoofer {
	t.Helper()
	s, err := newRawSpoofer(conn, method, ttl)
	require.NoError(t, err)
	return s
}

// Basic lifecycle: opening a spoofer against a live TCP conn installs
// the driver, spawns run(), then shuts down cleanly without ever
// injecting. Exercises the close path that cancels an in-flight Recv.
func TestIntegrationSpooferOpenClose(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })

	accepted := make(chan net.Conn, 1)
	go func() {
		c, _ := listener.Accept()
		accepted <- c
	}()
	client, err := net.Dial("tcp4", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })
	server := <-accepted
	t.Cleanup(func() {
		if server != nil {
			server.Close()
		}
	})

	spoofer := newSpoofer(t, client, MethodWrongSequence, 0)
	require.NoError(t, spoofer.Close())
}

// End-to-end: Conn.Write injects a fake ClientHello with a fresh SNI, then
// forwards the real ClientHello. With wrong-sequence, the fake lands before
// the connection's send-next sequence — the peer TCP stack treats it as
// already-received and only surfaces the real bytes to the echo server.
func TestIntegrationConnInjectsThenForwardsRealCH(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })

	serverReceived := make(chan []byte, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		got, _ := io.ReadAll(conn)
		serverReceived <- got
	}()

	client, err := net.Dial("tcp4", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })

	wrapped, err := NewConn(client, Options{ServerName: "letsencrypt.org", Method: MethodWrongSequence})
	require.NoError(t, err)

	payload, err := hex.DecodeString(realClientHello)
	require.NoError(t, err)

	n, err := wrapped.Write(payload)
	require.NoError(t, err)
	require.Equal(t, len(payload), n)
	_ = wrapped.Close()

	select {
	case got := <-serverReceived:
		require.Equal(t, payload, got,
			"server must receive real ClientHello unchanged (wrong-sequence fake must be dropped)")
	case <-time.After(5 * time.Second):
		t.Fatal("echo server did not receive real ClientHello within 5s")
	}
}

// Inject before any kernel payload: stages the fake, then Write flushes
// the real CH. Same terminal expectation as the Conn variant but via the
// raw spoofer primitive directly.
func TestIntegrationSpooferInjectThenWrite(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })

	serverReceived := make(chan []byte, 1)
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		got, _ := io.ReadAll(conn)
		serverReceived <- got
	}()

	client, err := net.Dial("tcp4", listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { client.Close() })

	spoofer := newSpoofer(t, client, MethodWrongSequence, 0)
	t.Cleanup(func() { spoofer.Close() })

	fake, err := buildFakeClientHello("letsencrypt.org")
	require.NoError(t, err)
	require.NoError(t, spoofer.Inject(fake))

	payload, err := hex.DecodeString(realClientHello)
	require.NoError(t, err)
	n, err := client.Write(payload)
	require.NoError(t, err)
	require.Equal(t, len(payload), n)
	_ = client.Close()

	select {
	case got := <-serverReceived:
		require.Equal(t, payload, got)
	case <-time.After(5 * time.Second):
		t.Fatal("echo server did not receive real ClientHello within 5s")
	}
}

type capturedWinDivertPacket struct {
	capturedTCPPacket
	dropped bool
}

type winDivertObserver struct {
	handle    *windivert.Handle
	dropTTL   uint8
	mu        sync.Mutex
	packets   []capturedWinDivertPacket
	runErr    error
	done      chan struct{}
	stopped   atomic.Bool
	closeOnce sync.Once
}

func startWinDivertObserver(t *testing.T, conn net.Conn, dropTTL uint8) *winDivertObserver {
	t.Helper()
	local := M.AddrPortFromNet(conn.LocalAddr())
	remote := M.AddrPortFromNet(conn.RemoteAddr())
	require.True(t, local.IsValid() && remote.IsValid())
	src := netip.AddrPortFrom(local.Addr().Unmap(), local.Port())
	dst := netip.AddrPortFrom(remote.Addr().Unmap(), remote.Port())

	filter, err := windivert.OutboundTCP(src, dst)
	require.NoError(t, err)
	handle, err := windivert.Open(filter, windivert.LayerNetwork, windivert.PriorityLowest, 0)
	require.NoError(t, err)

	obs := &winDivertObserver{
		handle:  handle,
		dropTTL: dropTTL,
		done:    make(chan struct{}),
	}
	go obs.run()
	t.Cleanup(obs.close)
	return obs
}

func (o *winDivertObserver) run() {
	defer close(o.done)
	buf := make([]byte, windivert.MTUMax)
	for {
		n, addr, err := o.handle.Recv(buf)
		if err != nil {
			if o.stopped.Load() ||
				errors.Is(err, windows.ERROR_OPERATION_ABORTED) ||
				errors.Is(err, windows.ERROR_NO_DATA) {
				return
			}
			o.mu.Lock()
			o.runErr = err
			o.mu.Unlock()
			return
		}
		pkt := buf[:n]
		parsed, ok := parseCapturedTCPPacket(pkt)
		drop := ok && len(parsed.payload) > 0 && o.dropTTL > 0 && parsed.ttl <= o.dropTTL
		if ok && len(parsed.payload) > 0 {
			o.mu.Lock()
			o.packets = append(o.packets, capturedWinDivertPacket{
				capturedTCPPacket: parsed,
				dropped:           drop,
			})
			o.mu.Unlock()
		}
		if drop {
			continue
		}
		if _, err := o.handle.Send(pkt, &addr); err != nil {
			if o.stopped.Load() ||
				errors.Is(err, windows.ERROR_OPERATION_ABORTED) ||
				errors.Is(err, windows.ERROR_NO_DATA) {
				return
			}
			o.mu.Lock()
			o.runErr = err
			o.mu.Unlock()
			return
		}
	}
}

func (o *winDivertObserver) close() {
	o.closeOnce.Do(func() {
		o.stopped.Store(true)
		_ = o.handle.Close()
		<-o.done
	})
}

func (o *winDivertObserver) stop(t *testing.T) []capturedWinDivertPacket {
	t.Helper()
	o.close()
	o.mu.Lock()
	defer o.mu.Unlock()
	require.NoError(t, o.runErr)
	return slices.Clone(o.packets)
}

func TestIntegrationSpooferWrongTTL(t *testing.T) {
	const (
		realSNI = "real.test"
		fakeSNI = "fake.test"
	)
	serverCert := generateSelfSignedCert(t, realSNI, realSNI)
	serverTLSConfig := &tls.Config{Certificates: []tls.Certificate{serverCert}}

	families := []struct {
		name    string
		network string
		address string
		isV6    bool
	}{
		{"IPv4", "tcp4", "127.0.0.1:0", false},
		{"IPv6", "tcp6", "[::1]:0", true},
	}
	cases := []struct {
		name        string
		ttl         uint8
		expectedTTL uint8
		fragment    option.TLSFragment
	}{
		{"Default6", 0, 6, ""},
		{"TTL1", 1, 1, ""},
		{"TTL3", 3, 3, ""},
		{"TTL1/segment", 1, 1, C.TLSFragmentSegment},
		{"TTL1/disorder", 1, 1, C.TLSFragmentDisorder},
		{"TTL3/disorder", 3, 3, C.TLSFragmentDisorder},
		{"TTL1/record", 1, 1, C.TLSFragmentRecord},
	}

	for _, family := range families {
		for _, tc := range cases {
			t.Run(family.name+"/"+tc.name, func(t *testing.T) {
				opts, err := ParseOptions(fakeSNI, MethodNameWrongTTL, tc.ttl)
				require.NoError(t, err)
				require.Equal(t, tc.expectedTTL, opts.TTL)
				require.NoError(t, opts.CheckFragment(tc.fragment != ""))

				listener, err := tls.Listen(family.network, family.address, serverTLSConfig)
				require.NoError(t, err)
				t.Cleanup(func() { listener.Close() })

				serverSNI := make(chan string, 1)
				go func() {
					conn, acceptErr := listener.Accept()
					if acceptErr != nil {
						return
					}
					defer conn.Close()
					tlsConn := conn.(*tls.Conn)
					_ = tlsConn.SetDeadline(time.Now().Add(5 * time.Second))
					if handshakeErr := tlsConn.Handshake(); handshakeErr != nil {
						serverSNI <- "handshake-error:" + handshakeErr.Error()
						return
					}
					serverSNI <- tlsConn.ConnectionState().ServerName
					buf := make([]byte, 4)
					if _, readErr := io.ReadFull(tlsConn, buf); readErr != nil {
						return
					}
					_, _ = tlsConn.Write([]byte("pong"))
					_, _ = io.Copy(io.Discard, tlsConn)
				}()

				raw, err := net.Dial(family.network, listener.Addr().String())
				require.NoError(t, err)
				t.Cleanup(func() { raw.Close() })

				observer := startWinDivertObserver(t, raw, tc.expectedTTL)

				conn := net.Conn(raw)
				if tc.fragment != "" {
					conn, err = tf.NewConn(conn, t.Context(), tc.fragment, 10*time.Millisecond)
					require.NoError(t, err)
				}
				wrapped, err := NewConn(conn, opts)
				require.NoError(t, err)

				tlsClient := tls.Client(wrapped, &tls.Config{
					ServerName:         realSNI,
					InsecureSkipVerify: true,
				})
				t.Cleanup(func() { tlsClient.Close() })
				require.NoError(t, tlsClient.SetDeadline(time.Now().Add(5*time.Second)))
				require.NoError(t, tlsClient.Handshake())

				_, err = tlsClient.Write([]byte("ping"))
				require.NoError(t, err)
				reply := make([]byte, 4)
				_, err = io.ReadFull(tlsClient, reply)
				require.NoError(t, err)
				require.Equal(t, "pong", string(reply))
				require.NoError(t, tlsClient.Close())

				packets := observer.stop(t)
				select {
				case gotSNI := <-serverSNI:
					require.Equal(t, realSNI, gotSNI)
				case <-time.After(5 * time.Second):
					t.Fatal("TLS server did not complete handshake within 5s")
				}

				require.GreaterOrEqual(t, len(packets), 2)
				fakePkt := packets[0]
				require.True(t, fakePkt.dropped)
				require.Equal(t, family.isV6, fakePkt.isV6)
				require.Equal(t, tc.expectedTTL, fakePkt.ttl)
				require.True(t, fakePkt.tcpChecksumValid)
				require.True(t, bytes.Contains(fakePkt.payload, []byte(fakeSNI)))
				require.False(t, bytes.Contains(fakePkt.payload, []byte(realSNI)))

				realPkt := packets[1]
				require.False(t, realPkt.dropped)
				require.Equal(t, family.isV6, realPkt.isV6)
				require.Greater(t, realPkt.ttl, tc.expectedTTL)
				require.Equal(t, fakePkt.seq, realPkt.seq)
				require.Equal(t, fakePkt.ack, realPkt.ack)
				require.True(t, realPkt.tcpChecksumValid)
				require.False(t, bytes.Contains(realPkt.payload, []byte(fakeSNI)))
				if tc.fragment == "" {
					require.True(t, bytes.Contains(realPkt.payload, []byte(realSNI)))
				}
			})
		}
	}
}
