//go:build with_quic

package http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// lx: SPEC 110 §15, G9 — the wait for HTTP/3 before the fallback is the
// caller's when it sets one, upstream's otherwise.

// silentPathDialer opens no socket: the QUIC handshake gets no answer until
// its context ends.
type silentPathDialer struct{ N.Dialer }

func (d silentPathDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (d silentPathDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestLXHTTP3FallbackTimeout(t *testing.T) {
	impl := startHTTP3ConnectProxyVia(t, func(writer http.ResponseWriter, request *http.Request) {}, silentPathDialer{N.SystemDialer})
	other := startHTTP3ConnectProxy(t, func(writer http.ResponseWriter, request *http.Request) {})
	client := &Client{http3: impl}
	ctx := client.WithHTTP3FallbackTimeoutLx(context.Background(), 300*time.Millisecond)
	// The value is the wait of its own client only: a client reached through
	// a detour with the same context keeps upstream's.
	if got := http3FallbackTimeoutLx(context.Background(), impl, C.TCPConnectTimeout); got != C.TCPConnectTimeout {
		t.Fatalf("without a value: %v", got)
	}
	if got := http3FallbackTimeoutLx(ctx, other, C.TCPConnectTimeout); got != C.TCPConnectTimeout {
		t.Fatalf("another client: %v", got)
	}
	if got := http3FallbackTimeoutLx(ctx, impl, C.TCPConnectTimeout); got != 300*time.Millisecond {
		t.Fatalf("its own client: %v", got)
	}
	if got := (&Client{}).WithHTTP3FallbackTimeoutLx(context.Background(), time.Second); got != context.Background() {
		t.Fatal("a client without HTTP/3 changed the context")
	}
	start := time.Now()
	_, err := impl.DialContext(ctx, M.ParseSocksaddrHostPort("example.com", 443))
	elapsed := time.Since(start)
	if !errors.Is(err, ErrHTTP3Unavailable) {
		t.Fatalf("want HTTP/3 unavailable, got %v", err)
	}
	if elapsed < 300*time.Millisecond || elapsed > 2*time.Second {
		t.Fatalf("the open waited %v", elapsed)
	}
}
