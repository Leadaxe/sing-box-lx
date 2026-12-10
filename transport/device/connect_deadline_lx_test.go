package device

// lx:begin SPEC 052 stack connect deadline

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// TestConnectContextLx_budget pins the deadline contract: a bare parent gets
// the probe-aligned C.TCPTimeout budget (SPEC 052 §S5: user deadline must not
// be below the probe budget), and a parent with an EARLIER deadline keeps it —
// the wrapper must never extend.
func TestConnectContextLx_budget(t *testing.T) {
	ctx, cancel := ConnectContextLx(context.Background())
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("connect ctx must carry a deadline")
	}
	if remaining := time.Until(deadline); remaining > C.TCPTimeout || remaining < C.TCPTimeout-time.Second {
		t.Fatalf("budget must be ~C.TCPTimeout (%v), got %v", C.TCPTimeout, remaining)
	}

	parent, parentCancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer parentCancel()
	child, childCancel := ConnectContextLx(parent)
	defer childCancel()
	childDeadline, _ := child.Deadline()
	if time.Until(childDeadline) > 100*time.Millisecond {
		t.Fatal("an earlier parent deadline must win — the wrapper must never extend")
	}
}

// TestStackDeviceDialBlackhole is the SPEC 052 regression on the shared stack
// device (openvpn, openconnect, masque): every packet the stack sends is
// dropped, so the SYN never gets an answer. A dial with a bare context must
// fail with context.DeadlineExceeded once the C.TCPTimeout budget runs out,
// not after the stack's SYN retransmit schedule (about a minute).
func TestStackDeviceDialBlackhole(t *testing.T) {
	if testing.Short() {
		t.Skip("waits for the full connect budget")
	}
	local := netip.MustParseAddr("172.16.0.2")
	stackDevice, err := New(Options{
		Context: context.Background(),
		Logger:  logger.NOP(),
		MTU:     1280,
		Configuration: Configuration{
			MTU:     1280,
			Address: []netip.Prefix{netip.PrefixFrom(local, 32)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stackDevice.Close()
	stackDevice.SetPacketWriter(func(packetBuffers []*buf.Buffer) error {
		buf.ReleaseMulti(packetBuffers)
		return nil
	})
	if err = stackDevice.Start(); err != nil {
		t.Fatal(err)
	}

	type result struct {
		err     error
		elapsed time.Duration
	}
	done := make(chan result, 1)
	start := time.Now()
	go func() {
		conn, dialErr := stackDevice.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddrHostPort("192.0.2.1", 443))
		if conn != nil {
			conn.Close()
		}
		done <- result{dialErr, time.Since(start)}
	}()
	select {
	case r := <-done:
		if !errors.Is(r.err, context.DeadlineExceeded) {
			t.Fatalf("blackhole dial must end with context.DeadlineExceeded, got %v after %v", r.err, r.elapsed)
		}
		if r.elapsed < C.TCPTimeout-time.Second {
			t.Fatalf("blackhole dial ended after %v, before the C.TCPTimeout budget (%v)", r.elapsed, C.TCPTimeout)
		}
	case <-time.After(C.TCPTimeout + 5*time.Second):
		t.Fatalf("blackhole dial still pending after %v: the connect is not bounded by C.TCPTimeout", C.TCPTimeout+5*time.Second)
	}
}

// lx:end SPEC 052
