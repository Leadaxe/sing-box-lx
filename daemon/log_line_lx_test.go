package daemon

import (
	"context"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/sagernet/sing-box/log"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"
)

const (
	logLineID = 2817463920
	// Recorded before SPEC 192.
	logLineGlued    = "\x1b[36mINFO\x1b[0m[0012] [\x1b[38;5;119m2817463920\x1b[0m 2m0s] outbound/vless[proxy-1]: connected to example.com:443"
	logLineGluedDNS = "\x1b[31mERROR\x1b[0m[0012] dns: exchange failed"
	logLineDirect   = "start service: no route"
)

type logLineStand struct {
	service         *StartedService
	factory         log.Factory
	conn            *grpc.ClientConn
	client          StartedServiceClient
	connectionStart time.Time
}

func newLogLineStand(t *testing.T) *logLineStand {
	ctx, cancel := context.WithCancel(context.Background())
	service := NewStartedService(ServiceOptions{Context: ctx, LogMaxLines: 16})
	factory := log.NewDefaultFactory(ctx, log.Formatter{
		BaseTime: time.Now().Add(-12*time.Second - 50*time.Millisecond),
	}, io.Discard, "", service, false)
	err := factory.Start()
	if err != nil {
		t.Fatal(err)
	}
	listener := bufconn.Listen(1 << 16)
	server := grpc.NewServer()
	RegisterStartedServiceServer(server, service)
	go server.Serve(listener)
	conn, err := grpc.NewClient("passthrough:///log", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		conn.Close()
		cancel()
		server.Stop()
		service.Close()
		factory.Close()
	})
	return &logLineStand{service, factory, conn, NewStartedServiceClient(conn), time.Time{}}
}

// write logs a line of a connection, a line without one and a line that does not
// come through the log of the core.
func (s *logLineStand) write() {
	s.connectionStart = time.Now().Add(-2*time.Minute - 50*time.Millisecond)
	ctx := log.ContextWithID(context.Background(), log.ID{ID: logLineID, CreatedAt: s.connectionStart})
	s.factory.NewLogger("outbound/vless[proxy-1]").InfoContext(ctx, "connected to ", "example.com:443")
	s.factory.NewLogger("dns").Error("exchange failed\n")
	s.service.WriteMessage(log.LevelWarn, logLineDirect)
}

func receiveLines(t *testing.T, stream grpc.ServerStreamingClient[Log], count int) []*Log_Message {
	t.Helper()
	var lines []*Log_Message
	for len(lines) < count {
		message, err := stream.Recv()
		if err != nil {
			t.Fatal(err)
		}
		lines = append(lines, message.Messages...)
	}
	if len(lines) != count {
		t.Fatalf("got %d lines, want %d", len(lines), count)
	}
	return lines
}

func checkGluedLogLines(t *testing.T, lines []*Log_Message) {
	t.Helper()
	for i, expected := range []*Log_Message{
		{Level: LogLevel_INFO, Message: logLineGlued},
		{Level: LogLevel_ERROR, Message: logLineGluedDNS},
		{Level: LogLevel_WARN, Message: logLineDirect},
	} {
		// The new fields are compared too: they must be empty.
		if !proto.Equal(lines[i], expected) {
			t.Errorf("line %d: got %v, want %v", i, lines[i], expected)
		}
	}
}

func (s *logLineStand) checkStructuredLogLines(t *testing.T, lines []*Log_Message, begin time.Time, end time.Time) {
	t.Helper()
	for i, expected := range []*Log_Message{
		{Level: LogLevel_INFO, Message: "connected to example.com:443", Tag: "outbound/vless[proxy-1]", ConnectionID: logLineID, ConnectionStartUnixMilli: s.connectionStart.UnixMilli()},
		{Level: LogLevel_ERROR, Message: "exchange failed", Tag: "dns"},
		{Level: LogLevel_WARN, Message: logLineDirect},
	} {
		lineTime := lines[i].TimeUnixMilli
		if lineTime < begin.UnixMilli() || lineTime > end.UnixMilli() {
			t.Errorf("line %d: time %d is not between %d and %d", i, lineTime, begin.UnixMilli(), end.UnixMilli())
		}
		expected.TimeUnixMilli = lineTime
		// The glued strings of the core lines hold [0012]; the line written past the
		// log of the core has no start to count from.
		expected.SinceStartMilli = lines[i].SinceStartMilli
		if fromCore := expected.Message != logLineDirect; fromCore && expected.SinceStartMilli/1000 != 12 || !fromCore && expected.SinceStartMilli != 0 {
			t.Errorf("line %d: %d ms since the start", i, expected.SinceStartMilli)
		}
		if !proto.Equal(lines[i], expected) {
			t.Errorf("line %d: got %v, want %v", i, lines[i], expected)
		}
	}
}

