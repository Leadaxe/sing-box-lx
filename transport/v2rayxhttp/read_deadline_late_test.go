package v2rayxhttp

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
)

// closeCountingBody is a download body with data in it that counts its closes.
type closeCountingBody struct {
	io.Reader
	closes atomic.Int32
}

func (b *closeCountingBody) Close() error {
	b.closes.Add(1)
	return nil
}

// TestReadDeadlineExpiredBeforeResponse: a read deadline that fired while the
// download response was still pending is final (SPECS/TASKS/050, one-shot): a
// body bound later is closed, and Read keeps reporting the timeout instead of
// picking between it and the body's data at random.
func TestReadDeadlineExpiredBeforeResponse(t *testing.T) {
	serverAddr := M.ParseSocksaddr("example.com:443")
	type lateConn interface {
		net.Conn
		setupReader(reader io.ReadCloser, err error)
	}
	for name, newConn := range map[string]func() lateConn{
		"stream": func() lateConn {
			uploadReader, uploadWriter := io.Pipe()
			return newStreamConn(uploadReader, uploadWriter, serverAddr, nil)
		},
		"split": func() lateConn {
			uploadReader, uploadWriter := io.Pipe()
			return newSplitConn(uploadReader, uploadWriter, serverAddr, nil)
		},
		"packet": func() lateConn {
			return newPacketConn(context.Background(), &Client{}, "session", serverAddr, nil)
		},
	} {
		t.Run(name, func(t *testing.T) {
			for i := 0; i < 32; i++ {
				conn := newConn()
				if err := conn.SetReadDeadline(time.Now().Add(-time.Second)); err != nil {
					t.Fatal(err)
				}
				body := &closeCountingBody{Reader: strings.NewReader("late data")}
				conn.setupReader(body, nil)
				if n, err := conn.Read(make([]byte, 16)); !errors.Is(err, os.ErrDeadlineExceeded) {
					t.Fatalf("Read after an expired deadline = %d, %v, want os.ErrDeadlineExceeded", n, err)
				}
				if body.closes.Load() == 0 {
					t.Fatal("body bound after the deadline expired was left open")
				}
				conn.Close()
			}
		})
	}
}
