//go:build with_lxd && !windows

package lxd

import (
	"context"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/include"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// startPlainDaemon runs the daemon without mTLS on a loopback port.
func startPlainDaemon(t *testing.T, secret string) (address string) {
	t.Helper()
	t.Chdir(t.TempDir())
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address = probe.Addr().String()
	_ = probe.Close()
	ctx, cancel := context.WithCancel(include.Context(context.Background()))
	finished := make(chan struct{})
	stateDir := t.TempDir()
	go func() {
		defer close(finished)
		_ = Run(ctx, Options{Listen: ListenAddress(address), StateDir: stateDir, Secret: secret})
	}()
	t.Cleanup(func() { cancel(); <-finished })
	local := NewLocalClient(address, secret, false, stateDir)
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err = local.Status(); err == nil {
			return address
		}
		if time.Now().After(deadline) {
			t.Fatal("the control channel never came up:", err)
		}
	}
}

func restStatus(t *testing.T, address, host, origin, secret string) int {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, "http://"+address+"/admin/stop", strings.NewReader(""))
	if err != nil {
		t.Fatal(err)
	}
	if host != "" {
		request.Host = host
	}
	if origin != "" {
		request.Header.Set("Origin", origin)
	}
	if secret != "" {
		request.Header.Set("Authorization", "Bearer "+secret)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	return response.StatusCode
}

func grpcCode(t *testing.T, address string, md metadata.MD, options ...grpc.DialOption) codes.Code {
	t.Helper()
	conn, err := grpc.NewClient(address, append(options, grpc.WithTransportCredentials(insecure.NewCredentials()))...)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := daemon.NewStartedServiceClient(conn).SubscribeServiceStatus(metadata.NewOutgoingContext(ctx, md), &emptypb.Empty{})
	if err == nil {
		_, err = stream.Recv()
	}
	return status.Code(err)
}

// Both planes of a daemon without a secret: the launcher's REST and gRPC pass,
// a web page's do not.
func TestPlainDaemonServesProgramsOnly(t *testing.T) {
	address := startPlainDaemon(t, "")
	_, port, _ := net.SplitHostPort(address)
	if code := restStatus(t, address, "", "", ""); code != http.StatusOK {
		t.Fatal("a program over REST:", code)
	}
	if code := restStatus(t, address, "localhost:"+port, "", ""); code != http.StatusOK {
		t.Fatal("a program that calls it localhost:", code)
	}
	if code := restStatus(t, address, "", "https://example.com", ""); code != http.StatusForbidden {
		t.Fatal("REST with Origin:", code)
	}
	if code := restStatus(t, address, "example.com:"+port, "", ""); code != http.StatusForbidden {
		t.Fatal("REST with a foreign Host:", code)
	}
	if code := grpcCode(t, address, nil); code != codes.OK {
		t.Fatal("a program over gRPC:", code)
	}
	if code := grpcCode(t, address, metadata.Pairs("origin", "https://example.com")); code != codes.PermissionDenied {
		t.Fatal("gRPC with Origin:", code)
	}
	if code := grpcCode(t, address, nil, grpc.WithAuthority("example.com:"+port)); code != codes.PermissionDenied {
		t.Fatal("gRPC with a foreign authority:", code)
	}
}

// With a secret the secret decides, as before.
func TestPlainDaemonWithSecretIgnoresHost(t *testing.T) {
	address := startPlainDaemon(t, "s")
	if code := restStatus(t, address, "router.example", "https://example.com", "s"); code != http.StatusOK {
		t.Fatal(code)
	}
	if code := restStatus(t, address, "", "", ""); code != http.StatusUnauthorized {
		t.Fatal(code)
	}
}
