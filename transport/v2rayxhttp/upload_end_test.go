package v2rayxhttp

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// SPECS/TASKS/216-XHTTP_UPLOAD_409 — a site that answers in the middle of a
// request and closes: the server ends the upload side of the session, and the
// answer still has to reach the client whole.

// earlyAnswerServer follows Xray's hub.go: sessions by id, a bounded upload queue
// whose blocked pushes are refused once it is closed, a GET that carries the
// answer, a session that is gone with its GET. The site behind it reads
// earlyAnswerAfter bytes, closes, and its answer comes slower than the refusals.
type earlyAnswerServer struct {
	refusal int // the status of a push into a closed queue
	answer  []byte

	access   sync.Mutex
	sessions map[string]*earlyAnswerSession
	refused  int
}

const earlyAnswerAfter = 100 * 1024

type earlyAnswerSession struct {
	access  sync.Mutex
	got     int
	enough  chan struct{} // the site has read what it wanted and reads no more
	closed  chan struct{} // the upload queue is closed
	pending chan struct{} // room of the queue
}

func newEarlyAnswerServer(refusal int) *earlyAnswerServer {
	return &earlyAnswerServer{
		refusal:  refusal,
		answer:   bytes.Repeat([]byte("403 Forbidden;"), 256*1024/14),
		sessions: make(map[string]*earlyAnswerSession),
	}
}

func (s *earlyAnswerSession) read(n int) {
	s.access.Lock()
	defer s.access.Unlock()
	before := s.got
	s.got += n
	if before < earlyAnswerAfter && s.got >= earlyAnswerAfter {
		close(s.enough)
	}
}

func (s *earlyAnswerServer) session(id string) *earlyAnswerSession {
	s.access.Lock()
	defer s.access.Unlock()
	session := s.sessions[id]
	if session == nil {
		session = &earlyAnswerSession{enough: make(chan struct{}), closed: make(chan struct{}), pending: make(chan struct{}, 4)}
		s.sessions[id] = session
	}
	return session
}

func (s *earlyAnswerServer) writeAnswer(w http.ResponseWriter) {
	for rest := s.answer; len(rest) > 0; {
		n := min(16*1024, len(rest))
		w.Write(rest[:n])
		w.(http.Flusher).Flush()
		rest = rest[n:]
		time.Sleep(3 * time.Millisecond)
	}
}

func (s *earlyAnswerServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	id, seq, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/xhttp/"), "/")
	buffer := make([]byte, 16*1024)
	switch {
	case r.Method == http.MethodGet:
		session := s.session(id)
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case <-session.enough:
		case <-r.Context().Done():
			return
		}
		close(session.closed)
		s.writeAnswer(w)
		s.access.Lock()
		delete(s.sessions, id)
		s.access.Unlock()
	case seq != "": // packet-up
		session := s.session(id)
		n, err := io.Copy(io.Discard, r.Body)
		if err != nil {
			return
		}
		select {
		case <-session.enough:
			// The queue fills up, the rest waits in the push.
			select {
			case session.pending <- struct{}{}:
				w.WriteHeader(http.StatusOK)
			case <-session.closed:
				s.access.Lock()
				s.refused++
				s.access.Unlock()
				w.WriteHeader(s.refusal)
			case <-r.Context().Done():
			}
		default:
			session.read(int(n))
			w.WriteHeader(http.StatusOK)
		}
	case id != "": // stream-up
		session := s.session(id)
		http.NewResponseController(w).EnableFullDuplex()
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		for {
			select {
			case <-session.enough:
				select {
				case <-session.closed:
				case <-r.Context().Done():
				}
				return
			default:
			}
			n, err := r.Body.Read(buffer)
			session.read(n)
			if err != nil {
				return
			}
		}
	default: // stream-one
		http.NewResponseController(w).EnableFullDuplex()
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		if _, err := io.CopyN(io.Discard, r.Body, earlyAnswerAfter); err != nil {
			return
		}
		s.writeAnswer(w)
	}
}

