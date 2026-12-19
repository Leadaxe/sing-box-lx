package libbox

import (
	"context"
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/daemon"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

// lx: SPEC 172 — CommandClient.ClearDNSCache forwards the call and the error;
// the signature is bindable by gomobile.

type dnsCacheClient struct {
	daemon.StartedServiceClient
	calls int
	err   error
}

func (c *dnsCacheClient) ClearDNSCache(ctx context.Context, empty *emptypb.Empty, opts ...grpc.CallOption) (*emptypb.Empty, error) {
	c.calls++
	if c.err != nil {
		return nil, c.err
	}
	return &emptypb.Empty{}, nil
}

func TestCommandClientClearDNSCache_LX(t *testing.T) {
	fake := &dnsCacheClient{}
	client := NewCommandClient(nil, CommandClientOptions{})
	client.grpcClient = &commandServiceClient{StartedServiceClient: fake}
	err := client.ClearDNSCache()
	if err != nil || fake.calls != 1 {
		t.Fatalf("clear: err=%v calls=%d", err, fake.calls)
	}

	fake.err = status.Error(codes.FailedPrecondition, "service is not started")
	err = client.ClearDNSCache()
	if err == nil || fake.calls != 2 {
		t.Fatalf("error is not forwarded: err=%v calls=%d", err, fake.calls)
	}

	method, ok := reflect.TypeOf(&CommandClient{}).MethodByName("ClearDNSCache")
	if !ok {
		t.Fatal("ClearDNSCache missing")
	}
	if method.Type.NumIn() != 1 || method.Type.NumOut() != 1 || method.Type.Out(0).String() != "error" {
		t.Fatalf("signature: %s", method.Type)
	}
}
