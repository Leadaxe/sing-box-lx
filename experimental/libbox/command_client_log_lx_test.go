package libbox

import (
	"context"
	"io"
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/daemon"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type fakeLogStream struct {
	grpc.ClientStream
	messages []*daemon.Log
}

func (s *fakeLogStream) Recv() (*daemon.Log, error) {
	if len(s.messages) == 0 {
		return nil, io.EOF
	}
	message := s.messages[0]
	s.messages = s.messages[1:]
	return message, nil
}

type fakeLogClient struct {
	daemon.StartedServiceClient
	oldCore bool
}

const (
	fakeLogGlued = "\x1b[36mINFO\x1b[0m[0012] [\x1b[38;5;119m2817463920\x1b[0m 2m0s] dns: text"
	fakeLogTime  = 1797777127412
)

func (c *fakeLogClient) SubscribeLog(_ context.Context, _ *emptypb.Empty, _ ...grpc.CallOption) (grpc.ServerStreamingClient[daemon.Log], error) {
	line := &daemon.Log_Message{Level: daemon.LogLevel_INFO, Message: fakeLogGlued}
	if !c.oldCore {
		line = &daemon.Log_Message{
			Level: daemon.LogLevel_INFO, Message: "text", Tag: "dns", TimeUnixMilli: fakeLogTime,
			ConnectionID: 2817463920, ConnectionStartUnixMilli: fakeLogTime - 120000, SinceStartMilli: 12412,
		}
	}
	return &fakeLogStream{messages: []*daemon.Log{{Messages: []*daemon.Log_Message{line}}}}, nil
}

func (c *fakeLogClient) GetDefaultLogLevel(context.Context, *emptypb.Empty, ...grpc.CallOption) (*daemon.DefaultLogLevel, error) {
	return &daemon.DefaultLogLevel{Level: daemon.LogLevel_INFO}, nil
}

type fakeLogHandler struct {
	CommandClientHandler
	entries []LogEntry
}

func (h *fakeLogHandler) Disconnected(string)      {}
func (h *fakeLogHandler) SetDefaultLogLevel(int32) {}

func (h *fakeLogHandler) WriteLogs(messageList []LogEntry) {
	h.entries = append(h.entries, messageList...)
}

func TestCommandClientLogForms(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		oldCore  bool
		expected LogEntry
	}{
		{"new core", false, LogEntry{
			Level: 4, Message: "text", TimeUnixMilli: fakeLogTime, Tag: "dns",
			ConnectionID: 2817463920, ConnectionStartUnixMilli: fakeLogTime - 120000, SinceStartMilli: 12412,
		}},
		{"old core", true, LogEntry{Level: 4, Message: fakeLogGlued}},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			handler := &fakeLogHandler{}
			client := NewCommandClient(handler, CommandClientOptions{})
			client.handleLogStream(&fakeLogClient{oldCore: testCase.oldCore}, context.Background())
			if !reflect.DeepEqual(handler.entries, []LogEntry{testCase.expected}) {
				t.Fatalf("got %+v, want %+v", handler.entries, testCase.expected)
			}
		})
	}
}