// relayUpload does with conn what the router does: one goroutine per direction,
// and both ends are closed on the first Write error. The client has far more to
// send than the site reads.
func relayUpload(conn net.Conn) (answer []byte, readErr, writeErr error) {
	written := make(chan error, 1)
	go func() {
		chunk := make([]byte, 32*1024)
		for i := 0; i < 32*64; i++ {
			if _, err := conn.Write(chunk); err != nil {
				conn.Close()
				written <- err
				return
			}
		}
		written <- nil
	}()
	buffer := make([]byte, 4096)
	for {
		n, err := conn.Read(buffer)
		answer = append(answer, buffer[:n]...)
		if err != nil {
			readErr = err
			break
		}
		time.Sleep(200 * time.Microsecond) // the client is no faster than the server
	}
	conn.Close()
	return answer, readErr, <-written
}

func checkEarlyAnswer(t *testing.T, handler *earlyAnswerServer, address net.Addr, version httpVersion, tlsConfig func() tls.Config) {
	t.Helper()
	for _, mode := range []string{modeAuto, modePacketUp, modeStreamUp, modeStreamOne} {
		t.Run(mode, func(t *testing.T) {
			transport, err := NewClient(context.Background(), N.SystemDialer, M.SocksaddrFromNet(address), option.V2RayXHTTPOptions{
				Mode: mode, Path: "/xhttp", ScMaxEachPostBytes: "65536", ScMinPostsIntervalMs: "0",
			}, tlsConfig())
			if err != nil {
				t.Fatal(err)
			}
			defer transport.Close()
			if got := transport.(*Client).httpVersion; got != version {
				t.Fatalf("HTTP version = %s, want %s", got, version)
			}
			for i := range 3 {
				conn, err := transport.DialContext(context.Background())
				if err != nil {
					t.Fatalf("dial %d: %v", i, err)
				}
				started := time.Now()
				answer, readErr, writeErr := relayUpload(conn)
				if readErr != io.EOF || !bytes.Equal(answer, handler.answer) {
					t.Fatalf("connection %d: %d of %d bytes of the answer, read error %v, write error %v", i, len(answer), len(handler.answer), readErr, writeErr)
				}
				if elapsed := time.Since(started); elapsed >= uploadEndLimit {
					t.Fatalf("connection %d took %v", i, elapsed)
				}
			}
		})
	}
}

func TestEarlyAnswerHTTP1(t *testing.T) {
	handler := newEarlyAnswerServer(http.StatusConflict)
	server := httptest.NewServer(handler)
	defer server.Close()
	checkEarlyAnswer(t, handler, server.Listener.Addr(), httpVersion11, func() tls.Config { return nil })
}

func TestEarlyAnswerHTTP2(t *testing.T) {
	for _, refusal := range []int{http.StatusConflict, http.StatusInternalServerError} {
		t.Run(strconv.Itoa(refusal), func(t *testing.T) {
			handler := newEarlyAnswerServer(refusal)
			server := httptest.NewUnstartedServer(handler)
			server.EnableHTTP2 = true
			server.StartTLS()
			defer server.Close()
			checkEarlyAnswer(t, handler, server.Listener.Addr(), httpVersion2, func() tls.Config { return strictPaddingTLS(t, "h2") })
			handler.access.Lock()
			defer handler.access.Unlock()
			if handler.refused == 0 {
				t.Fatal("no POST was refused: the test did not reach the case")
			}
		})
	}
}

// overTransport is pipelineTransport with a download the test feeds; the response
// headers of the GET wait for headers.
type overTransport struct {
	*pipelineTransport
	headers  chan struct{}
	download *io.PipeReader
	server   *io.PipeWriter
}

func newOverTransport(status int) *overTransport {
	transport := &overTransport{pipelineTransport: newPipelineTransport(), headers: make(chan struct{})}
	transport.status = func(uint64) int { return status }
	transport.download, transport.server = io.Pipe()
	return transport
}

func (t *overTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Method != http.MethodGet {
		return t.pipelineTransport.RoundTrip(request)
	}
	select {
	case <-t.headers:
		return &http.Response{StatusCode: http.StatusOK, Body: t.download}, nil
	case <-request.Context().Done():
		return nil, request.Context().Err()
	}
}

