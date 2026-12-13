package route

import (
	"context"
	"errors"
	"io"
	"net"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// SPEC 186: tests are named after the rules of ALGORITHM.md.

func lxHCSetTimeout(t testing.TB, timeout time.Duration) {
	old := lxHalfCloseIdleTimeout
	lxHalfCloseIdleTimeout = timeout
	t.Cleanup(func() { lxHalfCloseIdleTimeout = old })
}

func lxHCPair(t testing.TB) (*net.TCPConn, *net.TCPConn) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, _ := listener.Accept()
		accepted <- conn
	}()
	client, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	server := <-accepted
	if server == nil {
		t.Fatal("accept failed")
	}
	t.Cleanup(func() {
		client.Close()
		server.Close()
	})
	return client.(*net.TCPConn), server.(*net.TCPConn)
}

type lxHCDialer struct {
	conn net.Conn
}

func (d *lxHCDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return d.conn, nil
}

func (d *lxHCDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, errors.New("not supported")
}

type lxHCEnv struct {
	app    *net.TCPConn // the application's end
	remote *net.TCPConn // the remote server's end
	closes atomic.Int32
}

// lxHCStart opens a connection through ConnectionManager.NewConnection between a
// test application and a test server, both on loopback TCP.
func lxHCStart(t testing.TB, wrapRemote func(net.Conn) net.Conn, beforeStart func(env *lxHCEnv)) *lxHCEnv {
	env := &lxHCEnv{}
	var inbound, dialed *net.TCPConn
	env.app, inbound = lxHCPair(t)
	dialed, env.remote = lxHCPair(t)
	var remoteConn net.Conn = dialed
	if wrapRemote != nil {
		remoteConn = wrapRemote(dialed)
	}
	if beforeStart != nil {
		beforeStart(env)
	}
	manager := NewConnectionManager(context.Background(), log.NewNOPFactory().NewLogger("test"))
	metadata := adapter.InboundContext{Destination: M.SocksaddrFromNet(env.remote.LocalAddr())}
	manager.NewConnection(context.Background(), &lxHCDialer{remoteConn}, inbound, metadata, func(error) {
		env.closes.Add(1)
	})
	return env
}

// lxHCReadUntilError reads conn until an error and returns the bytes read and when the error came.
func lxHCReadUntilError(t testing.TB, conn net.Conn, within time.Duration) (int, time.Time, error) {
	_ = conn.SetReadDeadline(time.Now().Add(within))
	var total int
	buffer := make([]byte, 1024)
	for {
		n, err := conn.Read(buffer)
		total += n
		if err != nil {
			if errors.Is(err, net.ErrClosed) || isTimeoutErr(err) {
				t.Fatalf("read: %v", err)
			}
			return total, time.Now(), err
		}
	}
}

func isTimeoutErr(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func (env *lxHCEnv) waitCloses(t testing.TB, within time.Duration) {
	deadline := time.Now().Add(within)
	for env.closes.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("onClose was not called")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if n := env.closes.Load(); n != 1 {
		t.Fatalf("onClose called %d times", n)
	}
}

func lxHCExpectEOF(t testing.TB, conn net.Conn, within time.Duration) time.Time {
	_, at, err := lxHCReadUntilError(t, conn, within)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("want EOF, got %v", err)
	}
	return at
}

func lxHCCheckElapsed(t testing.TB, from time.Time, to time.Time, timeout time.Duration) {
	elapsed := to.Sub(from)
	if elapsed < timeout {
		t.Fatalf("closed after %v, before the limit %v", elapsed, timeout)
	}
	if elapsed > timeout+2*time.Second {
		t.Fatalf("closed after %v, limit %v", elapsed, timeout)
	}
}

// R4: the application finished, the remote side is alive and silent.
func TestLxHalfCloseR4ClientFinishedSilentRemote(t *testing.T) {
	const timeout = 300 * time.Millisecond
	lxHCSetTimeout(t, timeout)
	env := lxHCStart(t, nil, nil)
	finished := time.Now() // before the core can arm
	if err := env.app.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	lxHCExpectEOF(t, env.remote, time.Second) // upload half-closed towards the server
	closedAt := lxHCExpectEOF(t, env.app, timeout+3*time.Second)
	lxHCCheckElapsed(t, finished, closedAt, timeout)
	env.waitCloses(t, time.Second)
}

// R7: the remote side finished, the application is alive and silent.
func TestLxHalfCloseR7RemoteFinishedSilentClient(t *testing.T) {
	const timeout = 300 * time.Millisecond
	lxHCSetTimeout(t, timeout)
	env := lxHCStart(t, nil, nil)
	finished := time.Now() // before the core can arm
	if err := env.remote.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	lxHCExpectEOF(t, env.app, time.Second) // download half-closed towards the application
	closedAt := lxHCExpectEOF(t, env.remote, timeout+3*time.Second)
	lxHCCheckElapsed(t, finished, closedAt, timeout)
	env.waitCloses(t, time.Second)
}

