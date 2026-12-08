//go:build with_lx_command

package daemon

import (
	"errors"
	"net"
	"net/netip"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

// lx: SPEC 139 §3.5 — the packet pipe of the routed STUN test: addresses are
// kept both ways, read deadlines work on both ends, Close unblocks both, and
// nothing is left running.

func TestPacketPipe_AddressesBothWays_LX(t *testing.T) {
	source := M.SocksaddrFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), 50000)
	client, server := newPacketPipe(source)
	defer client.Close()

	server1 := M.ParseSocksaddr("stun.example:3478")
	server2 := M.ParseSocksaddr("192.0.2.2:3479")
	if _, err := client.WriteTo([]byte("one"), server1); err != nil {
		t.Fatal(err)
	}
	if _, err := client.WriteTo([]byte("two"), server2.UDPAddr()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		data string
		addr M.Socksaddr
	}{{"one", server1}, {"two", server2}} {
		buffer := buf.NewPacket()
		destination, err := server.ReadPacket(buffer)
		if err != nil {
			t.Fatal(err)
		}
		if string(buffer.Bytes()) != want.data || destination != want.addr {
			t.Fatalf("server read %q to %v, want %q to %v", buffer.Bytes(), destination, want.data, want.addr)
		}
		buffer.Release()
	}

	reply := buf.NewPacket()
	reply.Write([]byte("from-alt"))
	if err := server.WritePacket(reply, server2); err != nil {
		t.Fatal(err)
	}
	reply = buf.NewPacket()
	reply.Write([]byte("from-domain"))
	if err := server.WritePacket(reply, server1); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 64)
	n, addr, err := client.ReadFrom(data)
	if err != nil || string(data[:n]) != "from-alt" || addr.String() != server2.String() {
		t.Fatalf("client read %q from %v (%v), want from-alt from %v", data[:n], addr, err, server2)
	}
	if _, isUDP := addr.(*net.UDPAddr); !isUDP {
		t.Fatalf("an IP source must come as *net.UDPAddr, got %T", addr)
	}
	n, addr, err = client.ReadFrom(data)
	if err != nil || string(data[:n]) != "from-domain" || M.SocksaddrFromNet(addr) != server1 {
		t.Fatalf("client read %q from %v (%v), want from-domain from %v", data[:n], addr, err, server1)
	}
}

func TestPacketPipe_DeadlineAndClose_LX(t *testing.T) {
	before := runtime.NumGoroutine()
	client, server := newPacketPipe(M.SocksaddrFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), 1))

	client.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	_, _, err := client.ReadFrom(make([]byte, 8))
	if !errors.Is(err, os.ErrDeadlineExceeded) || !E.IsTimeout(err) {
		t.Fatalf("client read past the deadline = %v, want a timeout", err)
	}
	server.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	if _, err := server.ReadPacket(buf.NewPacket()); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("server read past the deadline = %v, want a timeout", err)
	}

	// A deadline set while a read is blocked applies to that read.
	client.SetReadDeadline(time.Time{})
	result := make(chan error, 1)
	go func() {
		_, _, err := client.ReadFrom(make([]byte, 8))
		result <- err
	}()
	time.Sleep(10 * time.Millisecond)
	client.SetReadDeadline(time.Now().Add(10 * time.Millisecond))
	select {
	case err := <-result:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("blocked read after a new deadline = %v, want a timeout", err)
		}
	case <-time.After(time.Second):
		t.Fatal("a deadline set during a blocked read did not apply")
	}

	// Closing one end unblocks readers on both ends with a non-timeout error.
	client.SetReadDeadline(time.Time{})
	server.SetReadDeadline(time.Time{})
	clientResult := make(chan error, 1)
	serverResult := make(chan error, 1)
	go func() {
		_, _, err := client.ReadFrom(make([]byte, 8))
		clientResult <- err
	}()
	go func() {
		_, err := server.ReadPacket(buf.NewPacket())
		serverResult <- err
	}()
	time.Sleep(10 * time.Millisecond)
	server.Close()
	for _, ch := range []chan error{clientResult, serverResult} {
		select {
		case err := <-ch:
			if err == nil || E.IsTimeout(err) {
				t.Fatalf("read after Close = %v, want a non-timeout error", err)
			}
		case <-time.After(time.Second):
			t.Fatal("Close did not unblock a reader")
		}
	}
	if _, err := client.WriteTo([]byte("x"), M.ParseSocksaddr("192.0.2.1:1")); err == nil {
		t.Fatal("a write after Close must fail")
	}

	// A full queue drops instead of blocking.
	client2, _ := newPacketPipe(M.SocksaddrFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), 2))
	for i := 0; i < packetPipeQueue*2; i++ {
		if _, err := client2.WriteTo([]byte("x"), M.ParseSocksaddr("192.0.2.1:1")); err != nil {
			t.Fatal(err)
		}
	}
	client2.Close()

	deadline := time.Now().Add(time.Second)
	for runtime.NumGoroutine() > before && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Fatalf("goroutines: %d before, %d after", before, after)
	}
}