// dialOver returns a conn whose POSTs, several of them in flight, have all been
// answered with status.
func dialOver(t *testing.T, transport *overTransport, endLimit time.Duration) (*Client, *packetConn) {
	t.Helper()
	const posts = 5
	for seq := uint64(0); seq < posts; seq++ {
		transport.hold(seq)
	}
	client := packetUpStubClient(t, transport, metaOptions{ScMinPostsIntervalMs: "0"})
	dialed, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dialed.Close() })
	conn := dialed.(*packetConn)
	conn.endLimit = endLimit
	for range posts {
		if _, err := conn.Write([]byte("payload")); err != nil {
			t.Fatal(err)
		}
		transport.waitArrival(t, "post in flight")
	}
	for seq := uint64(0); seq < posts; seq++ {
		transport.release(seq)
	}
	conn.posts.Wait()
	return client, conn
}

func overFailures(client *Client) (failures int32, failing bool) {
	client.xmux.access.Lock()
	defer client.xmux.access.Unlock()
	for _, pooled := range client.xmux.clients {
		failures += pooled.consecFails.Load()
		failing = failing || pooled.failing.Load()
	}
	return failures, failing
}

func wantOverError(t *testing.T, what string, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), "unexpected upload status") {
		t.Fatalf("%s = %v, want the upload status", what, err)
	}
}

func wantResult(t *testing.T, what string, results <-chan error) error {
	t.Helper()
	select {
	case err := <-results:
		return err
	case <-time.After(writeFreeBudget):
		t.Fatalf("%s did not return", what)
		return nil
	}
}

func writeOver(conn net.Conn) <-chan error {
	result := make(chan error, 1)
	go func() {
		_, err := conn.Write([]byte("after"))
		result <- err
	}()
	return result
}

// TestPacketUpSessionOver: several POSTs are refused at once, before the response
// headers of the GET or after them. The answer is read to its end, Write reports
// the refusal after it, and the pooled connection stays healthy.
func TestPacketUpSessionOver(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		status       int
		wantFailures int32
	}{
		{http.StatusConflict, 0},
		{http.StatusInternalServerError, 1},
	} {
		for _, headersFirst := range []bool{true, false} {
			t.Run(strconv.Itoa(testCase.status)+" headers first "+strconv.FormatBool(headersFirst), func(t *testing.T) {
				t.Parallel()
				transport := newOverTransport(testCase.status)
				if headersFirst {
					close(transport.headers)
				}
				client, conn := dialOver(t, transport, uploadEndLimit)
				if failures, failing := overFailures(client); failures != testCase.wantFailures || failing {
					t.Fatalf("failures = %d, failing = %v, want %d and false", failures, failing, testCase.wantFailures)
				}
				write := writeOver(conn)
				if !headersFirst {
					close(transport.headers)
				}
				go func() {
					for range 10 {
						transport.server.Write([]byte("answer;"))
						time.Sleep(10 * time.Millisecond)
					}
					transport.server.Close()
				}()
				select {
				case err := <-write:
					t.Fatalf("Write returned %v before the answer was read", err)
				case <-time.After(50 * time.Millisecond):
				}
				answer, err := io.ReadAll(conn)
				if err != nil || string(answer) != strings.Repeat("answer;", 10) {
					t.Fatalf("answer = %q, %v", answer, err)
				}
				wantOverError(t, "Write", wantResult(t, "Write", write))
				_, err = conn.Write([]byte("later"))
				wantOverError(t, "later Write", err)
				conn.Close()
				waitOpenUsage(t, client, 0)
			})
		}
	}
}