// R2: data after the half-close keeps the connection alive for several limits.
func TestLxHalfCloseR2DataKeepsAlive(t *testing.T) {
	const (
		timeout = 300 * time.Millisecond
		writes  = 16
	)
	lxHCSetTimeout(t, timeout)
	env := lxHCStart(t, nil, nil)
	if err := env.app.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	lxHCExpectEOF(t, env.remote, time.Second)
	var lastWrite atomic.Int64
	go func() {
		for range writes {
			lastWrite.Store(time.Now().UnixNano()) // before the core can see the byte
			if _, err := env.remote.Write([]byte{1}); err != nil {
				return
			}
			time.Sleep(timeout / 4)
		}
	}()
	total, closedAt, err := lxHCReadUntilError(t, env.app, 10*time.Second)
	if !errors.Is(err, io.EOF) {
		t.Fatalf("want EOF, got %v", err)
	}
	if total != writes {
		t.Fatalf("got %d of %d bytes: closed while data was flowing", total, writes)
	}
	lxHCCheckElapsed(t, time.Unix(0, lastWrite.Load()), closedAt, timeout)
	env.waitCloses(t, time.Second)
}

// R5: a connection whose both sides close by themselves is not touched.
func TestLxHalfCloseR5NormalCloseUnchanged(t *testing.T) {
	lxHCSetTimeout(t, 5*time.Second)
	env := lxHCStart(t, nil, nil)
	if _, err := env.app.Write([]byte("request")); err != nil {
		t.Fatal(err)
	}
	if err := env.app.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	if n, _, _ := lxHCReadUntilError(t, env.remote, time.Second); n != len("request") {
		t.Fatalf("server got %d bytes", n)
	}
	if _, err := env.remote.Write([]byte("response")); err != nil {
		t.Fatal(err)
	}
	env.remote.Close()
	if n, _, _ := lxHCReadUntilError(t, env.app, time.Second); n != len("response") {
		t.Fatalf("application got %d bytes", n)
	}
	env.waitCloses(t, time.Second)
}

// R6: the limit runs out at about the time the second direction ends: onClose once.
func TestLxHalfCloseR6OnCloseOnceRace(t *testing.T) {
	const timeout = 50 * time.Millisecond
	lxHCSetTimeout(t, timeout)
	for i := range 30 {
		env := lxHCStart(t, nil, nil)
		if err := env.app.CloseWrite(); err != nil {
			t.Fatal(err)
		}
		lxHCExpectEOF(t, env.remote, time.Second)
		time.Sleep(timeout - 5*time.Millisecond + time.Duration(i%10)*time.Millisecond)
		env.remote.Close()
		env.waitCloses(t, 2*time.Second)
	}
}

