//go:build with_lxd && !windows

package lxd

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/types/known/emptypb"
)

// startStreamingDaemon runs the daemon under mTLS with one enrolled client,
// "laptop", which holds a status stream open.
func startStreamingDaemon(t *testing.T) (local *LocalClient, stream grpc.ServerStreamingClient[daemon.ServiceStatus], done chan error) {
	t.Helper()
	t.Chdir(t.TempDir())
	stateDir := t.TempDir()
	client, err := generateIdentity("laptop", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err = (&store{dir: stateDir}).SaveClients([]trustedClient{{Name: "laptop", Fingerprint: client.fingerprint}}); err != nil {
		t.Fatal(err)
	}
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := probe.Addr().String()
	_ = probe.Close()

	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	done = make(chan error, 1)
	finished := make(chan struct{})
	t.Cleanup(func() { cancel(); <-finished })
	go func() {
		defer close(finished)
		done <- Run(ctx, Options{Listen: ListenAddress(address), StateDir: stateDir, TLS: true, Secret: "s"})
	}()
	local = NewLocalClient(address, "s", true, stateDir)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err = local.Status(); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the control channel never came up:", err)
		}
	}

	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{client.tlsCert}, InsecureSkipVerify: true,
	})))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	streamCtx, cancelStream := context.WithCancel(context.Background())
	t.Cleanup(cancelStream)
	stream, err = daemon.NewStartedServiceClient(conn).SubscribeServiceStatus(streamCtx, &emptypb.Empty{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = stream.Recv(); err != nil {
		t.Fatal("the enrolled client must get its stream:", err)
	}
	return local, stream, done
}

// Trust is checked when a stream opens; a revoked client must also lose the
// streams it already has.
func TestClientRemoveCutsOpenStreams(t *testing.T) {
	local, stream, _ := startStreamingDaemon(t)
	ended := make(chan error, 1)
	go func() {
		for {
			if _, err := stream.Recv(); err != nil {
				ended <- err
				return
			}
		}
	}()
	select {
	case err := <-ended:
		t.Fatal("the stream ended before the client was removed:", err)
	case <-time.After(200 * time.Millisecond):
	}
	if err := local.RemoveClient("laptop"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the removed client still reads its stream")
	}
}

// A connected launcher always holds a stream: a stop must end it, not wait
// out the grace period for it.
func TestStopDoesNotWaitForOpenStreams(t *testing.T) {
	_, _, done := startStreamingDaemon(t)
	started := time.Now()
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("Run did not return on SIGTERM")
	}
	if took := time.Since(started); took >= shutdownGrace {
		t.Fatalf("the stop took %v with an open stream", took)
	}
}

type stuckServer struct{ released chan struct{} }

func (s stuckServer) Stop() { <-s.released }

// A stream blocked on a client that stopped reading keeps the gRPC server's
// Stop waiting; the daemon's stop must not wait with it.
func TestShutdownBoundedByGrace(t *testing.T) {
	stuck := stuckServer{released: make(chan struct{})}
	defer close(stuck.released)
	control := newTestController(t, &fakeReloader{}, nil)
	startedService := daemon.NewStartedService(daemon.ServiceOptions{Context: include.Context(context.Background()), LogMaxLines: 10})
	done := make(chan struct{})
	go func() {
		defer close(done)
		shutdown(control, startedService, &http.Server{}, stuck)
	}()
	select {
	case <-done:
	case <-time.After(shutdownGrace + 10*time.Second):
		t.Fatal("the stop hangs on a stuck stream")
	}
}
