//go:build with_quic

package http

import (
	"context"
	"net/http"
	"testing"

	M "github.com/sagernet/sing/common/metadata"
)

// lx: SPEC 196 — R5: a QUIC connection opens requests numbered 0 to 16383,
// the next request goes over a new connection; a request still open keeps
// the old one.
func TestLXHTTP3RequestLimit(t *testing.T) {
	impl := startHTTP3ConnectProxy(t, func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		<-request.Context().Done()
	}).(*http3ClientImpl)
	destination := M.ParseSocksaddrHostPort("example.com", 443)
	current := func() *http3Conn {
		impl.access.Lock()
		defer impl.access.Unlock()
		return impl.conn
	}

	first, err := impl.DialContext(context.Background(), destination)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	old := current()
	if old.requests != 1 {
		t.Fatalf("requests after the first: %d", old.requests)
	}

	// Request number 16383, the last one with a 2-byte quarter stream ID.
	impl.access.Lock()
	old.requests = http3MaxRequestsLx - 1
	impl.access.Unlock()
	last, err := impl.DialContext(context.Background(), destination)
	if err != nil {
		t.Fatal(err)
	}
	defer last.Close()
	if current() != old || old.requests != http3MaxRequestsLx {
		t.Fatal("request 16383 did not go over the same connection")
	}

	next, err := impl.DialContext(context.Background(), destination)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	replaced := current()
	if replaced == old {
		t.Fatal("request 16384 went over the same connection")
	}
	if replaced.requests != 1 {
		t.Fatalf("requests on the new connection: %d", replaced.requests)
	}
	if old.Context().Err() != nil {
		t.Fatal("the old connection closed under its open requests")
	}
	impl.access.Lock()
	_, draining := impl.draining[old]
	impl.access.Unlock()
	if !draining {
		t.Fatal("the old connection is not draining")
	}
}

// The quarter stream ID of request 16383 takes 2 bytes, of 16384 four.
func TestLXHTTP3RequestLimitVarint(t *testing.T) {
	if VarintLen(http3MaxRequestsLx-1) != 2 || VarintLen(http3MaxRequestsLx) != 4 {
		t.Fatal("the limit does not match the varint boundary")
	}
}