// I5: no goroutine stays behind once the connections are closed, either way.
func TestLxHalfCloseI5NoLeak(t *testing.T) {
	const timeout = 100 * time.Millisecond
	lxHCSetTimeout(t, timeout)
	baseline := runtime.NumGoroutine()
	for i := range 20 {
		env := lxHCStart(t, nil, nil)
		if err := env.app.CloseWrite(); err != nil {
			t.Fatal(err)
		}
		lxHCExpectEOF(t, env.remote, time.Second)
		if i%2 == 0 {
			env.remote.Close()
		}
		env.waitCloses(t, 2*time.Second)
		env.app.Close()
		env.remote.Close()
	}
	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > baseline {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines: %d, baseline %d", runtime.NumGoroutine(), baseline)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

type lxHCFinishWatcher struct {
	net.Conn
	finished bool
}

func (c *lxHCFinishWatcher) LxClientFinished(bool) { c.finished = true }
func (c *lxHCFinishWatcher) Upstream() any         { return c.Conn }
func (c *lxHCFinishWatcher) ReaderReplaceable() bool {
	return true
}

func (c *lxHCFinishWatcher) WriterReplaceable() bool {
	return true
}

// R1: the copy unwraps the watcher to the connection below it, with one counter,
// and the SPEC 138 watch under it is still told that the client finished.
func TestLxHalfCloseR1Transparent(t *testing.T) {
	client, _ := lxHCPair(t)
	watch := lxHalfCloseWatch(client)
	reader, readCounters := N.UnwrapCountReader(watch, nil)
	writer, writeCounters := N.UnwrapCountWriter(watch, nil)
	if reader != io.Reader(client) || writer != io.Writer(client) {
		t.Fatalf("unwrapped to %T / %T", reader, writer)
	}
	if len(readCounters) != 1 || len(writeCounters) != 1 {
		t.Fatalf("counters: %d / %d", len(readCounters), len(writeCounters))
	}

	rr := &lxHCFinishWatcher{Conn: client}
	lxClientFinished(lxHalfCloseWatch(rr), true)
	if !rr.finished {
		t.Fatal("the SPEC 138 watch under the watcher was not told")
	}
}

// R3 + R5: arming, activity and close on the watcher itself.
func TestLxHalfCloseR3ArmAndClose(t *testing.T) {
	lxHCSetTimeout(t, time.Hour)
	client, server := lxHCPair(t)
	watch := lxHalfCloseWatch(client).(*lxHalfCloseConn)
	manager := NewConnectionManager(context.Background(), log.NewNOPFactory().NewLogger("test"))

	watch.counter[0](1) // before arming: no clock
	if watch.lastActive.Load() != 0 {
		t.Fatal("activity recorded before arming")
	}
	manager.lxHalfCloseArm(context.Background(), server, watch, false, false)
	if watch.state != lxHalfCloseIdle {
		t.Fatal("armed without a half-close")
	}
	manager.lxHalfCloseArm(context.Background(), server, watch, false, true)
	if watch.state != lxHalfCloseArmed || watch.peer != net.Conn(server) {
		t.Fatalf("state %d after arming", watch.state)
	}
	time.Sleep(time.Millisecond)
	watch.counter[0](1)
	if watch.lastActive.Load() == 0 {
		t.Fatal("activity not recorded after arming")
	}
	watch.Close()
	if watch.state != lxHalfCloseClosed {
		t.Fatalf("state %d after close", watch.state)
	}
	if watch.timer.Stop() {
		t.Fatal("timer still pending after close")
	}
	manager.lxHalfCloseArm(context.Background(), server, watch, false, true)
	if watch.state != lxHalfCloseClosed {
		t.Fatal("closed watcher armed again")
	}
}

type lxHCEarlyConn struct {
	*net.TCPConn
	wrote atomic.Bool
}

func (c *lxHCEarlyConn) NeedHandshakeForWrite() bool {
	return !c.wrote.Load()
}

func (c *lxHCEarlyConn) Write(p []byte) (int, error) {
	c.wrote.Store(true)
	return c.TCPConn.Write(p)
}

// T9: the application ends its stream before sending anything to a destination
// that needs a write to handshake; finishConnectionCopy runs from NewConnection.
func TestLxHalfCloseT9SourceEOFAtHandshake(t *testing.T) {
	const timeout = 300 * time.Millisecond
	lxHCSetTimeout(t, timeout)
	finished := time.Now() // before the core can arm
	env := lxHCStart(t, func(conn net.Conn) net.Conn {
		return &lxHCEarlyConn{TCPConn: conn.(*net.TCPConn)}
	}, func(env *lxHCEnv) {
		if err := env.app.CloseWrite(); err != nil {
			t.Fatal(err)
		}
	})
	lxHCExpectEOF(t, env.remote, time.Second)
	closedAt := lxHCExpectEOF(t, env.app, timeout+3*time.Second)
	lxHCCheckElapsed(t, finished, closedAt, timeout)
	env.waitCloses(t, time.Second)
}

type lxHCNoHalfClose struct {
	net.Conn
}

// T8: a destination without a half-close is closed at once, as before.
func TestLxHalfCloseT8NoHalfClose(t *testing.T) {
	lxHCSetTimeout(t, 5*time.Second)
	env := lxHCStart(t, func(conn net.Conn) net.Conn {
		return &lxHCNoHalfClose{conn}
	}, nil)
	if err := env.app.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	lxHCExpectEOF(t, env.remote, time.Second)
	_, _, err := lxHCReadUntilError(t, env.app, time.Second)
	if err == nil {
		t.Fatal("application side still open")
	}
	env.waitCloses(t, time.Second)
}

// BenchmarkLxHalfCloseCopy copies loopback TCP through the upstream copy with and
// without the watcher on the source. Informative; the speed that counts is measured
// on a router-class board.
func BenchmarkLxHalfCloseCopy(b *testing.B) {
	for _, wrapped := range []bool{false, true} {
		name := "plain"
		if wrapped {
			name = "watched"
		}
		b.Run(name, func(b *testing.B) {
			srcWriter, srcReader := lxHCPair(b)
			dstWriter, dstReader := lxHCPair(b)
			chunk := make([]byte, 32*1024)
			b.SetBytes(int64(len(chunk)))
			go func() {
				for range b.N {
					if _, err := srcWriter.Write(chunk); err != nil {
						return
					}
				}
				srcWriter.CloseWrite()
			}()
			go io.Copy(io.Discard, dstReader)
			var source net.Conn = srcReader
			if wrapped {
				source = lxHalfCloseWatch(srcReader)
			}
			b.ResetTimer()
			if _, err := bufio.Copy(dstWriter, source); err != nil {
				b.Fatal(err)
			}
		})
	}
}