// TestPacketUpSessionOverSilent: a server that refuses the upload and never ends
// the download holds neither Read nor Write longer than the limit.
func TestPacketUpSessionOverSilent(t *testing.T) {
	t.Parallel()
	for _, headers := range []bool{true, false} {
		t.Run("headers "+strconv.FormatBool(headers), func(t *testing.T) {
			t.Parallel()
			transport := newOverTransport(http.StatusConflict)
			if headers {
				close(transport.headers)
			}
			client, conn := dialOver(t, transport, 200*time.Millisecond)
			write := writeOver(conn)
			read := make(chan error, 1)
			go func() {
				_, err := conn.Read(make([]byte, 1))
				read <- err
			}()
			wantOverError(t, "Read", wantResult(t, "Read", read))
			wantOverError(t, "Write", wantResult(t, "Write", write))
			if failures, _ := overFailures(client); failures != 0 {
				t.Fatalf("failures = %d, want 0", failures)
			}
			conn.Close()
			waitOpenUsage(t, client, 0)
		})
	}
}

// TestPacketUpSessionOverProgress: the limit counts from the last byte, a long
// answer is not cut.
func TestPacketUpSessionOverProgress(t *testing.T) {
	t.Parallel()
	transport := newOverTransport(http.StatusConflict)
	close(transport.headers)
	_, conn := dialOver(t, transport, 500*time.Millisecond)
	go func() {
		for range 15 {
			transport.server.Write([]byte("x"))
			time.Sleep(100 * time.Millisecond)
		}
		transport.server.Close()
	}()
	answer, err := io.ReadAll(conn)
	if err != nil || len(answer) != 15 {
		t.Fatalf("%d of 15 bytes, %v", len(answer), err)
	}
}

