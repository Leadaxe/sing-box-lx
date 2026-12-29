package v2rayxhttp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
)

// SPECS/TASKS/141-XHTTP_PACKET_UP_PIPELINE, "Close"
//
// Write accepts bytes into a buffer, so Close owes them to the server: the
// buffered tail and the outstanding POSTs finish before the stream is torn
// down. An Xray server drops the session, and every packet still queued in it,
// once the download GET ends, so the download outlives the uploads — for
// packetUpCloseGrace at most: a blocked Read waits for its end.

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
	payload := bytes.Repeat([]byte("tail"), 16*1024)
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

// TestPacketUpCloseDownloadOutlivesTail: with a server that answers promptly the
// download is closed after the tail, not before it.
func TestPacketUpCloseDownloadOutlivesTail(t *testing.T) {
	t.Parallel()
	transport := newPipelineTransport()
	client := packetUpStubClient(t, transport, metaOptions{ScMinPostsIntervalMs: "30", ScMaxEachPostBytes: "8"})
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	pending := blockedRead(conn)
	<-conn.(*packetConn).created // the download goroutine writes reader before this
	body := conn.(*packetConn).reader.(*blockingBody)
	var early atomic.Bool
	transport.access.Lock()
	transport.status = func(uint64) int {
		select {
		case <-body.release:
			early.Store(true)
		default:
		}
		return http.StatusOK
	}
	transport.access.Unlock()
	if _, err := conn.Write([]byte("12345678tail")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	conn.Close()
	if err := <-pending; !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Read pending at Close = %v, want net.ErrClosed", err)
	}
	waitOpenUsage(t, client, 0)
	if posts := transport.seen(); len(posts) != 2 || string(posts[1].body) != "tail" {
		t.Fatalf("server saw %v, want two posts", posts)
	}
	if early.Load() {
		t.Fatal("download closed before the tail was delivered")
	}
}

// TestPacketUpCloseGrace: a tail that is not delivered in packetUpCloseGrace
// does not hold the reader any longer — with the download bound or still
// pending — and goes on without the download.
func TestPacketUpCloseGrace(t *testing.T) {
	t.Parallel()
	for name, pendingDownload := range map[string]bool{"bound download": false, "pending download": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			transport := newPipelineTransport()
			transport.hold(0)
			var roundTripper http.RoundTripper = transport
			hang := &hangRoundTripper{}
			if pendingDownload {
				roundTripper = methodRoundTripper{get: hang, post: transport}
			}
			client := packetUpStubClient(t, roundTripper, metaOptions{ScMinPostsIntervalMs: "600", ScMaxEachPostBytes: "8"})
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
			started := time.Now()
			conn.Close()
			err = <-pending
			if elapsed := time.Since(started); elapsed > packetUpCloseGrace+200*time.Millisecond {
				t.Fatalf("Read pending at Close was held for %v", elapsed)
			}
			if !errors.Is(err, net.ErrClosed) {
				t.Fatalf("Read pending at Close = %v, want net.ErrClosed", err)
			}
			if got := openUsageOf(client); got != 1 {
				t.Fatalf("openUsage = %d with the tail undelivered, want 1", got)
			}
			if seq := transport.waitArrival(t, "tail after the download is closed"); seq != 1 {
				t.Fatalf("tail has seq %d, want 1", seq)
			}
			transport.release(0)
			waitOpenUsage(t, client, 0)
			if fails := client.xmux.clients[0].consecFails.Load(); fails != 0 {
				t.Fatalf("closing the download counted as %d failures of the connection", fails)
			}
		})
	}
}

// TestPacketUpCloseDeadTransport: a connection known to be dead gets no grace.
func TestPacketUpCloseDeadTransport(t *testing.T) {
	t.Parallel()
	transport := newPipelineTransport()
	transport.hold(0)
	client := packetUpStubClient(t, transport, metaOptions{ScMinPostsIntervalMs: "0"})
	conn, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatalf("DialContext: %v", err)
	}
	if _, err := conn.Write([]byte("held")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	transport.waitArrival(t, "held post")
	pending := blockedRead(conn)
	client.xmux.clients[0].failing.Store(true)
	started := time.Now()
	conn.Close()
	if err := <-pending; !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Read pending at Close = %v, want net.ErrClosed", err)
	}
	if elapsed := time.Since(started); elapsed >= packetUpCloseGrace {
		t.Fatalf("Read pending at Close was held for %v on a dead connection", elapsed)
	}
	transport.release(0)
}

// TestPacketUpDownloadBoundAfterFailure: a POST may be refused before the
// download response arrives; the body bound after that is closed, so Read
// reports the refusal instead of blocking in a body nobody will end.
func TestPacketUpDownloadBoundAfterFailure(t *testing.T) {
	t.Parallel()
	conn := newPacketConn(context.Background(), &Client{}, "session", M.ParseSocksaddr("example.com:443"), nil)
	defer conn.Close()
	refused := errors.New("post refused")
	conn.abort(refused, false)
	conn.setupReader(newBlockingBody(), nil)
	select {
	case err := <-blockedRead(conn):
		if !errors.Is(err, refused) {
			t.Fatalf("Read = %v, want %v", err, refused)
		}
	case <-time.After(writeFreeBudget):
		t.Fatal("Read is blocked in a body bound after the stream failed")
	}
}

// directBody records where its Read is called from and what buffer it gets.
type directBody struct {
	buffer    *byte
	goroutine string
}

func (b *directBody) Read(p []byte) (int, error) {
	b.buffer, b.goroutine = &p[0], goroutineID()
	return copy(p, "data"), nil
}

func (b *directBody) Close() error { return nil }

// goroutineID is the "goroutine N" head of the caller's stack trace.
func goroutineID() string {
	stack := make([]byte, 64)
	stack = stack[:runtime.Stack(stack, false)]
	return string(stack[:bytes.IndexByte(stack, '[')])
}

// TestPacketUpReadIsDirect guards the download's hot path: the body is read in
// the caller's goroutine into the caller's buffer. A goroutine in between cost
// 50 % more CPU per byte and 13 % of the speed on a router (SPEC 141 §2).
func TestPacketUpReadIsDirect(t *testing.T) {
	t.Parallel()
	conn := newPacketConn(context.Background(), &Client{}, "session", M.ParseSocksaddr("example.com:443"), nil)
	defer conn.Close()
	body := &directBody{}
	conn.setupReader(body, nil)
	buffer := make([]byte, 16)
	if n, err := conn.Read(buffer); err != nil || string(buffer[:n]) != "data" {
		t.Fatalf("Read = %q, %v", buffer[:n], err)
	}
	if body.buffer != &buffer[0] {
		t.Fatal("the body is read into an intermediate buffer")
	}
	if caller := goroutineID(); body.goroutine != caller {
		t.Fatalf("the body is read in %s, the caller is %s", body.goroutine, caller)
	}
}
