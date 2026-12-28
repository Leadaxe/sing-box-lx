//go:build linux

package tlsspoof

import (
	"encoding/hex"
	"io"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const loopbackInterface = "lo"

func TestIntegrationWrongTTLLoopback(t *testing.T) {
	payload, err := hex.DecodeString(realClientHello)
	require.NoError(t, err)

	families := []struct {
		name string
		dial func(*testing.T) (net.Conn, uint16)
	}{
		{"IPv4", dialLocalEchoServer},
		{"IPv6", dialLocalEchoServerIPv6},
	}
	ttls := []struct {
		name string
		ttl  uint8
	}{
		{"Default", 0},
		{"TTL1", 1},
	}

	for _, family := range families {
		for _, tc := range ttls {
			t.Run(family.name+"/"+tc.name, func(t *testing.T) {
				client, _ := family.dial(t)
				wrapped, err := NewConn(client, Options{
					ServerName: "letsencrypt.org",
					Method:     MethodWrongTTL,
					TTL:        tc.ttl,
				})
				require.NoError(t, err)

				done := make(chan error, 1)
				go func() {
					_, writeErr := wrapped.Write(payload)
					done <- writeErr
				}()
				select {
				case writeErr := <-done:
					require.ErrorContains(t, writeErr, "fake ClientHello was acknowledged")
				case <-time.After(3 * time.Second):
					_ = wrapped.Close()
					t.Fatal("wrong-ttl Write hung on loopback")
				}
				require.NoError(t, wrapped.Close())
			})
		}
	}
}

func TestIntegrationWrongTTLConcurrentClose(t *testing.T) {
	payload, err := hex.DecodeString(realClientHello)
	require.NoError(t, err)

	families := []struct {
		name    string
		network string
		address string
	}{
		{"IPv4", "tcp4", "127.0.0.1:0"},
		{"IPv6", "tcp6", "[::1]:0"},
	}
	delays := []time.Duration{
		0,
		100 * time.Microsecond,
		500 * time.Microsecond,
		time.Millisecond,
	}

	for _, family := range families {
		t.Run(family.name, func(t *testing.T) {
			for _, delay := range delays {
				func() {
					listener, err := net.Listen(family.network, family.address)
					require.NoError(t, err)
					defer listener.Close()

					accepted := make(chan net.Conn, 1)
					go func() {
						c, acceptErr := listener.Accept()
						if acceptErr == nil {
							accepted <- c
						}
						close(accepted)
					}()
					client, err := net.Dial(family.network, listener.Addr().String())
					require.NoError(t, err)
					server := <-accepted
					require.NotNil(t, server)
					defer server.Close()
					go io.Copy(io.Discard, server)

					wrapped, err := NewConn(client, Options{
						ServerName: "letsencrypt.org",
						Method:     MethodWrongTTL,
						TTL:        1,
					})
					require.NoError(t, err)

					writeDone := make(chan error, 1)
					closeDone := make(chan error, 1)
					go func() {
						_, writeErr := wrapped.Write(payload)
						writeDone <- writeErr
					}()
					go func() {
						if delay > 0 {
							time.Sleep(delay)
						}
						closeDone <- wrapped.Close()
					}()

					select {
					case writeErr := <-writeDone:
						require.Error(t, writeErr)
					case <-time.After(3 * time.Second):
						_ = wrapped.Close()
						t.Fatal("concurrent wrong-ttl Write did not return within 3s")
					}
					select {
					case closeErr := <-closeDone:
						require.NoError(t, closeErr)
					case <-time.After(3 * time.Second):
						t.Fatal("concurrent wrong-ttl Close did not return within 3s")
					}
				}()
			}
		})
	}
}