// TestPacketUpSessionOverClose: Close in the middle of the answer releases Read
// and Write at once, and nothing of the conn stays behind.
func TestPacketUpSessionOverClose(t *testing.T) {
	before := runtime.NumGoroutine()
	transport := newOverTransport(http.StatusConflict)
	close(transport.headers)
	client, conn := dialOver(t, transport, uploadEndLimit)
	write := writeOver(conn)
	read := make(chan error, 1)
	go func() {
		_, err := conn.Read(make([]byte, 1))
		read <- err
	}()
	time.Sleep(50 * time.Millisecond)
	conn.Close()
	if err := wantResult(t, "Read", read); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Read = %v, want net.ErrClosed", err)
	}
	if err := wantResult(t, "Write", write); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("Write = %v, want net.ErrClosed", err)
	}
	waitOpenUsage(t, client, 0)
	if failures, _ := overFailures(client); failures != 0 {
		t.Fatalf("failures = %d, want 0", failures)
	}
	deadline := time.Now().Add(writeFreeBudget)
	for runtime.NumGoroutine() > before {
		if time.Now().After(deadline) {
			stacks := make([]byte, 1<<20)
			t.Fatalf("%d goroutines, %d before the dial:\n%s", runtime.NumGoroutine(), before, stacks[:runtime.Stack(stacks, true)])
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestStreamUpBrokenUploadFailsAtOnce: a refusal that is no end of the session is
// reported without waiting for the download, as before.
func TestStreamUpBrokenUploadFailsAtOnce(t *testing.T) {
	t.Parallel()
	reader, writer := io.Pipe()
	client := stubClient(t, modeStreamUp, newPipelineTransport())
	pooled, err := client.xmux.getContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	conn := newStreamConn(reader, writer, client.serverAddr, newXmuxRelease(pooled))
	defer conn.Close()
	write := writeOver(conn)
	refusal := errors.New("refused")
	conn.uploadBroken(refusal)
	if err := wantResult(t, "Write", write); !errors.Is(err, refusal) {
		t.Fatalf("Write = %v, want %v", err, refusal)
	}
}

// TestPacketUpSessionOverTotal: a download that keeps flowing does not hold the
// Writes for ever.
func TestPacketUpSessionOverTotal(t *testing.T) {
	t.Parallel()
	transport := newOverTransport(http.StatusConflict)
	close(transport.headers)
	client := packetUpStubClient(t, transport, metaOptions{ScMinPostsIntervalMs: "0"})
	dialed, err := client.DialContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer dialed.Close()
	conn := dialed.(*packetConn)
	conn.endTotal = 300 * time.Millisecond
	go func() {
		for {
			if _, err := transport.server.Write([]byte("x")); err != nil {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	read := make(chan error, 1)
	go func() {
		_, err := io.Copy(io.Discard, conn)
		read <- err
	}()
	if _, err := conn.Write([]byte("payload")); err != nil {
		t.Fatal(err)
	}
	transport.waitArrival(t, "post 0")
	conn.posts.Wait()
	wantOverError(t, "Write", wantResult(t, "Write", writeOver(conn)))
	wantOverError(t, "Read", wantResult(t, "Read", read))
}

// TestAwaitEndLimits: the limits belong to the end of the upload, not to each
// Write: with a live download the first Write gives up at endTotal, and the ones
// after it return at once.
func TestAwaitEndLimits(t *testing.T) {
	t.Parallel()
	var reader lateReader
	reader.init(nil)
	reader.endLimit = 200 * time.Millisecond
	reader.endTotal = 500 * time.Millisecond
	download, server := io.Pipe()
	defer download.Close()
	reader.setupReader(download, nil)
	go func() {
		for {
			if _, err := server.Write([]byte("x")); err != nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	go io.Copy(io.Discard, &reader)
	started := time.Now()
	if reader.awaitEnd(nil) {
		t.Fatal("the end of a live download reported")
	}
	if elapsed := time.Since(started); elapsed < reader.endTotal || elapsed > writeFreeBudget {
		t.Fatalf("gave up after %v, want %v", elapsed, reader.endTotal)
	}
	started = time.Now()
	for range 5 {
		reader.awaitEnd(nil)
	}
	if elapsed := time.Since(started); elapsed >= reader.endLimit {
		t.Fatalf("five later calls took %v", elapsed)
	}
}

// dataErrorBody returns its data together with the error.
type dataErrorBody struct{ err error }

func (b dataErrorBody) Read(p []byte) (int, error) { return copy(p, "tail"), b.err }
func (b dataErrorBody) Close() error               { return nil }

// TestReadDataWithError: a final error that comes along with data ends the
// download at once; io.EOF goes out by the next Read, after the data.
func TestReadDataWithError(t *testing.T) {
	t.Parallel()
	for _, bodyErr := range []error{errors.New("torn off"), io.EOF} {
		var reader lateReader
		reader.init(nil)
		reader.setupReader(dataErrorBody{bodyErr}, nil)
		n, err := reader.Read(make([]byte, 16))
		if n != 4 {
			t.Fatalf("read %d bytes, want 4", n)
		}
		ended := false
		select {
		case <-reader.ended:
			ended = true
		default:
		}
		if bodyErr == io.EOF && (err != nil || ended) {
			t.Fatalf("io.EOF with data: err = %v, ended = %v, want the data alone", err, ended)
		}
		if bodyErr != io.EOF && (err == nil || !ended) {
			t.Fatalf("an error with data: err = %v, ended = %v", err, ended)
		}
	}
}

// TestStreamUpTornUploadResponse: a network failure of the upload response after
// its 200 is a failure, not the end of the session. Write reports it at once,
// though the download is alive.
func TestStreamUpTornUploadResponse(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NewResponseController(w).EnableFullDuplex()
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		if r.Method == http.MethodGet {
			<-r.Context().Done()
			return
		}
		r.Body.Read(make([]byte, 16))
		// The connection breaks in the middle of the response. A panic would not do:
		// net/http reads the rest of the request before it closes the socket.
		connection, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		connection.Close()
	}))
	defer server.Close()
	transport, err := NewClient(context.Background(), N.SystemDialer, M.SocksaddrFromNet(server.Listener.Addr()), option.V2RayXHTTPOptions{
		Mode: modeStreamUp, Path: "/xhttp",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	conn, err := transport.DialContext(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	result := make(chan error, 1)
	go func() {
		for {
			if _, err := conn.Write([]byte("payload")); err != nil {
				result <- err
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	if err := wantResult(t, "Write", result); errors.Is(err, errUploadStreamEnded) {
		t.Fatalf("Write = %v: a torn response taken for the end of the upload", err)
	}
	select {
	case <-conn.(*streamConn).ended:
		t.Fatal("the download ended: the test did not reach the case")
	default:
	}
}
