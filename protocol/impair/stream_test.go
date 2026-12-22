package impair

import (
	"errors"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"
)

// stubStream is a carrier: Read returns data once, then err as soon as end is
// closed.
type stubStream struct {
	net.Conn
	data   []byte
	err    error
	end    chan struct{}
	closed chan struct{}
}

func (s *stubStream) Read(p []byte) (int, error) {
	if len(s.data) > 0 {
		n := copy(p, s.data)
		s.data = s.data[n:]
		return n, nil
	}
	select {
	case <-s.end:
		return 0, s.err
	case <-s.closed:
		return 0, net.ErrClosed
	}
}

func (s *stubStream) Write(p []byte) (int, error) { return len(p), nil }
func (s *stubStream) Close() error                { close(s.closed); return nil }

func newStubStreamConn(t *testing.T, link LinkOptions, data string, end error) (*shaper, *streamConn, *stubStream) {
	t.Helper()
	cfg, err := resolve(Options{Seed: seed(1), LinkParams: lp(link)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	sh := newShaper(cfg, realClock())
	t.Cleanup(sh.close)
	carrier := &stubStream{data: []byte(data), err: end, end: make(chan struct{}), closed: make(chan struct{})}
	conn := newStreamConn(sh, carrier, nil)
	t.Cleanup(func() { conn.Close() })
	return sh, conn, carrier
}

// The end of the carrier's stream and its read error travel the line like
// data: not before delay has passed.
func TestStreamEndDelayed(t *testing.T) {
	const delay = 200 * time.Millisecond
	for _, end := range []error{io.EOF, syscall.ECONNRESET} {
		for _, data := range []string{"", "tail"} {
			_, conn, carrier := newStubStreamConn(t, LinkOptions{Delay: "200ms"}, data, end)
			start := time.Now()
			close(carrier.end)
			got, err := io.ReadAll(conn)
			if end == io.EOF && err != nil || end != io.EOF && !errors.Is(err, end) {
				t.Fatalf("%v after %q: read error %v", end, data, err)
			}
			if string(got) != data {
				t.Fatalf("%v: got %q, want %q", end, got, data)
			}
			if passed := time.Since(start); passed < delay {
				t.Errorf("%v after %q arrived in %v, before the delay of %v", end, data, passed, delay)
			}
			// the end is final: no further wait
			start = time.Now()
			if _, err = conn.Read(make([]byte, 1)); !errors.Is(err, end) || time.Since(start) > delay/2 {
				t.Errorf("second read: %v in %v", err, time.Since(start))
			}
		}
	}
}

// An outage holds the end of the stream until the line is back, whether the
// carrier ended during the outage or just before it.
func TestStreamEndHeldByOutage(t *testing.T) {
	for _, before := range []bool{true, false} {
		sh, conn, carrier := newStubStreamConn(t, LinkOptions{Delay: "50ms"}, "", io.EOF)
		if before {
			close(carrier.end)
			time.Sleep(20 * time.Millisecond)
		}
		sh.model.set(mustEvent(t, ScheduleEntry{LinkParams: lp(LinkOptions{Outage: boolp(true)})}))
		if !before {
			close(carrier.end)
		}
		conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
		if _, err := conn.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("ended before the outage %v: read during the outage: %v", before, err)
		}
		sh.model.set(mustEvent(t, ScheduleEntry{LinkParams: lp(LinkOptions{Outage: boolp(false)})}))
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, err := conn.Read(make([]byte, 1)); err != io.EOF {
			t.Fatalf("ended before the outage %v: read after the outage: %v", before, err)
		}
	}
}
