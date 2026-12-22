package v2rayxhttp

import (
	"bytes"
	"context"
	stdTLS "crypto/tls"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/lxsniffguard"
	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// sniffingServer closes a connection whose ClientHello came whole in the first
// TLS record, as a relay that rewrites the destination by the SNI does, and
// serves XHTTP over HTTP/2 on the others.
func sniffingServer(t *testing.T) net.Addr {
	t.Helper()
	certificate, err := tls.GenerateKeyPair(nil, nil, time.Now, "example.com")
	require.NoError(t, err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { listener.Close() })
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		_, _ = io.Copy(io.Discard, r.Body)
		if r.Method == http.MethodGet {
			<-r.Context().Done()
		}
	})
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				header := make([]byte, 9)
				if _, err := io.ReadFull(conn, header); err != nil {
					return
				}
				record := int(binary.BigEndian.Uint16(header[3:]))
				hello := int(header[6])<<16 | int(header[7])<<8 | int(header[8])
				if record >= hello+4 {
					return
				}
				tlsConn := stdTLS.Server(&prefixedConn{Conn: conn, prefix: bytes.NewReader(header)}, &stdTLS.Config{
					Certificates: []stdTLS.Certificate{*certificate},
					NextProtos:   []string{http2.NextProtoTLS},
				})
				if tlsConn.Handshake() != nil {
					return
				}
				(&http2.Server{}).ServeConn(tlsConn, &http2.ServeConnOpts{Handler: handler})
			}()
		}
	}()
	return listener.Addr()
}

type prefixedConn struct {
	net.Conn
	prefix *bytes.Reader
}

func (c *prefixedConn) Read(p []byte) (int, error) {
	if c.prefix.Len() > 0 {
		return c.prefix.Read(p)
	}
	return c.Conn.Read(p)
}

// lx: SPEC 060 — the path label learns from the TLS handshake of a pooled
// HTTP/2 connection in every mode, packet-up included, where the dial returns
// before the handshake.
func TestSniffGuardLearnsFromPooledHandshake(t *testing.T) {
	for _, mode := range []string{modeStreamOne, modeStreamUp, modePacketUp} {
		t.Run(mode, func(t *testing.T) {
			address := sniffingServer(t)
			guard := lxsniffguard.New(lxsniffguard.Config{
				Policy: option.LXSniffGuardResolved{TLS: option.LXSniffGuardSectionResolved{
					Method:      option.LXSniffGuardTLSRecordFragment,
					DetourTypes: map[string]string{option.LXSniffGuardDirect: option.LXSniffGuardClean, option.LXSniffGuardWildcard: option.LXSniffGuardClean},
				}},
				Nodes: map[string]lxsniffguard.NodeInfo{"node": {Type: "vless", SNIMismatch: true}},
			})
			node := guard.Node("node")
			ctx := lxsniffguard.ContextWith(adapter.ContextWithOutboundTag(context.Background(), "node"), guard)
			tlsConfig, err := tls.NewClient(ctx, log.NewNOPFactory().Logger(), "example.com", option.OutboundTLSOptions{
				Enabled: true, Insecure: true, ServerName: "example.com",
			})
			require.NoError(t, err)
			client, err := NewClient(ctx, N.SystemDialer, M.SocksaddrFromNet(address), option.V2RayXHTTPOptions{Mode: mode, Path: "/xhttp/"}, tlsConfig)
			require.NoError(t, err)
			defer client.Close()
			learned := func() bool {
				return node.Peek(lxsniffguard.ProtoTLS, lxsniffguard.Path{Direct: true}).Protect
			}
			for range 3 {
				var conn net.Conn
				err = node.Dial(context.Background(), func(ctx context.Context) error {
					ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
					defer cancel()
					var err error
					conn, err = client.DialContext(ctx)
					return err
				})
				if err != nil {
					continue
				}
				_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
				_, _ = conn.Read(make([]byte, 1))
				conn.Close()
			}
			require.True(t, learned(), "the label of the direct path must turn suspect")
		})
	}
}
