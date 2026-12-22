package v2rayxhttp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
)

// SPECS/TASKS/141-XHTTP_PACKET_UP_PIPELINE, "Close"
//
// Write accepts bytes into a buffer, so Close owes them to the server: the
// buffered tail and the outstanding POSTs finish before the stream is torn
// down, and the download outlives them (an Xray server drops the session, and
// every packet still queued in it, once the download GET ends).

// TestPacketUpCloseDeliversTail: bytes written right before Close reach the
// server — the batch parked in the pause between posts included.
func TestPacketUpCloseDeliversTail(t *testing.T) {
	t.Parallel()
	transport := newPipelineTransport()
	client := packetUpStubClient(t, transport, metaOptions{ScMinPostsIntervalMs: "100", ScMaxEachPostBytes: "8"})
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	payload := []byte("0123456789abcdefghijklmnop") // four posts at eight bytes each
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	var got []byte
	deadline := time.Now().Add(writeFreeBudget)
	for !bytes.Equal(got, payload) {
		if time.Now().After(deadline) {
			t.Fatalf("server received %q of %q written before Close", got, payload)
		}
		time.Sleep(5 * time.Millisecond)
		got = nil
		for _, post := range transport.seen() {
			got = append(got, post.body...)
		}
	}
	waitOpenUsage(t, client, 0)
}

// waitOpenUsage waits for the pooled connection to be released: a Close that
// still owes the server data releases it in the background.
func waitOpenUsage(t *testing.T, client *Client, want int) {
	t.Helper()
	deadline := time.Now().Add(writeFreeBudget)
	for openUsageOf(client) != want {
		if time.Now().After(deadline) {
			t.Fatalf("openUsage = %d, want %d", openUsageOf(client), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// TestPacketUpCloseKeepsSessionForTail runs the tail against a live HTTP/2
// server with Xray's session rule: once the download GET ends the session is
// gone, and a packet that arrives later is lost.
func TestPacketUpCloseKeepsSessionForTail(t *testing.T) {
	t.Parallel()
	var (
		access    sync.Mutex
		packets   = make(map[uint64][]byte)
		finished  bool
		sessionUp = make(chan struct{})
	)
	addr := h2cServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			close(sessionUp)
			<-r.Context().Done()
			access.Lock()
			finished = true
			access.Unlock()
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
		segments := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		seq, _ := strconv.ParseUint(segments[len(segments)-1], 10, 64)
		access.Lock()
		defer access.Unlock()
		if !finished {
			packets[seq] = body
		}
	})
	client := liveH2CClient(t, addr, modePacketUp)
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	<-sessionUp
	payload := bytes.Repeat([]byte("tail"), 64*1024)
	if _, err := conn.Write(payload); err != nil {
		t.Fatalf("Write: %v", err)
	}
	conn.Close()
	waitOpenUsage(t, client, 0)
	access.Lock()
	defer access.Unlock()
	var got []byte
	for seq := uint64(0); seq < uint64(len(packets)); seq++ {
		got = append(got, packets[seq]...)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("server received %d of %d bytes written before Close", len(got), len(payload))
	}
}

// TestPacketUpCloseIdleIsImmediate: with nothing undelivered Close tears the
// stream down before it returns.
func TestPacketUpCloseIdleIsImmediate(t *testing.T) {
	t.Parallel()
	client := packetUpStubClient(t, newPipelineTransport(), metaOptions{ScMinPostsIntervalMs: "0"})
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	conn.Close()
	if got := openUsageOf(client); got != 0 {
		t.Fatalf("openUsage = %d after Close, want 0", got)
	}
}

// TestPacketUpCloseFailedPostEndsDrain: a refused POST leaves a hole nothing
// can be delivered past, so the drain gives up at once.
func TestPacketUpCloseFailedPostEndsDrain(t *testing.T) {
	t.Parallel()
	transport := newPipelineTransport()
	transport.status = func(uint64) int { return http.StatusBadGateway }
	client := packetUpStubClient(t, transport, metaOptions{ScMinPostsIntervalMs: "100", ScMaxEachPostBytes: "8"})
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	if _, err := conn.Write([]byte("12345678")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	started := time.Now()
	conn.Close()
	waitOpenUsage(t, client, 0)
	if elapsed := time.Since(started); elapsed >= packetUpCloseTimeout {
		t.Fatalf("drain held the connection for %v after a refused POST", elapsed)
	}
}

// TestPacketUpCloseReleasesReadBeforeTail: a Read blocked at the moment of Close
// returns at once although the server has not answered yet; the uploads keep the
// pooled connection and the download body until they are delivered.
func TestPacketUpCloseReleasesReadBeforeTail(t *testing.T) {
	t.Parallel()
	transport := newPipelineTransport()
	transport.hold(0)
	client := packetUpStubClient(t, transport, metaOptions{ScMinPostsIntervalMs: "300", ScMaxEachPostBytes: "8"})
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	if _, err := conn.Write([]byte("12345678")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	transport.waitArrival(t, "held post")
	if _, err := conn.Write([]byte("tail")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	pending := blockedRead(conn)
	body := conn.(*packetConn).reader.(*blockingBody)

	conn.Close()
	select {
	case err := <-pending:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("Read pending at Close = %v, want net.ErrClosed", err)
		}
	case <-time.After(200 * time.Millisecond): // the tail itself is due 300 ms after post 0
		t.Fatal("Read pending at Close is held by the undelivered tail")
	}
	if got := openUsageOf(client); got != 1 {
		t.Fatalf("openUsage = %d with the tail undelivered, want 1", got)
	}
	select {
	case <-body.release:
		t.Fatal("download closed before the tail was delivered")
	default:
	}
	if seq := transport.waitArrival(t, "tail"); seq != 1 {
		t.Fatalf("tail has seq %d, want 1", seq)
	}
	transport.release(0)
	waitOpenUsage(t, client, 0)
	if posts := transport.seen(); string(posts[1].body) != "tail" {
		t.Fatalf("tail = %q", posts[1].body)
	}
}

// TestPacketUpReadStream: the download reaches Read complete and in order
// through the read-ahead buffers, whatever the sizes on both sides, and ends
// with io.EOF.
func TestPacketUpReadStream(t *testing.T) {
	t.Parallel()
	payload := make([]byte, 5*packetUpReadBufferSize+123)
	for i := range payload {
		payload[i] = byte(i * 31 >> 3)
	}
	for _, size := range []int{1000, packetUpReadBufferSize, 64 * 1024} {
		conn := newPacketConn(context.Background(), &Client{}, "session", M.ParseSocksaddr("example.com:443"), nil)
		conn.setupReader(io.NopCloser(bytes.NewReader(payload)), nil)
		var (
			got    []byte
			buffer = make([]byte, size)
			err    error
			n      int
		)
		for err == nil {
			n, err = conn.Read(buffer)
			got = append(got, buffer[:n]...)
		}
		if err != io.EOF || !bytes.Equal(got, payload) {
			t.Fatalf("read by %d: %d of %d bytes, err %v", size, len(got), len(payload), err)
		}
		conn.Close()
	}
}