func TestSubscribeLogForms(t *testing.T) {
	stand := newLogLineStand(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	savedBegin := time.Now()
	stand.write()
	savedEnd := time.Now()
	// The time of a saved line is its own, not the moment the client came.
	time.Sleep(20 * time.Millisecond)

	// The two subscribers are connected at once.
	glued, err := stand.client.SubscribeLog(ctx, &SubscribeLogRequest{})
	if err != nil {
		t.Fatal(err)
	}
	structured, err := stand.client.SubscribeLog(ctx, &SubscribeLogRequest{Structured: true})
	if err != nil {
		t.Fatal(err)
	}
	checkGluedLogLines(t, receiveLines(t, glued, 3))
	stand.checkStructuredLogLines(t, receiveLines(t, structured, 3), savedBegin, savedEnd)

	liveBegin := time.Now()
	stand.write()
	liveEnd := time.Now()
	checkGluedLogLines(t, receiveLines(t, glued, 3))
	stand.checkStructuredLogLines(t, receiveLines(t, structured, 3), liveBegin, liveEnd)

	for i, entry := range stand.service.SavedLog()[:3] {
		expected := []log.Entry{{Level: log.LevelInfo, Message: logLineGlued}, {Level: log.LevelError, Message: logLineGluedDNS}, {Level: log.LevelWarn, Message: logLineDirect}}[i]
		if *entry != expected {
			t.Errorf("saved line %d: got %v, want %v", i, *entry, expected)
		}
	}
}

// A client built before SPEC 192 sends google.protobuf.Empty, a core built before it
// reads the new request as one.
func TestSubscribeLogEmptyRequestCompatible(t *testing.T) {
	stand := newLogLineStand(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	stand.write()
	stream, err := stand.conn.NewStream(ctx, &StartedService_ServiceDesc.Streams[1], StartedService_SubscribeLog_FullMethodName)
	if err != nil {
		t.Fatal(err)
	}
	if err = stream.SendMsg(&emptypb.Empty{}); err != nil {
		t.Fatal(err)
	}
	if err = stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	checkGluedLogLines(t, receiveLines(t, &grpc.GenericClientStream[emptypb.Empty, Log]{ClientStream: stream}, 3))

	content, err := proto.Marshal(&SubscribeLogRequest{Structured: true})
	if err != nil {
		t.Fatal(err)
	}
	if err = proto.Unmarshal(content, &emptypb.Empty{}); err != nil {
		t.Fatal(err)
	}
}

// The tail keeps one copy of the text: the message is a part of the glued string.
func TestLogLineSharesText(t *testing.T) {
	stand := newLogLineStand(t)
	stand.write()
	for i, line := range stand.service.logLines.array() {
		offset := uintptr(unsafe.Pointer(unsafe.StringData(line.message))) - uintptr(unsafe.Pointer(unsafe.StringData(line.Message)))
		if line.message == "" || offset+uintptr(len(line.message)) > uintptr(len(line.Message)) {
			t.Errorf("line %d: %q is a copy, not a part of %q", i, line.message, line.Message)
		}
	}
}

func TestSubscribeLogConcurrent(t *testing.T) {
	stand := newLogLineStand(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const subscribers, lines = 4, 50
	var ready, done sync.WaitGroup
	for i := range subscribers {
		stream, err := stand.client.SubscribeLog(ctx, &SubscribeLogRequest{Structured: i%2 == 0})
		if err != nil {
			t.Fatal(err)
		}
		ready.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			_, recvErr := stream.Recv() // the empty tail
			ready.Done()
			for received := 0; recvErr == nil && received < lines; {
				var message *Log
				message, recvErr = stream.Recv()
				for _, line := range message.GetMessages() {
					received++
					if isStructured := line.TimeUnixMilli != 0; isStructured != (i%2 == 0) || isStructured == strings.Contains(line.Message, "\x1b") {
						t.Errorf("subscriber %d got %v", i, line)
					}
				}
			}
			if recvErr != nil {
				t.Errorf("subscriber %d: %v", i, recvErr)
			}
		}()
	}
	ready.Wait()
	var writers sync.WaitGroup
	for i := range 5 {
		writers.Add(1)
		go func() {
			defer writers.Done()
			for j := range lines / 5 {
				stand.factory.NewLogger("test").Info("line " + strconv.Itoa(i*10+j))
				stand.service.SavedLog()
			}
		}()
	}
	writers.Wait()
	done.Wait()
}
